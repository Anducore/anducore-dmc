//go:build windows

package desktopcapture

import (
	"encoding/binary"
	"math"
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
// virtual completa ou um monitor individual — publicada pela própria captura
// para que imagem e input nunca usem geometrias independentes.

var (
	inputUser32               = windows.NewLazySystemDLL("user32.dll")
	procSendInput             = inputUser32.NewProc("SendInput")
	procInputGetSystemMetrics = inputUser32.NewProc("GetSystemMetrics")
	procInputCloseDesktop     = inputUser32.NewProc("CloseDesktop")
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

// streamInputGeometry é a única geometria autorizada para traduzir input do
// pipeline jpeg-tiles. Ela é publicada pela captura depois de resolver a
// seleção de monitor; input nunca usa uma suposição independente, porque a
// imagem entregue e o clique precisam referenciar exatamente a mesma região.
type streamInputGeometry struct {
	width   int32
	height  int32
	originX int32
	originY int32
	valid   bool
}

var (
	sendInputMu sync.Mutex
	geometryMu  sync.RWMutex
	geometry    streamInputGeometry
)

func publishStreamInputGeometry(width, height, originX, originY int32) {
	geometryMu.Lock()
	geometry = streamInputGeometry{width: width, height: height, originX: originX, originY: originY, valid: width > 0 && height > 0}
	geometryMu.Unlock()
}

func clearStreamInputGeometry() {
	geometryMu.Lock()
	geometry = streamInputGeometry{}
	geometryMu.Unlock()
}

func currentStreamInputGeometry() streamInputGeometry {
	geometryMu.RLock()
	defer geometryMu.RUnlock()
	return geometry
}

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
// de SendInput (0–65535 sobre o desktop virtual). A geometria de referência é
// a região publicada pela captura — monitor individual ou desktop virtual —
// e frações fora de [0,1] são rejeitadas em vez de saturadas para a borda.
func inputAbsolute(fx, fy float64) (int32, int32, bool) {
	if math.IsNaN(fx) || math.IsNaN(fy) || math.IsInf(fx, 0) || math.IsInf(fy, 0) || fx < 0 || fx > 1 || fy < 0 || fy > 1 {
		return 0, 0, false
	}
	region := currentStreamInputGeometry()
	if !region.valid || region.width <= 0 || region.height <= 0 {
		return 0, 0, false
	}
	vx := inputSystemMetric(76) // SM_XVIRTUALSCREEN
	vy := inputSystemMetric(77) // SM_YVIRTUALSCREEN
	vw := inputSystemMetric(78) // SM_CXVIRTUALSCREEN
	vh := inputSystemMetric(79) // SM_CYVIRTUALSCREEN
	if vw <= 1 || vh <= 1 {
		return 0, 0, false
	}
	return inputAbsoluteInVirtual(fx, fy, region, vx, vy, vw, vh)
}

// inputAbsoluteInVirtual é a matemática pura da tradução, separada das
// chamadas Win32 para permitir validação estática de topologias com origens
// negativas, monitores individuais e área virtual completa.
func inputAbsoluteInVirtual(fx, fy float64, region streamInputGeometry, vx, vy, vw, vh int32) (int32, int32, bool) {
	dx := float64(region.originX) + fx*float64(region.width-1)
	dy := float64(region.originY) + fy*float64(region.height-1)
	// A fração válida sempre deveria permanecer dentro do desktop virtual. Se
	// uma mudança de topologia tornou a geometria publicada inconsistente, a
	// resposta segura é descartar o evento — nunca aproximar para outra área.
	if dx < float64(vx) || dx > float64(vx+vw-1) || dy < float64(vy) || dy > float64(vy+vh-1) {
		return 0, 0, false
	}
	nx := int32(((dx-float64(vx))*65535.0)/float64(vw-1) + 0.5)
	ny := int32(((dy-float64(vy))*65535.0)/float64(vh-1) + 0.5)
	if nx < 0 || nx > 65535 || ny < 0 || ny > 65535 {
		return 0, 0, false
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
