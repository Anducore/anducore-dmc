//go:build windows

package desktopcapture

import (
	"bytes"
	"testing"
)

func TestWindowsCaptureHelperOutputRoundTrip(t *testing.T) {
	imageData := []byte{0xff, 0xd8, 1, 2, 3, 0xff, 0xd9}
	metadata := captureHelperMetadata{
		ImageFormat: "jpeg", Width: 320, Height: 200, SourceWidth: 1600, SourceHeight: 1000,
		CaptureDurationMS: 12, EncodeDurationMS: 8, Mechanism: "windows_gdi_session_helper", Warnings: []string{"aviso"},
	}
	var buffer bytes.Buffer
	if err := writeCaptureHelperOutput(&buffer, metadata, imageData); err != nil {
		t.Fatal(err)
	}
	parsed, err := parseWindowsCaptureHelperOutput(buffer.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(parsed.image, imageData) || parsed.metadata.Width != 320 || parsed.metadata.SourceHeight != 1000 || len(parsed.metadata.Warnings) != 1 {
		t.Fatalf("roundtrip inesperado: %#v bytes=%d", parsed.metadata, len(parsed.image))
	}
}

func TestWindowsCaptureHelperOutputRejectsInvalidEnvelope(t *testing.T) {
	if _, err := parseWindowsCaptureHelperOutput([]byte{0, 0, 0}); err == nil {
		t.Fatal("envelope curto foi aceito")
	}
	if _, err := parseWindowsCaptureHelperOutput([]byte{0, 0, 0, 2, '{', '}'}); err == nil {
		t.Fatal("envelope sem imagem foi aceito")
	}
}
