//go:build windows

package remoteconsent

// Indicação visual persistente de sessão remota: uma faixa sempre visível no
// topo da tela, âmbar durante visualização e vermelha durante controle.
// O processo roda dentro da sessão do usuário (spawn por
// startWindowsIndicationProcess) e lê mensagens {"control":bool} do stdin —
// o serviço alterna o modo quando o servidor reporta control_enabled no
// DesktopStreamUpdate. O aviso some sozinho no fim da sessão (o serviço
// encerra o processo pelo LocalIndication.Close).

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	indicationUser32   = windows.NewLazySystemDLL("user32.dll")
	indicationGdi32    = windows.NewLazySystemDLL("gdi32.dll")
	indicationKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassEx  = indicationUser32.NewProc("RegisterClassExW")
	procCreateWindowEx   = indicationUser32.NewProc("CreateWindowExW")
	procDefWindowProc    = indicationUser32.NewProc("DefWindowProcW")
	procGetMessage       = indicationUser32.NewProc("GetMessageW")
	procTranslateMessage = indicationUser32.NewProc("TranslateMessage")
	procDispatchMessage  = indicationUser32.NewProc("DispatchMessageW")
	procBeginPaint       = indicationUser32.NewProc("BeginPaint")
	procEndPaint         = indicationUser32.NewProc("EndPaint")
	procFillRect         = indicationUser32.NewProc("FillRect")
	procDrawText         = indicationUser32.NewProc("DrawTextW")
	procSetBkMode        = indicationGdi32.NewProc("SetBkMode")
	procSetTextColor     = indicationGdi32.NewProc("SetTextColor")
	procInvalidateRect   = indicationUser32.NewProc("InvalidateRect")
	procPostQuitMessage  = indicationUser32.NewProc("PostQuitMessage")
	procGetSystemMetrics = indicationUser32.NewProc("GetSystemMetrics")
	procSetLayeredWindow = indicationUser32.NewProc("SetLayeredWindowAttributes")
	procShowWindow       = indicationUser32.NewProc("ShowWindow")
	procUpdateWindow     = indicationUser32.NewProc("UpdateWindow")
	procDpiAwareness     = indicationUser32.NewProc("SetProcessDpiAwarenessContext")
	procSelectObject     = indicationGdi32.NewProc("SelectObject")
	procGetStockObject   = indicationGdi32.NewProc("GetStockObject")
	procCreateSolidBrush = indicationGdi32.NewProc("CreateSolidBrush")
	procDeleteObject     = indicationGdi32.NewProc("DeleteObject")
	procGetModuleHandle  = indicationKernel32.NewProc("GetModuleHandleW")
)

const (
	wsPopup          = 0x80000000
	wsExTopMost      = 0x00000008
	wsExToolWindow   = 0x00000080
	wsExNoActivate   = 0x08000000
	wsExLayered      = 0x00080000
	lwaAlpha         = 0x00000002
	swShowNoActivate = 4
	wmDestroy        = 0x0002
	wmPaint          = 0x000F
	dtCenter         = 0x00000001
	dtVCenter        = 0x00000004
	dtSingleLine     = 0x00000020
	modeTransparent  = 1
	defaultGuiFont   = 17
	smCxScreen       = 0
	indicatorWidth   = 420
	indicatorHeight  = 44
	indicatorMarginY = 8
	indicatorAlpha   = 235
	viewColorRef     = 0x000E96D2 // RGB(210,150,14) âmbar — visualização
	controlColorRef  = 0x002626C0 // RGB(192,38,38) vermelho — controle
	textColorRef     = 0x00FFFFFF // branco
)

type wndClassEx struct {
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

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      [2]int32
	_       uint64 // cauda de alinhamento do MSG em x64
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     [4]int32
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

// indicatorState guarda o texto e a cor correntes do aviso — o WndProc lê a
// cada repaint; o leitor de stdin escreve quando chega {"control":...}.
type indicatorState struct {
	control atomic.Bool
	label   string
}

var currentIndicator indicatorState

func indicatorLabel() string {
	mode := "visualização remota ativa"
	if currentIndicator.control.Load() {
		mode = "CONTROLE remoto ativo"
	}
	label := "Anducore DMC — " + mode
	if currentIndicator.label != "" {
		label += " — " + currentIndicator.label
	}
	return label
}

func indicatorWndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	switch msg {
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		color := viewColorRef
		if currentIndicator.control.Load() {
			color = controlColorRef
		}
		brush, _, _ := procCreateSolidBrush.Call(uintptr(color))
		rect := [4]int32{0, 0, indicatorWidth, indicatorHeight}
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rect[0])), brush)
		procDeleteObject.Call(brush)
		font, _, _ := procGetStockObject.Call(defaultGuiFont)
		procSelectObject.Call(hdc, font)
		procSetBkMode.Call(hdc, modeTransparent)
		procSetTextColor.Call(hdc, textColorRef)
		text, _ := windows.UTF16PtrFromString(indicatorLabel())
		procDrawText.Call(hdc, uintptr(unsafe.Pointer(text)), ^uintptr(0), uintptr(unsafe.Pointer(&rect[0])), dtCenter|dtVCenter|dtSingleLine)
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	}
	ret, _, _ := procDefWindowProc.Call(hwnd, uintptr(msg), wparam, lparam)
	return ret
}

// readIndicatorControl consome {"control":true/false} do stdin e repinta o
// aviso. EOF (serviço encerrou) não derruba o aviso — o fim da sessão chega
// pelo encerramento do processo.
func readIndicatorControl(hwnd uintptr) {
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var message struct {
			Control *bool `json:"control"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &message); err == nil && message.Control != nil {
			currentIndicator.control.Store(*message.Control)
			procInvalidateRect.Call(hwnd, 0, 1)
		}
	}
}

// runActiveIndicator exibe o aviso persistente e bloqueia no loop de
// mensagens até o serviço encerrar o processo.
func runActiveIndicator(payload interactivePromptPayload) int {
	// DPI-awareness por monitor para o posicionamento em pixels reais; o
	// handle da API moderna é o valor -4 (PER_MONITOR_AWARE_V2).
	procDpiAwareness.Call(^uintptr(3))

	currentIndicator.label = trimRunes(payload.RequestedBy, 60)

	className, _ := syscall.UTF16PtrFromString("DmcSessionIndicator")
	instance, _, _ := procGetModuleHandle.Call(0)
	var wc wndClassEx
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	wc.WndProc = syscall.NewCallback(indicatorWndProc)
	wc.Instance = instance
	wc.ClassName = className
	atom, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		fmt.Fprintf(os.Stderr, "indicador: RegisterClassEx falhou: %v\n", err)
		return 2
	}

	screenW, _, _ := procGetSystemMetrics.Call(smCxScreen)
	x := (int32(screenW) - indicatorWidth) / 2
	hwnd, _, err := procCreateWindowEx.Call(
		wsExTopMost|wsExToolWindow|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(className)),
		0,
		wsPopup,
		uintptr(int32(x)), uintptr(indicatorMarginY),
		uintptr(indicatorWidth), uintptr(indicatorHeight),
		0, 0, instance, 0,
	)
	if hwnd == 0 {
		fmt.Fprintf(os.Stderr, "indicador: CreateWindowEx falhou: %v\n", err)
		return 2
	}
	procSetLayeredWindow.Call(hwnd, 0, indicatorAlpha, lwaAlpha)
	procShowWindow.Call(hwnd, swShowNoActivate)
	procUpdateWindow.Call(hwnd)

	go readIndicatorControl(hwnd)

	var msg winMsg
	for {
		result, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if result == 0 || result == ^uintptr(0) { // 0 = WM_QUIT, -1 = erro
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
	return 0
}
