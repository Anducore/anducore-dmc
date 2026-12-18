package agentcore

import (
	"context"
	"strings"
	"testing"
)

type fakeLocalConsentHandler struct {
	result   LocalConsentResult
	requests chan LocalConsentRequest
}

func (h *fakeLocalConsentHandler) Evaluate(ctx context.Context, request LocalConsentRequest) LocalConsentResult {
	if h.requests != nil {
		h.requests <- request
	}
	return h.result
}

func TestEvaluateLocalConsentRequiredApprovalAndDenyByDefault(t *testing.T) {
	handler := &fakeLocalConsentHandler{result: LocalConsentResult{Approved: true}, requests: make(chan LocalConsentRequest, 1)}
	if err := evaluateLocalConsent(context.Background(), handler, "terminal interativo", "shell bash", "consent", "Administrador", 30); err != nil {
		t.Fatalf("consentimento aprovado retornou erro: %v", err)
	}
	request := <-handler.requests
	if request.Mode != "consent" || request.TimeoutSeconds != 30 || request.RequestedBy != "Administrador" {
		t.Fatalf("pedido de consentimento incorreto: %+v", request)
	}

	handler = &fakeLocalConsentHandler{result: LocalConsentResult{Approved: false, Error: "usuário recusou"}}
	if err := evaluateLocalConsent(context.Background(), handler, "comando remoto", "shell bash", "consent", "Administrador", 30); err == nil || !strings.Contains(err.Error(), "usuário recusou") {
		t.Fatalf("recusa deveria bloquear a operação, err=%v", err)
	}

	if err := evaluateLocalConsent(context.Background(), nil, "comando remoto", "shell bash", "consent", "Administrador", 30); err == nil {
		t.Fatalf("modo consent sem suporte local deveria falhar fechado")
	}
	if err := evaluateLocalConsent(context.Background(), handler, "comando remoto", "shell bash", "unknown", "Administrador", 30); err == nil {
		t.Fatalf("modo desconhecido deveria falhar fechado")
	}
}

func TestEvaluateLocalConsentDisabledAndNotifyDoNotBlock(t *testing.T) {
	if err := evaluateLocalConsent(context.Background(), nil, "terminal interativo", "shell bash", "", "", 0); err != nil {
		t.Fatalf("modo ausente deveria preservar compatibilidade: %v", err)
	}
	if err := evaluateLocalConsent(context.Background(), nil, "terminal interativo", "shell bash", "disabled", "", 0); err != nil {
		t.Fatalf("modo disabled não deveria bloquear: %v", err)
	}
	if err := evaluateLocalConsent(context.Background(), nil, "terminal interativo", "shell bash", "notify", "", 0); err != nil {
		t.Fatalf("modo notify é melhor esforço e não deveria bloquear: %v", err)
	}
}
