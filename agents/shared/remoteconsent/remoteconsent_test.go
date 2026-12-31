package remoteconsent

import (
	"strings"
	"testing"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
)

func TestPromptTextDoesNotIncludeUnboundedOrEmptyFields(t *testing.T) {
	text := promptText(agentcore.LocalConsentRequest{
		Operation:      strings.Repeat("operação ", 120),
		Detail:         strings.Repeat("detalhe ", 120),
		RequestedBy:    "",
		Mode:           "consent",
		TimeoutSeconds: 30,
	})
	if !strings.Contains(text, "administrador não identificado") {
		t.Fatalf("solicitante vazio deveria ser explicitado: %q", text)
	}
	if !strings.Contains(text, "30 segundos") {
		t.Fatalf("timeout deveria ser comunicado ao usuário local: %q", text)
	}
	if len([]rune(text)) > maxConsentTextRunes {
		t.Fatalf("texto excedeu limite defensivo: %d", len([]rune(text)))
	}
}
