package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/anducore/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
)

const (
	trustedBrowserCookieName = "portal_trusted_browser"
	trustedBrowserDuration   = 30 * 24 * time.Hour
)

// hasValidTrustedBrowser confirma que o cookie pertence à conta autenticando e
// ainda não expirou. O token do cookie é persistido apenas como hash — o valor
// bruto nunca chega ao banco. Cookies expirados são removidos na hora para não
// acumular lixo; a limpeza em massa fica a cargo do login bem-sucedido.
func (s *Server) hasValidTrustedBrowser(r *http.Request, accountID string, now int64) bool {
	cookie, err := r.Cookie(trustedBrowserCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	browser, err := s.store.GetTrustedBrowserByTokenHash(r.Context(), portalauth.HashToken(cookie.Value))
	if errors.Is(err, store.ErrNotFound) {
		return false
	}
	if err != nil {
		s.logger.Error("consultar navegador confiável", "error", err)
		return false
	}
	if browser.AccountID != accountID {
		return false
	}
	if browser.ExpiresAt <= now {
		_ = s.store.DeleteTrustedBrowser(r.Context(), browser.ID)
		return false
	}
	_ = s.store.TouchTrustedBrowser(r.Context(), browser.ID, now)
	return true
}

func (s *Server) createTrustedBrowser(r *http.Request, accountID string, now time.Time) (string, time.Time, error) {
	id, err := portalauth.NewID("tbr")
	if err != nil {
		return "", time.Time{}, err
	}
	token, err := portalauth.NewToken()
	if err != nil {
		return "", time.Time{}, err
	}
	expiresAt := now.Add(trustedBrowserDuration)
	browser := store.TrustedBrowser{
		ID:         id,
		AccountID:  accountID,
		TokenHash:  portalauth.HashToken(token),
		ExpiresAt:  expiresAt.UnixMilli(),
		CreatedAt:  now.UnixMilli(),
		LastUsedAt: now.UnixMilli(),
		IP:         nullString(requestIP(r)),
		UserAgent:  nullString(r.UserAgent()),
	}
	if err := s.store.CreateTrustedBrowser(r.Context(), browser); err != nil {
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

func (s *Server) clearTrustedBrowserCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     trustedBrowserCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// handleRevokeTrustedBrowsers esquece todos os dispositivos confiáveis da conta —
// o próximo login em qualquer navegador volta a exigir o código MFA. Útil quando
// o usuário perde um dispositivo ou marcou a opção por engano em máquina
// compartilhada.
func (s *Server) handleRevokeTrustedBrowsers(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	if err := s.store.DeleteTrustedBrowsersByAccount(r.Context(), current.Account.ID); err != nil {
		s.logger.Error("revogar navegadores confiáveis", "account_id", current.Account.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.clearTrustedBrowserCookie(w)
	s.audit(r.Context(), sql.NullString{String: current.Account.ID, Valid: true}, "auth.trusted_browsers_revoked", "account", current.Account.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
