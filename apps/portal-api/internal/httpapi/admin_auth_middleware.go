package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

const internalSessionCookieName = "portal_internal_session"

const (
	internalRoleViewer   = "viewer"
	internalRoleOperator = "operator"
)

type internalAuthContextKey struct{}

type internalAuthContext struct {
	User    store.InternalUser
	Session store.InternalSession
}

func (s *Server) requireInternalSession(requireMFA bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(internalSessionCookieName)
			if err != nil || cookie.Value == "" {
				writeError(w, http.StatusUnauthorized, "authentication_required", "autenticação interna obrigatória")
				return
			}
			session, err := s.store.GetInternalSessionByTokenHash(r.Context(), portalauth.HashToken(cookie.Value))
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusUnauthorized, "invalid_session", "sessão interna inválida")
				return
			}
			if err != nil {
				s.logger.Error("consultar sessão administrativa interna", "error", err)
				writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
				return
			}
			now := time.Now().UnixMilli()
			if session.ExpiresAt <= now {
				_ = s.store.DeleteInternalSession(r.Context(), session.ID)
				writeError(w, http.StatusUnauthorized, "session_expired", "sessão interna expirada")
				return
			}
			user, err := s.store.GetInternalUserByID(r.Context(), session.InternalUserID)
			if err != nil || user.IsActive != 1 {
				writeError(w, http.StatusUnauthorized, "invalid_session", "sessão interna inválida")
				return
			}
			if requireMFA && session.MfaVerified != 1 {
				writeError(w, http.StatusForbidden, "mfa_required", "configuração ou verificação de MFA interno obrigatória")
				return
			}
			_ = s.store.TouchInternalSession(r.Context(), session.ID, now)
			ctx := context.WithValue(r.Context(), internalAuthContextKey{}, internalAuthContext{User: user, Session: session})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func currentInternalAuth(r *http.Request) (internalAuthContext, bool) {
	value, ok := r.Context().Value(internalAuthContextKey{}).(internalAuthContext)
	return value, ok
}

func internalUserCanOperate(user store.InternalUser) bool {
	return user.Role == internalRoleOperator
}

func (s *Server) setInternalSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     internalSessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearInternalSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     internalSessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}
