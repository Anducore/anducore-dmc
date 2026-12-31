//go:build linux

package inventory

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func readSysfsTrimmed(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// linuxBlockParent devolve o dispositivo de bloco pai de uma partição ou do
// próprio dispositivo: sda1 → sda, nvme0n1p2 → nvme0n1, mmcblk0p1 → mmcblk0.
func linuxBlockParent(source string) string {
	name := strings.TrimPrefix(source, "/dev/")
	if name == source {
		return ""
	}
	if strings.HasPrefix(name, "nvme") || strings.HasPrefix(name, "mmcblk") {
		if index := strings.LastIndex(name, "p"); index > 0 {
			candidate := name[:index]
			if _, err := strconv.Atoi(name[index+1:]); err == nil {
				return candidate
			}
		}
		return name
	}
	trimmed := strings.TrimRight(name, "0123456789")
	if trimmed != name {
		return trimmed
	}
	return name
}

func linuxStorageMediaType(device, rotational string, busType string) string {
	if strings.HasPrefix(device, "nvme") {
		return "nvme"
	}
	if strings.HasPrefix(device, "mmcblk") {
		return "emmc"
	}
	if busType == "usb" || busType == "mmc" {
		return "other"
	}
	switch rotational {
	case "0":
		return "ssd"
	case "1":
		return "hdd"
	}
	return "unknown"
}

func linuxBusType(sysfsDevicePath, device string) string {
	if strings.HasPrefix(device, "nvme") {
		return "nvme"
	}
	if strings.HasPrefix(device, "mmcblk") {
		return "mmc"
	}
	resolved, err := filepath.EvalSymlinks(sysfsDevicePath)
	if err != nil {
		return "unknown"
	}
	lower := strings.ToLower(resolved)
	switch {
	case strings.Contains(lower, "/usb"):
		return "usb"
	case strings.Contains(lower, "ata"):
		return "sata"
	default:
		return "unknown"
	}
}

// collectLinuxStorageDevices enumera dispositivos de bloco físicos em
// /sys/block e faz o mapeamento de melhor esforço para os pontos de montagem.
func collectLinuxStorageDevices() []*agentv1.StorageDeviceInventory {
	entries, err := os.ReadDir("/sys/block")
	if err != nil {
		return nil
	}
	mounts := map[string][]string{}
	if data, err := os.ReadFile("/proc/mounts"); err == nil {
		for _, mount := range parseLinuxMounts(string(data)) {
			parent := linuxBlockParent(mount[0])
			if parent == "" {
				continue
			}
			if !containsString(mounts[parent], mount[1]) {
				mounts[parent] = append(mounts[parent], mount[1])
			}
		}
	}
	devices := make([]*agentv1.StorageDeviceInventory, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "dm-") || strings.HasPrefix(name, "zram") {
			continue
		}
		base := filepath.Join("/sys/block", name)
		rotational := readSysfsTrimmed(filepath.Join(base, "queue", "rotational"))
		model := strings.Join(strings.Fields(readSysfsTrimmed(filepath.Join(base, "device", "model"))), " ")
		if model == "" {
			model = name
		}
		sizeBytes := uint64(0)
		if sectors, err := strconv.ParseUint(readSysfsTrimmed(filepath.Join(base, "size")), 10, 64); err == nil {
			sizeBytes = sectors * 512
		}
		busType := linuxBusType(filepath.Join(base, "device"), name)
		mountPoints := mounts[name]
		sort.Strings(mountPoints)
		devices = append(devices, &agentv1.StorageDeviceInventory{
			Name:        model,
			DevicePath:  "/dev/" + name,
			MediaType:   linuxStorageMediaType(name, rotational, busType),
			BusType:     busType,
			SizeBytes:   sizeBytes,
			MountPoints: mountPoints,
		})
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].DevicePath < devices[j].DevicePath })
	return devices
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
