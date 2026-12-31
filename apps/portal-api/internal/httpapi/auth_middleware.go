package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/anducore/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
)

const sessionCookieName = "portal_session"

type authContextKey struct{}

type authContext struct {
	Account store.Account
	Session store.Session
}

func (s *Server) requireSession(requireMFA bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(sessionCookieName)
			if err != nil || cookie.Value == "" {
				writeError(w, http.StatusUnauthorized, "authentication_required", "autenticação obrigatória")
				return
			}
			session, err := s.store.GetSessionByTokenHash(r.Context(), portalauth.HashToken(cookie.Value))
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusUnauthorized, "invalid_session", "sessão inválida")
				return
			}
			if err != nil {
				s.logger.Error("consultar sessão do portal", "error", err)
				writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
				return
			}
			now := time.Now().UnixMilli()
			if session.ExpiresAt <= now {
				_ = s.store.DeleteSession(r.Context(), session.ID)
				writeError(w, http.StatusUnauthorized, "session_expired", "sessão expirada")
				return
			}
			account, err := s.store.GetAccountByID(r.Context(), session.AccountID)
			if err != nil || account.IsActive != 1 {
				writeError(w, http.StatusUnauthorized, "invalid_session", "sessão inválida")
				return
			}
			if requireMFA && session.MfaVerified != 1 {
				writeError(w, http.StatusForbidden, "mfa_required", "configuração ou verificação de MFA obrigatória")
				return
			}
			_ = s.store.TouchSession(r.Context(), session.ID, now)
			ctx := context.WithValue(r.Context(), authContextKey{}, authContext{Account: account, Session: session})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func currentAuth(r *http.Request) (authContext, bool) {
	value, ok := r.Context().Value(authContextKey{}).(authContext)
	return value, ok
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}
