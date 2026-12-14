package httpapi

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const (
	passwordResetTokenDuration = 30 * time.Minute
	passwordResetCooldown      = time.Minute
)

func passwordResetGenericResponse() map[string]any {
	return map[string]any{
		"ok": true,
		"message": "se o e-mail informado pertencer a uma conta ativa, as instruções de recuperação serão enviadas em instantes; " +
			"se a mensagem não chegar, contate outro administrador da instalação",
	}
}

func (s *Server) passwordResetAvailable() bool {
	return s.emailSender != nil && s.emailSender.Available()
}

func (s *Server) handlePasswordResetStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"email_available": s.passwordResetAvailable()})
}

type passwordResetRequest struct {
	Email string `json:"email"`
}

func (s *Server) passwordResetURL(token string) string {
	base := strings.TrimRight(strings.TrimSpace(s.cfg.PublicURL), "/")
	if base == "" {
		base = strings.TrimRight(strings.TrimSpace(s.cfg.HTTPAddress), "/")
		if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
			base = "http://" + base
		}
	}
	return base + "/#/recuperar-senha?token=" + url.QueryEscape(token)
}

func (s *Server) handleRequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var request passwordResetRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if !s.passwordResetAvailable() {
		writeError(w, http.StatusServiceUnavailable, "password_reset_unavailable", "a recuperação por e-mail não está configurada nesta instalação; contate outro administrador para redefinir o acesso ou configure SMTP no servidor")
		return
	}
	emailAddress := strings.TrimSpace(strings.ToLower(request.Email))
	if !validLocalEmail(emailAddress) {
		writeError(w, http.StatusBadRequest, "invalid_email", "e-mail inválido")
		return
	}
	now := time.Now()
	_ = s.queries.DeleteExpiredPasswordResetTokens(r.Context(), now.UnixMilli())

	user, err := s.queries.GetUserByEmail(r.Context(), emailAddress)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && user.IsActive != 1) {
		_, _ = auth.VerifyPassword(request.Email, auth.DummyPasswordHash)
		s.audit(r.Context(), sql.NullString{}, "auth.password_reset_requested", "user", "", map[string]any{"result": "unknown_or_inactive_user"}, requestIP(r))
		writeJSON(w, http.StatusOK, passwordResetGenericResponse())
		return
	}
	if err != nil {
		s.logger.Error("consultar usuário para recuperação de senha", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	latest, latestErr := s.queries.GetLatestPasswordResetTokenByUser(r.Context(), user.ID)
	if latestErr == nil && now.UnixMilli()-latest.CreatedAt < passwordResetCooldown.Milliseconds() {
		s.audit(r.Context(), nullString(user.ID), "auth.password_reset_requested", "user", user.ID, map[string]any{"result": "cooldown"}, requestIP(r))
		writeJSON(w, http.StatusOK, passwordResetGenericResponse())
		return
	}
	if latestErr != nil && !errors.Is(latestErr, sql.ErrNoRows) {
		s.logger.Error("consultar token recente de recuperação", "error", latestErr)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	token, err := auth.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	tokenID, err := auth.NewID("prt")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.logger.Error("iniciar transação de recuperação de senha", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	defer tx.Rollback()
	queries := s.queries.WithTx(tx)
	if err := queries.InvalidatePasswordResetTokensByUser(r.Context(), storegen.InvalidatePasswordResetTokensByUserParams{
		UserID: user.ID,
		UsedAt: nullInt64(now.UnixMilli(), true),
	}); err != nil {
		s.logger.Error("invalidar tokens anteriores de recuperação", "user_id", user.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := queries.CreatePasswordResetToken(r.Context(), storegen.CreatePasswordResetTokenParams{
		ID:        tokenID,
		UserID:    user.ID,
		TokenHash: auth.HashToken(token),
		ExpiresAt: now.Add(passwordResetTokenDuration).UnixMilli(),
		UsedAt:    nullInt64(0, false),
		CreatedIp: nullString(requestIP(r)),
		CreatedAt: now.UnixMilli(),
	}); err != nil {
		s.logger.Error("criar token de recuperação de senha", "user_id", user.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := tx.Commit(); err != nil {
		s.logger.Error("confirmar token de recuperação de senha", "user_id", user.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	resetURL := s.passwordResetURL(token)
	body := fmt.Sprintf("Olá, %s.\n\nRecebemos uma solicitação para redefinir a senha da sua conta local do Anducore DMC.\n\nAbra o link abaixo em até 30 minutos para escolher uma nova senha:\n%s\n\nSe você não solicitou esta recuperação, ignore esta mensagem. O link perde a validade automaticamente e nenhuma alteração será feita.\n", user.DisplayName, resetURL)
	sendErr := s.emailSender.Send(r.Context(), user.Email, "Recuperação de senha do Anducore DMC", body)
	result := "email_sent"
	if sendErr != nil {
		result = "email_send_failed"
		s.logger.Error("enviar e-mail de recuperação de senha", "user_id", user.ID, "error", sendErr)
	}
	s.audit(r.Context(), nullString(user.ID), "auth.password_reset_requested", "user", user.ID, map[string]any{"result": result}, requestIP(r))
	writeJSON(w, http.StatusOK, passwordResetGenericResponse())
}

type confirmPasswordResetRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

func (s *Server) handleConfirmPasswordReset(w http.ResponseWriter, r *http.Request) {
	var request confirmPasswordResetRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Token == "" || request.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "token e nova senha são obrigatórios")
		return
	}
	newHash, err := auth.HashPassword(request.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}
	now := time.Now().UnixMilli()
	_ = s.queries.DeleteExpiredPasswordResetTokens(r.Context(), now)
	token, err := s.queries.GetPasswordResetTokenByHash(r.Context(), auth.HashToken(strings.TrimSpace(request.Token)))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (token.UsedAt.Valid || token.ExpiresAt <= now)) {
		writeError(w, http.StatusUnauthorized, "invalid_password_reset_token", "link de recuperação inválido, expirado ou já utilizado")
		return
	}
	if err != nil {
		s.logger.Error("consultar token de recuperação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.logger.Error("iniciar transação de confirmação de recuperação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	defer tx.Rollback()
	queries := s.queries.WithTx(tx)
	consumed, err := queries.ConsumePasswordResetToken(r.Context(), storegen.ConsumePasswordResetTokenParams{
		ID:     token.ID,
		UsedAt: nullInt64(now, true),
		Now:    now,
	})
	if err != nil {
		s.logger.Error("consumir token de recuperação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if consumed != 1 {
		writeError(w, http.StatusUnauthorized, "invalid_password_reset_token", "link de recuperação inválido, expirado ou já utilizado")
		return
	}
	if err := queries.UpdateUserPassword(r.Context(),
		storegen.UpdateUserPasswordParams{
			ID:           token.UserID,
			PasswordHash: newHash,
			UpdatedAt:    now,
		}); err != nil {
		s.logger.Error("atualizar senha por recuperação", "user_id", token.UserID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := queries.DeleteSessionsByUser(r.Context(), token.UserID); err != nil {
		s.logger.Error("revogar sessões na recuperação de senha", "user_id", token.UserID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := queries.DeleteTrustedBrowsersByUser(r.Context(), token.UserID); err != nil {
		s.logger.Error("revogar navegadores confiáveis na recuperação de senha", "user_id", token.UserID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := tx.Commit(); err != nil {
		s.logger.Error("confirmar recuperação de senha", "user_id", token.UserID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(token.UserID), "auth.password_reset_completed", "user", token.UserID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "senha redefinida com sucesso; faça login com a nova senha"})
}
