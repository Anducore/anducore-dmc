package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

// Endpoints autenticados dos tickets de suporte: o cliente acompanha e
// responde os próprios chamados em #/conta/suporte; uploads de imagem e a
// leitura delas aceitam sessão de cliente ou sessão interna — a validação
// acontece dentro dos handlers porque os dois cookies convivem.

const (
	ticketMaxAttachmentsPerMessage = 4
	ticketMaxAttachmentBytes       = 3 << 20 // 3 MiB por imagem
	ticketUploadsPerKeyPerHour     = 20
	ticketUploadsGlobalPerHour     = 200
)

var ticketAllowedImageMimes = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// resolveAnySession autentica pelos dois esquemas de cookie do portal:
// devolve o usuário interno quando a sessão administrativa é válida ou a
// conta quando a sessão de cliente é válida — nunca ambos.
func (s *Server) resolveAnySession(r *http.Request) (*store.InternalUser, *store.Account) {
	now := time.Now().UnixMilli()
	if cookie, err := r.Cookie(internalSessionCookieName); err == nil && cookie.Value != "" {
		if session, err := s.store.GetInternalSessionByTokenHash(r.Context(), portalauth.HashToken(cookie.Value)); err == nil && session.ExpiresAt > now && session.MfaVerified == 1 {
			if user, err := s.store.GetInternalUserByID(r.Context(), session.InternalUserID); err == nil && user.IsActive == 1 {
				_ = s.store.TouchInternalSession(r.Context(), session.ID, now)
				return &user, nil
			}
		}
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
		if session, err := s.store.GetSessionByTokenHash(r.Context(), portalauth.HashToken(cookie.Value)); err == nil && session.ExpiresAt > now {
			if account, err := s.store.GetAccountByID(r.Context(), session.AccountID); err == nil && account.IsActive == 1 {
				_ = s.store.TouchSession(r.Context(), session.ID, now)
				return nil, &account
			}
		}
	}
	return nil, nil
}

func ticketSummaryJSON(ticket store.SupportTicket, internal bool) map[string]any {
	item := map[string]any{
		"id":               ticket.ID,
		"number":           ticket.PublicNumber,
		"type":             ticket.Type,
		"subject":          ticket.Subject,
		"status":           ticket.Status,
		"created_at":       ticket.CreatedAt,
		"updated_at":       ticket.UpdatedAt,
		"last_activity_at": ticket.LastActivityAt,
	}
	if ticket.ClosedAt.Valid {
		item["closed_at"] = ticket.ClosedAt.Int64
	}
	if internal {
		item["priority"] = ticket.Priority
		if ticket.AccountID.Valid {
			item["account_id"] = ticket.AccountID.String
		}
		if ticket.ContactEmail.Valid {
			item["contact_email"] = ticket.ContactEmail.String
		}
		if ticket.AssignedTo.Valid {
			item["assigned_to"] = ticket.AssignedTo.String
		}
		if ticket.ClosedReason.Valid {
			item["closed_reason"] = ticket.ClosedReason.String
		}
		if ticket.FirstResponseAt.Valid {
			item["first_response_at"] = ticket.FirstResponseAt.Int64
		}
		if ticket.ResolvedAt.Valid {
			item["resolved_at"] = ticket.ResolvedAt.Int64
		}
		if ticket.CreatedIP.Valid {
			item["created_ip"] = ticket.CreatedIP.String
		}
		if ticket.UserAgent.Valid {
			item["user_agent"] = ticket.UserAgent.String
		}
		if ticket.AnonymizedAt.Valid {
			item["anonymized"] = true
		}
	}
	return item
}

func ticketAttachmentJSON(attachment store.SupportAttachment) map[string]any {
	item := map[string]any{
		"id":         attachment.ID,
		"mime":       attachment.Mime,
		"size_bytes": attachment.SizeBytes,
		"url":        "/api/v1/support/attachments/" + attachment.ID,
	}
	if attachment.FileName.Valid {
		item["file_name"] = attachment.FileName.String
	}
	if attachment.MessageID.Valid {
		item["message_id"] = attachment.MessageID.String
	}
	return item
}

func ticketMessageJSON(message store.SupportTicketMessage, authorName string, attachments []store.SupportAttachment, internal bool) map[string]any {
	item := map[string]any{
		"id":          message.ID,
		"author_kind": message.AuthorKind,
		"body":        message.Body,
		"created_at":  message.CreatedAt,
	}
	if authorName != "" {
		item["author_name"] = authorName
	}
	if internal && message.InternalOnly == 1 {
		item["internal_only"] = true
	}
	items := make([]map[string]any, 0, len(attachments))
	for _, attachment := range attachments {
		if attachment.MessageID.Valid && attachment.MessageID.String == message.ID {
			items = append(items, ticketAttachmentJSON(attachment))
		}
	}
	if len(items) > 0 {
		item["attachments"] = items
	}
	return item
}

// messageAuthorName resolve o rótulo do autor exibido na conversa: nome do
// usuário interno (sem expor e-mail), nome da conta ou rótulo de visitante.
func (s *Server) messageAuthorName(r *http.Request, message store.SupportTicketMessage) string {
	switch message.AuthorKind {
	case store.TicketAuthorInternal:
		if message.AuthorInternalUserID.Valid {
			if user, err := s.store.GetInternalUserByID(r.Context(), message.AuthorInternalUserID.String); err == nil {
				return user.DisplayName
			}
		}
		return "Equipe Anducore"
	case store.TicketAuthorCustomer:
		if message.AuthorAccountID.Valid {
			if account, err := s.store.GetAccountByID(r.Context(), message.AuthorAccountID.String); err == nil && account.DisplayName != "" {
				return account.DisplayName
			}
		}
		return "Cliente"
	}
	return ""
}

// loadTicketDetail monta a resposta de detalhe: linha do tempo com anexos por
// mensagem; internal=false filtra notas privadas e campos operacionais.
func (s *Server) loadTicketDetail(r *http.Request, ticket store.SupportTicket, internal bool) (map[string]any, error) {
	messages, err := s.store.ListSupportTicketMessages(r.Context(), ticket.ID, internal)
	if err != nil {
		return nil, err
	}
	attachments, err := s.store.ListSupportTicketAttachments(r.Context(), ticket.ID)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		items = append(items, ticketMessageJSON(message, s.messageAuthorName(r, message), attachments, internal))
	}
	return map[string]any{"ticket": ticketSummaryJSON(ticket, internal), "messages": items}, nil
}

// createTicketMessage persiste a mensagem, vincula anexos do autor e
// atualiza os carimbos/estado do ticket conforme o autor (cliente ou equipe).
// Devolve a mensagem criada e o ticket atualizado.
func (s *Server) createTicketMessage(r *http.Request, ticket store.SupportTicket, authorKind string, account *store.Account, internalUser *store.InternalUser, body string, internalOnly bool, attachmentIDs []string) (store.SupportTicketMessage, store.SupportTicket, error) {
	messageID, err := portalauth.NewID("tmg")
	if err != nil {
		return store.SupportTicketMessage{}, ticket, err
	}
	now := time.Now().UnixMilli()
	message := store.SupportTicketMessage{
		ID:         messageID,
		TicketID:   ticket.ID,
		AuthorKind: authorKind,
		Body:       body,
		CreatedAt:  now,
	}
	if internalOnly {
		message.InternalOnly = 1
	}
	if account != nil {
		message.AuthorAccountID = sql.NullString{String: account.ID, Valid: true}
	}
	if internalUser != nil {
		message.AuthorInternalUserID = sql.NullString{String: internalUser.ID, Valid: true}
	}
	if err := s.store.CreateSupportTicketMessage(r.Context(), message); err != nil {
		return message, ticket, err
	}
	ownerAccount := ""
	if account != nil {
		ownerAccount = account.ID
	}
	ownerInternal := ""
	if internalUser != nil {
		ownerInternal = internalUser.ID
	}
	s.bindMessageAttachments(r.Context(), ticket.ID, message.ID, ownerAccount, ownerInternal, attachmentIDs)

	ticket.LastActivityAt = now
	ticket.UpdatedAt = now
	switch authorKind {
	case store.TicketAuthorCustomer:
		ticket.LastCustomerMessageAt = sql.NullInt64{Int64: now, Valid: true}
		if ticket.Status != store.TicketStatusOpen {
			ticket.Status = store.TicketStatusWaitingSupport
		}
		if ticket.ResolvedAt.Valid {
			// Retorno do cliente reabre o chamado marcado como resolvido.
			ticket.ResolvedAt = sql.NullInt64{}
			s.addSystemTicketMessage(r.Context(), ticket.ID, "Cliente retornou — ticket reaberto.", now)
		}
	case store.TicketAuthorInternal:
		if internalOnly {
			ticket.LastInternalMessageAt = sql.NullInt64{Int64: now, Valid: true}
		} else {
			ticket.LastInternalMessageAt = sql.NullInt64{Int64: now, Valid: true}
			if !ticket.FirstResponseAt.Valid {
				ticket.FirstResponseAt = sql.NullInt64{Int64: now, Valid: true}
			}
			if ticket.Status != store.TicketStatusClosed && ticket.Status != store.TicketStatusResolved {
				ticket.Status = store.TicketStatusWaitingCustomer
			}
		}
	}
	if err := s.store.UpdateSupportTicket(r.Context(), ticket); err != nil {
		return message, ticket, err
	}
	return message, ticket, nil
}

func (s *Server) addSystemTicketMessage(ctx context.Context, ticketID, body string, at int64) {
	id, err := portalauth.NewID("tmg")
	if err != nil {
		return
	}
	_ = s.store.CreateSupportTicketMessage(ctx, store.SupportTicketMessage{
		ID:         id,
		TicketID:   ticketID,
		AuthorKind: store.TicketAuthorSystem,
		Body:       body,
		CreatedAt:  at,
	})
}

// notifyCustomerTicketActivity envia a resposta da equipe ao cliente — para o
// e-mail da conta autenticada (com link) ou para o contato informado em
// ticket anônimo. Notas internas nunca disparam este e-mail.
func (s *Server) notifyCustomerTicketActivity(ctx context.Context, ticket store.SupportTicket, reply string) {
	var recipient, lang, portalURL string
	if ticket.AccountID.Valid {
		account, err := s.store.GetAccountByID(ctx, ticket.AccountID.String)
		if err != nil {
			return
		}
		recipient = account.Email
		lang = accountLanguage(account)
		portalURL = strings.TrimRight(s.cfg.PublicURL, "/") + "/#/conta/suporte/" + ticket.ID
	} else if ticket.ContactEmail.Valid {
		recipient = ticket.ContactEmail.String
		if ticket.Locale.Valid && strings.HasPrefix(ticket.Locale.String, "en") {
			lang = "en"
		}
	}
	if recipient == "" {
		return
	}
	subject, body := mailTicketReply(recipient, lang, ticket, reply, portalURL)
	s.sendMailBestEffort(ctx, recipient, subject, body)
}

// notifySupportTicketActivity avisa a caixa de suporte de nova atividade do
// cliente no chamado (resposta autenticada ou abertura de ticket).
func (s *Server) notifySupportTicketActivity(ctx context.Context, ticket store.SupportTicket, excerpt string) {
	subject := fmt.Sprintf("[Ticket #%d] %s — nova mensagem do cliente", ticket.PublicNumber, ticket.Subject)
	body := fmt.Sprintf("Ticket #%d (%s)\nStatus: %s | Prioridade: %d\n\nNova mensagem do cliente:\n\n%s\n", ticket.PublicNumber, ticket.ID, ticket.Status, ticket.Priority, excerpt)
	s.sendMailBestEffort(ctx, supportMailbox, subject, body)
}

func (s *Server) handleCreateSupportTicket(w http.ResponseWriter, r *http.Request) {
	auth, _ := currentAuth(r)
	var body supportRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Type = strings.ToLower(strings.TrimSpace(body.Type))
	body.Summary = strings.TrimSpace(body.Summary)
	body.Message = strings.TrimSpace(body.Message)
	body.ContactEmail = strings.TrimSpace(body.ContactEmail)
	body.Locale = strings.ToLower(strings.TrimSpace(body.Locale))
	if problem := validateSupportRequest(&body, body.Type == "beta-license" && body.ContactEmail == ""); problem != "" {
		writeError(w, http.StatusBadRequest, "invalid_support_request", problem)
		return
	}
	if !s.supportLimiter.allow("acct:"+auth.Account.ID, time.Now().UnixMilli()) {
		writeError(w, http.StatusTooManyRequests, "support_rate_limited", "limite de solicitações de suporte atingido; tente novamente em instantes")
		return
	}
	ip := requestIP(r)
	ticket, _, err := s.createSupportTicket(r.Context(), body, auth.Account.ID, ip, strings.TrimSpace(r.UserAgent()))
	if err != nil {
		s.logger.Error("criar ticket autenticado", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "não foi possível registrar a solicitação agora; tente novamente em instantes")
		return
	}
	s.notifyTicketCreated(r.Context(), ticket, body, auth.Account.ID, auth.Account.Email, ip, strings.TrimSpace(r.UserAgent()))
	s.audit(r.Context(), sql.NullString{String: auth.Account.ID, Valid: true}, "support.ticket_created", "support_ticket", ticket.ID, map[string]any{"public_number": ticket.PublicNumber, "type": ticket.Type}, ip)
	writeJSON(w, http.StatusCreated, map[string]any{"ticket": ticketSummaryJSON(ticket, false)})
}

func (s *Server) handleListSupportTickets(w http.ResponseWriter, r *http.Request) {
	auth, _ := currentAuth(r)
	tickets, err := s.store.ListSupportTicketsByAccount(r.Context(), auth.Account.ID, 200)
	if err != nil {
		s.logger.Error("listar tickets da conta", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	items := make([]map[string]any, 0, len(tickets))
	for _, ticket := range tickets {
		items = append(items, ticketSummaryJSON(ticket, false))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tickets": items})
}

// loadAccountTicket devolve o chamado quando pertence à conta da sessão.
func (s *Server) loadAccountTicket(w http.ResponseWriter, r *http.Request) (store.SupportTicket, store.Account, bool) {
	auth, _ := currentAuth(r)
	ticketID := chi.URLParam(r, "ticketID")
	ticket, err := s.store.GetSupportTicketByID(r.Context(), ticketID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && (!ticket.AccountID.Valid || ticket.AccountID.String != auth.Account.ID)) {
		writeError(w, http.StatusNotFound, "ticket_not_found", "ticket não encontrado")
		return ticket, auth.Account, false
	}
	if err != nil {
		s.logger.Error("consultar ticket", "ticket_id", ticketID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return ticket, auth.Account, false
	}
	return ticket, auth.Account, true
}

func (s *Server) handleGetSupportTicket(w http.ResponseWriter, r *http.Request) {
	ticket, _, ok := s.loadAccountTicket(w, r)
	if !ok {
		return
	}
	detail, err := s.loadTicketDetail(r, ticket, false)
	if err != nil {
		s.logger.Error("carregar detalhe do ticket", "ticket_id", ticket.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

type ticketMessageRequest struct {
	Body          string   `json:"body"`
	InternalOnly  bool     `json:"internal_only"`
	AttachmentIDs []string `json:"attachment_ids"`
}

func (s *Server) handleCreateTicketMessage(w http.ResponseWriter, r *http.Request) {
	ticket, account, ok := s.loadAccountTicket(w, r)
	if !ok {
		return
	}
	var request ticketMessageRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Body = strings.TrimSpace(request.Body)
	if len(request.Body) < supportReplyMinLen || len(request.Body) > supportMessageMaxLen {
		writeError(w, http.StatusBadRequest, "invalid_message", fmt.Sprintf("a mensagem deve ter entre %d e %d caracteres", supportReplyMinLen, supportMessageMaxLen))
		return
	}
	if ticket.Status == store.TicketStatusClosed {
		writeError(w, http.StatusConflict, "ticket_closed", "este ticket está encerrado — abra uma nova solicitação referenciando o número #"+int64ToString(ticket.PublicNumber))
		return
	}
	message, ticket, err := s.createTicketMessage(r, ticket, store.TicketAuthorCustomer, &account, nil, request.Body, false, request.AttachmentIDs)
	if err != nil {
		s.logger.Error("registrar mensagem do cliente", "ticket_id", ticket.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.notifySupportTicketActivity(r.Context(), ticket, request.Body)
	s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "support.ticket_message", "support_ticket", ticket.ID, map[string]any{"public_number": ticket.PublicNumber}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{"message": ticketMessageJSON(message, account.DisplayName, nil, false), "ticket": ticketSummaryJSON(ticket, false)})
}

func (s *Server) handleCloseTicket(w http.ResponseWriter, r *http.Request) {
	ticket, account, ok := s.loadAccountTicket(w, r)
	if !ok {
		return
	}
	if ticket.Status == store.TicketStatusClosed {
		writeError(w, http.StatusConflict, "ticket_closed", "o ticket já está encerrado")
		return
	}
	now := time.Now().UnixMilli()
	ticket.Status = store.TicketStatusClosed
	ticket.ClosedAt = sql.NullInt64{Int64: now, Valid: true}
	ticket.ClosedReason = sql.NullString{String: "customer", Valid: true}
	ticket.LastActivityAt = now
	ticket.UpdatedAt = now
	if err := s.store.UpdateSupportTicket(r.Context(), ticket); err != nil {
		s.logger.Error("fechar ticket pelo cliente", "ticket_id", ticket.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.addSystemTicketMessage(r.Context(), ticket.ID, "Ticket encerrado pelo cliente.", now)
	s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "support.ticket_closed", "support_ticket", ticket.ID, map[string]any{"public_number": ticket.PublicNumber, "reason": "customer"}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ticket": ticketSummaryJSON(ticket, false)})
}

// handleUploadSupportAttachment recebe imagem crua (corpo binário) colada no
// composer. Exige sessão de cliente ou interna — visitantes anônimos seguem
// sem upload para conter abuso de armazenamento.
func (s *Server) handleUploadSupportAttachment(w http.ResponseWriter, r *http.Request) {
	internalUser, account := s.resolveAnySession(r)
	if internalUser == nil && account == nil {
		writeError(w, http.StatusUnauthorized, "authentication_required", "autenticação obrigatória para enviar imagens")
		return
	}
	ownerKey := ""
	if account != nil {
		ownerKey = "acct:" + account.ID
	} else {
		ownerKey = "int:" + internalUser.ID
	}
	if !s.attachmentLimiter.allow(ownerKey, time.Now().UnixMilli()) {
		writeError(w, http.StatusTooManyRequests, "upload_rate_limited", "limite de envios de imagem atingido; tente novamente em instantes")
		return
	}
	declared := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if _, ok := ticketAllowedImageMimes[declared]; !ok {
		writeError(w, http.StatusBadRequest, "invalid_image", "tipo de imagem não suportado — use PNG, JPEG, WebP ou GIF")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, ticketMaxAttachmentBytes))
	if err != nil || len(data) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_image", fmt.Sprintf("imagem inválida ou acima de %d MB", ticketMaxAttachmentBytes>>20))
		return
	}
	sniffed := http.DetectContentType(data)
	if _, ok := ticketAllowedImageMimes[sniffed]; !ok {
		writeError(w, http.StatusBadRequest, "invalid_image", "o conteúdo enviado não é uma imagem válida")
		return
	}
	id, err := portalauth.NewID("tat")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	attachment := store.SupportAttachment{
		ID:        id,
		Mime:      sniffed,
		SizeBytes: int64(len(data)),
		Data:      data,
		CreatedAt: time.Now().UnixMilli(),
	}
	if account != nil {
		attachment.OwnerAccountID = sql.NullString{String: account.ID, Valid: true}
	} else {
		attachment.InternalUserID = sql.NullString{String: internalUser.ID, Valid: true}
	}
	if err := s.store.CreateSupportAttachment(r.Context(), attachment); err != nil {
		s.logger.Error("registrar anexo de ticket", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"attachment": ticketAttachmentJSON(attachment)})
}

// handleGetSupportAttachment serve a imagem do chamado. Clientes só leem
// anexos do próprio ticket (ou uploads ainda não vinculados de sua autoria);
// a equipe interna lê qualquer anexo vinculado a chamado.
func (s *Server) handleGetSupportAttachment(w http.ResponseWriter, r *http.Request) {
	internalUser, account := s.resolveAnySession(r)
	if internalUser == nil && account == nil {
		writeError(w, http.StatusUnauthorized, "authentication_required", "autenticação obrigatória")
		return
	}
	attachment, err := s.store.GetSupportAttachment(r.Context(), chi.URLParam(r, "attachmentID"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "attachment_not_found", "imagem não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar anexo de ticket", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if account != nil {
		allowed := attachment.OwnerAccountID.Valid && attachment.OwnerAccountID.String == account.ID
		if !allowed && attachment.TicketID.Valid {
			if ticket, ticketErr := s.store.GetSupportTicketByID(r.Context(), attachment.TicketID.String); ticketErr == nil {
				allowed = ticket.AccountID.Valid && ticket.AccountID.String == account.ID
			}
		}
		if !allowed {
			writeError(w, http.StatusNotFound, "attachment_not_found", "imagem não encontrada")
			return
		}
	}
	w.Header().Set("Content-Type", attachment.Mime)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(attachment.Data)
}
