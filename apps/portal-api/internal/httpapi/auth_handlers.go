package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

const sessionDuration = 12 * time.Hour

type signupRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	var request signupRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Email = strings.ToLower(strings.TrimSpace(request.Email))
	request.DisplayName = strings.TrimSpace(request.DisplayName)
	if request.Email == "" || !strings.Contains(request.Email, "@") || len(request.Email) > 254 || request.DisplayName == "" || len(request.DisplayName) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_request", "dados da conta inválidos")
		return
	}
	passwordHash, err := portalauth.HashPassword(request.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_password", err.Error())
		return
	}
	id, err := portalauth.NewID("acc")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	account := store.Account{
		ID:           id,
		Email:        request.Email,
		DisplayName:  request.DisplayName,
		PasswordHash: passwordHash,
		IsActive:     1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.store.CreateAccount(r.Context(), account); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "account_exists", "já existe uma conta com este e-mail")
			return
		}
		s.logger.Error("criar conta comercial", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "account.created", "account", account.ID, nil, requestIP(r))
	s.sendEmailVerification(r, account)
	writeJSON(w, http.StatusCreated, map[string]any{"account": newAccountResponse(account), "email_verification_required": true})
}

type loginRequest struct {
	Email        string `json:"email"`
	Password     string `json:"password"`
	TOTPCode     string `json:"totp_code"`
	TrustBrowser bool   `json:"trust_browser"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	account, err := s.store.GetAccountByEmail(r.Context(), strings.ToLower(strings.TrimSpace(request.Email)))
	if err != nil || account.IsActive != 1 {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "e-mail ou senha inválidos")
		return
	}
	validPassword, err := portalauth.VerifyPassword(request.Password, account.PasswordHash)
	if err != nil || !validPassword {
		s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "auth.login_failed", "account", account.ID, map[string]any{"reason": "invalid_password"}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "e-mail ou senha inválidos")
		return
	}

	mfaVerified := int64(0)
	mfaMethod := "none"
	trustedBrowserValid := false
	totpValidated := false
	if account.TotpEnabled == 1 {
		trustedBrowserValid = s.hasValidTrustedBrowser(r, account.ID, time.Now().UnixMilli())
		if !trustedBrowserValid {
			if request.TOTPCode == "" {
				writeError(w, http.StatusUnauthorized, "totp_required", "código MFA obrigatório")
				return
			}
			if !account.TotpSecret.Valid || !portalauth.ValidateTOTP(account.TotpSecret.String, request.TOTPCode) {
				s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "auth.login_failed", "account", account.ID, map[string]any{"reason": "invalid_totp"}, requestIP(r))
				writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido")
				return
			}
			totpValidated = true
		}
		mfaVerified = 1
		if trustedBrowserValid {
			mfaMethod = "trusted_browser"
		} else {
			mfaMethod = "totp"
		}
	}

	sessionID, err := portalauth.NewID("ses")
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
	session := store.Session{
		ID:          sessionID,
		AccountID:   account.ID,
		TokenHash:   portalauth.HashToken(token),
		MfaVerified: mfaVerified,
		ExpiresAt:   now.Add(sessionDuration).UnixMilli(),
		CreatedAt:   now.UnixMilli(),
		LastUsedAt:  now.UnixMilli(),
		IP:          nullString(requestIP(r)),
		UserAgent:   nullString(r.UserAgent()),
	}
	if err := s.store.CreateSession(r.Context(), session); err != nil {
		s.logger.Error("criar sessão do portal", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.setSessionCookie(w, token, now.Add(sessionDuration))
	// Limpeza oportunista no caminho quente do login — navegadores confiáveis
	// expirados não acumulam.
	_ = s.store.DeleteExpiredTrustedBrowsers(r.Context(), now.UnixMilli())
	// O dispositivo só é marcado como confiável quando o MFA foi efetivamente
	// validado por TOTP neste login — nunca criamos confiança a partir de
	// outro cookie de confiança.
	if request.TrustBrowser && account.TotpEnabled == 1 && totpValidated && !trustedBrowserValid {
		browserToken, browserExpiresAt, err := s.createTrustedBrowser(r, account.ID, now)
		if err != nil {
			s.logger.Error("registrar navegador confiável", "account_id", account.ID, "error", err)
		} else {
			s.setTrustedBrowserCookie(w, browserToken, browserExpiresAt)
			s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "auth.trusted_browser_created", "account", account.ID, nil, requestIP(r))
		}
	}
	s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "auth.login_succeeded", "account", account.ID, map[string]any{"mfa_verified": mfaVerified == 1, "mfa_method": mfaMethod}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"account":            newAccountResponse(account),
		"mfa_verified":       mfaVerified == 1,
		"mfa_setup_required": account.TotpEnabled != 1,
		"session_expires_at": session.ExpiresAt,
		"account_id":         account.ID,
		"authenticated":      true,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	_ = s.store.DeleteSession(r.Context(), current.Session.ID)
	s.clearSessionCookie(w)
	s.audit(r.Context(), sql.NullString{String: current.Account.ID, Valid: true}, "auth.logout", "account", current.Account.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"account":            newAccountResponse(current.Account),
		"mfa_verified":       current.Session.MfaVerified == 1,
		"mfa_setup_required": current.Account.TotpEnabled != 1,
		"session_expires_at": current.Session.ExpiresAt,
	})
}

type accountResponse struct {
	ID                string `json:"id"`
	Email             string `json:"email"`
	DisplayName       string `json:"display_name"`
	TOTPEnabled       bool   `json:"totp_enabled"`
	EmailVerified     bool   `json:"email_verified"`
	EmailVerifiedAt   int64  `json:"email_verified_at,omitempty"`
	PreferredLanguage string `json:"preferred_language"`
	CreatedAt         int64  `json:"created_at"`
}

func newAccountResponse(account store.Account) accountResponse {
	language := account.PreferredLanguage
	if language == "" {
		language = "pt-BR"
	}
	response := accountResponse{ID: account.ID, Email: account.Email, DisplayName: account.DisplayName, TOTPEnabled: account.TotpEnabled == 1, EmailVerified: account.EmailVerifiedAt.Valid, PreferredLanguage: language, CreatedAt: account.CreatedAt}
	if account.EmailVerifiedAt.Valid {
		response.EmailVerifiedAt = account.EmailVerifiedAt.Int64
	}
	return response
}

func (s *Server) handleAccountMe(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	writeJSON(w, http.StatusOK, map[string]any{"account": newAccountResponse(current.Account)})
}

type updateAccountLanguageRequest struct {
	PreferredLanguage string `json:"preferred_language"`
}

func (s *Server) handleUpdateAccountLanguage(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var request updateAccountLanguageRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	language := strings.TrimSpace(request.PreferredLanguage)
	if language != "pt-BR" && language != "en" {
		writeError(w, http.StatusBadRequest, "invalid_language", "idioma deve ser pt-BR ou en")
		return
	}
	if err := s.store.SetAccountLanguage(r.Context(), current.Account.ID, language, time.Now().UnixMilli()); err != nil {
		s.logger.Error("atualizar idioma da conta", "account_id", current.Account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if language != current.Account.PreferredLanguage {
		s.audit(r.Context(), sql.NullString{String: current.Account.ID, Valid: true}, "account.language_updated", "account", current.Account.ID, map[string]any{"language": language}, requestIP(r))
	}
	updated := current.Account
	updated.PreferredLanguage = language
	writeJSON(w, http.StatusOK, map[string]any{"account": newAccountResponse(updated)})
}

type mfaVerifyRequest struct {
	Code string `json:"code"`
}

func (s *Server) handleMFASetupStart(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	if current.Account.TotpEnabled == 1 {
		writeError(w, http.StatusConflict, "mfa_already_enabled", "MFA já está habilitado")
		return
	}
	if current.Account.TotpSecret.Valid && current.Account.TotpSecret.String != "" {
		writeJSON(w, http.StatusOK, map[string]any{"secret": current.Account.TotpSecret.String})
		return
	}
	secret, otpauthURL, err := portalauth.NewTOTP(current.Account.Email)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.store.SetTOTPSecret(r.Context(), current.Account.ID, secret, time.Now().UnixMilli()); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.Account.ID, Valid: true}, "auth.mfa_setup_started", "account", current.Account.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "otpauth_url": otpauthURL})
}

func (s *Server) handleMFASetupVerify(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var request mfaVerifyRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	account, err := s.store.GetAccountByID(r.Context(), current.Account.ID)
	if err != nil || !account.TotpSecret.Valid {
		writeError(w, http.StatusConflict, "mfa_setup_not_started", "configuração de MFA não iniciada")
		return
	}
	if account.TotpEnabled == 1 {
		writeError(w, http.StatusConflict, "mfa_already_enabled", "MFA já está habilitado")
		return
	}
	if !portalauth.ValidateTOTP(account.TotpSecret.String, request.Code) {
		s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "auth.mfa_setup_failed", "account", account.ID, map[string]any{"reason": "invalid_code"}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido")
		return
	}
	now := time.Now().UnixMilli()
	if err := s.store.EnableTOTP(r.Context(), account.ID, now); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	_ = s.store.MarkSessionMFAVerified(r.Context(), current.Session.ID, now)
	s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "auth.mfa_enabled", "account", account.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "totp_enabled": true, "mfa_verified": true})
}

func (s *Server) handleMFAVerifySession(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var request mfaVerifyRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if current.Account.TotpEnabled != 1 || !current.Account.TotpSecret.Valid {
		writeError(w, http.StatusConflict, "mfa_not_enabled", "MFA ainda não está habilitado")
		return
	}
	if !portalauth.ValidateTOTP(current.Account.TotpSecret.String, request.Code) {
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido")
		return
	}
	if err := s.store.MarkSessionMFAVerified(r.Context(), current.Session.ID, time.Now().UnixMilli()); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mfa_verified": true})
}
