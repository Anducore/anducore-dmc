//go:build windows

package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	"github.com/superard/anducore-dmc/agents/windows/agent/commands"
	"github.com/superard/anducore-dmc/agents/windows/agent/terminal"
)

func TestRealWindowsRemoteOperationsEndToEnd(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	setGlobalConsentPolicy(t, handler, cookie, "disabled")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.1.14")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.1.14", agentcore.OperationHandlers{
		Terminal: terminal.NewManager(), ExecuteCommand: commands.Execute,
	})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	header := http.Header{}
	header.Set("Cookie", cookie.Name+"="+cookie.Value)
	header.Set("Origin", httpServer.URL)
	websocketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/devices/" + deviceID + "/terminal?shell=cmd&cols=100&rows=30"
	browserConn, _, err := websocket.DefaultDialer.Dial(websocketURL, header)
	if err != nil {
		t.Fatalf("conectar websocket administrativo: %v", err)
	}
	defer browserConn.Close()
	if err := browserConn.WriteJSON(map[string]any{"type": "open", "shell": "cmd", "context": "system", "cols": 100, "rows": 30}); err != nil {
		t.Fatal(err)
	}

	opened := false
	_ = browserConn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for !opened {
		var message map[string]any
		if err := browserConn.ReadJSON(&message); err != nil {
			t.Fatalf("ler abertura do terminal remoto: %v", err)
		}
		if message["type"] == "state" && message["state"] == "open" {
			opened = true
		}
	}
	if !opened {
		t.Fatal("ConPTY real não reportou abertura pelo pipeline completo")
	}

	input := []byte("echo DMC_E2E_TERMINAL_éçã\r")
	if err := browserConn.WriteJSON(map[string]any{"type": "input", "data": base64.StdEncoding.EncodeToString(input)}); err != nil {
		t.Fatal(err)
	}
	aggregate := strings.Builder{}
	_ = browserConn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for strings.Count(aggregate.String(), "DMC_E2E_TERMINAL_éçã") < 2 {
		var message map[string]any
		if err := browserConn.ReadJSON(&message); err != nil {
			t.Fatalf("ler terminal remoto: %v; acumulado=%q", err, aggregate.String())
		}
		if message["type"] == "output" {
			decoded, err := base64.StdEncoding.DecodeString(message["data"].(string))
			if err != nil {
				t.Fatal(err)
			}
			aggregate.Write(decoded)
		}
	}
	if strings.Count(aggregate.String(), "DMC_E2E_TERMINAL_éçã") < 2 {
		t.Fatalf("saída não contém eco da linha e resultado do comando; acumulado=%q", aggregate.String())
	}

	_ = browserConn.WriteJSON(map[string]any{"type": "close", "reason": "test_complete"})
	_ = browserConn.Close()

	body, _ := json.Marshal(map[string]any{"shell": "cmd", "command": "echo DMC_E2E_COMMAND", "timeout_seconds": 10})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/commands", body, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("aceitar comando real: status=%d body=%s", response.Code, response.Body.String())
	}
	commandID := decodeResponse(t, response)["command_id"].(string)
	completed := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !completed {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/commands/"+commandID, nil, cookie, false)
		result := decodeResponse(t, response)
		if result["status"] == "running" {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		completed = true
		if result["status"] != "completed" || int(result["exit_code"].(float64)) != 0 {
			t.Fatalf("resultado do comando real inesperado: %#v", result)
		}
		stdout, err := base64.StdEncoding.DecodeString(result["stdout_base64"].(string))
		if err != nil || !strings.Contains(string(stdout), "DMC_E2E_COMMAND") {
			t.Fatalf("stdout do comando real incorreto: %q err=%v", stdout, err)
		}
	}
	if !completed {
		t.Fatal("comando real não concluiu pelo pipeline completo")
	}

	cancel()
	select {
	case <-agentDone:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou após cancelamento")
	}
}
