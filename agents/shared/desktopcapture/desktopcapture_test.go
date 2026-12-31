package desktopcapture

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func TestNormalizeRequestAppliesSafeDefaultsAndLimits(t *testing.T) {
	defaults := normalizeRequest(nil)
	if defaults.MaxWidth != defaultMaxWidth || defaults.MaxHeight != defaultMaxHeight || defaults.JPEGQuality != defaultJPEGQuality {
		t.Fatalf("valores padrão inesperados: %#v", defaults)
	}
	limited := normalizeRequest(&agentv1.DesktopCaptureRequest{MaxWidth: 1, MaxHeight: 99999, JpegQuality: 99})
	if limited.MaxWidth != 320 || limited.MaxHeight != maximumMaxHeight || limited.JPEGQuality != maximumJPEGQuality {
		t.Fatalf("limites não aplicados: %#v", limited)
	}
}

func TestEncodeJPEGWithinLimitScalesAndProducesValidJPEG(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 1600, 1000))
	for y := 0; y < 1000; y++ {
		for x := 0; x < 1600; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: uint8(x / 8), G: uint8(y / 8), B: 90, A: 255})
		}
	}
	encoded, metadata, err := encodeJPEGWithinLimit(source, 800, 600, 80)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) < 4 || encoded[0] != 0xff || encoded[1] != 0xd8 || len(encoded) > maxEncodedBytes {
		t.Fatalf("JPEG inválido ou grande demais: %d bytes", len(encoded))
	}
	if metadata.Width != 800 || metadata.Height != 500 || metadata.SourceWidth != 1600 || metadata.SourceHeight != 1000 {
		t.Fatalf("metadados inesperados: %#v", metadata)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("JPEG não decodifica: %v", err)
	}
	if decoded.Bounds().Dx() != 800 || decoded.Bounds().Dy() != 500 {
		t.Fatalf("dimensões decodificadas inesperadas: %v", decoded.Bounds())
	}
}

func TestDecodeCapturedPNGRejectsInvalidData(t *testing.T) {
	if _, err := decodeCapturedPNG([]byte("não é png")); err == nil {
		t.Fatal("PNG inválido foi aceito")
	}
}

func TestCaptureDesktopMapsUnsupportedPlatform(t *testing.T) {
	capturer := &Capturer{capturePlatform: func(context.Context, normalizedCaptureRequest) (platformCapture, error) {
		return platformCapture{}, errors.Join(errPlatformUnsupported, errors.New("sem sessão gráfica"))
	}}
	result := capturer.CaptureDesktop(context.Background(), &agentv1.DesktopCaptureRequest{CaptureId: "cap-test"})
	if result.State != "unsupported" || result.CaptureId != "cap-test" || result.Error == "" || len(result.ImageData) != 0 {
		t.Fatalf("resultado unsupported inesperado: %#v", result)
	}
}

func TestNormalizeRequestPreservesCaptureMethod(t *testing.T) {
	normalized := normalizeRequest(&agentv1.DesktopCaptureRequest{Method: "  Native-X11  "})
	if normalized.Method != "native-x11" {
		t.Fatalf("método não normalizado para minúsculas: %q", normalized.Method)
	}
	empty := normalizeRequest(&agentv1.DesktopCaptureRequest{})
	if empty.Method != "" {
		t.Fatalf("método vazio deveria permanecer vazio para seleção automática: %q", empty.Method)
	}
}

func TestInstallCaptureToolRejectsToolsOutsideWhitelist(t *testing.T) {
	capturer := NewCapturer()
	for _, tool := range []string{"ffmpeg", "grim", "../../etc/passwd", "gnome-screenshot; rm -rf /", ""} {
		result := capturer.InstallCaptureTool(context.Background(), &agentv1.DesktopCaptureToolInstallRequest{InstallId: "inst-test", Tool: tool})
		if result.State != "unsupported" {
			t.Fatalf("ferramenta %q não recusada pela whitelist: %#v", tool, result)
		}
		if result.Error == "" {
			t.Fatalf("recusa de %q sem explicação operacional", tool)
		}
	}
}

func TestInstallCaptureToolRejectsNilRequest(t *testing.T) {
	capturer := NewCapturer()
	result := capturer.InstallCaptureTool(context.Background(), nil)
	if result.State != "failed" || result.Error == "" {
		t.Fatalf("solicitação nula deveria falhar explicitamente: %#v", result)
	}
}
