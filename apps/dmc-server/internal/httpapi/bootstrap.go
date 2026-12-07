package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,64}$`)

type bootstrapAdminRequest struct {
	Username    string `json:"username"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

func (s *Server) handleBootstrapStatus(w http.ResponseWriter, r *http.Request) {
	_, err := s.queries.GetServerSetting(r.Context(), "bootstrap_completed")
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"needs_setup": false})
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("consultar estado de bootstrap", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	count, err := s.queries.CountUsers(r.Context())
	if err != nil {
		s.logger.Error("contar usuários", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"needs_setup": count == 0,
	})
}

func (s *Server) handleBootstrapAdmin(w http.ResponseWriter, r *http.Request) {
	var request bootstrapAdminRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	request.Username = strings.TrimSpace(request.Username)
	request.Email = strings.TrimSpace(strings.ToLower(request.Email))
	request.DisplayName = strings.TrimSpace(request.DisplayName)
	if !usernamePattern.MatchString(request.Username) {
		writeError(w, http.StatusBadRequest, "invalid_username", "usuário deve ter 3 a 64 caracteres alfanuméricos, ponto, sublinhado ou hífen")
		return
	}
	if !strings.Contains(request.Email, "@") || len(request.Email) > 254 {
		writeError(w, http.StatusBadRequest, "invalid_email", "e-mail inválido")
		return
	}
	if request.DisplayName == "" || len(request.DisplayName) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_display_name", "nome de exibição inválido")
		return
	}

	passwordHash, err := auth.HashPassword(request.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}
	id, err := auth.NewID("usr")
	if err != nil {
		s.logger.Error("gerar id de usuário", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	now := time.Now().UnixMilli()
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.logger.Error("iniciar transação de bootstrap", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	defer tx.Rollback()
	queries := s.queries.WithTx(tx)

	_, err = queries.GetServerSetting(r.Context(), "bootstrap_completed")
	switch {
	case err == nil:
		writeError(w, http.StatusConflict, "bootstrap_completed", "o administrador inicial já foi criado")
		return
	case !errors.Is(err, sql.ErrNoRows):
		s.logger.Error("consultar estado de bootstrap", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	count, err := queries.CountUsers(r.Context())
	if err != nil {
		s.logger.Error("contar usuários", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if count != 0 {
		writeError(w, http.StatusConflict, "bootstrap_completed", "o administrador inicial já foi criado")
		return
	}

	err = queries.CreateUser(r.Context(), storegen.CreateUserParams{
		ID:                  id,
		Username:            request.Username,
		Email:               request.Email,
		DisplayName:         request.DisplayName,
		PasswordHash:        passwordHash,
		Role:                "admin",
		TotpSecret:          nullString(""),
		TotpEnabled:         0,
		IsActive:            1,
		FailedLoginAttempts: 0,
		LockedUntil:         nullInt64(0, false),
		LastLoginAt:         nullInt64(0, false),
		CreatedAt:           now,
		UpdatedAt:           now,
	})
	if err != nil {
		s.logger.Error("criar administrador inicial", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := queries.UpsertServerSetting(r.Context(), storegen.UpsertServerSettingParams{
		Key:       "bootstrap_completed",
		ValueJson: `{"completed":true}`,
		UpdatedAt: now,
	}); err != nil {
		s.logger.Error("registrar conclusão de bootstrap", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := tx.Commit(); err != nil {
		s.logger.Error("confirmar bootstrap", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	s.audit(r.Context(), nullString(id), "bootstrap.admin_created", "user", id, map[string]any{
		"username": request.Username,
	}, requestIP(r))

	writeJSON(w, http.StatusCreated, map[string]any{
		"user": userResponse{
			ID:          id,
			Username:    request.Username,
			Email:       request.Email,
			DisplayName: request.DisplayName,
			Role:        "admin",
			TOTPEnabled: false,
			CreatedAt:   now,
		},
		"mfa_setup_required": true,
	})
}
