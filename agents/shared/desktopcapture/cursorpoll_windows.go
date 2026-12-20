//go:build windows

package desktopcapture

import (
	"context"
	"time"
	"unsafe"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
)

// Polling de cursor em canal separado: GetCursorPos/GetCursorInfo a ~30Hz
// durante sessões de streaming ativas, emitindo somente mudanças reais de
// posição, forma ou visibilidade. O custo é irrisório e a responsividade
// percebida independe da taxa de quadros do vídeo — o visualizador sobrepõe
// o cursor sobre o stream. DXGI Desktop Duplication não inclui o cursor na
// imagem capturada, então este canal é também o que restaura sua visibilidade.

var (
	cursorUser32      = windows.NewLazySystemDLL("user32.dll")
	procGetCursorPos  = cursorUser32.NewProc("GetCursorPos")
	procGetCursorInfo = cursorUser32.NewProc("GetCursorInfo")
	procLoadImageW    = cursorUser32.NewProc("LoadImageW")
)

const (
	cursorFlagShowing = 0x00000001
	imageCursor       = 2
	lrDefaultSize     = 0x00000040
	// lrShared é obrigatório para cursores de sistema: sem ele o LoadImage
	// devolve uma cópia privada e o handle nunca casa com o cursor real,
	// impossibilitando a classificação da forma por comparação.
	lrShared = 0x00008000
)

// Identificadores OCR_* dos cursores de sistema, usados com LoadImageW para
// obter handles de referência e classificar a forma corrente por comparação —
// os handles de cursores de sistema são compartilhados entre processos.
var cursorShapeIDs = []struct {
	name string
	ocr  uintptr
}{
	{"arrow", 32512},   // OCR_NORMAL
	{"ibeam", 32513},   // OCR_IBEAM
	{"wait", 32514},    // OCR_WAIT
	{"cross", 32515},   // OCR_CROSS
	{"size_nwse", 32642}, // OCR_SIZENWSE
	{"size_nesw", 32643}, // OCR_SIZENESW
	{"size_we", 32644}, // OCR_SIZEWE
	{"size_ns", 32645}, // OCR_SIZENS
	{"size_all", 32646}, // OCR_SIZEALL
	{"hand", 32649},    // OCR_HAND
	{"no", 32648},      // OCR_NO
	{"help", 32651},    // OCR_HELP? aproximado
	{"wait_app", 32650}, // OCR_APPSTARTING
}

// cursorInfoStruct espelha CURSORINFO do Win32 em 64 bits: cbSize deve ser
// exatamente o tamanho da estrutura ou GetCursorInfo falha.
type cursorInfoStruct struct {
	cbSize     uint32
	flags      uint32
	hCursor    windows.Handle
	screenPosX int32
	screenPosY int32
}

// cursorShapeHandles resolve os handles de referência uma única vez por
// processo; falhas individuais simplesmente não entram no mapa.
func cursorShapeHandles() map[windows.Handle]string {
	handles := make(map[windows.Handle]string, len(cursorShapeIDs))
	for _, item := range cursorShapeIDs {
		ret, _, _ := procLoadImageW.Call(0, item.ocr, imageCursor, 0, 0, lrDefaultSize|lrShared)
		if ret != 0 {
			handles[windows.Handle(ret)] = item.name
		}
	}
	return handles
}

func readCursorState() (x, y int32, visible bool, handle windows.Handle, err error) {
	var point struct{ X, Y int32 }
	ret, _, callErr := procGetCursorPos.Call(uintptr(unsafe.Pointer(&point)))
	if ret == 0 {
		return 0, 0, false, 0, callErr
	}
	info := cursorInfoStruct{cbSize: uint32(unsafe.Sizeof(cursorInfoStruct{}))}
	ret, _, callErr = procGetCursorInfo.Call(uintptr(unsafe.Pointer(&info)))
	if ret == 0 {
		return 0, 0, false, 0, callErr
	}
	return point.X, point.Y, info.flags&cursorFlagShowing != 0, info.hCursor, nil
}

// cursorEmitter é a capacidade opcional do sink de canal para mensagens de
// cursor; implementado pelo reporter do agente e ignorado em testes/legado.
type cursorEmitter interface {
	EmitCursorUpdate(update *agentv1.DesktopCursorUpdate)
}

// runCursorPoller acompanha a sessão de streaming enquanto o contexto estiver
// vivo. Emite a primeira amostra incondicionalmente (estado inicial) e depois
// somente transições reais — tela parada com cursor parado não gera tráfego.
func runCursorPoller(ctx context.Context, streamID string, sink DesktopStreamSink) {
	emitter, ok := sink.(cursorEmitter)
	if !ok {
		return
	}
	shapes := cursorShapeHandles()
	ticker := time.NewTicker(33 * time.Millisecond)
	defer ticker.Stop()
	var lastX, lastY int32
	var lastVisible bool
	var lastShape string
	first := true
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		x, y, visible, handle, err := readCursorState()
		if err != nil {
			continue
		}
		shape, ok := shapes[handle]
		if !ok {
			shape = "arrow"
		}
		if first || x != lastX || y != lastY || visible != lastVisible || shape != lastShape {
			emitter.EmitCursorUpdate(&agentv1.DesktopCursorUpdate{
				StreamId: streamID, X: x, Y: y, Visible: visible, Shape: shape,
				TimestampMs: time.Now().UnixMilli(),
			})
			lastX, lastY, lastVisible, lastShape, first = x, y, visible, shape, false
		}
	}
}
