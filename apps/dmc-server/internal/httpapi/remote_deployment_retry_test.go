package httpapi

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/packages/updatemeta"
)

// seedRemoteDeploymentTargetStatus insere um alvo com status e parâmetros de
// conexão arbitrários para testes de retentativa.
func seedRemoteDeploymentTargetStatus(t *testing.T, db *sql.DB, targetID, deploymentID, status, osType string, useTLS, insecure int64) {
	t.Helper()
	now := time.Now().UnixMilli()
	protocol := "winrm"
	if osType == "linux" {
		protocol = ""
	}
	_, err := db.Exec(`INSERT INTO remote_deployment_targets (
		id, deployment_id, host, os_type, port, username, auth_method, status, stage, detail, created_at, started_at, finished_at, protocol, use_tls, insecure_skip_verify
	) VALUES (?, ?, ?, ?, 5986, 'administrator', 'ntlm', ?, '', NULL, ?, NULL, NULL, ?, ?, ?)`,
		targetID, deploymentID, "host-"+targetID, osType, status, now, protocol, useTLS, insecure)
	if err != nil {
		t.Fatalf("semear alvo %s: %v", targetID, err)
	}
}

// newTestServerWithUpdates cria servidor de teste com diretório de pacotes de
// agente populado, necessário para a criação de lotes pela API.
func newTestServerWithUpdates(t *testing.T) (*Server, *sql.DB) {
	t.Helper()
	server, db := newTestServer(t)
	updateRoot := t.TempDir()
	packageDir := filepath.Join(updateRoot, "windows", "x64")
	if err := os.MkdirAll(packageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("msi-de-teste-retry")
	if err := os.WriteFile(filepath.Join(packageDir, "agent.msi"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	manifest := updatemeta.Manifest{
		Schema: updatemeta.Schema, OSType: "windows", Arch: "x64", Version: "9.9.9",
		FileName: "agent.msi", SizeBytes: uint64(len(payload)), SHA256: hex.EncodeToString(sum[:]),
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, updatemeta.CanonicalPayload(manifest)))
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageDir, "agent-update.json"), manifestJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	server.cfg.UpdateRoot = updateRoot
	return server, db
}

func TestRetryRemoteDeploymentEndpointValidation(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_inexistente/retry", []byte(`{"windows_password":"x"}`), adminCookie, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("implantação inexistente: código %d, esperava 404", response.Code)
	}

	seedRemoteDeployment(t, db, "dep_retry_running", "running", []string{"det_rr1"})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_retry_running/retry", []byte(`{"windows_password":"x"}`), adminCookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("implantação em andamento: código %d, esperava 409", response.Code)
	}

	seedRemoteDeployment(t, db, "dep_retry_all_ok", "succeeded", []string{"det_ro1"})
	_, err := db.Exec(`UPDATE remote_deployment_targets SET status = 'succeeded' WHERE deployment_id = 'dep_retry_all_ok'`)
	if err != nil {
		t.Fatal(err)
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_retry_all_ok/retry", []byte(`{"windows_password":"x"}`), adminCookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("implantação sem alvos sem sucesso: código %d, esperava 409; body=%s", response.Code, response.Body.String())
	}
}

func TestRetryRemoteDeploymentCreatesClonedBatch(t *testing.T) {
	server, db := newTestServerWithUpdates(t)
	handler := server.Handler()
	adminCookie := createVerifiedAdminSession(t, handler)

	now := time.Now().UnixMilli()
	_, err := db.Exec(`INSERT INTO remote_deployments (
		id, label, server_url, allow_insecure_http, status, total_targets, succeeded_targets, failed_targets,
		enrollment_code_id, created_by, created_at, started_at, finished_at
	) VALUES ('dep_retry_source', 'Lote original', 'http://servidor-interno:8080', 1, 'partial', 4, 1, 3, NULL, NULL, ?, NULL, NULL)`, now)
	if err != nil {
		t.Fatalf("semear implantação fonte: %v", err)
	}
	seedRemoteDeploymentTargetStatus(t, db, "det_failed", "dep_retry_source", "failed", "windows", 1, 1)
	seedRemoteDeploymentTargetStatus(t, db, "det_interrupted", "dep_retry_source", "interrupted", "windows", 0, 0)
	seedRemoteDeploymentTargetStatus(t, db, "det_canceled", "dep_retry_source", "canceled", "windows", 0, 0)
	seedRemoteDeploymentTargetStatus(t, db, "det_succeeded", "dep_retry_source", "succeeded", "windows", 0, 0)

	// Sem senha Windows: a validação do lote clonado deve recusar.
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_retry_source/retry", []byte(`{}`), adminCookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("retentativa sem senha: código %d, esperava 400; body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_retry_source/retry", []byte(`{"windows_password":"senha-efemera"}`), adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("retentativa válida: código %d, esperava 201; body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)
	newID, _ := created["id"].(string)
	if newID == "" {
		t.Fatalf("resposta sem id do novo lote: %s", response.Body.String())
	}
	if created["total_targets"].(float64) != 3 {
		t.Fatalf("total de alvos clonados = %v, esperava 3 (succeeded nunca repete)", created["total_targets"])
	}

	// O novo lote deve clonar somente os três alvos sem sucesso, com os
	// parâmetros de conexão persistidos — incluindo TLS/insecure do alvo que
	// os utilizava — e o endereço do servidor original.
	var newLabel, newServerURL string
	var newInsecure int64
	if err := db.QueryRow(`SELECT label, server_url, allow_insecure_http FROM remote_deployments WHERE id = ?`, newID).Scan(&newLabel, &newServerURL, &newInsecure); err != nil {
		t.Fatalf("consultar novo lote: %v", err)
	}
	if newLabel != "Retentativa de Lote original" {
		t.Fatalf("rótulo do novo lote = %q", newLabel)
	}
	if newServerURL != "http://servidor-interno:8080" || newInsecure != 1 {
		t.Fatalf("endereço/insecure do novo lote divergem: %q/%d", newServerURL, newInsecure)
	}
	rows, err := db.Query(`SELECT host, os_type, port, username, auth_method, protocol, use_tls, insecure_skip_verify, status FROM remote_deployment_targets WHERE deployment_id = ?`, newID)
	if err != nil {
		t.Fatalf("listar alvos clonados: %v", err)
	}
	defer rows.Close()
	count := 0
	tlsCloned := 0
	for rows.Next() {
		var host, osType, username, authMethod, protocol, status string
		var port, useTLS, insecure int64
		if err := rows.Scan(&host, &osType, &port, &username, &authMethod, &protocol, &useTLS, &insecure, &status); err != nil {
			t.Fatalf("ler alvo clonado: %v", err)
		}
		count++
		if !strings.HasPrefix(host, "host-") || port != 5986 || username != "administrator" || protocol != "winrm" {
			t.Fatalf("parâmetros clonados divergem: %s/%d/%s/%s", host, port, username, protocol)
		}
		if useTLS == 1 && insecure == 1 {
			tlsCloned++
		}
	}
	if count != 3 {
		t.Fatalf("alvos clonados = %d, esperava 3", count)
	}
	if tlsCloned != 1 {
		t.Fatalf("alvos TLS clonados = %d, esperava exatamente 1", tlsCloned)
	}

	// O lote clonado executa de verdade: os alvos apontam para host
	// inalcançável e devem falhar rápido, convergindo para estado final.
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		status := remoteDeploymentStatus(t, db, newID)
		if status != "pending" && status != "running" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	finalStatus := remoteDeploymentStatus(t, db, newID)
	if finalStatus == "pending" || finalStatus == "running" {
		t.Fatalf("lote clonado não convergiu em 30s: status %s", finalStatus)
	}
}

func TestRetryRemoteDeploymentTargetFilter(t *testing.T) {
	server, db := newTestServerWithUpdates(t)
	handler := server.Handler()
	adminCookie := createVerifiedAdminSession(t, handler)

	now := time.Now().UnixMilli()
	_, err := db.Exec(`INSERT INTO remote_deployments (
		id, label, server_url, allow_insecure_http, status, total_targets, succeeded_targets, failed_targets,
		enrollment_code_id, created_by, created_at, started_at, finished_at
	) VALUES ('dep_retry_filter', NULL, 'http://srv:8080', 0, 'failed', 2, 0, 2, NULL, NULL, ?, NULL, NULL)`, now)
	if err != nil {
		t.Fatal(err)
	}
	seedRemoteDeploymentTargetStatus(t, db, "det_fa", "dep_retry_filter", "failed", "windows", 0, 0)
	seedRemoteDeploymentTargetStatus(t, db, "det_fb", "dep_retry_filter", "failed", "windows", 0, 0)

	body := []byte(`{"windows_password":"x", "target_ids":["det_fa"]}`)
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_retry_filter/retry", body, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("retentativa filtrada: código %d, esperava 201; body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)
	if created["total_targets"].(float64) != 1 {
		t.Fatalf("total de alvos com filtro = %v, esperava 1", created["total_targets"])
	}

	// Aguarda a convergência do lote clonado antes do encerramento do banco.
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		status := remoteDeploymentStatus(t, db, created["id"].(string))
		if status != "pending" && status != "running" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
}
