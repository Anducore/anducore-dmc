package desktopcapture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/image/draw"
)

const (
	defaultMaxWidth    = 1920
	defaultMaxHeight   = 1080
	maximumMaxWidth    = 4096
	maximumMaxHeight   = 4096
	defaultJPEGQuality = 75
	minimumJPEGQuality = 45
	maximumJPEGQuality = 90
	maxEncodedBytes    = 3 * 1024 * 1024
	maxSourceWidth     = 16384
	maxSourceHeight    = 16384
	maxSourcePixels    = 64_000_000
)

// Capturer captura uma imagem estática da sessão gráfica local. Implementações
// de plataforma nunca devem retornar imagem simulada: indisponibilidade de
// sessão, desktop seguro, bloqueio de tela ou ausência de ferramenta precisa
// ser representada como erro explícito.
type Capturer struct {
	capturePlatform func(ctx context.Context, request normalizedCaptureRequest) (platformCapture, error)
}

func NewCapturer() *Capturer {
	return &Capturer{capturePlatform: capturePlatformDesktop}
}

type normalizedCaptureRequest struct {
	MaxWidth    uint32
	MaxHeight   uint32
	JPEGQuality uint32
	Method      string
}

type platformCapture struct {
	ImagePNG          []byte
	DecodedImage      image.Image
	PreencodedJPEG    []byte
	Preencoded        bool
	Encoding          encodingMetadata
	Mechanism         string
	CaptureDurationMS uint64
	Warnings          []string
}

type encodingMetadata struct {
	Width            uint32
	Height           uint32
	SourceWidth      uint32
	SourceHeight     uint32
	EncodeDurationMS uint64
}

func normalizeRequest(request *agentv1.DesktopCaptureRequest) normalizedCaptureRequest {
	normalized := normalizedCaptureRequest{MaxWidth: defaultMaxWidth, MaxHeight: defaultMaxHeight, JPEGQuality: defaultJPEGQuality}
	if request == nil {
		return normalized
	}
	if request.MaxWidth > 0 {
		normalized.MaxWidth = request.MaxWidth
	}
	if request.MaxHeight > 0 {
		normalized.MaxHeight = request.MaxHeight
	}
	if request.JpegQuality > 0 {
		normalized.JPEGQuality = request.JpegQuality
	}
	normalized.MaxWidth = clampUint32(normalized.MaxWidth, 320, maximumMaxWidth)
	normalized.MaxHeight = clampUint32(normalized.MaxHeight, 240, maximumMaxHeight)
	normalized.JPEGQuality = clampUint32(normalized.JPEGQuality, minimumJPEGQuality, maximumJPEGQuality)
	normalized.Method = strings.ToLower(strings.TrimSpace(request.Method))
	return normalized
}

func clampUint32(value, minimum, maximum uint32) uint32 {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func validateSourceBounds(bounds image.Rectangle) error {
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= 0 || height <= 0 {
		return fmt.Errorf("dimensões de captura inválidas")
	}
	if width > maxSourceWidth || height > maxSourceHeight || int64(width)*int64(height) > maxSourcePixels {
		return fmt.Errorf("dimensões de captura %dx%d excedem o limite seguro", width, height)
	}
	return nil
}

func scaledDimensions(width, height, maxWidth, maxHeight int) (int, int) {
	if width <= 0 || height <= 0 {
		return 0, 0
	}
	scale := math.Min(float64(maxWidth)/float64(width), float64(maxHeight)/float64(height))
	if scale > 1 {
		scale = 1
	}
	targetWidth := int(math.Round(float64(width) * scale))
	targetHeight := int(math.Round(float64(height) * scale))
	if targetWidth < 1 {
		targetWidth = 1
	}
	if targetHeight < 1 {
		targetHeight = 1
	}
	return targetWidth, targetHeight
}

func encodeJPEGWithinLimit(source image.Image, maxWidth, maxHeight, quality uint32) ([]byte, encodingMetadata, error) {
	if err := validateSourceBounds(source.Bounds()); err != nil {
		return nil, encodingMetadata{}, err
	}
	started := time.Now()
	sourceWidth := source.Bounds().Dx()
	sourceHeight := source.Bounds().Dy()
	targetWidth, targetHeight := scaledDimensions(sourceWidth, sourceHeight, int(maxWidth), int(maxHeight))
	if targetWidth == 0 || targetHeight == 0 {
		return nil, encodingMetadata{}, fmt.Errorf("limites de imagem inválidos")
	}

	currentQuality := int(quality)
	scaleFactor := 1.0
	var lastData []byte
	var lastWidth, lastHeight int
	for attempt := 0; attempt < 5; attempt++ {
		attemptWidth := int(math.Round(float64(targetWidth) * scaleFactor))
		attemptHeight := int(math.Round(float64(targetHeight) * scaleFactor))
		if attemptWidth < 1 {
			attemptWidth = 1
		}
		if attemptHeight < 1 {
			attemptHeight = 1
		}
		var working image.Image = source
		if attemptWidth != sourceWidth || attemptHeight != sourceHeight {
			resized := image.NewNRGBA(image.Rect(0, 0, attemptWidth, attemptHeight))
			draw.CatmullRom.Scale(resized, resized.Bounds(), source, source.Bounds(), draw.Over, nil)
			working = resized
		}
		var buffer bytes.Buffer
		if err := jpeg.Encode(&buffer, working, &jpeg.Options{Quality: currentQuality}); err != nil {
			return nil, encodingMetadata{}, fmt.Errorf("codificar captura em JPEG: %w", err)
		}
		lastData = buffer.Bytes()
		lastWidth = attemptWidth
		lastHeight = attemptHeight
		if len(lastData) <= maxEncodedBytes {
			return lastData, encodingMetadata{
				Width: uint32(lastWidth), Height: uint32(lastHeight), SourceWidth: uint32(sourceWidth), SourceHeight: uint32(sourceHeight), EncodeDurationMS: uint64(time.Since(started).Milliseconds()),
			}, nil
		}
		if currentQuality > 55 {
			currentQuality = 55
			continue
		}
		scaleFactor *= 0.82
	}
	return nil, encodingMetadata{}, fmt.Errorf("captura codificada excede o limite seguro de %d bytes", maxEncodedBytes)
}

func decodeCapturedPNG(data []byte) (image.Image, error) {
	if len(data) < 8 || !bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return nil, errors.New("a saída de captura não é um PNG válido")
	}
	limited := bytes.NewReader(data)
	decoded, err := png.Decode(limited)
	if err != nil {
		return nil, fmt.Errorf("decodificar PNG da captura: %w", err)
	}
	if err := validateSourceBounds(decoded.Bounds()); err != nil {
		return nil, err
	}
	return decoded, nil
}

func resultError(captureID, state, message string) *agentv1.DesktopCaptureResult {
	return &agentv1.DesktopCaptureResult{CaptureId: captureID, State: state, Error: message, TimestampMs: time.Now().UnixMilli()}
}

// CaptureDesktop executa a captura e normaliza o resultado operacional. A
// imagem final nunca é gravada em disco pelo agente nesta etapa.
func (c *Capturer) CaptureDesktop(ctx context.Context, request *agentv1.DesktopCaptureRequest) *agentv1.DesktopCaptureResult {
	if request == nil {
		return resultError("", "failed", "solicitação de captura inválida")
	}
	if c == nil || c.capturePlatform == nil {
		return resultError(request.CaptureId, "unsupported", "este agente não suporta captura de desktop nesta plataforma")
	}
	normalized := normalizeRequest(request)
	capture, err := c.capturePlatform(ctx, normalized)
	if err != nil {
		state := "failed"
		if errors.Is(err, errPlatformUnsupported) {
			state = "unsupported"
		}
		return resultError(request.CaptureId, state, err.Error())
	}
	var encoded []byte
	var metadata encodingMetadata
	if capture.Preencoded {
		if len(capture.PreencodedJPEG) < 4 || len(capture.PreencodedJPEG) > maxEncodedBytes || capture.PreencodedJPEG[0] != 0xff || capture.PreencodedJPEG[1] != 0xd8 {
			return resultError(request.CaptureId, "failed", "imagem JPEG da captura está inválida ou excede o limite seguro")
		}
		encoded = capture.PreencodedJPEG
		metadata = capture.Encoding
	} else {
		var source image.Image
		if capture.DecodedImage != nil {
			source = capture.DecodedImage
		} else {
			source, err = decodeCapturedPNG(capture.ImagePNG)
			if err != nil {
				return resultError(request.CaptureId, "failed", err.Error())
			}
		}
		encoded, metadata, err = encodeJPEGWithinLimit(source, normalized.MaxWidth, normalized.MaxHeight, normalized.JPEGQuality)
		if err != nil {
			return resultError(request.CaptureId, "failed", err.Error())
		}
	}
	return &agentv1.DesktopCaptureResult{
		CaptureId:         request.CaptureId,
		State:             "ok",
		Mechanism:         capture.Mechanism,
		ImageData:         encoded,
		ImageFormat:       "jpeg",
		Width:             metadata.Width,
		Height:            metadata.Height,
		SourceWidth:       metadata.SourceWidth,
		SourceHeight:      metadata.SourceHeight,
		CaptureDurationMs: capture.CaptureDurationMS,
		EncodeDurationMs:  metadata.EncodeDurationMS,
		TimestampMs:       time.Now().UnixMilli(),
		Warnings:          capture.Warnings,
	}
}

var errPlatformUnsupported = errors.New("captura de desktop não suportada")

// platformCapabilities descreve os mecanismos de captura utilizáveis na sessão
// gráfica ativa, em formato neutro convertido para o contrato Protobuf.
type platformCapabilities struct {
	SessionType               string
	SessionUsername           string
	DesktopEnvironment        string
	DistroID                  string
	AvailableMethods          []string
	GnomeScreenshotInstalled  bool
	AptAvailable              bool
	CanInstallGnomeScreenshot bool
}

// ProbeCaptureCapabilities sonda os mecanismos realmente disponíveis sem
// executar nenhuma captura.
func (c *Capturer) ProbeCaptureCapabilities(ctx context.Context, requestID string) *agentv1.DesktopCaptureCapabilitiesReport {
	report := &agentv1.DesktopCaptureCapabilitiesReport{RequestId: requestID}
	probeCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	capabilities, err := probePlatformCapabilities(probeCtx)
	if err != nil {
		report.State = "failed"
		report.Error = err.Error()
		return report
	}
	report.State = "ok"
	report.SessionType = capabilities.SessionType
	report.SessionUsername = capabilities.SessionUsername
	report.DesktopEnvironment = capabilities.DesktopEnvironment
	report.DistroId = capabilities.DistroID
	report.AvailableMethods = capabilities.AvailableMethods
	report.GnomeScreenshotInstalled = capabilities.GnomeScreenshotInstalled
	report.AptAvailable = capabilities.AptAvailable
	report.CanInstallGnomeScreenshot = capabilities.CanInstallGnomeScreenshot
	return report
}

// InstallCaptureTool instala uma ferramenta de captura ausente usando somente
// a whitelist estrita da plataforma; nomes arbitrários nunca são aceitos.
func (c *Capturer) InstallCaptureTool(ctx context.Context, request *agentv1.DesktopCaptureToolInstallRequest) *agentv1.DesktopCaptureToolInstallResult {
	result := &agentv1.DesktopCaptureToolInstallResult{TimestampMs: time.Now().UnixMilli()}
	if request == nil {
		result.State = "failed"
		result.Error = "solicitação de instalação inválida"
		return result
	}
	result.InstallId = request.InstallId
	tool := strings.ToLower(strings.TrimSpace(request.Tool))
	if tool != "gnome-screenshot" {
		result.State = "unsupported"
		result.Error = "ferramenta não permitida; somente gnome-screenshot pode ser instalada nesta etapa"
		return result
	}
	installCtx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	installed, outputTail, err := installPlatformCaptureTool(installCtx, tool)
	result.OutputTail = outputTail
	if err != nil {
		result.State = "failed"
		if errors.Is(err, errPlatformUnsupported) {
			result.State = "unsupported"
		}
		result.Error = err.Error()
	}
	result.GnomeScreenshotInstalled = installed
	if installed {
		result.State = "ok"
		result.Error = ""
	} else if result.State == "" {
		result.State = "failed"
		if result.Error == "" {
			result.Error = "ferramenta não ficou disponível após a instalação"
		}
	}
	return result
}
