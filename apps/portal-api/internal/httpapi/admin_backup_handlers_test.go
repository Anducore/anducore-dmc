package httpapi

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/config"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

func newBackupTestHandler(t *testing.T, backupDir string) (http.Handler, *store.Memory) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave de teste: %v", err)
	}
	cfg := config.Default()
	cfg.Environment = "test"
	cfg.BackupStatusDir = backupDir
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	memoryStore := store.NewMemory()
	server := NewServer(cfg, logger, memoryStore, privateKey, publicKey, "test-version", &captureEmailSender{})
	return server.Handler(), memoryStore
}

func backupAdminCookie(t *testing.T, handler http.Handler, memoryStore *store.Memory) (*http.Cookie, string) {
	t.Helper()
	createInternalUserForTest(t, memoryStore, "backup@anducore.com", "operator")
	return loginInternalUserWithMFA(t, handler, "backup@anducore.com")
}

func backupRunBody(t *testing.T, secret string) []byte {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar TOTP de step-up: %v", err)
	}
	body, err := json.Marshal(map[string]any{"reason": "janela de manutenção", "totp_code": code})
	if err != nil {
		t.Fatalf("serializar corpo: %v", err)
	}
	return body
}

func TestAdminBackupStatusUnconfigured(t *testing.T) {
	handler, memoryStore := newBackupTestHandler(t, "")
	cookie, _ := backupAdminCookie(t, handler, memoryStore)
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/backup/status", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("esperava 200, obtive %d: %s", response.Code, response.Body.String())
	}
	body := portalDecode(t, response)
	if configured, _ := body["configured"].(bool); configured {
		t.Fatalf("esperava configured=false: %v", body)
	}
}

func TestAdminBackupRunAndStatus(t *testing.T) {
	backupDir := t.TempDir()
	handler, memoryStore := newBackupTestHandler(t, backupDir)
	cookie, secret := backupAdminCookie(t, handler, memoryStore)

	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/backup/run", backupRunBody(t, secret), cookie, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("esperava 202, obtive %d: %s", response.Code, response.Body.String())
	}
	triggerPath := filepath.Join(backupDir, backupTriggerFile)
	data, err := os.ReadFile(triggerPath)
	if err != nil {
		t.Fatalf("gatilho não foi gravado: %v", err)
	}
	var trigger map[string]any
	if err := json.Unmarshal(data, &trigger); err != nil {
		t.Fatalf("gatilho inválido: %v", err)
	}
	if trigger["requested_by"] != "backup@anducore.com" || trigger["kind"] != "manual_full" {
		t.Fatalf("gatilho sem metadados esperados: %v", trigger)
	}

	// Status deve reportar execução pendente.
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/backup/status", nil, cookie, nil)
	body := portalDecode(t, response)
	if pending, _ := body["manual_pending"].(bool); !pending {
		t.Fatalf("esperava manual_pending=true: %v", body)
	}

	// Segundo pedido com gatilho pendente ⇒ 409.
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/backup/run", backupRunBody(t, secret), cookie, nil)
	if response.Code != http.StatusConflict {
		t.Fatalf("esperava 409 com gatilho pendente, obtive %d", response.Code)
	}

	// Simula o serviço consumindo o gatilho e gravando o status final.
	_ = os.Remove(triggerPath)
	status := `{"timestamp":"2026-12-23T01:02:03Z","result":"success","file":"hourly/portal-x.pgdump.age","bytes":1234,"daily_copy":1,"trigger":"manual","requested_by":"backup@anducore.com","error":"-"}`
	if err := os.WriteFile(filepath.Join(backupDir, backupStatusFile), []byte(status), 0o640); err != nil {
		t.Fatalf("gravar status simulado: %v", err)
	}
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/backup/status", nil, cookie, nil)
	body = portalDecode(t, response)
	last, _ := body["last_backup"].(map[string]any)
	if last == nil || last["result"] != "success" || last["trigger"] != "manual" || last["requested_by"] != "backup@anducore.com" {
		t.Fatalf("status final incorreto: %v", body)
	}
	if pending, _ := body["manual_pending"].(bool); pending {
		t.Fatalf("manual_pending deveria voltar a false: %v", body)
	}
}

func TestAdminBackupRunUnconfigured(t *testing.T) {
	handler, memoryStore := newBackupTestHandler(t, "")
	cookie, secret := backupAdminCookie(t, handler, memoryStore)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/backup/run", backupRunBody(t, secret), cookie, nil)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503 sem configuração, obtive %d: %s", response.Code, response.Body.String())
	}
}

func TestAdminBackupRunStepUpRequired(t *testing.T) {
	backupDir := t.TempDir()
	handler, memoryStore := newBackupTestHandler(t, backupDir)
	cookie, _ := backupAdminCookie(t, handler, memoryStore)

	// Sem corpo ⇒ motivo ausente rejeita antes de criar o gatilho.
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/backup/run", nil, cookie, nil)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 sem motivo, obtive %d", response.Code)
	}
	// TOTP inválido ⇒ 401.
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/backup/run", []byte(`{"reason":"teste","totp_code":"000000"}`), cookie, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 com TOTP inválido, obtive %d", response.Code)
	}
	if entries, _ := os.ReadDir(backupDir); len(entries) != 0 {
		t.Fatal("nenhum gatilho deveria existir após rejeições")
	}
	// Papel viewer ⇒ 403.
	createInternalUserForTest(t, memoryStore, "backup-viewer@anducore.com", "viewer")
	viewerCookie, viewerSecret := loginInternalUserWithMFA(t, handler, "backup-viewer@anducore.com")
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/backup/run", backupRunBody(t, viewerSecret), viewerCookie, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para viewer, obtive %d", response.Code)
	}
}

func TestAdminBackupRequiresInternalSession(t *testing.T) {
	backupDir := t.TempDir()
	handler, _ := newBackupTestHandler(t, backupDir)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/backup/run", nil, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem sessão, obtive %d", response.Code)
	}
	if entries, _ := os.ReadDir(backupDir); len(entries) != 0 {
		t.Fatalf("nenhum gatilho deveria existir sem autenticação: %v", entries)
	}
}

func TestAdminBackupRunAudited(t *testing.T) {
	backupDir := t.TempDir()
	handler, memoryStore := newBackupTestHandler(t, backupDir)
	cookie, secret := backupAdminCookie(t, handler, memoryStore)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/backup/run", backupRunBody(t, secret), cookie, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("esperava 202, obtive %d", response.Code)
	}
	events, err := memoryStore.ListAuditEvents(t.Context(), store.AuditEventFilter{Limit: 50})
	if err != nil {
		t.Fatalf("listar auditoria: %v", err)
	}
	found := false
	for _, event := range events {
		if strings.Contains(event.Action, "backup") {
			found = true
		}
	}
	if !found {
		t.Fatal("pedido de backup manual não foi auditado")
	}
}
