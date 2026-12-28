package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	storegen "github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

type createUserRequest struct {
	Username    string `json:"username"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
	Role        string `json:"role"`
}

type updateUserAdministrationRequest struct {
	Email       *string `json:"email"`
	DisplayName *string `json:"display_name"`
	Role        *string `json:"role"`
	IsActive    *bool   `json:"is_active"`
}

type resetUserPasswordRequest struct {
	NewPassword string `json:"new_password"`
}

func validUserRole(role string) bool {
	return role == "admin" || role == "manager" || role == "operator" || role == "viewer"
}

func validateUserAdministrationInput(email, displayName, role string) (string, string, string, string, string) {
	email = strings.TrimSpace(strings.ToLower(email))
	displayName = strings.TrimSpace(displayName)
	role = strings.ToLower(strings.TrimSpace(role))
	if displayName == "" || len(displayName) > 120 {
		return "", "", "", "invalid_display_name", "nome de exibição inválido"
	}
	if email != "" && !validLocalEmail(email) {
		return "", "", "", "invalid_email", "e-mail inválido"
	}
	if !validUserRole(role) {
		return "", "", "", "invalid_role", "papel deve ser admin, manager, operator ou viewer"
	}
	return email, displayName, role, "", ""
}

func writeUserStoreError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "users.username") || strings.Contains(lower, "idx_users_username") {
		writeError(w, http.StatusConflict, "username_in_use", "este nome de usuário já está em uso")
		return true
	}
	if strings.Contains(lower, "users.email") || strings.Contains(lower, "idx_users_email") {
		writeError(w, http.StatusConflict, "email_in_use", "este e-mail já está em uso por outra conta")
		return true
	}
	return false
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.queries.ListUsers(r.Context())
	if err != nil {
		s.logger.Error("listar usuários", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	users := make([]userResponse, 0, len(rows))
	for _, row := range rows {
		users = append(users, newUserResponse(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var request createUserRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Username = strings.TrimSpace(request.Username)
	if !usernamePattern.MatchString(request.Username) {
		writeError(w, http.StatusBadRequest, "invalid_username", "usuário deve ter 3 a 64 caracteres alfanuméricos, ponto, sublinhado ou hífen")
		return
	}
	email, displayName, role, code, message := validateUserAdministrationInput(request.Email, request.DisplayName, request.Role)
	if code != "" {
		writeError(w, http.StatusBadRequest, code, message)
		return
	}
	passwordHash, err := auth.HashPassword(request.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}
	userID, err := auth.NewID("usr")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	err = s.queries.CreateUser(r.Context(), storegen.CreateUserParams{
		ID: userID, Username: request.Username, Email: email, DisplayName: displayName, PasswordHash: passwordHash, Role: role,
		TotpSecret: nullString(""), TotpEnabled: 0, IsActive: 1, FailedLoginAttempts: 0,
		LockedUntil: nullInt64(0, false), LastLoginAt: nullInt64(0, false), CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		if writeUserStoreError(w, err) {
			return
		}
		s.logger.Error("criar usuário", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "user.created", "user", userID, map[string]any{
		"username": request.Username, "role": role,
	}, requestIP(r))
	user, err := s.queries.GetUserByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": newUserResponse(user)})
}

func (s *Server) getAdministeredUser(w http.ResponseWriter, r *http.Request) (storegen.User, bool) {
	userID := chi.URLParam(r, "id")
	user, err := s.queries.GetUserByID(r.Context(), userID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "user_not_found", "usuário não encontrado")
		return user, false
	}
	if err != nil {
		s.logger.Error("consultar usuário administrado", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return user, false
	}
	return user, true
}

func (s *Server) handleUpdateUserAdministration(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	target, ok := s.getAdministeredUser(w, r)
	if !ok {
		return
	}
	var request updateUserAdministrationRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Email == nil || request.DisplayName == nil || request.Role == nil || request.IsActive == nil {
		writeError(w, http.StatusBadRequest, "invalid_user_update", "email, display_name, role e is_active são obrigatórios")
		return
	}
	email, displayName, role, code, message := validateUserAdministrationInput(*request.Email, *request.DisplayName, *request.Role)
	if code != "" {
		writeError(w, http.StatusBadRequest, code, message)
		return
	}
	isActive := *request.IsActive
	if target.ID == current.User.ID && (role != "admin" || !isActive) {
		writeError(w, http.StatusConflict, "self_lockout_rejected", "não é permitido remover o próprio papel de administrador nem desativar a própria conta")
		return
	}
	if target.Role == "admin" && target.IsActive == 1 && (role != "admin" || !isActive) {
		admins, err := s.queries.CountActiveAdmins(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		if admins <= 1 {
			writeError(w, http.StatusConflict, "last_admin", "a instalação precisa manter pelo menos um administrador ativo")
			return
		}
	}
	now := time.Now().UnixMilli()
	if err := s.queries.UpdateUserAdministration(r.Context(), storegen.UpdateUserAdministrationParams{
		ID: target.ID, Email: email, DisplayName: displayName, Role: role, IsActive: boolToInt64(isActive), UpdatedAt: now,
	}); err != nil {
		if writeUserStoreError(w, err) {
			return
		}
		s.logger.Error("atualizar usuário", "user_id", target.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if !isActive {
		_ = s.queries.DeleteSessionsByUser(r.Context(), target.ID)
		_ = s.queries.DeleteTrustedBrowsersByUser(r.Context(), target.ID)
	}
	s.audit(r.Context(), nullString(current.User.ID), "user.administration_updated", "user", target.ID, map[string]any{
		"username": target.Username, "role_changed": target.Role != role, "active_changed": target.IsActive != boolToInt64(isActive),
		"profile_changed": target.Email != email || target.DisplayName != displayName,
	}, requestIP(r))
	updated, err := s.queries.GetUserByID(r.Context(), target.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": newUserResponse(updated)})
}

func (s *Server) handleResetUserPassword(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	target, ok := s.getAdministeredUser(w, r)
	if !ok {
		return
	}
	if target.ID == current.User.ID {
		writeError(w, http.StatusConflict, "self_password_reset_rejected", "use a alteração de senha do próprio perfil")
		return
	}
	var request resetUserPasswordRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	newHash, err := auth.HashPassword(request.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}
	now := time.Now().UnixMilli()
	if err := s.queries.UpdateUserPassword(r.Context(), storegen.UpdateUserPasswordParams{ID: target.ID, PasswordHash: newHash, UpdatedAt: now}); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	_ = s.queries.DeleteSessionsByUser(r.Context(), target.ID)
	_ = s.queries.DeleteTrustedBrowsersByUser(r.Context(), target.ID)
	s.audit(r.Context(), nullString(current.User.ID), "user.password_reset", "user", target.ID, map[string]any{"username": target.Username}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"status": "password_reset"})
}

func (s *Server) handleResetUserMFA(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	target, ok := s.getAdministeredUser(w, r)
	if !ok {
		return
	}
	if target.ID == current.User.ID {
		writeError(w, http.StatusConflict, "self_mfa_reset_rejected", "não é permitido redefinir o próprio MFA por esta administração")
		return
	}
	if err := s.queries.ResetUserMFA(r.Context(), storegen.ResetUserMFAParams{ID: target.ID, UpdatedAt: time.Now().UnixMilli()}); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	_ = s.queries.DeleteSessionsByUser(r.Context(), target.ID)
	_ = s.queries.DeleteTrustedBrowsersByUser(r.Context(), target.ID)
	s.audit(r.Context(), nullString(current.User.ID), "user.mfa_reset", "user", target.ID, map[string]any{"username": target.Username}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"status": "mfa_reset"})
}
