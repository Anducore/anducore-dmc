package httpapi

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

const internalSessionDuration = 8 * time.Hour

type internalLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTPCode string `json:"totp_code"`
}

type internalUserResponse struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	TOTPEnabled bool   `json:"totp_enabled"`
	CanRevoke   bool   `json:"can_revoke"`
	CreatedAt   int64  `json:"created_at"`
}

func newInternalUserResponse(user store.InternalUser) internalUserResponse {
	return internalUserResponse{
		ID:          user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		Role:        user.Role,
		TOTPEnabled: user.TotpEnabled == 1,
		CanRevoke:   internalUserCanOperate(user),
		CreatedAt:   user.CreatedAt,
	}
}

func internalSessionResponse(user store.InternalUser, session store.InternalSession) map[string]any {
	return map[string]any{
		"internal_user":      newInternalUserResponse(user),
		"mfa_verified":       session.MfaVerified == 1,
		"mfa_setup_required": user.TotpEnabled != 1,
		"session_expires_at": session.ExpiresAt,
		"authenticated":      true,
		"admin_area":         true,
		"can_revoke":         internalUserCanOperate(user),
	}
}

func (s *Server) handleInternalLogin(w http.ResponseWriter, r *http.Request) {
	var request internalLoginRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	user, err := s.store.GetInternalUserByEmail(r.Context(), strings.ToLower(strings.TrimSpace(request.Email)))
	if err != nil || user.IsActive != 1 {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "e-mail ou senha inválidos")
		return
	}
	validPassword, err := portalauth.VerifyPassword(request.Password, user.PasswordHash)
	if err != nil || !validPassword {
		s.auditInternal(r.Context(), sql.NullString{String: user.ID, Valid: true}, "admin.auth.login_failed", "internal_user", user.ID, map[string]any{"reason": "invalid_password"}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "e-mail ou senha inválidos")
		return
	}

	mfaVerified := int64(0)
	if user.TotpEnabled == 1 {
		if request.TOTPCode == "" {
			writeError(w, http.StatusUnauthorized, "totp_required", "código MFA obrigatório")
			return
		}
		if !user.TotpSecret.Valid || !portalauth.ValidateTOTP(user.TotpSecret.String, request.TOTPCode) {
			s.auditInternal(r.Context(), sql.NullString{String: user.ID, Valid: true}, "admin.auth.login_failed", "internal_user", user.ID, map[string]any{"reason": "invalid_totp"}, requestIP(r))
			writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido")
			return
		}
		mfaVerified = 1
	}

	sessionID, err := portalauth.NewID("ise")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	token, err := portalauth.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now()
	session := store.InternalSession{
		ID:             sessionID,
		InternalUserID: user.ID,
		TokenHash:      portalauth.HashToken(token),
		MfaVerified:    mfaVerified,
		ExpiresAt:      now.Add(internalSessionDuration).UnixMilli(),
		CreatedAt:      now.UnixMilli(),
		LastUsedAt:     now.UnixMilli(),
		IP:             nullString(requestIP(r)),
		UserAgent:      nullString(r.UserAgent()),
	}
	if err := s.store.CreateInternalSession(r.Context(), session); err != nil {
		s.logger.Error("criar sessão administrativa interna", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.setInternalSessionCookie(w, token, now.Add(internalSessionDuration))
	s.auditInternal(r.Context(), sql.NullString{String: user.ID, Valid: true}, "admin.auth.login_succeeded", "internal_user", user.ID, map[string]any{"mfa_verified": mfaVerified == 1}, requestIP(r))
	writeJSON(w, http.StatusOK, internalSessionResponse(user, session))
}

func (s *Server) handleInternalLogout(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	_ = s.store.DeleteInternalSession(r.Context(), current.Session.ID)
	s.clearInternalSessionCookie(w)
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.auth.logout", "internal_user", current.User.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleInternalSession(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	writeJSON(w, http.StatusOK, internalSessionResponse(current.User, current.Session))
}

func (s *Server) handleInternalMFASetupStart(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	if current.User.TotpEnabled == 1 {
		writeError(w, http.StatusConflict, "mfa_already_enabled", "MFA interno já está habilitado")
		return
	}
	if current.User.TotpSecret.Valid && current.User.TotpSecret.String != "" {
		writeJSON(w, http.StatusOK, map[string]any{"secret": current.User.TotpSecret.String})
		return
	}
	secret, otpauthURL, err := portalauth.NewTOTP(current.User.Email)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.store.SetInternalTOTPSecret(r.Context(), current.User.ID, secret, time.Now().UnixMilli()); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.auth.mfa_setup_started", "internal_user", current.User.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "otpauth_url": otpauthURL})
}

func (s *Server) handleInternalMFASetupVerify(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	var request mfaVerifyRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	user, err := s.store.GetInternalUserByID(r.Context(), current.User.ID)
	if err != nil || !user.TotpSecret.Valid {
		writeError(w, http.StatusConflict, "mfa_setup_not_started", "configuração de MFA interno não iniciada")
		return
	}
	if user.TotpEnabled == 1 {
		writeError(w, http.StatusConflict, "mfa_already_enabled", "MFA interno já está habilitado")
		return
	}
	if !portalauth.ValidateTOTP(user.TotpSecret.String, request.Code) {
		s.auditInternal(r.Context(), sql.NullString{String: user.ID, Valid: true}, "admin.auth.mfa_setup_failed", "internal_user", user.ID, map[string]any{"reason": "invalid_code"}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido")
		return
	}
	now := time.Now().UnixMilli()
	if err := s.store.EnableInternalTOTP(r.Context(), user.ID, now); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	_ = s.store.MarkInternalSessionMFAVerified(r.Context(), current.Session.ID, now)
	s.auditInternal(r.Context(), sql.NullString{String: user.ID, Valid: true}, "admin.auth.mfa_enabled", "internal_user", user.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "totp_enabled": true, "mfa_verified": true})
}

func (s *Server) handleInternalMFAVerifySession(w http.ResponseWriter, r *http.Request) {
	current, _ := currentInternalAuth(r)
	var request mfaVerifyRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if current.User.TotpEnabled != 1 || !current.User.TotpSecret.Valid {
		writeError(w, http.StatusConflict, "mfa_not_enabled", "MFA interno ainda não está habilitado")
		return
	}
	if !portalauth.ValidateTOTP(current.User.TotpSecret.String, request.Code) {
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido")
		return
	}
	if err := s.store.MarkInternalSessionMFAVerified(r.Context(), current.Session.ID, time.Now().UnixMilli()); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mfa_verified": true})
}
