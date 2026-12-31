package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	httptest "net/http/httptest"
)

func TestDesktopCaptureMethodPassthroughAndValidation(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopCaptureAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	captureHandler := &fakeDesktopCaptureHandler{requests: make(chan *agentv1.DesktopCaptureRequest, 1), image: testJPEGBytes(t)}
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopCaptureAgentVersion, agentcore.OperationHandlers{DesktopCapture: captureHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-captures", []byte(`{"method":"native-x11"}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("captura com método status=%d body=%s", response.Code, response.Body.String())
	}
	firstCaptureID := decodeResponse(t, response)["capture"].(map[string]any)["id"].(string)
	select {
	case request := <-captureHandler.requests:
		if request.Method != "native-x11" {
			t.Fatalf("método repassado ao agente inesperado: %q", request.Method)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu solicitação de captura com método")
	}

	waitDesktopCaptureState(t, handler, cookie, deviceID, firstCaptureID, "completed")

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-captures", []byte(`{"method":"nao-existe"}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("método inválido aceito status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-captures", []byte(`{}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("captura automática status=%d body=%s", response.Code, response.Body.String())
	}
	autoCaptureID := decodeResponse(t, response)["capture"].(map[string]any)["id"].(string)
	select {
	case request := <-captureHandler.requests:
		if request.Method != "auto" {
			t.Fatalf("método automático normalizado inesperado: %q", request.Method)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu captura automática")
	}
	waitDesktopCaptureState(t, handler, cookie, deviceID, autoCaptureID, "completed")
}

func TestDesktopCaptureCapabilitiesProbe(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopCaptureExtrasAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	captureHandler := &fakeDesktopCaptureHandler{requests: make(chan *agentv1.DesktopCaptureRequest, 1), image: testJPEGBytes(t)}
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopCaptureExtrasAgentVersion, agentcore.OperationHandlers{DesktopCapture: captureHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-capture-capabilities", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("sondagem de capacidades status=%d body=%s", response.Code, response.Body.String())
	}
	capabilities := decodeResponse(t, response)["capabilities"].(map[string]any)
	if capabilities["state"] != "ok" || capabilities["session_type"] != "x11" {
		t.Fatalf("capacidades inesperadas: %#v", capabilities)
	}
	methods, ok := capabilities["available_methods"].([]any)
	if !ok || len(methods) == 0 || methods[0] != "native-x11" {
		t.Fatalf("métodos disponíveis inesperados: %#v", capabilities["available_methods"])
	}
}

func TestDesktopCaptureCapabilitiesUnsupportedOnOlderAgent(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopCaptureAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	captureHandler := &fakeDesktopCaptureHandler{requests: make(chan *agentv1.DesktopCaptureRequest, 1), image: testJPEGBytes(t)}
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopCaptureAgentVersion, agentcore.OperationHandlers{DesktopCapture: captureHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-capture-capabilities", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("sondagem em agente antigo status=%d body=%s", response.Code, response.Body.String())
	}
	capabilities := decodeResponse(t, response)["capabilities"].(map[string]any)
	if capabilities["state"] != "unsupported" {
		t.Fatalf("capacidades de agente antigo inesperadas: %#v", capabilities)
	}
}

func TestDesktopCaptureToolInstallPipelineAndRBAC(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_desktop_install", "operator")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDeviceForOS(t, handler, adminCookie, minimumDesktopCaptureExtrasAgentVersion, "linux", "Ubuntu 26.04 LTS")

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-capture-tool-installs", []byte(`{"tool":"gnome-screenshot"}`), operatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("instalação por operator status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-capture-tool-installs", []byte(`{"tool":"ffmpeg"}`), adminCookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("ferramenta fora da whitelist status=%d body=%s", response.Code, response.Body.String())
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	captureHandler := &fakeDesktopCaptureHandler{requests: make(chan *agentv1.DesktopCaptureRequest, 1), image: testJPEGBytes(t)}
	cancel, _ := connectRemoteOperationsAgentForOS(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopCaptureExtrasAgentVersion, "linux", "Ubuntu 26.04 LTS", agentcore.OperationHandlers{DesktopCapture: captureHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, adminCookie, deviceID)

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-capture-tool-installs", []byte(`{"tool":"gnome-screenshot"}`), adminCookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar instalação status=%d body=%s", response.Code, response.Body.String())
	}
	installID := decodeResponse(t, response)["install"].(map[string]any)["id"].(string)

	deadline := time.Now().Add(3 * time.Second)
	var finished map[string]any
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-capture-tool-installs/"+installID, nil, adminCookie, false)
		if response.Code == http.StatusOK {
			install := decodeResponse(t, response)["install"].(map[string]any)
			if install["state"] == "ok" {
				finished = install
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if finished == nil {
		t.Fatal("instalação não chegou ao estado ok")
	}
	if finished["gnome_screenshot_installed"] != true {
		t.Fatalf("instalação sem confirmação da ferramenta: %#v", finished)
	}
}
