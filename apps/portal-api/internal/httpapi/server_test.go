package httpapi

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/config"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
	"github.com/anducore/anducore-dmc/packages/licensing"
)

type capturedEmail struct {
	To      string
	Subject string
	Body    string
}

type captureEmailSender struct {
	messages []capturedEmail
}

func (s *captureEmailSender) Send(_ context.Context, to, subject, body string) error {
	s.messages = append(s.messages, capturedEmail{To: to, Subject: subject, Body: body})
	return nil
}

func newPortalTestHandlerWithStore(t *testing.T) (http.Handler, ed25519.PublicKey, *captureEmailSender, *store.Memory) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave de teste: %v", err)
	}
	cfg := config.Default()
	cfg.Environment = "test"
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	sender := &captureEmailSender{}
	memoryStore := store.NewMemory()
	server := NewServer(cfg, logger, memoryStore, privateKey, publicKey, "test-version", sender)
	return server.Handler(), publicKey, sender, memoryStore
}

func newPortalTestHandler(t *testing.T) (http.Handler, ed25519.PublicKey, *captureEmailSender) {
	t.Helper()
	handler, publicKey, sender, _ := newPortalTestHandlerWithStore(t)
	return handler, publicKey, sender
}

func portalJSONRequest(t *testing.T, handler http.Handler, method, path string, body []byte, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-DMC-Requested-With", "XMLHttpRequest")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func portalDecode(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatalf("decodificar resposta %q: %v", response.Body.String(), err)
	}
	return value
}

func portalSessionCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}
	t.Fatal("cookie de sessão do portal não encontrado")
	return nil
}

func latestEmailToken(t *testing.T, sender *captureEmailSender) string {
	t.Helper()
	if len(sender.messages) == 0 {
		t.Fatal("nenhum e-mail capturado")
	}
	body := sender.messages[len(sender.messages)-1].Body
	marker := "token="
	index := strings.Index(body, marker)
	if index < 0 {
		t.Fatalf("token ausente no e-mail capturado: %q", body)
	}
	fields := strings.Fields(body[index+len(marker):])
	if len(fields) == 0 {
		t.Fatal("token vazio no e-mail capturado")
	}
	return fields[0]
}

func createVerifiedAccount(t *testing.T, handler http.Handler, sender *captureEmailSender) *http.Cookie {
	t.Helper()
	cookie, _ := createVerifiedAccountWithSecret(t, handler, sender)
	return cookie
}

func createVerifiedAccountWithSecret(t *testing.T, handler http.Handler, sender *captureEmailSender) (*http.Cookie, string) {
	t.Helper()
	signup := []byte(`{"email":"cliente@example.com","display_name":"Cliente","password":"SenhaForte#2026!"}`)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/signup", signup, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("signup status=%d body=%s", response.Code, response.Body.String())
	}
	token := latestEmailToken(t, sender)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/email-verifications/confirm", []byte(`{"token":"`+token+`"}`), nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("confirmar e-mail status=%d body=%s", response.Code, response.Body.String())
	}
	login := []byte(`{"email":"CLIENTE@example.com","password":"SenhaForte#2026!"}`)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", login, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", response.Code, response.Body.String())
	}
	cookie := portalSessionCookie(t, response)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/mfa/setup/start", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("mfa start status=%d body=%s", response.Code, response.Body.String())
	}
	secret, _ := portalDecode(t, response)["secret"].(string)
	if secret == "" {
		t.Fatal("segredo TOTP ausente")
	}
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar código TOTP: %v", err)
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/mfa/setup/verify", []byte(`{"code":"`+code+`"}`), cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("mfa verify status=%d body=%s", response.Code, response.Body.String())
	}
	return cookie, secret
}

func createPortalActivationCode(t *testing.T, handler http.Handler, cookie *http.Cookie) string {
	t.Helper()
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/activation-codes", []byte(`{"label":"teste","expires_in_minutes":60}`), cookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar código status=%d body=%s", response.Code, response.Body.String())
	}
	code, _ := portalDecode(t, response)["code"].(string)
	if code == "" {
		t.Fatal("código de ativação ausente")
	}
	return code
}

func installationKey(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave da instalação: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(publicKey), privateKey
}

func activationRequestBody(t *testing.T, activationCode, name string) []byte {
	t.Helper()
	encodedPublicKey, privateKey := installationKey(t)
	return activationRequestBodyForKey(t, activationCode, name, encodedPublicKey, privateKey)
}

func activationRequestBodyForKey(t *testing.T, activationCode, name, encodedPublicKey string, privateKey ed25519.PrivateKey) []byte {
	t.Helper()
	publicKey, err := base64.RawURLEncoding.DecodeString(encodedPublicKey)
	if err != nil {
		t.Fatalf("decodificar chave pública: %v", err)
	}
	fingerprintBytes := sha256.Sum256(publicKey)
	fingerprint := hex.EncodeToString(fingerprintBytes[:])
	proof := ed25519.Sign(privateKey, licensing.InstallationActivationMessage(fingerprint, activationCode))
	payload := map[string]any{
		"activation_code": activationCode,
		"name":            name,
		"public_url":      "http://127.0.0.1:8080",
		"server_version":  "0.1.18",
		"public_key":      encodedPublicKey,
		"identity_proof":  base64.RawURLEncoding.EncodeToString(proof),
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("serializar ativação: %v", err)
	}
	return encoded
}

func TestPortalActivationAndRenewalFlow(t *testing.T) {
	handler, portalPublicKey, sender := newPortalTestHandler(t)
	cookie := createVerifiedAccount(t, handler, sender)
	activationCode := createPortalActivationCode(t, handler, cookie)

	body := activationRequestBody(t, activationCode, "Servidor Teste")
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", body, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("ativar instalação status=%d body=%s", response.Code, response.Body.String())
	}
	activation := portalDecode(t, response)
	tokenValue, _ := activation["license_token"].(string)
	credential, _ := activation["installation_credential"].(string)
	if tokenValue == "" || credential == "" {
		t.Fatalf("token ou credencial ausente: %#v", activation)
	}
	claims, err := licensing.Verify(tokenValue, portalPublicKey, time.Now(), licensing.Audience)
	if err != nil {
		t.Fatalf("verificar token emitido: %v", err)
	}
	if claims.Plan != "free" || claims.DeviceLimit != 5 || claims.LicenseVersion != 1 {
		t.Fatalf("claims iniciais inesperadas: %#v", claims)
	}

	renewBody := []byte(`{"server_version":"0.1.18"}`)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", renewBody, nil, map[string]string{"Authorization": "Bearer " + credential})
	if response.Code != http.StatusOK {
		t.Fatalf("renovar licença status=%d body=%s", response.Code, response.Body.String())
	}
	renewal := portalDecode(t, response)
	renewedToken, _ := renewal["license_token"].(string)
	renewedClaims, err := licensing.Verify(renewedToken, portalPublicKey, time.Now(), licensing.Audience)
	if err != nil {
		t.Fatalf("verificar token renovado: %v", err)
	}
	if renewedClaims.LicenseVersion != 2 || !licensing.IsNewerLicense(renewedClaims, claims) {
		t.Fatalf("renovação sem incremento anti-rollback: %#v", renewedClaims)
	}
	if _, ok := renewal["installation_credential"]; ok {
		t.Fatal("renovação não deve reemitir credencial de instalação")
	}
}

func TestPortalActivationRetryReissuesCredential(t *testing.T) {
	handler, portalPublicKey, sender := newPortalTestHandler(t)
	cookie := createVerifiedAccount(t, handler, sender)
	activationCode := createPortalActivationCode(t, handler, cookie)
	encodedPublicKey, privateKey := installationKey(t)
	body := activationRequestBodyForKey(t, activationCode, "Servidor Teste", encodedPublicKey, privateKey)

	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", body, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("ativação inicial status=%d body=%s", response.Code, response.Body.String())
	}
	first := portalDecode(t, response)
	firstCredential, _ := first["installation_credential"].(string)
	if firstCredential == "" {
		t.Fatal("primeira credencial ausente")
	}

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", body, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("repetição da ativação status=%d body=%s", response.Code, response.Body.String())
	}
	retry := portalDecode(t, response)
	retryCredential, _ := retry["installation_credential"].(string)
	retryToken, _ := retry["license_token"].(string)
	if retryCredential == "" || retryCredential == firstCredential || retryToken == "" {
		t.Fatalf("reativação não reemitiu credencial/token: %#v", retry)
	}
	claims, err := licensing.Verify(retryToken, portalPublicKey, time.Now(), licensing.Audience)
	if err != nil {
		t.Fatalf("verificar token de reativação: %v", err)
	}
	if claims.LicenseVersion != 2 {
		t.Fatalf("versão da licença de reativação=%d", claims.LicenseVersion)
	}

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", []byte(`{"server_version":"0.1.19"}`), nil, map[string]string{"Authorization": "Bearer " + firstCredential})
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("credencial anterior deveria ser inválida, status=%d body=%s", response.Code, response.Body.String())
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", []byte(`{"server_version":"0.1.19"}`), nil, map[string]string{"Authorization": "Bearer " + retryCredential})
	if response.Code != http.StatusOK {
		t.Fatalf("renovação com credencial reemitida status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPortalListInstallationsIncludesLatestLicense(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	cookie := createVerifiedAccount(t, handler, sender)
	activationCode := createPortalActivationCode(t, handler, cookie)
	body := activationRequestBody(t, activationCode, "Servidor Teste")
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", body, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("ativar instalação status=%d body=%s", response.Code, response.Body.String())
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/installations", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("listar instalações status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	installations, ok := decoded["installations"].([]any)
	if !ok || len(installations) != 1 {
		t.Fatalf("listagem de instalações inesperada: %#v", decoded)
	}
	installation, ok := installations[0].(map[string]any)
	if !ok {
		t.Fatalf("item de instalação inválido: %#v", installations[0])
	}
	if installation["name"] != "Servidor Teste" || installation["plan"] != "free" || installation["device_limit"] != float64(5) {
		t.Fatalf("dados da instalação inesperados: %#v", installation)
	}
	licenseInfo, ok := installation["latest_license"].(map[string]any)
	if !ok || licenseInfo["license_version"] != float64(1) || licenseInfo["status"] != "active" {
		t.Fatalf("licença mais recente inesperada: %#v", installation)
	}
	if _, exists := installation["credential_hash"]; exists {
		t.Fatal("listagem não deve expor hash da credencial")
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/installations", nil, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("listagem sem sessão status=%d", response.Code)
	}
}

func TestPortalActivatesCommercialInstallationWithoutFreeFranchiseAndRejectsInvalidActivation(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	cookie := createVerifiedAccount(t, handler, sender)

	firstCode := createPortalActivationCode(t, handler, cookie)
	firstBody := activationRequestBody(t, firstCode, "Servidor 1")
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", firstBody, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("primeira ativação status=%d body=%s", response.Code, response.Body.String())
	}

	secondCode := createPortalActivationCode(t, handler, cookie)
	secondBody := activationRequestBody(t, secondCode, "Servidor 2")
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", secondBody, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("segunda ativação comercial status=%d body=%s", response.Code, response.Body.String())
	}
	second := portalDecode(t, response)
	licenseInfo, ok := second["license"].(map[string]any)
	if !ok || licenseInfo["plan"] != "commercial" || licenseInfo["device_limit"] != float64(0) {
		t.Fatalf("licença da segunda instalação inesperada: %#v", second)
	}

	invalidBody := activationRequestBody(t, "invalido", "Servidor")
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", invalidBody, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("ativação inválida status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPortalActivationCodesRequireMFA(t *testing.T) {
	handler, _, _ := newPortalTestHandler(t)
	signup := []byte(`{"email":"cliente@example.com","display_name":"Cliente","password":"SenhaForte#2026!"}`)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/signup", signup, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("signup status=%d body=%s", response.Code, response.Body.String())
	}
	login := []byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!"}`)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", login, nil, nil)
	cookie := portalSessionCookie(t, response)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/activation-codes", []byte(`{"label":"teste"}`), cookie, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("criação sem MFA status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPortalPasswordResetInvalidatesSessions(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	signup := []byte(`{"email":"reset@example.com","display_name":"Reset","password":"SenhaForte#2026!"}`)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/signup", signup, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("signup status=%d body=%s", response.Code, response.Body.String())
	}
	login := []byte(`{"email":"reset@example.com","password":"SenhaForte#2026!"}`)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", login, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login inicial status=%d body=%s", response.Code, response.Body.String())
	}
	cookie := portalSessionCookie(t, response)

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/password-resets", []byte(`{"email":"reset@example.com"}`), nil, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("solicitar reset status=%d body=%s", response.Code, response.Body.String())
	}
	token := latestEmailToken(t, sender)
	confirm := []byte(`{"token":"` + token + `","password":"NovaSenhaForte#2027!"}`)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/password-resets/confirm", confirm, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("confirmar reset status=%d body=%s", response.Code, response.Body.String())
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/auth/session", nil, cookie, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("sessão antiga após reset status=%d", response.Code)
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", login, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("senha antiga após reset status=%d", response.Code)
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", []byte(`{"email":"reset@example.com","password":"NovaSenhaForte#2027!"}`), nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login com nova senha status=%d body=%s", response.Code, response.Body.String())
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/password-resets/confirm", confirm, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("reuso do token de reset status=%d", response.Code)
	}
}

func TestPortalRevokeInstallationBlocksRenewal(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	cookie, secret := createVerifiedAccountWithSecret(t, handler, sender)
	activationCode := createPortalActivationCode(t, handler, cookie)
	body := activationRequestBody(t, activationCode, "Servidor Revogado")
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", body, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("ativar instalação status=%d body=%s", response.Code, response.Body.String())
	}
	activation := portalDecode(t, response)
	installationID, _ := activation["installation_id"].(string)
	credential, _ := activation["installation_credential"].(string)
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar TOTP: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{"confirmation": "REVOGAR", "totp_code": code, "reason": "teste de revogação"})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/"+installationID+"/revoke", payload, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("revogar instalação status=%d body=%s", response.Code, response.Body.String())
	}

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", []byte(`{"server_version":"0.1.21"}`), nil, map[string]string{"Authorization": "Bearer " + credential})
	if response.Code != http.StatusForbidden {
		t.Fatalf("renovar instalação revogada status=%d body=%s", response.Code, response.Body.String())
	}
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/installations", nil, cookie, nil)
	decoded := portalDecode(t, response)
	installations, _ := decoded["installations"].([]any)
	installation, _ := installations[0].(map[string]any)
	if installation["status"] != "revoked" {
		t.Fatalf("instalação não ficou revogada: %#v", installation)
	}
	licenseInfo, _ := installation["latest_license"].(map[string]any)
	if licenseInfo["status"] != "revoked" {
		t.Fatalf("licença não ficou revogada: %#v", licenseInfo)
	}
}

func TestPortalMigrationReactivatesRestoredIdentity(t *testing.T) {
	handler, portalPublicKey, sender := newPortalTestHandler(t)
	cookie, secret := createVerifiedAccountWithSecret(t, handler, sender)
	activationCode := createPortalActivationCode(t, handler, cookie)
	encodedPublicKey, privateKey := installationKey(t)
	body := activationRequestBodyForKey(t, activationCode, "Servidor Migrado", encodedPublicKey, privateKey)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", body, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("ativar instalação status=%d body=%s", response.Code, response.Body.String())
	}
	activation := portalDecode(t, response)
	installationID, _ := activation["installation_id"].(string)
	oldCredential, _ := activation["installation_credential"].(string)

	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar TOTP: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{"confirmation": "MIGRAR", "totp_code": code, "reason": "restauração em nova VM"})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/"+installationID+"/migrate", payload, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("iniciar migração status=%d body=%s", response.Code, response.Body.String())
	}
	migration := portalDecode(t, response)
	migrationCodeInfo, _ := migration["migration_code"].(map[string]any)
	migrationCode, _ := migrationCodeInfo["code"].(string)
	if migrationCode == "" {
		t.Fatalf("código de migração ausente: %#v", migration)
	}

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", []byte(`{"server_version":"0.1.21"}`), nil, map[string]string{"Authorization": "Bearer " + oldCredential})
	if response.Code != http.StatusForbidden {
		t.Fatalf("renovar credencial antiga status=%d", response.Code)
	}

	reactivationBody := activationRequestBodyForKey(t, migrationCode, "Servidor Migrado", encodedPublicKey, privateKey)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", reactivationBody, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("concluir migração status=%d body=%s", response.Code, response.Body.String())
	}
	reactivation := portalDecode(t, response)
	newCredential, _ := reactivation["installation_credential"].(string)
	newToken, _ := reactivation["license_token"].(string)
	if newCredential == "" || newCredential == oldCredential || newToken == "" {
		t.Fatalf("migração não rotacionou credencial/token: %#v", reactivation)
	}
	claims, err := licensing.Verify(newToken, portalPublicKey, time.Now(), licensing.Audience)
	if err != nil {
		t.Fatalf("verificar token migrado: %v", err)
	}
	if claims.LicenseVersion != 2 {
		t.Fatalf("versão da licença migrada=%d", claims.LicenseVersion)
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", []byte(`{"server_version":"0.1.21"}`), nil, map[string]string{"Authorization": "Bearer " + newCredential})
	if response.Code != http.StatusOK {
		t.Fatalf("renovar nova credencial status=%d body=%s", response.Code, response.Body.String())
	}
}
