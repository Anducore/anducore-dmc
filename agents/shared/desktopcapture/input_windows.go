//go:build windows

package desktopcapture

import (
	"encoding/binary"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Injeção de input remoto na sessão gráfica via SendInput — porte Go da
// implementação Rust do helper H.264 (agents/windows/stream-h264/src/input.rs),
// com a mesma semântica: coordenadas normalizadas em [0,1] da imagem entregue
// convertidas para o espaço virtual do desktop, compensação de SM_SWAPBUTTON
// e teclas por scan code PS/2 set 1. O pipeline jpeg-tiles captura a área
// virtual inteira, então a geometria de referência é o próprio desktop
// virtual — lido a cada evento, sem estado compartilhado.

var (
	inputUser32               = windows.NewLazySystemDLL("user32.dll")
	procSendInput             = inputUser32.NewProc("SendInput")
	procInputGetSystemMetrics = inputUser32.NewProc("GetSystemMetrics")
	procOpenDesktop           = inputUser32.NewProc("OpenDesktopW")
	procInputCloseDesktop     = inputUser32.NewProc("CloseDesktop")
	procFindWindow            = inputUser32.NewProc("FindWindowW")
	procPostMessage           = inputUser32.NewProc("PostMessageW")
	procInputSetThreadDesktop = inputUser32.NewProc("SetThreadDesktop")
)

const (
	inputTypeMouse    = 0
	inputTypeKeyboard = 1

	mouseeventfMove        = 0x0001
	mouseeventfLeftDown    = 0x0002
	mouseeventfLeftUp      = 0x0004
	mouseeventfRightDown   = 0x0008
	mouseeventfRightUp     = 0x0010
	mouseeventfMiddleDown  = 0x0020
	mouseeventfMiddleUp    = 0x0040
	mouseeventfWheel       = 0x0800
	mouseeventfHWheel      = 0x1000
	mouseeventfVirtualDesk = 0x4000
	mouseeventfAbsolute    = 0x8000

	keyeventfExtendedKey = 0x0001
	keyeventfKeyUp       = 0x0002
	keyeventfScancode    = 0x0008

	smSwapButton = 23

	wmHotkey    = 0x0312
	vkDelete    = 0x2E
	modAlt      = 0x0001
	modControl  = 0x0002
	hwndBroadcast = 0xFFFF
)

func inputSystemMetric(index int32) int32 {
	result, _, _ := procInputGetSystemMetrics.Call(uintptr(index))
	return int32(result)
}

// inputLayout x64: INPUT tem 40 bytes — type u32 no offset 0, padding em 4 e
// a união no offset 8 com 32 bytes (MOUSEINPUT é o maior membro).
func buildMouseInput(dx, dy int32, flags uint32, data uint32) [40]byte {
	var input [40]byte
	binary.LittleEndian.PutUint32(input[0:4], inputTypeMouse)
	binary.LittleEndian.PutUint32(input[8:12], uint32(dx))
	binary.LittleEndian.PutUint32(input[12:16], uint32(dy))
	binary.LittleEndian.PutUint32(input[16:20], data)
	binary.LittleEndian.PutUint32(input[20:24], flags)
	return input
}

func buildKeyboardInput(scanCode uint32, flags uint32) [40]byte {
	var input [40]byte
	binary.LittleEndian.PutUint32(input[0:4], inputTypeKeyboard)
	binary.LittleEndian.PutUint16(input[8:10], 0)
	binary.LittleEndian.PutUint16(input[10:12], uint16(scanCode))
	binary.LittleEndian.PutUint32(input[12:16], flags)
	return input
}

var sendInputMu sync.Mutex

func sendInputs(inputs [][40]byte) {
	if len(inputs) == 0 {
		return
	}
	// SendInput não documenta thread-safety de batches concorrentes e a ordem
	// dos eventos importa (move antes do clique) — serializa as injeções.
	sendInputMu.Lock()
	defer sendInputMu.Unlock()
	flat := make([]byte, 0, len(inputs)*40)
	for _, input := range inputs {
		flat = append(flat, input[:]...)
	}
	// SendInput(cInputs, pInputs, cbSize) — a contagem é o primeiro argumento.
	// Validado empiricamente na validação da 0.6.5: a ordem invertida faz o
	// Windows interpretar o ponteiro como contagem e falhar com ERROR_NOACCESS.
	procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&flat[0])),
		uintptr(40),
	)
	runtime.KeepAlive(flat)
}

// inputAbsolute converte fração da imagem em coordenada absoluta normalizada
// de SendInput (0–65535 sobre o desktop virtual). A captura jpeg-tiles cobre
// a área virtual inteira, então a geometria de referência é ela mesma.
func inputAbsolute(fx, fy float64) (int32, int32, bool) {
	vx := inputSystemMetric(76) // SM_XVIRTUALSCREEN
	vy := inputSystemMetric(77) // SM_YVIRTUALSCREEN
	vw := inputSystemMetric(78) // SM_CXVIRTUALSCREEN
	vh := inputSystemMetric(79) // SM_CYVIRTUALSCREEN
	if vw <= 1 || vh <= 1 {
		return 0, 0, false
	}
	if fx < 0 {
		fx = 0
	}
	if fx > 1 {
		fx = 1
	}
	if fy < 0 {
		fy = 0
	}
	if fy > 1 {
		fy = 1
	}
	dx := float64(vx) + fx*float64(vw-1)
	dy := float64(vy) + fy*float64(vh-1)
	nx := int32(((dx - float64(vx)) * 65535.0) / float64(vw-1) + 0.5)
	ny := int32(((dy - float64(vy)) * 65535.0) / float64(vh-1) + 0.5)
	if nx < 0 {
		nx = 0
	}
	if nx > 65535 {
		nx = 65535
	}
	if ny < 0 {
		ny = 0
	}
	if ny > 65535 {
		ny = 65535
	}
	return nx, ny, true
}

// injectStreamInput executa o evento na sessão gráfica. Erros não propagam —
// input remoto é melhor esforço por natureza e falhas transitórias (troca de
// desktop, estação bloqueada) são descartadas pelo próprio SendInput.
func injectStreamInput(event *streamInputEvent) {
	if event == nil {
		return
	}
	// Input vai para o desktop que está na tela — área de trabalho, UAC ou
	// logon. O anexo do thread acontece no loop de captura, mas eventos podem
	// chegar entre ticks; alinha aqui também — followInputDesktop só anexa em
	// troca genuína desde a 0.7.1 (anexação redundante corrompe a injeção).
	_, _, _ = followInputDesktop()
	switch event.Type {
	case "ctrl_alt_del":
		invokeSecureAttentionSequence()
	case "mouse_move":
		if nx, ny, ok := inputAbsolute(event.X, event.Y); ok {
			sendInputs([][40]byte{buildMouseInput(nx, ny, mouseeventfMove|mouseeventfAbsolute|mouseeventfVirtualDesk, 0)})
		}
	case "mouse_button":
		nx, ny, ok := inputAbsolute(event.X, event.Y)
		if !ok {
			return
		}
		swapped := inputSystemMetric(smSwapButton) != 0
		var down, up uint32
		switch {
		case event.Button == 0 && !swapped:
			down, up = mouseeventfLeftDown, mouseeventfLeftUp
		case event.Button == 0 && swapped:
			down, up = mouseeventfRightDown, mouseeventfRightUp
		case event.Button == 2 && !swapped:
			down, up = mouseeventfRightDown, mouseeventfRightUp
		case event.Button == 2 && swapped:
			down, up = mouseeventfLeftDown, mouseeventfLeftUp
		case event.Button == 1:
			down, up = mouseeventfMiddleDown, mouseeventfMiddleUp
		default:
			return
		}
		flag := down
		if !event.Pressed {
			flag = up
		}
		// Move e pressiona no mesmo batch: a posição exata do clique viaja
		// junto ao evento, imune a perda/ordenação de mouse_move.
		sendInputs([][40]byte{
			buildMouseInput(nx, ny, mouseeventfMove|mouseeventfAbsolute|mouseeventfVirtualDesk, 0),
			buildMouseInput(nx, ny, flag, 0),
		})
	case "mouse_wheel", "mouse_hwheel":
		if nx, ny, ok := inputAbsolute(event.X, event.Y); ok {
			flag := uint32(mouseeventfWheel)
			if event.Type == "mouse_hwheel" {
				flag = mouseeventfHWheel
			}
			sendInputs([][40]byte{
				buildMouseInput(nx, ny, mouseeventfMove|mouseeventfAbsolute|mouseeventfVirtualDesk, 0),
				buildMouseInput(nx, ny, flag, uint32(event.WheelDelta)),
			})
		}
	case "key":
		if event.ScanCode == 0 || event.ScanCode > 0xFF {
			return
		}
		flags := uint32(keyeventfScancode)
		if event.ExtendedKey {
			flags |= keyeventfExtendedKey
		}
		if !event.Pressed {
			flags |= keyeventfKeyUp
		}
		sendInputs([][40]byte{buildKeyboardInput(event.ScanCode, flags)})
	}
}

// invokeSecureAttentionSequence aciona Ctrl+Alt+Del de verdade. A sequência
// não pode ser injetada por SendInput — o Windows a bloqueia de propósito
// contra simulação por software. O caminho legítimo, documentado no estudo
// do agente DW Service (windowsdesktop.cpp::ctrlaltcanc): postar WM_HOTKEY
// para a janela SAS do desktop Winlogon, privilégio que só processos SYSTEM
// detêm — mais um motivo para o helper executar como SYSTEM na sessão.
func invokeSecureAttentionSequence() {
	desktopName, err := windows.UTF16PtrFromString("Winlogon")
	if err != nil {
		return
	}
	desktop, _, _ := procOpenDesktop.Call(uintptr(unsafe.Pointer(desktopName)), 0, 0, desktopReadObjects|desktopWriteObjects|desktopSwitchDesktop)
	if desktop == 0 {
		return
	}
	defer procInputCloseDesktop.Call(desktop)
	if attached, _, _ := procInputSetThreadDesktop.Call(desktop); attached == 0 {
		return
	}
	className, errClass := windows.UTF16PtrFromString("SAS window class")
	windowName, errName := windows.UTF16PtrFromString("SAS window")
	if errClass != nil || errName != nil {
		return
	}
	hwnd, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(windowName)))
	if hwnd == 0 {
		hwnd = hwndBroadcast
	}
	lparam := uintptr((modAlt | modControl) | (vkDelete << 16))
	_, _, _ = procPostMessage.Call(hwnd, wmHotkey, 0, lparam)
	// O thread fica no desktop Winlogon até a próxima reconciliação — zera o
	// registro para forçar followInputDesktop a reanexar ao desktop de input
	// vigente no próximo tick de captura.
	lastThreadDesktopName = ""
}
