package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
)

func TestFileExplorerAndTransferPipeline(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, sourcePrivateKey, sourcePublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)
	targetID, targetPrivateKey, targetPublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	sourceCancel, sourceDone := connectRemoteOperationsAgent(t, httpServer.URL, sourceID, sourcePrivateKey, sourcePublicKey, minimumFileOperationsAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer sourceCancel()
	targetCancel, targetDone := connectRemoteOperationsAgent(t, httpServer.URL, targetID, targetPrivateKey, targetPublicKey, minimumFileOperationsAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer targetCancel()
	waitForDeviceOnline(t, handler, cookie, sourceID)
	waitForDeviceOnline(t, handler, cookie, targetID)

	root := t.TempDir()
	sourcePath := filepath.Join(root, "arquivo-teste.bin")
	payload := make([]byte, 600000)
	for index := range payload {
		payload[index] = byte((index * 17) % 253)
	}
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	listPath := "/api/v1/devices/" + sourceID + "/files?path=" + url.QueryEscape(root)
	response := performJSONRequest(t, handler, http.MethodGet, listPath, nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("listar arquivos status=%d body=%s", response.Code, response.Body.String())
	}
	listing := decodeResponse(t, response)
	if listing["state"] != "ok" {
		t.Fatalf("listagem falhou: %#v", listing)
	}
	entries := listing["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("quantidade de entradas inesperada: %#v", entries)
	}

	targetPath := filepath.Join(root, "copia-teste.bin")
	transferBody, _ := json.Marshal(map[string]any{
		"source_device_id": sourceID, "source_path": sourcePath,
		"target_device_id": targetID, "target_path": targetPath, "overwrite": false,
	})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-transfers", transferBody, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar transferência status=%d body=%s", response.Code, response.Body.String())
	}
	transferID := decodeResponse(t, response)["transfer"].(map[string]any)["id"].(string)

	deadline := time.Now().Add(8 * time.Second)
	var lastTransfer map[string]any
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers/"+transferID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar transferência status=%d body=%s", response.Code, response.Body.String())
		}
		lastTransfer = decodeResponse(t, response)["transfer"].(map[string]any)
		if lastTransfer["state"] != "running" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if lastTransfer == nil || lastTransfer["state"] != "completed" {
		t.Fatalf("transferência não concluiu: %#v", lastTransfer)
	}
	if uint64(len(payload)) != uint64(lastTransfer["transferred_bytes"].(float64)) {
		t.Fatalf("bytes transferidos incorretos: %#v", lastTransfer)
	}
	copied, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(copied) != string(payload) {
		t.Fatalf("arquivo copiado diverge da origem")
	}

	mkdirBody, _ := json.Marshal(map[string]string{"operation": "mkdir", "path": filepath.Join(root, "nova-pasta")})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+targetID+"/files/operations", mkdirBody, cookie, true)
	if response.Code != http.StatusOK || decodeResponse(t, response)["state"] != "ok" {
		t.Fatalf("mkdir status=%d body=%s", response.Code, response.Body.String())
	}
	if info, err := os.Stat(filepath.Join(root, "nova-pasta")); err != nil || !info.IsDir() {
		t.Fatalf("pasta não foi criada: info=%v err=%v", info, err)
	}

	sourceCancel()
	targetCancel()
	select {
	case err := <-sourceDone:
		if err != nil {
			t.Fatalf("agente de origem terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente de origem não encerrou")
	}
	select {
	case err := <-targetDone:
		if err != nil {
			t.Fatalf("agente de destino terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente de destino não encerrou")
	}
}

func TestFileOperationsRejectUnsupportedAgent(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.1.38")
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.1.38", agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)
	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/files?path=%2F", nil, cookie, false)
	if response.Code != http.StatusConflict {
		t.Fatalf("agente antigo deveria ser recusado: status=%d body=%s", response.Code, response.Body.String())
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
