package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

type fileAccessOverrideSnapshot struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	UserRole    string `json:"user_role"`
	ScopeType   string `json:"scope_type"`
	ScopeID     string `json:"scope_id"`
	ScopeName   string `json:"scope_name"`
	Access      string `json:"access"`
	CreatedBy   string `json:"created_by,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

type upsertFileAccessOverrideBody struct {
	UserID    string `json:"user_id"`
	ScopeType string `json:"scope_type"`
	ScopeID   string `json:"scope_id"`
	Access    string `json:"access"`
}

func fileAccessOverrideSnapshotFromListRow(row storegen.ListFileAccessOverridesRow) fileAccessOverrideSnapshot {
	scopeID := ""
	scopeName := ""
	if row.ScopeType == "device_group" {
		if row.DeviceGroupID.Valid {
			scopeID = row.DeviceGroupID.String
		}
		if row.DeviceGroupName.Valid {
			scopeName = row.DeviceGroupName.String
		}
	} else {
		if row.DeviceID.Valid {
			scopeID = row.DeviceID.String
		}
		if row.DeviceName.Valid {
			scopeName = row.DeviceName.String
		}
	}
	createdBy := ""
	if row.CreatedBy.Valid {
		createdBy = row.CreatedBy.String
	}
	return fileAccessOverrideSnapshot{
		ID: row.ID, UserID: row.UserID, Username: row.Username, DisplayName: row.DisplayName, UserRole: row.UserRole,
		ScopeType: row.ScopeType, ScopeID: scopeID, ScopeName: scopeName, Access: row.Access,
		CreatedBy: createdBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func validFileAccessOverrideAccess(access string) bool {
	return access == "deny" || access == "read" || access == "write"
}

func normalizeFileAccessOverrideAccess(access string) string {
	return strings.ToLower(strings.TrimSpace(access))
}

func fileAccessOverrideAllows(overrideAccess, requestedAccess string) bool {
	switch overrideAccess {
	case "write":
		return requestedAccess == "read" || requestedAccess == "write"
	case "read":
		return requestedAccess == "read"
	default:
		return false
	}
}

func fileAccessOverrideRestrictiveness(access string) int {
	switch access {
	case "deny":
		return 3
	case "read":
		return 2
	case "write":
		return 1
	default:
		return 0
	}
}

func capFileAccessOverrideForRole(role, access string) string {
	if role == "viewer" && access == "write" {
		return "read"
	}
	return access
}

type fileRBACResolution struct {
	Allowed            bool
	Source             string
	EffectiveAccess    string
	OverrideID         string
	GroupOverrideCount int
}

func (s *Server) resolveDeviceFileRBACAccess(ctx context.Context, user storegen.User, device storegen.Device, path, requestedAccess string) (fileRBACResolution, error) {
	if hasFullAccessRole(user.Role) {
		return fileRBACResolution{Allowed: true, Source: "admin", EffectiveAccess: "write"}, nil
	}
	if user.Role != "operator" && user.Role != "viewer" {
		return fileRBACResolution{Allowed: false, Source: "role", EffectiveAccess: "deny"}, nil
	}

	direct, err := s.queries.GetFileAccessOverrideByUserDevice(ctx, storegen.GetFileAccessOverrideByUserDeviceParams{
		UserID: user.ID, DeviceID: nullString(device.ID),
	})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fileRBACResolution{}, err
	}
	if err == nil {
		effectiveAccess := capFileAccessOverrideForRole(user.Role, direct.Access)
		return fileRBACResolution{
			Allowed: fileAccessOverrideAllows(effectiveAccess, requestedAccess), Source: "device_override",
			EffectiveAccess: effectiveAccess, OverrideID: direct.ID,
		}, nil
	}

	groupRows, err := s.queries.ListGroupFileAccessOverridesForUserDevice(ctx, storegen.ListGroupFileAccessOverridesForUserDeviceParams{
		UserID: user.ID, DeviceID: device.ID,
	})
	if err != nil {
		return fileRBACResolution{}, err
	}
	if len(groupRows) > 0 {
		selected := groupRows[0]
		selectedAccess := capFileAccessOverrideForRole(user.Role, selected.Access)
		for _, row := range groupRows[1:] {
			candidateAccess := capFileAccessOverrideForRole(user.Role, row.Access)
			if fileAccessOverrideRestrictiveness(candidateAccess) > fileAccessOverrideRestrictiveness(selectedAccess) {
				selected = row
				selectedAccess = candidateAccess
			}
		}
		return fileRBACResolution{
			Allowed: fileAccessOverrideAllows(selectedAccess, requestedAccess), Source: "group_override",
			EffectiveAccess: selectedAccess, OverrideID: selected.ID, GroupOverrideCount: len(groupRows),
		}, nil
	}

	rows, err := s.queries.ListFileAccessGrantsForRoleDevice(ctx, storegen.ListFileAccessGrantsForRoleDeviceParams{Role: user.Role, DeviceID: device.ID})
	if err != nil {
		return fileRBACResolution{}, err
	}
	for _, row := range rows {
		if fileAccessGrantAllows(row, path, device.OsType.String, requestedAccess) {
			return fileRBACResolution{Allowed: true, Source: "role_grant", EffectiveAccess: row.Access}, nil
		}
	}
	return fileRBACResolution{Allowed: false, Source: "role_policy", EffectiveAccess: "deny"}, nil
}

func (s *Server) validateFileAccessOverrideScope(ctx context.Context, scopeType, scopeID string) (string, string, string, error) {
	scopeType = strings.ToLower(strings.TrimSpace(scopeType))
	scopeID = strings.TrimSpace(scopeID)
	if scopeID == "" || len(scopeID) > 128 || strings.ContainsRune(scopeID, '\x00') {
		return "", "", "", errors.New("identificador de escopo inválido")
	}
	switch scopeType {
	case "device_group":
		group, err := s.queries.GetDeviceGroupByID(ctx, scopeID)
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", "", errors.New("grupo de dispositivos não encontrado")
		}
		if err != nil {
			return "", "", "", err
		}
		return scopeType, scopeID, group.Name, nil
	case "device":
		device, err := s.queries.GetDeviceByID(ctx, scopeID)
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", "", errors.New("dispositivo não encontrado")
		}
		if err != nil {
			return "", "", "", err
		}
		return scopeType, scopeID, device.Name, nil
	default:
		return "", "", "", errors.New("scope_type deve ser device_group ou device")
	}
}

func (s *Server) handleListFileAccessOverrides(w http.ResponseWriter, r *http.Request) {
	rows, err := s.queries.ListFileAccessOverrides(r.Context())
	if err != nil {
		s.logger.Error("listar exceções de acesso a arquivos", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	overrides := make([]fileAccessOverrideSnapshot, 0, len(rows))
	for _, row := range rows {
		overrides = append(overrides, fileAccessOverrideSnapshotFromListRow(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"overrides": overrides})
}

func (s *Server) upsertFileAccessOverrideResponse(ctx context.Context, row storegen.FileAccessOverride) (fileAccessOverrideSnapshot, error) {
	details, err := s.queries.GetFileAccessOverrideDetailsByID(ctx, row.ID)
	if err != nil {
		return fileAccessOverrideSnapshot{}, err
	}
	return fileAccessOverrideSnapshotFromListRow(storegen.ListFileAccessOverridesRow{
		ID: details.ID, UserID: details.UserID, ScopeType: details.ScopeType, DeviceGroupID: details.DeviceGroupID, DeviceID: details.DeviceID,
		Access: details.Access, CreatedBy: details.CreatedBy, CreatedAt: details.CreatedAt, UpdatedAt: details.UpdatedAt,
		Username: details.Username, DisplayName: details.DisplayName, UserRole: details.UserRole,
		DeviceGroupName: details.DeviceGroupName, DeviceName: details.DeviceName,
	}), nil
}

func (s *Server) handleUpsertFileAccessOverride(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var body upsertFileAccessOverrideBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.UserID = strings.TrimSpace(body.UserID)
	if body.UserID == "" || len(body.UserID) > 128 || strings.ContainsRune(body.UserID, '\x00') {
		writeError(w, http.StatusBadRequest, "invalid_file_access_override", "identificador de usuário inválido")
		return
	}
	access := normalizeFileAccessOverrideAccess(body.Access)
	if !validFileAccessOverrideAccess(access) {
		writeError(w, http.StatusBadRequest, "invalid_file_access_override", "acesso deve ser deny, read ou write")
		return
	}
	target, err := s.queries.GetUserByID(r.Context(), body.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusBadRequest, "invalid_file_access_override", "usuário não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar usuário de exceção de arquivos", "user_id", body.UserID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if target.Role != "operator" && target.Role != "viewer" {
		writeError(w, http.StatusBadRequest, "invalid_file_access_override", "exceções só podem ser atribuídas a usuários operator ou viewer")
		return
	}
	if target.Role == "viewer" && access == "write" {
		writeError(w, http.StatusBadRequest, "invalid_file_access_override", "viewer pode receber no máximo exceção de leitura")
		return
	}
	scopeType, scopeID, scopeName, err := s.validateFileAccessOverrideScope(r.Context(), body.ScopeType, body.ScopeID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_file_access_override", err.Error())
		return
	}

	var existing storegen.FileAccessOverride
	if scopeType == "device_group" {
		existing, err = s.queries.GetFileAccessOverrideByUserGroup(r.Context(), storegen.GetFileAccessOverrideByUserGroupParams{UserID: target.ID, DeviceGroupID: nullString(scopeID)})
	} else {
		existing, err = s.queries.GetFileAccessOverrideByUserDevice(r.Context(), storegen.GetFileAccessOverrideByUserDeviceParams{UserID: target.ID, DeviceID: nullString(scopeID)})
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("consultar exceção existente de arquivos", "user_id", target.ID, "scope_type", scopeType, "scope_id", scopeID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	now := time.Now().UnixMilli()
	created := errors.Is(err, sql.ErrNoRows)
	var row storegen.FileAccessOverride
	if created {
		overrideID, idErr := auth.NewID("fao")
		if idErr != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		row, err = s.queries.CreateFileAccessOverride(r.Context(), storegen.CreateFileAccessOverrideParams{
			ID: overrideID, UserID: target.ID, ScopeType: scopeType,
			DeviceGroupID: sql.NullString{String: scopeID, Valid: scopeType == "device_group"}, DeviceID: sql.NullString{String: scopeID, Valid: scopeType == "device"},
			Access: access, CreatedBy: nullString(current.User.ID), CreatedAt: now, UpdatedAt: now,
		})
	} else {
		row, err = s.queries.UpdateFileAccessOverrideAccess(r.Context(), storegen.UpdateFileAccessOverrideAccessParams{Access: access, UpdatedAt: now, ID: existing.ID})
	}
	if err != nil {
		s.logger.Error("salvar exceção de acesso a arquivos", "user_id", target.ID, "scope_type", scopeType, "scope_id", scopeID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	snapshot, err := s.upsertFileAccessOverrideResponse(r.Context(), row)
	if err != nil {
		s.logger.Error("consultar exceção salva de acesso a arquivos", "override_id", row.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	action := "device.file_access_override_updated"
	if created {
		action = "device.file_access_override_created"
	}
	s.audit(r.Context(), nullString(current.User.ID), action, "user", target.ID, map[string]any{
		"override_id": row.ID, "username": target.Username, "scope_type": scopeType, "scope_id": scopeID, "scope_name": scopeName, "access": access,
	}, requestIP(r))
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"override": snapshot})
}

func (s *Server) handleDeleteFileAccessOverride(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	overrideID := chi.URLParam(r, "id")
	row, err := s.queries.GetFileAccessOverrideByID(r.Context(), overrideID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "file_access_override_not_found", "exceção de acesso a arquivos não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar exceção de acesso a arquivos", "override_id", overrideID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	deleted, err := s.queries.DeleteFileAccessOverride(r.Context(), overrideID)
	if err != nil {
		s.logger.Error("remover exceção de acesso a arquivos", "override_id", overrideID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "file_access_override_not_found", "exceção de acesso a arquivos não encontrada")
		return
	}
	scopeID := ""
	if row.ScopeType == "device_group" && row.DeviceGroupID.Valid {
		scopeID = row.DeviceGroupID.String
	}
	if row.ScopeType == "device" && row.DeviceID.Valid {
		scopeID = row.DeviceID.String
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.file_access_override_deleted", "user", row.UserID, map[string]any{
		"override_id": row.ID, "scope_type": row.ScopeType, "scope_id": scopeID, "access": row.Access,
	}, requestIP(r))
	w.WriteHeader(http.StatusNoContent)
}
