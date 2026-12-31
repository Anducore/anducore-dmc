package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type fakeTerminalHandler struct {
	opened  chan *agentv1.TerminalOpenRequest
	inputs  chan []byte
	resizes chan *agentv1.TerminalResize
	closes  chan string
}

func newFakeTerminalHandler() *fakeTerminalHandler {
	return &fakeTerminalHandler{
		opened:  make(chan *agentv1.TerminalOpenRequest, 1),
		inputs:  make(chan []byte, 4),
		resizes: make(chan *agentv1.TerminalResize, 4),
		closes:  make(chan string, 4),
	}
}

func (h *fakeTerminalHandler) Open(_ context.Context, request *agentv1.TerminalOpenRequest, reporter agentcore.TerminalReporter) {
	h.opened <- request
	_ = reporter.State(request.SessionId, "open", "terminal de teste aberto", 0)
	_ = reporter.Output(request.SessionId, []byte("PS C:\\> "), 1)
}

func (h *fakeTerminalHandler) Input(_ string, data []byte) {
	h.inputs <- append([]byte(nil), data...)
}

func (h *fakeTerminalHandler) Resize(sessionID string, cols, rows uint32) {
	h.resizes <- &agentv1.TerminalResize{SessionId: sessionID, Cols: cols, Rows: rows}
}

func (h *fakeTerminalHandler) Close(_ string, reason string) {
	h.closes <- reason
}

func enrollRemoteOperationsDevice(t *testing.T, handler http.Handler, cookie *http.Cookie, version string) (string, ed25519.PrivateKey, ed25519.PublicKey) {
	t.Helper()
	return enrollRemoteOperationsDeviceForOS(t, handler, cookie, version, "windows", "Windows 11 (build 22631)")
}

func enrollRemoteOperationsDeviceForOS(t *testing.T, handler http.Handler, cookie *http.Cookie, version, osType, osVersion string) (string, ed25519.PrivateKey, ed25519.PublicKey) {
	t.Helper()
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"remote-ops","expires_in_minutes":60}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar código status=%d body=%s", response.Code, response.Body.String())
	}
	code := decodeResponse(t, response)["code"].(string)
	devicePublicKey, devicePrivateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enrollBody, _ := json.Marshal(map[string]string{
		"code": code, "hostname": "lab-" + osType, "os_type": osType, "os_version": osVersion, "agent_version": version,
		"public_key": base64.RawURLEncoding.EncodeToString(devicePublicKey),
	})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/agents/enroll", enrollBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("enroll status=%d body=%s", response.Code, response.Body.String())
	}
	deviceID := decodeResponse(t, response)["device_id"].(string)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/approve", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("approve status=%d body=%s", response.Code, response.Body.String())
	}
	return deviceID, devicePrivateKey, devicePublicKey
}

func connectRemoteOperationsAgent(t *testing.T, serverURL string, deviceID string, privateKey ed25519.PrivateKey, publicKey ed25519.PublicKey, version string, operations agentcore.OperationHandlers) (context.CancelFunc, <-chan error) {
	t.Helper()
	return connectRemoteOperationsAgentForOS(t, serverURL, deviceID, privateKey, publicKey, version, "windows", "Windows 11 (build 22631)", operations)
}

func connectRemoteOperationsAgentForOS(t *testing.T, serverURL string, deviceID string, privateKey ed25519.PrivateKey, publicKey ed25519.PublicKey, version, osType, osVersion string, operations agentcore.OperationHandlers) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- agentcore.ConnectAndServeWithOperations(ctx, agentcore.Config{
			ServerURL: serverURL, DeviceID: deviceID,
			PrivateKey: base64.RawURLEncoding.EncodeToString(privateKey), PublicKey: base64.RawURLEncoding.EncodeToString(publicKey),
			AllowInsecureHTTP: true,
		}, agentcore.SystemInfo{Hostname: "lab-" + osType, OSType: osType, OSVersion: osVersion}, version, nil, nil, operations)
	}()
	return cancel, done
}

func waitForDeviceOnline(t *testing.T, handler http.Handler, cookie *http.Cookie, deviceID string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID, nil, cookie, false)
		if response.Code == http.StatusOK {
			device, ok := decodeResponse(t, response)["device"].(map[string]any)
			if ok && device["status"] == "online" {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("agente não ficou online")
}

func TestRemoteTerminalPipeline(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	setGlobalConsentPolicy(t, handler, cookie, "disabled")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.1.14")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	terminalHandler := newFakeTerminalHandler()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.1.14", agentcore.OperationHandlers{Terminal: terminalHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	header := http.Header{}
	header.Set("Cookie", cookie.Name+"="+cookie.Value)
	header.Set("Origin", httpServer.URL)
	websocketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/devices/" + deviceID + "/terminal?shell=powershell&cols=100&rows=30"
	browserConn, _, err := websocket.DefaultDialer.Dial(websocketURL, header)
	if err != nil {
		t.Fatalf("conectar websocket administrativo: %v", err)
	}
	defer browserConn.Close()
	if err := browserConn.WriteJSON(map[string]any{"type": "open", "shell": "powershell", "context": "system", "cols": 100, "rows": 30}); err != nil {
		t.Fatal(err)
	}

	var openRequest *agentv1.TerminalOpenRequest
	select {
	case openRequest = <-terminalHandler.opened:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu solicitação de abertura de terminal")
	}
	if openRequest.Shell != "powershell" || openRequest.Cols != 100 || openRequest.Rows != 30 {
		t.Fatalf("solicitação de terminal incorreta: %#v", openRequest)
	}

	outputReceived := false
	_ = browserConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for !outputReceived {
		var message map[string]any
		if err := browserConn.ReadJSON(&message); err != nil {
			t.Fatalf("ler saída do terminal: %v", err)
		}
		if message["type"] == "output" {
			decoded, err := base64.StdEncoding.DecodeString(message["data"].(string))
			if err != nil {
				t.Fatal(err)
			}
			if string(decoded) != "PS C:\\> " {
				t.Fatalf("saída de terminal incorreta: %q", decoded)
			}
			outputReceived = true
		}
	}
	if !outputReceived {
		t.Fatal("navegador não recebeu saída do terminal")
	}

	input := base64.StdEncoding.EncodeToString([]byte("echo teste\r"))
	if err := browserConn.WriteJSON(map[string]any{"type": "input", "data": input}); err != nil {
		t.Fatal(err)
	}
	select {
	case received := <-terminalHandler.inputs:
		if string(received) != "echo teste\r" {
			t.Fatalf("input incorreto: %q", received)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu input do terminal")
	}

	if err := browserConn.WriteJSON(map[string]any{"type": "resize", "cols": 132, "rows": 43}); err != nil {
		t.Fatal(err)
	}
	select {
	case resize := <-terminalHandler.resizes:
		if resize.Cols != 132 || resize.Rows != 43 {
			t.Fatalf("resize incorreto: %#v", resize)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu resize do terminal")
	}

	if err := browserConn.WriteJSON(map[string]any{"type": "close", "reason": "test_complete"}); err != nil {
		t.Fatal(err)
	}
	select {
	case reason := <-terminalHandler.closes:
		if reason == "" {
			t.Fatal("motivo de fechamento vazio")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu fechamento do terminal")
	}

	cancel()
	select {
	case err := <-agentDone:
		if err != nil {
			t.Fatalf("agente terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

func TestRemoteUserTerminalCredentialsPipeline(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	setGlobalConsentPolicy(t, handler, cookie, "disabled")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.1.17")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	terminalHandler := newFakeTerminalHandler()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.1.17", agentcore.OperationHandlers{Terminal: terminalHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	header := http.Header{}
	header.Set("Cookie", cookie.Name+"="+cookie.Value)
	header.Set("Origin", httpServer.URL)
	websocketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/devices/" + deviceID + "/terminal"
	browserConn, _, err := websocket.DefaultDialer.Dial(websocketURL, header)
	if err != nil {
		t.Fatalf("conectar websocket administrativo: %v", err)
	}
	defer browserConn.Close()
	secret := "senha-secreta-123"
	if err := browserConn.WriteJSON(map[string]any{
		"type": "open", "shell": "powershell", "context": "user", "username": `LAB\operador`,
		"domain": "LAB", "password": secret, "cols": 110, "rows": 32,
	}); err != nil {
		t.Fatal(err)
	}

	select {
	case openRequest := <-terminalHandler.opened:
		if openRequest.Username != `LAB\operador` {
			t.Fatalf("usuário encaminhado incorretamente: %q", openRequest.Username)
		}
		if openRequest.Domain != "LAB" || string(openRequest.Password) != secret {
			t.Fatalf("credenciais encaminhadas incorretamente: domain=%q password=%q", openRequest.Domain, openRequest.Password)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu abertura de terminal com usuário")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		var metadata string
		err := db.QueryRow("SELECT metadata_json FROM audit_events WHERE action = 'device.terminal_opened' AND target_id = ?", deviceID).Scan(&metadata)
		if err == nil {
			if strings.Contains(metadata, secret) || strings.Contains(metadata, "password") {
				t.Fatalf("auditoria expôs senha ou campo de senha: %s", metadata)
			}
			if !strings.Contains(metadata, "target_username") || !strings.Contains(metadata, `"context":"user"`) {
				t.Fatalf("auditoria não registrou contexto/usuário alvo: %s", metadata)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("auditoria de abertura não encontrada: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}

	_ = browserConn.WriteJSON(map[string]any{"type": "close", "reason": "test_complete"})
	cancel()
	select {
	case <-agentDone:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

func TestRemoteUserTerminalRejectedForOlderAgent(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	setGlobalConsentPolicy(t, handler, cookie, "disabled")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.1.14")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	terminalHandler := newFakeTerminalHandler()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.1.14", agentcore.OperationHandlers{Terminal: terminalHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	header := http.Header{}
	header.Set("Cookie", cookie.Name+"="+cookie.Value)
	header.Set("Origin", httpServer.URL)
	websocketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/devices/" + deviceID + "/terminal"
	browserConn, _, err := websocket.DefaultDialer.Dial(websocketURL, header)
	if err != nil {
		t.Fatalf("conectar websocket administrativo: %v", err)
	}
	defer browserConn.Close()
	if err := browserConn.WriteJSON(map[string]any{
		"type": "open", "shell": "powershell", "context": "user", "username": "operador", "password": "senha", "cols": 100, "rows": 30,
	}); err != nil {
		t.Fatal(err)
	}
	_ = browserConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var message map[string]any
	if err := browserConn.ReadJSON(&message); err != nil {
		t.Fatalf("ler rejeição de terminal como usuário: %v", err)
	}
	if message["type"] != "error" || message["code"] != "user_terminal_unsupported" {
		t.Fatalf("rejeição inesperada: %#v", message)
	}
	select {
	case request := <-terminalHandler.opened:
		t.Fatalf("agente antigo não deveria receber credenciais/abertura: %#v", request)
	case <-time.After(150 * time.Millisecond):
	}

	cancel()
	select {
	case <-agentDone:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

func TestRemoteCommandExecutionPipeline(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	setGlobalConsentPolicy(t, handler, cookie, "disabled")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.1.14")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	requests := make(chan *agentv1.ExecuteCommandRequest, 1)
	executeHandler := func(_ context.Context, request *agentv1.ExecuteCommandRequest, report agentcore.ExecuteCommandReporter) {
		requests <- request
		_ = report(&agentv1.ExecuteCommandResult{
			State: "completed", Stdout: []byte("resultado"), ExitCode: 0, DurationMs: 12,
		})
	}
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.1.14", agentcore.OperationHandlers{ExecuteCommand: executeHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/commands", []byte(`{"shell":"powershell","command":"Write-Output teste","timeout_seconds":30}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("executar comando status=%d body=%s", response.Code, response.Body.String())
	}
	commandID := decodeResponse(t, response)["command_id"].(string)
	select {
	case request := <-requests:
		if request.Command != "Write-Output teste" || request.Shell != "powershell" || request.TimeoutSeconds != 30 {
			t.Fatalf("requisição de comando incorreta: %#v", request)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu comando")
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/commands/"+commandID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar comando status=%d body=%s", response.Code, response.Body.String())
		}
		result := decodeResponse(t, response)
		if result["status"] != "running" {
			if result["status"] != "completed" || result["exit_code"].(float64) != 0 {
				t.Fatalf("resultado inesperado: %#v", result)
			}
			stdout, err := base64.StdEncoding.DecodeString(result["stdout_base64"].(string))
			if err != nil {
				t.Fatal(err)
			}
			if string(stdout) != "resultado" {
				t.Fatalf("stdout incorreto: %q", stdout)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("comando não concluiu a tempo")
		}
		time.Sleep(30 * time.Millisecond)
	}

	cancel()
	select {
	case err := <-agentDone:
		if err != nil {
			t.Fatalf("agente terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

func TestLinuxRemoteOperationsUseLinuxShells(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	setGlobalConsentPolicy(t, handler, cookie, "disabled")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDeviceForOS(t, handler, cookie, "0.1.27", "linux", "Ubuntu 24.04 LTS")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	terminalHandler := newFakeTerminalHandler()
	commandRequests := make(chan *agentv1.ExecuteCommandRequest, 1)
	executeHandler := func(_ context.Context, request *agentv1.ExecuteCommandRequest, report agentcore.ExecuteCommandReporter) {
		commandRequests <- request
		_ = report(&agentv1.ExecuteCommandResult{State: "completed", ExitCode: 0})
	}
	cancel, agentDone := connectRemoteOperationsAgentForOS(t, httpServer.URL, deviceID, privateKey, publicKey, "0.1.27", "linux", "Ubuntu 24.04 LTS", agentcore.OperationHandlers{Terminal: terminalHandler, ExecuteCommand: executeHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	header := http.Header{}
	header.Set("Cookie", cookie.Name+"="+cookie.Value)
	header.Set("Origin", httpServer.URL)
	websocketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/devices/" + deviceID + "/terminal?cols=100&rows=30"
	browserConn, _, err := websocket.DefaultDialer.Dial(websocketURL, header)
	if err != nil {
		t.Fatalf("conectar websocket administrativo Linux: %v", err)
	}
	defer browserConn.Close()
	if err := browserConn.WriteJSON(map[string]any{"type": "open", "context": "system", "cols": 100, "rows": 30}); err != nil {
		t.Fatal(err)
	}
	select {
	case openRequest := <-terminalHandler.opened:
		if openRequest.Shell != "bash" {
			t.Fatalf("shell padrão Linux incorreto: %q", openRequest.Shell)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente Linux não recebeu abertura de terminal")
	}
	_ = browserConn.WriteJSON(map[string]any{"type": "close", "reason": "test_complete"})

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/commands", []byte(`{"command":"uname -a","timeout_seconds":30}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("executar comando Linux status=%d body=%s", response.Code, response.Body.String())
	}
	select {
	case request := <-commandRequests:
		if request.Shell != "bash" || request.Command != "uname -a" {
			t.Fatalf("requisição de comando Linux incorreta: %#v", request)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente Linux não recebeu comando")
	}

	cancel()
	select {
	case err := <-agentDone:
		if err != nil {
			t.Fatalf("agente Linux terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente Linux não encerrou")
	}
}

func TestRemoteOperationsRejectUnsupportedAgentVersion(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, "0.1.13")

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/commands", []byte(`{"shell":"powershell","command":"hostname"}`), cookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("comando em agente antigo status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/terminal", nil, cookie, false)
	if response.Code != http.StatusConflict {
		t.Fatalf("terminal em agente antigo status=%d body=%s", response.Code, response.Body.String())
	}
}

type denyingLocalConsentHandler struct {
	requests chan agentcore.LocalConsentRequest
}

func (h *denyingLocalConsentHandler) Evaluate(_ context.Context, request agentcore.LocalConsentRequest) agentcore.LocalConsentResult {
	h.requests <- request
	return agentcore.LocalConsentResult{Approved: false, Error: "usuário local recusou"}
}

func TestRemoteCommandRequiresLocalConsentWhenEnabled(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/server-settings", []byte(`{"agent_auto_update":false,"remote_access_consent_mode":"consent","remote_access_consent_timeout_seconds":15}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("ativar consentimento status=%d body=%s", response.Code, response.Body.String())
	}

	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.2.24")
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	executed := make(chan *agentv1.ExecuteCommandRequest, 1)
	executeHandler := func(_ context.Context, request *agentv1.ExecuteCommandRequest, report agentcore.ExecuteCommandReporter) {
		executed <- request
		_ = report(&agentv1.ExecuteCommandResult{State: "completed", ExitCode: 0})
	}
	consentHandler := &denyingLocalConsentHandler{requests: make(chan agentcore.LocalConsentRequest, 1)}
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.2.24", agentcore.OperationHandlers{ExecuteCommand: executeHandler, LocalConsent: consentHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/commands", []byte(`{"shell":"powershell","command":"Write-Output teste","timeout_seconds":30}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("executar comando com consentimento status=%d body=%s", response.Code, response.Body.String())
	}
	commandID := decodeResponse(t, response)["command_id"].(string)

	select {
	case request := <-consentHandler.requests:
		if request.Mode != "consent" || request.TimeoutSeconds != 15 || request.Operation == "" || request.RequestedBy == "" {
			t.Fatalf("solicitação de consentimento incorreta: %+v", request)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não avaliou consentimento local")
	}
	select {
	case request := <-executed:
		t.Fatalf("comando não deveria executar sem consentimento: %#v", request)
	case <-time.After(150 * time.Millisecond):
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/commands/"+commandID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar comando negado status=%d body=%s", response.Code, response.Body.String())
		}
		result := decodeResponse(t, response)
		if result["status"] != "running" {
			if result["status"] != "failed" || !strings.Contains(result["error"].(string), "consentimento local não concedido") {
				t.Fatalf("resultado de comando negado inesperado: %#v", result)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("comando negado não concluiu a tempo")
		}
		time.Sleep(30 * time.Millisecond)
	}

	cancel()
	select {
	case err := <-agentDone:
		if err != nil {
			t.Fatalf("agente terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

func TestRemoteOperationsRejectConsentPolicyForOlderAgent(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/server-settings", []byte(`{"agent_auto_update":false,"remote_access_consent_mode":"notify","remote_access_consent_timeout_seconds":15}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("ativar indicação local status=%d body=%s", response.Code, response.Body.String())
	}
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.1.14")
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.1.14", agentcore.OperationHandlers{})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/commands", []byte(`{"shell":"powershell","command":"hostname"}`), cookie, true)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "local_consent_unsupported") {
		t.Fatalf("comando em agente sem suporte a consentimento status=%d body=%s", response.Code, response.Body.String())
	}

	cancel()
	select {
	case <-agentDone:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

// Política unattended explícita (R0.4): com consentimento local desabilitado
// nenhum usuário no dispositivo verá a operação — exige a permissão
// unattended além da permissão base, seja por concessão de papel ou por
// exceção de grupo. Com consentimento ativo a barreira local basta.
func TestRemoteAccessUnattendedPermissionRequired(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_unattended", "operator")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, adminCookie, "0.7.8")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	executed := make(chan *agentv1.ExecuteCommandRequest, 4)
	executeHandler := func(_ context.Context, request *agentv1.ExecuteCommandRequest, report agentcore.ExecuteCommandReporter) {
		executed <- request
		_ = report(&agentv1.ExecuteCommandResult{State: "completed", ExitCode: 0})
	}
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.7.8", agentcore.OperationHandlers{ExecuteCommand: executeHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, adminCookie, deviceID)

	commandGrant, _ := json.Marshal(map[string]any{"role": "operator", "permission": "command"})
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/remote-access-grants", commandGrant, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar concessão de comando status=%d body=%s", response.Code, response.Body.String())
	}

	// Política efetiva desabilitada no dispositivo: comando unattended exige
	// a permissão própria — a concessão de command não basta. (A política
	// global padrão é notify; a exceção explicita o cenário unattended.)
	policyBody, _ := json.Marshal(map[string]any{"consent_mode": "disabled"})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/consent-policy", policyBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("política disabled status=%d body=%s", response.Code, response.Body.String())
	}
	status, body := commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusForbidden || !strings.Contains(body, "remote_access_forbidden") {
		t.Fatalf("comando unattended sem permissão status=%d body=%s", status, body)
	}

	// Concessão base de unattended destrava o modo não supervisionado.
	unattendedGrant, _ := json.Marshal(map[string]any{"role": "operator", "permission": "unattended"})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/remote-access-grants", unattendedGrant, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar concessão unattended status=%d body=%s", response.Code, response.Body.String())
	}
	unattendedGrantID := decodeResponse(t, response)["grant"].(map[string]any)["id"].(string)
	status, body = commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusAccepted {
		t.Fatalf("comando unattended com concessão status=%d body=%s", status, body)
	}
	select {
	case <-executed:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu comando unattended")
	}

	// Exigindo consentimento local (notify), unattended deixa de ser
	// necessário — a barreira passa a ser o usuário no dispositivo.
	policyBody, _ = json.Marshal(map[string]any{"consent_mode": "notify"})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/consent-policy", policyBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("política notify status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/remote-access-grants/"+unattendedGrantID, nil, adminCookie, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("remover concessão unattended status=%d body=%s", response.Code, response.Body.String())
	}
	status, body = commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusAccepted {
		t.Fatalf("comando com consentimento local não deveria exigir unattended: status=%d body=%s", status, body)
	}

	// Voltando a disabled, a exigência retorna; exceção de grupo permite
	// configuração por grupo de dispositivos.
	policyBody, _ = json.Marshal(map[string]any{"consent_mode": "disabled"})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/consent-policy", policyBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("política disabled status=%d body=%s", response.Code, response.Body.String())
	}
	status, body = commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusForbidden {
		t.Fatalf("comando unattended deveria voltar a ser negado: status=%d body=%s", status, body)
	}
	groupID := createDeviceGroupForRBAC(t, handler, adminCookie, "Servidores sem supervisão", []string{deviceID})
	putRemoteAccessOverride(t, handler, adminCookie, "usr_operator_unattended", "device_group", groupID, "unattended", "allow", http.StatusCreated)
	status, body = commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusAccepted {
		t.Fatalf("exceção unattended por grupo status=%d body=%s", status, body)
	}
	select {
	case <-executed:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu comando via exceção de grupo")
	}

	// Administrador segue irrestrito no modo não supervisionado.
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/commands", []byte(`{"shell":"powershell","command":"hostname"}`), adminCookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("comando admin unattended status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDeviceRemotePermissionSupported(t *testing.T) {
	windows := func(arch string) storegen.Device {
		return storegen.Device{
			OsType: sql.NullString{String: "windows", Valid: true},
			OsArch: sql.NullString{String: arch, Valid: arch != ""},
		}
	}
	cases := []struct {
		name       string
		device     storegen.Device
		permission string
		want       bool
	}{
		{"terminal windows x64", windows("x64"), remoteAccessPermissionTerminal, true},
		{"terminal windows amd64", windows("amd64"), remoteAccessPermissionTerminal, true},
		{"terminal legado", windows("x64-legacy"), remoteAccessPermissionTerminal, false},
		{"comando legado", windows("x64-legacy"), remoteAccessPermissionCommand, true},
		{"desktop legado", windows("x64-legacy"), remoteAccessPermissionDesktop, true},
		{"terminal linux", storegen.Device{OsType: sql.NullString{String: "linux", Valid: true}, OsArch: sql.NullString{String: "amd64", Valid: true}}, remoteAccessPermissionTerminal, true},
		{"terminal so desconhecido", windows("x64-legacy"), remoteAccessPermissionUnattended, true},
		{"terminal plataforma ausente", storegen.Device{}, remoteAccessPermissionTerminal, false},
		{"comando plataforma desconhecida", storegen.Device{OsType: sql.NullString{String: "macos", Valid: true}}, remoteAccessPermissionCommand, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := deviceRemotePermissionSupported(tc.device, tc.permission); got != tc.want {
				t.Fatalf("deviceRemotePermissionSupported(%s, %s)=%v, esperado %v", tc.device.OsArch.String, tc.permission, got, tc.want)
			}
		})
	}
}
