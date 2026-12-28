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
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	storegen "github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

type fileAccessGrantSnapshot struct {
	ID        string   `json:"id"`
	DeviceID  string   `json:"device_id"`
	Role      string   `json:"role"`
	Access    string   `json:"access"`
	Roots     []string `json:"roots"`
	CreatedAt int64    `json:"created_at"`
	UpdatedAt int64    `json:"updated_at"`
}

type createFileAccessGrantBody struct {
	Role   string   `json:"role"`
	Access string   `json:"access"`
	Roots  []string `json:"roots"`
}

func fileAccessGrantSnapshotFromRow(row storegen.FileAccessGrant) (fileAccessGrantSnapshot, error) {
	roots, err := decodeFilePolicyRoots(row.RootsJson)
	if err != nil {
		return fileAccessGrantSnapshot{}, err
	}
	return fileAccessGrantSnapshot{
		ID: row.ID, DeviceID: row.DeviceID, Role: row.Role, Access: row.Access,
		Roots: roots, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, nil
}

func normalizeFileAccessGrantInput(role, access string, roots []string, osType string) (string, string, []string, error) {
	role = stringsLowerTrim(role)
	access = stringsLowerTrim(access)
	if role != "operator" && role != "viewer" {
		return "", "", nil, errors.New("papel deve ser operator ou viewer")
	}
	if access != "read" && access != "write" {
		return "", "", nil, errors.New("acesso deve ser read ou write")
	}
	if role == "viewer" && access == "write" {
		return "", "", nil, errors.New("viewer pode receber somente concessão de leitura")
	}
	rule, err := normalizeFilePolicyRule(fileAccessRule{Mode: "allowlist", Roots: roots}, osType)
	if err != nil {
		return "", "", nil, err
	}
	return role, access, rule.Roots, nil
}

func stringsLowerTrim(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func fileAccessGrantAllows(row storegen.FileAccessGrant, path, osType, access string) bool {
	if row.Access != access && !(access == "read" && row.Access == "write") {
		return false
	}
	roots, err := decodeFilePolicyRoots(row.RootsJson)
	if err != nil {
		return false
	}
	if len(roots) == 0 {
		return true
	}
	for _, root := range roots {
		if filePolicyPathWithin(path, root, osType) {
			return true
		}
	}
	return false
}

func (s *Server) validateDeviceFileRBACAccess(ctx context.Context, user storegen.User, device storegen.Device, path, access string) (int, string, string) {
	resolution, err := s.resolveDeviceFileRBACAccess(ctx, user, device, path, access)
	if err != nil {
		s.logger.Error("resolver autorização de arquivos", "device_id", device.ID, "user_id", user.ID, "role", user.Role, "error", err)
		return http.StatusInternalServerError, "internal_error", "erro interno"
	}
	if resolution.Allowed {
		return 0, "", ""
	}
	s.audit(ctx, nullString(user.ID), "device.file_access_denied", "device", device.ID, map[string]any{
		"path": path, "access": access, "reason": "rbac", "role": user.Role, "source": resolution.Source,
		"effective_access": resolution.EffectiveAccess, "override_id": resolution.OverrideID, "group_override_count": resolution.GroupOverrideCount,
	}, "")
	switch resolution.Source {
	case "device_override":
		return http.StatusForbidden, "file_access_forbidden", fmt.Sprintf("a exceção individual deste dispositivo concede acesso de %s ao usuário; acesso de %s não é permitido", resolution.EffectiveAccess, access)
	case "group_override":
		return http.StatusForbidden, "file_access_forbidden", fmt.Sprintf("a exceção de grupo aplicável concede acesso de %s ao usuário; acesso de %s não é permitido", resolution.EffectiveAccess, access)
	case "role", "role_policy":
		return http.StatusForbidden, "file_access_forbidden", fmt.Sprintf("o papel %s não possui concessão de %s para este dispositivo/caminho", user.Role, access)
	default:
		return http.StatusForbidden, "file_access_forbidden", "o usuário não possui autorização para este acesso de arquivos"
	}
}

func (s *Server) validateDeviceFileAccessWithUser(ctx context.Context, user storegen.User, device storegen.Device, path, access string) (int, string, string) {
	if status, code, message := s.validateDeviceFileRBACAccess(ctx, user, device, path, access); code != "" {
		return status, code, message
	}
	return s.validateDeviceFilePolicyAccess(ctx, device, path, access)
}

func (s *Server) validateDeviceFileAccessForUserID(ctx context.Context, userID sql.NullString, device storegen.Device, path, access string) (int, string, string) {
	if !userID.Valid || userID.String == "" {
		return http.StatusForbidden, "file_access_forbidden", "o criador da operação não está mais disponível"
	}
	user, err := s.queries.GetUserByID(ctx, userID.String)
	if err != nil || user.IsActive != 1 {
		return http.StatusForbidden, "file_access_forbidden", "o criador da operação não está mais ativo"
	}
	return s.validateDeviceFileAccessWithUser(ctx, user, device, path, access)
}

func (s *Server) handleListDeviceFileAccessGrants(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	device, status, code, message := s.getPolicyDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	rows, err := s.queries.ListFileAccessGrantsForDevice(r.Context(), device.ID)
	if err != nil {
		s.logger.Error("listar concessões de arquivos", "device_id", device.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	grants := make([]fileAccessGrantSnapshot, 0, len(rows))
	for _, row := range rows {
		grant, err := fileAccessGrantSnapshotFromRow(row)
		if err != nil {
			s.logger.Error("decodificar concessão de arquivos", "grant_id", row.ID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		grants = append(grants, grant)
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": grants})
}

func (s *Server) handleCreateDeviceFileAccessGrant(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	device, status, code, message := s.getPolicyDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	var body createFileAccessGrantBody
	if !decodeJSON(w, r, &body) {
		return
	}
	role, access, roots, err := normalizeFileAccessGrantInput(body.Role, body.Access, body.Roots, device.OsType.String)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_file_access_grant", err.Error())
		return
	}
	encodedRoots, err := encodeFilePolicyRoots(roots)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	grantID, err := auth.NewID("fag")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	row, err := s.queries.CreateFileAccessGrant(r.Context(), storegen.CreateFileAccessGrantParams{
		ID: grantID, DeviceID: device.ID, Role: role, Access: access, RootsJson: encodedRoots,
		CreatedBy: nullString(current.User.ID), CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		s.logger.Error("criar concessão de arquivos", "device_id", device.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	grant, err := fileAccessGrantSnapshotFromRow(row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.file_access_grant_created", "device", device.ID, map[string]any{
		"grant_id": row.ID, "role": row.Role, "access": row.Access, "roots": roots,
	}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{"grant": grant})
}

func (s *Server) handleDeleteFileAccessGrant(w http.ResponseWriter, r *http.Request) {
	grantID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	row, err := s.queries.GetFileAccessGrantByID(r.Context(), grantID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "file_access_grant_not_found", "concessão de arquivos não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar concessão de arquivos", "grant_id", grantID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	deleted, err := s.queries.DeleteFileAccessGrant(r.Context(), grantID)
	if err != nil {
		s.logger.Error("remover concessão de arquivos", "grant_id", grantID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "file_access_grant_not_found", "concessão de arquivos não encontrada")
		return
	}
	roots, _ := decodeFilePolicyRoots(row.RootsJson)
	s.audit(r.Context(), nullString(current.User.ID), "device.file_access_grant_deleted", "device", row.DeviceID, map[string]any{
		"grant_id": row.ID, "role": row.Role, "access": row.Access, "roots": roots,
	}, requestIP(r))
	w.WriteHeader(http.StatusNoContent)
}

func userCanAccessFileJob(user storegen.User, createdBy sql.NullString) bool {
	return hasFullAccessRole(user.Role) || (createdBy.Valid && createdBy.String == user.ID)
}

func writeFileJobForbidden(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "file_job_forbidden", "você só pode consultar ou cancelar trabalhos de arquivos criados pelo próprio usuário")
}
