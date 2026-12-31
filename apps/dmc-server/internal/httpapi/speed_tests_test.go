package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func waitForSpeedTestAuditCount(t *testing.T, db interface{ QueryRow(string, ...any) *sql.Row }, expected int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var auditCount int
	for time.Now().Before(deadline) {
		if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action IN ('device.speed_test_requested','device.speed_test_cancel_requested','device.speed_test_finished')`).Scan(&auditCount); err != nil {
			t.Fatal(err)
		}
		if auditCount == expected {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("auditoria do teste de velocidade incorreta: %d", auditCount)
}

func TestSpeedTestPipeline(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumSpeedTestAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumSpeedTestAgentVersion, agentcore.OperationHandlers{})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	body, _ := json.Marshal(map[string]any{
		"duration_seconds": 3, "max_direction_bytes": 1024 * 1024,
		"include_download": true, "include_upload": true,
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/speed-tests", body, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar teste de velocidade status=%d body=%s", response.Code, response.Body.String())
	}
	testID := decodeResponse(t, response)["test"].(map[string]any)["id"].(string)

	deadline := time.Now().Add(8 * time.Second)
	var speedTest map[string]any
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/speed-tests/"+testID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar teste de velocidade status=%d body=%s", response.Code, response.Body.String())
		}
		speedTest = decodeResponse(t, response)["test"].(map[string]any)
		state := speedTest["state"].(string)
		if state != "starting" && state != "download" && state != "upload" && state != "cancelling" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if speedTest == nil || speedTest["state"] != "completed" {
		t.Fatalf("teste de velocidade não concluiu: %#v", speedTest)
	}
	if speedTest["download_bytes"].(float64) != 1024*1024 || speedTest["upload_bytes"].(float64) != 1024*1024 {
		t.Fatalf("bytes medidos incorretos: %#v", speedTest)
	}
	if speedTest["download_duration_ms"].(float64) == 0 || speedTest["upload_duration_ms"].(float64) == 0 {
		t.Fatalf("durações não foram medidas: %#v", speedTest)
	}
	if speedTest["download_bytes_per_sec"].(float64) == 0 || speedTest["upload_bytes_per_sec"].(float64) == 0 {
		t.Fatalf("taxas não foram calculadas: %#v", speedTest)
	}
	waitForSpeedTestAuditCount(t, db, 2)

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

func TestSpeedTestRejectsUnsupportedAgent(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.2.12")
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.2.12", agentcore.OperationHandlers{})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)
	body, _ := json.Marshal(map[string]any{"duration_seconds": 3, "max_direction_bytes": 1024 * 1024, "include_download": true, "include_upload": true})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/speed-tests", body, cookie, true)
	if response.Code != http.StatusConflict || decodeResponse(t, response)["error"].(map[string]any)["code"] != "speed_test_unsupported" {
		t.Fatalf("agente antigo não foi rejeitado corretamente: status=%d body=%s", response.Code, response.Body.String())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

func TestSpeedTestCompletionIsIgnoredForWrongDevice(t *testing.T) {
	server, _ := newTestServer(t)
	now := time.Now()
	if err := server.speedTestOps.register(&speedTestJob{
		id: "speed-test", deviceID: "device-a", userID: "user", state: "upload",
		includeUpload: true, durationSeconds: 3, maxDirectionBytes: 1024 * 1024,
		createdAt: now, startedAt: now, done: make(chan struct{}),
	}); err != nil {
		t.Fatal(err)
	}
	server.completeSpeedTestResult("device-b", &agentv1.SpeedTestResult{TestId: "speed-test", State: "completed", UploadBytes: 10, UploadDurationMs: 10})
	snapshot, _ := server.speedTestOps.snapshot("speed-test")
	if snapshot.State != "upload" || snapshot.UploadBytesPerSec != 0 {
		t.Fatalf("resultado de outro dispositivo alterou o teste: %#v", snapshot)
	}
}

func TestSpeedTestUploadLimitIsEnforced(t *testing.T) {
	server, _ := newTestServer(t)
	now := time.Now()
	if err := server.speedTestOps.register(&speedTestJob{
		id: "speed-test", deviceID: "device-a", userID: "user", state: "upload",
		includeUpload: true, durationSeconds: 3, maxDirectionBytes: 128 * 1024, chunkBytes: 128 * 1024,
		createdAt: now, startedAt: now, done: make(chan struct{}),
	}); err != nil {
		t.Fatal(err)
	}
	server.recordSpeedTestUploadChunk("device-a", &agentv1.SpeedTestUploadChunk{TestId: "speed-test", Sequence: 1, Data: make([]byte, 128*1024)})
	server.recordSpeedTestUploadChunk("device-a", &agentv1.SpeedTestUploadChunk{TestId: "speed-test", Sequence: 2, Data: make([]byte, 128*1024)})
	snapshot, _ := server.speedTestOps.snapshot("speed-test")
	if snapshot.State != "failed" || snapshot.Error != "o agente excedeu o limite de bytes do teste de velocidade" {
		t.Fatalf("limite de upload não foi aplicado pelo servidor: %#v", snapshot)
	}
}

func TestSpeedTestRejectsInvalidOptions(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumSpeedTestAgentVersion)
	body, _ := json.Marshal(map[string]any{"include_download": false, "include_upload": false})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/speed-tests", body, cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "invalid_directions" {
		t.Fatalf("opções inválidas não foram rejeitadas: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestSpeedTestRequiresAdmin(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumSpeedTestAgentVersion)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_speed_test", "operator")
	body, _ := json.Marshal(map[string]any{"duration_seconds": 3, "max_direction_bytes": 1024 * 1024})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/speed-tests", body, operatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator conseguiu iniciar teste de velocidade: status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/speed-tests", nil, operatorCookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator conseguiu listar testes de velocidade: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestSpeedTestCancellationPipeline(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumSpeedTestAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumSpeedTestAgentVersion, agentcore.OperationHandlers{})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	body, _ := json.Marshal(map[string]any{
		"duration_seconds": 15, "max_direction_bytes": 128 * 1024 * 1024,
		"include_download": false, "include_upload": true,
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/speed-tests", body, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar teste de velocidade para cancelamento status=%d body=%s", response.Code, response.Body.String())
	}
	testID := decodeResponse(t, response)["test"].(map[string]any)["id"].(string)

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/speed-tests/"+testID+"/cancel", nil, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("cancelar teste de velocidade status=%d body=%s", response.Code, response.Body.String())
	}

	deadline := time.Now().Add(8 * time.Second)
	var speedTest map[string]any
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/speed-tests/"+testID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar teste cancelado status=%d body=%s", response.Code, response.Body.String())
		}
		speedTest = decodeResponse(t, response)["test"].(map[string]any)
		state := speedTest["state"].(string)
		if state != "starting" && state != "download" && state != "upload" && state != "cancelling" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if speedTest == nil || speedTest["state"] != "cancelled" {
		t.Fatalf("teste de velocidade não terminou cancelado: %#v", speedTest)
	}
	waitForSpeedTestAuditCount(t, db, 3)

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
