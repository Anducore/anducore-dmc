package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestUpdateAccountLanguage(t *testing.T) {
	handler, _, sender, _ := newPortalTestHandlerWithStore(t)
	cookie := createVerifiedAccount(t, handler, sender)

	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/accounts/me", nil, cookie, nil)
	account := portalDecode(t, response)["account"].(map[string]any)
	if account["preferred_language"] != "pt-BR" {
		t.Fatalf("idioma padrão esperado pt-BR, veio %v", account["preferred_language"])
	}

	response = portalJSONRequest(t, handler, http.MethodPut, "/api/v1/accounts/me/language", []byte(`{"preferred_language":"en"}`), cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("atualizar idioma status=%d body=%s", response.Code, response.Body.String())
	}
	account = portalDecode(t, response)["account"].(map[string]any)
	if account["preferred_language"] != "en" {
		t.Fatalf("idioma esperado en, veio %v", account["preferred_language"])
	}

	// Preferência persiste em nova leitura.
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/accounts/me", nil, cookie, nil)
	account = portalDecode(t, response)["account"].(map[string]any)
	if account["preferred_language"] != "en" {
		t.Fatalf("idioma persistido esperado en, veio %v", account["preferred_language"])
	}
}

func TestUpdateAccountLanguageValidation(t *testing.T) {
	handler, _, sender, _ := newPortalTestHandlerWithStore(t)
	cookie := createVerifiedAccount(t, handler, sender)

	response := portalJSONRequest(t, handler, http.MethodPut, "/api/v1/accounts/me/language", []byte(`{"preferred_language":"es"}`), cookie, nil)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("idioma inválido status=%d body=%s", response.Code, response.Body.String())
	}
	if got := portalDecode(t, response)["error"]; got != "invalid_language" {
		t.Fatalf("erro esperado invalid_language, veio %v", got)
	}

	// Sem sessão.
	response = portalJSONRequest(t, handler, http.MethodPut, "/api/v1/accounts/me/language", []byte(`{"preferred_language":"en"}`), nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("sem sessão status=%d", response.Code)
	}
}

func TestEmailTemplatesFollowAccountLanguage(t *testing.T) {
	handler, _, sender, _ := newPortalTestHandlerWithStore(t)
	cookie := createVerifiedAccount(t, handler, sender)

	// pt-BR padrão: recuperação de senha sai em português.
	sender.messages = nil
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/password-resets", []byte(`{"email":"cliente@example.com"}`), nil, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("reset pt status=%d body=%s", response.Code, response.Body.String())
	}
	if len(sender.messages) != 1 || !strings.Contains(sender.messages[0].Subject, "Recuperação de senha") {
		t.Fatalf("e-mail pt-BR esperado, veio %+v", sender.messages)
	}

	// Alterna para en: próximo e-mail transacional sai em inglês.
	response = portalJSONRequest(t, handler, http.MethodPut, "/api/v1/accounts/me/language", []byte(`{"preferred_language":"en"}`), cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("mudar idioma status=%d", response.Code)
	}
	sender.messages = nil
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/accounts/password-resets", []byte(`{"email":"cliente@example.com"}`), nil, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("reset en status=%d body=%s", response.Code, response.Body.String())
	}
	if len(sender.messages) != 1 || !strings.Contains(sender.messages[0].Subject, "Password recovery") {
		t.Fatalf("e-mail en esperado, veio %+v", sender.messages)
	}
	if !strings.Contains(sender.messages[0].Body, "Hello,") {
		t.Fatalf("corpo em inglês esperado: %q", sender.messages[0].Body)
	}
}
