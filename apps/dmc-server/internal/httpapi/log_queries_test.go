package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type fakeLogQueryHandler struct {
	requests chan *agentv1.LogQueryRequest
	entry    *agentv1.LogEntry
}

func (h *fakeLogQueryHandler) QueryLogs(_ context.Context, request *agentv1.LogQueryRequest) *agentv1.LogQueryResult {
	h.requests <- request
	return &agentv1.LogQueryResult{
		State: "ok", Entries: []*agentv1.LogEntry{h.entry}, ScannedEntries: 7, TimestampMs: time.Now().UnixMilli(),
	}
}

func waitForLogQueryAuditCount(t *testing.T, db *sql.DB, expected int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	count := 0
	for time.Now().Before(deadline) {
		if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action IN ('device.log_query_requested','device.log_query_finished')`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count == expected {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("auditoria de consulta de logs incorreta: %d", count)
}

func TestLogQueryPipeline(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumLogQueryAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	logHandler := &fakeLogQueryHandler{
		requests: make(chan *agentv1.LogQueryRequest, 1),
		entry: &agentv1.LogEntry{
			Channel: "Application", Source: "ExampleProvider", Severity: "error", TimestampMs: time.Now().UnixMilli(),
			Message: "falha de exemplo", EventId: "1000", Computer: "TEST-HOST", RecordId: "42",
		},
	}
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumLogQueryAgentVersion, agentcore.OperationHandlers{Logs: logHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	body, _ := json.Marshal(map[string]any{
		"channels": []string{"Application"}, "severities": []string{"error"}, "source": "Example", "text": "falha", "max_entries": 10,
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/log-queries", body, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar consulta de logs status=%d body=%s", response.Code, response.Body.String())
	}
	queryID := decodeResponse(t, response)["query"].(map[string]any)["id"].(string)
	select {
	case request := <-logHandler.requests:
		if request.GetRequestId() != queryID || request.GetSourceContains() != "Example" || request.GetTextContains() != "falha" {
			t.Fatalf("pedido recebido incorreto: %#v", request)
		}
		if len(request.GetSeverities()) != 1 || request.GetSeverities()[0] != "error" || request.GetMaxEntries() != 10 {
			t.Fatalf("filtros recebidos incorretos: %#v", request)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu consulta de logs")
	}

	deadline := time.Now().Add(2 * time.Second)
	var query map[string]any
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/log-queries/"+queryID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar resultado status=%d body=%s", response.Code, response.Body.String())
		}
		query = decodeResponse(t, response)["query"].(map[string]any)
		if query["state"] != "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if query["state"] != "completed" {
		t.Fatalf("consulta não concluída: %#v", query)
	}
	entries, ok := query["entries"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("entradas não retornadas: %#v", query)
	}
	entry := entries[0].(map[string]any)
	if entry["source"] != "ExampleProvider" || entry["message"] != "falha de exemplo" || entry["severity"] != "error" {
		t.Fatalf("entrada normalizada incorreta: %#v", entry)
	}
	waitForLogQueryAuditCount(t, db, 2)

	var metadata string
	if err := db.QueryRow(`SELECT metadata_json FROM audit_events WHERE action='device.log_query_requested' ORDER BY created_at DESC LIMIT 1`).Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(metadata, "falha") || strings.Contains(metadata, "Example") {
		t.Fatalf("auditoria expôs filtros textuais da consulta: %s", metadata)
	}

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

func TestLogQueryValidationAndAuthorization(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumLogQueryAgentVersion)
	offlineResponse := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/log-queries", []byte(`{"max_entries":10}`), cookie, true)
	if offlineResponse.Code != http.StatusConflict {
		t.Fatalf("dispositivo offline deveria ser conflito, status=%d body=%s", offlineResponse.Code, offlineResponse.Body.String())
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	logHandler := &fakeLogQueryHandler{requests: make(chan *agentv1.LogQueryRequest, 2), entry: &agentv1.LogEntry{Channel: "Application", Message: "ok"}}
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumLogQueryAgentVersion, agentcore.OperationHandlers{Logs: logHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/log-queries", []byte(`{"severities":["fatal"]}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("severidade inválida status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/log-queries", []byte(`{"since_ms":2000,"until_ms":1000}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("período inválido status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/log-queries", []byte(`{"channels":["Application","Application","System"],"max_entries":500}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("consulta válida não aceita: status=%d body=%s", response.Code, response.Body.String())
	}
	query := decodeResponse(t, response)["query"].(map[string]any)
	filters := query["filters"].(map[string]any)
	if filters["max_entries"].(float64) != maxLogQueryEntries {
		t.Fatalf("max_entries não foi limitado: %#v", filters)
	}
	channels := filters["channels"].([]any)
	if len(channels) != 2 {
		t.Fatalf("canais duplicados não foram normalizados: %#v", channels)
	}
	<-logHandler.requests
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("agente terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}

	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_logs", "operator")
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/log-queries", []byte(`{}`), operatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator conseguiu consultar logs: status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/log-queries", nil, operatorCookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator conseguiu listar consultas de logs: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestLogQueryResultIsSanitizedAndTruncated(t *testing.T) {
	result := &agentv1.LogQueryResult{Entries: []*agentv1.LogEntry{}}
	for index := 0; index < 5; index++ {
		result.Entries = append(result.Entries, &agentv1.LogEntry{Message: strings.Repeat("x", 2100), Channel: "Application"})
	}
	sanitizeLogQueryResult(result, 3)
	if len(result.Entries) != 3 || !result.Truncated {
		t.Fatalf("limite de entradas não aplicado: %#v", result)
	}
	if len([]rune(result.Entries[0].Message)) != maxLogQueryMessageCharacters {
		t.Fatalf("mensagem não truncada: %d", len([]rune(result.Entries[0].Message)))
	}
}
