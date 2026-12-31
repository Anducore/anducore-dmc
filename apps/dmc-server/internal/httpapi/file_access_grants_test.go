package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
)

func createVerifiedCopiedUserSession(t *testing.T, handler http.Handler, db *sql.DB, username, role string) *http.Cookie {
	t.Helper()
	var passwordHash, totpSecret string
	if err := db.QueryRow("SELECT password_hash, totp_secret FROM users WHERE username = 'admin'").Scan(&passwordHash, &totpSecret); err != nil {
		t.Fatalf("consultar credenciais do administrador de teste: %v", err)
	}
	nowMillis := time.Now().UnixMilli()
	_, err := db.Exec(`INSERT INTO users (
		id, username, email, display_name, password_hash, role, totp_secret, totp_enabled,
		is_active, failed_login_attempts, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"usr_"+username, username, username+"@example.com", username, passwordHash, role, totpSecret, 1,
		1, 0, nowMillis, nowMillis)
	if err != nil {
		t.Fatalf("criar usuário %s de teste: %v", username, err)
	}
	code, err := totp.GenerateCode(totpSecret, time.Now())
	if err != nil {
		t.Fatalf("gerar código TOTP de teste: %v", err)
	}
	loginBody, _ := json.Marshal(map[string]any{"username": username, "password": "SenhaForte#2026!", "totp_code": code})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", loginBody, nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("login de %s status=%d body=%s", username, response.Code, response.Body.String())
	}
	return sessionCookie(t, response)
}

func TestDeviceFileAccessGrantCRUD(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)
	root := t.TempDir()

	invalidBody := []byte(`{"role":"viewer","access":"write","roots":[]}`)
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/file-access-grants", invalidBody, cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "invalid_file_access_grant" {
		t.Fatalf("grant inválido de viewer/write aceito: status=%d body=%s", response.Code, response.Body.String())
	}

	validBody, _ := json.Marshal(map[string]any{"role": "operator", "access": "read", "roots": []string{root}})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/file-access-grants", validBody, cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar grant status=%d body=%s", response.Code, response.Body.String())
	}
	grant := decodeResponse(t, response)["grant"].(map[string]any)
	grantID, _ := grant["id"].(string)
	if grantID == "" || grant["role"] != "operator" || grant["access"] != "read" {
		t.Fatalf("grant criado inesperado: %#v", grant)
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/file-access-grants", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("listar grants status=%d body=%s", response.Code, response.Body.String())
	}
	grants := decodeResponse(t, response)["grants"].([]any)
	if len(grants) != 1 {
		t.Fatalf("grants listados inesperados: %#v", grants)
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/file-access-grants/"+grantID, nil, cookie, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("remover grant status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/file-access-grants", nil, cookie, false)
	if len(decodeResponse(t, response)["grants"].([]any)) != 0 {
		t.Fatalf("grant permaneceu após remoção: %s", response.Body.String())
	}

	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_sem_grant_admin", "operator")
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/file-access-grants", nil, operatorCookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator listou grants administrativos status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/file-access-grants", validBody, operatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator criou grant administrativo status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDeviceFileAccessGrantEnforcement(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator", "operator")
	viewerCookie := createVerifiedCopiedUserSession(t, handler, db, "viewer", "viewer")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumFileOperationsAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumFileOperationsAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer cancel()
	defer func() {
		cancel()
		select {
		case <-done:
		default:
		}
	}()
	waitForDeviceOnline(t, handler, adminCookie, deviceID)

	root := t.TempDir()
	allowedDir := filepath.Join(root, "permitido")
	outsideDir := filepath.Join(root, "fora")
	if err := os.MkdirAll(allowedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}

	listURL := "/api/v1/devices/" + deviceID + "/files?path=" + url.QueryEscape(allowedDir)
	response := performJSONRequest(t, handler, http.MethodGet, listURL, nil, operatorCookie, false)
	if response.Code != http.StatusForbidden || decodeResponse(t, response)["error"].(map[string]any)["code"] != "file_access_forbidden" {
		t.Fatalf("operator sem grant não foi negado: status=%d body=%s", response.Code, response.Body.String())
	}

	grantBody, _ := json.Marshal(map[string]any{"role": "operator", "access": "read", "roots": []string{allowedDir}})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/file-access-grants", grantBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar grant de leitura status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, listURL, nil, operatorCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("operator com grant de leitura não listou: status=%d body=%s", response.Code, response.Body.String())
	}
	outsideURL := "/api/v1/devices/" + deviceID + "/files?path=" + url.QueryEscape(outsideDir)
	response = performJSONRequest(t, handler, http.MethodGet, outsideURL, nil, operatorCookie, false)
	if response.Code != http.StatusForbidden || decodeResponse(t, response)["error"].(map[string]any)["code"] != "file_access_forbidden" {
		t.Fatalf("operator acessou caminho fora da raiz concedida: status=%d body=%s", response.Code, response.Body.String())
	}

	mkdirBody, _ := json.Marshal(map[string]string{"operation": "mkdir", "path": filepath.Join(allowedDir, "nova-pasta")})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", mkdirBody, operatorCookie, true)
	if response.Code != http.StatusForbidden || decodeResponse(t, response)["error"].(map[string]any)["code"] != "file_access_forbidden" {
		t.Fatalf("operator gravou sem grant de escrita: status=%d body=%s", response.Code, response.Body.String())
	}
	writeGrantBody, _ := json.Marshal(map[string]any{"role": "operator", "access": "write", "roots": []string{allowedDir}})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/file-access-grants", writeGrantBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar grant de escrita status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", mkdirBody, operatorCookie, true)
	if response.Code != http.StatusOK || decodeResponse(t, response)["state"] != "ok" {
		t.Fatalf("operator com grant de escrita não criou pasta: status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, listURL, nil, viewerCookie, false)
	if response.Code != http.StatusForbidden || decodeResponse(t, response)["error"].(map[string]any)["code"] != "file_access_forbidden" {
		t.Fatalf("viewer sem grant próprio não foi negado: status=%d body=%s", response.Code, response.Body.String())
	}

	deniedSubdir := filepath.Join(allowedDir, "bloqueado-pela-politica")
	policyBody, _ := json.Marshal(map[string]any{
		"read":  map[string]any{"mode": "unrestricted", "roots": []string{}},
		"write": map[string]any{"mode": "denylist", "roots": []string{deniedSubdir}},
	})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/file-policy", policyBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar política complementar status=%d body=%s", response.Code, response.Body.String())
	}
	blockedMkdirBody, _ := json.Marshal(map[string]string{"operation": "mkdir", "path": filepath.Join(deniedSubdir, "nova-pasta")})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", blockedMkdirBody, operatorCookie, true)
	if response.Code != http.StatusForbidden || decodeResponse(t, response)["error"].(map[string]any)["code"] != "file_policy_denied" {
		t.Fatalf("política do dispositivo não prevaleceu após grant RBAC: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFileTransferHistoryOwnership(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator", "operator")
	var adminID string
	if err := db.QueryRow("SELECT id FROM users WHERE username = 'admin'").Scan(&adminID); err != nil {
		t.Fatalf("consultar id do administrador: %v", err)
	}
	now := time.Now().UnixMilli()
	for _, row := range []struct{ id, creator string }{{"xfer-operator", "usr_operator"}, {"xfer-admin", adminID}} {
		_, err := db.Exec(`INSERT INTO file_transfers (
			id, source_device_id, target_device_id, source_path, target_path, overwrite_existing,
			state, stage, created_by, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			row.id, "dev-a", "dev-b", "/a", "/b", 0, "completed", "finished", row.creator, now, now)
		if err != nil {
			t.Fatalf("inserir transferência de teste: %v", err)
		}
	}

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers?limit=10", nil, operatorCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("listar transferências como operator status=%d body=%s", response.Code, response.Body.String())
	}
	transfers := decodeResponse(t, response)["transfers"].([]any)
	if len(transfers) != 1 || transfers[0].(map[string]any)["id"] != "xfer-operator" {
		t.Fatalf("operator não viu somente o próprio histórico: %#v", transfers)
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers/xfer-admin", nil, operatorCookie, false)
	if response.Code != http.StatusForbidden || decodeResponse(t, response)["error"].(map[string]any)["code"] != "file_job_forbidden" {
		t.Fatalf("operator acessou transferência de outro usuário: status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers/xfer-admin", nil, adminCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("admin não acessou transferência de outro usuário: status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-transfers?limit=10", nil, adminCookie, false)
	if len(decodeResponse(t, response)["transfers"].([]any)) != 2 {
		t.Fatalf("admin não viu o histórico completo: %s", response.Body.String())
	}
}
