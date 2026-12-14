package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func TestFileExplorerAndTransferPipeline(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, sourcePrivateKey, sourcePublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)
	targetID, targetPrivateKey, targetPublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumRecursiveFileDeleteAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	sourceCancel, sourceDone := connectRemoteOperationsAgent(t, httpServer.URL, sourceID, sourcePrivateKey, sourcePublicKey, minimumFileOperationsAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer sourceCancel()
	targetCancel, targetDone := connectRemoteOperationsAgent(t, httpServer.URL, targetID, targetPrivateKey, targetPublicKey, minimumRecursiveFileDeleteAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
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
		if lastTransfer["state"] != "running" && lastTransfer["state"] != "queued" {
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

	recursiveRoot := filepath.Join(root, "arvore-remocao")
	if err := os.MkdirAll(filepath.Join(recursiveRoot, "subpasta", "profunda"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(recursiveRoot, "subpasta", "profunda", "item.txt"), []byte("conteudo"), 0o600); err != nil {
		t.Fatal(err)
	}
	deleteBody, _ := json.Marshal(map[string]any{"operation": "delete", "path": recursiveRoot, "recursive": true})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+targetID+"/files/operations", deleteBody, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar exclusão recursiva status=%d body=%s", response.Code, response.Body.String())
	}
	deleteJobID := decodeResponse(t, response)["delete_job"].(map[string]any)["id"].(string)
	deadline = time.Now().Add(5 * time.Second)
	var deleteJob map[string]any
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-delete-jobs/"+deleteJobID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar exclusão recursiva status=%d body=%s", response.Code, response.Body.String())
		}
		deleteJob = decodeResponse(t, response)["delete_job"].(map[string]any)
		if deleteJob["state"] != "queued" && deleteJob["state"] != "running" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if deleteJob == nil || deleteJob["state"] != "completed" {
		t.Fatalf("exclusão recursiva não concluiu: %#v", deleteJob)
	}
	if deleteJob["entries_processed"].(float64) != 4 || deleteJob["entries_discovered"].(float64) != 4 {
		t.Fatalf("progresso final da exclusão recursiva incorreto: %#v", deleteJob)
	}
	if _, err := os.Stat(recursiveRoot); !os.IsNotExist(err) {
		t.Fatalf("árvore não foi removida recursivamente: %v", err)
	}
	var recursiveAuditCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action = 'device.file_operation' AND metadata_json LIKE '%"recursive":true%'`).Scan(&recursiveAuditCount); err != nil {
		t.Fatal(err)
	}
	if recursiveAuditCount != 1 {
		t.Fatalf("auditoria da exclusão recursiva incorreta: %d", recursiveAuditCount)
	}
	var requestedAuditCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action = 'device.file_operation_requested' AND metadata_json LIKE '%"recursive":true%'`).Scan(&requestedAuditCount); err != nil {
		t.Fatal(err)
	}
	if requestedAuditCount != 1 {
		t.Fatalf("auditoria do pedido de exclusão recursiva incorreta: %d", requestedAuditCount)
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

func TestRecursiveFileDeleteCompatibilityAndValidation(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	oldDeviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, "0.2.3")
	if _, err := db.Exec(`UPDATE devices SET status = 'online' WHERE id = ?`, oldDeviceID); err != nil {
		t.Fatal(err)
	}
	deleteBody, _ := json.Marshal(map[string]any{"operation": "delete", "path": filepath.Join(t.TempDir(), "arvore"), "recursive": true})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+oldDeviceID+"/files/operations", deleteBody, cookie, true)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), minimumRecursiveFileDeleteAgentVersion) {
		t.Fatalf("agente sem suporte recursivo deveria ser recusado: status=%d body=%s", response.Code, response.Body.String())
	}

	capableDeviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumRecursiveFileDeleteAgentVersion)
	mkdirBody, _ := json.Marshal(map[string]any{"operation": "mkdir", "path": filepath.Join(t.TempDir(), "pasta"), "recursive": true})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+capableDeviceID+"/files/operations", mkdirBody, cookie, true)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "invalid_recursive_operation") {
		t.Fatalf("recursive=true fora de delete deveria ser recusado: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFileTransferPersistentQueueAndHistory(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)
	targetID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)

	transferBody, _ := json.Marshal(map[string]any{
		"source_device_id": sourceID, "source_path": `C:\origem\arquivo.bin`,
		"target_device_id": targetID, "target_path": `C:\destino\arquivo.bin`, "overwrite": true,
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-transfers", transferBody, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar transferência offline status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)["transfer"].(map[string]any)
	if created["state"] != "queued" || created["stage"] != "queued" {
		t.Fatalf("transferência deveria iniciar como enfileirada: %#v", created)
	}
	transferID := created["id"].(string)

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers/"+transferID, nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("consultar transferência enfileirada status=%d body=%s", response.Code, response.Body.String())
	}
	persisted := decodeResponse(t, response)["transfer"].(map[string]any)
	if persisted["state"] != "queued" || persisted["overwrite"] != true {
		t.Fatalf("estado persistente incorreto: %#v", persisted)
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/file-transfers/"+transferID, nil, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("cancelar transferência enfileirada status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers/"+transferID, nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("histórico de transferência cancelada não foi preservado: status=%d body=%s", response.Code, response.Body.String())
	}
	cancelled := decodeResponse(t, response)["transfer"].(map[string]any)
	if cancelled["state"] != "cancelled" || cancelled["completed_at"] == nil {
		t.Fatalf("cancelamento persistente incorreto: %#v", cancelled)
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers?limit=10", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("listar histórico status=%d body=%s", response.Code, response.Body.String())
	}
	transfers := decodeResponse(t, response)["transfers"].([]any)
	if len(transfers) != 1 || transfers[0].(map[string]any)["id"] != transferID {
		t.Fatalf("histórico durável incorreto: %#v", transfers)
	}
	var state string
	if err := db.QueryRow("SELECT state FROM file_transfers WHERE id = ?", transferID).Scan(&state); err != nil {
		t.Fatalf("consultar estado persistido no banco: %v", err)
	}
	if state != "cancelled" {
		t.Fatalf("estado no banco incorreto: %s", state)
	}
}

func TestFileTransferExcessConcurrencyIsQueued(t *testing.T) {
	server, db := newTestServer(t)
	handler := server.Handler()
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)
	targetID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)

	for _, id := range []string{"capacidade-1", "capacidade-2"} {
		_, cancel := context.WithCancelCause(context.Background())
		defer cancel(errFileTransferRequeue)
		if err := server.remoteOps.registerFileTransfer(&fileTransfer{
			id: id, sourceDeviceID: sourceID, targetDeviceID: targetID, state: "running",
			readCh: make(chan *agentv1.FileReadChunk, 1), writeCh: make(chan *agentv1.FileWriteAck, 1), cancel: cancel,
		}); err != nil {
			t.Fatal(err)
		}
	}

	transferBody, _ := json.Marshal(map[string]any{
		"source_device_id": sourceID, "source_path": `C:\origem\excedente.bin`,
		"target_device_id": targetID, "target_path": `C:\destino\excedente.bin`, "overwrite": false,
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-transfers", transferBody, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("transferência excedente deveria ser enfileirada, status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)["transfer"].(map[string]any)
	if created["state"] != "queued" {
		t.Fatalf("transferência excedente não ficou na fila: %#v", created)
	}
	var state string
	if err := db.QueryRow(`SELECT state FROM file_transfers WHERE id = ?`, created["id"].(string)).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "queued" {
		t.Fatalf("estado persistido da transferência excedente incorreto: %s", state)
	}
}

func TestInterruptedFileTransfersAreReconciledAfterRestart(t *testing.T) {
	server, db := newTestServer(t)
	handler := server.Handler()
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)
	targetID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)

	createQueued := func(path string) string {
		transferBody, _ := json.Marshal(map[string]any{
			"source_device_id": sourceID, "source_path": path,
			"target_device_id": targetID, "target_path": path + ".copia", "overwrite": false,
		})
		response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-transfers", transferBody, cookie, true)
		if response.Code != http.StatusAccepted {
			t.Fatalf("criar transferência status=%d body=%s", response.Code, response.Body.String())
		}
		return decodeResponse(t, response)["transfer"].(map[string]any)["id"].(string)
	}

	restartID := createQueued(`C:\origem\reinicio.bin`)
	cancelledID := createQueued(`C:\origem\cancelada.bin`)
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`UPDATE file_transfers SET state = 'running', stage = 'reading', size_bytes = 1000, transferred_bytes = 250, started_at = ? WHERE id = ?`, now, restartID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE file_transfers SET state = 'running', stage = 'writing', cancel_requested = 1, started_at = ? WHERE id = ?`, now, cancelledID); err != nil {
		t.Fatal(err)
	}

	server.ReconcileInterruptedFileTransfers(t.Context())

	var state, stage string
	var transferred int64
	var startedAt sql.NullInt64
	if err := db.QueryRow(`SELECT state, stage, transferred_bytes, started_at FROM file_transfers WHERE id = ?`, restartID).Scan(&state, &stage, &transferred, &startedAt); err != nil {
		t.Fatal(err)
	}
	if state != "queued" || stage != "waiting_agent" || transferred != 0 || startedAt.Valid {
		t.Fatalf("transferência interrompida não foi recolocada na fila do zero: state=%s stage=%s transferred=%d started=%v", state, stage, transferred, startedAt)
	}
	var completedAt sql.NullInt64
	if err := db.QueryRow(`SELECT state, stage, completed_at FROM file_transfers WHERE id = ?`, cancelledID).Scan(&state, &stage, &completedAt); err != nil {
		t.Fatal(err)
	}
	if state != "cancelled" || stage != "finished" || !completedAt.Valid {
		t.Fatalf("cancelamento pendente não foi preservado no reinício: state=%s stage=%s completed=%v", state, stage, completedAt)
	}
	var requeueAudits, finishAudits int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action = 'device.file_transfer_requeued'`).Scan(&requeueAudits); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action = 'device.file_transfer_finished'`).Scan(&finishAudits); err != nil {
		t.Fatal(err)
	}
	if requeueAudits == 0 || finishAudits == 0 {
		t.Fatalf("reconciliação de reinício não registrou auditoria: requeue=%d finished=%d", requeueAudits, finishAudits)
	}
}

func TestInterruptedTransferWithCancelRequestIsCancelled(t *testing.T) {
	server, db := newTestServer(t)
	now := time.Now().UnixMilli()
	transferID := "transferencia-cancelada-durante-interrupcao"
	if _, err := db.Exec(`INSERT INTO file_transfers (
		id, source_device_id, target_device_id, source_path, target_path,
		overwrite_existing, state, stage, size_bytes, transferred_bytes,
		created_at, started_at, updated_at, cancel_requested
	) VALUES (?, ?, ?, ?, ?, 0, 'running', 'writing', 1000, 500, ?, ?, ?, 0)`,
		transferID, "origem", "destino", `C:\origem\arquivo.bin`, `C:\destino\arquivo.bin`, now, now, now); err != nil {
		t.Fatal(err)
	}
	_, cancel := context.WithCancelCause(context.Background())
	defer cancel(errFileTransferRequeue)
	transfer := &fileTransfer{
		id: transferID, sourceDeviceID: "origem", targetDeviceID: "destino",
		sourcePath: `C:\origem\arquivo.bin`, targetPath: `C:\destino\arquivo.bin`,
		state: "running", stage: "writing", sizeBytes: 1000, transferredBytes: 500,
		createdAt: time.Now(), startedAt: time.Now(), attemptID: transferID + "-teste",
		readCh: make(chan *agentv1.FileReadChunk, 1), writeCh: make(chan *agentv1.FileWriteAck, 1), cancel: cancel,
	}
	if err := server.remoteOps.registerFileTransfer(transfer); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE file_transfers SET cancel_requested = 1 WHERE id = ?`, transferID); err != nil {
		t.Fatal(err)
	}

	server.requeueFileTransfer(transferID, errFileTransferRequeue)

	var state, stage string
	var completedAt sql.NullInt64
	if err := db.QueryRow(`SELECT state, stage, completed_at FROM file_transfers WHERE id = ?`, transferID).Scan(&state, &stage, &completedAt); err != nil {
		t.Fatal(err)
	}
	if state != "cancelled" || stage != "finished" || !completedAt.Valid {
		t.Fatalf("cancelamento concorrente com interrupção não foi preservado: state=%s stage=%s completed=%v", state, stage, completedAt)
	}
}

func TestQueuedFileTransferStartsWhenDevicesComeOnline(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, sourcePrivateKey, sourcePublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)
	targetID, targetPrivateKey, targetPublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)

	root := t.TempDir()
	sourcePath := filepath.Join(root, "fila.bin")
	payload := []byte("conteudo da transferencia enfileirada")
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	targetPath := filepath.Join(root, "fila-copia.bin")
	transferBody, _ := json.Marshal(map[string]any{
		"source_device_id": sourceID, "source_path": sourcePath,
		"target_device_id": targetID, "target_path": targetPath, "overwrite": false,
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-transfers", transferBody, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar transferência enfileirada status=%d body=%s", response.Code, response.Body.String())
	}
	transferID := decodeResponse(t, response)["transfer"].(map[string]any)["id"].(string)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	sourceCancel, sourceDone := connectRemoteOperationsAgent(t, httpServer.URL, sourceID, sourcePrivateKey, sourcePublicKey, minimumFileOperationsAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer sourceCancel()
	targetCancel, targetDone := connectRemoteOperationsAgent(t, httpServer.URL, targetID, targetPrivateKey, targetPublicKey, minimumFileOperationsAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer targetCancel()

	deadline := time.Now().Add(5 * time.Second)
	var lastState string
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers/"+transferID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar transferência status=%d body=%s", response.Code, response.Body.String())
		}
		transfer := decodeResponse(t, response)["transfer"].(map[string]any)
		lastState = transfer["state"].(string)
		if lastState != "queued" && lastState != "running" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if lastState != "completed" {
		t.Fatalf("transferência enfileirada não concluiu após conexão dos agentes: %s", lastState)
	}
	copied, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(copied) != string(payload) {
		t.Fatal("arquivo copiado diverge da origem")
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
