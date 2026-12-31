package httpapi

import (
	"net/http"
	"time"

	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

type mfaVerifyRequest struct {
	Code string `json:"code"`
}

func (s *Server) handleMFASetupStart(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	if current.User.TotpEnabled == 1 {
		writeError(w, http.StatusConflict, "mfa_already_enabled", "MFA já está habilitado")
		return
	}
	if current.User.TotpSecret.Valid && current.User.TotpSecret.String != "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"secret":      current.User.TotpSecret.String,
			"otpauth_url": auth.TOTPURL(current.User.TotpSecret.String, current.User.Username),
		})
		return
	}

	secret, otpauthURL, err := auth.NewTOTP(current.User.Username)
	if err != nil {
		s.logger.Error("gerar TOTP", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.queries.SetTOTPSecret(r.Context(), storegen.SetTOTPSecretParams{
		ID:         current.User.ID,
		TotpSecret: nullString(secret),
		UpdatedAt:  time.Now().UnixMilli(),
	}); err != nil {
		s.logger.Error("salvar segredo TOTP", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	s.audit(r.Context(), nullString(current.User.ID), "auth.mfa_setup_started", "user", current.User.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":      secret,
		"otpauth_url": otpauthURL,
	})
}

func (s *Server) handleMFAVerifySession(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var request mfaVerifyRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if current.User.TotpEnabled != 1 || !current.User.TotpSecret.Valid {
		writeError(w, http.StatusConflict, "mfa_not_enabled", "MFA ainda não está habilitado para este usuário")
		return
	}
	if current.Session.MfaVerified == 1 {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"mfa_verified": true,
		})
		return
	}
	if !auth.ValidateTOTP(current.User.TotpSecret.String, request.Code) {
		s.audit(r.Context(), nullString(current.User.ID), "auth.mfa_session_verification_failed", "user", current.User.ID, map[string]any{"reason": "invalid_code"}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido")
		return
	}

	now := time.Now().UnixMilli()
	if err := s.queries.MarkSessionMFAVerified(r.Context(), storegen.MarkSessionMFAVerifiedParams{
		ID:         current.Session.ID,
		LastUsedAt: now,
	}); err != nil {
		s.logger.Error("marcar sessão MFA", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	s.audit(r.Context(), nullString(current.User.ID), "auth.mfa_session_verified", "user", current.User.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"mfa_verified": true,
	})
}

func (s *Server) handleMFASetupVerify(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var request mfaVerifyRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if current.User.TotpEnabled == 1 {
		writeError(w, http.StatusConflict, "mfa_already_enabled", "MFA já está habilitado")
		return
	}
	user, err := s.queries.GetUserByID(r.Context(), current.User.ID)
	if err != nil || !user.TotpSecret.Valid {
		writeError(w, http.StatusConflict, "mfa_setup_not_started", "configuração de MFA não iniciada")
		return
	}
	if !auth.ValidateTOTP(user.TotpSecret.String, request.Code) {
		s.audit(r.Context(), nullString(user.ID), "auth.mfa_setup_failed", "user", user.ID, map[string]any{"reason": "invalid_code"}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido")
		return
	}

	now := time.Now().UnixMilli()
	if err := s.queries.EnableTOTP(r.Context(), storegen.EnableTOTPParams{
		ID:        user.ID,
		UpdatedAt: now,
	}); err != nil {
		s.logger.Error("habilitar TOTP", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.queries.MarkSessionMFAVerified(r.Context(), storegen.MarkSessionMFAVerifiedParams{
		ID:         current.Session.ID,
		LastUsedAt: now,
	}); err != nil {
		s.logger.Error("marcar sessão MFA", "error", err)
	}

	s.audit(r.Context(), nullString(user.ID), "auth.mfa_enabled", "user", user.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"totp_enabled": true,
	})
}
