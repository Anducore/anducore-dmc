package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

const (
	emailVerificationTokenType = "email_verification"
	passwordResetTokenType     = "password_reset"
	emailVerificationTokenTTL  = 24 * time.Hour
	passwordResetTokenTTL      = 30 * time.Minute
)

func (s *Server) issueAccountSecurityToken(r *http.Request, accountID, tokenType string, ttl time.Duration) (string, error) {
	now := time.Now()
	if err := s.store.InvalidateAccountSecurityTokens(r.Context(), accountID, tokenType, now.UnixMilli()); err != nil {
		return "", err
	}
	value, err := portalauth.NewToken()
	if err != nil {
		return "", err
	}
	id, err := portalauth.NewID("ast")
	if err != nil {
		return "", err
	}
	token := store.AccountSecurityToken{
		ID:        id,
		AccountID: accountID,
		Type:      tokenType,
		TokenHash: portalauth.HashToken(value),
		ExpiresAt: now.Add(ttl).UnixMilli(),
		CreatedIP: nullString(requestIP(r)),
		CreatedAt: now.UnixMilli(),
	}
	if err := s.store.CreateAccountSecurityToken(r.Context(), token); err != nil {
		return "", err
	}
	return value, nil
}

func (s *Server) portalLink(path, token string) string {
	return strings.TrimRight(s.cfg.PublicURL, "/") + "/#/" + path + "?token=" + url.QueryEscape(token)
}

func (s *Server) sendEmailVerification(r *http.Request, account store.Account) {
	token, err := s.issueAccountSecurityToken(r, account.ID, emailVerificationTokenType, emailVerificationTokenTTL)
	if err != nil {
		s.logger.Error("criar token de confirmação de e-mail", "account_id", account.ID, "error", err)
		return
	}
	link := s.portalLink("confirmar-email", token)
	body := "Olá, " + account.DisplayName + ".\n\nConfirme o e-mail da sua conta Anducore DMC abrindo este link:\n\n" + link + "\n\nO link expira em 24 horas. Se você não criou esta conta, ignore este e-mail."
	if err := s.emailSender.Send(r.Context(), account.Email, "Confirme seu e-mail — Anducore DMC", body); err != nil {
		s.logger.Error("enviar confirmação de e-mail", "account_id", account.ID, "error", err)
	}
}

func (s *Server) sendPasswordReset(r *http.Request, account store.Account) {
	token, err := s.issueAccountSecurityToken(r, account.ID, passwordResetTokenType, passwordResetTokenTTL)
	if err != nil {
		s.logger.Error("criar token de recuperação de senha", "account_id", account.ID, "error", err)
		return
	}
	link := s.portalLink("recuperar-senha", token)
	body := "Olá, " + account.DisplayName + ".\n\nRecebemos uma solicitação de recuperação de senha da sua conta Anducore DMC. Abra este link para definir uma nova senha:\n\n" + link + "\n\nO link expira em 30 minutos e só pode ser usado uma vez. Se você não solicitou a recuperação, ignore este e-mail."
	if err := s.emailSender.Send(r.Context(), account.Email, "Recuperação de senha — Anducore DMC", body); err != nil {
		s.logger.Error("enviar recuperação de senha", "account_id", account.ID, "error", err)
	}
}

type confirmEmailRequest struct {
	Token string `json:"token"`
}

func (s *Server) handleConfirmEmailVerification(w http.ResponseWriter, r *http.Request) {
	var request confirmEmailRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if strings.TrimSpace(request.Token) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "token obrigatório")
		return
	}
	token, err := s.store.ConsumeEmailVerificationToken(r.Context(), portalauth.HashToken(strings.TrimSpace(request.Token)), time.Now().UnixMilli())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "invalid_email_verification_token", "link de confirmação inválido, expirado ou já utilizado")
		return
	}
	if err != nil {
		s.logger.Error("confirmar e-mail da conta", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	account, err := s.store.GetAccountByID(r.Context(), token.AccountID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "account.email_verified", "account", account.ID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "account": newAccountResponse(account)})
}

func (s *Server) handleRequestEmailVerification(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	if current.Account.EmailVerifiedAt.Valid {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "already_verified": true})
		return
	}
	s.sendEmailVerification(r, current.Account)
	s.audit(r.Context(), sql.NullString{String: current.Account.ID, Valid: true}, "account.email_verification_requested", "account", current.Account.ID, nil, requestIP(r))
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "message": "se a entrega estiver configurada, um novo link será enviado ao e-mail da conta"})
}

type passwordResetRequest struct {
	Email string `json:"email"`
}

func (s *Server) handleRequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var request passwordResetRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(request.Email))
	if email != "" {
		account, err := s.store.GetAccountByEmail(r.Context(), email)
		if err == nil && account.IsActive == 1 {
			s.sendPasswordReset(r, account)
			s.audit(r.Context(), sql.NullString{String: account.ID, Valid: true}, "account.password_reset_requested", "account", account.ID, nil, requestIP(r))
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "message": "se o e-mail estiver cadastrado, um link de recuperação será enviado"})
}

type confirmPasswordResetRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (s *Server) handleConfirmPasswordReset(w http.ResponseWriter, r *http.Request) {
	var request confirmPasswordResetRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if strings.TrimSpace(request.Token) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "token obrigatório")
		return
	}
	passwordHash, err := portalauth.HashPassword(request.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_password", err.Error())
		return
	}
	token, err := s.store.ConsumePasswordResetToken(r.Context(), portalauth.HashToken(strings.TrimSpace(request.Token)), passwordHash, time.Now().UnixMilli())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "invalid_password_reset_token", "link de recuperação inválido, expirado ou já utilizado")
		return
	}
	if err != nil {
		s.logger.Error("confirmar recuperação de senha", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), sql.NullString{String: token.AccountID, Valid: true}, "account.password_reset_completed", "account", token.AccountID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sessions_invalidated": true})
}
