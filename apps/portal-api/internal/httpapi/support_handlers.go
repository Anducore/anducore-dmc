package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

// Formulário público de suporte (Bug Report / Feature Request e, durante a
// fase beta, solicitação de chave de avaliação — tipo temporário "beta-license"): a primeira
// implementação não cria sistema de chamados — entrega o conteúdo por e-mail
// ao serviço transacional já operacional e registra apenas metadados mínimos
// de entrega/falha, conforme docs/portal/portal-comercial.md §11.3.
// O campo "website" é honeypot anti-spam: preenchido, o pedido é aceito sem
// gerar e-mail. Limite por IP protege contra abuso sem exigir conta.

const (
	supportMailbox          = "support@anducore.com"
	supportSummaryMinLen    = 5
	supportSummaryMaxLen    = 160
	supportMessageMinLen    = 20
	supportMessageMaxLen    = 16000
	supportMaxPerIPPerHour  = 5
	supportMaxGlobalPerHour = 60
)

// slidingRateLimiter é um limitador por janela deslizante de uma hora em
// memória, com teto por chave (IP/conta) e teto global — usado pelo
// formulário de suporte e pelo resgate de chaves promocionais.
type slidingRateLimiter struct {
	perKeyLimit int
	globalLimit int
	mu          sync.Mutex
	requests    map[string][]int64
	global      []int64
}

func newSlidingRateLimiter(perKeyLimit, globalLimit int) *slidingRateLimiter {
	return &slidingRateLimiter{perKeyLimit: perKeyLimit, globalLimit: globalLimit, requests: make(map[string][]int64)}
}

func (l *slidingRateLimiter) allow(key string, now int64) bool {
	cutoff := now - time.Hour.Milliseconds()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.requests[key] = trimOlder(l.requests[key], cutoff)
	l.global = trimOlder(l.global, cutoff)
	if len(l.requests[key]) >= l.perKeyLimit || len(l.global) >= l.globalLimit {
		return false
	}
	l.requests[key] = append(l.requests[key], now)
	l.global = append(l.global, now)
	// Limpeza oportunista para não acumular chaves antigas.
	if len(l.requests) > 512 {
		for name, stamps := range l.requests {
			if len(stamps) == 0 {
				delete(l.requests, name)
			}
		}
	}
	return true
}

func trimOlder(stamps []int64, cutoff int64) []int64 {
	kept := stamps[:0]
	for _, stamp := range stamps {
		if stamp > cutoff {
			kept = append(kept, stamp)
		}
	}
	return kept
}

type supportRequestBody struct {
	Type         string `json:"type"`
	Summary      string `json:"summary"`
	Message      string `json:"message"`
	ContactEmail string `json:"contact_email"`
	Locale       string `json:"locale"`
	Website      string `json:"website"`
}

func supportRequestTypeLabel(requestType string) string {
	switch requestType {
	case "feature":
		return "[Feature Request]"
	case "beta-license":
		return "[Beta Key Request]"
	}
	return "[Bug Report]"
}

// supportAccountContext resolve a sessão autenticada opcional: quando o
// formulário é enviado logado, o e-mail de suporte já chega vinculado à conta
// — sem exigir autenticação para envio.
func (s *Server) supportAccountContext(ctx context.Context, r *http.Request) (string, string) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return "", ""
	}
	session, err := s.store.GetSessionByTokenHash(ctx, portalauth.HashToken(cookie.Value))
	if err != nil || session.ExpiresAt <= time.Now().UnixMilli() {
		return "", ""
	}
	account, err := s.store.GetAccountByID(ctx, session.AccountID)
	if err != nil || account.IsActive != 1 {
		return "", ""
	}
	return account.ID, account.Email
}

func (s *Server) handleSupportRequest(w http.ResponseWriter, r *http.Request) {
	var body supportRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Type = strings.ToLower(strings.TrimSpace(body.Type))
	body.Summary = strings.TrimSpace(body.Summary)
	body.Message = strings.TrimSpace(body.Message)
	body.ContactEmail = strings.TrimSpace(body.ContactEmail)
	body.Locale = strings.ToLower(strings.TrimSpace(body.Locale))
	body.Website = strings.TrimSpace(body.Website)

	// Honeypot: bots que preenchem o campo oculto recebem sucesso falso.
	if body.Website != "" {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "received"})
		return
	}
	if body.Type != "bug" && body.Type != "feature" && body.Type != "beta-license" {
		writeError(w, http.StatusBadRequest, "invalid_support_request", "tipo deve ser bug, feature ou beta-license")
		return
	}
	if len(body.Summary) < supportSummaryMinLen || len(body.Summary) > supportSummaryMaxLen {
		writeError(w, http.StatusBadRequest, "invalid_support_request", fmt.Sprintf("resumo deve ter entre %d e %d caracteres", supportSummaryMinLen, supportSummaryMaxLen))
		return
	}
	if len(body.Message) < supportMessageMinLen || len(body.Message) > supportMessageMaxLen {
		writeError(w, http.StatusBadRequest, "invalid_support_request", fmt.Sprintf("mensagem deve ter entre %d e %d caracteres", supportMessageMinLen, supportMessageMaxLen))
		return
	}
	if body.Type == "beta-license" && body.ContactEmail == "" {
		writeError(w, http.StatusBadRequest, "invalid_support_request", "e-mail de contato é obrigatório para solicitações de chave de avaliação")
		return
	}
	if body.ContactEmail != "" {
		if len(body.ContactEmail) > 254 {
			writeError(w, http.StatusBadRequest, "invalid_support_request", "e-mail de contato inválido")
			return
		}
		if _, err := mail.ParseAddress(body.ContactEmail); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_support_request", "e-mail de contato inválido")
			return
		}
	}
	ip := requestIP(r)
	if !s.supportLimiter.allow(ip, time.Now().UnixMilli()) {
		writeError(w, http.StatusTooManyRequests, "support_rate_limited", "limite de solicitações de suporte atingido; tente novamente em instantes")
		return
	}

	accountID, accountEmail := s.supportAccountContext(r.Context(), r)
	typeLabel := supportRequestTypeLabel(body.Type)
	subject := typeLabel + " " + body.Summary

	var text strings.Builder
	text.WriteString("Tipo: " + typeLabel + "\n")
	text.WriteString("Resumo: " + body.Summary + "\n")
	text.WriteString("Enviado em: " + time.Now().UTC().Format(time.RFC3339) + "\n")
	if body.Locale != "" {
		text.WriteString("Idioma: " + body.Locale + "\n")
	}
	if accountID != "" {
		text.WriteString("Conta autenticada: " + accountEmail + " (" + accountID + ")\n")
	}
	if body.ContactEmail != "" {
		text.WriteString("Contato informado: " + body.ContactEmail + "\n")
	}
	text.WriteString("Origem: " + ip + "\n")
	if agent := strings.TrimSpace(r.UserAgent()); agent != "" {
		if len(agent) > 200 {
			agent = agent[:200]
		}
		text.WriteString("User-Agent: " + agent + "\n")
	}
	text.WriteString("\nMensagem:\n" + body.Message + "\n")

	if err := s.emailSender.Send(r.Context(), supportMailbox, subject, text.String()); err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.logger.Error("falha ao entregar solicitação de suporte", "type", body.Type, "error", err)
		}
		writeError(w, http.StatusBadGateway, "support_delivery_failed", "não foi possível entregar a solicitação agora; tente novamente em instantes")
		return
	}
	s.logger.Info("solicitação de suporte entregue", "type", body.Type, "authenticated", accountID != "", "contact", body.ContactEmail != "")
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "received"})
}
