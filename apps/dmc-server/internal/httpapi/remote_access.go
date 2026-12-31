package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const (
	remoteAccessPermissionTerminal       = "terminal"
	remoteAccessPermissionCommand        = "command"
	remoteAccessPermissionDesktop        = "desktop"
	remoteAccessPermissionDesktopControl = "desktop_control"
	remoteAccessPermissionUnattended     = "unattended"
)

func validRemoteAccessPermission(permission string) bool {
	return permission == remoteAccessPermissionTerminal || permission == remoteAccessPermissionCommand || permission == remoteAccessPermissionDesktop || permission == remoteAccessPermissionDesktopControl || permission == remoteAccessPermissionUnattended
}

func normalizeRemoteAccessPermission(permission string) string {
	return strings.ToLower(strings.TrimSpace(permission))
}

type remoteAccessGrantSnapshot struct {
	ID         string `json:"id"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Role       string `json:"role"`
	Permission string `json:"permission"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
}

type remoteAccessOverrideSnapshot struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	UserRole    string `json:"user_role"`
	ScopeType   string `json:"scope_type"`
	ScopeID     string `json:"scope_id"`
	ScopeName   string `json:"scope_name"`
	Permission  string `json:"permission"`
	Access      string `json:"access"`
	CreatedBy   string `json:"created_by,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

type upsertRemoteAccessGrantBody struct {
	Role       string `json:"role"`
	Permission string `json:"permission"`
}

type upsertRemoteAccessOverrideBody struct {
	UserID     string `json:"user_id"`
	ScopeType  string `json:"scope_type"`
	ScopeID    string `json:"scope_id"`
	Permission string `json:"permission"`
	Access     string `json:"access"`
}

type remoteRBACResolution struct {
	Allowed            bool
	Source             string
	EffectiveAccess    string
	OverrideID         string
	GroupOverrideCount int
}

func remoteAccessGrantSnapshotFromRow(row storegen.ListRemoteAccessGrantsRow) remoteAccessGrantSnapshot {
	return remoteAccessGrantSnapshot{
		ID: row.ID, DeviceID: row.DeviceID, DeviceName: row.DeviceName, Role: row.Role,
		Permission: row.Permission, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func remoteAccessOverrideSnapshotFromListRow(row storegen.ListRemoteAccessOverridesRow) remoteAccessOverrideSnapshot {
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
	return remoteAccessOverrideSnapshot{
		ID: row.ID, UserID: row.UserID, Username: row.Username, DisplayName: row.DisplayName, UserRole: row.UserRole,
		ScopeType: row.ScopeType, ScopeID: scopeID, ScopeName: scopeName, Permission: row.Permission, Access: row.Access,
		CreatedBy: createdBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func remoteAccessOverrideRestrictiveness(access string) int {
	if access == "deny" {
		return 2
	}
	if access == "allow" {
		return 1
	}
	return 0
}

// resolveDeviceRemoteAccess aplica a mesma precedência da matriz de arquivos:
// exceção individual > exceção de grupo (a mais restritiva entre os grupos) >
// concessão base por papel/dispositivo. Administradores continuam irrestritos.
// Terminal e comandos são operações de controle; nesta etapa inicial a
// visualização da área de trabalho segue a mesma barreira conservadora.
// Por decisão de segurança, viewer não pode receber essas permissões nem por exceção.
func (s *Server) resolveDeviceRemoteAccess(ctx context.Context, user storegen.User, device storegen.Device, permission string) (remoteRBACResolution, error) {
	if hasFullAccessRole(user.Role) {
		return remoteRBACResolution{Allowed: true, Source: "admin", EffectiveAccess: "allow"}, nil
	}
	if user.Role != "operator" {
		return remoteRBACResolution{Allowed: false, Source: "role", EffectiveAccess: "deny"}, nil
	}

	direct, err := s.queries.GetRemoteAccessOverrideByUserDevicePermission(ctx, storegen.GetRemoteAccessOverrideByUserDevicePermissionParams{
		UserID: user.ID, DeviceID: nullString(device.ID), Permission: permission,
	})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return remoteRBACResolution{}, err
	}
	if err == nil {
		return remoteRBACResolution{
			Allowed: direct.Access == "allow", Source: "device_override", EffectiveAccess: direct.Access, OverrideID: direct.ID,
		}, nil
	}

	groupRows, err := s.queries.ListGroupRemoteAccessOverridesForUserDevicePermission(ctx, storegen.ListGroupRemoteAccessOverridesForUserDevicePermissionParams{
		UserID: user.ID, Permission: permission, DeviceID: device.ID,
	})
	if err != nil {
		return remoteRBACResolution{}, err
	}
	if len(groupRows) > 0 {
		selected := groupRows[0]
		for _, row := range groupRows[1:] {
			if remoteAccessOverrideRestrictiveness(row.Access) > remoteAccessOverrideRestrictiveness(selected.Access) {
				selected = row
			}
		}
		return remoteRBACResolution{
			Allowed: selected.Access == "allow", Source: "group_override", EffectiveAccess: selected.Access,
			OverrideID: selected.ID, GroupOverrideCount: len(groupRows),
		}, nil
	}

	grant, err := s.queries.GetRemoteAccessGrantForRoleDevicePermission(ctx, storegen.GetRemoteAccessGrantForRoleDevicePermissionParams{
		Role: user.Role, DeviceID: device.ID, Permission: permission,
	})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return remoteRBACResolution{}, err
	}
	if err == nil && grant.ID != "" {
		return remoteRBACResolution{Allowed: true, Source: "role_grant", EffectiveAccess: "allow"}, nil
	}
	return remoteRBACResolution{Allowed: false, Source: "role_policy", EffectiveAccess: "deny"}, nil
}

func (s *Server) validateDeviceRemoteAccess(ctx context.Context, user storegen.User, device storegen.Device, permission string) (int, string, string) {
	resolution, err := s.resolveDeviceRemoteAccess(ctx, user, device, permission)
	if err != nil {
		s.logger.Error("resolver autorização de acesso remoto", "device_id", device.ID, "user_id", user.ID, "permission", permission, "error", err)
		return http.StatusInternalServerError, "internal_error", "erro interno"
	}
	if resolution.Allowed {
		return 0, "", ""
	}
	s.audit(ctx, nullString(user.ID), "device.remote_access_denied", "device", device.ID, map[string]any{
		"permission": permission, "reason": "rbac", "role": user.Role, "source": resolution.Source,
		"effective_access": resolution.EffectiveAccess, "override_id": resolution.OverrideID, "group_override_count": resolution.GroupOverrideCount,
	}, "")
	permissionLabel := "terminal remoto"
	if permission == remoteAccessPermissionCommand {
		permissionLabel = "execução remota de comandos"
	}
	if permission == remoteAccessPermissionDesktop {
		permissionLabel = "visualização remota da área de trabalho"
	}
	if permission == remoteAccessPermissionDesktopControl {
		permissionLabel = "controle remoto da área de trabalho"
	}
	if permission == remoteAccessPermissionUnattended {
		permissionLabel = "acesso remoto não supervisionado"
	}
	switch resolution.Source {
	case "device_override":
		return http.StatusForbidden, "remote_access_forbidden", fmt.Sprintf("a exceção individual deste dispositivo nega %s ao usuário", permissionLabel)
	case "group_override":
		return http.StatusForbidden, "remote_access_forbidden", fmt.Sprintf("a exceção de grupo aplicável nega %s ao usuário", permissionLabel)
	case "role":
		return http.StatusForbidden, "remote_access_forbidden", fmt.Sprintf("o papel %s não pode receber %s", user.Role, permissionLabel)
	default:
		return http.StatusForbidden, "remote_access_forbidden", fmt.Sprintf("o papel %s não possui concessão de %s para este dispositivo", user.Role, permissionLabel)
	}
}

// validateUnattendedRemoteAccess exige a permissão específica unattended
// sempre que a política efetiva do dispositivo dispensa interação local
// (consent_mode disabled). Nenhum usuário local verá ou aprovará a
// solicitação — o acesso sem supervisão não pode ser presumido: além da
// permissão base da operação, o operador precisa de concessão ou exceção
// unattended própria; administradores seguem irrestritos.
func (s *Server) validateUnattendedRemoteAccess(ctx context.Context, user storegen.User, device storegen.Device, consentMode string) (int, string, string) {
	if consentMode != remoteAccessConsentDisabled {
		return 0, "", ""
	}
	return s.validateDeviceRemoteAccess(ctx, user, device, remoteAccessPermissionUnattended)
}

func (s *Server) effectiveRemoteAccess(ctx context.Context, user storegen.User, device storegen.Device) (map[string]map[string]any, error) {
	result := map[string]map[string]any{}
	for _, permission := range []string{remoteAccessPermissionTerminal, remoteAccessPermissionCommand, remoteAccessPermissionDesktop, remoteAccessPermissionUnattended} {
		resolution, err := s.resolveDeviceRemoteAccess(ctx, user, device, permission)
		if err != nil {
			return nil, err
		}
		result[permission] = map[string]any{
			"allowed": resolution.Allowed, "source": resolution.Source, "effective_access": resolution.EffectiveAccess,
			"supported": deviceRemotePermissionSupported(device, permission),
		}
	}
	return result, nil
}

func (s *Server) handleGetDeviceRemoteAccess(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para acesso remoto efetivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	access, err := s.effectiveRemoteAccess(r.Context(), current.User, device)
	if err != nil {
		s.logger.Error("resolver acesso remoto efetivo", "device_id", deviceID, "user_id", current.User.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"device_id": device.ID, "access": access})
}

func (s *Server) handleListRemoteAccessGrants(w http.ResponseWriter, r *http.Request) {
	rows, err := s.queries.ListRemoteAccessGrants(r.Context())
	if err != nil {
		s.logger.Error("listar concessões de acesso remoto", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	grants := make([]remoteAccessGrantSnapshot, 0, len(rows))
	for _, row := range rows {
		grants = append(grants, remoteAccessGrantSnapshotFromRow(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": grants})
}

func (s *Server) handleListDeviceRemoteAccessGrants(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	rows, err := s.queries.ListRemoteAccessGrantsForDevice(r.Context(), deviceID)
	if err != nil {
		s.logger.Error("listar concessões de acesso remoto do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	grants := make([]remoteAccessGrantSnapshot, 0, len(rows))
	for _, row := range rows {
		grants = append(grants, remoteAccessGrantSnapshotFromRow(storegen.ListRemoteAccessGrantsRow{
			ID: row.ID, DeviceID: row.DeviceID, Role: row.Role, Permission: row.Permission,
			CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, DeviceName: row.DeviceName,
		}))
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": grants})
}

func (s *Server) handlePutDeviceRemoteAccessGrant(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para concessão de acesso remoto", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	var body upsertRemoteAccessGrantBody
	if !decodeJSON(w, r, &body) {
		return
	}
	role := stringsLowerTrim(body.Role)
	permission := normalizeRemoteAccessPermission(body.Permission)
	if role != "operator" {
		writeError(w, http.StatusBadRequest, "invalid_remote_access_grant", "somente operator pode receber concessão base de terminal, comandos ou área de trabalho")
		return
	}
	if !validRemoteAccessPermission(permission) {
		writeError(w, http.StatusBadRequest, "invalid_remote_access_grant", "permissão deve ser terminal, command, desktop, desktop_control ou unattended")
		return
	}
	existing, err := s.queries.GetRemoteAccessGrantForRoleDevicePermission(r.Context(), storegen.GetRemoteAccessGrantForRoleDevicePermissionParams{
		Role: role, DeviceID: device.ID, Permission: permission,
	})
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"grant": remoteAccessGrantSnapshot{
			ID: existing.ID, DeviceID: existing.DeviceID, DeviceName: device.Name, Role: existing.Role, Permission: existing.Permission,
			CreatedAt: existing.CreatedAt, UpdatedAt: existing.UpdatedAt,
		}})
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("consultar concessão existente de acesso remoto", "device_id", device.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	grantID, err := auth.NewID("rag")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	row, err := s.queries.CreateRemoteAccessGrant(r.Context(), storegen.CreateRemoteAccessGrantParams{
		ID: grantID, DeviceID: device.ID, Role: role, Permission: permission,
		CreatedBy: nullString(current.User.ID), CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		s.logger.Error("criar concessão de acesso remoto", "device_id", device.ID, "permission", permission, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.remote_access_grant_created", "device", device.ID, map[string]any{
		"grant_id": row.ID, "role": row.Role, "permission": row.Permission,
	}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{"grant": remoteAccessGrantSnapshot{
		ID: row.ID, DeviceID: row.DeviceID, DeviceName: device.Name, Role: row.Role, Permission: row.Permission,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}})
}

func (s *Server) handleDeleteRemoteAccessGrant(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	grantID := chi.URLParam(r, "id")
	row, err := s.queries.GetRemoteAccessGrantByID(r.Context(), grantID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "remote_access_grant_not_found", "concessão de acesso remoto não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar concessão de acesso remoto", "grant_id", grantID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	deleted, err := s.queries.DeleteRemoteAccessGrant(r.Context(), grantID)
	if err != nil {
		s.logger.Error("remover concessão de acesso remoto", "grant_id", grantID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "remote_access_grant_not_found", "concessão de acesso remoto não encontrada")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.remote_access_grant_deleted", "device", row.DeviceID, map[string]any{
		"grant_id": row.ID, "role": row.Role, "permission": row.Permission,
	}, requestIP(r))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListRemoteAccessOverrides(w http.ResponseWriter, r *http.Request) {
	rows, err := s.queries.ListRemoteAccessOverrides(r.Context())
	if err != nil {
		s.logger.Error("listar exceções de acesso remoto", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	overrides := make([]remoteAccessOverrideSnapshot, 0, len(rows))
	for _, row := range rows {
		overrides = append(overrides, remoteAccessOverrideSnapshotFromListRow(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"overrides": overrides})
}

func (s *Server) upsertRemoteAccessOverrideResponse(ctx context.Context, row storegen.RemoteAccessOverride) (remoteAccessOverrideSnapshot, error) {
	details, err := s.queries.GetRemoteAccessOverrideDetailsByID(ctx, row.ID)
	if err != nil {
		return remoteAccessOverrideSnapshot{}, err
	}
	return remoteAccessOverrideSnapshotFromListRow(storegen.ListRemoteAccessOverridesRow{
		ID: details.ID, UserID: details.UserID, ScopeType: details.ScopeType, DeviceGroupID: details.DeviceGroupID, DeviceID: details.DeviceID,
		Permission: details.Permission, Access: details.Access, CreatedBy: details.CreatedBy, CreatedAt: details.CreatedAt, UpdatedAt: details.UpdatedAt,
		Username: details.Username, DisplayName: details.DisplayName, UserRole: details.UserRole,
		DeviceGroupName: details.DeviceGroupName, DeviceName: details.DeviceName,
	}), nil
}

func (s *Server) handleUpsertRemoteAccessOverride(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var body upsertRemoteAccessOverrideBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.UserID = strings.TrimSpace(body.UserID)
	if body.UserID == "" || len(body.UserID) > 128 || strings.ContainsRune(body.UserID, '\x00') {
		writeError(w, http.StatusBadRequest, "invalid_remote_access_override", "identificador de usuário inválido")
		return
	}
	permission := normalizeRemoteAccessPermission(body.Permission)
	if !validRemoteAccessPermission(permission) {
		writeError(w, http.StatusBadRequest, "invalid_remote_access_override", "permissão deve ser terminal, command, desktop, desktop_control ou unattended")
		return
	}
	access := stringsLowerTrim(body.Access)
	if access != "deny" && access != "allow" {
		writeError(w, http.StatusBadRequest, "invalid_remote_access_override", "acesso deve ser deny ou allow")
		return
	}
	target, err := s.queries.GetUserByID(r.Context(), body.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusBadRequest, "invalid_remote_access_override", "usuário não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar usuário de exceção de acesso remoto", "user_id", body.UserID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if target.Role != "operator" {
		writeError(w, http.StatusBadRequest, "invalid_remote_access_override", "exceções de terminal, comandos ou área de trabalho só podem ser atribuídas a usuários operator; viewer não pode executar controle remoto nem visualizar a área de trabalho")
		return
	}
	scopeType, scopeID, scopeName, err := s.validateFileAccessOverrideScope(r.Context(), body.ScopeType, body.ScopeID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_remote_access_override", err.Error())
		return
	}

	var existing storegen.RemoteAccessOverride
	if scopeType == "device_group" {
		existing, err = s.queries.GetRemoteAccessOverrideByUserGroupPermission(r.Context(), storegen.GetRemoteAccessOverrideByUserGroupPermissionParams{UserID: target.ID, DeviceGroupID: nullString(scopeID), Permission: permission})
	} else {
		existing, err = s.queries.GetRemoteAccessOverrideByUserDevicePermission(r.Context(), storegen.GetRemoteAccessOverrideByUserDevicePermissionParams{UserID: target.ID, DeviceID: nullString(scopeID), Permission: permission})
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("consultar exceção existente de acesso remoto", "user_id", target.ID, "scope_type", scopeType, "scope_id", scopeID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	now := time.Now().UnixMilli()
	created := errors.Is(err, sql.ErrNoRows)
	var row storegen.RemoteAccessOverride
	if created {
		overrideID, idErr := auth.NewID("rao")
		if idErr != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		row, err = s.queries.CreateRemoteAccessOverride(r.Context(), storegen.CreateRemoteAccessOverrideParams{
			ID: overrideID, UserID: target.ID, ScopeType: scopeType,
			DeviceGroupID: sql.NullString{String: scopeID, Valid: scopeType == "device_group"}, DeviceID: sql.NullString{String: scopeID, Valid: scopeType == "device"},
			Permission: permission, Access: access, CreatedBy: nullString(current.User.ID), CreatedAt: now, UpdatedAt: now,
		})
	} else {
		row, err = s.queries.UpdateRemoteAccessOverrideAccess(r.Context(), storegen.UpdateRemoteAccessOverrideAccessParams{Access: access, UpdatedAt: now, ID: existing.ID})
	}
	if err != nil {
		s.logger.Error("salvar exceção de acesso remoto", "user_id", target.ID, "scope_type", scopeType, "scope_id", scopeID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	snapshot, err := s.upsertRemoteAccessOverrideResponse(r.Context(), row)
	if err != nil {
		s.logger.Error("consultar exceção salva de acesso remoto", "override_id", row.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	action := "device.remote_access_override_updated"
	if created {
		action = "device.remote_access_override_created"
	}
	s.audit(r.Context(), nullString(current.User.ID), action, "user", target.ID, map[string]any{
		"override_id": row.ID, "username": target.Username, "scope_type": scopeType, "scope_id": scopeID, "scope_name": scopeName,
		"permission": permission, "access": access,
	}, requestIP(r))
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"override": snapshot})
}

func (s *Server) handleDeleteRemoteAccessOverride(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	overrideID := chi.URLParam(r, "id")
	row, err := s.queries.GetRemoteAccessOverrideByID(r.Context(), overrideID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "remote_access_override_not_found", "exceção de acesso remoto não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar exceção de acesso remoto", "override_id", overrideID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	deleted, err := s.queries.DeleteRemoteAccessOverride(r.Context(), overrideID)
	if err != nil {
		s.logger.Error("remover exceção de acesso remoto", "override_id", overrideID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "remote_access_override_not_found", "exceção de acesso remoto não encontrada")
		return
	}
	scopeID := ""
	if row.ScopeType == "device_group" && row.DeviceGroupID.Valid {
		scopeID = row.DeviceGroupID.String
	}
	if row.ScopeType == "device" && row.DeviceID.Valid {
		scopeID = row.DeviceID.String
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.remote_access_override_deleted", "user", row.UserID, map[string]any{
		"override_id": row.ID, "scope_type": row.ScopeType, "scope_id": scopeID, "permission": row.Permission, "access": row.Access,
	}, requestIP(r))
	w.WriteHeader(http.StatusNoContent)
}
