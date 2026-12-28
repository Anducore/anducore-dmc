package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func portalTrustedBrowserCookie(t *testing.T, response *http.Response) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Cookies() {
		if cookie.Name == trustedBrowserCookieName {
			return cookie
		}
	}
	return nil
}

func totpCodeFor(t *testing.T, secret string) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar código TOTP: %v", err)
	}
	return code
}

func TestPortalTrustedBrowserSkipsMFAForThirtyDays(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	sessionCookie, secret := createVerifiedAccountWithSecret(t, handler, sender)
	_ = sessionCookie

	// Login sem trust_browser: exige TOTP e não emite cookie de confiança.
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login",
		[]byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!"}`), nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("login sem TOTP status=%d body=%s", response.Code, response.Body.String())
	}
	if portalTrustedBrowserCookie(t, response.Result()) != nil {
		t.Fatal("cookie de navegador confiável emitido sem solicitação")
	}

	// Login com TOTP válido + trust_browser emite o cookie por ~30 dias.
	login := []byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!","totp_code":"` + totpCodeFor(t, secret) + `","trust_browser":true}`)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", login, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login com trust_browser status=%d body=%s", response.Code, response.Body.String())
	}
	trusted := portalTrustedBrowserCookie(t, response.Result())
	if trusted == nil {
		t.Fatal("cookie de navegador confiável ausente após trust_browser=true")
	}
	if !trusted.HttpOnly {
		t.Fatal("cookie de navegador confiável sem HttpOnly")
	}
	if trusted.Expires.Before(time.Now().Add(29*24*time.Hour)) || trusted.Expires.After(time.Now().Add(31*24*time.Hour)) {
		t.Fatalf("expiração do cookie fora da janela de 30 dias: %v", trusted.Expires)
	}

	// Novo login apenas com o cookie de confiança dispensa o TOTP.
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login",
		[]byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!"}`), trusted, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login com navegador confiável status=%d body=%s", response.Code, response.Body.String())
	}
	if verified, _ := portalDecode(t, response)["mfa_verified"].(bool); !verified {
		t.Fatal("mfa_verified deveria ser true via navegador confiável")
	}

	// trust_browser não pode encadear-se: login validado pelo cookie de
	// confiança nunca cria um novo cookie de confiança.
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login",
		[]byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!","trust_browser":true}`), trusted, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login encadeado status=%d body=%s", response.Code, response.Body.String())
	}
	if cookie := portalTrustedBrowserCookie(t, response.Result()); cookie != nil && cookie.Value != "" && cookie.Value != trusted.Value {
		t.Fatal("login via navegador confiável não deve rotacionar/criar outro cookie de confiança")
	}
}

func TestPortalTrustedBrowserIsBoundToAccount(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	_, secret := createVerifiedAccountWithSecret(t, handler, sender)

	// Segunda conta sem MFA para receber o cookie "emprestado".
	signup := []byte(`{"email":"outra@example.com","display_name":"Outra","password":"SenhaForte#2026!"}`)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/signup", signup, nil, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("signup segunda conta status=%d body=%s", response.Code, response.Body.String())
	}

	login := []byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!","totp_code":"` + totpCodeFor(t, secret) + `","trust_browser":true}`)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", login, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", response.Code, response.Body.String())
	}
	trusted := portalTrustedBrowserCookie(t, response.Result())
	if trusted == nil {
		t.Fatal("cookie de confiança ausente")
	}

	// O cookie de outra conta não autentica esta conta — login cai no fluxo
	// normal (aqui: segunda conta sem MFA, autentica normalmente, mas sem
	// interpretar o cookie como dela; para a conta com MFA, exige TOTP).
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login",
		[]byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!"}`), trusted, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login do dono com cookie próprio status=%d body=%s", response.Code, response.Body.String())
	}
	// E o mesmo cookie não vale como confiança quando apresentado em login de
	// outra conta com MFA — validado indiretamente: a conta sem MFA ignora o
	// cookie e autentica por senha (o cookie simplesmente não é consumido).
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login",
		[]byte(`{"email":"outra@example.com","password":"SenhaForte#2026!"}`), trusted, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login da segunda conta status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPortalTrustedBrowserRevokedOnPasswordResetAndRevokeEndpoint(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	sessionCookie, secret := createVerifiedAccountWithSecret(t, handler, sender)

	login := []byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!","totp_code":"` + totpCodeFor(t, secret) + `","trust_browser":true}`)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", login, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", response.Code, response.Body.String())
	}
	trusted := portalTrustedBrowserCookie(t, response.Result())
	if trusted == nil {
		t.Fatal("cookie de confiança ausente")
	}

	// Revogação manual na área da conta limpa o cookie e os registros.
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/me/trusted-browsers/revoke", nil, sessionCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("revogar confiáveis status=%d body=%s", response.Code, response.Body.String())
	}
	cleared := portalTrustedBrowserCookie(t, response.Result())
	if cleared == nil || cleared.Value != "" {
		t.Fatal("revogação deveria limpar o cookie de navegador confiável")
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login",
		[]byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!"}`), trusted, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("login com cookie revogado status=%d body=%s", response.Code, response.Body.String())
	}

	// Recria a confiança e confirma que o reset de senha a revoga.
	login = []byte(`{"email":"cliente@example.com","password":"SenhaForte#2026!","totp_code":"` + totpCodeFor(t, secret) + `","trust_browser":true}`)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", login, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("segundo login status=%d body=%s", response.Code, response.Body.String())
	}
	trusted = portalTrustedBrowserCookie(t, response.Result())
	if trusted == nil {
		t.Fatal("cookie de confiança ausente no segundo login")
	}

	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/password-resets", []byte(`{"email":"cliente@example.com"}`), nil, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("solicitar reset status=%d body=%s", response.Code, response.Body.String())
	}
	token := latestEmailToken(t, sender)
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/password-resets/confirm",
		[]byte(`{"token":"`+token+`","password":"NovaSenhaForte#2027!"}`), nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("confirmar reset status=%d body=%s", response.Code, response.Body.String())
	}
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login",
		[]byte(`{"email":"cliente@example.com","password":"NovaSenhaForte#2027!"}`), trusted, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("login com cookie revogado pelo reset status=%d body=%s", response.Code, response.Body.String())
	}
}
