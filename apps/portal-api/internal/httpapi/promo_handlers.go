package httpapi

import (
	"context"
	"database/sql"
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

// Concessões promocionais por chave (spec §5.4 do portal / §8.5 de
// licenciamento): geradas exclusivamente pela administração interna —
// o texto da chave só é exposto uma vez, na criação — e resgatadas na
// conta comercial autenticada do cliente, que escolhe a instalação
// elegível. A capacidade concedida entra na composição do próximo token
// de licença via installationCapacity; o servidor self-hosted não
// conhece a chave.

const (
	promoMaxKeyBatch                = 100
	promoMaxRedeemDays              = 365
	promoMaxGrantDays               = 1825
	promoRedeemMaxPerAccountPerHour = 10
	promoRedeemMaxGlobalPerHour     = 120
)

func promoKeyStatus(key store.PromoKey, now int64) string {
	switch {
	case key.RevokedAt.Valid:
		return "revoked"
	case key.UseCount >= key.MaxUses:
		return "redeemed"
	case key.RedeemBy <= now:
		return "expired"
	default:
		return "active"
	}
}

func promoKeyResponse(key store.PromoKey, now int64) map[string]any {
	item := map[string]any{
		"id":            key.ID,
		"product_code":  key.ProductCode,
		"unit_quantity": key.UnitQuantity,
		"grant_days":    key.GrantDays,
		"redeem_by":     key.RedeemBy,
		"max_uses":      key.MaxUses,
		"use_count":     key.UseCount,
		"status":        promoKeyStatus(key, now),
		"created_at":    key.CreatedAt,
	}
	if key.Label.Valid {
		item["label"] = key.Label.String
	}
	if key.Reason.Valid {
		item["reason"] = key.Reason.String
	}
	if key.RevokedAt.Valid {
		item["revoked_at"] = key.RevokedAt.Int64
	}
	if key.CreatedBy.Valid {
		item["created_by"] = key.CreatedBy.String
	}
	return item
}

func promoRedemptionResponse(redemption store.PromoRedemption, now int64) map[string]any {
	status := "active"
	switch {
	case redemption.RevokedAt.Valid:
		status = "revoked"
	case redemption.ExpiresAt <= now:
		status = "expired"
	}
	item := map[string]any{
		"id":              redemption.ID,
		"key_id":          redemption.KeyID,
		"installation_id": redemption.InstallationID,
		"product_code":    redemption.ProductCode,
		"capacity":        redemption.Capacity,
		"redeemed_at":     redemption.RedeemedAt,
		"expires_at":      redemption.ExpiresAt,
		"status":          status,
	}
	if redemption.RevokedAt.Valid {
		item["revoked_at"] = redemption.RevokedAt.Int64
	}
	return item
}

func promoProductLabel(productCode string) string {
	if product, ok := billing.FindProduct(productCode); ok {
		return product.Name
	}
	return productCode
}

// adminValidateStepUp aplica a exigência da spec para operações internas
// sensíveis: papel operator, motivo e step-up por código TOTP.
func (s *Server) adminValidateStepUp(w http.ResponseWriter, r *http.Request, current internalAuthContext, action, targetType, targetID, reason, totpCode string) bool {
	if !internalUserCanOperate(current.User) {
		s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, action+"_denied", targetType, targetID, map[string]any{"reason": "missing_operator_role"}, requestIP(r))
		writeError(w, http.StatusForbidden, "permission_denied", "esta operação exige usuário interno com papel operator")
		return false
	}
	if len(reason) < 3 || len(reason) > 300 {
		writeError(w, http.StatusBadRequest, "invalid_reason", "informe um motivo de 3 a 300 caracteres")
		return false
	}
	if !current.User.TotpSecret.Valid || !portalauth.ValidateTOTP(current.User.TotpSecret.String, totpCode) {
		s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, action+"_denied", targetType, targetID, map[string]any{"reason": "invalid_step_up_totp"}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido para confirmar a operação")
		return false
	}
	return true
}

// adminValidatePromoStepUp mantém a assinatura usada pelas rotas de concessões.
func (s *Server) adminValidatePromoStepUp(w http.ResponseWriter, r *http.Request, current internalAuthContext, action, targetID, reason, totpCode string) bool {
	return s.adminValidateStepUp(w, r, current, action, "promo_key", targetID, reason, totpCode)
}

type adminCreatePromoKeysRequest struct {
	ProductCode  string `json:"product_code"`
	UnitQuantity int64  `json:"unit_quantity"`
	GrantDays    int64  `json:"grant_days"`
	RedeemInDays int64  `json:"redeem_in_days"`
	Count        int64  `json:"count"`
	Label        string `json:"label"`
	Reason       string `json:"reason"`
	TOTPCode     string `json:"totp_code"`
}

func (s *Server) handleAdminCreatePromoKeys(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	var request adminCreatePromoKeysRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.ProductCode = strings.ToLower(strings.TrimSpace(request.ProductCode))
	request.Label = strings.TrimSpace(request.Label)
	request.Reason = strings.TrimSpace(request.Reason)

	product, ok := billing.FindProduct(request.ProductCode)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_product", "tipo de capacidade inválido")
		return
	}
	// Concessão ilimitada é unitária por período; demais tipos respeitam a
	// quantidade máxima do catálogo por resgate.
	unitQuantity := request.UnitQuantity
	if product.Code == billing.ProductUnlimited {
		unitQuantity = 1
	} else if unitQuantity < 1 || unitQuantity > product.MaxQuantity {
		writeError(w, http.StatusBadRequest, "invalid_quantity", fmt.Sprintf("quantidade deve estar entre 1 e %d para %s", product.MaxQuantity, product.Name))
		return
	}
	if request.GrantDays < 1 || request.GrantDays > promoMaxGrantDays {
		writeError(w, http.StatusBadRequest, "invalid_grant_days", fmt.Sprintf("validade da concessão deve estar entre 1 e %d dias", promoMaxGrantDays))
		return
	}
	if request.RedeemInDays < 1 || request.RedeemInDays > promoMaxRedeemDays {
		writeError(w, http.StatusBadRequest, "invalid_redeem_days", fmt.Sprintf("prazo para resgate deve estar entre 1 e %d dias", promoMaxRedeemDays))
		return
	}
	count := request.Count
	if count < 1 {
		count = 1
	}
	if count > promoMaxKeyBatch {
		writeError(w, http.StatusBadRequest, "invalid_count", fmt.Sprintf("o lote aceita no máximo %d chaves", promoMaxKeyBatch))
		return
	}
	if len(request.Label) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_label", "rótulo deve ter no máximo 120 caracteres")
		return
	}
	if !s.adminValidatePromoStepUp(w, r, current, "admin.promo_keys.create", "", request.Reason, request.TOTPCode) {
		return
	}

	now := time.Now().UnixMilli()
	redeemBy := time.Now().Add(time.Duration(request.RedeemInDays) * 24 * time.Hour).UnixMilli()
	codes := make([]string, 0, count)
	items := make([]map[string]any, 0, count)
	for index := int64(0); index < count; index++ {
		codeValue, err := portalauth.NewToken()
		if err != nil {
			s.logger.Error("gerar chave promocional", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		keyID, err := portalauth.NewID("pk")
		if err != nil {
			s.logger.Error("gerar ID de chave promocional", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		key := store.PromoKey{
			ID:           keyID,
			CodeHash:     portalauth.HashToken(codeValue),
			ProductCode:  product.Code,
			UnitQuantity: unitQuantity,
			GrantDays:    request.GrantDays,
			RedeemBy:     redeemBy,
			MaxUses:      1,
			CreatedBy:    sql.NullString{String: current.User.ID, Valid: true},
			CreatedAt:    now,
		}
		if request.Label != "" {
			key.Label = sql.NullString{String: request.Label, Valid: true}
		}
		if request.Reason != "" {
			key.Reason = sql.NullString{String: request.Reason, Valid: true}
		}
		if err := s.store.CreatePromoKey(r.Context(), key); err != nil {
			s.logger.Error("gravar chave promocional", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		codes = append(codes, codeValue)
		item := promoKeyResponse(key, now)
		item["code"] = codeValue
		items = append(items, item)
	}
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.promo_keys.created", "promo_key", "", map[string]any{
		"product_code": product.Code, "unit_quantity": unitQuantity, "grant_days": request.GrantDays,
		"redeem_in_days": request.RedeemInDays, "count": count, "reason": request.Reason, "label": request.Label,
	}, requestIP(r))
	// O texto das chaves só aparece nesta resposta — o portal guarda somente o hash.
	writeJSON(w, http.StatusCreated, map[string]any{"keys": items, "codes": codes})
}

func (s *Server) handleAdminListPromoKeys(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	keys, err := s.store.ListPromoKeys(r.Context(), 200)
	if err != nil {
		s.logger.Error("listar chaves promocionais", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	items := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		items = append(items, promoKeyResponse(key, now))
	}
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.promo_keys.listed", "promo_key", "", map[string]any{"count": len(items)}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"keys": items})
}

type adminRevokePromoKeyRequest struct {
	Reason   string `json:"reason"`
	TOTPCode string `json:"totp_code"`
}

func (s *Server) handleAdminRevokePromoKey(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	keyID := chi.URLParam(r, "keyID")
	var request adminRevokePromoKeyRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Reason = strings.TrimSpace(request.Reason)
	if !s.adminValidatePromoStepUp(w, r, current, "admin.promo_keys.revoke", keyID, request.Reason, request.TOTPCode) {
		return
	}
	if err := s.store.RevokePromoKey(r.Context(), keyID, time.Now().UnixMilli()); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "promo_key_not_found", "chave promocional não encontrada")
		return
	} else if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "promo_key_not_revokable", "a chave já está revogada ou foi resgatada")
		return
	} else if err != nil {
		s.logger.Error("revogar chave promocional", "key_id", keyID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.promo_keys.revoked", "promo_key", keyID, map[string]any{"reason": request.Reason}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"status": "revoked"})
}

type redeemPromoKeyRequest struct {
	Code           string `json:"code"`
	InstallationID string `json:"installation_id"`
}

func (s *Server) handleRedeemPromoKey(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var request redeemPromoKeyRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Code = strings.TrimSpace(request.Code)
	request.InstallationID = strings.TrimSpace(request.InstallationID)
	if request.Code == "" || len(request.Code) > 200 || len(request.InstallationID) > 80 || request.InstallationID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "informe a chave promocional e a instalação de destino")
		return
	}
	now := time.Now().UnixMilli()
	if !s.promoRedeemLimiter.allow(current.Account.ID, now) || !s.promoRedeemLimiter.allow(requestIP(r), now) {
		s.audit(r.Context(), nullString(current.Account.ID), "promo_key.redeem_denied", "promo_key", "", map[string]any{"reason": "rate_limited"}, requestIP(r))
		writeError(w, http.StatusTooManyRequests, "promo_redeem_rate_limited", "limite de tentativas de resgate atingido; tente novamente em instantes")
		return
	}
	installation, err := s.store.GetInstallationByID(r.Context(), request.InstallationID)
	if err != nil || installation.AccountID != current.Account.ID {
		s.audit(r.Context(), nullString(current.Account.ID), "promo_key.redeem_denied", "promo_key", "", map[string]any{"reason": "installation_not_eligible"}, requestIP(r))
		writeError(w, http.StatusNotFound, "installation_not_found", "instalação não encontrada na conta")
		return
	}
	codeHash := portalauth.HashToken(request.Code)
	key, err := s.store.GetPromoKeyByHash(r.Context(), codeHash)
	if errors.Is(err, store.ErrNotFound) {
		s.audit(r.Context(), nullString(current.Account.ID), "promo_key.redeem_denied", "promo_key", "", map[string]any{"reason": "unknown_code", "installation_id": installation.ID}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_promo_key", "chave promocional inválida")
		return
	}
	product, ok := billing.FindProduct(key.ProductCode)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	capacity := product.UnitCapacity * key.UnitQuantity
	if product.Code == billing.ProductUnlimited {
		capacity = billing.UnlimitedUnitCapacity
	}
	expiresAt := time.UnixMilli(now).Add(time.Duration(key.GrantDays) * 24 * time.Hour).UnixMilli()
	redemptionID, err := portalauth.NewID("pr")
	if err != nil {
		s.logger.Error("gerar ID de concessão promocional", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	_, redemption, err := s.store.RedeemPromoKey(r.Context(), store.RedeemPromoKeyParams{
		CodeHash:       codeHash,
		AccountID:      current.Account.ID,
		InstallationID: installation.ID,
		Now:            now,
		RedemptionID:   redemptionID,
		ExpiresAt:      expiresAt,
		Capacity:       capacity,
	})
	if errors.Is(err, store.ErrCodeExhausted) {
		s.audit(r.Context(), nullString(current.Account.ID), "promo_key.redeem_denied", "promo_key", key.ID, map[string]any{"reason": "expired_revoked_or_used", "installation_id": installation.ID}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_promo_key", "chave promocional expirada, revogada ou já resgatada")
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "installation_not_eligible", "a instalação selecionada não está ativa na conta")
		return
	}
	if err != nil {
		s.logger.Error("resgatar chave promocional", "key_id", key.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.Account.ID), "promo_key.redeemed", "promo_key", key.ID, map[string]any{
		"installation_id": installation.ID, "product_code": key.ProductCode, "capacity": capacity, "expires_at": expiresAt, "redemption_id": redemption.ID,
	}, requestIP(r))
	go s.notifyPromoRedemption(current.Account, installation, redemption)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "redeemed",
		"grant":           promoRedemptionResponse(redemption, now),
		"benefit":         fmt.Sprintf("%s — capacidade promocional válida até %s", promoProductLabel(key.ProductCode), time.UnixMilli(expiresAt).UTC().Format("2006-01-02")),
		"capacity":        capacity,
		"unlimited":       product.Code == billing.ProductUnlimited,
		"installation_id": installation.ID,
	})
}

func (s *Server) notifyPromoRedemption(account store.Account, installation store.Installation, redemption store.PromoRedemption) {
	subject, body := mailPromoRedemption(account, installation, redemption)
	if err := s.emailSender.Send(context.Background(), account.Email, subject, body); err != nil {
		s.logger.Error("notificar resgate de concessão promocional", "account_id", account.ID, "error", err)
	}
}

func (s *Server) handleListPromoGrants(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	redemptions, err := s.store.ListAccountPromoRedemptions(r.Context(), current.Account.ID, 100)
	if err != nil {
		s.logger.Error("listar concessões promocionais da conta", "account_id", current.Account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	installations, _ := s.store.ListInstallations(r.Context(), current.Account.ID, 200)
	names := make(map[string]string, len(installations))
	for _, installation := range installations {
		names[installation.ID] = installation.Name
	}
	items := make([]map[string]any, 0, len(redemptions))
	for _, redemption := range redemptions {
		item := promoRedemptionResponse(redemption, now)
		item["benefit"] = promoProductLabel(redemption.ProductCode)
		item["unlimited"] = redemption.ProductCode == billing.ProductUnlimited
		item["installation_name"] = names[redemption.InstallationID]
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": items})
}
