package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
)

// Painel interno de tickets: fila priorizada, conversa completa (incluindo
// notas internas), triagem de status/prioridade/responsável e estatísticas.
// Responder, alterar workflow e registrar notas exige papel operator;
// viewer apenas consulta.

var ticketValidStatuses = map[string]bool{
	store.TicketStatusOpen:            true,
	store.TicketStatusInProgress:      true,
	store.TicketStatusWaitingCustomer: true,
	store.TicketStatusWaitingSupport:  true,
	store.TicketStatusResolved:        true,
	store.TicketStatusClosed:          true,
}

// adminTicketItem adiciona os dados da conta à linha da fila — útil para
// triagem sem abrir o ticket.
func (s *Server) adminTicketItem(r *http.Request, ticket store.SupportTicket) map[string]any {
	item := ticketSummaryJSON(ticket, true)
	if ticket.AccountID.Valid {
		if account, err := s.store.GetAccountByID(r.Context(), ticket.AccountID.String); err == nil {
			item["account_email"] = account.Email
			item["account_name"] = account.DisplayName
		}
	}
	if ticket.AssignedTo.Valid {
		if user, err := s.store.GetInternalUserByID(r.Context(), ticket.AssignedTo.String); err == nil {
			item["assigned_to_email"] = user.Email
		}
	}
	return item
}

func (s *Server) handleAdminListSupportTickets(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filter := store.SupportTicketFilter{
		Status: strings.TrimSpace(query.Get("status")),
		Query:  strings.TrimSpace(query.Get("query")),
		Limit:  200,
	}
	if filter.Status != "" && filter.Status != "all" && !ticketValidStatuses[filter.Status] {
		writeError(w, http.StatusBadRequest, "invalid_status", "status de filtro inválido")
		return
	}
	if raw := strings.TrimSpace(query.Get("priority")); raw != "" {
		priority, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || priority < store.TicketPriorityCritical || priority > store.TicketPrioritySuggestion {
			writeError(w, http.StatusBadRequest, "invalid_priority", "prioridade deve estar entre 1 e 5")
			return
		}
		filter.Priority = priority
	}
	tickets, err := s.store.AdminListSupportTickets(r.Context(), filter)
	if err != nil {
		s.logger.Error("listar tickets no painel interno", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	items := make([]map[string]any, 0, len(tickets))
	for _, ticket := range tickets {
		items = append(items, s.adminTicketItem(r, ticket))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tickets": items})
}

func (s *Server) loadAdminTicket(w http.ResponseWriter, r *http.Request) (store.SupportTicket, bool) {
	ticket, err := s.store.GetSupportTicketByID(r.Context(), chi.URLParam(r, "ticketID"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "ticket_not_found", "ticket não encontrado")
		return ticket, false
	}
	if err != nil {
		s.logger.Error("consultar ticket no painel interno", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return ticket, false
	}
	return ticket, true
}

func (s *Server) handleAdminGetSupportTicket(w http.ResponseWriter, r *http.Request) {
	ticket, ok := s.loadAdminTicket(w, r)
	if !ok {
		return
	}
	detail, err := s.loadTicketDetail(r, ticket, true)
	if err != nil {
		s.logger.Error("carregar detalhe interno do ticket", "ticket_id", ticket.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if ticket.AssignedTo.Valid {
		if ticketItem, ok := detail["ticket"].(map[string]any); ok {
			if user, err := s.store.GetInternalUserByID(r.Context(), ticket.AssignedTo.String); err == nil {
				ticketItem["assigned_to_email"] = user.Email
			}
		}
	}
	if ticket.AccountID.Valid {
		if account, err := s.store.GetAccountByID(r.Context(), ticket.AccountID.String); err == nil {
			detail["account"] = map[string]any{"id": account.ID, "email": account.Email, "display_name": account.DisplayName}
		}
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleAdminCreateTicketMessage(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	if !internalUserCanOperate(current.User) {
		writeError(w, http.StatusForbidden, "permission_denied", "responder tickets exige usuário interno com papel operator")
		return
	}
	ticket, ok := s.loadAdminTicket(w, r)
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
		writeError(w, http.StatusConflict, "ticket_closed", "o ticket está encerrado — reabra-o antes de responder")
		return
	}
	message, ticket, err := s.createTicketMessage(r, ticket, store.TicketAuthorInternal, nil, &current.User, request.Body, request.InternalOnly, request.AttachmentIDs)
	if err != nil {
		s.logger.Error("registrar resposta interna", "ticket_id", ticket.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if !request.InternalOnly {
		s.notifyCustomerTicketActivity(r.Context(), ticket, request.Body)
	}
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.support_ticket.message", "support_ticket", ticket.ID, map[string]any{"public_number": ticket.PublicNumber, "internal_only": request.InternalOnly}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{"message": ticketMessageJSON(message, current.User.DisplayName, nil, true), "ticket": s.adminTicketItem(r, ticket)})
}

type adminTicketUpdateRequest struct {
	Status     *string `json:"status"`
	Priority   *int64  `json:"priority"`
	AssignedTo *string `json:"assigned_to"`
}

func (s *Server) handleAdminUpdateTicket(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	if !internalUserCanOperate(current.User) {
		writeError(w, http.StatusForbidden, "permission_denied", "alterar tickets exige usuário interno com papel operator")
		return
	}
	ticket, ok := s.loadAdminTicket(w, r)
	if !ok {
		return
	}
	var request adminTicketUpdateRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	now := time.Now().UnixMilli()
	previousStatus := ticket.Status

	if request.Status != nil {
		status := strings.TrimSpace(*request.Status)
		if !ticketValidStatuses[status] {
			writeError(w, http.StatusBadRequest, "invalid_status", "status inválido")
			return
		}
		ticket.Status = status
	}
	if request.Priority != nil {
		if *request.Priority < store.TicketPriorityCritical || *request.Priority > store.TicketPrioritySuggestion {
			writeError(w, http.StatusBadRequest, "invalid_priority", "prioridade deve estar entre 1 e 5")
			return
		}
		ticket.Priority = *request.Priority
	}
	if request.AssignedTo != nil {
		assignee := strings.TrimSpace(*request.AssignedTo)
		if assignee == "" {
			ticket.AssignedTo = sql.NullString{}
		} else {
			user, err := s.store.GetInternalUserByID(r.Context(), assignee)
			if err != nil || user.IsActive != 1 {
				writeError(w, http.StatusBadRequest, "invalid_assignee", "usuário interno responsável inválido")
				return
			}
			ticket.AssignedTo = sql.NullString{String: user.ID, Valid: true}
		}
	}

	// Carimbos do workflow: resolved_at marca a última resolução; closed_at +
	// reason registram o encerramento; reabrir limpa os campos de encerramento.
	switch ticket.Status {
	case store.TicketStatusResolved:
		if previousStatus != store.TicketStatusResolved {
			ticket.ResolvedAt = sql.NullInt64{Int64: now, Valid: true}
		}
		ticket.ClosedAt = sql.NullInt64{}
		ticket.ClosedReason = sql.NullString{}
	case store.TicketStatusClosed:
		if previousStatus != store.TicketStatusClosed {
			ticket.ClosedAt = sql.NullInt64{Int64: now, Valid: true}
			ticket.ClosedReason = sql.NullString{String: "support", Valid: true}
		}
	default:
		ticket.ResolvedAt = sql.NullInt64{}
		ticket.ClosedAt = sql.NullInt64{}
		ticket.ClosedReason = sql.NullString{}
	}
	ticket.LastActivityAt = now
	ticket.UpdatedAt = now
	if err := s.store.UpdateSupportTicket(r.Context(), ticket); err != nil {
		s.logger.Error("atualizar workflow do ticket", "ticket_id", ticket.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	if previousStatus != ticket.Status {
		switch {
		case ticket.Status == store.TicketStatusResolved:
			s.addSystemTicketMessage(r.Context(), ticket.ID, "Ticket marcado como resolvido pela equipe.", now)
		case ticket.Status == store.TicketStatusClosed:
			s.addSystemTicketMessage(r.Context(), ticket.ID, "Ticket encerrado pela equipe.", now)
		case previousStatus == store.TicketStatusClosed || previousStatus == store.TicketStatusResolved:
			s.addSystemTicketMessage(r.Context(), ticket.ID, "Ticket reaberto pela equipe.", now)
		}
		if ticket.Status == store.TicketStatusResolved || ticket.Status == store.TicketStatusClosed {
			s.notifyCustomerTicketStatus(r.Context(), ticket)
		}
	}
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.support_ticket.updated", "support_ticket", ticket.ID, map[string]any{
		"public_number": ticket.PublicNumber,
		"status_from":   previousStatus,
		"status_to":     ticket.Status,
		"priority":      ticket.Priority,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ticket": s.adminTicketItem(r, ticket)})
}

// notifyCustomerTicketStatus avisa o cliente de resolução/encerramento sem
// mensagem associada — o e-mail traz o link para acompanhar ou reabrir.
func (s *Server) notifyCustomerTicketStatus(ctx context.Context, ticket store.SupportTicket) {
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
	subject, body := mailTicketStatusChanged(recipient, lang, ticket, portalURL)
	s.sendMailBestEffort(ctx, recipient, subject, body)
}

func (s *Server) handleAdminSupportStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.AdminSupportTicketStats(r.Context(), time.Now().UnixMilli())
	if err != nil {
		s.logger.Error("agregar estatísticas de tickets", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total":                 stats.Total,
		"by_status":             stats.ByStatus,
		"active_by_priority":    stats.ActiveByPriority,
		"opened_30d":            stats.Opened30d,
		"closed_30d":            stats.Closed30d,
		"avg_first_response_ms": stats.AvgFirstResponseMs,
		"oldest_active_seconds": stats.OldestActiveSeconds,
	})
}
