package httpapi

import (
	"net"
	"bytes"
	"crypto/ed25519"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/config"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/database"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	"github.com/anducore/anducore-dmc/packages/licensing"
)

func testLicenseKeys(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey := privateKey.Public().(ed25519.PublicKey)
	return base64.RawURLEncoding.EncodeToString(publicKey), privateKey
}

func newTestServer(t *testing.T) (*Server, *sql.DB) {
	t.Helper()
	server, db := newTestServerWithoutLicense(t)
	seedTestLicense(t, db, 100)
	return server, db
}

func newTestHandler(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	server, db := newTestServer(t)
	return server.Handler(), db
}

func newTestHandlerWithoutLicense(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	server, db := newTestServerWithoutLicense(t)
	return server.Handler(), db
}

func newTestServerWithoutLicense(t *testing.T) (*Server, *sql.DB) {
	t.Helper()
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("abrir banco em memória: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("aplicar migrações: %v", err)
	}
	cfg := config.Default()
	licensePublicKey, _ := testLicenseKeys(t)
	cfg.LicensePublicKey = licensePublicKey
	// Cada instância de teste recebe um porto UDP próprio para o gateway
	// WebRTC — o porto padrão fixo colidiria entre servidores de testes
	// concorrentes no mesmo processo.
	if probe, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0}); err == nil {
		cfg.WebRTCUDPPort = probe.LocalAddr().(*net.UDPAddr).Port
		_ = probe.Close()
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	server := NewServer(cfg, logger, db, storegen.New(db), "test-version")
	t.Cleanup(func() {
		if server.rtc != nil {
			server.rtc.close()
		}
	})
	return server, db
}

func seedTestLicense(t *testing.T, db *sql.DB, deviceLimit int64) {
	t.Helper()
	nowTime := time.Now()
	issuedAt := nowTime.Unix()
	expiresAt := nowTime.Add(7 * 24 * time.Hour).Unix()
	_, privateKey := testLicenseKeys(t)
	token, err := licensing.Sign(licensing.Claims{
		Issuer: "https://portal.test", Subject: "ins_test", Audience: licensing.Audience,
		IssuedAt: issuedAt, NotBefore: issuedAt, ExpiresAt: expiresAt, TokenID: "tok_seed_test",
		LicenseID: "lic_test", AccountID: "acc_test", InstallationID: "ins_test", Plan: "free",
		DeviceLimit: deviceLimit, LicenseVersion: 1,
	}, privateKey, "test-key")
	if err != nil {
		t.Fatalf("assinar licença de teste: %v", err)
	}
	now := nowTime.UnixMilli()
	_, err = db.Exec(`INSERT INTO license_state (
		id, installation_id, account_id, license_id, plan, device_limit, license_version,
		token, installation_credential, issued_at, expires_at, last_validated_at, last_renewal_at,
		last_error, created_at, updated_at
	) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?)`,
		"ins_test", "acc_test", "lic_test", "free", deviceLimit, int64(1), token, "test-credential",
		issuedAt*1000, expiresAt*1000, now, now, now, now)
	if err != nil {
		t.Fatalf("semear licença de teste: %v", err)
	}
}

func performJSONRequest(t *testing.T, handler http.Handler, method, path string, body []byte, cookie *http.Cookie, withCSRF bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if withCSRF {
		req.Header.Set("X-DMC-Requested-With", "XMLHttpRequest")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func decodeResponse(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatalf("decodificar resposta %q: %v", response.Body.String(), err)
	}
	return value
}

func sessionCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}
	t.Fatalf("cookie de sessão não encontrado")
	return nil
}

func trustedBrowserCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == trustedBrowserCookieName {
			return cookie
		}
	}
	t.Fatalf("cookie de navegador confiável não encontrado")
	return nil
}

func TestBootstrapLoginMFAAndProtectedEndpoints(t *testing.T) {
	handler, _ := newTestHandler(t)

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/health", nil, nil, false)
	if response.Code != http.StatusOK {
		t.Fatalf("health status=%d body=%s", response.Code, response.Body.String())
	}
	if got := decodeResponse(t, response)["version"]; got != "test-version" {
		t.Fatalf("versão do health inesperada: %#v", got)
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/bootstrap/status", nil, nil, false)
	if response.Code != http.StatusOK {
		t.Fatalf("bootstrap status=%d body=%s", response.Code, response.Body.String())
	}
	if got := decodeResponse(t, response)["needs_setup"]; got != true {
		t.Fatalf("needs_setup inesperado: %#v", got)
	}

	bootstrapBody := []byte(`{"username":"admin","email":"admin@example.com","display_name":"Administrador","password":"SenhaForte#2026!"}`)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/bootstrap/admin", bootstrapBody, nil, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("bootstrap sem CSRF status=%d", response.Code)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/bootstrap/admin", bootstrapBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("bootstrap status=%d body=%s", response.Code, response.Body.String())
	}

	loginBody := []byte(`{"username":"admin","password":"SenhaForte#2026!"}`)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", loginBody, nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", response.Code, response.Body.String())
	}
	cookie := sessionCookie(t, response)
	if got := decodeResponse(t, response)["mfa_setup_required"]; got != true {
		t.Fatalf("mfa_setup_required inesperado: %#v", got)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", loginBody, nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("segundo login status=%d body=%s", response.Code, response.Body.String())
	}
	secondCookie := sessionCookie(t, response)

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/users/me", nil, cookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("users/me sem MFA status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/mfa/setup/start", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("mfa start status=%d body=%s", response.Code, response.Body.String())
	}
	secret, ok := decodeResponse(t, response)["secret"].(string)
	if !ok || secret == "" {
		t.Fatalf("segredo TOTP ausente")
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/mfa/setup/start", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("mfa start repetido status=%d body=%s", response.Code, response.Body.String())
	}
	repeatedSecret, _ := decodeResponse(t, response)["secret"].(string)
	if repeatedSecret != secret {
		t.Fatal("configuração repetida de MFA gerou um segredo diferente")
	}

	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar código TOTP: %v", err)
	}

	verifyBody := []byte(`{"code":"` + code + `"}`)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/mfa/setup/verify", verifyBody, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("mfa verify status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/users/me", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("users/me com MFA status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/users/me/preferences", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("preferences padrão status=%d body=%s", response.Code, response.Body.String())
	}
	preferences, ok := decodeResponse(t, response)["preferences"].(map[string]any)
	if !ok || preferences["language"] != "pt-BR" || preferences["theme"] != "dark" {
		t.Fatalf("preferências padrão inesperadas: %#v", preferences)
	}

	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/users/me/preferences", []byte(`{"language":"en","theme":"system"}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar preferences status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/users/me/preferences", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("ler preferences salvas status=%d body=%s", response.Code, response.Body.String())
	}
	preferences, ok = decodeResponse(t, response)["preferences"].(map[string]any)
	if !ok || preferences["language"] != "en" || preferences["theme"] != "system" {
		t.Fatalf("preferências salvas inesperadas: %#v", preferences)
	}

	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/users/me/preferences", []byte(`{"language":"es","theme":"system"}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("preferences inválidas status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/server-settings", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("server-settings padrão status=%d body=%s", response.Code, response.Body.String())
	}
	settings, ok := decodeResponse(t, response)["settings"].(map[string]any)
	if !ok || settings["agent_auto_update"] != false {
		t.Fatalf("configurações padrão inesperadas: %#v", settings)
	}

	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/server-settings", []byte(`{"agent_auto_update":true}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar server-settings status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/server-settings", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("ler server-settings salvas status=%d body=%s", response.Code, response.Body.String())
	}
	settings, ok = decodeResponse(t, response)["settings"].(map[string]any)
	if !ok || settings["agent_auto_update"] != true {
		t.Fatalf("configurações salvas inesperadas: %#v", settings)
	}

	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/server-settings", []byte(`{"remote_access_consent_mode":"notify","remote_access_consent_timeout_seconds":30}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar política de consentimento status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/server-settings", []byte(`{"agent_auto_update":false}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("atualização parcial legada de server-settings status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/server-settings", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("ler server-settings após atualização parcial status=%d body=%s", response.Code, response.Body.String())
	}
	settings, ok = decodeResponse(t, response)["settings"].(map[string]any)
	if !ok || settings["agent_auto_update"] != false || settings["remote_access_consent_mode"] != "notify" || settings["remote_access_consent_timeout_seconds"] != float64(30) {
		t.Fatalf("atualização parcial não preservou a política de consentimento: %#v", settings)
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/users/me", nil, secondCookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("segunda sessão sem verificação MFA status=%d body=%s", response.Code, response.Body.String())
	}
	secondCode, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar segundo código TOTP: %v", err)
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/mfa/verify", []byte(`{"code":"`+secondCode+`"}`), secondCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("verificação MFA da segunda sessão status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/users/me", nil, secondCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("users/me na segunda sessão verificada status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("devices status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/audit-events", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("audit events status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestLoginRejectsInvalidPassword(t *testing.T) {
	handler, _ := newTestHandler(t)
	bootstrapBody := []byte(`{"username":"admin","email":"admin@example.com","display_name":"Administrador","password":"SenhaForte#2026!"}`)
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/bootstrap/admin", bootstrapBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("bootstrap status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"senha-incorreta"}`), nil, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("login inválido status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestTrustedBrowserSkipsMFAForThirtyDays(t *testing.T) {
	handler, db := newTestHandler(t)
	bootstrapBody := []byte(`{"username":"admin","email":"admin@example.com","display_name":"Administrador","password":"SenhaForte#2026!"}`)
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/bootstrap/admin", bootstrapBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("bootstrap status=%d body=%s", response.Code, response.Body.String())
	}

	loginBody := []byte(`{"username":"admin","password":"SenhaForte#2026!"}`)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", loginBody, nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("login inicial status=%d body=%s", response.Code, response.Body.String())
	}
	setupCookie := sessionCookie(t, response)

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/mfa/setup/start", nil, setupCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("mfa start status=%d body=%s", response.Code, response.Body.String())
	}
	secret, ok := decodeResponse(t, response)["secret"].(string)
	if !ok || secret == "" {
		t.Fatalf("segredo TOTP ausente")
	}
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar código TOTP: %v", err)
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/mfa/setup/verify", []byte(`{"code":"`+code+`"}`), setupCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("mfa setup verify status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"SenhaForte#2026!","trust_browser":true}`), nil, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("login com confiança sem MFA status=%d body=%s", response.Code, response.Body.String())
	}
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == trustedBrowserCookieName {
			t.Fatal("cookie de navegador confiável foi emitido sem validação de MFA")
		}
	}

	code, err = totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar código TOTP para login confiável: %v", err)
	}
	trustedLoginBody := []byte(`{"username":"admin","password":"SenhaForte#2026!","totp_code":"` + code + `","trust_browser":true}`)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", trustedLoginBody, nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("login com MFA e confiança status=%d body=%s", response.Code, response.Body.String())
	}
	trustedCookie := trustedBrowserCookie(t, response)
	if !trustedCookie.HttpOnly {
		t.Fatal("cookie de navegador confiável não é HttpOnly")
	}
	if trustedCookie.Expires.Before(time.Now().Add(29*24*time.Hour)) || trustedCookie.Expires.After(time.Now().Add(31*24*time.Hour)) {
		t.Fatalf("expiração do navegador confiável fora do prazo esperado: %s", trustedCookie.Expires)
	}

	var trustedCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM trusted_browsers").Scan(&trustedCount); err != nil {
		t.Fatalf("contar navegadores confiáveis: %v", err)
	}
	if trustedCount != 1 {
		t.Fatalf("quantidade de navegadores confiáveis=%d", trustedCount)
	}
	var storedTokenHash string
	if err := db.QueryRow("SELECT token_hash FROM trusted_browsers").Scan(&storedTokenHash); err != nil {
		t.Fatalf("consultar hash de navegador confiável: %v", err)
	}
	if storedTokenHash != auth.HashToken(trustedCookie.Value) {
		t.Fatal("token de navegador confiável não foi persistido como hash esperado")
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"senha-incorreta"}`), trustedCookie, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("login com senha incorreta em navegador confiável status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", loginBody, trustedCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("login em navegador confiável sem MFA status=%d body=%s", response.Code, response.Body.String())
	}
	if got := decodeResponse(t, response)["mfa_verified"]; got != true {
		t.Fatalf("mfa_verified em navegador confiável: %#v", got)
	}

	var passwordHash, totpSecret string
	if err := db.QueryRow("SELECT password_hash, totp_secret FROM users WHERE username = 'admin'").Scan(&passwordHash, &totpSecret); err != nil {
		t.Fatalf("consultar credenciais de teste: %v", err)
	}
	nowMillis := time.Now().UnixMilli()
	_, err = db.Exec(`INSERT INTO users (
		id, username, email, display_name, password_hash, role, totp_secret, totp_enabled,
		is_active, failed_login_attempts, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"usr_other", "other", "other@example.com", "Outro usuário", passwordHash, "admin", totpSecret, 1,
		1, 0, nowMillis, nowMillis)
	if err != nil {
		t.Fatalf("criar segundo usuário de teste: %v", err)
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"other","password":"SenhaForte#2026!"}`), trustedCookie, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("token confiável de outro usuário foi aceito: status=%d body=%s", response.Code, response.Body.String())
	}

	if _, err := db.Exec("UPDATE trusted_browsers SET expires_at = ?", time.Now().Add(-time.Minute).UnixMilli()); err != nil {
		t.Fatalf("expirar navegador confiável no banco: %v", err)
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", loginBody, trustedCookie, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("login com navegador confiável expirado status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestBootstrapRejectsSecondAdmin(t *testing.T) {
	handler, _ := newTestHandler(t)
	bootstrapBody := []byte(`{"username":"admin","email":"admin@example.com","display_name":"Administrador","password":"SenhaForte#2026!"}`)
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/bootstrap/admin", bootstrapBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("bootstrap status=%d body=%s", response.Code, response.Body.String())
	}

	secondBody := []byte(`{"username":"admin2","email":"admin2@example.com","display_name":"Segundo Administrador","password":"SenhaForte#2026!"}`)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/bootstrap/admin", secondBody, nil, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("segundo bootstrap status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/bootstrap/status", nil, nil, false)
	if got := decodeResponse(t, response)["needs_setup"]; got != false {
		t.Fatalf("needs_setup após bootstrap: %#v", got)
	}
}
