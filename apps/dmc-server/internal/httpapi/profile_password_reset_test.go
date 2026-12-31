package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/anducore/anducore-dmc/packages/updatemeta"
)

type capturedEmail struct {
	to      string
	subject string
	body    string
}

type captureEmailSender struct {
	messages []capturedEmail
}

func (s *captureEmailSender) Send(_ context.Context, to, subject, textBody string) error {
	s.messages = append(s.messages, capturedEmail{to: to, subject: subject, body: textBody})
	return nil
}

func (s *captureEmailSender) Available() bool { return true }

func currentTOTPCode(t *testing.T, secret string) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar código TOTP: %v", err)
	}
	return code
}

func TestProfileAndPasswordChange(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/users/me/profile", []byte(`{"display_name":"Administrador Principal","email":"admin-principal@example.com"}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("atualizar perfil status=%d body=%s", response.Code, response.Body.String())
	}
	user := decodeResponse(t, response)["user"].(map[string]any)
	if user["display_name"] != "Administrador Principal" || user["email"] != "admin-principal@example.com" {
		t.Fatalf("perfil retornado inesperado: %#v", user)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/users/me/password", []byte(`{"current_password":"incorreta","new_password":"NovaSenhaForte#2026!"}`), cookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("senha atual incorreta status=%d body=%s", response.Code, response.Body.String())
	}

	var totpSecret string
	if err := db.QueryRow("SELECT totp_secret FROM users WHERE username = 'admin'").Scan(&totpSecret); err != nil {
		t.Fatal(err)
	}
	secondLoginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "SenhaForte#2026!", "totp_code": currentTOTPCode(t, totpSecret)})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", secondLoginBody, nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("segundo login antes da troca status=%d body=%s", response.Code, response.Body.String())
	}
	secondCookie := sessionCookie(t, response)

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/users/me/password", []byte(`{"current_password":"SenhaForte#2026!","new_password":"NovaSenhaForte#2026!"}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("alterar senha status=%d body=%s", response.Code, response.Body.String())
	}

	var sessionCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&sessionCount); err != nil {
		t.Fatal(err)
	}
	if sessionCount != 1 {
		t.Fatalf("sessões restantes após alteração=%d, esperado apenas a atual", sessionCount)
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/users/me", nil, secondCookie, false)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("sessão antiga não revogada status=%d", response.Code)
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"SenhaForte#2026!"}`), nil, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("senha antiga ainda aceita status=%d", response.Code)
	}
	newLoginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "NovaSenhaForte#2026!", "totp_code": currentTOTPCode(t, totpSecret)})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", newLoginBody, nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("nova senha não autenticou status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/users/me/profile", []byte(`{"display_name":"Administrador Principal","email":""}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("esvaziar e-mail do perfil status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPasswordResetLifecycle(t *testing.T) {
	server, db := newTestServer(t)
	sender := &captureEmailSender{}
	server.emailSender = sender
	handler := server.Handler()

	bootstrapBody := []byte(`{"username":"admin","email":"admin@example.com","display_name":"Administrador","password":"SenhaForte#2026!"}`)
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/bootstrap/admin", bootstrapBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("bootstrap status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/auth/password-reset/status", nil, nil, false)
	if response.Code != http.StatusOK || decodeResponse(t, response)["email_available"] != true {
		t.Fatalf("status de recuperação inesperado: %d %s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"SenhaForte#2026!"}`), nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("login antes da recuperação status=%d", response.Code)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/password-reset/request", []byte(`{"email":"ADMIN@example.com"}`), nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("solicitar recuperação status=%d body=%s", response.Code, response.Body.String())
	}
	if len(sender.messages) != 1 {
		t.Fatalf("e-mails capturados=%d", len(sender.messages))
	}
	message := sender.messages[0]
	if message.to != "admin@example.com" || !strings.Contains(message.body, "#/recuperar-senha?token=") {
		t.Fatalf("mensagem de recuperação inesperada: %#v", message)
	}
	match := regexp.MustCompile(`#/recuperar-senha\?token=([^\s]+)`).FindStringSubmatch(message.body)
	if len(match) != 2 {
		t.Fatal("token não encontrado no e-mail")
	}
	token, err := url.QueryUnescape(match[1])
	if err != nil {
		t.Fatal(err)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/password-reset/confirm", []byte(`{"token":"token-incorreto","new_password":"SenhaRecuperada#2026!"}`), nil, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("token incorreto status=%d", response.Code)
	}

	confirmBody, _ := json.Marshal(map[string]string{"token": token, "new_password": "SenhaRecuperada#2026!"})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/password-reset/confirm", confirmBody, nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("confirmar recuperação status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/password-reset/confirm", confirmBody, nil, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("token reutilizado status=%d", response.Code)
	}

	var sessionCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&sessionCount); err != nil {
		t.Fatal(err)
	}
	if sessionCount != 0 {
		t.Fatalf("sessões não invalidadas na recuperação: %d", sessionCount)
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"SenhaForte#2026!"}`), nil, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("senha antiga ainda aceita após recuperação status=%d", response.Code)
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"SenhaRecuperada#2026!"}`), nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("senha recuperada não autenticou status=%d", response.Code)
	}

	unknownBefore := len(sender.messages)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/password-reset/request", []byte(`{"email":"desconhecido@example.com"}`), nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("e-mail desconhecido deveria ter resposta genérica status=%d", response.Code)
	}
	if len(sender.messages) != unknownBefore {
		t.Fatal("e-mail foi enviado para conta desconhecida")
	}
}

func TestPasswordResetUnavailableWithoutEmailConfiguration(t *testing.T) {
	handler, _ := newTestHandler(t)
	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/auth/password-reset/status", nil, nil, false)
	if response.Code != http.StatusOK || decodeResponse(t, response)["email_available"] != false {
		t.Fatalf("status sem SMTP inesperado: %d %s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/password-reset/request", []byte(`{"email":"admin@example.com"}`), nil, true)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("recuperação sem SMTP status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestEnrollmentCodeRevealRequiresStepUp(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"revelável","expires_in_minutes":60}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar código status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)
	codeID := created["id"].(string)
	originalCode := created["code"].(string)

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/enrollment-codes", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("listar códigos status=%d", response.Code)
	}
	codes := decodeResponse(t, response)["enrollment_codes"].([]any)
	first := codes[0].(map[string]any)
	if first["revealable"] != true {
		t.Fatalf("código novo não está marcado como revelável: %#v", first)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes/"+codeID+"/reveal", []byte(`{"current_password":"incorreta"}`), cookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("step-up com senha incorreta status=%d", response.Code)
	}
	var secret string
	if err := db.QueryRow("SELECT totp_secret FROM users WHERE username = 'admin'").Scan(&secret); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"current_password": "SenhaForte#2026!", "totp_code": currentTOTPCode(t, secret)})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes/"+codeID+"/reveal", body, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("exibir código status=%d body=%s", response.Code, response.Body.String())
	}
	if decodeResponse(t, response)["code"] != originalCode {
		t.Fatal("código revelado diverge do código criado")
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/enrollment-codes/"+codeID, nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("revogar código status=%d", response.Code)
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes/"+codeID+"/reveal", body, cookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("exibir código revogado status=%d body=%s", response.Code, response.Body.String())
	}
}

func writeWindowsAgentTestManifest(t *testing.T, updateRoot, version string, payload []byte) updatemeta.Manifest {
	t.Helper()
	packageDir := filepath.Join(updateRoot, "windows", "x64")
	if err := os.MkdirAll(packageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageDir, "agent.msi"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	manifest := updatemeta.Manifest{
		Schema: updatemeta.Schema, OSType: "windows", Arch: "x64", Version: version,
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
	return manifest
}

func TestWindowsInstallerCMDGeneration(t *testing.T) {
	server, db := newTestServer(t)
	updateRoot := t.TempDir()
	manifest := writeWindowsAgentTestManifest(t, updateRoot, "9.9.9", []byte("msi-de-teste"))
	server.cfg.UpdateRoot = updateRoot
	handler := server.Handler()
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/agent-downloads/windows-installer-cmd", []byte(`{"server_url":"http://"}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("URL inválida do CMD status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/agent-downloads/windows-installer-cmd", []byte(`{"server_url":"https://dmc.example.test/?x=1"}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("URL do CMD com query status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/agent-downloads/windows-installer-cmd", []byte(`{"server_url":"https://dmc.example.test:8443","expires_in_minutes":60,"max_uses":3}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("gerar CMD status=%d body=%s", response.Code, response.Body.String())
	}
	content := response.Body.String()
	for _, expected := range []string{"DMC_ENROLLMENT_CODE=", manifest.SHA256, "9.9.9", "api/v1/agent-updates/windows/x64/download", "ALLOWINSECUREHTTP"} {
		if !strings.Contains(content, expected) {
			t.Fatalf("CMD não contém %q:\n%s", expected, content)
		}
	}
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("resposta do CMD não está marcada como no-store")
	}
	if !strings.Contains(content, "SERVERURL=") || !strings.Contains(content, "ENROLLMENTCODE=") {
		t.Fatal("CMD não invoca msiexec com propriedades de autorregistro")
	}
	if !strings.Contains(content, "$quote = [char]34") || !strings.Contains(content, "$quotedMsi") {
		t.Fatal("CMD não protege caminhos do msiexec com aspas compatíveis com CMD")
	}
	for _, line := range strings.Split(content, "\r\n") {
		if strings.HasPrefix(line, "powershell ") && strings.Count(line, `"`) != 2 {
			t.Fatalf("linha PowerShell do CMD possui aspas internas incompatíveis com batch: %q", line)
		}
	}
	var codeCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM enrollment_codes WHERE max_uses = 3 AND code_ciphertext IS NOT NULL").Scan(&codeCount); err != nil {
		t.Fatal(err)
	}
	if codeCount != 1 {
		t.Fatalf("código cifrado do CMD não persistido corretamente: %d", codeCount)
	}
	var auditCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM audit_events WHERE action = 'agent_installer.windows_cmd_generated'").Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("auditoria da geração de CMD ausente: %d", auditCount)
	}
	if response.Header().Get("X-Enrollment-Code-Id") == "" {
		t.Fatal("identificador interno do código ausente no cabeçalho controlado")
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/agent-downloads/windows/x64", nil, nil, false)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("download autenticado sem sessão status=%d", response.Code)
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/agent-downloads/windows/x64", nil, cookie, false)
	if response.Code != http.StatusOK || response.Body.String() != "msi-de-teste" {
		t.Fatalf("download autenticado status=%d body=%q", response.Code, response.Body.String())
	}
	var downloadAuditCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM audit_events WHERE action = 'agent_installer.package_downloaded'").Scan(&downloadAuditCount); err != nil {
		t.Fatal(err)
	}
	if downloadAuditCount != 1 {
		t.Fatalf("auditoria do download autenticado ausente: %d", downloadAuditCount)
	}
}
