package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/billing"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

// Painel interno da Etapa 2 (escopo decidido): métricas comerciais agregadas,
// notas de suporte, sinais de abuso e reprocessamento operacional de webhooks.
// Administração de usuários internos fica fora deste escopo — segue no CLI.

// handleAdminMetrics devolve os contadores agregados do portal mais uma
// estimativa de receita recorrente mensal (MRR) calculada a partir das
// assinaturas ativas pelo catálogo — não é dado fiscal, é telemetria.
func (s *Server) handleAdminMetrics(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UnixMilli()
	metrics, err := s.store.AdminCommercialMetrics(r.Context(), now)
	if err != nil {
		s.logger.Error("agregar métricas comerciais", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	mrrCents := int64(0)
	activeSubs, err := s.store.ListBillingSubscriptionsByStatus(r.Context(), []string{"active", "trialing"}, 10000)
	if err != nil {
		s.logger.Error("listar assinaturas para MRR", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	for _, subscription := range activeSubs {
		amount := subscriptionRecurringAmount(subscription.ProductCode, subscription.BillingCycle, subscription.Quantity)
		if subscription.BillingCycle == billing.CycleAnnual {
			amount /= 12
		}
		mrrCents += amount
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"accounts_total":              metrics.AccountsTotal,
		"accounts_verified":           metrics.AccountsVerified,
		"accounts_new_30d":            metrics.AccountsNew30d,
		"installations_total":         metrics.InstallationsTotal,
		"installations_active":        metrics.InstallationsActive,
		"subscriptions_active":        metrics.SubscriptionsActive,
		"subscriptions_past_due":      metrics.SubscriptionsPastDue,
		"subscriptions_canceling":     metrics.SubscriptionsCanceling,
		"capacity_commercial":         metrics.CapacityCommercial,
		"orders_completed_30d":        metrics.OrdersCompleted30d,
		"revenue_completed_30d_cents": metrics.RevenueCompleted30dCents,
		"promo_grants_active":         metrics.PromoGrantsActive,
		"deletions_pending":           metrics.DeletionsPending,
		"mrr_cents_estimate":          mrrCents,
		"currency":                    "USD",
	})
}

// abuseSignalFlags traduz os contadores agregados em sinais operacionais
// heurísticos — são triagem para olho humano, não regras de bloqueio.
func abuseSignalFlags(row store.AbuseSignalRow) []string {
	signals := make([]string, 0, 4)
	if row.PastDueSubs > 0 {
		signals = append(signals, "past_due")
	}
	if row.PromoRedemptions30d >= 3 {
		signals = append(signals, "promo_redemption_burst")
	}
	if row.AuditDenied30d >= 10 {
		signals = append(signals, "denied_operation_burst")
	}
	if row.InstallationsRevoked >= 2 {
		signals = append(signals, "multiple_revoked_installations")
	}
	if row.InstallationsActive > 20 {
		signals = append(signals, "unusual_installation_count")
	}
	return signals
}

func (s *Server) handleAdminAbuseSignals(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.AdminAbuseSignals(r.Context(), time.Now().UnixMilli())
	if err != nil {
		s.logger.Error("agregar sinais de abuso", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	items := make([]map[string]any, 0)
	for _, row := range rows {
		signals := abuseSignalFlags(row)
		if len(signals) == 0 {
			continue
		}
		items = append(items, map[string]any{
			"account_id":            row.AccountID,
			"email":                 row.Email,
			"installations_active":  row.InstallationsActive,
			"installations_revoked": row.InstallationsRevoked,
			"orders_30d":            row.Orders30d,
			"past_due_subs":         row.PastDueSubs,
			"promo_redemptions_30d": row.PromoRedemptions30d,
			"audit_denied_30d":      row.AuditDenied30d,
			"signals":               signals,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts_flagged": len(items), "accounts_scanned": len(rows), "items": items})
}

func supportNoteResponse(note store.SupportNote, authorEmail string) map[string]any {
	item := map[string]any{
		"id":               note.ID,
		"account_id":       note.AccountID,
		"note":             note.Note,
		"created_at":       note.CreatedAt,
		"internal_user_id": note.InternalUserID,
	}
	if note.InstallationID.Valid {
		item["installation_id"] = note.InstallationID.String
	}
	if authorEmail != "" {
		item["author_email"] = authorEmail
	}
	return item
}

func (s *Server) handleAdminListSupportNotes(w http.ResponseWriter, r *http.Request) {
	accountID := chi.URLParam(r, "accountID")
	if _, err := s.store.GetAccountByID(r.Context(), accountID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "account_not_found", "conta não encontrada")
		return
	} else if err != nil {
		s.logger.Error("consultar conta para notas de suporte", "account_id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	notes, err := s.store.ListSupportNotes(r.Context(), accountID, 200)
	if err != nil {
		s.logger.Error("listar notas de suporte", "account_id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	items := make([]map[string]any, 0, len(notes))
	for _, note := range notes {
		author := ""
		if user, userErr := s.store.GetInternalUserByID(r.Context(), note.InternalUserID); userErr == nil {
			author = user.Email
		}
		items = append(items, supportNoteResponse(note, author))
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": items})
}

type adminCreateSupportNoteRequest struct {
	InstallationID string `json:"installation_id"`
	Note           string `json:"note"`
}

func (s *Server) handleAdminCreateSupportNote(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	accountID := chi.URLParam(r, "accountID")
	if !internalUserCanOperate(current.User) {
		writeError(w, http.StatusForbidden, "permission_denied", "registrar notas de suporte exige usuário interno com papel operator")
		return
	}
	var request adminCreateSupportNoteRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Note = strings.TrimSpace(request.Note)
	request.InstallationID = strings.TrimSpace(request.InstallationID)
	if len(request.Note) < 3 || len(request.Note) > 2000 {
		writeError(w, http.StatusBadRequest, "invalid_note", "a nota deve ter entre 3 e 2000 caracteres")
		return
	}
	if _, err := s.store.GetAccountByID(r.Context(), accountID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "account_not_found", "conta não encontrada")
		return
	} else if err != nil {
		s.logger.Error("consultar conta para nota de suporte", "account_id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	var installationID sql.NullString
	if request.InstallationID != "" {
		installation, err := s.store.GetInstallationByID(r.Context(), request.InstallationID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && installation.AccountID != accountID) {
			writeError(w, http.StatusNotFound, "installation_not_found", "instalação não encontrada na conta")
			return
		}
		if err != nil {
			s.logger.Error("consultar instalação para nota de suporte", "installation_id", request.InstallationID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		installationID = sql.NullString{String: installation.ID, Valid: true}
	}
	noteID, err := portalauth.NewID("snt")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	note := store.SupportNote{
		ID:             noteID,
		AccountID:      accountID,
		InstallationID: installationID,
		InternalUserID: current.User.ID,
		Note:           request.Note,
		CreatedAt:      time.Now().UnixMilli(),
	}
	if err := s.store.CreateSupportNote(r.Context(), note); err != nil {
		s.logger.Error("registrar nota de suporte", "account_id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.support_note.created", "account", accountID, map[string]any{"note_id": note.ID, "installation_id": request.InstallationID}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{"note": supportNoteResponse(note, current.User.Email)})
}

func adminWebhookEventResponse(event store.BillingWebhookEvent) map[string]any {
	item := map[string]any{
		"event_id":   event.EventID,
		"event_type": event.EventType,
		"processed":  event.ProcessedAt.Valid,
		"created_at": event.CreatedAt,
	}
	if event.NotificationID.Valid {
		item["notification_id"] = event.NotificationID.String
	}
	if event.OccurredAt.Valid {
		item["occurred_at"] = event.OccurredAt.Int64
	}
	if event.ProcessedAt.Valid {
		item["processed_at"] = event.ProcessedAt.Int64
	}
	if event.ProcessingError.Valid {
		item["processing_error"] = event.ProcessingError.String
	}
	return item
}

func (s *Server) handleAdminListWebhookEvents(w http.ResponseWriter, r *http.Request) {
	unprocessedOnly := r.URL.Query().Get("unprocessed") == "1" || r.URL.Query().Get("unprocessed") == "true"
	events, err := s.store.ListBillingWebhookEvents(r.Context(), unprocessedOnly, 100)
	if err != nil {
		s.logger.Error("listar eventos de webhook", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	items := make([]map[string]any, 0, len(events))
	for _, event := range events {
		items = append(items, adminWebhookEventResponse(event))
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": items})
}

type adminReprocessWebhookRequest struct {
	Reason   string `json:"reason"`
	TOTPCode string `json:"totp_code"`
}

// handleAdminReprocessWebhook reexecuta o processamento de um evento Paddle
// já armazenado — para eventos não processados ou que falharam. O processador
// é idempotente (dedup por event_id, marca temporal e reconciliação).
func (s *Server) handleAdminReprocessWebhook(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	eventID := chi.URLParam(r, "eventID")
	var request adminReprocessWebhookRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Reason = strings.TrimSpace(request.Reason)
	if !s.adminValidateStepUp(w, r, current, "admin.webhook.reprocess", "webhook_event", eventID, request.Reason, request.TOTPCode) {
		return
	}
	event, err := s.store.GetBillingWebhookEvent(r.Context(), eventID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "webhook_event_not_found", "evento de webhook não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar evento de webhook para reprocessamento", "event_id", eventID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	var envelope paddleWebhookEnvelope
	if err := json.Unmarshal([]byte(event.PayloadJSON), &envelope); err != nil || envelope.EventID == "" || envelope.EventType == "" {
		s.logger.Error("payload de webhook armazenado inválido", "event_id", eventID, "error", err)
		writeError(w, http.StatusUnprocessableEntity, "invalid_stored_payload", "o payload armazenado não é um envelope Paddle válido")
		return
	}
	if err := s.processPaddleWebhook(r.Context(), requestIP(r), envelope); err != nil {
		s.logger.Error("reprocessar webhook Paddle", "event_id", eventID, "event_type", envelope.EventType, "error", err)
		_ = s.store.MarkBillingWebhookEventProcessed(r.Context(), eventID, fmt.Sprintf("reprocessamento: %v", err), time.Now().UnixMilli())
		writeError(w, http.StatusBadGateway, "webhook_processing_failed", "o reprocessamento falhou; o erro foi registrado no evento")
		return
	}
	if err := s.store.MarkBillingWebhookEventProcessed(r.Context(), eventID, "", time.Now().UnixMilli()); err != nil {
		s.logger.Error("marcar webhook reprocessado", "event_id", eventID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.webhook.reprocessed", "webhook_event", eventID, map[string]any{"reason": request.Reason, "event_type": envelope.EventType}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "event": adminWebhookEventResponse(event)})
}
