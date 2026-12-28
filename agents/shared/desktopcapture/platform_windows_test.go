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

func TestChooseWindowsCaptureSessionPrefersPhysicalConsole(t *testing.T) {
	sessions := []windowsCaptureSession{
		{SessionID: 3, State: captureWTSConnectStateActive, User: "rdp1"},
		{SessionID: 1, State: captureWTSConnectStateActive, User: "console.user"},
		{SessionID: 7, State: captureWTSConnectStateActive, User: "rdp2"},
	}
	chosen, err := chooseWindowsCaptureSession(sessions, 1, "")
	if err != nil || chosen.SessionID != 1 {
		t.Fatalf("automático deveria preferir o console físico: %#v err=%v", chosen, err)
	}
}

func TestChooseWindowsCaptureSessionPrefersConsoleEvenWithoutUser(t *testing.T) {
	// Console físico em tela de logon (sem usuário) ainda é a "tela do
	// computador" esperada — e o caminho do logon remoto.
	sessions := []windowsCaptureSession{
		{SessionID: 3, State: captureWTSConnectStateActive, User: "rdp1"},
		{SessionID: 1, State: captureWTSConnectStateActive},
	}
	chosen, err := chooseWindowsCaptureSession(sessions, 1, "")
	if err != nil || chosen.SessionID != 1 {
		t.Fatalf("console sem usuário deveria vencer sessões RDP: %#v err=%v", chosen, err)
	}
}

func TestChooseWindowsCaptureSessionFallsBackToFirstUserSession(t *testing.T) {
	// Sem sessão de console na enumeração, vale a regra anterior: primeira
	// sessão com usuário ativa, depois conectada.
	sessions := []windowsCaptureSession{
		{SessionID: 9, State: captureWTSConnectStateConnected, User: "conectado"},
		{SessionID: 3, State: captureWTSConnectStateActive, User: "rdp1"},
	}
	chosen, err := chooseWindowsCaptureSession(sessions, 0xFFFFFFFF, "")
	if err != nil || chosen.SessionID != 3 {
		t.Fatalf("fallback deveria escolher a primeira ativa com usuário: %#v err=%v", chosen, err)
	}
}

func TestChooseWindowsCaptureSessionExplicitTarget(t *testing.T) {
	sessions := []windowsCaptureSession{
		{SessionID: 1, State: captureWTSConnectStateActive, User: "console.user"},
		{SessionID: 5, State: captureWTSConnectStateActive, User: "rdp1"},
	}
	chosen, err := chooseWindowsCaptureSession(sessions, 1, "5")
	if err != nil || chosen.SessionID != 5 {
		t.Fatalf("seleção explícita deveria honrar a sessão alvo: %#v err=%v", chosen, err)
	}
}

func TestChooseWindowsCaptureSessionExplicitTargetValidation(t *testing.T) {
	sessions := []windowsCaptureSession{
		{SessionID: 1, State: captureWTSConnectStateActive, User: "console.user"},
		{SessionID: 5, State: 4 /* WTSDisconnected */, User: "ausente"},
	}
	if _, err := chooseWindowsCaptureSession(sessions, 1, "abc"); err == nil {
		t.Fatal("seleção não numérica foi aceita")
	}
	if _, err := chooseWindowsCaptureSession(sessions, 1, "42"); err == nil {
		t.Fatal("sessão inexistente foi aceita")
	}
	if _, err := chooseWindowsCaptureSession(sessions, 1, "5"); err == nil {
		t.Fatal("sessão desconectada foi aceita")
	}
}

func TestChooseWindowsCaptureSessionPrelogonConsoleFallback(t *testing.T) {
	// Nenhuma sessão utilizável na enumeração e console existente: pré-logon.
	if _, err := chooseWindowsCaptureSession(nil, 2, ""); err != nil {
		t.Fatalf("console pré-logon deveria ser escolhido: %v", err)
	}
	if _, err := chooseWindowsCaptureSession(nil, 0xFFFFFFFF, ""); err == nil {
		t.Fatal("ausência total de sessão deveria falhar")
	}
}
