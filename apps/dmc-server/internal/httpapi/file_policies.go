package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	pathpkg "path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	storegen "github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const maxFilePolicyRootsPerRule = 32

type fileAccessRule struct {
	Mode  string   `json:"mode"`
	Roots []string `json:"roots"`
}

type deviceFilePolicySnapshot struct {
	DeviceID  string         `json:"device_id"`
	Read      fileAccessRule `json:"read"`
	Write     fileAccessRule `json:"write"`
	UpdatedAt int64          `json:"updated_at,omitempty"`
}

type putDeviceFilePolicyBody struct {
	Read  fileAccessRule `json:"read"`
	Write fileAccessRule `json:"write"`
}

func defaultDeviceFilePolicy(deviceID string) deviceFilePolicySnapshot {
	return deviceFilePolicySnapshot{
		DeviceID: deviceID,
		Read:     fileAccessRule{Mode: "unrestricted", Roots: []string{}},
		Write:    fileAccessRule{Mode: "unrestricted", Roots: []string{}},
	}
}

func decodeFilePolicyRoots(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return []string{}, nil
	}
	var roots []string
	if err := json.Unmarshal([]byte(raw), &roots); err != nil {
		return nil, err
	}
	return roots, nil
}

func deviceFilePolicySnapshotFromRow(row storegen.DeviceFilePolicy) (deviceFilePolicySnapshot, error) {
	readRoots, err := decodeFilePolicyRoots(row.ReadRootsJson)
	if err != nil {
		return deviceFilePolicySnapshot{}, err
	}
	writeRoots, err := decodeFilePolicyRoots(row.WriteRootsJson)
	if err != nil {
		return deviceFilePolicySnapshot{}, err
	}
	return deviceFilePolicySnapshot{
		DeviceID:  row.DeviceID,
		Read:      fileAccessRule{Mode: row.ReadMode, Roots: readRoots},
		Write:     fileAccessRule{Mode: row.WriteMode, Roots: writeRoots},
		UpdatedAt: row.UpdatedAt,
	}, nil
}

func normalizeFilePolicyPath(path, osType string) string {
	normalized := strings.TrimSpace(path)
	if normalized == "" {
		return ""
	}
	windows := !strings.EqualFold(osType, "linux")
	if windows {
		normalized = strings.ReplaceAll(normalized, `\`, "/")
	}
	unc := windows && strings.HasPrefix(normalized, "//")
	if unc {
		normalized = "/" + strings.TrimLeft(normalized, "/")
	}
	normalized = pathpkg.Clean(normalized)
	if unc && normalized != "/" {
		normalized = "/" + normalized
	}
	if windows {
		normalized = strings.ToLower(normalized)
	}
	return normalized
}

func remotePathIsAbsolute(path, osType string) bool {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return false
	}
	if strings.EqualFold(osType, "linux") {
		return strings.HasPrefix(trimmed, "/")
	}
	if strings.HasPrefix(trimmed, `\\`) || strings.HasPrefix(trimmed, "//") {
		return true
	}
	if len(trimmed) < 3 || trimmed[1] != ':' {
		return false
	}
	drive := trimmed[0]
	return (drive >= 'a' && drive <= 'z' || drive >= 'A' && drive <= 'Z') && (trimmed[2] == '/' || trimmed[2] == '\\')
}

func filePolicyPathWithin(path, root, osType string) bool {
	normalizedPath := normalizeFilePolicyPath(path, osType)
	normalizedRoot := normalizeFilePolicyPath(root, osType)
	if normalizedPath == "" || normalizedRoot == "" {
		return false
	}
	if normalizedPath == normalizedRoot {
		return true
	}
	prefix := normalizedRoot
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return strings.HasPrefix(normalizedPath, prefix)
}

func filePolicyRuleAllows(rule fileAccessRule, path, osType string) bool {
	switch rule.Mode {
	case "", "unrestricted":
		return true
	case "allowlist":
		if !remotePathIsAbsolute(path, osType) {
			return false
		}
		for _, root := range rule.Roots {
			if filePolicyPathWithin(path, root, osType) {
				return true
			}
		}
		return false
	case "denylist":
		if !remotePathIsAbsolute(path, osType) {
			return false
		}
		for _, root := range rule.Roots {
			if filePolicyPathWithin(path, root, osType) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (s *Server) loadDeviceFilePolicy(ctx context.Context, deviceID string) (deviceFilePolicySnapshot, error) {
	row, err := s.queries.GetDeviceFilePolicy(ctx, deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultDeviceFilePolicy(deviceID), nil
	}
	if err != nil {
		return deviceFilePolicySnapshot{}, err
	}
	return deviceFilePolicySnapshotFromRow(row)
}

func (s *Server) validateDeviceFilePolicyAccess(ctx context.Context, device storegen.Device, path, access string) (int, string, string) {
	policy, err := s.loadDeviceFilePolicy(ctx, device.ID)
	if err != nil {
		s.logger.Error("carregar política de arquivos do dispositivo", "device_id", device.ID, "error", err)
		return http.StatusInternalServerError, "internal_error", "erro interno"
	}
	rule := policy.Read
	accessLabel := "leitura"
	if access == "write" {
		rule = policy.Write
		accessLabel = "escrita"
	}
	if filePolicyRuleAllows(rule, path, device.OsType.String) {
		return 0, "", ""
	}
	actor := sql.NullString{}
	if current, ok := ctx.Value(authContextKey{}).(authContext); ok {
		actor = nullString(current.User.ID)
	}
	s.audit(ctx, actor, "device.file_access_denied", "device", device.ID, map[string]any{
		"path": path, "access": access, "mode": rule.Mode,
	}, "")
	return http.StatusForbidden, "file_policy_denied", fmt.Sprintf("a política de arquivos do dispositivo não permite acesso de %s a este caminho", accessLabel)
}

func validFilePolicyMode(mode string) bool {
	return mode == "unrestricted" || mode == "allowlist" || mode == "denylist"
}

func cleanFilePolicyPathForStorage(path, osType string) string {
	trimmed := strings.TrimSpace(path)
	if strings.EqualFold(osType, "linux") {
		return pathpkg.Clean(trimmed)
	}
	normalized := strings.ReplaceAll(trimmed, `\`, "/")
	unc := strings.HasPrefix(normalized, "//")
	if unc {
		normalized = "/" + strings.TrimLeft(normalized, "/")
	}
	cleaned := pathpkg.Clean(normalized)
	if unc && cleaned != "/" {
		cleaned = "/" + cleaned
	}
	if len(cleaned) == 2 && cleaned[1] == ':' {
		cleaned += "/"
	}
	return strings.ReplaceAll(cleaned, "/", `\`)
}

func normalizeFilePolicyRule(rule fileAccessRule, osType string) (fileAccessRule, error) {
	rule.Mode = strings.ToLower(strings.TrimSpace(rule.Mode))
	if rule.Mode == "" {
		return rule, errors.New("modo é obrigatório e deve ser unrestricted, allowlist ou denylist")
	}
	if !validFilePolicyMode(rule.Mode) {
		return rule, errors.New("modo deve ser unrestricted, allowlist ou denylist")
	}
	if rule.Mode == "unrestricted" {
		if len(rule.Roots) != 0 {
			return rule, errors.New("raízes devem ficar vazias quando o modo é unrestricted")
		}
		return fileAccessRule{Mode: rule.Mode, Roots: []string{}}, nil
	}
	if len(rule.Roots) > maxFilePolicyRootsPerRule {
		return rule, fmt.Errorf("use no máximo %d raízes por regra", maxFilePolicyRootsPerRule)
	}
	normalizedRoots := make([]string, 0, len(rule.Roots))
	seen := map[string]bool{}
	for _, root := range rule.Roots {
		trimmed := strings.TrimSpace(root)
		if !validRequestedFilePath(trimmed) {
			return rule, errors.New("raízes da política devem ter até 4096 bytes e não conter NUL")
		}
		if !remotePathIsAbsolute(trimmed, osType) {
			return rule, fmt.Errorf("raiz %q precisa ser um caminho absoluto compatível com o sistema do dispositivo", trimmed)
		}
		normalized := normalizeFilePolicyPath(trimmed, osType)
		if normalized == "" || seen[normalized] {
			continue
		}
		seen[normalized] = true
		normalizedRoots = append(normalizedRoots, cleanFilePolicyPathForStorage(trimmed, osType))
	}
	return fileAccessRule{Mode: rule.Mode, Roots: normalizedRoots}, nil
}

func encodeFilePolicyRoots(roots []string) (string, error) {
	if roots == nil {
		roots = []string{}
	}
	encoded, err := json.Marshal(roots)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func (s *Server) getPolicyDevice(ctx context.Context, deviceID string) (storegen.Device, int, string, string) {
	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return device, http.StatusNotFound, "device_not_found", "dispositivo não encontrado"
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para política de arquivos", "device_id", deviceID, "error", err)
		return device, http.StatusInternalServerError, "internal_error", "erro interno"
	}
	if !device.OsType.Valid || !remoteOperationsPlatformSupported(strings.ToLower(device.OsType.String)) {
		return device, http.StatusConflict, "unsupported_platform", "a política de arquivos exige um dispositivo Windows ou Linux com sistema identificado"
	}
	return device, 0, "", ""
}

func (s *Server) handleGetDeviceFilePolicy(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	device, status, code, message := s.getPolicyDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	policy, err := s.loadDeviceFilePolicy(r.Context(), device.ID)
	if err != nil {
		s.logger.Error("carregar política de arquivos", "device_id", device.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"policy": policy})
}

func (s *Server) handlePutDeviceFilePolicy(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	device, status, code, message := s.getPolicyDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	var body putDeviceFilePolicyBody
	if !decodeJSON(w, r, &body) {
		return
	}
	readRule, err := normalizeFilePolicyRule(body.Read, device.OsType.String)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_file_policy", "leitura: "+err.Error())
		return
	}
	writeRule, err := normalizeFilePolicyRule(body.Write, device.OsType.String)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_file_policy", "escrita: "+err.Error())
		return
	}
	readRoots, err := encodeFilePolicyRoots(readRule.Roots)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeRoots, err := encodeFilePolicyRoots(writeRule.Roots)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	if err := s.queries.UpsertDeviceFilePolicy(r.Context(), storegen.UpsertDeviceFilePolicyParams{
		DeviceID: device.ID, ReadMode: readRule.Mode, ReadRootsJson: readRoots,
		WriteMode: writeRule.Mode, WriteRootsJson: writeRoots, UpdatedBy: nullString(current.User.ID),
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		s.logger.Error("salvar política de arquivos", "device_id", device.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	policy := deviceFilePolicySnapshot{DeviceID: device.ID, Read: readRule, Write: writeRule, UpdatedAt: now}
	s.audit(r.Context(), nullString(current.User.ID), "device.file_policy_updated", "device", device.ID, map[string]any{
		"read_mode": readRule.Mode, "read_roots": readRule.Roots, "write_mode": writeRule.Mode, "write_roots": writeRule.Roots,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"policy": policy})
}

func (s *Server) handleDeleteDeviceFilePolicy(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	device, status, code, message := s.getPolicyDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	if err := s.queries.DeleteDeviceFilePolicy(r.Context(), device.ID); err != nil {
		s.logger.Error("remover política de arquivos", "device_id", device.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.file_policy_updated", "device", device.ID, map[string]any{
		"read_mode": "unrestricted", "read_roots": []string{}, "write_mode": "unrestricted", "write_roots": []string{}, "reset": true,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"policy": defaultDeviceFilePolicy(device.ID)})
}
