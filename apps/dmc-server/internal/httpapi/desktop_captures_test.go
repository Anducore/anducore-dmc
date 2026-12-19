package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type fakeDesktopCaptureHandler struct {
	requests chan *agentv1.DesktopCaptureRequest
	image    []byte
}

func (h *fakeDesktopCaptureHandler) CaptureDesktop(_ context.Context, request *agentv1.DesktopCaptureRequest) *agentv1.DesktopCaptureResult {
	h.requests <- request
	return &agentv1.DesktopCaptureResult{
		CaptureId: request.CaptureId, State: "ok", Mechanism: "fake_capture", ImageData: append([]byte(nil), h.image...), ImageFormat: "jpeg",
		Width: 320, Height: 200, SourceWidth: 1600, SourceHeight: 1000, CaptureDurationMs: 12, EncodeDurationMs: 8, TimestampMs: time.Now().UnixMilli(),
	}
}

func (h *fakeDesktopCaptureHandler) ProbeCaptureCapabilities(_ context.Context, requestID string) *agentv1.DesktopCaptureCapabilitiesReport {
	return &agentv1.DesktopCaptureCapabilitiesReport{RequestId: requestID, State: "ok", SessionType: "x11", AvailableMethods: []string{"native-x11"}}
}

func (h *fakeDesktopCaptureHandler) InstallCaptureTool(_ context.Context, request *agentv1.DesktopCaptureToolInstallRequest) *agentv1.DesktopCaptureToolInstallResult {
	return &agentv1.DesktopCaptureToolInstallResult{InstallId: request.InstallId, State: "ok", GnomeScreenshotInstalled: true, TimestampMs: time.Now().UnixMilli()}
}

func testJPEGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x % 255), G: uint8(y % 255), B: 120, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func waitDesktopCaptureState(t *testing.T, handler http.Handler, cookie *http.Cookie, deviceID, captureID, wanted string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-captures/"+captureID, nil, cookie, false)
		if response.Code == http.StatusOK {
			capture := decodeResponse(t, response)["capture"].(map[string]any)
			if capture["state"] == wanted {
				return capture
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("captura não chegou ao estado %s", wanted)
	return nil
}

func TestDesktopCapturePipelineAndImageRetrieval(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopCaptureAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	captureHandler := &fakeDesktopCaptureHandler{requests: make(chan *agentv1.DesktopCaptureRequest, 1), image: testJPEGBytes(t)}
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopCaptureAgentVersion, agentcore.OperationHandlers{DesktopCapture: captureHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-captures", []byte(`{"max_width":800,"max_height":600,"jpeg_quality":80}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar captura status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)["capture"].(map[string]any)
	captureID := created["id"].(string)
	select {
	case request := <-captureHandler.requests:
		if request.MaxWidth != 800 || request.MaxHeight != 600 || request.JpegQuality != 80 {
			t.Fatalf("opções entregues ao agente inesperadas: %#v", request)
		}
		if request.ConsentMode != remoteAccessConsentDisabled || request.RequestedBy == "" {
			t.Fatalf("metadados de consentimento/solicitante inesperados: %#v", request)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu solicitação de captura")
	}

	completed := waitDesktopCaptureState(t, handler, cookie, deviceID, captureID, "completed")
	if completed["mechanism"] != "fake_capture" || completed["image_format"] != "jpeg" || completed["width"] != float64(320) || completed["image_bytes"].(float64) == 0 {
		t.Fatalf("captura concluída inesperada: %#v", completed)
	}
	if _, exists := completed["image_data"]; exists {
		t.Fatalf("metadados da captura não devem transportar image_data em JSON: %#v", completed)
	}

	request, err := http.NewRequest(http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-captures/"+captureID+"/image", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(cookie)
	imageResponse := httptest.NewRecorder()
	handler.ServeHTTP(imageResponse, request)
	if imageResponse.Code != http.StatusOK || imageResponse.Header().Get("Content-Type") != "image/jpeg" || !bytes.Equal(imageResponse.Body.Bytes(), captureHandler.image) {
		t.Fatalf("imagem da captura status=%d content-type=%s bytes=%d", imageResponse.Code, imageResponse.Header().Get("Content-Type"), imageResponse.Body.Len())
	}
	if imageResponse.Header().Get("Cache-Control") == "" {
		t.Fatal("imagem sensível sem Cache-Control de não armazenamento")
	}

	cancel()
	select {
	case <-agentDone:
	case <-time.After(2 * time.Second):
		t.Fatal("agente de teste não encerrou")
	}
}

func TestDesktopCaptureRequiresConsentWhenEnabled(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopCaptureAgentVersion)
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/server-settings", []byte(`{"remote_access_consent_mode":"consent","remote_access_consent_timeout_seconds":15}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("configurar consentimento status=%d body=%s", response.Code, response.Body.String())
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	captureHandler := &fakeDesktopCaptureHandler{requests: make(chan *agentv1.DesktopCaptureRequest, 1), image: testJPEGBytes(t)}
	consentHandler := &denyingLocalConsentHandler{requests: make(chan agentcore.LocalConsentRequest, 1)}
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopCaptureAgentVersion, agentcore.OperationHandlers{DesktopCapture: captureHandler, LocalConsent: consentHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-captures", []byte(`{}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar captura com consentimento status=%d body=%s", response.Code, response.Body.String())
	}
	captureID := decodeResponse(t, response)["capture"].(map[string]any)["id"].(string)
	select {
	case consentRequest := <-consentHandler.requests:
		if consentRequest.Mode != "consent" || consentRequest.TimeoutSeconds != 15 || consentRequest.Operation == "" {
			t.Fatalf("solicitação de consentimento inesperada: %#v", consentRequest)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não avaliou consentimento local")
	}
	failed := waitDesktopCaptureState(t, handler, cookie, deviceID, captureID, "failed")
	if failed["error"] == "" {
		t.Fatalf("captura recusada sem erro operacional: %#v", failed)
	}
	select {
	case <-captureHandler.requests:
		t.Fatal("captura executou mesmo sem consentimento local")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestDesktopCaptureRBACGrantAndValidation(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_desktop_rbac", "operator")
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumDesktopCaptureAgentVersion)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-captures", []byte(`{}`), operatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator sem concessão desktop status=%d body=%s", response.Code, response.Body.String())
	}
	grantBody, _ := json.Marshal(map[string]any{"role": "operator", "permission": "desktop"})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/remote-access-grants", grantBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar concessão desktop status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-captures", []byte(`{}`), operatorCookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("operator com concessão não passou autorização (esperava offline 409): status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-captures", []byte(`{"max_width":8192}`), adminCookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("dimensão inválida aceita status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/remote-access", nil, operatorCookie, false)
	if response.Code != http.StatusOK || !decodeResponse(t, response)["access"].(map[string]any)["desktop"].(map[string]any)["allowed"].(bool) {
		t.Fatalf("acesso efetivo desktop inesperado status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDesktopCaptureResultsAreLimitedToRequesterOrAdmin(t *testing.T) {
	server, db := newTestServer(t)
	handler := server.Handler()
	adminCookie := createVerifiedAdminSession(t, handler)
	ownerCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_capture_owner", "operator")
	otherCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_capture_other", "operator")
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumDesktopCaptureAgentVersion)
	grantBody, _ := json.Marshal(map[string]any{"role": "operator", "permission": "desktop"})
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/remote-access-grants", grantBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar concessão desktop status=%d body=%s", response.Code, response.Body.String())
	}

	var ownerID string
	if err := db.QueryRow(`SELECT id FROM users WHERE username = ?`, "operator_capture_owner").Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	operation := &desktopCaptureOperation{
		id: "deskcap_ownership", deviceID: deviceID, userID: ownerID, createdAt: time.Now().Add(-time.Second), completedAt: time.Now(),
		done:   make(chan struct{}),
		result: &agentv1.DesktopCaptureResult{CaptureId: "deskcap_ownership", State: "ok", Mechanism: "fake_capture", ImageData: testJPEGBytes(t), ImageFormat: "jpeg", Width: 320, Height: 200, SourceWidth: 1600, SourceHeight: 1000, TimestampMs: time.Now().UnixMilli()},
	}
	close(operation.done)
	server.desktopCaptureOps.results[operation.id] = operation

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-captures/"+operation.id, nil, ownerCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("solicitante não acessou própria captura status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-captures/"+operation.id, nil, otherCookie, false)
	if response.Code != http.StatusNotFound {
		t.Fatalf("outro operator acessou captura alheia status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-captures/"+operation.id+"/image", nil, otherCookie, false)
	if response.Code != http.StatusNotFound {
		t.Fatalf("outro operator acessou imagem alheia status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-captures/"+operation.id, nil, adminCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("admin não acessou captura para auditoria operacional status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-captures", nil, ownerCookie, false)
	if response.Code != http.StatusOK || len(decodeResponse(t, response)["captures"].([]any)) != 1 {
		t.Fatalf("lista do solicitante inesperada status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-captures", nil, otherCookie, false)
	if response.Code != http.StatusOK || len(decodeResponse(t, response)["captures"].([]any)) != 0 {
		t.Fatalf("lista de outro operator expôs captura alheia status=%d body=%s", response.Code, response.Body.String())
	}
}
