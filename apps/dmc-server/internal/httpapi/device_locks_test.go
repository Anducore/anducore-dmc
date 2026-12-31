package httpapi

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type fakeDeviceLockHandler struct {
	requests chan *agentv1.DeviceLockRequest
}

func (h *fakeDeviceLockHandler) ApplyDeviceLock(_ context.Context, request *agentv1.DeviceLockRequest) *agentv1.DeviceLockResult {
	h.requests <- request
	return &agentv1.DeviceLockResult{
		State: "ok", Detail: "bloqueio emitido", Mechanism: "test", TargetedSessions: 2, AffectedSessions: 2, TimestampMs: time.Now().UnixMilli(),
	}
}

func waitForDeviceLockAuditCount(t *testing.T, db interface{ QueryRow(string, ...any) *sql.Row }, expected int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var auditCount int
	for time.Now().Before(deadline) {
		if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action IN ('device.lock_operation_requested','device.lock_operation_finished')`).Scan(&auditCount); err != nil {
			t.Fatal(err)
		}
		if auditCount == expected {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("auditoria da operação de bloqueio incorreta: %d", auditCount)
}

func TestDeviceLockPipeline(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDeviceLockAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	lockHandler := &fakeDeviceLockHandler{requests: make(chan *agentv1.DeviceLockRequest, 1)}
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDeviceLockAgentVersion, agentcore.OperationHandlers{DeviceLock: lockHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/lock-operations", []byte(`{"action":"lock"}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar operação status=%d body=%s", response.Code, response.Body.String())
	}
	operationID := decodeResponse(t, response)["operation"].(map[string]any)["id"].(string)
	select {
	case request := <-lockHandler.requests:
		if request.GetRequestId() != operationID || request.GetAction() != "lock" {
			t.Fatalf("pedido recebido incorreto: %#v", request)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu operação de bloqueio")
	}

	deadline := time.Now().Add(3 * time.Second)
	var operation map[string]any
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/lock-operations/"+operationID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar operação status=%d body=%s", response.Code, response.Body.String())
		}
		operation = decodeResponse(t, response)["operation"].(map[string]any)
		if operation["state"] != "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if operation["state"] != "completed" {
		t.Fatalf("operação não concluída: %#v", operation)
	}
	if operation["targeted_sessions"].(float64) != 2 || operation["affected_sessions"].(float64) != 2 || operation["mechanism"] != "test" {
		t.Fatalf("metadados da operação incorretos: %#v", operation)
	}
	waitForDeviceLockAuditCount(t, db, 2)

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("agente terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

func TestDeviceLockValidation(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumDeviceLockAgentVersion)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/lock-operations", []byte(`{"action":"shutdown"}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("ação inválida status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/lock-operations", []byte(`{"action":"lock"}`), cookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("dispositivo offline status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDeviceLockRejectsWindowsUnlockBeforeSending(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDeviceLockAgentVersion)
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	lockHandler := &fakeDeviceLockHandler{requests: make(chan *agentv1.DeviceLockRequest, 1)}
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDeviceLockAgentVersion, agentcore.OperationHandlers{DeviceLock: lockHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/lock-operations", []byte(`{"action":"unlock"}`), cookie, true)
	if response.Code != http.StatusConflict || decodeResponse(t, response)["error"].(map[string]any)["code"] != "device_unlock_unsupported" {
		t.Fatalf("unlock Windows não foi rejeitado corretamente: status=%d body=%s", response.Code, response.Body.String())
	}
	select {
	case request := <-lockHandler.requests:
		t.Fatalf("unlock Windows não deveria ser enviado ao agente: %#v", request)
	case <-time.After(150 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

func TestDeviceLockRejectsUnsupportedAgent(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.2.18")
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.2.18", agentcore.OperationHandlers{})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/lock-operations", []byte(`{"action":"lock"}`), cookie, true)
	if response.Code != http.StatusConflict || decodeResponse(t, response)["error"].(map[string]any)["code"] != "device_lock_unsupported" {
		t.Fatalf("agente antigo não foi rejeitado corretamente: status=%d body=%s", response.Code, response.Body.String())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

type blockingDeviceLockHandler struct {
	requests chan *agentv1.DeviceLockRequest
	release  chan struct{}
}

func (h *blockingDeviceLockHandler) ApplyDeviceLock(_ context.Context, request *agentv1.DeviceLockRequest) *agentv1.DeviceLockResult {
	h.requests <- request
	<-h.release
	return &agentv1.DeviceLockResult{State: "ok", Mechanism: "test", TargetedSessions: 1, AffectedSessions: 1, TimestampMs: time.Now().UnixMilli()}
}

func TestDeviceLockAccessConcurrencyAndDisconnect(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_device_lock", "operator")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumDeviceLockAgentVersion)
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	lockHandler := &blockingDeviceLockHandler{requests: make(chan *agentv1.DeviceLockRequest, 1), release: make(chan struct{})}
	defer close(lockHandler.release)
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDeviceLockAgentVersion, agentcore.OperationHandlers{DeviceLock: lockHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, adminCookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/lock-operations", []byte(`{"action":"lock"}`), operatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator conseguiu criar operação: status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/lock-operations", []byte(`{"action":"lock"}`), adminCookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar operação status=%d body=%s", response.Code, response.Body.String())
	}
	operationID := decodeResponse(t, response)["operation"].(map[string]any)["id"].(string)
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/lock-operations/"+operationID, nil, operatorCookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator conseguiu consultar operação: status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/lock-operations", []byte(`{"action":"lock"}`), adminCookie, true)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("segunda operação simultânea status=%d body=%s", response.Code, response.Body.String())
	}
	select {
	case <-lockHandler.requests:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu operação bloqueada")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/lock-operations/"+operationID, nil, adminCookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar operação após desconexão status=%d body=%s", response.Code, response.Body.String())
		}
		operation := decodeResponse(t, response)["operation"].(map[string]any)
		if operation["state"] == "failed" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("operação ativa não falhou após desconexão do agente")
}
