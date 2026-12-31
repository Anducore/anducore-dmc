package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const (
	maxFailedLoginAttempts = 5
	loginLockoutDuration   = 15 * time.Minute
	sessionDuration        = 12 * time.Hour
)

type loginRequest struct {
	Username     string `json:"username"`
	Password     string `json:"password"`
	TOTPCode     string `json:"totp_code"`
	TrustBrowser bool   `json:"trust_browser"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Username == "" || request.Password == "" {
		writeError(w, http.StatusBadRequest, "invalid_credentials", "usuário e senha são obrigatórios")
		return
	}

	user, err := s.queries.GetUserByUsername(r.Context(), request.Username)
	if errors.Is(err, sql.ErrNoRows) {
		_, _ = auth.VerifyPassword(request.Password, auth.DummyPasswordHash)
		s.audit(r.Context(), nullString(""), "auth.login_failed", "user", "", map[string]any{"reason": "unknown_user", "username": request.Username}, requestIP(r))
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "credenciais inválidas")
		return
	}
	if err != nil {
		s.logger.Error("consultar usuário no login", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	now := time.Now()
	if user.LockedUntil.Valid && user.LockedUntil.Int64 > now.UnixMilli() {
		writeError(w, http.StatusTooManyRequests, "login_locked", "conta temporariamente bloqueada por tentativas inválidas")
		return
	}
	if user.IsActive != 1 {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "credenciais inválidas")
		return
	}

	passwordOK, err := auth.VerifyPassword(request.Password, user.PasswordHash)
	if err != nil || !passwordOK {
		s.recordLoginFailure(r, user, now, "invalid_password")
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "credenciais inválidas")
		return
	}

	trustedBrowserValid := false
	totpValidated := false
	if user.TotpEnabled == 1 {
		trustedBrowserValid = s.hasValidTrustedBrowser(r, user.ID, now)
		if !trustedBrowserValid {
			if !user.TotpSecret.Valid || request.TOTPCode == "" || !auth.ValidateTOTP(user.TotpSecret.String, request.TOTPCode) {
				s.recordLoginFailure(r, user, now, "invalid_totp")
				writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido ou ausente")
				return
			}
			totpValidated = true
		} else if user.TotpSecret.Valid && request.TOTPCode != "" && auth.ValidateTOTP(user.TotpSecret.String, request.TOTPCode) {
			totpValidated = true
		}
	}

	mfaVerified := int64(0)
	if user.TotpEnabled == 1 {
		mfaVerified = 1
	}
	if err := s.queries.UpdateLoginState(r.Context(), storegen.UpdateLoginStateParams{
		ID:                  user.ID,
		FailedLoginAttempts: 0,
		LockedUntil:         nullInt64(0, false),
		LastLoginAt:         nullInt64(now.UnixMilli(), true),
		UpdatedAt:           now.UnixMilli(),
	}); err != nil {
		s.logger.Error("atualizar estado de login", "error", err)
	}
	_ = s.queries.DeleteExpiredTrustedBrowsers(r.Context(), now.UnixMilli())

	trustedBrowserCreated := false
	var trustedBrowserToken string
	var trustedBrowserExpiresAt time.Time
	if request.TrustBrowser && user.TotpEnabled == 1 && totpValidated && !trustedBrowserValid {
		var err error
		trustedBrowserToken, trustedBrowserExpiresAt, err = s.createTrustedBrowser(r, user.ID, now)
		if err != nil {
			s.logger.Error("criar navegador confiável", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		trustedBrowserCreated = true
	}

	sessionID, err := auth.NewID("ses")
	if err != nil {
		s.logger.Error("gerar id de sessão", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	token, err := auth.NewToken()
	if err != nil {
		s.logger.Error("gerar token de sessão", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	expiresAt := now.Add(sessionDuration)
	err = s.queries.CreateSession(r.Context(), storegen.CreateSessionParams{
		ID:          sessionID,
		UserID:      user.ID,
		TokenHash:   auth.HashToken(token),
		MfaVerified: mfaVerified,
		ExpiresAt:   expiresAt.UnixMilli(),
		CreatedAt:   now.UnixMilli(),
		LastUsedAt:  now.UnixMilli(),
		Ip:          nullString(requestIP(r)),
		UserAgent:   nullString(r.UserAgent()),
	})
	if err != nil {
		s.logger.Error("criar sessão", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	s.setSessionCookie(w, token, expiresAt)
	if trustedBrowserCreated {
		s.setTrustedBrowserCookie(w, trustedBrowserToken, trustedBrowserExpiresAt)
		s.audit(r.Context(), nullString(user.ID), "auth.trusted_browser_created", "user", user.ID, map[string]any{"expires_at": trustedBrowserExpiresAt.UnixMilli()}, requestIP(r))
	}
	mfaMethod := "none"
	if user.TotpEnabled == 1 {
		mfaMethod = "totp"
		if trustedBrowserValid {
			mfaMethod = "trusted_browser"
		}
	}
	s.audit(r.Context(), nullString(user.ID), "auth.login_success", "user", user.ID, map[string]any{"mfa_method": mfaMethod}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"user":               newUserResponse(user),
		"mfa_verified":       mfaVerified == 1,
		"mfa_setup_required": user.TotpEnabled == 0,
		"expires_at":         expiresAt.UnixMilli(),
	})
}

func (s *Server) recordLoginFailure(r *http.Request, user storegen.User, now time.Time, reason string) {
	attempts := user.FailedLoginAttempts + 1
	var lockedUntil sql.NullInt64
	if attempts >= maxFailedLoginAttempts {
		lockedUntil = nullInt64(now.Add(loginLockoutDuration).UnixMilli(), true)
		attempts = 0
	}
	if err := s.queries.UpdateLoginState(r.Context(), storegen.UpdateLoginStateParams{
		ID:                  user.ID,
		FailedLoginAttempts: attempts,
		LockedUntil:         lockedUntil,
		LastLoginAt:         user.LastLoginAt,
		UpdatedAt:           now.UnixMilli(),
	}); err != nil {
		s.logger.Error("registrar falha de login", "error", err)
	}
	s.audit(r.Context(), nullString(user.ID), "auth.login_failed", "user", user.ID, map[string]any{"reason": reason}, requestIP(r))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	_ = s.queries.DeleteSession(r.Context(), current.Session.ID)
	s.clearSessionCookie(w)
	s.audit(r.Context(), nullString(current.User.ID), "auth.logout", "user", current.User.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":               newUserResponse(current.User),
		"mfa_verified":       current.Session.MfaVerified == 1,
		"mfa_setup_required": current.User.TotpEnabled == 0,
		"expires_at":         current.Session.ExpiresAt,
	})
}

func (s *Server) handleUsersMe(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	writeJSON(w, http.StatusOK, map[string]any{"user": newUserResponse(current.User)})
}
