package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

func supportRequestPayload(extra map[string]any) []byte {
	payload := map[string]any{
		"type":    "bug",
		"summary": "Console não abre sessão remota",
		"message": "Ao clicar em abrir sessão remota, a tela fica preta e a conexão cai após alguns segundos.",
	}
	for key, value := range extra {
		payload[key] = value
	}
	body, _ := json.Marshal(payload)
	return body
}

func TestSupportRequestDeliversEmail(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/requests", supportRequestPayload(map[string]any{
		"contact_email": "cliente@exemplo.com",
		"locale":        "pt-br",
	}), nil, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("esperava 202, obtive %d: %s", response.Code, response.Body.String())
	}
	// Dois e-mails: notificação à caixa de suporte + confirmação ao contato.
	if len(sender.messages) != 2 {
		t.Fatalf("esperava e-mail ao suporte e confirmação ao contato, obtive %d", len(sender.messages))
	}
	message := sender.messages[0]
	if message.To != "support@anducore.com" {
		t.Fatalf("destinatário incorreto: %s", message.To)
	}
	if !strings.HasPrefix(message.Subject, "[Bug Report] #1 Console não abre sessão remota") {
		t.Fatalf("assunto sem prefixo de tipo: %s", message.Subject)
	}
	for _, expected := range []string{"Tipo: [Bug Report]", "Contato informado: cliente@exemplo.com", "Mensagem:", "Origem:"} {
		if !strings.Contains(message.Body, expected) {
			t.Fatalf("corpo do e-mail sem %q:\n%s", expected, message.Body)
		}
	}
}

func TestSupportRequestFeatureType(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/requests", supportRequestPayload(map[string]any{
		"type": "feature",
	}), nil, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("esperava 202, obtive %d: %s", response.Code, response.Body.String())
	}
	if !strings.HasPrefix(sender.messages[0].Subject, "[Feature Request]") {
		t.Fatalf("assunto sem prefixo de feature: %s", sender.messages[0].Subject)
	}
}

func TestSupportRequestValidation(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	cases := []struct {
		name    string
		payload map[string]any
	}{
		{"tipo inválido", map[string]any{"type": "duvida"}},
		{"resumo curto", map[string]any{"summary": "bug"}},
		{"mensagem curta", map[string]any{"message": "não funciona"}},
		{"contato inválido", map[string]any{"contact_email": "nao-e-email"}},
	}
	for _, testCase := range cases {
		response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/requests", supportRequestPayload(testCase.payload), nil, nil)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s: esperava 400, obtive %d: %s", testCase.name, response.Code, response.Body.String())
		}
	}
	if len(sender.messages) != 0 {
		t.Fatalf("nenhum e-mail deveria ser enviado em validação, obtive %d", len(sender.messages))
	}
}

func TestSupportRequestHoneypot(t *testing.T) {
	handler, _, sender := newPortalTestHandler(t)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/requests", supportRequestPayload(map[string]any{
		"website": "http://spam.example",
	}), nil, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("honeypot deve responder 202, obtive %d", response.Code)
	}
	if len(sender.messages) != 0 {
		t.Fatalf("honeypot não deve gerar e-mail, obtive %d", len(sender.messages))
	}
}

func TestSupportRequestRateLimit(t *testing.T) {
	handler, _, _ := newPortalTestHandler(t)
	var last *int
	for index := 0; index < supportMaxPerIPPerHour+1; index++ {
		response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/requests", supportRequestPayload(nil), nil, map[string]string{
			"X-Forwarded-For": "203.0.113.50",
		})
		code := response.Code
		last = &code
	}
	if *last != http.StatusTooManyRequests {
		t.Fatalf("esperava 429 após %d requisições, obtive %d", supportMaxPerIPPerHour+1, *last)
	}
}

func TestSupportRequestAuthenticatedAccount(t *testing.T) {
	handler, _, sender, memoryStore := newPortalTestHandlerWithStore(t)
	ctx := context.Background()
	if err := memoryStore.CreateAccount(ctx, store.Account{
		ID:        "acc-support",
		Email:     "cliente@empresa.com",
		IsActive:  1,
		CreatedAt: time.Now().UnixMilli(),
		UpdatedAt: time.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("criar conta: %v", err)
	}
	token, err := portalauth.NewToken()
	if err != nil {
		t.Fatalf("gerar token: %v", err)
	}
	if err := memoryStore.CreateSession(ctx, store.Session{
		ID:         "sess-support",
		AccountID:  "acc-support",
		TokenHash:  portalauth.HashToken(token),
		ExpiresAt:  time.Now().Add(time.Hour).UnixMilli(),
		CreatedAt:  time.Now().UnixMilli(),
		LastUsedAt: time.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("criar sessão: %v", err)
	}
	cookie := &http.Cookie{Name: sessionCookieName, Value: token}
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/support/requests", supportRequestPayload(nil), cookie, nil)
	if response.Code != http.StatusAccepted {
		t.Fatalf("esperava 202, obtive %d: %s", response.Code, response.Body.String())
	}
	// Dois e-mails: notificação à caixa de suporte + confirmação ao cliente.
	if len(sender.messages) != 2 || !strings.Contains(sender.messages[0].Body, "Conta autenticada: cliente@empresa.com (acc-support)") || sender.messages[0].To != "support@anducore.com" {
		t.Fatalf("e-mail ao suporte sem vínculo de conta: %+v", sender.messages)
	}
}
