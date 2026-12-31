//go:build windows

package desktopcapture

// Helper de controles de sessão no Windows: processo que vive dentro da
// sessão gráfica do usuário (spawn por spawnSessionHelperProcess) e aplica
// efeitos locais por sessão — bloqueio temporário de input físico e cortina
// opaca de privacidade. Todos os efeitos são estado por-processo: a morte
// do helper sempre libera, triplo failsafe junto ao deadline interno e ao
// EOF do stdin de controle.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	sessionUser32 = windows.NewLazySystemDLL("user32.dll")
	procBlockInput = sessionUser32.NewProc("BlockInput")
	procSetWindowDisplayAffinity = sessionUser32.NewProc("SetWindowDisplayAffinity")
	procGetSystemMetricsSess     = sessionUser32.NewProc("GetSystemMetrics")
	procRegisterClassExSess      = sessionUser32.NewProc("RegisterClassExW")
	procCreateWindowExSess       = sessionUser32.NewProc("CreateWindowExW")
	procDefWindowProcSess        = sessionUser32.NewProc("DefWindowProcW")
	procGetMessageSess           = sessionUser32.NewProc("GetMessageW")
	procTranslateMessageSess     = sessionUser32.NewProc("TranslateMessage")
	procDispatchMessageSess      = sessionUser32.NewProc("DispatchMessageW")
	procPostQuitMessageSess      = sessionUser32.NewProc("PostQuitMessage")
	procShowWindowSess           = sessionUser32.NewProc("ShowWindow")
	procUpdateWindowSess         = sessionUser32.NewProc("UpdateWindow")
	procDestroyWindowSess        = sessionUser32.NewProc("DestroyWindow")
	procInvalidateRectSess       = sessionUser32.NewProc("InvalidateRect")
	procBeginPaintSess           = sessionUser32.NewProc("BeginPaint")
	procEndPaintSess             = sessionUser32.NewProc("EndPaint")
	procFillRectSess             = sessionUser32.NewProc("FillRect")
	procDrawTextSess             = sessionUser32.NewProc("DrawTextW")
	procDpiAwarenessSess         = sessionUser32.NewProc("SetProcessDpiAwarenessContext")
	sessionGdi32                 = windows.NewLazySystemDLL("gdi32.dll")
	procCreateSolidBrushSess     = sessionGdi32.NewProc("CreateSolidBrush")
	procDeleteObjectSess         = sessionGdi32.NewProc("DeleteObject")
	procSetBkModeSess            = sessionGdi32.NewProc("SetBkMode")
	procSetTextColorSess         = sessionGdi32.NewProc("SetTextColor")
	procGetStockObjectSess       = sessionGdi32.NewProc("GetStockObject")
	procSelectObjectSess         = sessionGdi32.NewProc("SelectObject")
	sessionKernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procGetModuleHandleSess      = sessionKernel32.NewProc("GetModuleHandleW")
)

const (
	// wdaExcludeFromCapture pede ao Windows que a janela não apareça em
	// capturas de tela (DXGI, GDI, WGC) — a cortina esconde a tela do
	// observador local sem tapar a imagem que o operador recebe.
	wdaExcludeFromCapture = 0x00000011
	wdaMonitor            = 0x00000001

	sessWsPopup        = 0x80000000
	sessWsExTopMost    = 0x00000008
	sessWsExToolWindow = 0x00000080
	sessWsExNoActivate = 0x08000000
	sessSwShow         = 5

	sessWmDestroy = 0x0002
	sessWmPaint   = 0x000F
	sessDtCenter  = 0x00000001
	sessDtVCenter = 0x00000004
	sessDtSingle  = 0x00000020

	sessSmXVScreen  = 76
	sessSmYVScreen  = 77
	sessSmCxVScreen = 78
	sessSmCyVScreen = 79

	sessDefaultGuiFont = 17
	sessModeTransparent = 1
	curtainColorRef    = 0x00171B22 // RGB(34,27,23) quase preto
	curtainTextColor   = 0x00E8E8E8
)

// RunDesktopSessionHelper despacha os modos do subcomando
// desktop-session-helper: "block <timeout_seconds>" e "curtain".
func RunDesktopSessionHelper(args []string) int {
	if len(args) == 0 {
		return 2
	}
	switch args[0] {
	case "block":
		timeout := 300
		if len(args) > 1 {
			if parsed, err := strconv.Atoi(args[1]); err == nil && parsed > 0 {
				timeout = parsed
			}
		}
		return runSessionInputBlock(timeout)
	case "curtain":
		return runSessionCurtain()
	default:
		return 2
	}
}

// sessionHelperMessagePump consome linhas JSON do stdin: {"stop":true} pede
// saída; {"timeout_seconds":N} estica o deadline do bloqueio. EOF fecha o
// canal — o chamador libera o efeito imediatamente.
func sessionHelperMessagePump() chan sessionHelperControlMessage {
	messages := make(chan sessionHelperControlMessage, 4)
	go func() {
		defer close(messages)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			var message sessionHelperControlMessage
			if err := json.Unmarshal(scanner.Bytes(), &message); err == nil {
				select {
				case messages <- message:
				default:
				}
			}
		}
	}()
	return messages
}

// runSessionInputBlock bloqueia o input físico (teclado e mouse) do desktop
// por timeout segundos, com failsafe triplo: deadline interno, stdin EOF e
// morte do processo — BlockInput é estado por-thread e o Windows também o
// libera automaticamente em Ctrl+Alt+Del. Input injetado por SendInput do
// helper de captura (o input remoto do operador) não é afetado.
func runSessionInputBlock(timeoutSeconds int) int {
	if result, _, err := procBlockInput.Call(1); result == 0 {
		fmt.Fprintf(os.Stderr, "block: BlockInput falhou: %v\n", err)
		return 3
	}
	defer procBlockInput.Call(0)

	deadline := time.After(time.Duration(timeoutSeconds) * time.Second)
	messages := sessionHelperMessagePump()
	for {
		select {
		case <-deadline:
			return 0
		case message, open := <-messages:
			if !open || message.Stop {
				return 0
			}
			if message.TimeoutSeconds > 0 {
				deadline = time.After(time.Duration(message.TimeoutSeconds) * time.Second)
			}
		}
	}
}

// Tipos Win32 locais — mesmos layouts dos usados pelo helper de indicação em
// remoteconsent, redefinidos aqui porque os pacotes são independentes.
type sessionWndClassEx struct {
	CbSize     uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type sessionWinMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      [2]int32
	_       uint64
}

type sessionPaintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     [4]int32
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

// curtainLabel é o aviso discreto no centro da cortina — o observador local
// entende que é manutenção remota, não falha do monitor.
var curtainLabel atomic.Value

func curtainText() string {
	if label := curtainLabel.Load(); label != nil {
		if text, ok := label.(string); ok && text != "" {
			return text
		}
	}
	return "Sessão remota em andamento"
}

func curtainWndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	switch msg {
	case sessWmDestroy:
		procPostQuitMessageSess.Call(0)
		return 0
	case sessWmPaint:
		var ps sessionPaintStruct
		hdc, _, _ := procBeginPaintSess.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		brush, _, _ := procCreateSolidBrushSess.Call(uintptr(curtainColorRef))
		rect := ps.RcPaint
		procFillRectSess.Call(hdc, uintptr(unsafe.Pointer(&rect)), brush)
		procDeleteObjectSess.Call(brush)
		font, _, _ := procGetStockObjectSess.Call(sessDefaultGuiFont)
		procSelectObjectSess.Call(hdc, font)
		procSetBkModeSess.Call(hdc, sessModeTransparent)
		procSetTextColorSess.Call(hdc, curtainTextColor)
		text, _ := windows.UTF16PtrFromString(curtainText())
		textRect := ps.RcPaint
		textRect[1] = (ps.RcPaint[3] - 40) / 2 // ~centro vertical
		textRect[3] = textRect[1] + 40
		procDrawTextSess.Call(hdc, uintptr(unsafe.Pointer(text)), ^uintptr(0), uintptr(unsafe.Pointer(&textRect)), sessDtCenter|sessDtVCenter|sessDtSingle)
		procEndPaintSess.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	}
	ret, _, _ := procDefWindowProcSess.Call(hwnd, uintptr(msg), wparam, lparam)
	return ret
}

// runSessionCurtain ergue uma janela opaca cobrindo a tela virtual inteira
// (todos os monitores), topmost e excluída de capturas — o operador remoto
// continua vendo a área de trabalho normalmente. stdin EOF ou {"stop":true}
// derrubam a cortina; a morte do processo destrói a janela.
func runSessionCurtain() int {
	curtainLabel.Store("")
	procDpiAwarenessSess.Call(^uintptr(3))

	className, _ := syscall.UTF16PtrFromString("DmcPrivacyCurtain")
	instance, _, _ := procGetModuleHandleSess.Call(0)
	var wc sessionWndClassEx
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	wc.WndProc = syscall.NewCallback(curtainWndProc)
	wc.Instance = instance
	wc.ClassName = className
	atom, _, err := procRegisterClassExSess.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		fmt.Fprintf(os.Stderr, "curtain: RegisterClassEx falhou: %v\n", err)
		return 2
	}

	vx, _, _ := procGetSystemMetricsSess.Call(sessSmXVScreen)
	vy, _, _ := procGetSystemMetricsSess.Call(sessSmYVScreen)
	vw, _, _ := procGetSystemMetricsSess.Call(sessSmCxVScreen)
	vh, _, _ := procGetSystemMetricsSess.Call(sessSmCyVScreen)
	hwnd, _, err := procCreateWindowExSess.Call(
		sessWsExTopMost|sessWsExToolWindow|sessWsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		0,
		sessWsPopup,
		uintptr(int32(vx)), uintptr(int32(vy)),
		uintptr(int32(vw)), uintptr(int32(vh)),
		0, 0, instance, 0,
	)
	if hwnd == 0 {
		fmt.Fprintf(os.Stderr, "curtain: CreateWindowEx falhou: %v\n", err)
		return 2
	}
	// Excluir a janela das capturas mantém o feed do operador limpo; em
	// builds sem suporte a chamada falha e a cortina ainda funciona — o
	// operador então vê a própria cortina (degradação honesta).
	procSetWindowDisplayAffinity.Call(hwnd, wdaExcludeFromCapture)
	procShowWindowSess.Call(hwnd, sessSwShow)
	procUpdateWindowSess.Call(hwnd)

	go func() {
		messages := sessionHelperMessagePump()
		for message := range messages {
			if message.Stop {
				procPostQuitMessageSess.Call(0)
				return
			}
		}
		// EOF do stdin: serviço foi embora — derruba a cortina.
		procPostQuitMessageSess.Call(0)
	}()

	var msg sessionWinMsg
	for {
		result, _, _ := procGetMessageSess.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if result == 0 || result == ^uintptr(0) {
			break
		}
		procTranslateMessageSess.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageSess.Call(uintptr(unsafe.Pointer(&msg)))
	}
	return 0
}
