package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func TestDiskScanPipeline(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDiskScanAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDiskScanAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pasta", "interna"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "grande.bin"), make([]byte, 120), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pasta", "filho.bin"), make([]byte, 40), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pasta", "interna", "neto.bin"), make([]byte, 20), 0o600); err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]any{"path": root, "max_depth": 3, "max_entries": 1000, "max_children": 10})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/disk-scans", body, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar análise status=%d body=%s", response.Code, response.Body.String())
	}
	scanID := decodeResponse(t, response)["scan"].(map[string]any)["id"].(string)

	deadline := time.Now().Add(6 * time.Second)
	var scan map[string]any
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/disk-scans/"+scanID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar análise status=%d body=%s", response.Code, response.Body.String())
		}
		scan = decodeResponse(t, response)["scan"].(map[string]any)
		if scan["state"] != "running" && scan["state"] != "cancelling" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if scan == nil || scan["state"] != "completed" {
		t.Fatalf("análise não concluiu: %#v", scan)
	}
	if scan["total_size_bytes"].(float64) != 180 || scan["total_files"].(float64) != 3 || scan["total_dirs"].(float64) != 3 {
		t.Fatalf("totais da análise incorretos: %#v", scan)
	}
	rootNode, ok := scan["root"].(map[string]any)
	if !ok || len(rootNode["children"].([]any)) == 0 {
		t.Fatalf("árvore da análise ausente: %#v", scan)
	}
	var auditCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action IN ('device.disk_scan_requested','device.disk_scan_finished')`).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 2 {
		t.Fatalf("auditoria da análise incorreta: %d", auditCount)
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

func TestDiskScanRejectsUnsupportedAgent(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileCopyFidelityAgentVersion)
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumFileCopyFidelityAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)
	body, _ := json.Marshal(map[string]any{"path": "C:\\"})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/disk-scans", body, cookie, true)
	if response.Code != http.StatusConflict || decodeResponse(t, response)["error"].(map[string]any)["code"] != "disk_scan_unsupported" {
		t.Fatalf("agente antigo não foi rejeitado corretamente: status=%d body=%s", response.Code, response.Body.String())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}
}

func TestDiskScanCompletionIsIgnoredForWrongDevice(t *testing.T) {
	server, _ := newTestServer(t)
	now := time.Now()
	server.diskScanOps.register(&diskScanJob{
		id: "scan-test", deviceID: "device-a", path: "/tmp", userID: "user", state: "running",
		createdAt: now, startedAt: now,
	})
	server.completeDiskScanResult("device-b", &agentv1.FileScanResult{RequestId: "scan-test", State: "ok", TotalSizeBytes: 10})
	snapshot, _ := server.diskScanOps.snapshot("scan-test", true)
	if snapshot.State != "running" || snapshot.Root != nil {
		t.Fatalf("resultado de outro dispositivo alterou a análise: %#v", snapshot)
	}
}
