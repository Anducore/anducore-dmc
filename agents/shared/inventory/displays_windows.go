//go:build windows

package inventory

import (
	"unsafe"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
)

var (
	user32DLL               = windows.NewLazySystemDLL("user32.dll")
	procEnumDisplayDevices  = user32DLL.NewProc("EnumDisplayDevicesW")
	procEnumDisplaySettings = user32DLL.NewProc("EnumDisplaySettingsW")
)

const (
	displayDeviceActive  = 0x1
	displayDevicePrimary = 0x4
	enumCurrentSettings  = 0xFFFFFFFF
)

type displayDevice struct {
	Cb           uint32
	DeviceName   [32]uint16
	DeviceString [128]uint16
	StateFlags   uint32
	DeviceID     [128]uint16
	DeviceKey    [128]uint16
}

// devModeSize é o tamanho clássico aceito pelo EnumDisplaySettingsW. Os
// deslocamentos de PelsWidth/PelsHeight/DisplayFrequency foram verificados
// empiricamente contra o buffer retornado pela API: a estrutura DEVMODEW usa
// empacotamento legado apertado que não corresponde ao alinhamento padrão de
// struct em Go ou C, então a leitura é feita em buffer cru por deslocamento.
const (
	devModeSize                   = 220
	devModeSizeOffset             = 68
	devModePelsWidthOffset        = 172
	devModePelsHeightOffset       = 176
	devModeDisplayFrequencyOffset = 184
	devModeBufferSize             = 512
)

func enumDisplayDevices(adapter *uint16, index uint32, device *displayDevice, flags uint32) bool {
	device.Cb = uint32(unsafe.Sizeof(*device))
	result, _, _ := procEnumDisplayDevices.Call(
		uintptr(unsafe.Pointer(adapter)),
		uintptr(index),
		uintptr(unsafe.Pointer(device)),
		uintptr(flags),
	)
	return result != 0
}

func enumDisplaySettings(deviceName *uint16, mode uint32) (width, height, frequency uint32, ok bool) {
	buffer := make([]byte, devModeBufferSize)
	size := uint16(devModeSize)
	buffer[devModeSizeOffset] = byte(size)
	buffer[devModeSizeOffset+1] = byte(size >> 8)
	result, _, _ := procEnumDisplaySettings.Call(
		uintptr(unsafe.Pointer(deviceName)),
		uintptr(mode),
		uintptr(unsafe.Pointer(&buffer[0])),
	)
	if result == 0 {
		return 0, 0, 0, false
	}
	readU32 := func(offset int) uint32 {
		return uint32(buffer[offset]) | uint32(buffer[offset+1])<<8 | uint32(buffer[offset+2])<<16 | uint32(buffer[offset+3])<<24
	}
	return readU32(devModePelsWidthOffset), readU32(devModePelsHeightOffset), readU32(devModeDisplayFrequencyOffset), true
}

func utf16EmptyOrNil(value string) *uint16 {
	if value == "" {
		return nil
	}
	pointer, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return nil
	}
	return pointer
}

// collectWindowsDisplays enumera telas ativas pelas APIs GDI, que refletem os
// monitores físicos mesmo em contexto de serviço. Sistemas headless ou sessões
// remotas sem console físico simplesmente retornam lista vazia.
func collectWindowsDisplays() []*agentv1.DisplayInventory {
	displays := make([]*agentv1.DisplayInventory, 0, 2)
	for index := uint32(0); ; index++ {
		var adapter displayDevice
		if !enumDisplayDevices(nil, index, &adapter, 0) {
			break
		}
		if adapter.StateFlags&displayDeviceActive == 0 {
			continue
		}
		deviceName := windows.UTF16ToString(adapter.DeviceName[:])
		var width, height, frequency uint32
		if w, h, f, ok := enumDisplaySettings(utf16EmptyOrNil(deviceName), enumCurrentSettings); ok {
			width = w
			height = h
			frequency = f
		}
		// Nome amigável do monitor conectado ao adaptador, quando exposto.
		name := windows.UTF16ToString(adapter.DeviceString[:])
		var monitor displayDevice
		if enumDisplayDevices(utf16EmptyOrNil(deviceName), 0, &monitor, 0) {
			if monitorName := windows.UTF16ToString(monitor.DeviceString[:]); monitorName != "" {
				name = monitorName
			}
		}
		displays = append(displays, &agentv1.DisplayInventory{
			Name:                  name,
			ResolutionWidth:       width,
			ResolutionHeight:      height,
			RefreshRateMillihertz: frequency * 1000,
			Primary:               adapter.StateFlags&displayDevicePrimary != 0,
			State:                 "connected",
		})
	}
	return displays
}
