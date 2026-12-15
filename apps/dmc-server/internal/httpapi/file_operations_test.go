package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/protocol/resumehash"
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

func TestResumableFileTransferVersionGate(t *testing.T) {
	t.Parallel()
	if agentSupportsResumableFileTransfer(minimumFileOperationsAgentVersion) {
		t.Fatal("agente 0.1.39 não deveria ser considerado compatível com retomada")
	}
	if agentSupportsResumableFileTransfer("0.2.3") {
		t.Fatal("agente 0.2.3 não deveria ser considerado compatível com retomada")
	}
	if !agentSupportsResumableFileTransfer(minimumResumableTransferAgentVersion) {
		t.Fatal("agente 0.2.4 deveria ser considerado compatível com retomada")
	}
	if agentSupportsResumableFileTransfer("versao-invalida") {
		t.Fatal("versão inválida não deveria ser considerada compatível com retomada")
	}
}

func TestResumableFileTransferContinuesFromValidatedPrefix(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, sourcePrivateKey, sourcePublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumResumableTransferAgentVersion)
	targetID, targetPrivateKey, targetPublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumResumableTransferAgentVersion)

	root := t.TempDir()
	sourcePath := filepath.Join(root, "origem-retomada.bin")
	targetPath := filepath.Join(root, "destino-retomada.bin")
	payload := make([]byte, 600000)
	for index := range payload {
		payload[index] = byte((index*11 + 7) % 251)
	}
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	chunkSize := resumehash.ChunkBytes
	first := payload[:chunkSize]
	resumeHash, err := resumehash.AdvanceHex("", 0, first)
	if err != nil {
		t.Fatal(err)
	}
	transferID := "xfer-resume-integration"
	tempPath := targetPath + ".dmctransfer-" + transferID + ".tmp"
	if err := os.WriteFile(tempPath, first, 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO file_transfers (
		id, source_device_id, target_device_id, source_path, target_path,
		overwrite_existing, state, stage, size_bytes, transferred_bytes, resume_sha256,
		created_by, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, 0, 'queued', 'waiting_agent', ?, ?, ?, (SELECT id FROM users WHERE username = 'admin'), ?, ?)`,
		transferID, sourceID, targetID, sourcePath, targetPath, len(payload), len(first), resumeHash, now, now,
	); err != nil {
		t.Fatalf("inserir transferência interrompida: %v", err)
	}

	modified := append([]byte(nil), payload...)
	for index := chunkSize; index < len(modified); index++ {
		modified[index] = byte((index*3 + 19) % 251)
	}
	if err := os.WriteFile(sourcePath, modified, 0o600); err != nil {
		t.Fatal(err)
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	sourceCancel, sourceDone := connectRemoteOperationsAgent(t, httpServer.URL, sourceID, sourcePrivateKey, sourcePublicKey, minimumResumableTransferAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer sourceCancel()
	targetCancel, targetDone := connectRemoteOperationsAgent(t, httpServer.URL, targetID, targetPrivateKey, targetPublicKey, minimumResumableTransferAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer targetCancel()
	waitForDeviceOnline(t, handler, cookie, sourceID)
	waitForDeviceOnline(t, handler, cookie, targetID)

	deadline := time.Now().Add(8 * time.Second)
	var lastTransfer map[string]any
	for time.Now().Before(deadline) {
		response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers/"+transferID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar transferência retomada status=%d body=%s", response.Code, response.Body.String())
		}
		lastTransfer = decodeResponse(t, response)["transfer"].(map[string]any)
		if lastTransfer["state"] != "running" && lastTransfer["state"] != "queued" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if lastTransfer == nil || lastTransfer["state"] != "completed" {
		t.Fatalf("transferência retomada não concluiu: %#v", lastTransfer)
	}
	copied, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	expected := append([]byte(nil), payload[:chunkSize]...)
	expected = append(expected, modified[chunkSize:]...)
	if !bytes.Equal(copied, expected) {
		t.Fatal("transferência não preservou o prefixo validado da interrupção")
	}
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("temporário retomado não foi finalizado/removido: %v", err)
	}
	var resumedAudits int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action = 'device.file_transfer_resumed' AND metadata_json LIKE '%` + transferID + `%'`).Scan(&resumedAudits); err != nil {
		t.Fatal(err)
	}
	if resumedAudits != 1 {
		t.Fatalf("auditoria de retomada incorreta: %d", resumedAudits)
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

func TestResumableFileTransferRestartsWhenTemporaryPrefixIsInvalid(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, sourcePrivateKey, sourcePublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumResumableTransferAgentVersion)
	targetID, targetPrivateKey, targetPublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumResumableTransferAgentVersion)

	root := t.TempDir()
	sourcePath := filepath.Join(root, "origem-reinicio.bin")
	targetPath := filepath.Join(root, "destino-reinicio.bin")
	payload := make([]byte, 600000)
	for index := range payload {
		payload[index] = byte((index*7 + 3) % 251)
	}
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	chunkSize := resumehash.ChunkBytes
	first := payload[:chunkSize]
	resumeHash, err := resumehash.AdvanceHex("", 0, first)
	if err != nil {
		t.Fatal(err)
	}
	corruptedFirst := append([]byte(nil), first...)
	corruptedFirst[0] ^= 0xff
	transferID := "xfer-resume-restart"
	tempPath := targetPath + ".dmctransfer-" + transferID + ".tmp"
	if err := os.WriteFile(tempPath, corruptedFirst, 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO file_transfers (
		id, source_device_id, target_device_id, source_path, target_path,
		overwrite_existing, state, stage, size_bytes, transferred_bytes, resume_sha256,
		created_by, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, 0, 'queued', 'waiting_agent', ?, ?, ?, (SELECT id FROM users WHERE username = 'admin'), ?, ?)`,
		transferID, sourceID, targetID, sourcePath, targetPath, len(payload), len(first), resumeHash, now, now,
	); err != nil {
		t.Fatalf("inserir transferência interrompida: %v", err)
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	sourceCancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, sourceID, sourcePrivateKey, sourcePublicKey, minimumResumableTransferAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer sourceCancel()
	targetCancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, targetID, targetPrivateKey, targetPublicKey, minimumResumableTransferAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer targetCancel()
	waitForDeviceOnline(t, handler, cookie, sourceID)
	waitForDeviceOnline(t, handler, cookie, targetID)

	deadline := time.Now().Add(8 * time.Second)
	var lastTransfer map[string]any
	for time.Now().Before(deadline) {
		response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers/"+transferID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar reinício de retomada status=%d body=%s", response.Code, response.Body.String())
		}
		lastTransfer = decodeResponse(t, response)["transfer"].(map[string]any)
		if lastTransfer["state"] != "running" && lastTransfer["state"] != "queued" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if lastTransfer == nil || lastTransfer["state"] != "completed" {
		t.Fatalf("reinício após retomada inválida não concluiu: %#v", lastTransfer)
	}
	copied, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(copied, payload) {
		t.Fatal("arquivo reiniciado após retomada inválida diverge da origem")
	}
	var rejectedAudits int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action = 'device.file_transfer_resume_rejected' AND metadata_json LIKE '%` + transferID + `%'`).Scan(&rejectedAudits); err != nil {
		t.Fatal(err)
	}
	if rejectedAudits != 1 {
		t.Fatalf("auditoria de retomada rejeitada incorreta: %d", rejectedAudits)
	}
}

func TestTerminalFileTransferCleanupRemovesTemporaryOnTargetReconnect(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumResumableTransferAgentVersion)
	targetID, targetPrivateKey, targetPublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumResumableTransferAgentVersion)

	root := t.TempDir()
	targetPath := filepath.Join(root, "destino-limpo.bin")
	transferID := "xfer-terminal-cleanup"
	tempPath := targetPath + ".dmctransfer-" + transferID + ".tmp"
	if err := os.WriteFile(tempPath, []byte("parcial"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO file_transfers (
		id, source_device_id, target_device_id, source_path, target_path,
		overwrite_existing, state, stage, size_bytes, transferred_bytes, created_at, updated_at, completed_at
	) VALUES (?, ?, ?, ?, ?, 0, 'failed', 'finished', 100, 7, ?, ?, ?)`,
		transferID, sourceID, targetID, filepath.Join(root, "origem.bin"), targetPath, now, now, now,
	); err != nil {
		t.Fatalf("inserir transferência terminal: %v", err)
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	targetCancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, targetID, targetPrivateKey, targetPublicKey, minimumResumableTransferAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer targetCancel()
	waitForDeviceOnline(t, handler, cookie, targetID)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(tempPath); os.IsNotExist(err) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("temporário de transferência terminal não foi removido na reconexão do destino")
}

func TestBrowserTransferDeadlineRefresh(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			refreshBrowserTransferDeadlines(w)
			time.Sleep(90 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}),
		WriteTimeout: 30 * time.Millisecond,
	}
	go func() { _ = server.Serve(listener) }()
	defer func() { _ = server.Close() }()

	response, err := http.DefaultClient.Get("http://" + listener.Addr().String())
	if err != nil {
		t.Fatalf("resposta expirou apesar da extensão de deadline: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("resposta inesperada: status=%d body=%q", response.StatusCode, string(body))
	}
}

func TestBrowserFileUploadDownloadPipeline(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileCopyFidelityAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumFileCopyFidelityAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	root := t.TempDir()
	payload := make([]byte, 600000)
	for index := range payload {
		payload[index] = byte((index*31 + 7) % 251)
	}
	remotePath := filepath.Join(root, "upload-navegador.bin")
	uploadQuery := url.Values{}
	uploadQuery.Set("path", remotePath)
	uploadQuery.Set("size_bytes", strconv.FormatUint(uint64(len(payload)), 10))
	uploadURL := httpServer.URL + "/api/v1/devices/" + deviceID + "/files/upload?" + uploadQuery.Encode()
	uploadRequest, err := http.NewRequest(http.MethodPost, uploadURL, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	uploadRequest.Header.Set("Content-Type", "application/octet-stream")
	uploadRequest.Header.Set("X-DMC-Requested-With", "XMLHttpRequest")
	uploadRequest.AddCookie(cookie)
	uploadResponse, err := httpServer.Client().Do(uploadRequest)
	if err != nil {
		t.Fatalf("executar upload pelo navegador: %v", err)
	}
	uploadBody, _ := io.ReadAll(uploadResponse.Body)
	_ = uploadResponse.Body.Close()
	if uploadResponse.StatusCode != http.StatusCreated {
		t.Fatalf("upload status=%d body=%s", uploadResponse.StatusCode, string(uploadBody))
	}
	written, err := os.ReadFile(remotePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(written, payload) {
		t.Fatal("arquivo enviado pelo navegador diverge do conteúdo original")
	}

	downloadQuery := url.Values{}
	downloadQuery.Set("path", remotePath)
	downloadRequest, err := http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/devices/"+deviceID+"/files/download?"+downloadQuery.Encode(), nil)
	if err != nil {
		t.Fatal(err)
	}
	downloadRequest.AddCookie(cookie)
	downloadResponse, err := httpServer.Client().Do(downloadRequest)
	if err != nil {
		t.Fatalf("executar download pelo navegador: %v", err)
	}
	downloaded, _ := io.ReadAll(downloadResponse.Body)
	_ = downloadResponse.Body.Close()
	if downloadResponse.StatusCode != http.StatusOK {
		t.Fatalf("download status=%d body=%s", downloadResponse.StatusCode, string(downloaded))
	}
	if !bytes.Equal(downloaded, payload) {
		t.Fatal("arquivo baixado pelo navegador diverge do conteúdo original")
	}
	if got := downloadResponse.Header.Get("Content-Length"); got != strconv.Itoa(len(payload)) {
		t.Fatalf("Content-Length inesperado: %q", got)
	}
	if disposition := downloadResponse.Header.Get("Content-Disposition"); !strings.Contains(disposition, "upload-navegador.bin") {
		t.Fatalf("Content-Disposition sem nome do arquivo: %q", disposition)
	}

	zeroPath := filepath.Join(root, "vazio-navegador.bin")
	zeroQuery := url.Values{}
	zeroQuery.Set("path", zeroPath)
	zeroQuery.Set("size_bytes", "0")
	zeroRequest, err := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/devices/"+deviceID+"/files/upload?"+zeroQuery.Encode(), bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	zeroRequest.Header.Set("Content-Type", "application/octet-stream")
	zeroRequest.Header.Set("X-DMC-Requested-With", "XMLHttpRequest")
	zeroRequest.AddCookie(cookie)
	zeroResponse, err := httpServer.Client().Do(zeroRequest)
	if err != nil {
		t.Fatalf("executar upload vazio pelo navegador: %v", err)
	}
	zeroBody, _ := io.ReadAll(zeroResponse.Body)
	_ = zeroResponse.Body.Close()
	if zeroResponse.StatusCode != http.StatusCreated {
		t.Fatalf("upload vazio status=%d body=%s", zeroResponse.StatusCode, string(zeroBody))
	}
	zeroInfo, err := os.Stat(zeroPath)
	if err != nil || zeroInfo.Size() != 0 {
		t.Fatalf("arquivo vazio não foi criado corretamente: info=%v err=%v", zeroInfo, err)
	}
	zeroDownloadQuery := url.Values{}
	zeroDownloadQuery.Set("path", zeroPath)
	zeroDownloadRequest, err := http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/devices/"+deviceID+"/files/download?"+zeroDownloadQuery.Encode(), nil)
	if err != nil {
		t.Fatal(err)
	}
	zeroDownloadRequest.AddCookie(cookie)
	zeroDownloadResponse, err := httpServer.Client().Do(zeroDownloadRequest)
	if err != nil {
		t.Fatalf("executar download vazio pelo navegador: %v", err)
	}
	zeroDownloaded, _ := io.ReadAll(zeroDownloadResponse.Body)
	_ = zeroDownloadResponse.Body.Close()
	if zeroDownloadResponse.StatusCode != http.StatusOK || len(zeroDownloaded) != 0 {
		t.Fatalf("download vazio status=%d bytes=%d body=%s", zeroDownloadResponse.StatusCode, len(zeroDownloaded), string(zeroDownloaded))
	}

	collisionPath := filepath.Join(root, "envio-existente.txt")
	if err := os.WriteFile(collisionPath, []byte("antigo"), 0o600); err != nil {
		t.Fatal(err)
	}
	collisionPayload := []byte("conteudo novo")
	collisionModifiedAt := time.Date(2024, 5, 10, 10, 20, 30, 456000000, time.UTC)
	collisionQuery := url.Values{}
	collisionQuery.Set("path", collisionPath)
	collisionQuery.Set("size_bytes", strconv.Itoa(len(collisionPayload)))
	collisionQuery.Set("collision_strategy", "rename")
	collisionQuery.Set("modified_at_ms", strconv.FormatInt(collisionModifiedAt.UnixMilli(), 10))
	collisionRequest, err := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/devices/"+deviceID+"/files/upload?"+collisionQuery.Encode(), bytes.NewReader(collisionPayload))
	if err != nil {
		t.Fatal(err)
	}
	collisionRequest.Header.Set("Content-Type", "application/octet-stream")
	collisionRequest.Header.Set("X-DMC-Requested-With", "XMLHttpRequest")
	collisionRequest.AddCookie(cookie)
	collisionResponse, err := httpServer.Client().Do(collisionRequest)
	if err != nil {
		t.Fatalf("executar upload com colisão pelo navegador: %v", err)
	}
	collisionBody, _ := io.ReadAll(collisionResponse.Body)
	_ = collisionResponse.Body.Close()
	if collisionResponse.StatusCode != http.StatusCreated {
		t.Fatalf("upload com colisão status=%d body=%s", collisionResponse.StatusCode, string(collisionBody))
	}
	var collisionResult struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(collisionBody, &collisionResult); err != nil {
		t.Fatal(err)
	}
	expectedCollisionPath := filepath.Join(root, "envio-existente (1).txt")
	if collisionResult.Path != expectedCollisionPath {
		t.Fatalf("upload renomeado retornou caminho incorreto: got=%q want=%q", collisionResult.Path, expectedCollisionPath)
	}
	originalCollision, err := os.ReadFile(collisionPath)
	if err != nil || string(originalCollision) != "antigo" {
		t.Fatalf("arquivo original do upload não foi preservado: %q err=%v", string(originalCollision), err)
	}
	renamedCollision, err := os.ReadFile(expectedCollisionPath)
	if err != nil || string(renamedCollision) != string(collisionPayload) {
		t.Fatalf("arquivo renomeado do upload incorreto: %q err=%v", string(renamedCollision), err)
	}
	collisionInfo, err := os.Stat(expectedCollisionPath)
	if err != nil {
		t.Fatal(err)
	}
	if collisionInfo.ModTime().UnixMilli() != collisionModifiedAt.UnixMilli() {
		t.Fatalf("data de modificação do upload não foi preservada: got=%d want=%d", collisionInfo.ModTime().UnixMilli(), collisionModifiedAt.UnixMilli())
	}

	for action, expected := range map[string]int{
		"device.browser_file_upload_requested": 3, "device.browser_file_upload_finished": 3,
		"device.browser_file_download_requested": 2, "device.browser_file_download_finished": 2,
	} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action = ?`, action).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != expected {
			t.Fatalf("auditoria %s incorreta: esperado %d, obtido %d", action, expected, count)
		}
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
	sourceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumResumableTransferAgentVersion)
	targetID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumResumableTransferAgentVersion)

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
	resumeHash, err := resumehash.AdvanceHex("", 0, bytes.Repeat([]byte{7}, 250))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE file_transfers SET state = 'running', stage = 'reading', size_bytes = 1000, transferred_bytes = 250, resume_sha256 = ?, started_at = ? WHERE id = ?`, resumeHash, now, restartID); err != nil {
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
	if state != "queued" || stage != "waiting_agent" || transferred != 250 || startedAt.Valid {
		t.Fatalf("transferência interrompida não preservou progresso elegível para retomada: state=%s stage=%s transferred=%d started=%v", state, stage, transferred, startedAt)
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

func TestFileTransferRenameCollisionAndPreserveMetadataPipeline(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, sourcePrivateKey, sourcePublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileCopyFidelityAgentVersion)
	targetID, targetPrivateKey, targetPublicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileCopyFidelityAgentVersion)

	root := t.TempDir()
	sourcePath := filepath.Join(root, "relatorio.txt")
	payload := []byte("conteudo preservado")
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	modifiedAt := time.Date(2024, 4, 8, 15, 30, 0, 123000000, time.UTC)
	if err := os.Chtimes(sourcePath, modifiedAt, modifiedAt); err != nil {
		t.Fatal(err)
	}
	targetPath := filepath.Join(root, "copia.txt")
	if err := os.WriteFile(targetPath, []byte("antigo"), 0o600); err != nil {
		t.Fatal(err)
	}
	renamedPath := filepath.Join(root, "copia (1).txt")

	transferBody, _ := json.Marshal(map[string]any{
		"source_device_id": sourceID, "source_path": sourcePath,
		"target_device_id": targetID, "target_path": targetPath,
		"collision_strategy": "rename",
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-transfers", transferBody, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar transferência com renomeação status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)["transfer"].(map[string]any)
	if created["collision_strategy"] != "rename" {
		t.Fatalf("estratégia de colisão não persistida na resposta: %#v", created)
	}
	transferID := created["id"].(string)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	sourceCancel, sourceDone := connectRemoteOperationsAgent(t, httpServer.URL, sourceID, sourcePrivateKey, sourcePublicKey, minimumFileCopyFidelityAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer sourceCancel()
	targetCancel, targetDone := connectRemoteOperationsAgent(t, httpServer.URL, targetID, targetPrivateKey, targetPublicKey, minimumFileCopyFidelityAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer targetCancel()

	deadline := time.Now().Add(6 * time.Second)
	var transfer map[string]any
	lastState := ""
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers/"+transferID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar transferência status=%d body=%s", response.Code, response.Body.String())
		}
		transfer = decodeResponse(t, response)["transfer"].(map[string]any)
		lastState = transfer["state"].(string)
		if lastState != "queued" && lastState != "running" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if lastState != "completed" {
		t.Fatalf("transferência com renomeação não concluiu: state=%s transfer=%#v", lastState, transfer)
	}
	if transfer["target_path"] != renamedPath {
		t.Fatalf("caminho final persistido incorreto: got=%q want=%q", transfer["target_path"], renamedPath)
	}
	original, err := os.ReadFile(targetPath)
	if err != nil || string(original) != "antigo" {
		t.Fatalf("arquivo original não foi preservado: %q err=%v", string(original), err)
	}
	copied, err := os.ReadFile(renamedPath)
	if err != nil || string(copied) != string(payload) {
		t.Fatalf("arquivo renomeado incorreto: %q err=%v", string(copied), err)
	}
	info, err := os.Stat(renamedPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.ModTime().UnixMilli() != modifiedAt.UnixMilli() {
		t.Fatalf("data de modificação não preservada ponta a ponta: got=%d want=%d", info.ModTime().UnixMilli(), modifiedAt.UnixMilli())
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

func TestRenameCollisionStrategyRequiresFidelityCapableTargetAgent(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	sourceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileCopyFidelityAgentVersion)
	oldTargetID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)

	transferBody, _ := json.Marshal(map[string]any{
		"source_device_id": sourceID, "source_path": `C:\origem\arquivo.bin`,
		"target_device_id": oldTargetID, "target_path": `C:\destino\arquivo.bin`, "collision_strategy": "rename",
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-transfers", transferBody, cookie, true)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "collision_strategy_unsupported") {
		t.Fatalf("transferência rename com agente antigo deveria ser recusada: status=%d body=%s", response.Code, response.Body.String())
	}

	copyBody, _ := json.Marshal(map[string]any{
		"source_device_id": sourceID, "source_path": `C:\origem\pasta`,
		"target_device_id": oldTargetID, "target_path": `C:\destino\pasta`, "collision_strategy": "rename",
	})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-copy-jobs", copyBody, cookie, true)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "collision_strategy_unsupported") {
		t.Fatalf("cópia rename com agente antigo deveria ser recusada: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFileTransferModeBitsCrossPlatformCompatibility(t *testing.T) {
	if got := fileTransferModeBitsForTarget(0o750, "linux", "linux"); got != 0o750 {
		t.Fatalf("linux→linux deveria preservar permissões POSIX: %#o", got)
	}
	if got := fileTransferModeBitsForTarget(0o750, "linux", "windows"); got != 0o750 {
		t.Fatalf("linux→windows deveria preservar a aproximação suportada: %#o", got)
	}
	if got := fileTransferModeBitsForTarget(0o666, "windows", "linux"); got != 0 {
		t.Fatalf("windows→linux não deveria criar permissões POSIX artificiais: %#o", got)
	}
	if got := fileTransferModeBitsForTarget(0o666, "windows", "windows"); got != 0o666 {
		t.Fatalf("windows→windows deveria preservar o modo aproximado da origem: %#o", got)
	}
}
