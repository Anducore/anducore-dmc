package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
)

func TestReconcileDevicePresenceMarksOnlyOnlineDevicesOffline(t *testing.T) {
	server, db := newTestServer(t)
	now := time.Now().UnixMilli()
	for _, device := range []struct {
		id     string
		status string
	}{
		{"dev-stale-online", "online"},
		{"dev-already-offline", "offline"},
		{"dev-pending", "pending"},
		{"dev-disabled", "disabled"},
	} {
		if _, err := db.Exec(`INSERT INTO devices (id, name, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, device.id, device.id, device.status, now, now); err != nil {
			t.Fatalf("inserir dispositivo %s: %v", device.id, err)
		}
	}

	server.ReconcileDevicePresence(context.Background())

	expectations := map[string]string{
		"dev-stale-online":    "offline",
		"dev-already-offline": "offline",
		"dev-pending":         "pending",
		"dev-disabled":        "disabled",
	}
	for id, expected := range expectations {
		var status string
		if err := db.QueryRow(`SELECT status FROM devices WHERE id = ?`, id).Scan(&status); err != nil {
			t.Fatalf("consultar dispositivo %s: %v", id, err)
		}
		if status != expected {
			t.Fatalf("status de %s=%s, esperado %s", id, status, expected)
		}
	}
}

func TestCloseAgentSessionsMarksConnectedDeviceOffline(t *testing.T) {
	server, _ := newTestServer(t)
	handler := server.Handler()
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.2.28")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.2.28", agentcore.OperationHandlers{})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	if !server.CloseAgentSessions(2 * time.Second) {
		t.Fatal("sessões de agentes não encerraram dentro do tempo limite")
	}

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID, nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("consultar dispositivo status=%d body=%s", response.Code, response.Body.String())
	}
	device := decodeResponse(t, response)["device"].(map[string]any)
	if device["status"] != "offline" {
		t.Fatalf("status após encerramento=%v, esperado offline", device["status"])
	}

	select {
	case <-agentDone:
	case <-time.After(time.Second):
		t.Fatal("cliente do agente não observou o encerramento da conexão")
	}
}
