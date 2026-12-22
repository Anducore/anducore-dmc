//go:build windows

package platform

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DisplayTopology é a geometria operacional de um monitor ativo no desktop
// virtual do Windows. DeviceName é o nome GDI/DXGI da topologia corrente
// (\\.\DISPLAYn), válido para validação de sessão, mas não uma identidade
// física permanente do monitor.
type DisplayTopology struct {
	DeviceName            string
	Name                  string
	X                     int32
	Y                     int32
	Width                 uint32
	Height                uint32
	RefreshRateMillihertz uint32
	Primary               bool
	DPIX                  uint32
	DPIY                  uint32
	ScalePercent          uint32
	DisplayOrientation    uint32
}

// DisplayRegion é a região autorizada de captura/input. AllVirtual indica o
// desktop virtual inteiro; caso contrário a região pertence ao monitor
// identificado por DeviceName.
type DisplayRegion struct {
	Selection  string
	DeviceName string
	Name       string
	X          int32
	Y          int32
	Width      int32
	Height     int32
	Primary    bool
	AllVirtual bool
}

var (
	displayUser32                    = windows.NewLazySystemDLL("user32.dll")
	procDisplayEnumDevices           = displayUser32.NewProc("EnumDisplayDevicesW")
	procDisplayEnumSettings          = displayUser32.NewProc("EnumDisplaySettingsW")
	procDisplayGetSystemMetrics      = displayUser32.NewProc("GetSystemMetrics")
	procDisplayMonitorFromPoint      = displayUser32.NewProc("MonitorFromPoint")
	displayShcore                    = windows.NewLazySystemDLL("shcore.dll")
	procDisplayGetDpiForMonitor      = displayShcore.NewProc("GetDpiForMonitor")
	procDisplayGetScaleFactorMonitor = displayShcore.NewProc("GetScaleFactorForMonitor")
)

const (
	displayDeviceActiveFlag  = 0x1
	displayDevicePrimaryFlag = 0x4
	enumCurrentDisplayMode   = 0xFFFFFFFF
	monitorDefaultToNearest  = 0x2

	displayDevModeSize                   = 220
	displayDevModeSizeOffset             = 68
	displayDevModePositionXOffset        = 76
	displayDevModePositionYOffset        = 80
	displayDevModeOrientationOffset      = 84
	displayDevModePelsWidthOffset        = 172
	displayDevModePelsHeightOffset       = 176
	displayDevModeDisplayFrequencyOffset = 184
	displayDevModeBufferSize             = 512
)

type displayDeviceAdapter struct {
	Cb           uint32
	DeviceName   [32]uint16
	DeviceString [128]uint16
	StateFlags   uint32
	DeviceID     [128]uint16
	DeviceKey    [128]uint16
}

func enumDisplayDevice(adapter *uint16, index uint32, device *displayDeviceAdapter, flags uint32) bool {
	device.Cb = uint32(unsafe.Sizeof(*device))
	result, _, _ := procDisplayEnumDevices.Call(
		uintptr(unsafe.Pointer(adapter)),
		uintptr(index),
		uintptr(unsafe.Pointer(device)),
		uintptr(flags),
	)
	return result != 0
}

func displayDeviceNamePtr(value string) *uint16 {
	if value == "" {
		return nil
	}
	pointer, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return nil
	}
	return pointer
}

type displayModeGeometry struct {
	X           int32
	Y           int32
	Width       uint32
	Height      uint32
	Frequency   uint32
	Orientation uint32
}

func enumDisplayModeGeometry(deviceName string) (displayModeGeometry, bool) {
	buffer := make([]byte, displayDevModeBufferSize)
	size := uint16(displayDevModeSize)
	buffer[displayDevModeSizeOffset] = byte(size)
	buffer[displayDevModeSizeOffset+1] = byte(size >> 8)
	namePtr := displayDeviceNamePtr(deviceName)
	result, _, _ := procDisplayEnumSettings.Call(
		uintptr(unsafe.Pointer(namePtr)),
		uintptr(enumCurrentDisplayMode),
		uintptr(unsafe.Pointer(&buffer[0])),
	)
	if result == 0 {
		return displayModeGeometry{}, false
	}
	readU32 := func(offset int) uint32 {
		return uint32(buffer[offset]) | uint32(buffer[offset+1])<<8 | uint32(buffer[offset+2])<<16 | uint32(buffer[offset+3])<<24
	}
	return displayModeGeometry{
		X:           int32(readU32(displayDevModePositionXOffset)),
		Y:           int32(readU32(displayDevModePositionYOffset)),
		Width:       readU32(displayDevModePelsWidthOffset),
		Height:      readU32(displayDevModePelsHeightOffset),
		Frequency:   readU32(displayDevModeDisplayFrequencyOffset),
		Orientation: readU32(displayDevModeOrientationOffset),
	}, true
}

func displaySystemMetric(index int32) int32 {
	result, _, _ := procDisplayGetSystemMetrics.Call(uintptr(index))
	return int32(result)
}

func displayDPI(x, y int32) (uint32, uint32, uint32) {
	// MonitorFromPoint recebe POINT por valor em um registrador de 64 bits:
	// X no DWORD inferior e Y no superior. GetScaleFactorForMonitor informa a
	// escala configurada mesmo quando o processo de inventário ainda não é
	// DPI-aware; derivar DPI dessa escala evita reportar 96/100% falsamente.
	point := uintptr(uint32(x)) | (uintptr(uint32(y)) << 32)
	monitor, _, _ := procDisplayMonitorFromPoint.Call(point, uintptr(monitorDefaultToNearest))
	if monitor == 0 {
		return 0, 0, 0
	}
	var scale uint32
	result, _, _ := procDisplayGetScaleFactorMonitor.Call(monitor, uintptr(unsafe.Pointer(&scale)))
	if result == 0 && scale != 0 {
		dpi := scale * 96 / 100
		return dpi, dpi, scale
	}
	var dpiX, dpiY uint32
	result, _, _ = procDisplayGetDpiForMonitor.Call(
		monitor,
		0, // MDT_EFFECTIVE_DPI
		uintptr(unsafe.Pointer(&dpiX)),
		uintptr(unsafe.Pointer(&dpiY)),
	)
	if result != 0 {
		return 0, 0, 0
	}
	scale = 0
	if dpiX != 0 {
		scale = (dpiX*100 + 48) / 96
	}
	return dpiX, dpiY, scale
}

// EnumerateDisplays enumera monitores ativos por GDI, incluindo posição no
// desktop virtual. Funciona também em contexto de serviço porque reflete os
// dispositivos de display do sistema, não a janela visível da sessão atual.
func EnumerateDisplays() []DisplayTopology {
	displays := make([]DisplayTopology, 0, 2)
	for index := uint32(0); ; index++ {
		var adapter displayDeviceAdapter
		if !enumDisplayDevice(nil, index, &adapter, 0) {
			break
		}
		if adapter.StateFlags&displayDeviceActiveFlag == 0 {
			continue
		}
		deviceName := windows.UTF16ToString(adapter.DeviceName[:])
		mode, _ := enumDisplayModeGeometry(deviceName)
		name := windows.UTF16ToString(adapter.DeviceString[:])
		var monitor displayDeviceAdapter
		if enumDisplayDevice(displayDeviceNamePtr(deviceName), 0, &monitor, 0) {
			if monitorName := windows.UTF16ToString(monitor.DeviceString[:]); monitorName != "" {
				name = monitorName
			}
		}
		centerX := mode.X + int32(mode.Width/2)
		centerY := mode.Y + int32(mode.Height/2)
		dpiX, dpiY, scale := displayDPI(centerX, centerY)
		displays = append(displays, DisplayTopology{
			DeviceName:            deviceName,
			Name:                  name,
			X:                     mode.X,
			Y:                     mode.Y,
			Width:                 mode.Width,
			Height:                mode.Height,
			RefreshRateMillihertz: mode.Frequency * 1000,
			Primary:               adapter.StateFlags&displayDevicePrimaryFlag != 0,
			DPIX:                  dpiX,
			DPIY:                  dpiY,
			ScalePercent:          scale,
			DisplayOrientation:    mode.Orientation,
		})
	}
	return displays
}

func canonicalDisplayDeviceName(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func topologyRegion(selection string, display DisplayTopology) DisplayRegion {
	return DisplayRegion{
		Selection:  selection,
		DeviceName: display.DeviceName,
		Name:       display.Name,
		X:          display.X,
		Y:          display.Y,
		Width:      int32(display.Width),
		Height:     int32(display.Height),
		Primary:    display.Primary,
	}
}

// ResolveDisplaySelection valida a seleção contra a topologia viva do sistema.
// selection vazio/primary escolhe o monitor primário; all usa a área virtual
// completa; outros valores precisam corresponder a um DeviceName ativo.
func ResolveDisplaySelection(selection string) (DisplayRegion, error) {
	selection = strings.TrimSpace(selection)
	displays := EnumerateDisplays()
	if len(displays) == 0 {
		return DisplayRegion{}, fmt.Errorf("nenhum monitor ativo foi encontrado na topologia do Windows")
	}
	if selection == "" || strings.EqualFold(selection, "primary") {
		for _, display := range displays {
			if display.Primary {
				if display.Width == 0 || display.Height == 0 {
					return DisplayRegion{}, fmt.Errorf("o monitor primário %s não expôs dimensões válidas", display.DeviceName)
				}
				return topologyRegion("primary", display), nil
			}
		}
		return DisplayRegion{}, fmt.Errorf("nenhum monitor primário ativo foi encontrado")
	}
	if strings.EqualFold(selection, "all") {
		// A área virtual é a união retangular dos monitores ativos. Calcular
		// pela topologia — em vez de GetSystemMetrics no processo chamador —
		// mantém o resultado em pixels reais mesmo quando o serviço de
		// inventário/cursor não tem awareness DPI; os helpers de captura são
		// DPI-aware e chegam exatamente à mesma geometria.
		minX, minY := displays[0].X, displays[0].Y
		maxX, maxY := minX+int32(displays[0].Width), minY+int32(displays[0].Height)
		for _, display := range displays[1:] {
			if display.X < minX {
				minX = display.X
			}
			if display.Y < minY {
				minY = display.Y
			}
			if right := display.X + int32(display.Width); right > maxX {
				maxX = right
			}
			if bottom := display.Y + int32(display.Height); bottom > maxY {
				maxY = bottom
			}
		}
		x, y, width, height := minX, minY, maxX-minX, maxY-minY
		if width <= 0 || height <= 0 {
			return DisplayRegion{}, fmt.Errorf("não foi possível determinar a área virtual completa do desktop")
		}
		return DisplayRegion{Selection: "all", Name: "Todos os monitores", X: x, Y: y, Width: width, Height: height, AllVirtual: true}, nil
	}

	wanted := canonicalDisplayDeviceName(selection)
	for _, display := range displays {
		if canonicalDisplayDeviceName(display.DeviceName) == wanted {
			if display.Width == 0 || display.Height == 0 {
				return DisplayRegion{}, fmt.Errorf("o monitor %s não expôs dimensões válidas", display.DeviceName)
			}
			return topologyRegion(display.DeviceName, display), nil
		}
	}
	return DisplayRegion{}, fmt.Errorf("o monitor %s não existe na topologia atual", selection)
}
