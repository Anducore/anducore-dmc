package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
)

func adminAccountResponse(account store.Account) map[string]any {
	item := map[string]any{
		"id":             account.ID,
		"email":          account.Email,
		"display_name":   account.DisplayName,
		"totp_enabled":   account.TotpEnabled == 1,
		"email_verified": account.EmailVerifiedAt.Valid,
		"is_active":      account.IsActive == 1,
		"created_at":     account.CreatedAt,
		"updated_at":     account.UpdatedAt,
	}
	if account.EmailVerifiedAt.Valid {
		item["email_verified_at"] = account.EmailVerifiedAt.Int64
	}
	return item
}

func adminLicenseResponse(license store.License) map[string]any {
	return map[string]any{
		"id":              license.ID,
		"account_id":      license.AccountID,
		"installation_id": license.InstallationID,
		"plan":            license.Plan,
		"device_limit":    license.DeviceLimit,
		"license_version": license.LicenseVersion,
		"status":          license.Status,
		"issued_at":       license.IssuedAt,
		"expires_at":      license.ExpiresAt,
		"created_at":      license.CreatedAt,
		"updated_at":      license.UpdatedAt,
	}
}

func (s *Server) adminInstallationResponse(r *http.Request, installation store.Installation) (map[string]any, error) {
	freeCapacity, commercialCapacity, totalCapacity, unlimited, _, err := s.installationCapacity(r, installation, time.Now())
	if err != nil {
		return nil, err
	}
	item := map[string]any{
		"id":                  installation.ID,
		"account_id":          installation.AccountID,
		"name":                installation.Name,
		"fingerprint":         installation.Fingerprint,
		"plan":                licensePlanForCapacity(installation, commercialCapacity, unlimited),
		"base_plan":           installation.Plan,
		"device_limit":        totalCapacity,
		"base_device_limit":   installation.DeviceLimit,
		"free_capacity":       freeCapacity,
		"commercial_capacity": commercialCapacity,
		"unlimited":           unlimited,
		"status":              installation.Status,
		"activated_at":        installation.ActivatedAt,
		"last_seen_at":        installation.LastSeenAt,
		"created_at":          installation.CreatedAt,
		"updated_at":          installation.UpdatedAt,
	}
	if installation.PublicURL.Valid {
		item["public_url"] = installation.PublicURL.String
	}
	if installation.ServerVersion.Valid {
		item["server_version"] = installation.ServerVersion.String
	}
	if installation.RevokedAt.Valid {
		item["revoked_at"] = installation.RevokedAt.Int64
	}
	if installation.ReportedDeviceCount.Valid {
		item["reported_device_count"] = installation.ReportedDeviceCount.Int64
	}
	if installation.DevicesReportedAt.Valid {
		item["devices_reported_at"] = installation.DevicesReportedAt.Int64
	}
	licenseRow, err := s.store.GetLatestLicense(r.Context(), installation.ID)
	if err == nil {
		item["latest_license"] = adminLicenseResponse(licenseRow)
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return item, nil
}

func adminAuditEventResponse(event store.AuditEvent) map[string]any {
	var metadata any
	if err := json.Unmarshal([]byte(event.MetadataJSON), &metadata); err != nil {
		metadata = event.MetadataJSON
	}
	item := map[string]any{
		"id":         event.ID,
		"action":     event.Action,
		"metadata":   metadata,
		"created_at": event.CreatedAt,
	}
	if event.ActorAccountID.Valid {
		item["actor_account_id"] = event.ActorAccountID.String
	}
	if event.ActorInternalUserID.Valid {
		item["actor_internal_user_id"] = event.ActorInternalUserID.String
	}
	if event.TargetType.Valid {
		item["target_type"] = event.TargetType.String
	}
	if event.TargetID.Valid {
		item["target_id"] = event.TargetID.String
	}
	if event.IP.Valid {
		item["ip"] = event.IP.String
	}
	return item
}

func adminAuditEventsResponse(events []store.AuditEvent) []map[string]any {
	items := make([]map[string]any, 0, len(events))
	for _, event := range events {
		items = append(items, adminAuditEventResponse(event))
	}
	return items
}

func adminQuery(r *http.Request) string {
	query := r.URL.Query().Get("query")
	if query == "" {
		query = r.URL.Query().Get("q")
	}
	return strings.TrimSpace(query)
}

func (s *Server) handleAdminSearchAccounts(w http.ResponseWriter, r *http.Request) {
	var activeSince int64
	if active := r.URL.Query().Get("active"); active == "1" || active == "true" {
		activeSince = time.Now().AddDate(0, -12, 0).UnixMilli()
	}
	accounts, err := s.store.SearchAccounts(r.Context(), adminQuery(r), activeSince, 25)
	if err != nil {
		s.logger.Error("pesquisar contas no painel interno", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	items := make([]map[string]any, 0, len(accounts))
	for _, account := range accounts {
		item := adminAccountResponse(account)
		installations, err := s.store.ListInstallations(r.Context(), account.ID, 100)
		if err != nil {
			s.logger.Error("contar instalações da conta no painel interno", "account_id", account.ID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		active := 0
		for _, installation := range installations {
			if installation.Status == "active" && !installation.RevokedAt.Valid {
				active++
			}
		}
		item["installation_count"] = len(installations)
		item["active_installation_count"] = active
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": items})
}

func (s *Server) handleAdminSearchInstallations(w http.ResponseWriter, r *http.Request) {
	installations, err := s.store.SearchInstallations(r.Context(), adminQuery(r), 25)
	if err != nil {
		s.logger.Error("pesquisar instalações no painel interno", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	items := make([]map[string]any, 0, len(installations))
	for _, installation := range installations {
		item, err := s.adminInstallationResponse(r, installation)
		if err != nil {
			s.logger.Error("montar resposta de instalação no painel interno", "installation_id", installation.ID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		if account, accountErr := s.store.GetAccountByID(r.Context(), installation.AccountID); accountErr == nil {
			item["account_email"] = account.Email
			item["account_display_name"] = account.DisplayName
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"installations": items})
}

func (s *Server) adminBillingResponses(r *http.Request, accountID string, installationID string) ([]map[string]any, []map[string]any, error) {
	now := time.Now().UnixMilli()
	var subscriptions []store.BillingSubscription
	var err error
	if installationID != "" {
		subscriptions, err = s.store.ListInstallationBillingSubscriptions(r.Context(), installationID)
	} else {
		subscriptions, err = s.store.ListBillingSubscriptions(r.Context(), accountID, 100)
	}
	if err != nil {
		return nil, nil, err
	}
	subscriptionItems := make([]map[string]any, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		subscriptionItems = append(subscriptionItems, billingSubscriptionResponse(subscription, now))
	}

	orders, err := s.store.ListBillingOrders(r.Context(), accountID, 100)
	if err != nil {
		return nil, nil, err
	}
	orderItems := make([]map[string]any, 0, len(orders))
	for _, order := range orders {
		if installationID == "" || order.InstallationID == installationID {
			orderItems = append(orderItems, billingOrderResponse(order))
		}
	}
	return subscriptionItems, orderItems, nil
}

func (s *Server) handleAdminGetAccount(w http.ResponseWriter, r *http.Request) {
	accountID := chi.URLParam(r, "accountID")
	account, err := s.store.GetAccountByID(r.Context(), accountID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "account_not_found", "conta não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar conta no painel interno", "account_id", accountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	installations, err := s.store.ListInstallations(r.Context(), account.ID, 100)
	if err != nil {
		s.logger.Error("listar instalações da conta no painel interno", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	installationItems := make([]map[string]any, 0, len(installations))
	for _, installation := range installations {
		item, err := s.adminInstallationResponse(r, installation)
		if err != nil {
			s.logger.Error("montar instalações da conta no painel interno", "installation_id", installation.ID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		installationItems = append(installationItems, item)
	}
	subscriptions, orders, err := s.adminBillingResponses(r, account.ID, "")
	if err != nil {
		s.logger.Error("consultar billing da conta no painel interno", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	auditEvents, err := s.store.ListAuditEvents(r.Context(), store.AuditEventFilter{AccountID: account.ID, Limit: 100})
	if err != nil {
		s.logger.Error("consultar auditoria da conta no painel interno", "account_id", account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account":       adminAccountResponse(account),
		"installations": installationItems,
		"subscriptions": subscriptions,
		"orders":        orders,
		"audit_events":  adminAuditEventsResponse(auditEvents),
	})
}

func (s *Server) handleAdminGetInstallation(w http.ResponseWriter, r *http.Request) {
	installationID := chi.URLParam(r, "installationID")
	installation, err := s.store.GetInstallationByID(r.Context(), installationID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "installation_not_found", "instalação não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar instalação no painel interno", "installation_id", installationID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	account, err := s.store.GetAccountByID(r.Context(), installation.AccountID)
	if err != nil {
		s.logger.Error("consultar conta da instalação no painel interno", "installation_id", installation.ID, "account_id", installation.AccountID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	installationItem, err := s.adminInstallationResponse(r, installation)
	if err != nil {
		s.logger.Error("montar instalação no painel interno", "installation_id", installation.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	licenses, err := s.store.ListLicenses(r.Context(), installation.ID, 100)
	if err != nil {
		s.logger.Error("listar licenças da instalação no painel interno", "installation_id", installation.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	licenseItems := make([]map[string]any, 0, len(licenses))
	for _, license := range licenses {
		licenseItems = append(licenseItems, adminLicenseResponse(license))
	}
	subscriptions, orders, err := s.adminBillingResponses(r, account.ID, installation.ID)
	if err != nil {
		s.logger.Error("consultar billing da instalação no painel interno", "installation_id", installation.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	auditEvents, err := s.store.ListAuditEvents(r.Context(), store.AuditEventFilter{InstallationID: installation.ID, Limit: 100})
	if err != nil {
		s.logger.Error("consultar auditoria da instalação no painel interno", "installation_id", installation.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"installation":  installationItem,
		"account":       adminAccountResponse(account),
		"licenses":      licenseItems,
		"subscriptions": subscriptions,
		"orders":        orders,
		"audit_events":  adminAuditEventsResponse(auditEvents),
	})
}

type adminRevokeInstallationRequest struct {
	Confirmation string `json:"confirmation"`
	TOTPCode     string `json:"totp_code"`
	Reason       string `json:"reason"`
}

func (s *Server) handleAdminRevokeInstallation(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	installationID := chi.URLParam(r, "installationID")
	if !internalUserCanOperate(current.User) {
		s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.installation.revoke_denied", "installation", installationID, map[string]any{"reason": "missing_operator_role"}, requestIP(r))
		writeError(w, http.StatusForbidden, "permission_denied", "esta operação exige usuário interno com papel operator")
		return
	}
	var request adminRevokeInstallationRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Confirmation = strings.ToUpper(strings.TrimSpace(request.Confirmation))
	request.Reason = strings.TrimSpace(request.Reason)
	if request.Confirmation != "REVOGAR" || len(request.Reason) < 3 || len(request.Reason) > 300 {
		writeError(w, http.StatusBadRequest, "invalid_confirmation", "digite REVOGAR e informe um motivo de 3 a 300 caracteres")
		return
	}
	if !current.User.TotpSecret.Valid || !portalauth.ValidateTOTP(current.User.TotpSecret.String, request.TOTPCode) {
		s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.installation.revoke_denied", "installation", installationID, map[string]any{"reason": "invalid_step_up_totp"}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido para confirmar a revogação")
		return
	}
	installation, err := s.store.GetInstallationByID(r.Context(), installationID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "installation_not_found", "instalação não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar instalação para revogação interna", "installation_id", installationID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	if err := s.store.RevokeInstallation(r.Context(), installation.ID, installation.AccountID, now); errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "installation_not_active", "a instalação já está revogada ou bloqueada")
		return
	} else if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "installation_not_found", "instalação não encontrada")
		return
	} else if err != nil {
		s.logger.Error("revogar instalação pelo painel interno", "installation_id", installation.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.installation.revoked", "installation", installation.ID, map[string]any{"reason": request.Reason, "account_id": installation.AccountID}, requestIP(r))
	if account, accountErr := s.store.GetAccountByID(r.Context(), installation.AccountID); accountErr == nil {
		s.sendInstallationActionNotification(r, account, installation, "revogada pela administração da Anducore", request.Reason)
	} else {
		s.logger.Error("consultar conta para notificar revogação interna", "installation_id", installation.ID, "account_id", installation.AccountID, "error", accountErr)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "installation_id": installation.ID, "status": "revoked", "revoked_at": now})
}
