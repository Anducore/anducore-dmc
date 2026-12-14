package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

type updateMyProfileRequest struct {
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}

func validLocalEmail(email string) bool {
	if len(email) > 254 || strings.ContainsAny(email, "\r\n\t ") {
		return false
	}
	at := strings.LastIndexByte(email, '@')
	return at > 0 && at < len(email)-1 && strings.Contains(email[at+1:], ".")
}

func (s *Server) handleUpdateMyProfile(w http.ResponseWriter, r *http.Request) {
	var request updateMyProfileRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	current, _ := currentAuth(r)
	request.DisplayName = strings.TrimSpace(request.DisplayName)
	request.Email = strings.TrimSpace(strings.ToLower(request.Email))
	if request.DisplayName == "" || len(request.DisplayName) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_display_name", "nome de exibição inválido")
		return
	}
	if request.Email != "" && !validLocalEmail(request.Email) {
		writeError(w, http.StatusBadRequest, "invalid_email", "e-mail inválido")
		return
	}

	now := time.Now().UnixMilli()
	if err := s.queries.UpdateUserProfile(r.Context(), storegen.UpdateUserProfileParams{
		ID:          current.User.ID,
		Email:       request.Email,
		DisplayName: request.DisplayName,
		UpdatedAt:   now,
	}); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "idx_users_email") || strings.Contains(strings.ToLower(err.Error()), "users.email") {
			writeError(w, http.StatusConflict, "email_in_use", "este e-mail já está em uso por outra conta")
			return
		}
		s.logger.Error("atualizar perfil do usuário", "user_id", current.User.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	updatedUser := current.User
	updatedUser.Email = request.Email
	updatedUser.DisplayName = request.DisplayName
	updatedUser.UpdatedAt = now
	s.audit(r.Context(), nullString(current.User.ID), "user.profile_updated", "user", current.User.ID, map[string]any{
		"email_changed":        !strings.EqualFold(current.User.Email, request.Email),
		"display_name_changed": current.User.DisplayName != request.DisplayName,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"user": newUserResponse(updatedUser)})
}

type changeMyPasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (s *Server) handleChangeMyPassword(w http.ResponseWriter, r *http.Request) {
	var request changeMyPasswordRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.CurrentPassword == "" || request.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "senha atual e nova senha são obrigatórias")
		return
	}
	current, _ := currentAuth(r)
	passwordOK, err := auth.VerifyPassword(request.CurrentPassword, current.User.PasswordHash)
	if err != nil || !passwordOK {
		s.audit(r.Context(), nullString(current.User.ID), "user.password_change_failed", "user", current.User.ID, map[string]any{"reason": "invalid_current_password"}, requestIP(r))
		writeError(w, http.StatusForbidden, "invalid_current_password", "senha atual inválida")
		return
	}
	newHash, err := auth.HashPassword(request.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}

	now := time.Now().UnixMilli()
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.logger.Error("iniciar transação de alteração de senha", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	defer tx.Rollback()
	queries := s.queries.WithTx(tx)
	if err := queries.UpdateUserPassword(r.Context(), storegen.UpdateUserPasswordParams{
		ID:           current.User.ID,
		PasswordHash: newHash,
		UpdatedAt:    now,
	}); err != nil {
		s.logger.Error("atualizar senha do usuário", "user_id", current.User.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := queries.DeleteOtherSessionsByUser(r.Context(), storegen.DeleteOtherSessionsByUserParams{
		UserID:           current.User.ID,
		CurrentSessionID: current.Session.ID,
	}); err != nil {
		s.logger.Error("revogar outras sessões na alteração de senha", "user_id", current.User.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := queries.DeleteTrustedBrowsersByUser(r.Context(), current.User.ID); err != nil {
		s.logger.Error("revogar navegadores confiáveis na alteração de senha", "user_id", current.User.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := tx.Commit(); err != nil {
		s.logger.Error("confirmar alteração de senha", "user_id", current.User.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "user.password_changed", "user", current.User.ID, map[string]any{
		"other_sessions_revoked":   true,
		"trusted_browsers_revoked": true,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
