package httpapi

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func insertFileDeleteJobForTest(t *testing.T, db *sql.DB, id, deviceID, state, stage string) {
	t.Helper()
	now := time.Now().UnixMilli()
	var startedAt any
	if state == "running" {
		startedAt = now
	}
	if _, err := db.Exec(`INSERT INTO file_delete_jobs (
		id, device_id, path, operation_request_id, state, stage, entries_processed, entries_discovered,
		created_at, started_at, updated_at, cancel_requested
	) VALUES (?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?, 0)`, id, deviceID, `C:\Temp\arvore`, "req-"+id, state, stage, now, startedAt, now); err != nil {
		t.Fatal(err)
	}
}

func TestQueuedFileDeleteJobCanBeCancelledBeforeStart(t *testing.T) {
	server, db := newTestServer(t)
	handler := server.Handler()
	cookie := createVerifiedAdminSession(t, handler)
	insertFileDeleteJobForTest(t, db, "fdj-teste-cancelado", "dispositivo-teste", "queued", "queued")

	response := performJSONRequest(t, handler, http.MethodDelete, "/api/v1/file-delete-jobs/fdj-teste-cancelado", nil, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("cancelar exclusão enfileirada status=%d body=%s", response.Code, response.Body.String())
	}
	var state, stage string
	var completedAt sql.NullInt64
	deadline := time.Now().Add(2 * time.Second)
	for {
		server.processFileDeleteJobs(t.Context())
		if err := db.QueryRow(`SELECT state, stage, completed_at FROM file_delete_jobs WHERE id = ?`, "fdj-teste-cancelado").Scan(&state, &stage, &completedAt); err != nil {
			t.Fatal(err)
		}
		if state == "cancelled" || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if state != "cancelled" || stage != "finished" || !completedAt.Valid {
		t.Fatalf("exclusão enfileirada não foi cancelada corretamente: state=%s stage=%s completed=%v", state, stage, completedAt)
	}
	var cancelAudits int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action = 'device.file_delete_cancel_requested'`).Scan(&cancelAudits); err != nil {
		t.Fatal(err)
	}
	if cancelAudits != 1 {
		t.Fatalf("auditoria de cancelamento incorreta: %d", cancelAudits)
	}
}

func TestFileDeleteProgressIsPersistedOnlyForOwningDevice(t *testing.T) {
	server, db := newTestServer(t)
	insertFileDeleteJobForTest(t, db, "fdj-teste-progresso", "dispositivo-teste", "running", "deleting")

	server.recordFileOperationProgress("outro-dispositivo", &agentv1.FileOperationProgress{
		RequestId: "req-fdj-teste-progresso", CurrentPath: `C:\Temp\arvore\arquivo.txt`, EntriesProcessed: 10, EntriesDiscovered: 20,
	})
	var processed int64
	if err := db.QueryRow(`SELECT entries_processed FROM file_delete_jobs WHERE id = ?`, "fdj-teste-progresso").Scan(&processed); err != nil {
		t.Fatal(err)
	}
	if processed != 0 {
		t.Fatalf("progresso de dispositivo incorreto foi persistido: %d", processed)
	}

	server.recordFileOperationProgress("dispositivo-teste", &agentv1.FileOperationProgress{
		RequestId: "req-fdj-teste-progresso", CurrentPath: `C:\Temp\arvore\arquivo.txt`, EntriesProcessed: 10, EntriesDiscovered: 20,
	})
	var discovered int64
	var currentPath string
	if err := db.QueryRow(`SELECT entries_processed, entries_discovered, current_path FROM file_delete_jobs WHERE id = ?`, "fdj-teste-progresso").Scan(&processed, &discovered, &currentPath); err != nil {
		t.Fatal(err)
	}
	if processed != 10 || discovered != 20 || currentPath != `C:\Temp\arvore\arquivo.txt` {
		t.Fatalf("progresso persistido incorreto: processed=%d discovered=%d current=%q", processed, discovered, currentPath)
	}
}

func TestRecursiveDeleteJobRejectsOverlappingActivePath(t *testing.T) {
	server, db := newTestServer(t)
	handler := server.Handler()
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumRecursiveFileDeleteAgentVersion)
	if _, err := db.Exec(`UPDATE devices SET status = 'online' WHERE id = ?`, deviceID); err != nil {
		t.Fatal(err)
	}
	insertFileDeleteJobForTest(t, db, "fdj-teste-sobreposto", deviceID, "running", "deleting")

	body := []byte(`{"operation":"delete","path":"C:\\Temp\\arvore","recursive":true}`)
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", body, cookie, true)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "delete_job_conflict") {
		t.Fatalf("exclusão sobreposta deveria ser recusada: status=%d body=%s", response.Code, response.Body.String())
	}
}
