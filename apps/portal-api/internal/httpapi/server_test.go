package httpapi

import (
	"bytes"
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
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/config"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
	"github.com/superard/anducore-dmc/packages/licensing"
)

func newPortalTestHandler(t *testing.T) (http.Handler, ed25519.PublicKey) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave de teste: %v", err)
	}
	cfg := config.Default()
	cfg.Environment = "test"
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	server := NewServer(cfg, logger, store.NewMemory(), privateKey, publicKey, "test-version")
	return server.Handler(), publicKey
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

func createVerifiedAccount(t *testing.T, handler http.Handler) *http.Cookie {
	t.Helper()
	signup := []byte(`{"email":"cliente@example.com","display_name":"Cliente","password":"SenhaForte#2026!"}`)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/signup", signup, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("signup status=%d body=%s", response.Code, response.Body.String())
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
	return cookie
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
	handler, portalPublicKey := newPortalTestHandler(t)
	cookie := createVerifiedAccount(t, handler)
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
	handler, portalPublicKey := newPortalTestHandler(t)
	cookie := createVerifiedAccount(t, handler)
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
	handler, _ := newPortalTestHandler(t)
	cookie := createVerifiedAccount(t, handler)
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

func TestPortalRejectsSecondFreeInstallationAndInvalidActivation(t *testing.T) {
	handler, _ := newPortalTestHandler(t)
	cookie := createVerifiedAccount(t, handler)

	firstCode := createPortalActivationCode(t, handler, cookie)
	firstBody := activationRequestBody(t, firstCode, "Servidor 1")
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", firstBody, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("primeira ativação status=%d body=%s", response.Code, response.Body.String())
	}

	secondCode := createPortalActivationCode(t, handler, cookie)
	secondBody := activationRequestBody(t, secondCode, "Servidor 2")
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", secondBody, nil, nil)
	if response.Code != http.StatusConflict {
		t.Fatalf("segunda ativação gratuita status=%d body=%s", response.Code, response.Body.String())
	}
	if got := portalDecode(t, response)["error"]; got != "free_license_already_assigned" {
		t.Fatalf("erro da segunda ativação inesperado: %#v", got)
	}

	invalidBody := activationRequestBody(t, "invalido", "Servidor")
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", invalidBody, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("ativação inválida status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPortalActivationCodesRequireMFA(t *testing.T) {
	handler, _ := newPortalTestHandler(t)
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
