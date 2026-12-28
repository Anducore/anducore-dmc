package httpapi

import (
	"context"
	"database/sql"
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
// fase beta, solicitação de chave de avaliação — tipo temporário "beta-license").
// Desde a implantação do sistema de tickets, cada solicitação gera um chamado
// persistido: visitantes sem conta são acompanhados apenas por e-mail e pela
// fila interna; clientes autenticados acompanham a conversa em #/conta/suporte.
// O e-mail para support@anducore.com continua sendo a notificação da equipe.
// O campo "website" é honeypot anti-spam: preenchido, o pedido é aceito sem
// gerar ticket nem e-mail. Limite por IP protege contra abuso sem exigir conta.

const (
	supportMailbox          = "support@anducore.com"
	supportSummaryMinLen    = 5
	supportSummaryMaxLen    = 160
	supportMessageMinLen    = 20
	supportMessageMaxLen    = 16000
	supportReplyMinLen      = 2
	supportMaxPerIPPerHour  = 5
	supportMaxGlobalPerHour = 60

	ticketResolvedAutoCloseDays  = 7
	ticketAbandonedAutoCloseDays = 14
)

// slidingRateLimiter é um limitador por janela deslizante de uma hora em
// memória, com teto por chave (IP/conta) e teto global — usado pelo
// formulário de suporte, uploads de imagem e pelo resgate de chaves
// promocionais.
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
	Type          string   `json:"type"`
	Summary       string   `json:"summary"`
	Message       string   `json:"message"`
	ContactEmail  string   `json:"contact_email"`
	Locale        string   `json:"locale"`
	Website       string   `json:"website"`
	AttachmentIDs []string `json:"attachment_ids"`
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

func validSupportRequestType(requestType string) bool {
	return requestType == "bug" || requestType == "feature" || requestType == "beta-license"
}

// defaultTicketPriority aplica a régua de prioridade na criação: sugestões
// nascem como 5; defeitos/pedidos de chave como 3 até a triagem da equipe.
func defaultTicketPriority(requestType string) int64 {
	if requestType == "feature" {
		return store.TicketPrioritySuggestion
	}
	return store.TicketPriorityMinor
}

// supportAccountContext resolve a sessão autenticada opcional: quando o
// formulário é enviado logado, o ticket já nasce vinculado à conta —
// sem exigir autenticação para envio.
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

// validateSupportRequest aplica as regras comuns do formulário público e da
// abertura autenticada de ticket. Devolve mensagem de erro ou string vazia.
func validateSupportRequest(body *supportRequestBody, requireContact bool) string {
	if !validSupportRequestType(body.Type) {
		return "tipo deve ser bug, feature ou beta-license"
	}
	if len(body.Summary) < supportSummaryMinLen || len(body.Summary) > supportSummaryMaxLen {
		return fmt.Sprintf("resumo deve ter entre %d e %d caracteres", supportSummaryMinLen, supportSummaryMaxLen)
	}
	if len(body.Message) < supportMessageMinLen || len(body.Message) > supportMessageMaxLen {
		return fmt.Sprintf("mensagem deve ter entre %d e %d caracteres", supportMessageMinLen, supportMessageMaxLen)
	}
	if body.ContactEmail != "" {
		if len(body.ContactEmail) > 254 {
			return "e-mail de contato inválido"
		}
		if _, err := mail.ParseAddress(body.ContactEmail); err != nil {
			return "e-mail de contato inválido"
		}
	} else if requireContact {
		return "e-mail de contato é obrigatório para solicitações de chave de avaliação"
	}
	return ""
}

// createSupportTicket persiste o chamado e a primeira mensagem, vincula os
// anexos do autor e devolve o ticket com número público atribuído.
func (s *Server) createSupportTicket(ctx context.Context, body supportRequestBody, accountID, ip, userAgent string) (store.SupportTicket, store.SupportTicketMessage, error) {
	ticketID, err := portalauth.NewID("tkt")
	if err != nil {
		return store.SupportTicket{}, store.SupportTicketMessage{}, err
	}
	messageID, err := portalauth.NewID("tmg")
	if err != nil {
		return store.SupportTicket{}, store.SupportTicketMessage{}, err
	}
	now := time.Now().UnixMilli()
	var accountRef, contactRef sql.NullString
	if accountID != "" {
		accountRef = sql.NullString{String: accountID, Valid: true}
	}
	if body.ContactEmail != "" {
		contactRef = sql.NullString{String: body.ContactEmail, Valid: true}
	}
	ticket := store.SupportTicket{
		ID:                    ticketID,
		AccountID:             accountRef,
		ContactEmail:          contactRef,
		Type:                  body.Type,
		Subject:               body.Summary,
		Status:                store.TicketStatusOpen,
		Priority:              defaultTicketPriority(body.Type),
		Locale:                stringPtrNull(body.Locale),
		CreatedIP:             stringPtrNull(ip),
		UserAgent:             stringPtrNull(truncate(userAgent, 200)),
		LastCustomerMessageAt: sql.NullInt64{Int64: now, Valid: true},
		LastActivityAt:        now,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	ticket, err = s.store.CreateSupportTicket(ctx, ticket)
	if err != nil {
		return store.SupportTicket{}, store.SupportTicketMessage{}, err
	}
	message := store.SupportTicketMessage{
		ID:              messageID,
		TicketID:        ticket.ID,
		AuthorKind:      store.TicketAuthorCustomer,
		AuthorAccountID: accountRef,
		Body:            body.Message,
		CreatedAt:       now,
	}
	if err := s.store.CreateSupportTicketMessage(ctx, message); err != nil {
		return ticket, message, err
	}
	s.bindMessageAttachments(ctx, ticket.ID, message.ID, accountID, "", body.AttachmentIDs)
	return ticket, message, nil
}

// bindMessageAttachments vincula uploads pendentes do autor à mensagem.
// Falhas de vínculo (anexo de outro autor, já usado) são ignoradas — a
// mensagem segue válida sem a imagem.
func (s *Server) bindMessageAttachments(ctx context.Context, ticketID, messageID, ownerAccountID, internalUserID string, ids []string) {
	if len(ids) > ticketMaxAttachmentsPerMessage {
		ids = ids[:ticketMaxAttachmentsPerMessage]
	}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		attachment, err := s.store.GetSupportAttachment(ctx, id)
		if err != nil {
			continue
		}
		owned := (ownerAccountID != "" && attachment.OwnerAccountID.Valid && attachment.OwnerAccountID.String == ownerAccountID) ||
			(internalUserID != "" && attachment.InternalUserID.Valid && attachment.InternalUserID.String == internalUserID)
		if !owned || attachment.MessageID.Valid {
			continue
		}
		if err := s.store.BindSupportAttachment(ctx, id, ticketID, messageID); err != nil {
			s.logger.Warn("vincular anexo de ticket", "attachment_id", id, "error", err)
		}
	}
}

func stringPtrNull(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func truncate(value string, max int) string {
	if len(value) > max {
		return value[:max]
	}
	return value
}

// notifyTicketCreated avisa a caixa de suporte do novo chamado e confirma ao
// autor — por e-mail de conta (com link do portal) ou pelo contato informado.
func (s *Server) notifyTicketCreated(ctx context.Context, ticket store.SupportTicket, body supportRequestBody, accountID, accountEmail, ip, userAgent string) {
	typeLabel := supportRequestTypeLabel(ticket.Type)
	subject := fmt.Sprintf("%s #%d %s", typeLabel, ticket.PublicNumber, ticket.Subject)

	var text strings.Builder
	text.WriteString("Ticket: #" + int64ToString(ticket.PublicNumber) + " (" + ticket.ID + ")\n")
	text.WriteString("Tipo: " + typeLabel + "\n")
	text.WriteString("Resumo: " + ticket.Subject + "\n")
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
	if userAgent != "" {
		text.WriteString("User-Agent: " + truncate(userAgent, 200) + "\n")
	}
	text.WriteString("\nMensagem:\n" + body.Message + "\n")
	s.sendMailBestEffort(ctx, supportMailbox, subject, text.String())

	// Confirmação ao autor: clientes autenticados recebem o link do chamado;
	// visitantes recebem o número e a informação de que as respostas seguem
	// por e-mail (sem acompanhamento no portal).
	if accountID != "" {
		if account, err := s.store.GetAccountByID(ctx, accountID); err == nil {
			portalURL := strings.TrimRight(s.cfg.PublicURL, "/") + "/#/conta/suporte/" + ticket.ID
			mailSubject, mailBody := mailTicketCreated(account, ticket, portalURL)
			s.sendMailBestEffort(ctx, account.Email, mailSubject, mailBody)
		}
	} else if body.ContactEmail != "" {
		mailSubject, mailBody := mailTicketCreatedContact(body.ContactEmail, ticket)
		s.sendMailBestEffort(ctx, body.ContactEmail, mailSubject, mailBody)
	}
}

// sendMailBestEffort entrega sem derrubar a operação: o ticket persiste mesmo
// que a notificação falhe — falhas ficam registradas para investigação.
func (s *Server) sendMailBestEffort(ctx context.Context, to, subject, body string) {
	if s.emailSender == nil {
		return
	}
	if err := s.emailSender.Send(ctx, to, subject, body); err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.logger.Error("entregar e-mail de ticket", "to", to, "subject", subject, "error", err)
		}
	}
}

func int64ToString(value int64) string {
	return strings.TrimSpace(fmt.Sprintf("%d", value))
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
	if problem := validateSupportRequest(&body, body.Type == "beta-license"); problem != "" {
		writeError(w, http.StatusBadRequest, "invalid_support_request", problem)
		return
	}
	ip := requestIP(r)
	accountID, accountEmail := s.supportAccountContext(r.Context(), r)
	limiterKey := "ip:" + ip
	if accountID != "" {
		limiterKey = "acct:" + accountID
	}
	if !s.supportLimiter.allow(limiterKey, time.Now().UnixMilli()) {
		writeError(w, http.StatusTooManyRequests, "support_rate_limited", "limite de solicitações de suporte atingido; tente novamente em instantes")
		return
	}
	userAgent := strings.TrimSpace(r.UserAgent())
	ticket, _, err := s.createSupportTicket(r.Context(), body, accountID, ip, userAgent)
	if err != nil {
		s.logger.Error("criar ticket de suporte", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "não foi possível registrar a solicitação agora; tente novamente em instantes")
		return
	}
	s.notifyTicketCreated(r.Context(), ticket, body, accountID, accountEmail, ip, userAgent)
	s.audit(r.Context(), stringPtrNull(accountID), "support.ticket_created", "support_ticket", ticket.ID, map[string]any{"public_number": ticket.PublicNumber, "type": ticket.Type}, ip)
	s.logger.Info("ticket de suporte criado", "ticket_id", ticket.ID, "public_number", ticket.PublicNumber, "type", body.Type, "authenticated", accountID != "")
	response := map[string]any{"status": "received", "ticket_number": ticket.PublicNumber}
	if accountID != "" {
		response["ticket_id"] = ticket.ID
	}
	writeJSON(w, http.StatusAccepted, response)
}
