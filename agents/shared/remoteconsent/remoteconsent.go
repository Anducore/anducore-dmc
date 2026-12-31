package remoteconsent

import (
	"fmt"
	"strings"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
)

const maxConsentTextRunes = 700

func trimRunes(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

func requesterText(requestedBy string) string {
	requestedBy = trimRunes(requestedBy, 120)
	if requestedBy == "" {
		return "administrador não identificado"
	}
	return requestedBy
}

func promptText(request agentcore.LocalConsentRequest) string {
	operation := trimRunes(request.Operation, 120)
	if operation == "" {
		operation = "operação remota"
	}
	detail := trimRunes(request.Detail, 180)
	text := fmt.Sprintf("O Anducore DMC recebeu uma solicitação de %s.\n\nSolicitante: %s", operation, requesterText(request.RequestedBy))
	if detail != "" {
		text += "\nDetalhes: " + detail
	}
	if request.Mode == "consent" {
		text += fmt.Sprintf("\n\nEscolha Permitir em até %d segundos para autorizar esta operação. Sem resposta explícita, ela será negada.", request.TimeoutSeconds)
	} else {
		text += "\n\nEsta é uma indicação local de atividade administrativa remota."
	}
	return trimRunes(text, maxConsentTextRunes)
}
