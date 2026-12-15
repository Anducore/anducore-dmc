//go:build windows

package inventory

import (
	"fmt"
	"sort"
	"strings"
	"unsafe"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
)

const (
	ioctlStorageQueryProperty       = 0x2D1400
	ioctlVolumeGetVolumeDiskExtents = 0x560000
	ioctlDiskGetLengthInfo          = 0x7405C

	storageDeviceProperty    = 0
	storageDeviceSeekPenalty = 7
	propertyStandardQuery    = 0

	busTypeScsi  = 1
	busTypeAtapi = 2
	busTypeAta   = 3
	busTypeUsb   = 7
	busTypeSas   = 0xA
	busTypeSata  = 0xB
	busTypeSd    = 0xC
	busTypeMmc   = 0xD
	busTypeNvme  = 0x11
)

type storageQueryPropertyInput struct {
	PropertyId uint32
	QueryType  uint32
	Additional [1]byte
}

type storageDeviceDescriptor struct {
	Version               uint32
	Size                  uint32
	DeviceType            byte
	DeviceTypeModifier    byte
	RemovableMedia        byte
	CommandQueueing       byte
	BusType               uint32
	VendorIdOffset        uint32
	ProductIdOffset       uint32
	ProductRevisionOffset uint32
	SerialNumberOffset    uint32
	RawBytes              [1024]byte
}

type deviceSeekPenaltyDescriptor struct {
	Version           uint32
	Size              uint32
	IncursSeekPenalty byte
}

type diskExtent struct {
	DiskNumber     uint32
	StartingOffset int64
	ExtentLength   int64
}

type volumeDiskExtents struct {
	NumberOfDiskExtents uint32
	Extents             [64]diskExtent
}

func openWindowsDevice(path string) (windows.Handle, error) {
	pathPointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	handle, err := windows.CreateFile(pathPointer, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return windows.InvalidHandle, err
	}
	return handle, nil
}

func queryStorageProperty(handle windows.Handle, property uint32, output unsafe.Pointer, outputSize uint32) error {
	input := storageQueryPropertyInput{PropertyId: property, QueryType: propertyStandardQuery}
	var returned uint32
	return windows.DeviceIoControl(handle, ioctlStorageQueryProperty, (*byte)(unsafe.Pointer(&input)), uint32(unsafe.Sizeof(input)), (*byte)(output), outputSize, &returned, nil)
}

func cStringAt(data []byte, offset uint32) string {
	if offset == 0 || int(offset) >= len(data) {
		return ""
	}
	end := int(offset)
	for end < len(data) && data[end] != 0 {
		end++
	}
	return strings.TrimSpace(string(data[offset:end]))
}

func windowsBusTypeName(busType uint32) string {
	switch busType {
	case busTypeScsi:
		return "scsi"
	case busTypeAtapi, busTypeAta:
		return "ata"
	case busTypeUsb:
		return "usb"
	case busTypeSas:
		return "sas"
	case busTypeSata:
		return "sata"
	case busTypeSd:
		return "sd"
	case busTypeMmc:
		return "mmc"
	case busTypeNvme:
		return "nvme"
	default:
		return "unknown"
	}
}

func windowsMediaType(busType uint32, seekPenaltyKnown bool, incursSeekPenalty bool) string {
	switch busType {
	case busTypeNvme:
		return "nvme"
	case busTypeMmc:
		return "emmc"
	case busTypeSd:
		return "other"
	}
	if seekPenaltyKnown {
		if incursSeekPenalty {
			return "hdd"
		}
		return "ssd"
	}
	return "unknown"
}

// volumeDiskNumbers retorna o mapa de número de disco físico para pontos de
// montagem no formato raiz (ex.: `C:\`).
func volumeDiskNumbers() map[uint32][]string {
	result := map[uint32][]string{}
	roots, err := logicalDriveRoots()
	if err != nil {
		return result
	}
	for _, root := range roots {
		rootPointer, err := windows.UTF16PtrFromString(root)
		if err != nil || windows.GetDriveType(rootPointer) != windows.DRIVE_FIXED {
			continue
		}
		volumePath := `\.\` + strings.TrimSuffix(root, `\`)
		handle, err := openWindowsDevice(volumePath)
		if err != nil {
			continue
		}
		var extents volumeDiskExtents
		var returned uint32
		callErr := windows.DeviceIoControl(handle, ioctlVolumeGetVolumeDiskExtents, nil, 0, (*byte)(unsafe.Pointer(&extents)), uint32(unsafe.Sizeof(extents)), &returned, nil)
		windows.CloseHandle(handle)
		if callErr != nil {
			continue
		}
		count := int(extents.NumberOfDiskExtents)
		if count > len(extents.Extents) {
			count = len(extents.Extents)
		}
		for index := 0; index < count; index++ {
			number := extents.Extents[index].DiskNumber
			result[number] = append(result[number], root)
		}
	}
	return result
}

func collectWindowsStorageDevices() []*agentv1.StorageDeviceInventory {
	mountsByDisk := volumeDiskNumbers()
	devices := make([]*agentv1.StorageDeviceInventory, 0, 4)
	for number := 0; number < 32; number++ {
		path := fmt.Sprintf(`\.\PhysicalDrive%d`, number)
		handle, err := openWindowsDevice(path)
		if err != nil {
			continue
		}
		var descriptor storageDeviceDescriptor
		descriptorErr := queryStorageProperty(handle, storageDeviceProperty, unsafe.Pointer(&descriptor), uint32(unsafe.Sizeof(descriptor)))
		var seek deviceSeekPenaltyDescriptor
		seekKnown := queryStorageProperty(handle, storageDeviceSeekPenalty, unsafe.Pointer(&seek), uint32(unsafe.Sizeof(seek))) == nil
		var lengthInfo struct{ Length int64 }
		var returned uint32
		sizeBytes := uint64(0)
		if err := windows.DeviceIoControl(handle, ioctlDiskGetLengthInfo, nil, 0, (*byte)(unsafe.Pointer(&lengthInfo)), uint32(unsafe.Sizeof(lengthInfo)), &returned, nil); err == nil && lengthInfo.Length > 0 {
			sizeBytes = uint64(lengthInfo.Length)
		}
		windows.CloseHandle(handle)
		if descriptorErr != nil {
			continue
		}
		rawBytes := descriptor.RawBytes[:]
		vendor := cStringAt(rawBytes, descriptor.VendorIdOffset-uint32(unsafe.Offsetof(descriptor.RawBytes)))
		product := cStringAt(rawBytes, descriptor.ProductIdOffset-uint32(unsafe.Offsetof(descriptor.RawBytes)))
		name := strings.Join(strings.Fields(strings.TrimSpace(vendor+" "+product)), " ")
		busType := descriptor.BusType
		mediaType := windowsMediaType(busType, seekKnown, seek.IncursSeekPenalty != 0)
		mounts := mountsByDisk[uint32(number)]
		sort.Strings(mounts)
		devices = append(devices, &agentv1.StorageDeviceInventory{
			Name:        name,
			DevicePath:  path,
			MediaType:   mediaType,
			BusType:     windowsBusTypeName(busType),
			SizeBytes:   sizeBytes,
			MountPoints: mounts,
		})
	}
	return devices
}
