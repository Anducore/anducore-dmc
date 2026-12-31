package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/anducore/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
)

// Direitos do titular (spec §10.2): exportação dos dados da conta em JSON
// zipado e exclusão com retenção legal de um ano — a anonimização dos dados
// pessoais acontece na solicitação; pedidos/assinaturas/auditoria ficam até
// retention_until e o purge remove o restante em cascata.

const accountRetentionPeriod = 365 * 24 * time.Hour

func exportJSONFile(zipWriter *zip.Writer, name string, value any) error {
	writer, err := zipWriter.Create(name)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func (s *Server) handleExportAccount(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	account := current.Account
	installations, err := s.store.ListInstallations(r.Context(), account.ID, 500)
	if err != nil {
		s.logger.Error("exportar instalações da conta", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	orders, err := s.store.ListBillingOrders(r.Context(), account.ID, 1000)
	if err != nil {
		s.logger.Error("exportar pedidos da conta", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	subscriptions, err := s.store.ListBillingSubscriptions(r.Context(), account.ID, 1000)
	if err != nil {
		s.logger.Error("exportar assinaturas da conta", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	redemptions, err := s.store.ListAccountPromoRedemptions(r.Context(), account.ID, 1000)
	if err != nil {
		s.logger.Error("exportar concessões da conta", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	auditEvents, err := s.store.ListAuditEvents(r.Context(), store.AuditEventFilter{AccountID: account.ID, Limit: 2000})
	if err != nil {
		s.logger.Error("exportar auditoria da conta", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	activationCodes, err := s.store.ListActivationCodes(r.Context(), account.ID, 1000)
	if err != nil {
		s.logger.Error("exportar códigos de ativação da conta", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	var buffer bytes.Buffer
	zipWriter := zip.NewWriter(&buffer)
	exportedAt := time.Now()
	files := []struct {
		name  string
		value any
	}{
		{"manifest.json", map[string]any{
			"format":      "anducore-account-export",
			"version":     1,
			"exported_at": exportedAt.UnixMilli(),
			"account_id":  account.ID,
			"portal":      strings.TrimRight(s.cfg.PublicURL, "/"),
		}},
		{"account.json", map[string]any{
			"id":                 account.ID,
			"email":              account.Email,
			"display_name":       account.DisplayName,
			"email_verified":     account.EmailVerifiedAt.Valid,
			"totp_enabled":       account.TotpEnabled == 1,
			"preferred_language": account.PreferredLanguage,
			"created_at":         account.CreatedAt,
			"updated_at":         account.UpdatedAt,
		}},
		{"installations.json", installations},
		{"billing_orders.json", orders},
		{"billing_subscriptions.json", subscriptions},
		{"promo_redemptions.json", redemptions},
		{"activation_codes.json", activationCodes},
		{"audit_events.json", auditEvents},
	}
	for _, file := range files {
		if err := exportJSONFile(zipWriter, file.name, file.value); err != nil {
			s.logger.Error("gravar arquivo da exportação", "file", file.name, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
	}
	if err := zipWriter.Close(); err != nil {
		s.logger.Error("finalizar exportação da conta", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(account.ID), "account.exported", "account", account.ID, map[string]any{"bytes": buffer.Len()}, requestIP(r))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=anducore-conta-%s.zip", exportedAt.UTC().Format("2006-01-02")))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", buffer.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buffer.Bytes())
}

type requestAccountDeletionRequest struct {
	Confirmation string `json:"confirmation"`
	TOTPCode     string `json:"totp_code"`
}

func (s *Server) handleRequestAccountDeletion(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	account := current.Account
	if account.DeletionRequestedAt.Valid {
		writeError(w, http.StatusConflict, "deletion_already_requested", "a exclusão desta conta já foi solicitada")
		return
	}
	var request requestAccountDeletionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	// Confirmação textual com o próprio e-mail — o erro mais comum de
	// irreversível é o clique apressado.
	if !strings.EqualFold(strings.TrimSpace(request.Confirmation), account.Email) {
		writeError(w, http.StatusBadRequest, "invalid_confirmation", "digite o e-mail da conta para confirmar a exclusão")
		return
	}
	if !account.TotpSecret.Valid || !portalauth.ValidateTOTP(account.TotpSecret.String, request.TOTPCode) {
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido para confirmar a exclusão da conta")
		return
	}
	// Renovações são canceladas antes da anonimização — nenhuma cobrança
	// futura deve ocorrer para uma conta encerrada; a capacidade paga segue
	// até o fim do período vigente (effective_from=next_billing_period).
	subscriptions, err := s.store.ListBillingSubscriptions(r.Context(), account.ID, 200)
	if err != nil {
		s.logger.Error("listar assinaturas para encerramento de conta", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if s.paymentProviderConfigured() {
		for _, subscription := range subscriptions {
			if subscription.CancelAtPeriodEnd == 1 || subscription.Status == "canceled" {
				continue
			}
			if subscription.Status != "active" && subscription.Status != "trialing" && subscription.Status != "past_due" {
				continue
			}
			if err := s.payments.CancelSubscription(r.Context(), subscription.ProviderSubscriptionID); err != nil {
				s.logger.Error("cancelar assinatura no encerramento de conta", "subscription_id", subscription.ID, "provider_subscription_id", subscription.ProviderSubscriptionID, "error", err)
				continue
			}
			subscription.CancelAtPeriodEnd = 1
			subscription.UpdatedAt = time.Now().UnixMilli()
			_ = s.store.UpsertBillingSubscription(r.Context(), subscription)
		}
	}
	now := time.Now().UnixMilli()
	retentionUntil := time.Now().Add(accountRetentionPeriod).UnixMilli()
	// E-mail de confirmação sai antes da anonimização trocar o endereço.
	if s.emailSender != nil {
		subject, body := mailAccountDeletionRequested(account, time.UnixMilli(retentionUntil).UTC().Format("2006-01-02"))
		if err := s.emailSender.Send(r.Context(), account.Email, subject, body); err != nil {
			s.logger.Error("enviar confirmação de encerramento de conta", "account_id", account.ID, "error", err)
		}
	}
	tombstoneEmail := fmt.Sprintf("deleted-%s@accounts.deleted.anducore.invalid", account.ID)
	if err := s.store.MarkAccountDeletionRequested(r.Context(), account.ID, tombstoneEmail, now, retentionUntil); errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "deletion_already_requested", "a exclusão desta conta já foi solicitada")
		return
	} else if err != nil {
		s.logger.Error("registrar encerramento de conta", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(account.ID), "account.deletion_requested", "account", account.ID, map[string]any{"retention_until": retentionUntil}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deletion_requested_at": now, "retention_until": retentionUntil})
}
