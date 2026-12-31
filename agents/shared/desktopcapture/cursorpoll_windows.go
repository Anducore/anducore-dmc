//go:build windows

package desktopcapture

import (
	"context"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"runtime"
	"strconv"
	"time"
	"unsafe"

	sharedplatform "github.com/anducore/anducore-dmc/agents/shared/platform"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
)

// Polling de cursor em canal separado: GetCursorPos/GetCursorInfo a ~30Hz
// durante sessões de streaming ativas, emitindo somente mudanças reais de
// posição, forma ou visibilidade. O custo é irrisório e a responsividade
// percebida independe da taxa de quadros do vídeo — o visualizador sobrepõe
// o cursor sobre o stream. DXGI Desktop Duplication não inclui o cursor na
// imagem capturada, então este canal é também o que restaura sua visibilidade.
//
// A forma é identificada pela imagem real rasterizada do cursor, não por
// comparação de handles: em sistemas com DPI scaling os cursores são
// escalados e os handles nunca casam com os de referência, e cursores
// customizados de aplicações não existem no conjunto de sistema. Os pixels
// RGBA viajam somente na primeira ocorrência de cada forma por sessão; o
// visualizador mantém cache por shape_id e renderiza a imagem real.

var (
	cursorUser32              = windows.NewLazySystemDLL("user32.dll")
	cursorGdi32               = windows.NewLazySystemDLL("gdi32.dll")
	procGetCursorPos          = cursorUser32.NewProc("GetCursorPos")
	procGetPhysicalCursorPos  = cursorUser32.NewProc("GetPhysicalCursorPos")
	procSetThreadDpiAwareness = cursorUser32.NewProc("SetThreadDpiAwarenessContext")
	procGetCursorInfo         = cursorUser32.NewProc("GetCursorInfo")
	procGetIconInfo           = cursorUser32.NewProc("GetIconInfo")
	procDrawIconEx            = cursorUser32.NewProc("DrawIconEx")
	procGetObjectW            = cursorGdi32.NewProc("GetObjectW")
	procCreateDIBSec          = cursorGdi32.NewProc("CreateDIBSection")
)

const (
	cursorFlagShowing = 0x00000001
	diNormal          = 0x0003
	biRGB             = 0
	maxCursorDim      = 256
)

// cursorInfoStruct espelha CURSORINFO do Win32: cbSize deve ser exatamente o
// tamanho da estrutura ou GetCursorInfo falha.
type cursorInfoStruct struct {
	cbSize     uint32
	flags      uint32
	hCursor    windows.Handle
	screenPosX int32
	screenPosY int32
}

// iconInfoStruct espelha ICONINFO.
type iconInfoStruct struct {
	isIcon   int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  windows.Handle
	hbmColor windows.Handle
}

// bitmapStruct espelha BITMAP do GDI.
type bitmapStruct struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     uint16
	bmBitsPixel  uint16
	bmBits       uintptr
}

// makeCursorThreadDPIAware coloca o thread dedicado do poller em contexto
// per-monitor v2. Sem isso, coordenadas Win32 podem ser virtualizadas conforme
// o DPI do monitor primário e deixar de corresponder às dimensões físicas da
// captura em estações com escala acima de 100%. O poller prende a goroutine ao
// thread porque o contexto de DPI é por thread, não global ao processo.
func makeCursorThreadDPIAware() (uintptr, bool) {
	if err := procSetThreadDpiAwareness.Find(); err != nil {
		return 0, false
	}
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == (HANDLE)-4.
	previous, _, _ := procSetThreadDpiAwareness.Call(uintptr(^uint64(3)))
	return previous, previous != 0
}

func restoreCursorThreadDPIAwareness(previous uintptr) {
	_, _, _ = procSetThreadDpiAwareness.Call(previous)
}

// translateCursorToRegion é a matemática pura da projeção do cursor no
// vídeo entregue. Posições absolutas do desktop virtual viram coordenadas
// locais da região; cursor fora da área capturada ou geometria inválida é
// invisível, nunca aproximado para uma borda que o operador não está vendo.
func translateCursorToRegion(x, y int32, visible bool, region sharedplatform.DisplayRegion, regionValid bool) (int32, int32, bool) {
	inside := regionValid && visible && region.Width > 0 && region.Height > 0 &&
		x >= region.X && x < region.X+region.Width &&
		y >= region.Y && y < region.Y+region.Height
	if !inside {
		return 0, 0, false
	}
	return x - region.X, y - region.Y, true
}

func readCursorState() (x, y int32, visible bool, handle windows.Handle, err error) {
	var point struct{ X, Y int32 }
	// GetPhysicalCursorPos é explícito sobre pixels físicos. O fallback para
	// GetCursorPos preserva Windows antigo/cenários em que a API falhe; nesses
	// casos o contexto per-monitor do thread ainda evita a virtualização.
	ret, _, callErr := procGetPhysicalCursorPos.Call(uintptr(unsafe.Pointer(&point)))
	if ret == 0 {
		ret, _, callErr = procGetCursorPos.Call(uintptr(unsafe.Pointer(&point)))
		if ret == 0 {
			return 0, 0, false, 0, callErr
		}
	}
	info := cursorInfoStruct{cbSize: uint32(unsafe.Sizeof(cursorInfoStruct{}))}
	ret, _, callErr = procGetCursorInfo.Call(uintptr(unsafe.Pointer(&info)))
	if ret == 0 {
		return 0, 0, false, 0, callErr
	}
	return point.X, point.Y, info.flags&cursorFlagShowing != 0, info.hCursor, nil
}

// cursorShape carrega a imagem rasterizada de uma forma de cursor.
type cursorShape struct {
	id         string
	rgba       []byte
	width      int32
	height     int32
	hotX, hotY int32
}

// extractCursorShape rasteriza o cursor em RGBA de 32bpp via DrawIconEx sobre
// uma DIB section transparente. Cursores modernos são coloridos com alfa; o
// raro cursor monocromático XOR perde a inversão mas permanece reconhecível —
// trade-off consciente, idêntico ao de outras ferramentas de desktop remoto.
func extractCursorShape(handle windows.Handle) (*cursorShape, error) {
	var iconInfo iconInfoStruct
	ret, _, err := procGetIconInfo.Call(uintptr(handle), uintptr(unsafe.Pointer(&iconInfo)))
	if ret == 0 {
		return nil, fmt.Errorf("GetIconInfo: %w", err)
	}
	defer func() {
		if iconInfo.hbmMask != 0 {
			procDeleteObject.Call(uintptr(iconInfo.hbmMask))
		}
		if iconInfo.hbmColor != 0 {
			procDeleteObject.Call(uintptr(iconInfo.hbmColor))
		}
	}()

	sourceBitmap := iconInfo.hbmColor
	if sourceBitmap == 0 {
		sourceBitmap = iconInfo.hbmMask
	}
	if sourceBitmap == 0 {
		return nil, fmt.Errorf("cursor sem bitmap")
	}
	var bmp bitmapStruct
	ret, _, err = procGetObjectW.Call(uintptr(sourceBitmap), unsafe.Sizeof(bmp), uintptr(unsafe.Pointer(&bmp)))
	if ret == 0 {
		return nil, fmt.Errorf("GetObjectW: %w", err)
	}
	width, height := bmp.bmWidth, bmp.bmHeight
	// Bitmap monocromático tem altura dobrada (AND + XOR empilhados).
	if iconInfo.hbmColor == 0 {
		height /= 2
	}
	if width <= 0 || height <= 0 || width > maxCursorDim || height > maxCursorDim {
		return nil, fmt.Errorf("dimensões de cursor inválidas: %dx%d", width, height)
	}

	header := bitmapInfoHeader{
		Size:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		Width:       width,
		Height:      -height, // top-down
		Planes:      1,
		BitCount:    32,
		Compression: biRGB,
	}
	info := bitmapInfo{Header: header}
	var bits uintptr
	dc, _, err := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC: %w", err)
	}
	defer procDeleteDC.Call(dc)
	dib, _, err := procCreateDIBSec.Call(dc, uintptr(unsafe.Pointer(&info)), dibRGBColors,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 {
		return nil, fmt.Errorf("CreateDIBSection: %w", err)
	}
	defer procDeleteObject.Call(dib)
	prev, _, _ := procSelectObject.Call(dc, dib)
	if prev == 0 {
		return nil, fmt.Errorf("SelectObject falhou")
	}

	ret, _, err = procDrawIconEx.Call(dc, 0, 0, uintptr(handle),
		uintptr(width), uintptr(height), 0, 0, diNormal)
	if ret == 0 {
		return nil, fmt.Errorf("DrawIconEx: %w", err)
	}

	pixelCount := int(width * height)
	// DIB é BGRA na memória; converte para RGBA na cópia.
	src := unsafe.Slice((*byte)(unsafe.Pointer(bits)), pixelCount*4)
	rgba := make([]byte, pixelCount*4)
	copy(rgba, src)
	hasAlpha := false
	for i := 0; i < pixelCount; i++ {
		rgba[i*4+0], rgba[i*4+2] = src[i*4+2], src[i*4+0]
		if src[i*4+3] != 0 {
			hasAlpha = true
		}
	}
	if !hasAlpha {
		// Cursor sem canal alfa (monocromático): torna opaco o que não é preto
		// puro. Imperfeito para XOR invertido, mas visível e reconhecível.
		for i := 0; i < pixelCount; i++ {
			if rgba[i*4] != 0 || rgba[i*4+1] != 0 || rgba[i*4+2] != 0 {
				rgba[i*4+3] = 255
			} else {
				rgba[i*4+3] = 0
			}
		}
	}

	hasher := fnv.New64a()
	var dimBuf [8]byte
	binary.LittleEndian.PutUint32(dimBuf[0:4], uint32(width))
	binary.LittleEndian.PutUint32(dimBuf[4:8], uint32(height))
	hasher.Write(dimBuf[:])
	hasher.Write(rgba)
	return &cursorShape{
		id:     strconv.FormatUint(hasher.Sum64(), 16),
		rgba:   rgba,
		width:  width,
		height: height,
		hotX:   int32(iconInfo.xHotspot),
		hotY:   int32(iconInfo.yHotspot),
	}, nil
}

// cursorEmitter é a capacidade opcional do sink de canal para mensagens de
// cursor; implementado pelo reporter do agente e ignorado em testes/legado.
type cursorEmitter interface {
	EmitCursorUpdate(update *agentv1.DesktopCursorUpdate)
}

// runCursorPoller acompanha a sessão de streaming enquanto o contexto estiver
// vivo. Emite a primeira amostra incondicionalmente (estado inicial) e depois
// somente transições reais — tela parada com cursor parado não gera tráfego.
// Os pixels de cada forma são enviados uma única vez por sessão; transições
// seguintes carregam apenas o shape_id, que o visualizador resolve pelo cache.
func runCursorPoller(ctx context.Context, streamID string, monitorSelection string, sink DesktopStreamSink) {
	emitter, ok := sink.(cursorEmitter)
	if !ok {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if previous, changed := makeCursorThreadDPIAware(); changed {
		// O contexto de DPI é uma propriedade do thread de sistema operacional.
		// Restaurá-lo antes de destravar evita vazar awareness por monitor para
		// goroutines não relacionadas quando o thread retornar ao pool da runtime.
		defer restoreCursorThreadDPIAwareness(previous)
	}
	ticker := time.NewTicker(33 * time.Millisecond)
	defer ticker.Stop()
	shapesByHandle := make(map[windows.Handle]*cursorShape)
	sentShapes := make(map[string]bool)
	var lastX, lastY int32
	var lastVisible bool
	var lastShapeID string
	var lastWidth, lastHeight int32
	var geometry sharedplatform.DisplayRegion
	var geometryValid bool
	var geometryLoadedAt time.Time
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
		shape, cached := shapesByHandle[handle]
		if !cached {
			extracted, extractErr := extractCursorShape(handle)
			if extractErr == nil {
				shape = extracted
				shapesByHandle[handle] = extracted
			}
		}
		shapeID := ""
		if shape != nil {
			shapeID = shape.id
		}
		// A posição Win32 é absoluta no desktop virtual, enquanto o vídeo
		// entregue representa somente a região selecionada. A geometria é a
		// mesma seleção resolvida pela captura, revalidada em uma cadência
		// curta para acompanhar mudança de resolução/topologia sem enumerar
		// monitores a cada amostra de 33ms.
		if geometryLoadedAt.IsZero() || time.Since(geometryLoadedAt) >= time.Second {
			resolved, resolveErr := sharedplatform.ResolveDisplaySelection(monitorSelection)
			geometryValid = resolveErr == nil && resolved.Width > 0 && resolved.Height > 0
			if geometryValid {
				geometry = resolved
			} else {
				geometry = sharedplatform.DisplayRegion{}
			}
			geometryLoadedAt = time.Now()
		}
		cursorX, cursorY, inside := translateCursorToRegion(x, y, visible, geometry, geometryValid)
		width, height := int32(0), int32(0)
		if geometryValid {
			width, height = geometry.Width, geometry.Height
		}
		if first || cursorX != lastX || cursorY != lastY || inside != lastVisible || shapeID != lastShapeID || width != lastWidth || height != lastHeight {
			// X/Y e dimensões são locais à região capturada, já sem a origem
			// virtual — inclusive negativa — aplicada. Cursor fora da região
			// entregue é reportado como invisível em vez de projetado sobre
			// outra parte do vídeo.
			update := &agentv1.DesktopCursorUpdate{
				StreamId: streamID, X: cursorX, Y: cursorY, Visible: inside, Shape: "arrow",
				TimestampMs:  time.Now().UnixMilli(),
				DesktopWidth: uint32(width), DesktopHeight: uint32(height),
			}
			if shape != nil {
				update.ShapeId = shape.id
				update.ShapeWidth = uint32(shape.width)
				update.ShapeHeight = uint32(shape.height)
				update.HotspotX = shape.hotX
				update.HotspotY = shape.hotY
				if !sentShapes[shape.id] {
					update.ShapeRgba = shape.rgba
					sentShapes[shape.id] = true
				}
			}
			emitter.EmitCursorUpdate(update)
			lastX, lastY, lastVisible, lastShapeID, lastWidth, lastHeight, first = cursorX, cursorY, inside, shapeID, width, height, false
		}
	}
}
