package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func fileCopyTestOS() (string, string) {
	if runtime.GOOS == "linux" {
		return "linux", "Ubuntu 24.04"
	}
	return "windows", "Windows 11 (build 22631)"
}

func TestFileCopyPathNormalizationAndSelfCopyValidation(t *testing.T) {
	if !sameOrDescendantFileCopyPath(`/origem/sub/..`, `/origem`, "linux") {
		t.Fatal("normalização Linux não reconheceu o mesmo diretório com segmento ..")
	}
	if !sameOrDescendantFileCopyPath(`/origem/sub/../filho`, `/origem`, "linux") {
		t.Fatal("normalização Linux não reconheceu descendente com segmento ..")
	}
	if sameOrDescendantFileCopyPath(`/outro`, `/origem`, "linux") {
		t.Fatal("normalização Linux tratou caminho fora da árvore como descendente")
	}
	if !sameOrDescendantFileCopyPath(`C:\Origem\sub\..`, `c:\origem`, "windows") {
		t.Fatal("normalização Windows não reconheceu o mesmo diretório com segmento ..")
	}
	if !sameOrDescendantFileCopyPath(`C:\Origem\sub\..\filho`, `c:\origem`, "windows") {
		t.Fatal("normalização Windows não reconheceu descendente com segmento ..")
	}
	if sameOrDescendantFileCopyPath(`C:\Origem2`, `C:\Origem`, "windows") {
		t.Fatal("normalização Windows tratou prefixo textual fora da árvore como descendente")
	}

	for _, test := range []struct {
		name     string
		targetOS string
		valid    bool
	}{
		{"arquivo.txt", "windows", true},
		{`pasta\aninhada`, "windows", false},
		{"..", "windows", false},
		{"NUL.txt", "windows", false},
		{"nome ", "windows", false},
		{"pergunta?.txt", "windows", false},
		{`pasta\linux-valida`, "linux", true},
		{"dois/pontos", "linux", false},
	} {
		if got := fileCopyEntryNameCompatibleForTarget(test.name, test.targetOS); got != test.valid {
			t.Fatalf("compatibilidade de nome %q para %s: esperado %v, obtido %v", test.name, test.targetOS, test.valid, got)
		}
	}

	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	osType, osVersion := fileCopyTestOS()
	deviceID, _, _ := enrollRemoteOperationsDeviceForOS(t, handler, cookie, minimumFileOperationsAgentVersion, osType, osVersion)
	sourcePath := `C:\origem`
	targetPath := `C:\origem\sub\..`
	if osType == "linux" {
		sourcePath = "/origem"
		targetPath = "/origem/sub/.."
	}
	body, _ := json.Marshal(map[string]any{
		"source_device_id": deviceID, "source_path": sourcePath,
		"target_device_id": deviceID, "target_path": targetPath,
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-copy-jobs", body, cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("cópia para dentro dela mesma com .. deveria ser rejeitada: status=%d body=%s", response.Code, response.Body.String())
	}
	if decodeResponse(t, response)["error"].(map[string]any)["code"] != "invalid_copy_target" {
		t.Fatalf("erro de validação incorreto: %s", response.Body.String())
	}
}

func TestFileCopyExpansionSkipsNamesIncompatibleWithTarget(t *testing.T) {
	server, _ := newTestServer(t)
	now := time.Now().UnixMilli()
	job, err := server.queries.CreateFileCopyJob(context.Background(), storegen.CreateFileCopyJobParams{
		ID: "fcj_names", SourceDeviceID: "dev_source", TargetDeviceID: "dev_target",
		SourcePath: "/origem", TargetPath: `C:\destino`, State: "running", Stage: "expanding",
		CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	item := storegen.FileCopyItem{JobID: job.ID, SourcePath: "/origem", TargetPath: `C:\destino`}
	target := storegen.Device{OsType: sql.NullString{String: "windows", Valid: true}}
	created, err := server.expandFileCopyDirectory(context.Background(), job, item, target, []*agentv1.FileEntry{
		{Name: `pasta\aninhada`, Path: `/origem/pasta\aninhada`, SizeBytes: 123},
		{Name: "arquivo.txt", Path: "/origem/arquivo.txt", SizeBytes: 10},
		{Name: "CaSe.txt", Path: "/origem/CaSe.txt", SizeBytes: 5},
		{Name: "case.txt", Path: "/origem/case.txt", SizeBytes: 7},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 2 {
		t.Fatalf("somente os arquivos compatíveis e sem colisão deveriam ser enfileirados: %d", len(created))
	}
	stats, err := server.queries.GetFileCopyJobStats(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalFiles != 2 || stats.SkippedEntries != 2 || fileCopyInt64(stats.TotalBytes) != 15 {
		t.Fatalf("estatísticas de entradas ignoradas incorretas: %#v", stats)
	}
	var collisionReason string
	if err := server.db.QueryRow(`SELECT error_message FROM file_copy_items WHERE job_id = ? AND source_path = ?`, job.ID, "/origem/case.txt").Scan(&collisionReason); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(collisionReason, "colide") {
		t.Fatalf("motivo da colisão case-insensitive incorreto: %q", collisionReason)
	}
}

func TestFileCopyJobOfflineQueueAndCancellation(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	osType, osVersion := fileCopyTestOS()
	sourceID, _, _ := enrollRemoteOperationsDeviceForOS(t, handler, cookie, minimumFileOperationsAgentVersion, osType, osVersion)
	targetID, _, _ := enrollRemoteOperationsDeviceForOS(t, handler, cookie, minimumFileOperationsAgentVersion, osType, osVersion)

	body, _ := json.Marshal(map[string]any{
		"source_device_id": sourceID, "source_path": `C:\origem\pasta`,
		"target_device_id": targetID, "target_path": `D:\destino\pasta`, "overwrite": true,
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-copy-jobs", body, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar cópia recursiva offline status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)["copy_job"].(map[string]any)
	if created["state"] != "queued" || created["stage"] != "queued" {
		t.Fatalf("cópia recursiva deveria iniciar enfileirada: %#v", created)
	}
	jobID := created["id"].(string)

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/file-copy-jobs/"+jobID, nil, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("cancelar cópia recursiva enfileirada status=%d body=%s", response.Code, response.Body.String())
	}
	deadline := time.Now().Add(3 * time.Second)
	state := ""
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-copy-jobs/"+jobID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar cópia recursiva status=%d body=%s", response.Code, response.Body.String())
		}
		state = decodeResponse(t, response)["copy_job"].(map[string]any)["state"].(string)
		if state == "cancelled" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if state != "cancelled" {
		t.Fatalf("cópia recursiva não foi cancelada: %s", state)
	}
	var itemState string
	if err := db.QueryRow(`SELECT state FROM file_copy_items WHERE job_id = ?`, jobID).Scan(&itemState); err != nil {
		t.Fatal(err)
	}
	if itemState != "cancelled" {
		t.Fatalf("raiz pendente não foi cancelada: %s", itemState)
	}
}

func TestFileCopyJobPersistentRecursivePipeline(t *testing.T) {
	server, db := newTestServer(t)
	handler := server.Handler()
	cookie := createVerifiedAdminSession(t, handler)
	osType, osVersion := fileCopyTestOS()
	sourceID, sourcePrivateKey, sourcePublicKey := enrollRemoteOperationsDeviceForOS(t, handler, cookie, minimumFileOperationsAgentVersion, osType, osVersion)
	targetID, targetPrivateKey, targetPublicKey := enrollRemoteOperationsDeviceForOS(t, handler, cookie, minimumFileOperationsAgentVersion, osType, osVersion)

	root := t.TempDir()
	sourceRoot := filepath.Join(root, "origem")
	if err := os.MkdirAll(filepath.Join(sourceRoot, "filha", "profunda"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sourceRoot, "vazia"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"raiz.txt":                                    "conteudo da raiz",
		filepath.Join("filha", "meio.txt"):            "conteudo intermediario",
		filepath.Join("filha", "profunda", "fim.txt"): "conteudo profundo",
	}
	for relative, content := range files {
		if err := os.WriteFile(filepath.Join(sourceRoot, relative), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	targetRoot := filepath.Join(root, "destino", "origem")
	body, _ := json.Marshal(map[string]any{
		"source_device_id": sourceID, "source_path": sourceRoot,
		"target_device_id": targetID, "target_path": targetRoot, "overwrite": false,
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/file-copy-jobs", body, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar cópia recursiva status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)["copy_job"].(map[string]any)
	if created["state"] != "queued" {
		t.Fatalf("cópia recursiva não foi persistida como enfileirada: %#v", created)
	}
	jobID := created["id"].(string)

	if _, err := db.Exec(`UPDATE file_copy_items SET state = 'processing', started_at = ? WHERE job_id = ?`, time.Now().UnixMilli(), jobID); err != nil {
		t.Fatal(err)
	}
	server.ReconcileInterruptedFileCopyJobs(t.Context())
	var rootState string
	if err := db.QueryRow(`SELECT state FROM file_copy_items WHERE job_id = ?`, jobID).Scan(&rootState); err != nil {
		t.Fatal(err)
	}
	if rootState != "pending" {
		t.Fatalf("expansão interrompida não voltou para a fila na reconciliação: %s", rootState)
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	loopCtx, stopLoops := context.WithCancel(context.Background())
	defer stopLoops()
	go server.FileTransferQueueLoop(loopCtx)
	go server.FileCopyJobLoop(loopCtx)
	sourceCancel, sourceDone := connectRemoteOperationsAgentForOS(t, httpServer.URL, sourceID, sourcePrivateKey, sourcePublicKey, minimumFileOperationsAgentVersion, osType, osVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer sourceCancel()
	targetCancel, targetDone := connectRemoteOperationsAgentForOS(t, httpServer.URL, targetID, targetPrivateKey, targetPublicKey, minimumFileOperationsAgentVersion, osType, osVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer targetCancel()
	waitForDeviceOnline(t, handler, cookie, sourceID)
	waitForDeviceOnline(t, handler, cookie, targetID)

	deadline := time.Now().Add(10 * time.Second)
	var job map[string]any
	state := ""
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-copy-jobs/"+jobID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar cópia recursiva status=%d body=%s", response.Code, response.Body.String())
		}
		job = decodeResponse(t, response)["copy_job"].(map[string]any)
		state = job["state"].(string)
		if state != "queued" && state != "running" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if state != "completed" {
		t.Fatalf("cópia recursiva não concluiu: state=%s job=%#v", state, job)
	}
	if int(job["total_files"].(float64)) != len(files) || int(job["completed_files"].(float64)) != len(files) {
		t.Fatalf("contadores de arquivos incorretos: %#v", job)
	}
	if int(job["completed_directories"].(float64)) != 4 {
		t.Fatalf("contadores de diretórios incorretos: %#v", job)
	}
	for relative, content := range files {
		copied, err := os.ReadFile(filepath.Join(targetRoot, relative))
		if err != nil {
			t.Fatalf("ler arquivo copiado %s: %v", relative, err)
		}
		if string(copied) != content {
			t.Fatalf("conteúdo copiado diverge em %s", relative)
		}
	}
	if info, err := os.Stat(filepath.Join(targetRoot, "vazia")); err != nil || !info.IsDir() {
		t.Fatalf("diretório vazio não foi copiado: err=%v", err)
	}
	var linkedTransfers int
	if err := db.QueryRow(`SELECT COUNT(*) FROM file_transfers WHERE copy_job_id = ?`, jobID).Scan(&linkedTransfers); err != nil {
		t.Fatal(err)
	}
	if linkedTransfers != len(files) {
		t.Fatalf("transferências vinculadas ao trabalho incorretas: %d", linkedTransfers)
	}
	for eventType, expected := range map[string]int{
		"device.files_listed":            4,
		"device.file_operation":          4,
		"device.file_transfer_requested": len(files),
		"device.file_transfer_finished":  len(files),
		"device.file_copy_finished":      1,
	} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action = ? AND metadata_json LIKE ?`, eventType, `%`+jobID+`%`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != expected {
			t.Fatalf("auditoria %s incorreta: esperado %d, obtido %d", eventType, expected, count)
		}
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-copy-jobs?limit=10", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("listar histórico de cópias recursivas status=%d body=%s", response.Code, response.Body.String())
	}
	jobs := decodeResponse(t, response)["copy_jobs"].([]any)
	if len(jobs) != 1 || jobs[0].(map[string]any)["id"] != jobID {
		t.Fatalf("histórico de cópias recursivas incorreto: %#v", jobs)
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

func TestFileCopyExpansionRenamesIncompatibleAndCaseCollidingNames(t *testing.T) {
	server, db := newTestServer(t)
	now := time.Now().UnixMilli()
	job, err := server.queries.CreateFileCopyJob(context.Background(), storegen.CreateFileCopyJobParams{
		ID: "fcj_rename_names", SourceDeviceID: "dev_source", TargetDeviceID: "dev_target",
		SourcePath: "/origem", TargetPath: `C:\destino`, CollisionStrategy: "rename", IncompatibleNameStrategy: "rename",
		State: "running", Stage: "expanding", CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	item := storegen.FileCopyItem{JobID: job.ID, SourcePath: "/origem", TargetPath: `C:\destino`}
	target := storegen.Device{OsType: sql.NullString{String: "windows", Valid: true}}
	created, err := server.expandFileCopyDirectory(context.Background(), job, item, target, []*agentv1.FileEntry{
		{Name: "pergunta?.txt", Path: "/origem/pergunta?.txt", SizeBytes: 11},
		{Name: "NUL.txt", Path: "/origem/NUL.txt", SizeBytes: 12},
		{Name: "CaSe.txt", Path: "/origem/CaSe.txt", SizeBytes: 5},
		{Name: "case.txt", Path: "/origem/case.txt", SizeBytes: 7},
		{Name: "case (1).txt", Path: "/origem/case (1).txt", SizeBytes: 9},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 5 {
		t.Fatalf("todas as entradas deveriam ser enfileiradas com renomeação compatível: %d", len(created))
	}
	expectedTargets := map[string]string{
		"/origem/pergunta?.txt": `C:\destino\pergunta_.txt`,
		"/origem/NUL.txt":       `C:\destino\_NUL.txt`,
		"/origem/CaSe.txt":      `C:\destino\CaSe.txt`,
		"/origem/case.txt":      `C:\destino\case (1).txt`,
		"/origem/case (1).txt":  `C:\destino\case (1) (1).txt`,
	}
	rows, err := db.Query(`SELECT source_path, target_path, state FROM file_copy_items WHERE job_id = ? AND kind = 'file'`, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	actual := map[string]string{}
	for rows.Next() {
		var sourcePath, targetPath, state string
		if err := rows.Scan(&sourcePath, &targetPath, &state); err != nil {
			t.Fatal(err)
		}
		if state != "queued" {
			t.Fatalf("arquivo deveria estar enfileirado: %s state=%s", sourcePath, state)
		}
		actual[sourcePath] = targetPath
	}
	if len(actual) != len(expectedTargets) {
		t.Fatalf("quantidade de itens de arquivo incorreta: %#v", actual)
	}
	for sourcePath, expected := range expectedTargets {
		if actual[sourcePath] != expected {
			t.Fatalf("destino de %s incorreto: got=%q want=%q (todos=%#v)", sourcePath, actual[sourcePath], expected, actual)
		}
	}
}
