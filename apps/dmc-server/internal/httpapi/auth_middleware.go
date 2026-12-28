package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const (
	sessionCookieName        = "dmc_session"
	trustedBrowserCookieName = "dmc_trusted_browser"
	trustedBrowserDuration   = 30 * 24 * time.Hour
)

type authContextKey struct{}

type authContext struct {
	User    storegen.User
	Session storegen.Session
}

func (s *Server) requireSession(requireMFA bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(sessionCookieName)
			if err != nil || cookie.Value == "" {
				writeError(w, http.StatusUnauthorized, "authentication_required", "autenticação obrigatória")
				return
			}

			session, err := s.queries.GetSessionByTokenHash(r.Context(), auth.HashToken(cookie.Value))
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusUnauthorized, "invalid_session", "sessão inválida")
				return
			}
			if err != nil {
				s.logger.Error("consultar sessão", "error", err)
				writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
				return
			}

			now := time.Now().UnixMilli()
			if session.ExpiresAt <= now {
				_ = s.queries.DeleteSession(r.Context(), session.ID)
				writeError(w, http.StatusUnauthorized, "session_expired", "sessão expirada")
				return
			}

			user, err := s.queries.GetUserByID(r.Context(), session.UserID)
			if err != nil || user.IsActive != 1 {
				writeError(w, http.StatusUnauthorized, "invalid_session", "sessão inválida")
				return
			}
			if requireMFA && session.MfaVerified != 1 {
				writeError(w, http.StatusForbidden, "mfa_required", "configuração ou verificação de MFA obrigatória")
				return
			}

			_ = s.queries.TouchSession(r.Context(), storegen.TouchSessionParams{
				ID:         session.ID,
				LastUsedAt: now,
			})

			ctx := context.WithValue(r.Context(), authContextKey{}, authContext{User: user, Session: session})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (s *Server) requireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			current, ok := currentAuth(r)
			if !ok {
				writeError(w, http.StatusForbidden, "forbidden", "permissão insuficiente")
				return
			}
			allowed := false
			for _, role := range roles {
				if current.User.Role == role {
					allowed = true
					break
				}
			}
			if !allowed {
				writeError(w, http.StatusForbidden, "forbidden", "permissão insuficiente")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// hasFullAccessRole identifica papéis com poderes administrativos irrestritos
// sobre dispositivos e a instalação. Apenas admin também administra usuários
// locais; manager compartilha todo o restante.
func hasFullAccessRole(role string) bool {
	return role == "admin" || role == "manager"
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

func (s *Server) hasValidTrustedBrowser(r *http.Request, userID string, now time.Time) bool {
	cookie, err := r.Cookie(trustedBrowserCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}

	trustedBrowser, err := s.queries.GetTrustedBrowserByTokenHash(r.Context(), auth.HashToken(cookie.Value))
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.logger.Error("consultar navegador confiável", "error", err)
		}
		return false
	}
	if trustedBrowser.UserID != userID {
		return false
	}
	if trustedBrowser.ExpiresAt <= now.UnixMilli() {
		_ = s.queries.DeleteTrustedBrowser(r.Context(), trustedBrowser.ID)
		return false
	}

	_ = s.queries.TouchTrustedBrowser(r.Context(), storegen.TouchTrustedBrowserParams{
		ID:         trustedBrowser.ID,
		LastUsedAt: now.UnixMilli(),
	})
	return true
}

func (s *Server) createTrustedBrowser(r *http.Request, userID string, now time.Time) (string, time.Time, error) {
	trustedBrowserID, err := auth.NewID("tbr")
	if err != nil {
		return "", time.Time{}, err
	}
	token, err := auth.NewToken()
	if err != nil {
		return "", time.Time{}, err
	}
	expiresAt := now.Add(trustedBrowserDuration)
	if err := s.queries.CreateTrustedBrowser(r.Context(), storegen.CreateTrustedBrowserParams{
		ID:         trustedBrowserID,
		UserID:     userID,
		TokenHash:  auth.HashToken(token),
		ExpiresAt:  expiresAt.UnixMilli(),
		CreatedAt:  now.UnixMilli(),
		LastUsedAt: now.UnixMilli(),
		Ip:         nullString(requestIP(r)),
		UserAgent:  nullString(r.UserAgent()),
	}); err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

func (s *Server) setTrustedBrowserCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     trustedBrowserCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}
