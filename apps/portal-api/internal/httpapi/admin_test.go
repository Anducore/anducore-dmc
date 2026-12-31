package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
)

const internalTestPassword = "SenhaInternaForte#2026!"

func portalInternalSessionCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == internalSessionCookieName {
			return cookie
		}
	}
	t.Fatal("cookie de sessão interna não encontrado")
	return nil
}

func createInternalUserForTest(t *testing.T, memoryStore *store.Memory, email, role string) store.InternalUser {
	t.Helper()
	passwordHash, err := portalauth.HashPassword(internalTestPassword)
	if err != nil {
		t.Fatalf("gerar hash de usuário interno: %v", err)
	}
	now := time.Now().UnixMilli()
	user := store.InternalUser{
		ID:           "inu_test_" + role + "_" + email,
		Email:        email,
		DisplayName:  "Operador Interno",
		PasswordHash: passwordHash,
		Role:         role,
		IsActive:     1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := memoryStore.CreateInternalUser(t.Context(), user); err != nil {
		t.Fatalf("criar usuário interno de teste: %v", err)
	}
	return user
}

func loginInternalUserWithMFA(t *testing.T, handler http.Handler, email string) (*http.Cookie, string) {
	t.Helper()
	loginBody := []byte(`{"email":"` + email + `","password":"` + internalTestPassword + `"}`)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/auth/login", loginBody, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login interno status=%d body=%s", response.Code, response.Body.String())
	}
	cookie := portalInternalSessionCookie(t, response)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/auth/mfa/setup/start", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("iniciar MFA interno status=%d body=%s", response.Code, response.Body.String())
	}
	secret, _ := portalDecode(t, response)["secret"].(string)
	if secret == "" {
		t.Fatal("segredo TOTP interno ausente")
	}
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar código TOTP interno: %v", err)
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/auth/mfa/setup/verify", []byte(`{"code":"`+code+`"}`), cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("verificar MFA interno status=%d body=%s", response.Code, response.Body.String())
	}
	return cookie, secret
}

func activatePortalInstallationForTest(t *testing.T, handler http.Handler, customerCookie *http.Cookie, name string) (string, string) {
	t.Helper()
	activationCode := createPortalActivationCode(t, handler, customerCookie)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/installations/activate", activationRequestBody(t, activationCode, name), nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("ativar instalação status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	installationID, _ := decoded["installation_id"].(string)
	credential, _ := decoded["installation_credential"].(string)
	if installationID == "" || credential == "" {
		t.Fatalf("ativação sem instalação/credencial: %#v", decoded)
	}
	return installationID, credential
}

func TestInternalAdminSearchDetailsAndRevokeInstallation(t *testing.T) {
	handler, _, sender, memoryStore := newPortalTestHandlerWithStore(t)
	customerCookie := createVerifiedAccount(t, handler, sender)
	installationID, credential := activatePortalInstallationForTest(t, handler, customerCookie, "Servidor Interno")
	createInternalUserForTest(t, memoryStore, "operador@anducore.com", internalRoleOperator)
	internalCookie, secret := loginInternalUserWithMFA(t, handler, "operador@anducore.com")

	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/accounts?query=cliente@example.com", nil, internalCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("pesquisar contas status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	accounts, _ := decoded["accounts"].([]any)
	if len(accounts) != 1 {
		t.Fatalf("pesquisa de contas inesperada: %#v", decoded)
	}
	account, _ := accounts[0].(map[string]any)
	accountID, _ := account["id"].(string)
	if accountID == "" || account["installation_count"] != float64(1) {
		t.Fatalf("conta interna inesperada: %#v", account)
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/installations?query=Servidor%20Interno", nil, internalCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("pesquisar instalações status=%d body=%s", response.Code, response.Body.String())
	}
	installations, _ := portalDecode(t, response)["installations"].([]any)
	if len(installations) != 1 {
		t.Fatalf("pesquisa de instalações inesperada: %#v", installations)
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/accounts/"+accountID, nil, internalCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("detalhar conta status=%d body=%s", response.Code, response.Body.String())
	}
	detail := portalDecode(t, response)
	if len(detail["installations"].([]any)) != 1 || len(detail["audit_events"].([]any)) == 0 {
		t.Fatalf("detalhe da conta incompleto: %#v", detail)
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/installations/"+installationID, nil, internalCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("detalhar instalação status=%d body=%s", response.Code, response.Body.String())
	}
	installationDetail := portalDecode(t, response)
	if len(installationDetail["licenses"].([]any)) == 0 {
		t.Fatalf("detalhe da instalação sem licenças: %#v", installationDetail)
	}

	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar TOTP de step-up: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{"confirmation": "REVOGAR", "totp_code": code, "reason": "uso fraudulento confirmado"})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/installations/"+installationID+"/revoke", payload, internalCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("revogar internamente status=%d body=%s", response.Code, response.Body.String())
	}

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/licenses/renew", []byte(`{"server_version":"0.2.2"}`), nil, map[string]string{"Authorization": "Bearer " + credential})
	if response.Code != http.StatusForbidden {
		t.Fatalf("renovar instalação revogada internamente status=%d body=%s", response.Code, response.Body.String())
	}
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/installations/"+installationID, nil, internalCookie, nil)
	installationDetail = portalDecode(t, response)
	auditEvents, _ := installationDetail["audit_events"].([]any)
	foundInternalRevocation := false
	for _, item := range auditEvents {
		event, _ := item.(map[string]any)
		if event["action"] == "admin.installation.revoked" {
			foundInternalRevocation = event["actor_internal_user_id"] != nil && event["actor_account_id"] == nil
		}
	}
	if !foundInternalRevocation {
		t.Fatalf("auditoria não registrou revogação interna com ator interno: %#v", auditEvents)
	}
}

func TestInternalAdminViewerCannotRevokeAndMFAIsRequired(t *testing.T) {
	handler, _, sender, memoryStore := newPortalTestHandlerWithStore(t)
	customerCookie := createVerifiedAccount(t, handler, sender)
	installationID, _ := activatePortalInstallationForTest(t, handler, customerCookie, "Servidor Viewer")
	createInternalUserForTest(t, memoryStore, "viewer@anducore.com", internalRoleViewer)
	viewerCookie, secret := loginInternalUserWithMFA(t, handler, "viewer@anducore.com")

	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/installations/"+installationID, nil, viewerCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("viewer deveria consultar detalhes, status=%d body=%s", response.Code, response.Body.String())
	}
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar TOTP viewer: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{"confirmation": "REVOGAR", "totp_code": code, "reason": "teste de permissão"})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/installations/"+installationID+"/revoke", payload, viewerCookie, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer não deveria revogar, status=%d body=%s", response.Code, response.Body.String())
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/accounts", nil, customerCookie, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("cookie de cliente não deve acessar painel interno, status=%d", response.Code)
	}
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/accounts", nil, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("painel interno sem sessão status=%d", response.Code)
	}

	createInternalUserForTest(t, memoryStore, "sem-mfa@anducore.com", internalRoleOperator)
	loginBody := []byte(`{"email":"sem-mfa@anducore.com","password":"` + internalTestPassword + `"}`)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/auth/login", loginBody, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login interno sem MFA configurado status=%d body=%s", response.Code, response.Body.String())
	}
	unverifiedCookie := portalInternalSessionCookie(t, response)
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/accounts", nil, unverifiedCookie, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("consulta antes de concluir MFA status=%d body=%s", response.Code, response.Body.String())
	}
}
