//go:build windows

package desktopcapture

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	srccopy      = 0x00CC0020
	captureblt   = 0x40000000
	dibRGBColors = 0

	desktopReadObjects     = 0x0001
	desktopCreateWindow    = 0x0002
	desktopCreateMenu      = 0x0004
	desktopHookControl     = 0x0008
	desktopJournalRecord   = 0x0010
	desktopJournalPlayback = 0x0020
	desktopEnumerate       = 0x0040
	desktopWriteObjects    = 0x0080
	desktopSwitchDesktop   = 0x0100
	// Máscara completa de interação, espelhando o getInputDesktop do agente DW
	// Service (windowsdesktop.cpp). DESKTOP_JOURNALPLAYBACK é a peça crítica:
	// SendInput usa internamente o mecanismo de journal playback — um thread
	// anexado ao desktop por handle SEM esse direito tem a injeção negada com
	// ERROR_ACCESS_DENIED. Foi o que aconteceu na 0.7.0: a máscara limitada
	// fazia toda anexação (redundante ou genuína) matar a injeção.
	desktopAccessAll = desktopReadObjects | desktopCreateWindow | desktopCreateMenu |
		desktopHookControl | desktopJournalRecord | desktopJournalPlayback |
		desktopEnumerate | desktopWriteObjects | desktopSwitchDesktop
	uoiName = 2
)

var (
	captureUser32 = windows.NewLazySystemDLL("user32.dll")
	captureGDI32  = windows.NewLazySystemDLL("gdi32.dll")

	procGetSystemMetrics       = captureUser32.NewProc("GetSystemMetrics")
	procGetDC                  = captureUser32.NewProc("GetDC")
	procReleaseDC              = captureUser32.NewProc("ReleaseDC")
	procOpenInputDesktop       = captureUser32.NewProc("OpenInputDesktop")
	procCloseDesktop           = captureUser32.NewProc("CloseDesktop")
	procGetUserObjectInfo      = captureUser32.NewProc("GetUserObjectInformationW")
	procGetThreadDesktop       = captureUser32.NewProc("GetThreadDesktop")
	procSetThreadDesktop       = captureUser32.NewProc("SetThreadDesktop")
	procSetProcessDpiAwareness = captureUser32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware     = captureUser32.NewProc("SetProcessDPIAware")
	procCreateCompatibleDC     = captureGDI32.NewProc("CreateCompatibleDC")
	procDeleteDC               = captureGDI32.NewProc("DeleteDC")
	procCreateCompatibleBitmap = captureGDI32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = captureGDI32.NewProc("SelectObject")
	procDeleteObject           = captureGDI32.NewProc("DeleteObject")
	procBitBlt                 = captureGDI32.NewProc("BitBlt")
	procGetDIBits              = captureGDI32.NewProc("GetDIBits")
)

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

type captureHelperMetadata struct {
	ImageFormat       string   `json:"image_format"`
	Width             uint32   `json:"width"`
	Height            uint32   `json:"height"`
	SourceWidth       uint32   `json:"source_width"`
	SourceHeight      uint32   `json:"source_height"`
	CaptureDurationMS uint64   `json:"capture_duration_ms"`
	EncodeDurationMS  uint64   `json:"encode_duration_ms"`
	Mechanism         string   `json:"mechanism"`
	Warnings          []string `json:"warnings,omitempty"`
}

// RunDesktopCaptureHelper executa dentro da sessão interativa e devolve em
// stdout um envelope binário: uint32 big-endian com o tamanho do JSON de
// metadados, JSON e bytes JPEG. Erros operacionais vão somente para stderr.
func RunDesktopCaptureHelper(args []string) int {
	if len(args) != 3 {
		_, _ = fmt.Fprintln(os.Stderr, "uso interno: desktop-capture-helper <max-width> <max-height> <jpeg-quality>")
		return 2
	}
	width64, errWidth := strconv.ParseUint(args[0], 10, 32)
	height64, errHeight := strconv.ParseUint(args[1], 10, 32)
	quality64, errQuality := strconv.ParseUint(args[2], 10, 32)
	if errWidth != nil || errHeight != nil || errQuality != nil {
		_, _ = fmt.Fprintln(os.Stderr, "parâmetros internos de captura inválidos")
		return 2
	}
	makeCaptureHelperDPIAware()
	started := time.Now()
	source, err := captureInteractiveDesktopGDI()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	captureDuration := uint64(time.Since(started).Milliseconds())
	encoded, metadata, err := encodeJPEGWithinLimit(source, uint32(width64), uint32(height64), uint32(quality64))
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	helperMetadata := captureHelperMetadata{
		ImageFormat: "jpeg", Width: metadata.Width, Height: metadata.Height,
		SourceWidth: metadata.SourceWidth, SourceHeight: metadata.SourceHeight,
		CaptureDurationMS: captureDuration, EncodeDurationMS: metadata.EncodeDurationMS,
		Mechanism: "windows_gdi_session_helper",
	}
	if err := writeCaptureHelperOutput(os.Stdout, helperMetadata, encoded); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "escrever resultado de captura: "+err.Error())
		return 1
	}
	return 0
}

func writeCaptureHelperOutput(writer io.Writer, metadata captureHelperMetadata, imageData []byte) error {
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	if len(metadataJSON) > 64*1024 || len(imageData) > maxEncodedBytes {
		return fmt.Errorf("resultado de captura excede limites internos")
	}
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(metadataJSON)))
	if _, err := writer.Write(length[:]); err != nil {
		return err
	}
	if _, err := writer.Write(metadataJSON); err != nil {
		return err
	}
	_, err = writer.Write(imageData)
	return err
}

func captureInteractiveDesktopGDI() (image.Image, error) {
	if _, _, err := followInputDesktop(); err != nil {
		return nil, err
	}
	x := int(getSystemMetric(smXVirtualScreen))
	y := int(getSystemMetric(smYVirtualScreen))
	width := int(getSystemMetric(smCXVirtualScreen))
	height := int(getSystemMetric(smCYVirtualScreen))
	if width <= 0 || height <= 0 {
		width = int(getSystemMetric(0))
		height = int(getSystemMetric(1))
		x = 0
		y = 0
	}
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("não foi possível determinar as dimensões da área de trabalho")
	}
	if width > maxSourceWidth || height > maxSourceHeight || int64(width)*int64(height) > maxSourcePixels {
		return nil, fmt.Errorf("dimensões da área de trabalho %dx%d excedem o limite seguro", width, height)
	}

	screenDC, _, callErr := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, fmt.Errorf("obter contexto da tela: %w", syscallErr(callErr))
	}
	defer procReleaseDC.Call(0, screenDC)
	memoryDC, _, callErr := procCreateCompatibleDC.Call(screenDC)
	if memoryDC == 0 {
		return nil, fmt.Errorf("criar contexto intermediário de captura: %w", syscallErr(callErr))
	}
	defer procDeleteDC.Call(memoryDC)
	bitmap, _, callErr := procCreateCompatibleBitmap.Call(screenDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, fmt.Errorf("alocar bitmap da captura: %w", syscallErr(callErr))
	}
	defer procDeleteObject.Call(bitmap)
	previous, _, _ := procSelectObject.Call(memoryDC, bitmap)
	if previous == 0 {
		return nil, fmt.Errorf("selecionar bitmap de captura")
	}
	defer procSelectObject.Call(memoryDC, previous)
	result, _, callErr := procBitBlt.Call(memoryDC, 0, 0, uintptr(width), uintptr(height), screenDC, uintptr(int32(x)), uintptr(int32(y)), uintptr(srccopy|captureblt))
	if result == 0 {
		return nil, fmt.Errorf("copiar pixels da área de trabalho: %w", syscallErr(callErr))
	}

	pixelCount := width * height
	if pixelCount <= 0 || int64(pixelCount)*4 > int64(maxSourcePixels)*4 {
		return nil, fmt.Errorf("captura excede o limite seguro de pixels")
	}
	pixels := make([]byte, pixelCount*4)
	info := bitmapInfo{Header: bitmapInfoHeader{
		Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(width), Height: int32(-height), Planes: 1, BitCount: 32, Compression: 0,
	}}
	scanLines, _, callErr := procGetDIBits.Call(memoryDC, bitmap, 0, uintptr(height), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&info)), dibRGBColors)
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

func makeCaptureHelperDPIAware() {
	if err := procSetProcessDpiAwareness.Find(); err == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == (HANDLE)-4.
		if result, _, _ := procSetProcessDpiAwareness.Call(uintptr(^uint64(3))); result != 0 {
			return
		}
	}
	if err := procSetProcessDPIAware.Find(); err == nil {
		_, _, _ = procSetProcessDPIAware.Call()
	}
}

func getSystemMetric(index int) int32 {
	value, _, _ := procGetSystemMetrics.Call(uintptr(index))
	return int32(value)
}

// lastThreadDesktopName registra o desktop ao qual o thread de captura está
// anexado — a troca só acontece quando o desktop de input muda.
var lastThreadDesktopName string

// followInputDesktop anexa o thread corrente ao desktop de input ativo do
// console — "default" na área de trabalho, "winlogon" na tela de logon e o
// desktop seguro durante prompts de UAC. É o mecanismo documentado no estudo
// do agente DW Service (windowsdesktop.cpp::setCurrentThread): captura e
// injeção acompanham o desktop que o usuário/operador está vendo, em vez de
// falhar fora do default. Retorna o nome do desktop ativo e se houve troca.
// Sem privilégio SYSTEM o anexo ao desktop seguro falha — degradação com erro
// explícito, o mesmo comportamento de antes da 0.6.6.
func followInputDesktop() (string, bool, error) {
	access := uintptr(desktopAccessAll)
	desktop, _, callErr := procOpenInputDesktop.Call(0, 0, access)
	if desktop == 0 {
		return "", false, fmt.Errorf("não foi possível inspecionar o desktop interativo: %w", syscallErr(callErr))
	}
	defer procCloseDesktop.Call(desktop)
	var buffer [256]uint16
	var needed uint32
	result, _, callErr := procGetUserObjectInfo.Call(desktop, uoiName, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)*2), uintptr(unsafe.Pointer(&needed)))
	if result == 0 {
		return "", false, fmt.Errorf("não foi possível identificar o desktop interativo: %w", syscallErr(callErr))
	}
	name := strings.TrimSpace(windows.UTF16ToString(buffer[:]))
	// A anexação só pode acontecer quando o desktop de input difere do desktop
	// REAL do thread — nunca pelo registro em cache. Descoberta da investigação
	// da 0.7.1: SetThreadDesktop redundante (anexar ao desktop em que o thread
	// já está) corrompe a capacidade de injeção do thread — SendInput passa a
	// falhar com ERROR_ACCESS_DENIED dali em diante, mesmo no desktop default
	// do próprio usuário. O mecanismo exato é interno do win32k, mas o efeito
	// foi reproduzido e isolado em laboratório: mesma sessão, mesmo usuário,
	// a única variável é a anexação redundante. Como o helper já nasce no
	// desktop default da sessão interativa, na prática a anexação só acontece
	// nas trocas genuínas (UAC, logon) — onde ela é indispensável.
	current := currentThreadDesktopName()
	if strings.EqualFold(name, current) {
		lastThreadDesktopName = name
		return name, false, nil
	}
	attached, _, attachErr := procSetThreadDesktop.Call(desktop)
	if attached == 0 {
		return name, false, fmt.Errorf("sem permissão para acompanhar o desktop %s (controle completo exige o agente como serviço): %w", name, syscallErr(attachErr))
	}
	changed := lastThreadDesktopName != ""
	lastThreadDesktopName = name
	return name, changed, nil
}

// currentThreadDesktopName informa o nome do desktop ao qual o thread corrente
// está anexado — a referência real para decidir se a troca é necessária.
func currentThreadDesktopName() string {
	threadDesktop, _, _ := procGetThreadDesktop.Call(uintptr(windows.GetCurrentThreadId()))
	if threadDesktop == 0 {
		return ""
	}
	var buffer [256]uint16
	var needed uint32
	result, _, _ := procGetUserObjectInfo.Call(threadDesktop, uoiName, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)*2), uintptr(unsafe.Pointer(&needed)))
	if result == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(buffer[:]))
}

// currentInputDesktopName informa o desktop de input ativo sem alterar o
// anexo do thread — usado em decisões de UX/diagnóstico.
func currentInputDesktopName() string {
	desktop, _, _ := procOpenInputDesktop.Call(0, 0, desktopReadObjects)
	if desktop == 0 {
		return ""
	}
	defer procCloseDesktop.Call(desktop)
	var buffer [256]uint16
	var needed uint32
	result, _, _ := procGetUserObjectInfo.Call(desktop, uoiName, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)*2), uintptr(unsafe.Pointer(&needed)))
	if result == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(buffer[:]))
}

func syscallErr(err error) error {
	if err == syscall.Errno(0) {
		return fmt.Errorf("chamada do sistema falhou sem código detalhado")
	}
	return err
}
