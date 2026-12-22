//go:build windows

package desktopcapture

import (
	"context"
	"fmt"
	"image"
	"os"
	"runtime"
	"unsafe"

	sharedplatform "github.com/superard/anducore-dmc/agents/shared/platform"
)

// RunDesktopStreamHelper executa dentro da sessão interativa e produz frames
// JPEG diffados em stdout até receber stop/EOF em stdin. Reutiliza os objetos
// GDI entre frames — criar DC/bitmap por frame custaria alocações de megabytes
// por segundo sem necessidade.
func RunDesktopStreamHelper(args []string) int {
	if len(args) != 4 && len(args) != 5 {
		_, _ = fmt.Fprintln(os.Stderr, "uso interno: desktop-stream-helper <fps> <quality> <max-width> <max-height> [monitor-b64]")
		return 2
	}
	params, err := parseStreamHelperParams(args)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err.Error())
		return 2
	}
	makeCaptureHelperDPIAware()
	// SetThreadDesktop — usado por followInputDesktop para acompanhar UAC,
	// logon e área de trabalho — é um vínculo do thread de sistema operacional,
	// mas goroutines migram de thread livremente. Prende a goroutine principal
	// (onde capture e injeção executam dentro do runStreamLoop) a um único
	// thread, garantindo que o anexo de desktop valha para ambas.
	runtime.LockOSThread()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// O encerramento por morte do processo pai é detectado pelo próprio leitor
	// de controle do runStreamLoop: EOF no stdin fecha o canal de controle e
	// encerra o loop, sem um vigia separado disputando os mesmos bytes.

	session := &gdiStreamSession{selection: params.Monitor}
	defer session.release()
	if err := runStreamLoop(ctx, session.capture, os.Stdout, os.Stdin, params); err != nil && err != context.Canceled {
		_, _ = fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	return 0
}

// gdiStreamSession mantém screen DC, memory DC e bitmap reutilizáveis entre
// frames, recriando-os quando as dimensões da área virtual mudam ou quando o
// desktop de input muda — os objetos pertencem ao desktop em que foram
// criados e leem o desktop errado após uma troca.
type gdiStreamSession struct {
	screenDC  uintptr
	memoryDC  uintptr
	bitmap    uintptr
	width     int
	height    int
	x         int
	y         int
	desktop   string
	selection string
}

func (s *gdiStreamSession) release() {
	if s.bitmap != 0 {
		procDeleteObject.Call(s.bitmap)
		s.bitmap = 0
	}
	if s.memoryDC != 0 {
		procDeleteDC.Call(s.memoryDC)
		s.memoryDC = 0
	}
	if s.screenDC != 0 {
		procReleaseDC.Call(0, s.screenDC)
		s.screenDC = 0
	}
}

func (s *gdiStreamSession) capture(ctx context.Context) (image.Image, error) {
	desktop, _, err := followInputDesktop()
	if err != nil {
		return nil, err
	}
	region, err := sharedplatform.ResolveDisplaySelection(s.selection)
	if err != nil {
		// Se a seleção deixou de existir, a geometria anterior não é mais uma
		// autorização válida para input. Bloquear imediatamente evita cliques
		// traduzidos por uma topologia abandonada.
		clearStreamInputGeometry()
		return nil, err
	}
	x := int(region.X)
	y := int(region.Y)
	width := int(region.Width)
	height := int(region.Height)
	if width <= 0 || height <= 0 {
		clearStreamInputGeometry()
		return nil, fmt.Errorf("não foi possível determinar as dimensões da região de captura")
	}
	if width > maxSourceWidth || height > maxSourceHeight || int64(width)*int64(height) > maxSourcePixels {
		clearStreamInputGeometry()
		return nil, fmt.Errorf("dimensões da região de captura %dx%d excedem o limite seguro", width, height)
	}
	// A realocação é decidida pelo desktop registrado na sessão, não pelo flag
	// de troca do followInputDesktop: a anexação pode acontecer dentro da
	// injeção de input (que descarta o retorno) quando eventos chegam durante
	// a transição — cancelar o Ctrl+Alt+Del clicando no botão pelo visualizador
	// é o caso típico. Sem a comparação de nome, os DCs ficavam presos ao
	// Winlogon abandonado e a captura lia preto genuíno para sempre, sem erro.
	if s.screenDC == 0 || s.width != width || s.height != height || s.x != x || s.y != y || s.desktop != desktop {
		s.release()
		if err := s.allocate(width, height, x, y); err != nil {
			return nil, err
		}
		s.desktop = desktop
	}

	// Publica a geometria somente após a região e os objetos de captura terem
	// sido resolvidos. Input e imagem passam a referenciar o mesmo retângulo,
	// inclusive quando esse retângulo tem origem negativa no desktop virtual.
	publishStreamInputGeometry(int32(width), int32(height), int32(x), int32(y))

	result, _, callErr := procBitBlt.Call(s.memoryDC, 0, 0, uintptr(width), uintptr(height), s.screenDC, uintptr(int32(x)), uintptr(int32(y)), uintptr(srccopy|captureblt))
	if result == 0 {
		return nil, fmt.Errorf("copiar pixels da área de trabalho: %w", syscallErr(callErr))
	}

	pixelCount := width * height
	pixels := make([]byte, pixelCount*4)
	info := bitmapInfo{Header: bitmapInfoHeader{
		Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(width), Height: int32(-height), Planes: 1, BitCount: 32, Compression: 0,
	}}
	scanLines, _, callErr := procGetDIBits.Call(s.memoryDC, s.bitmap, 0, uintptr(height), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&info)), dibRGBColors)
	if scanLines == 0 {
		return nil, fmt.Errorf("ler pixels da captura: %w", syscallErr(callErr))
	}

	output := image.NewNRGBA(image.Rect(0, 0, width, height))
	for index := 0; index < pixelCount; index++ {
		sourceOffset := index * 4
		output.Pix[sourceOffset] = pixels[sourceOffset+2]
		output.Pix[sourceOffset+1] = pixels[sourceOffset+1]
		output.Pix[sourceOffset+2] = pixels[sourceOffset]
		output.Pix[sourceOffset+3] = 255
	}
	return output, nil
}

func (s *gdiStreamSession) allocate(width, height, x, y int) error {
	screenDC, _, callErr := procGetDC.Call(0)
	if screenDC == 0 {
		return fmt.Errorf("obter contexto da tela: %w", syscallErr(callErr))
	}
	memoryDC, _, callErr := procCreateCompatibleDC.Call(screenDC)
	if memoryDC == 0 {
		procReleaseDC.Call(0, screenDC)
		return fmt.Errorf("criar contexto intermediário de captura: %w", syscallErr(callErr))
	}
	bitmap, _, callErr := procCreateCompatibleBitmap.Call(screenDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		procDeleteDC.Call(memoryDC)
		procReleaseDC.Call(0, screenDC)
		return fmt.Errorf("alocar bitmap da captura: %w", syscallErr(callErr))
	}
	previous, _, _ := procSelectObject.Call(memoryDC, bitmap)
	if previous == 0 {
		procDeleteObject.Call(bitmap)
		procDeleteDC.Call(memoryDC)
		procReleaseDC.Call(0, screenDC)
		return fmt.Errorf("selecionar bitmap de captura")
	}
	s.screenDC = screenDC
	s.memoryDC = memoryDC
	s.bitmap = bitmap
	s.width = width
	s.height = height
	s.x = x
	s.y = y
	return nil
}
