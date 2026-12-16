//go:build windows

package inventory

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const (
	windowsHardwareCacheTTL  = 6 * time.Hour
	windowsHardwareQueryTime = 20 * time.Second
)

var windowsWMIDatePattern = regexp.MustCompile(`^/Date\((-?\d+)\)/$`)

const windowsHardwareScript = `
$ErrorActionPreference = 'SilentlyContinue'
$script:queryErrors = New-Object System.Collections.ArrayList
function Get-CimRows {
    param(
        [string]$ClassName,
        [string[]]$Properties,
        [string]$Namespace = 'root\cimv2'
    )
    try {
        $instances = @(Get-CimInstance -ClassName $ClassName -Namespace $Namespace -Property $Properties -ErrorAction Stop)
        return @($instances | Select-Object -Property $Properties)
    } catch {
        [void]$script:queryErrors.Add("$Namespace/$ClassName")
        return @()
    }
}
$result = [ordered]@{
    computerSystems = @(Get-CimRows 'Win32_ComputerSystem' @('Manufacturer','Model','SystemType','SystemFamily','SystemSKUNumber','TotalPhysicalMemory'))
    computerSystemProducts = @(Get-CimRows 'Win32_ComputerSystemProduct' @('Name','Vendor','Version','UUID','IdentifyingNumber','SKUNumber'))
    systemEnclosures = @(Get-CimRows 'Win32_SystemEnclosure' @('Manufacturer','Model','Version','SerialNumber','SMBIOSAssetTag','ChassisTypes','SecurityStatus','LockPresent'))
    biosRows = @(Get-CimRows 'Win32_BIOS' @('Manufacturer','Name','Version','SMBIOSBIOSVersion','ReleaseDate','SerialNumber','SMBIOSMajorVersion','SMBIOSMinorVersion','EmbeddedControllerMajorVersion','EmbeddedControllerMinorVersion'))
    baseBoards = @(Get-CimRows 'Win32_BaseBoard' @('Manufacturer','Product','Version','SerialNumber','HostingBoard','Removable','Replaceable','PoweredOn','Tag'))
    processors = @(Get-CimRows 'Win32_Processor' @('Name','Manufacturer','SocketDesignation','ProcessorId','NumberOfCores','NumberOfLogicalProcessors','MaxClockSpeed','CurrentClockSpeed','L2CacheSize','L3CacheSize','DataWidth','AddressWidth','Architecture','VirtualizationFirmwareEnabled','SecondLevelAddressTranslationExtensions'))
    physicalMemory = @(Get-CimRows 'Win32_PhysicalMemory' @('BankLabel','DeviceLocator','Manufacturer','PartNumber','SerialNumber','Capacity','Speed','ConfiguredClockSpeed','ConfiguredVoltage','SMBIOSMemoryType','MemoryType','FormFactor','DataWidth','TotalWidth','InterleavePosition','PositionInRow'))
    videoControllers = @(Get-CimRows 'Win32_VideoController' @('Name','AdapterCompatibility','AdapterRAM','DriverVersion','DriverDate','PNPDeviceID','VideoProcessor','CurrentHorizontalResolution','CurrentVerticalResolution','CurrentRefreshRate','MaxRefreshRate','VideoModeDescription','Status'))
    networkAdapters = @(Get-CimRows 'Win32_NetworkAdapter' @('Name','Manufacturer','MACAddress','NetConnectionID','NetConnectionStatus','Speed','AdapterType','PhysicalAdapter','PNPDeviceID','InterfaceIndex','NetEnabled','ServiceName','Status'))
    diskDrives = @(Get-CimRows 'Win32_DiskDrive' @('Model','Manufacturer','InterfaceType','MediaType','SerialNumber','Size','FirmwareRevision','Partitions','PNPDeviceID','Status','BytesPerSector','SCSIBus','SCSILogicalUnit','SCSIPort','SCSITargetId'))
    soundDevices = @(Get-CimRows 'Win32_SoundDevice' @('Name','Manufacturer','Status','DeviceID','PNPDeviceID','ProductName'))
    printers = @(Get-CimRows 'Win32_Printer' @('Name','DriverName','PortName','Local','Network','Shared','Default','PrinterStatus','WorkOffline','PNPDeviceID','Status'))
    desktopMonitors = @(Get-CimRows 'Win32_DesktopMonitor' @('Name','MonitorManufacturer','MonitorType','ScreenWidth','ScreenHeight','PNPDeviceID','Status'))
    cdromDrives = @(Get-CimRows 'Win32_CDROMDrive' @('Name','Manufacturer','Drive','MediaType','SerialNumber','Status','PNPDeviceID','VolumeName'))
    batteries = @(Get-CimRows 'Win32_Battery' @('Name','Chemistry','DesignCapacity','FullChargeCapacity','DesignVoltage','EstimatedChargeRemaining','Status','PNPDeviceID','DeviceID'))
    portableBatteries = @(Get-CimRows 'Win32_PortableBattery' @('Name','Chemistry','DesignCapacity','FullChargeCapacity','DesignVoltage','EstimatedChargeRemaining','Status','PNPDeviceID','DeviceID','Location'))
    tpmRows = @(Get-CimRows 'Win32_Tpm' @('SpecVersion','ManufacturerId','ManufacturerVersion','ManufacturerVersionInfo','IsEnabled','IsActivated','IsOwned','PhysicalPresenceVersionInfo') 'root\cimv2\Security\MicrosoftTpm')
    pnpEntities = @(Get-CimRows 'Win32_PnPEntity' @('Name','Manufacturer','PNPClass','DeviceID','PNPDeviceID','Status','Service','Present','ConfigManagerErrorCode'))
    queryErrors = @($script:queryErrors | ForEach-Object { [string]$_ })
}
$result | ConvertTo-Json -Depth 5 -Compress
`

type windowsHardwareCache struct {
	mu          sync.Mutex
	report      *agentv1.HardwareInventory
	collectedAt time.Time
}

type windowsHardwareRow map[string]any

type windowsHardwareData struct {
	rows        map[string][]windowsHardwareRow
	queryErrors []string
}

func decodeWindowsHardwareRows(raw json.RawMessage) ([]windowsHardwareRow, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	var rows []windowsHardwareRow
	if err := json.Unmarshal(trimmed, &rows); err == nil {
		return rows, nil
	}
	var row windowsHardwareRow
	if err := json.Unmarshal(trimmed, &row); err != nil {
		return nil, err
	}
	if len(row) == 0 {
		return nil, nil
	}
	return []windowsHardwareRow{row}, nil
}

func parseWindowsHardwareJSON(data []byte) (windowsHardwareData, error) {
	var encoded map[string]json.RawMessage
	if err := json.Unmarshal(data, &encoded); err != nil {
		return windowsHardwareData{}, err
	}
	result := windowsHardwareData{rows: make(map[string][]windowsHardwareRow, len(encoded))}
	for key, raw := range encoded {
		if key == "queryErrors" {
			var values []string
			if err := json.Unmarshal(raw, &values); err == nil {
				result.queryErrors = values
			} else {
				var single string
				if err := json.Unmarshal(raw, &single); err == nil && single != "" {
					result.queryErrors = []string{single}
				}
			}
			continue
		}
		rows, err := decodeWindowsHardwareRows(raw)
		if err != nil {
			return windowsHardwareData{}, fmt.Errorf("decodificar %s: %w", key, err)
		}
		result.rows[key] = rows
	}
	return result, nil
}

func windowsHardwareString(row windowsHardwareRow, key string) string {
	value, ok := row[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		text := cleanHardwareValue(typed)
		if match := windowsWMIDatePattern.FindStringSubmatch(text); len(match) == 2 {
			if milliseconds, err := strconv.ParseInt(match[1], 10, 64); err == nil {
				return time.UnixMilli(milliseconds).UTC().Format("2006-01-02")
			}
		}
		return text
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := windowsHardwareString(windowsHardwareRow{"value": item}, "value"); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, ", ")
	default:
		return cleanHardwareValue(fmt.Sprint(typed))
	}
}

func windowsHardwareBool(row windowsHardwareRow, key string) bool {
	value, ok := row[key]
	if !ok || value == nil {
		return false
	}
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(typed, "true")
	case float64:
		return typed != 0
	default:
		return false
	}
}

func windowsRowProperties(row windowsHardwareRow, omit map[string]bool, rename map[string]string) map[string]string {
	properties := hardwareProperties()
	keys := make([]string, 0, len(row))
	for key := range row {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if omit != nil && omit[key] {
			continue
		}
		propertyKey := key
		if rename != nil && rename[key] != "" {
			propertyKey = rename[key]
		}
		setHardwareProperty(properties, propertyKey, windowsHardwareString(row, key))
	}
	return properties
}

func windowsHardwareDeviceID(row windowsHardwareRow) string {
	for _, key := range []string{"PNPDeviceID", "DeviceID"} {
		if value := windowsHardwareString(row, key); value != "" {
			return value
		}
	}
	return ""
}

func markWindowsHardwareID(seen map[string]bool, row windowsHardwareRow) {
	if id := windowsHardwareDeviceID(row); id != "" {
		seen[strings.ToUpper(id)] = true
	}
}

func appendWindowsRowComponent(components *[]*agentv1.HardwareComponent, seenIDs map[string]bool, row windowsHardwareRow, category, name, manufacturer, model, serial, location, status, connection string, omit map[string]bool, rename map[string]string, decorate func(map[string]string)) {
	properties := windowsRowProperties(row, omit, rename)
	if id := windowsHardwareDeviceID(row); id != "" {
		properties["device_id"] = id
	}
	if decorate != nil {
		decorate(properties)
	}
	*components = append(*components, newHardwareComponent(category, name, manufacturer, model, serial, location, status, connection, properties))
	markWindowsHardwareID(seenIDs, row)
}

func windowsMemoryType(value string) string {
	code, err := strconv.Atoi(value)
	if err != nil {
		return value
	}
	switch code {
	case 20:
		return "DDR"
	case 21:
		return "DDR2"
	case 22:
		return "DDR2 FB-DIMM"
	case 24:
		return "DDR3"
	case 26:
		return "DDR4"
	case 34:
		return "DDR5"
	default:
		return ""
	}
}

func windowsMemoryFormFactor(value string) string {
	code, err := strconv.Atoi(value)
	if err != nil {
		return value
	}
	switch code {
	case 8:
		return "DIMM"
	case 12:
		return "SO-DIMM"
	case 13:
		return "Micro-DIMM"
	case 14:
		return "FB-DIMM"
	default:
		return ""
	}
}

func windowsProcessorArchitecture(value string) string {
	switch value {
	case "0":
		return "x86"
	case "1":
		return "MIPS"
	case "2":
		return "Alpha"
	case "3":
		return "PowerPC"
	case "5":
		return "ARM"
	case "6":
		return "IA-64"
	case "9":
		return "x64"
	case "12":
		return "ARM64"
	default:
		return ""
	}
}

func windowsNetworkStatus(value string) string {
	switch value {
	case "0":
		return "disconnected"
	case "1":
		return "connecting"
	case "2":
		return "connected"
	case "3":
		return "disconnecting"
	case "4":
		return "hardware_not_present"
	case "5":
		return "hardware_disabled"
	case "6":
		return "hardware_malfunction"
	case "7":
		return "media_disconnected"
	case "8":
		return "authenticating"
	case "9":
		return "authentication_succeeded"
	case "10":
		return "authentication_failed"
	case "11":
		return "invalid_address"
	case "12":
		return "credentials_required"
	default:
		return ""
	}
}

func windowsChassisForm(value string) string {
	first, _, _ := strings.Cut(value, ",")
	switch strings.TrimSpace(first) {
	case "8", "9", "10", "11", "12", "13", "14", "30", "31", "32":
		return "portable"
	case "3", "4", "5", "6", "7", "15", "16":
		return "desktop"
	case "17", "23", "28":
		return "server/rack"
	case "29", "34", "35", "36":
		return "tablet/mobile"
	default:
		return ""
	}
}

func windowsBatteryChemistry(value string) string {
	switch value {
	case "1":
		return "other"
	case "2":
		return "unknown"
	case "3":
		return "lead_acid"
	case "4":
		return "nickel_cadmium"
	case "5":
		return "nickel_metal_hydride"
	case "6":
		return "lithium_ion"
	case "7":
		return "zinc_air"
	case "8":
		return "lithium_polymer"
	default:
		return ""
	}
}

func windowsPNPConnection(deviceID string) string {
	upper := strings.ToUpper(deviceID)
	switch {
	case strings.HasPrefix(upper, "USB\\"), strings.HasPrefix(upper, "USBSTOR\\"):
		return "usb"
	case strings.HasPrefix(upper, "HID\\"):
		return "hid"
	case strings.HasPrefix(upper, "BTH\\"), strings.HasPrefix(upper, "BTHENUM\\"):
		return "bluetooth"
	case strings.HasPrefix(upper, "PCI\\"):
		return "pci"
	case strings.HasPrefix(upper, "ACPI\\"):
		return "acpi/internal"
	case strings.HasPrefix(upper, "SCSI\\"):
		return "scsi"
	case strings.HasPrefix(upper, "ROOT\\"):
		return "firmware/system"
	case strings.HasPrefix(upper, "SWD\\"):
		return "software"
	default:
		return "internal"
	}
}

func windowsPNPClassify(pnpClass, name, deviceID string) (string, bool) {
	class := strings.ToLower(strings.TrimSpace(pnpClass))
	lowerName := strings.ToLower(name)
	upperID := strings.ToUpper(deviceID)
	switch class {
	case "softwarecomponent", "printqueue", "volume", "volumesnapshot", "wpd", "swd", "ucmucsiacpiclient":
		return "", false
	}
	if strings.Contains(upperID, `ROOT\SWD\`) || strings.HasPrefix(upperID, `SWD\`) || strings.HasPrefix(upperID, `SW\`) || strings.HasPrefix(upperID, `ROOT\MEDIA\`) || strings.HasPrefix(upperID, `BTHLEDEVICE\`) || strings.HasPrefix(upperID, `BTHENUM\{`) {
		return "", false
	}
	if strings.HasPrefix(upperID, `USB\VID_`) && strings.Contains(upperID, `&MI_`) {
		return "", false
	}
	if strings.Contains(lowerName, "npu") || strings.Contains(lowerName, "ai boost") || strings.Contains(lowerName, "neural") || class == "computeaccelerator" {
		return "npu", true
	}
	switch class {
	case "system":
		return "system_device", true
	case "computer", "processor":
		return "", false
	case "memory":
		return "memory_controller", true
	case "display":
		return "gpu", true
	case "monitor":
		return "display", true
	case "usb", "usbdevice":
		return "usb_device", true
	case "hidclass":
		if strings.Contains(lowerName, "keyboard") || strings.Contains(lowerName, "mouse") || strings.Contains(lowerName, "touch pad") || strings.Contains(lowerName, "touchpad") || strings.Contains(lowerName, "pen") {
			return "input_device", true
		}
		return "usb_device", true
	case "keyboard", "mouse":
		return "input_device", true
	case "media":
		if strings.Contains(lowerName, "camera") || strings.Contains(lowerName, "webcam") {
			return "camera", true
		}
		return "audio_device", true
	case "camera", "image":
		return "camera", true
	case "sensor", "proximity":
		return "sensor", true
	case "printer":
		return "printer", true
	case "bluetooth":
		return "bluetooth_device", true
	case "biometric":
		return "biometric_device", true
	case "smartcard", "smartcardreader":
		return "smartcard_reader", true
	case "modem":
		return "modem", true
	case "net":
		return "network_adapter", true
	case "diskdrive":
		return "storage_device", true
	case "cdrom":
		return "optical_drive", true
	case "tapedrive":
		return "tape_drive", true
	case "battery":
		return "battery", true
	case "securitydevices":
		return "tpm", true
	case "firmware":
		return "firmware", true
	case "scsiadapter", "hdc":
		return "storage_controller", true
	default:
		return "", false
	}
}

func buildWindowsHardwareInventory(data windowsHardwareData, collectedAtMs int64) *agentv1.HardwareInventory {
	components := make([]*agentv1.HardwareComponent, 0, 128)
	seenIDs := make(map[string]bool, 192)
	missing := make([]string, 0, len(data.queryErrors))
	for _, source := range data.queryErrors {
		missing = mergeMissingHardware(missing, "windows_cim:"+source)
	}

	for _, row := range data.rows["computerSystemProducts"] {
		appendWindowsRowComponent(&components, seenIDs, row, "system", windowsHardwareString(row, "Name"), windowsHardwareString(row, "Vendor"), windowsHardwareString(row, "Version"), windowsHardwareString(row, "IdentifyingNumber"), "", "", "internal",
			map[string]bool{"Name": true, "Vendor": true, "Version": true, "IdentifyingNumber": true},
			map[string]string{"SKUNumber": "sku", "Family": "family"}, func(properties map[string]string) {
				setHardwareProperty(properties, "uuid", windowsHardwareString(row, "UUID"))
			})
	}
	if len(data.rows["computerSystemProducts"]) == 0 {
		for _, row := range data.rows["computerSystems"] {
			appendWindowsRowComponent(&components, seenIDs, row, "system", windowsHardwareString(row, "Model"), windowsHardwareString(row, "Manufacturer"), "", "", "", "", "internal",
				map[string]bool{"Model": true, "Manufacturer": true},
				map[string]string{"TotalPhysicalMemory": "total_physical_memory_bytes", "SystemSKUNumber": "system_sku", "SystemFamily": "system_family", "SystemType": "system_type"}, nil)
		}
	}
	for _, row := range data.rows["systemEnclosures"] {
		appendWindowsRowComponent(&components, seenIDs, row, "chassis", firstNonEmptyHardware(windowsHardwareString(row, "Model"), "Chassis do sistema"), windowsHardwareString(row, "Manufacturer"), windowsHardwareString(row, "Model"), windowsHardwareString(row, "SerialNumber"), "", "", "internal",
			map[string]bool{"Manufacturer": true, "Model": true, "SerialNumber": true},
			map[string]string{"SMBIOSAssetTag": "asset_tag"}, func(properties map[string]string) {
				setHardwareProperty(properties, "chassis_form", windowsChassisForm(windowsHardwareString(row, "ChassisTypes")))
				setHardwareProperty(properties, "chassis_types_raw", windowsHardwareString(row, "ChassisTypes"))
			})
	}
	for _, row := range data.rows["biosRows"] {
		appendWindowsRowComponent(&components, seenIDs, row, "bios", firstNonEmptyHardware(windowsHardwareString(row, "Name"), "BIOS/UEFI"), windowsHardwareString(row, "Manufacturer"), windowsHardwareString(row, "SMBIOSBIOSVersion"), windowsHardwareString(row, "SerialNumber"), "", "", "internal",
			map[string]bool{"Manufacturer": true, "Name": true, "SMBIOSBIOSVersion": true, "SerialNumber": true},
			map[string]string{"ReleaseDate": "release_date", "SMBIOSMajorVersion": "smbios_major_version", "SMBIOSMinorVersion": "smbios_minor_version", "EmbeddedControllerMajorVersion": "embedded_controller_major_version", "EmbeddedControllerMinorVersion": "embedded_controller_minor_version"}, nil)
	}
	for _, row := range data.rows["baseBoards"] {
		appendWindowsRowComponent(&components, seenIDs, row, "baseboard", firstNonEmptyHardware(windowsHardwareString(row, "Product"), "Placa-mãe"), windowsHardwareString(row, "Manufacturer"), windowsHardwareString(row, "Product"), windowsHardwareString(row, "SerialNumber"), "", "", "internal",
			map[string]bool{"Manufacturer": true, "Product": true, "SerialNumber": true}, map[string]string{"Tag": "tag"}, nil)
	}
	for _, row := range data.rows["processors"] {
		appendWindowsRowComponent(&components, seenIDs, row, "cpu", windowsHardwareString(row, "Name"), windowsHardwareString(row, "Manufacturer"), windowsHardwareString(row, "Name"), "", windowsHardwareString(row, "SocketDesignation"), "", "internal",
			map[string]bool{"Name": true, "Manufacturer": true, "SocketDesignation": true},
			map[string]string{"SocketDesignation": "socket", "NumberOfCores": "physical_cores", "NumberOfLogicalProcessors": "logical_cores", "MaxClockSpeed": "max_clock_mhz", "CurrentClockSpeed": "current_clock_mhz", "L2CacheSize": "l2_cache_kib", "L3CacheSize": "l3_cache_kib", "DataWidth": "data_width_bits", "AddressWidth": "address_width_bits", "VirtualizationFirmwareEnabled": "virtualization_firmware_enabled", "SecondLevelAddressTranslationExtensions": "second_level_address_translation"},
			func(properties map[string]string) {
				setHardwareProperty(properties, "architecture", windowsProcessorArchitecture(windowsHardwareString(row, "Architecture")))
			})
	}
	for _, row := range data.rows["physicalMemory"] {
		location := strings.TrimSpace(strings.TrimSpace(windowsHardwareString(row, "BankLabel")) + " " + strings.TrimSpace(windowsHardwareString(row, "DeviceLocator")))
		appendWindowsRowComponent(&components, seenIDs, row, "memory_module", firstNonEmptyHardware(windowsHardwareString(row, "PartNumber"), "Módulo de memória"), windowsHardwareString(row, "Manufacturer"), windowsHardwareString(row, "PartNumber"), windowsHardwareString(row, "SerialNumber"), location, "", "internal",
			map[string]bool{"Manufacturer": true, "PartNumber": true, "SerialNumber": true, "BankLabel": true, "DeviceLocator": true},
			map[string]string{"Capacity": "capacity_bytes", "Speed": "speed_mt_s", "ConfiguredClockSpeed": "configured_speed_mt_s", "ConfiguredVoltage": "configured_voltage_millivolts", "DataWidth": "data_width_bits", "TotalWidth": "total_width_bits", "PositionInRow": "position_in_row", "InterleavePosition": "interleave_position"},
			func(properties map[string]string) {
				setHardwareProperty(properties, "bank", windowsHardwareString(row, "BankLabel"))
				setHardwareProperty(properties, "slot", windowsHardwareString(row, "DeviceLocator"))
				setHardwareProperty(properties, "memory_type", firstNonEmptyHardware(windowsMemoryType(windowsHardwareString(row, "SMBIOSMemoryType")), windowsMemoryType(windowsHardwareString(row, "MemoryType"))))
				setHardwareProperty(properties, "form_factor", windowsMemoryFormFactor(windowsHardwareString(row, "FormFactor")))
			})
	}
	for _, row := range data.rows["videoControllers"] {
		category := "gpu"
		lowerName := strings.ToLower(windowsHardwareString(row, "Name"))
		if strings.Contains(lowerName, "npu") || strings.Contains(lowerName, "ai boost") || strings.Contains(lowerName, "neural") {
			category = "npu"
		}
		appendWindowsRowComponent(&components, seenIDs, row, category, windowsHardwareString(row, "Name"), windowsHardwareString(row, "AdapterCompatibility"), windowsHardwareString(row, "VideoProcessor"), "", "", windowsHardwareString(row, "Status"), "pci/internal",
			map[string]bool{"Name": true, "AdapterCompatibility": true, "VideoProcessor": true, "Status": true},
			map[string]string{"AdapterRAM": "video_memory_bytes", "DriverVersion": "driver_version", "DriverDate": "driver_date", "CurrentHorizontalResolution": "current_resolution_width", "CurrentVerticalResolution": "current_resolution_height", "CurrentRefreshRate": "current_refresh_hz", "MaxRefreshRate": "max_refresh_hz", "VideoModeDescription": "video_mode"}, nil)
	}
	for _, row := range data.rows["networkAdapters"] {
		if !windowsHardwareBool(row, "PhysicalAdapter") {
			continue
		}
		status := firstNonEmptyHardware(windowsNetworkStatus(windowsHardwareString(row, "NetConnectionStatus")), windowsHardwareString(row, "Status"))
		appendWindowsRowComponent(&components, seenIDs, row, "network_adapter", windowsHardwareString(row, "Name"), windowsHardwareString(row, "Manufacturer"), "", "", windowsHardwareString(row, "NetConnectionID"), status, "internal",
			map[string]bool{"Name": true, "Manufacturer": true, "NetConnectionID": true, "NetConnectionStatus": true, "Status": true},
			map[string]string{"MACAddress": "mac_address", "NetConnectionID": "connection_name", "Speed": "link_speed_bits_per_sec", "AdapterType": "adapter_type", "InterfaceIndex": "interface_index", "ServiceName": "driver_service"},
			func(properties map[string]string) {
				setHardwareProperty(properties, "net_enabled", windowsHardwareString(row, "NetEnabled"))
			})
	}
	for _, row := range data.rows["diskDrives"] {
		appendWindowsRowComponent(&components, seenIDs, row, "storage_device", firstNonEmptyHardware(windowsHardwareString(row, "Model"), "Dispositivo de armazenamento"), windowsHardwareString(row, "Manufacturer"), windowsHardwareString(row, "Model"), windowsHardwareString(row, "SerialNumber"), "", windowsHardwareString(row, "Status"), windowsHardwareString(row, "InterfaceType"),
			map[string]bool{"Model": true, "Manufacturer": true, "SerialNumber": true, "Status": true},
			map[string]string{"Size": "size_bytes", "FirmwareRevision": "firmware_revision", "InterfaceType": "interface_type", "MediaType": "media_type", "BytesPerSector": "bytes_per_sector", "Partitions": "partition_count"}, nil)
	}
	for _, row := range data.rows["soundDevices"] {
		appendWindowsRowComponent(&components, seenIDs, row, "audio_device", firstNonEmptyHardware(windowsHardwareString(row, "ProductName"), windowsHardwareString(row, "Name")), windowsHardwareString(row, "Manufacturer"), windowsHardwareString(row, "ProductName"), "", "", windowsHardwareString(row, "Status"), "internal",
			map[string]bool{"Name": true, "ProductName": true, "Manufacturer": true, "Status": true}, nil, nil)
	}
	for _, row := range data.rows["printers"] {
		appendWindowsRowComponent(&components, seenIDs, row, "printer", windowsHardwareString(row, "Name"), "", windowsHardwareString(row, "DriverName"), "", windowsHardwareString(row, "PortName"), windowsHardwareString(row, "Status"), "external",
			map[string]bool{"Name": true, "DriverName": true, "PortName": true, "Status": true},
			map[string]string{"DriverName": "driver_name", "PrinterStatus": "printer_status"}, nil)
	}
	for _, row := range data.rows["desktopMonitors"] {
		appendWindowsRowComponent(&components, seenIDs, row, "display", windowsHardwareString(row, "Name"), windowsHardwareString(row, "MonitorManufacturer"), windowsHardwareString(row, "MonitorType"), "", "", windowsHardwareString(row, "Status"), "external",
			map[string]bool{"Name": true, "MonitorManufacturer": true, "MonitorType": true, "Status": true},
			map[string]string{"ScreenWidth": "resolution_width", "ScreenHeight": "resolution_height"}, nil)
	}
	for _, row := range data.rows["cdromDrives"] {
		appendWindowsRowComponent(&components, seenIDs, row, "optical_drive", firstNonEmptyHardware(windowsHardwareString(row, "Name"), "Unidade óptica"), windowsHardwareString(row, "Manufacturer"), windowsHardwareString(row, "MediaType"), windowsHardwareString(row, "SerialNumber"), windowsHardwareString(row, "Drive"), windowsHardwareString(row, "Status"), "internal",
			map[string]bool{"Name": true, "Manufacturer": true, "MediaType": true, "SerialNumber": true, "Drive": true, "Status": true}, nil, nil)
	}
	for _, key := range []string{"batteries", "portableBatteries"} {
		for _, row := range data.rows[key] {
			appendWindowsRowComponent(&components, seenIDs, row, "battery", firstNonEmptyHardware(windowsHardwareString(row, "Name"), "Bateria"), windowsHardwareString(row, "Manufacturer"), "", "", windowsHardwareString(row, "Location"), windowsHardwareString(row, "Status"), "internal",
				map[string]bool{"Name": true, "Manufacturer": true, "Status": true, "Location": true},
				map[string]string{"DesignCapacity": "design_capacity_mwh", "FullChargeCapacity": "full_charge_capacity_mwh", "DesignVoltage": "design_voltage_millivolts", "EstimatedChargeRemaining": "charge_remaining_percent"},
				func(properties map[string]string) {
					setHardwareProperty(properties, "chemistry", windowsBatteryChemistry(windowsHardwareString(row, "Chemistry")))
				})
		}
	}
	for _, row := range data.rows["tpmRows"] {
		name := firstNonEmptyHardware("TPM "+windowsHardwareString(row, "SpecVersion"), "TPM")
		components = append(components, newHardwareComponent("tpm", name, "", windowsHardwareString(row, "ManufacturerVersionInfo"), "", "", windowsHardwareString(row, "IsEnabled"), "internal",
			windowsRowProperties(row, nil, map[string]string{"SpecVersion": "spec_version", "ManufacturerId": "manufacturer_id", "ManufacturerVersion": "manufacturer_version", "ManufacturerVersionInfo": "manufacturer_version_info", "IsEnabled": "enabled", "IsActivated": "activated", "IsOwned": "owned"})))
	}

	for _, row := range data.rows["pnpEntities"] {
		deviceID := windowsHardwareDeviceID(row)
		if deviceID != "" && seenIDs[strings.ToUpper(deviceID)] {
			continue
		}
		category, include := windowsPNPClassify(windowsHardwareString(row, "PNPClass"), windowsHardwareString(row, "Name"), deviceID)
		if !include {
			continue
		}
		appendWindowsRowComponent(&components, seenIDs, row, category, firstNonEmptyHardware(windowsHardwareString(row, "Name"), windowsHardwareString(row, "PNPClass")), windowsHardwareString(row, "Manufacturer"), "", "", windowsHardwareString(row, "LocationInformation"), windowsHardwareString(row, "Status"), windowsPNPConnection(deviceID),
			map[string]bool{"Name": true, "Manufacturer": true, "PNPClass": true, "Status": true, "LocationInformation": true},
			map[string]string{"PNPClass": "pnp_class", "Service": "driver_service", "ConfigManagerErrorCode": "config_manager_error_code", "Present": "present"}, nil)
	}

	return finishHardwareInventory(components, missing, collectedAtMs)
}

func encodePowerShellCommand(script string) string {
	encodedUTF16 := utf16.Encode([]rune(script))
	bytesUTF16 := make([]byte, 0, len(encodedUTF16)*2)
	for _, value := range encodedUTF16 {
		bytesUTF16 = append(bytesUTF16, byte(value), byte(value>>8))
	}
	return base64.StdEncoding.EncodeToString(bytesUTF16)
}

func queryWindowsHardware(ctx context.Context) (*agentv1.HardwareInventory, error) {
	queryCtx, cancel := context.WithTimeout(ctx, windowsHardwareQueryTime)
	defer cancel()
	executable, err := exec.LookPath("powershell.exe")
	if err != nil {
		executable = "powershell.exe"
	}
	command := exec.CommandContext(queryCtx, executable, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePowerShellCommand(windowsHardwareScript))
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if stderr.Len() > 0 {
			return nil, fmt.Errorf("consultar inventário WMI/CIM: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
		return nil, fmt.Errorf("consultar inventário WMI/CIM: %w", err)
	}
	data, err := parseWindowsHardwareJSON(stdout.Bytes())
	if err != nil {
		return nil, fmt.Errorf("interpretar inventário WMI/CIM: %w", err)
	}
	return buildWindowsHardwareInventory(data, time.Now().UnixMilli()), nil
}

func (cache *windowsHardwareCache) collect(ctx context.Context) *agentv1.HardwareInventory {
	cache.mu.Lock()
	if cache.report != nil && time.Since(cache.collectedAt) < windowsHardwareCacheTTL {
		report := cache.report
		cache.mu.Unlock()
		return report
	}
	cache.mu.Unlock()

	report, err := queryWindowsHardware(ctx)
	if err != nil {
		report = &agentv1.HardwareInventory{CollectedAtMs: time.Now().UnixMilli(), CollectionState: "unavailable", MissingSources: []string{"windows_cim"}}
	}

	cache.mu.Lock()
	cache.report = report
	cache.collectedAt = time.Now()
	cache.mu.Unlock()
	return report
}
