package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/config"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/database"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

func newTestHandler(t *testing.T) (http.Handler, *sql.DB) {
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
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	server := NewServer(cfg, logger, db, storegen.New(db), "test-version")
	return server.Handler(), db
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
