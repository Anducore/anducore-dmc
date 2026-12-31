//go:build linux

package inventory

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const (
	linuxHardwareCacheTTL    = 6 * time.Hour
	linuxHardwareCommandTime = 5 * time.Second
)

type linuxHardwareCache struct {
	mu          sync.Mutex
	report      *agentv1.HardwareInventory
	collectedAt time.Time
}

func readLinuxHardwareFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return cleanHardwareValue(string(data))
}

func meaningfulLinuxHardwareValue(value string) string {
	value = cleanHardwareValue(value)
	lower := strings.ToLower(value)
	switch lower {
	case "", "none", "unknown", "not specified", "not available", "default string", "to be filled by o.e.m.", "to be filled by o.e.m", "oem", "n/a":
		return ""
	default:
		return value
	}
}

func readLinuxDMI(name string) string {
	return meaningfulLinuxHardwareValue(readLinuxHardwareFile(filepath.Join("/sys/class/dmi/id", name)))
}

func runLinuxHardwareCommand(ctx context.Context, name string, args ...string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	commandCtx, cancel := context.WithTimeout(ctx, linuxHardwareCommandTime)
	defer cancel()
	output, err := exec.CommandContext(commandCtx, path, args...).Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}

func addLinuxDMIComponents(components *[]*agentv1.HardwareComponent, missing []string) []string {
	dmiFields := []string{"product_name", "sys_vendor", "bios_vendor", "board_name", "chassis_type"}
	present := false
	for _, field := range dmiFields {
		if readLinuxDMI(field) != "" {
			present = true
			break
		}
	}
	if !present {
		return mergeMissingHardware(missing, "linux_sysfs_dmi")
	}

	systemProperties := hardwareProperties()
	setHardwareProperty(systemProperties, "uuid", readLinuxDMI("product_uuid"))
	setHardwareProperty(systemProperties, "sku", readLinuxDMI("product_sku"))
	setHardwareProperty(systemProperties, "family", readLinuxDMI("product_family"))
	setHardwareProperty(systemProperties, "version", readLinuxDMI("product_version"))
	if name := firstNonEmptyHardware(readLinuxDMI("product_name"), readLinuxDMI("board_name")); name != "" {
		*components = append(*components, newHardwareComponent("system", name, readLinuxDMI("sys_vendor"), readLinuxDMI("product_name"), readLinuxDMI("product_serial"), "", "", "internal", systemProperties))
	}

	biosProperties := hardwareProperties()
	setHardwareProperty(biosProperties, "release_date", readLinuxDMI("bios_date"))
	setHardwareProperty(biosProperties, "version", readLinuxDMI("bios_version"))
	if name := firstNonEmptyHardware(readLinuxDMI("bios_version"), "BIOS/UEFI"); readLinuxDMI("bios_vendor") != "" || readLinuxDMI("bios_version") != "" {
		*components = append(*components, newHardwareComponent("bios", name, readLinuxDMI("bios_vendor"), readLinuxDMI("bios_version"), "", "", "", "internal", biosProperties))
	}

	boardProperties := hardwareProperties()
	setHardwareProperty(boardProperties, "version", readLinuxDMI("board_version"))
	setHardwareProperty(boardProperties, "asset_tag", readLinuxDMI("board_asset_tag"))
	if readLinuxDMI("board_name") != "" || readLinuxDMI("board_vendor") != "" {
		*components = append(*components, newHardwareComponent("baseboard", firstNonEmptyHardware(readLinuxDMI("board_name"), "Placa-mãe"), readLinuxDMI("board_vendor"), readLinuxDMI("board_name"), readLinuxDMI("board_serial"), "", "", "internal", boardProperties))
	}

	chassisProperties := hardwareProperties()
	setHardwareProperty(chassisProperties, "chassis_type_raw", readLinuxDMI("chassis_type"))
	setHardwareProperty(chassisProperties, "asset_tag", readLinuxDMI("chassis_asset_tag"))
	setHardwareProperty(chassisProperties, "version", readLinuxDMI("chassis_version"))
	if readLinuxDMI("chassis_type") != "" || readLinuxDMI("chassis_vendor") != "" {
		*components = append(*components, newHardwareComponent("chassis", "Chassis do sistema", readLinuxDMI("chassis_vendor"), "", readLinuxDMI("chassis_serial"), "", "", "internal", chassisProperties))
	}
	return missing
}

type linuxCPUInfoBlock map[string]string

func parseLinuxCPUInfoBlocks(data string) []linuxCPUInfoBlock {
	blocks := make([]linuxCPUInfoBlock, 0, 4)
	current := linuxCPUInfoBlock{}
	flush := func() {
		if len(current) > 0 {
			blocks = append(blocks, current)
			current = linuxCPUInfoBlock{}
		}
	}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			flush()
			continue
		}
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		current[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	flush()
	return blocks
}

func linuxCPUFeatureSummary(flags string) string {
	wanted := []string{"vmx", "svm", "aes", "avx", "avx2", "avx512f", "sse4_2", "sha_ni", "neon", "asimd", "sve"}
	present := make([]string, 0, len(wanted))
	fields := strings.Fields(strings.ToLower(flags))
	set := make(map[string]bool, len(fields))
	for _, field := range fields {
		set[field] = true
	}
	for _, feature := range wanted {
		if set[feature] {
			present = append(present, feature)
		}
	}
	return strings.Join(present, " ")
}

func parseLinuxCPUInfoInventory(data string) []*agentv1.HardwareComponent {
	blocks := parseLinuxCPUInfoBlocks(data)
	if len(blocks) == 0 {
		return nil
	}
	bySocket := make(map[string][]linuxCPUInfoBlock)
	order := make([]string, 0, 2)
	for _, block := range blocks {
		socket := firstNonEmptyHardware(block["physical id"], "0")
		if _, exists := bySocket[socket]; !exists {
			order = append(order, socket)
		}
		bySocket[socket] = append(bySocket[socket], block)
	}
	components := make([]*agentv1.HardwareComponent, 0, len(order))
	for _, socket := range order {
		group := bySocket[socket]
		first := group[0]
		physicalCores := make(map[string]bool)
		for _, block := range group {
			coreKey := firstNonEmptyHardware(block["core id"], block["processor"])
			physicalCores[coreKey] = true
		}
		name := firstNonEmptyHardware(first["model name"], first["Hardware"], first["Processor"], first["cpu"])
		if name == "" {
			name = "CPU"
		}
		properties := hardwareProperties()
		setHardwareProperty(properties, "socket", firstNonEmptyHardware(first["socket designation"], socket))
		setHardwareProperty(properties, "logical_cores", strconv.Itoa(len(group)))
		setHardwareProperty(properties, "physical_cores", strconv.Itoa(len(physicalCores)))
		setHardwareProperty(properties, "cpu_family", first["cpu family"])
		setHardwareProperty(properties, "model_number", first["model"])
		setHardwareProperty(properties, "stepping", first["stepping"])
		setHardwareProperty(properties, "current_clock_mhz", first["cpu MHz"])
		setHardwareProperty(properties, "cache", first["cache size"])
		setHardwareProperty(properties, "bogomips", first["bogomips"])
		setHardwareProperty(properties, "cpu_implementer", first["CPU implementer"])
		setHardwareProperty(properties, "cpu_architecture", first["CPU architecture"])
		setHardwareProperty(properties, "cpu_part", first["CPU part"])
		setHardwareProperty(properties, "cpu_revision", first["CPU revision"])
		setHardwareProperty(properties, "features", linuxCPUFeatureSummary(firstNonEmptyHardware(first["flags"], first["Features"])))
		vendor := firstNonEmptyHardware(first["vendor_id"], first["CPU implementer"])
		components = append(components, newHardwareComponent("cpu", name, vendor, name, "", socket, "", "internal", properties))
	}
	return components
}

func linuxMemorySizeBytes(size string) string {
	fields := strings.Fields(strings.TrimSpace(size))
	if len(fields) < 2 {
		return ""
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || value <= 0 {
		return ""
	}
	multiplier := float64(0)
	switch strings.ToLower(fields[1]) {
	case "kb", "kib":
		multiplier = 1024
	case "mb", "mib":
		multiplier = 1024 * 1024
	case "gb", "gib":
		multiplier = 1024 * 1024 * 1024
	case "tb", "tib":
		multiplier = 1024 * 1024 * 1024 * 1024
	}
	if multiplier == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(value*multiplier), 10)
}

func parseLinuxDMIDecodeMemory(output string) []*agentv1.HardwareComponent {
	components := make([]*agentv1.HardwareComponent, 0, 4)
	var current map[string]string
	inDevice := false
	flush := func() {
		if !inDevice || len(current) == 0 {
			current = nil
			inDevice = false
			return
		}
		size := current["Size"]
		lowerSize := strings.ToLower(size)
		if size == "" || strings.Contains(lowerSize, "no module") || strings.Contains(lowerSize, "not installed") || strings.Contains(lowerSize, "unknown") {
			current = nil
			inDevice = false
			return
		}
		properties := hardwareProperties()
		for key, value := range current {
			propertyKey := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(key), " ", "_"))
			setHardwareProperty(properties, propertyKey, value)
		}
		setHardwareProperty(properties, "capacity_bytes", linuxMemorySizeBytes(size))
		location := strings.TrimSpace(strings.TrimSpace(current["Bank Locator"]) + " " + strings.TrimSpace(current["Locator"]))
		partNumber := meaningfulLinuxHardwareValue(current["Part Number"])
		components = append(components, newHardwareComponent("memory_module", firstNonEmptyHardware(partNumber, "Módulo de memória"), meaningfulLinuxHardwareValue(current["Manufacturer"]), partNumber, meaningfulLinuxHardwareValue(current["Serial Number"]), location, "", "internal", properties))
		current = nil
		inDevice = false
	}
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			flush()
			if strings.TrimSpace(line) == "Memory Device" {
				inDevice = true
				current = make(map[string]string)
			}
			continue
		}
		if !inDevice {
			continue
		}
		key, value, found := strings.Cut(strings.TrimSpace(line), ":")
		if found {
			current[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	flush()
	return components
}

func addLinuxMemoryModules(ctx context.Context, components *[]*agentv1.HardwareComponent, missing []string) []string {
	output, err := runLinuxHardwareCommand(ctx, "dmidecode", "-t", "memory")
	if err != nil {
		return mergeMissingHardware(missing, "linux_dmidecode_memory")
	}
	modules := parseLinuxDMIDecodeMemory(output)
	if len(modules) == 0 {
		return mergeMissingHardware(missing, "linux_dmidecode_memory_no_modules")
	}
	*components = append(*components, modules...)
	return missing
}

func linuxBlockDeviceKind(name string) (string, bool) {
	switch {
	case strings.HasPrefix(name, "nvme"):
		return "nvme", true
	case strings.HasPrefix(name, "mmcblk"):
		return "emmc", true
	case strings.HasPrefix(name, "sd"):
		return "disk", true
	case strings.HasPrefix(name, "hd"):
		return "disk", true
	case strings.HasPrefix(name, "vd"):
		return "virtual_disk", true
	case strings.HasPrefix(name, "xvd"):
		return "virtual_disk", true
	case strings.HasPrefix(name, "sr"):
		return "optical_drive", true
	default:
		return "", false
	}
}

func addLinuxStorageHardware(components *[]*agentv1.HardwareComponent) {
	entries, err := os.ReadDir("/sys/block")
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		kind, include := linuxBlockDeviceKind(name)
		if !include {
			continue
		}
		base := filepath.Join("/sys/block", name)
		deviceDir := filepath.Join(base, "device")
		properties := hardwareProperties()
		setHardwareProperty(properties, "device_id", base)
		setHardwareProperty(properties, "sysfs_path", base)
		setHardwareProperty(properties, "device_path", "/dev/"+name)
		setHardwareProperty(properties, "kernel_name", name)
		setHardwareProperty(properties, "device_type", kind)
		if sectors, err := strconv.ParseUint(readLinuxHardwareFile(filepath.Join(base, "size")), 10, 64); err == nil && sectors > 0 {
			setHardwareProperty(properties, "size_bytes", strconv.FormatUint(sectors*512, 10))
		}
		setHardwareProperty(properties, "rotational", readLinuxHardwareFile(filepath.Join(base, "queue", "rotational")))
		setHardwareProperty(properties, "removable", readLinuxHardwareFile(filepath.Join(base, "removable")))
		setHardwareProperty(properties, "logical_block_size", readLinuxHardwareFile(filepath.Join(base, "queue", "logical_block_size")))
		setHardwareProperty(properties, "physical_block_size", readLinuxHardwareFile(filepath.Join(base, "queue", "physical_block_size")))
		model := meaningfulLinuxHardwareValue(readLinuxHardwareFile(filepath.Join(deviceDir, "model")))
		vendor := meaningfulLinuxHardwareValue(readLinuxHardwareFile(filepath.Join(deviceDir, "vendor")))
		serial := meaningfulLinuxHardwareValue(firstNonEmptyHardware(readLinuxHardwareFile(filepath.Join(deviceDir, "serial")), readLinuxHardwareFile(filepath.Join(deviceDir, "wwid"))))
		firmware := meaningfulLinuxHardwareValue(firstNonEmptyHardware(readLinuxHardwareFile(filepath.Join(deviceDir, "rev")), readLinuxHardwareFile(filepath.Join(deviceDir, "firmware_rev"))))
		setHardwareProperty(properties, "firmware_revision", firmware)
		realPath, _ := filepath.EvalSymlinks(base)
		connection := "internal"
		if strings.Contains(strings.ToLower(realPath), "usb") || readLinuxHardwareFile(filepath.Join(base, "removable")) == "1" {
			connection = "external_or_removable"
		}
		category := "storage_device"
		if kind == "optical_drive" {
			category = "optical_drive"
		}
		*components = append(*components, newHardwareComponent(category, firstNonEmptyHardware(model, "/dev/"+name), vendor, model, serial, "/dev/"+name, "", connection, properties))
	}
}

func linuxPCISlotFromDevicePath(realPath string) string {
	candidate := filepath.Base(filepath.Clean(realPath))
	if len(candidate) != len("0000:00:00.0") || candidate[4] != ':' || candidate[7] != ':' || candidate[10] != '.' {
		return ""
	}
	for index, char := range candidate {
		if index == 4 || index == 7 || index == 10 {
			continue
		}
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return ""
		}
	}
	return candidate
}

func linuxNetworkInterfaceIsVirtual(name string) bool {
	lower := strings.ToLower(name)
	virtualPrefixes := []string{"lo", "docker", "veth", "virbr", "br-", "vmnet", "tun", "tap", "zt", "tailscale", "wg", "vboxnet", "hyper-v"}
	for _, prefix := range virtualPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	_, err := os.Stat(filepath.Join("/sys/class/net", name, "device"))
	return err != nil
}

func addLinuxNetworkHardware(components *[]*agentv1.HardwareComponent) {
	entries, err := os.ReadDir("/sys/class/net")
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if linuxNetworkInterfaceIsVirtual(name) {
			continue
		}
		base := filepath.Join("/sys/class/net", name)
		properties := hardwareProperties()
		setHardwareProperty(properties, "interface_name", name)
		setHardwareProperty(properties, "mac_address", readLinuxHardwareFile(filepath.Join(base, "address")))
		setHardwareProperty(properties, "mtu", readLinuxHardwareFile(filepath.Join(base, "mtu")))
		setHardwareProperty(properties, "operstate", readLinuxHardwareFile(filepath.Join(base, "operstate")))
		setHardwareProperty(properties, "type", readLinuxHardwareFile(filepath.Join(base, "type")))
		if speed := readLinuxHardwareFile(filepath.Join(base, "speed")); speed != "" && !strings.HasPrefix(speed, "-") {
			setHardwareProperty(properties, "link_speed_mbps", speed)
		}
		setHardwareProperty(properties, "duplex", readLinuxHardwareFile(filepath.Join(base, "duplex")))
		if _, err := os.Stat(filepath.Join(base, "wireless")); err == nil {
			setHardwareProperty(properties, "wireless", "true")
		}
		devicePath := filepath.Join(base, "device")
		if realPath, err := filepath.EvalSymlinks(devicePath); err == nil {
			setHardwareProperty(properties, "sysfs_path", realPath)
			if slot := linuxPCISlotFromDevicePath(realPath); slot != "" {
				setHardwareProperty(properties, "device_id", "pci:"+slot)
			}
		}
		connection := "internal"
		if realDevice, err := filepath.EvalSymlinks(devicePath); err == nil && strings.Contains(strings.ToLower(realDevice), "usb") {
			connection = "usb"
		}
		*components = append(*components, newHardwareComponent("network_adapter", name, "", "", "", "", readLinuxHardwareFile(filepath.Join(base, "operstate")), connection, properties))
	}
}

type linuxPCIName struct {
	class  string
	vendor string
	device string
}

func splitLinuxLSPCIMachineLine(line string) []string {
	fields := make([]string, 0, 8)
	var current strings.Builder
	quoted := false
	flush := func() {
		fields = append(fields, current.String())
		current.Reset()
	}
	for _, char := range strings.TrimSpace(line) {
		switch {
		case char == '"':
			quoted = !quoted
		case char == ' ' && !quoted:
			if current.Len() > 0 {
				flush()
			}
		default:
			current.WriteRune(char)
		}
	}
	if current.Len() > 0 {
		flush()
	}
	return fields
}

func queryLinuxPCINames(ctx context.Context) (map[string]linuxPCIName, bool) {
	output, err := runLinuxHardwareCommand(ctx, "lspci", "-Dmm")
	if err != nil {
		return nil, false
	}
	result := make(map[string]linuxPCIName)
	for _, line := range strings.Split(output, "\n") {
		fields := splitLinuxLSPCIMachineLine(line)
		if len(fields) < 4 {
			continue
		}
		result[fields[0]] = linuxPCIName{class: fields[1], vendor: fields[2], device: fields[3]}
	}
	return result, true
}

func linuxPCICategory(classHex, name string) (string, bool) {
	classHex = strings.ToLower(strings.TrimSpace(classHex))
	lowerName := strings.ToLower(name)
	major := ""
	if len(classHex) >= 4 {
		major = classHex[2:4]
	}
	if strings.Contains(lowerName, "npu") || strings.Contains(lowerName, "neural") || strings.Contains(lowerName, "ai accelerator") {
		return "npu", true
	}
	switch major {
	case "03":
		return "gpu", true
	case "01":
		return "storage_controller", true
	case "02":
		return "network_adapter", true
	case "04":
		return "audio_device", true
	case "05":
		return "memory_controller", true
	case "06":
		return "bridge", true
	case "07":
		return "communication_controller", true
	case "08":
		return "system_peripheral", true
	case "09":
		return "input_controller", true
	case "0b":
		return "processor", true
	case "0c":
		if strings.HasPrefix(classHex, "0x0c03") {
			return "usb_controller", true
		}
		if strings.HasPrefix(classHex, "0x0c06") {
			return "storage_controller", true
		}
		return "serial_bus_controller", true
	case "0d":
		return "wireless_controller", true
	case "12":
		return "npu", true
	default:
		return "", false
	}
}

func addLinuxPCIHardware(ctx context.Context, components *[]*agentv1.HardwareComponent, missing []string) []string {
	entries, err := os.ReadDir("/sys/bus/pci/devices")
	if err != nil {
		return mergeMissingHardware(missing, "linux_sysfs_pci")
	}
	names, hasLSPCI := queryLinuxPCINames(ctx)
	if !hasLSPCI {
		missing = mergeMissingHardware(missing, "linux_pciutils_lspci")
	}
	for _, entry := range entries {
		slot := entry.Name()
		base := filepath.Join("/sys/bus/pci/devices", slot)
		classValue := readLinuxHardwareFile(filepath.Join(base, "class"))
		nameInfo := names[slot]
		category, include := linuxPCICategory(classValue, nameInfo.class+" "+nameInfo.device)
		if !include {
			continue
		}
		vendorID := readLinuxHardwareFile(filepath.Join(base, "vendor"))
		deviceID := readLinuxHardwareFile(filepath.Join(base, "device"))
		properties := hardwareProperties()
		setHardwareProperty(properties, "device_id", "pci:"+slot)
		setHardwareProperty(properties, "pci_slot", slot)
		setHardwareProperty(properties, "pci_class", classValue)
		setHardwareProperty(properties, "pci_class_name", nameInfo.class)
		setHardwareProperty(properties, "vendor_id", vendorID)
		setHardwareProperty(properties, "device_id_raw", deviceID)
		setHardwareProperty(properties, "subsystem_vendor", readLinuxHardwareFile(filepath.Join(base, "subsystem_vendor")))
		setHardwareProperty(properties, "subsystem_device", readLinuxHardwareFile(filepath.Join(base, "subsystem_device")))
		if driverLink, err := os.Readlink(filepath.Join(base, "driver")); err == nil {
			setHardwareProperty(properties, "driver", filepath.Base(driverLink))
		}
		vendor := firstNonEmptyHardware(nameInfo.vendor, linuxGpuVendorNames[strings.ToLower(vendorID)])
		model := firstNonEmptyHardware(nameInfo.device, deviceID)
		name := strings.TrimSpace(strings.TrimSpace(vendor + " " + model))
		if name == "" {
			name = firstNonEmptyHardware(nameInfo.class, "Dispositivo PCI")
		}
		*components = append(*components, newHardwareComponent(category, name, vendor, model, "", slot, "", "pci", properties))
	}
	return missing
}

func parseLinuxLSUSB(output string) map[string]string {
	result := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		idIndex := strings.Index(line, " ID ")
		if idIndex < 0 {
			continue
		}
		rest := line[idIndex+4:]
		id, name, found := strings.Cut(rest, " ")
		if !found || len(id) != 9 {
			continue
		}
		result[strings.ToLower(id)] = cleanHardwareValue(name)
	}
	return result
}

func addLinuxUSBHardware(ctx context.Context, components *[]*agentv1.HardwareComponent, missing []string) []string {
	entries, err := os.ReadDir("/sys/bus/usb/devices")
	if err != nil {
		return mergeMissingHardware(missing, "linux_sysfs_usb")
	}
	usbNames := map[string]string{}
	if output, err := runLinuxHardwareCommand(ctx, "lsusb"); err == nil {
		usbNames = parseLinuxLSUSB(output)
	}
	missingFriendlyNames := false
	for _, entry := range entries {
		base := filepath.Join("/sys/bus/usb/devices", entry.Name())
		vendorID := readLinuxHardwareFile(filepath.Join(base, "idVendor"))
		productID := readLinuxHardwareFile(filepath.Join(base, "idProduct"))
		if vendorID == "" || productID == "" {
			continue
		}
		properties := hardwareProperties()
		for _, pair := range [][2]string{{"busnum", "bus_number"}, {"devnum", "device_number"}, {"speed", "speed_mbps"}, {"bDeviceClass", "device_class"}, {"bDeviceSubClass", "device_subclass"}, {"bDeviceProtocol", "device_protocol"}, {"bcdDevice", "device_version"}, {"bMaxPower", "max_power"}} {
			setHardwareProperty(properties, pair[1], readLinuxHardwareFile(filepath.Join(base, pair[0])))
		}
		setHardwareProperty(properties, "vendor_id", vendorID)
		setHardwareProperty(properties, "product_id", productID)
		setHardwareProperty(properties, "sysfs_path", base)
		manufacturer := meaningfulLinuxHardwareValue(readLinuxHardwareFile(filepath.Join(base, "manufacturer")))
		product := meaningfulLinuxHardwareValue(readLinuxHardwareFile(filepath.Join(base, "product")))
		serial := meaningfulLinuxHardwareValue(readLinuxHardwareFile(filepath.Join(base, "serial")))
		lookupName := usbNames[strings.ToLower(vendorID+":"+productID)]
		if product == "" && lookupName != "" {
			product = lookupName
		}
		if product == "" && lookupName == "" {
			missingFriendlyNames = true
		}
		name := strings.TrimSpace(strings.TrimSpace(manufacturer + " " + product))
		if name == "" {
			name = "USB " + vendorID + ":" + productID
		}
		category := "usb_device"
		lowerProduct := strings.ToLower(product)
		switch {
		case strings.Contains(lowerProduct, "camera") || strings.Contains(lowerProduct, "webcam"):
			category = "camera"
		case strings.Contains(lowerProduct, "printer"):
			category = "printer"
		case strings.Contains(lowerProduct, "keyboard") || strings.Contains(lowerProduct, "mouse") || strings.Contains(lowerProduct, "touch"):
			category = "input_device"
		case strings.Contains(lowerProduct, "bluetooth"):
			category = "bluetooth_device"
		case strings.Contains(lowerProduct, "audio") || strings.Contains(lowerProduct, "headset") || strings.Contains(lowerProduct, "speaker") || strings.Contains(lowerProduct, "microphone"):
			category = "audio_device"
		}
		*components = append(*components, newHardwareComponent(category, name, manufacturer, product, serial, entry.Name(), "", "usb", properties))
	}
	if missingFriendlyNames {
		if _, err := exec.LookPath("lsusb"); err != nil {
			missing = mergeMissingHardware(missing, "linux_usbutils_lsusb")
		}
	}
	return missing
}

func addLinuxInputHardware(components *[]*agentv1.HardwareComponent) {
	entries, err := os.ReadDir("/sys/class/input")
	if err != nil {
		return
	}
	seen := make(map[string]bool)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "input") {
			continue
		}
		base := filepath.Join("/sys/class/input", name)
		deviceName := meaningfulLinuxHardwareValue(readLinuxHardwareFile(filepath.Join(base, "name")))
		if deviceName == "" {
			continue
		}
		physical := readLinuxHardwareFile(filepath.Join(base, "phys"))
		key := strings.ToLower(deviceName + "|" + physical)
		if seen[key] {
			continue
		}
		seen[key] = true
		properties := hardwareProperties()
		setHardwareProperty(properties, "physical_path", physical)
		setHardwareProperty(properties, "sysfs_path", base)
		if realPath, err := filepath.EvalSymlinks(base); err == nil {
			lower := strings.ToLower(realPath)
			switch {
			case strings.Contains(lower, "usb"):
				setHardwareProperty(properties, "bus", "usb")
			case strings.Contains(lower, "bluetooth"):
				setHardwareProperty(properties, "bus", "bluetooth")
			case strings.Contains(lower, "serio"):
				setHardwareProperty(properties, "bus", "serio")
			case strings.Contains(lower, "i2c"):
				setHardwareProperty(properties, "bus", "i2c")
			case strings.Contains(lower, "platform"):
				setHardwareProperty(properties, "bus", "platform")
			}
		}
		setHardwareProperty(properties, "device_id", strings.ToLower(deviceName+"|"+physical))
		*components = append(*components, newHardwareComponent("input_device", deviceName, "", "", "", physical, "", firstNonEmptyHardware(properties["bus"], "internal"), properties))
	}
}

func addLinuxDisplayHardware(components *[]*agentv1.HardwareComponent) {
	entries, err := os.ReadDir("/sys/class/drm")
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.Contains(name, "-") {
			continue
		}
		base := filepath.Join("/sys/class/drm", name)
		if readLinuxHardwareFile(filepath.Join(base, "status")) != "connected" {
			continue
		}
		properties := hardwareProperties()
		setHardwareProperty(properties, "connector", name)
		setHardwareProperty(properties, "sysfs_path", base)
		setHardwareProperty(properties, "device_id", strings.ToLower(base))
		setHardwareProperty(properties, "enabled", readLinuxHardwareFile(filepath.Join(base, "enabled")))
		if modesData, err := os.ReadFile(filepath.Join(base, "modes")); err == nil {
			modesContent := strings.TrimSpace(string(modesData))
			if width, height, ok := parseLinuxModeLine(strings.Split(modesContent, "\n")[0]); ok {
				setHardwareProperty(properties, "resolution_width", strconv.FormatUint(uint64(width), 10))
				setHardwareProperty(properties, "resolution_height", strconv.FormatUint(uint64(height), 10))
			}
		}
		connector := strings.ToLower(displayConnectorName(name))
		connection := "external"
		if strings.HasPrefix(connector, "edp") || strings.HasPrefix(connector, "lvds") || strings.HasPrefix(connector, "dsi") {
			connection = "internal"
		}
		*components = append(*components, newHardwareComponent("display", displayConnectorName(name), "", "", "", name, "connected", connection, properties))
	}
}

func parseLinuxSoundCards(data string) [][2]string {
	cards := make([][2]string, 0, 2)
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "---") {
			continue
		}
		if len(line) > 2 && line[1] == ' ' && line[0] >= '0' && line[0] <= '9' {
			rest := strings.TrimSpace(line[2:])
			if bracket := strings.Index(rest, "["); bracket >= 0 {
				rest = strings.TrimSpace(rest[:bracket])
			}
			if rest != "" {
				cards = append(cards, [2]string{string(line[0]), rest})
			}
		}
	}
	return cards
}

func addLinuxAudioHardware(components *[]*agentv1.HardwareComponent) {
	data, err := os.ReadFile("/proc/asound/cards")
	if err != nil {
		return
	}
	for _, card := range parseLinuxSoundCards(string(data)) {
		properties := hardwareProperties()
		setHardwareProperty(properties, "card_index", card[0])
		*components = append(*components, newHardwareComponent("audio_device", card[1], "", "", "", "alsa:"+card[0], "", "internal", properties))
	}
}

func addLinuxBatteryHardware(components *[]*agentv1.HardwareComponent) {
	entries, err := os.ReadDir("/sys/class/power_supply")
	if err != nil {
		return
	}
	for _, entry := range entries {
		base := filepath.Join("/sys/class/power_supply", entry.Name())
		if !strings.EqualFold(readLinuxHardwareFile(filepath.Join(base, "type")), "battery") {
			continue
		}
		properties := hardwareProperties()
		for _, pair := range [][2]string{{"technology", "chemistry"}, {"status", "status_detail"}, {"present", "present"}, {"capacity", "charge_remaining_percent"}, {"capacity_level", "capacity_level"}, {"cycle_count", "cycle_count"}, {"voltage_min_design", "design_voltage_microvolts"}, {"voltage_now", "current_voltage_microvolts"}, {"energy_full_design", "design_energy_microwh"}, {"energy_full", "full_charge_energy_microwh"}, {"energy_now", "current_energy_microwh"}, {"charge_full_design", "design_charge_microamperehours"}, {"charge_full", "full_charge_microamperehours"}, {"charge_now", "current_charge_microamperehours"}, {"manufacturer", "manufacturer_detail"}, {"model_name", "model_name"}, {"serial_number", "serial_number_detail"}} {
			setHardwareProperty(properties, pair[1], readLinuxHardwareFile(filepath.Join(base, pair[0])))
		}
		setHardwareProperty(properties, "sysfs_path", base)
		model := meaningfulLinuxHardwareValue(readLinuxHardwareFile(filepath.Join(base, "model_name")))
		*components = append(*components, newHardwareComponent("battery", firstNonEmptyHardware(model, entry.Name()), meaningfulLinuxHardwareValue(readLinuxHardwareFile(filepath.Join(base, "manufacturer"))), model, meaningfulLinuxHardwareValue(readLinuxHardwareFile(filepath.Join(base, "serial_number"))), entry.Name(), readLinuxHardwareFile(filepath.Join(base, "status")), "internal", properties))
	}
}

func addLinuxTPMHardware(components *[]*agentv1.HardwareComponent) {
	entries, err := os.ReadDir("/sys/class/tpm")
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "tpm") {
			continue
		}
		base := filepath.Join("/sys/class/tpm", entry.Name())
		properties := hardwareProperties()
		setHardwareProperty(properties, "sysfs_path", base)
		setHardwareProperty(properties, "tpm_version", readLinuxHardwareFile(filepath.Join(base, "tpm_version_major")))
		name := "TPM"
		if version := readLinuxHardwareFile(filepath.Join(base, "tpm_version_major")); version != "" {
			name += " " + version
		}
		*components = append(*components, newHardwareComponent("tpm", name, "", "", "", entry.Name(), "", "internal", properties))
	}
}

func buildLinuxHardwareInventory(ctx context.Context) *agentv1.HardwareInventory {
	components := make([]*agentv1.HardwareComponent, 0, 96)
	missing := make([]string, 0, 8)
	missing = addLinuxDMIComponents(&components, missing)
	if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		components = append(components, parseLinuxCPUInfoInventory(string(data))...)
	} else {
		missing = mergeMissingHardware(missing, "linux_proc_cpuinfo")
	}
	missing = addLinuxMemoryModules(ctx, &components, missing)
	addLinuxStorageHardware(&components)
	addLinuxNetworkHardware(&components)
	missing = addLinuxPCIHardware(ctx, &components, missing)
	missing = addLinuxUSBHardware(ctx, &components, missing)
	addLinuxDisplayHardware(&components)
	addLinuxInputHardware(&components)
	addLinuxAudioHardware(&components)
	addLinuxBatteryHardware(&components)
	addLinuxTPMHardware(&components)
	if len(components) == 0 {
		missing = mergeMissingHardware(missing, "linux_hardware_sysfs")
	}
	return finishHardwareInventory(components, missing, time.Now().UnixMilli())
}

func (cache *linuxHardwareCache) collect(ctx context.Context) *agentv1.HardwareInventory {
	cache.mu.Lock()
	if cache.report != nil && time.Since(cache.collectedAt) < linuxHardwareCacheTTL {
		report := cache.report
		cache.mu.Unlock()
		return report
	}
	cache.mu.Unlock()

	collectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	report := buildLinuxHardwareInventory(collectCtx)
	cancel()
	if report.CollectionState == "unavailable" && len(report.MissingSources) == 0 {
		report.MissingSources = []string{"linux_hardware"}
	}

	cache.mu.Lock()
	cache.report = report
	cache.collectedAt = time.Now()
	cache.mu.Unlock()
	return report
}
