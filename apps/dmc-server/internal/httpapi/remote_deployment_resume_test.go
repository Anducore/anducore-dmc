package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
)

func TestResumeRemoteDeploymentContinuesOnlyInterruptedTargets(t *testing.T) {
	server, db := newTestServerWithUpdates(t)
	handler := server.Handler()
	adminCookie := createVerifiedAdminSession(t, handler)

	codePlain, err := auth.NewEnrollmentCode()
	if err != nil {
		t.Fatal(err)
	}
	codeCiphertext, err := server.encryptEnrollmentCode(context.Background(), codePlain)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	_, err = db.Exec(`INSERT INTO enrollment_codes (
		id, code_hash, code_ciphertext, label, expires_at, max_uses, use_count, created_at
	) VALUES ('enc_resume', ?, ?, 'retomada', ?, 3, 1, ?)`,
		auth.HashToken(auth.NormalizeEnrollmentCode(codePlain)), nullStringValue(codeCiphertext), now+int64(time.Hour/time.Millisecond), now)
	if err != nil {
		t.Fatalf("semear código de ativação: %v", err)
	}
	_, err = db.Exec(`INSERT INTO remote_deployments (
		id, label, server_url, allow_insecure_http, status, total_targets, succeeded_targets, failed_targets,
		enrollment_code_id, created_at, started_at, finished_at
	) VALUES ('dep_resume', 'lote interrompido', 'http://srv:8080', 0, 'interrupted', 3, 1, 2, 'enc_resume', ?, ?, ?)`, now-10000, now-9000, now-1000)
	if err != nil {
		t.Fatalf("semear implantação interrompida: %v", err)
	}
	seedRemoteDeploymentTargetStatus(t, db, "det_resume_ok", "dep_resume", "succeeded", "windows", 0, 0)
	seedRemoteDeploymentTargetStatus(t, db, "det_resume_failed", "dep_resume", "failed", "windows", 0, 0)
	seedRemoteDeploymentTargetStatus(t, db, "det_resume_interrupted", "dep_resume", "interrupted", "windows", 0, 0)
	// O alvo retomado recusa conexão rapidamente e deve terminar como falha
	// nova sem alterar os resultados já conhecidos dos demais alvos.
	if _, err := db.Exec(`UPDATE remote_deployment_targets SET host = '127.0.0.1', port = 1 WHERE id = 'det_resume_interrupted'`); err != nil {
		t.Fatal(err)
	}

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_resume/resume", []byte(`{"windows_password":"senha-efemera"}`), adminCookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("retomada válida: código %d, esperava 202; body=%s", response.Code, response.Body.String())
	}

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		status := remoteDeploymentStatus(t, db, "dep_resume")
		if status != "pending" && status != "running" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if status := remoteDeploymentStatus(t, db, "dep_resume"); status != "partial" {
		t.Fatalf("status final = %s, esperava partial", status)
	}
	statuses := remoteTargetStatuses(t, db, "dep_resume")
	if statuses["det_resume_ok"] != "succeeded" || statuses["det_resume_failed"] != "failed" || statuses["det_resume_interrupted"] != "failed" {
		t.Fatalf("status finais inesperados: %v", statuses)
	}
	var succeeded, failed int64
	if err := db.QueryRow(`SELECT succeeded_targets, failed_targets FROM remote_deployments WHERE id = 'dep_resume'`).Scan(&succeeded, &failed); err != nil {
		t.Fatal(err)
	}
	if succeeded != 1 || failed != 2 {
		t.Fatalf("contadores finais = %d/%d, esperava 1/2", succeeded, failed)
	}
}

func TestResumeRemoteDeploymentRejectsNonInterruptedBatch(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	seedRemoteDeployment(t, db, "dep_resume_running", "running", []string{"det_running"})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_resume_running/resume", []byte(`{"windows_password":"x"}`), adminCookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("retomada de lote em andamento: código %d, esperava 409; body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_inexistente/resume", []byte(`{"windows_password":"x"}`), adminCookie, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("retomada inexistente: código %d, esperava 404", response.Code)
	}
}

func TestResumeRemoteDeploymentRequiresCredentials(t *testing.T) {
	server, db := newTestServerWithUpdates(t)
	handler := server.Handler()
	adminCookie := createVerifiedAdminSession(t, handler)
	codePlain, err := auth.NewEnrollmentCode()
	if err != nil {
		t.Fatal(err)
	}
	codeCiphertext, err := server.encryptEnrollmentCode(context.Background(), codePlain)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO enrollment_codes (id, code_hash, code_ciphertext, expires_at, max_uses, created_at) VALUES ('enc_resume_creds', ?, ?, ?, 1, ?)`,
		auth.HashToken(auth.NormalizeEnrollmentCode(codePlain)), nullStringValue(codeCiphertext), now+int64(time.Hour/time.Millisecond), now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO remote_deployments (id, server_url, allow_insecure_http, status, total_targets, failed_targets, enrollment_code_id, created_at) VALUES ('dep_resume_creds', 'http://srv:8080', 0, 'interrupted', 1, 1, 'enc_resume_creds', ?)`, now); err != nil {
		t.Fatal(err)
	}
	seedRemoteDeploymentTargetStatus(t, db, "det_resume_creds", "dep_resume_creds", "interrupted", "windows", 0, 0)
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_resume_creds/resume", []byte(`{}`), adminCookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("retomada sem credenciais: código %d, esperava 409; body=%s", response.Code, response.Body.String())
	}
	if got := remoteDeploymentStatus(t, db, "dep_resume_creds"); got != "interrupted" {
		t.Fatalf("status após validação sem credenciais = %s, esperava interrupted", got)
	}
}
