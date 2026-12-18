//go:build !windows && !linux

package remoteconsent

import (
	"context"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
)

type Handler struct{}

func NewHandler() *Handler {
	return &Handler{}
}

func (h *Handler) Evaluate(ctx context.Context, request agentcore.LocalConsentRequest) agentcore.LocalConsentResult {
	return agentcore.LocalConsentResult{Approved: false, Error: "esta plataforma não possui integração de consentimento local interativo"}
}
