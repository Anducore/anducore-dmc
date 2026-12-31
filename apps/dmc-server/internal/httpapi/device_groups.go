package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const (
	maxDeviceGroupNameRunes        = 80
	maxDeviceGroupDescriptionRunes = 240
	maxDeviceGroupMembersPerWrite  = 1000
)

type deviceGroupSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type deviceGroupResponse struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	MemberCount int      `json:"member_count"`
	DeviceIDs   []string `json:"device_ids"`
	CreatedBy   string   `json:"created_by,omitempty"`
	CreatedAt   int64    `json:"created_at"`
	UpdatedAt   int64    `json:"updated_at"`
}

type deviceGroupMutationRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

type replaceDeviceGroupMembersRequest struct {
	DeviceIDs *[]string `json:"device_ids"`
}

func validateDeviceGroupText(name, description string) (string, string, string, string) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" {
		return "", "", "empty_device_group_name", "o nome do grupo não pode estar vazio"
	}
	if utf8.RuneCountInString(name) > maxDeviceGroupNameRunes {
		return "", "", "device_group_name_too_long", "o nome do grupo excede o limite de 80 caracteres"
	}
	if utf8.RuneCountInString(description) > maxDeviceGroupDescriptionRunes {
		return "", "", "device_group_description_too_long", "a descrição do grupo excede o limite de 240 caracteres"
	}
	for _, character := range name + description {
		if unicode.IsControl(character) || unicode.Is(unicode.Cf, character) {
			return "", "", "invalid_device_group_text", "nome e descrição do grupo não podem conter caracteres de controle"
		}
	}
	return name, description, "", ""
}

func newDeviceGroupResponse(id, name, description, createdBy string, createdAt, updatedAt int64, deviceIDs []string) deviceGroupResponse {
	if deviceIDs == nil {
		deviceIDs = []string{}
	}
	response := deviceGroupResponse{
		ID:          id,
		Name:        name,
		Description: description,
		MemberCount: len(deviceIDs),
		DeviceIDs:   deviceIDs,
		CreatedAt:   createdAt,
		UpdatedAt:   updatedAt,
	}
	if createdBy != "" {
		response.CreatedBy = createdBy
	}
	return response
}

func deviceIDsByGroup(rows []storegen.ListDeviceGroupMembershipsRow) map[string][]string {
	result := make(map[string][]string)
	for _, row := range rows {
		result[row.GroupID] = append(result[row.GroupID], row.DeviceID)
	}
	return result
}

func deviceGroupSummariesByDevice(rows []storegen.ListDeviceGroupMembershipsRow) map[string][]deviceGroupSummary {
	result := make(map[string][]deviceGroupSummary)
	for _, row := range rows {
		result[row.DeviceID] = append(result[row.DeviceID], deviceGroupSummary{ID: row.GroupID, Name: row.GroupName})
	}
	return result
}

func deviceGroupSummariesForDevice(rows []storegen.ListDeviceGroupMembershipsForDeviceRow) []deviceGroupSummary {
	groups := make([]deviceGroupSummary, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, deviceGroupSummary{ID: row.GroupID, Name: row.GroupName})
	}
	return groups
}

func (s *Server) deviceGroupResponseByID(r *http.Request, groupID string) (deviceGroupResponse, error) {
	group, err := s.queries.GetDeviceGroupByID(r.Context(), groupID)
	if err != nil {
		return deviceGroupResponse{}, err
	}
	deviceIDs, err := s.queries.ListDeviceGroupMemberIDs(r.Context(), group.ID)
	if err != nil {
		return deviceGroupResponse{}, err
	}
	createdBy := ""
	if group.CreatedBy.Valid {
		createdBy = group.CreatedBy.String
	}
	return newDeviceGroupResponse(group.ID, group.Name, group.Description, createdBy, group.CreatedAt, group.UpdatedAt, deviceIDs), nil
}

func (s *Server) loadDeviceGroupForAdminMutation(w http.ResponseWriter, r *http.Request, groupID string) (storegen.DeviceGroup, bool) {
	group, err := s.queries.GetDeviceGroupByID(r.Context(), groupID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_group_not_found", "grupo de dispositivos não encontrado")
		return storegen.DeviceGroup{}, false
	}
	if err != nil {
		s.logger.Error("consultar grupo de dispositivos", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return storegen.DeviceGroup{}, false
	}
	return group, true
}

func (s *Server) deviceGroupNameConflict(r *http.Request, name, excludeID string) (bool, bool) {
	existing, err := s.queries.GetDeviceGroupByName(r.Context(), name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, true
	}
	if err != nil {
		s.logger.Error("consultar nome de grupo de dispositivos", "error", err)
		return false, false
	}
	return existing.ID != excludeID, true
}

func (s *Server) handleListDeviceGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := s.queries.ListDeviceGroups(r.Context())
	if err != nil {
		s.logger.Error("listar grupos de dispositivos", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	memberships, err := s.queries.ListDeviceGroupMemberships(r.Context())
	if err != nil {
		s.logger.Error("listar associações de grupos de dispositivos", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	deviceIDs := deviceIDsByGroup(memberships)
	response := make([]deviceGroupResponse, 0, len(groups))
	for _, group := range groups {
		createdBy := ""
		if group.CreatedBy.Valid {
			createdBy = group.CreatedBy.String
		}
		response = append(response, newDeviceGroupResponse(group.ID, group.Name, group.Description, createdBy, group.CreatedAt, group.UpdatedAt, deviceIDs[group.ID]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": response})
}

func (s *Server) handleGetDeviceGroup(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "id")
	group, err := s.deviceGroupResponseByID(r, groupID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_group_not_found", "grupo de dispositivos não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar grupo de dispositivos", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"group": group})
}

func (s *Server) handleCreateDeviceGroup(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var body deviceGroupMutationRequest
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Name == nil {
		writeError(w, http.StatusBadRequest, "empty_device_group_name", "o nome do grupo não pode estar vazio")
		return
	}
	description := ""
	if body.Description != nil {
		description = *body.Description
	}
	name, description, code, message := validateDeviceGroupText(*body.Name, description)
	if code != "" {
		writeError(w, http.StatusBadRequest, code, message)
		return
	}
	conflict, ok := s.deviceGroupNameConflict(r, name, "")
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if conflict {
		writeError(w, http.StatusConflict, "device_group_name_conflict", "já existe um grupo de dispositivos com esse nome")
		return
	}
	groupID, err := auth.NewID("grp")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	group, err := s.queries.CreateDeviceGroup(r.Context(), storegen.CreateDeviceGroupParams{
		ID: groupID, Name: name, Description: description, CreatedBy: nullString(current.User.ID), CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		s.logger.Error("criar grupo de dispositivos", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device_group.created", "device_group", group.ID, map[string]any{
		"name": group.Name, "description_length": utf8.RuneCountInString(group.Description),
	}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{"group": newDeviceGroupResponse(group.ID, group.Name, group.Description, current.User.ID, group.CreatedAt, group.UpdatedAt, []string{})})
}

func (s *Server) handleUpdateDeviceGroup(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	groupID := chi.URLParam(r, "id")
	group, ok := s.loadDeviceGroupForAdminMutation(w, r, groupID)
	if !ok {
		return
	}
	var body deviceGroupMutationRequest
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Name == nil && body.Description == nil {
		writeError(w, http.StatusBadRequest, "empty_device_group_update", "informe nome ou descrição para atualizar o grupo")
		return
	}
	name := group.Name
	description := group.Description
	if body.Name != nil {
		name = *body.Name
	}
	if body.Description != nil {
		description = *body.Description
	}
	name, description, code, message := validateDeviceGroupText(name, description)
	if code != "" {
		writeError(w, http.StatusBadRequest, code, message)
		return
	}
	conflict, ok := s.deviceGroupNameConflict(r, name, group.ID)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if conflict {
		writeError(w, http.StatusConflict, "device_group_name_conflict", "já existe um grupo de dispositivos com esse nome")
		return
	}
	rows, err := s.queries.UpdateDeviceGroup(r.Context(), storegen.UpdateDeviceGroupParams{
		Name: name, Description: description, UpdatedAt: time.Now().UnixMilli(), ID: group.ID,
	})
	if err != nil {
		s.logger.Error("atualizar grupo de dispositivos", "group_id", group.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if rows == 0 {
		writeError(w, http.StatusNotFound, "device_group_not_found", "grupo de dispositivos não encontrado")
		return
	}
	response, err := s.deviceGroupResponseByID(r, group.ID)
	if err != nil {
		s.logger.Error("consultar grupo de dispositivos atualizado", "group_id", group.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device_group.updated", "device_group", group.ID, map[string]any{
		"old_name": group.Name, "name": name, "description_changed": group.Description != description,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"group": response})
}

func (s *Server) handleDeleteDeviceGroup(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	groupID := chi.URLParam(r, "id")
	group, ok := s.loadDeviceGroupForAdminMutation(w, r, groupID)
	if !ok {
		return
	}
	deviceIDs, err := s.queries.ListDeviceGroupMemberIDs(r.Context(), group.ID)
	if err != nil {
		s.logger.Error("listar membros antes de excluir grupo", "group_id", group.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	fileOverrideCount, err := s.queries.CountFileAccessOverridesForGroup(r.Context(), nullString(group.ID))
	if err != nil {
		s.logger.Error("contar exceções de arquivos antes de excluir grupo", "group_id", group.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	remoteOverrideCount, err := s.queries.CountRemoteAccessOverridesForGroup(r.Context(), nullString(group.ID))
	if err != nil {
		s.logger.Error("contar exceções de acesso remoto antes de excluir grupo", "group_id", group.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	consentPolicyRemoved := ""
	if consentPolicy, err := s.queries.GetDeviceGroupConsentPolicy(r.Context(), group.ID); err == nil {
		consentPolicyRemoved = consentPolicy.ConsentMode
	} else if !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("consultar política de consentimento antes de excluir grupo", "group_id", group.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	rows, err := s.queries.DeleteDeviceGroup(r.Context(), group.ID)
	if err != nil {
		s.logger.Error("excluir grupo de dispositivos", "group_id", group.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if rows == 0 {
		writeError(w, http.StatusNotFound, "device_group_not_found", "grupo de dispositivos não encontrado")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device_group.deleted", "device_group", group.ID, map[string]any{
		"name": group.Name, "member_count": len(deviceIDs), "file_access_override_count": fileOverrideCount, "remote_access_override_count": remoteOverrideCount, "consent_policy_removed": consentPolicyRemoved,
	}, requestIP(r))
	w.WriteHeader(http.StatusNoContent)
}

func normalizeDeviceGroupMemberIDs(input []string) ([]string, string, string) {
	if len(input) > maxDeviceGroupMembersPerWrite {
		return nil, "too_many_device_group_members", "uma atualização de membros aceita no máximo 1000 dispositivos"
	}
	seen := make(map[string]struct{}, len(input))
	result := make([]string, 0, len(input))
	for _, rawID := range input {
		deviceID := strings.TrimSpace(rawID)
		if deviceID == "" || len(deviceID) > 128 || strings.ContainsRune(deviceID, '\x00') {
			return nil, "invalid_device_group_member", "a lista de membros contém um identificador de dispositivo inválido"
		}
		if _, exists := seen[deviceID]; exists {
			continue
		}
		seen[deviceID] = struct{}{}
		result = append(result, deviceID)
	}
	return result, "", ""
}

func (s *Server) handleReplaceDeviceGroupMembers(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	groupID := chi.URLParam(r, "id")
	if _, ok := s.loadDeviceGroupForAdminMutation(w, r, groupID); !ok {
		return
	}
	var body replaceDeviceGroupMembersRequest
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.DeviceIDs == nil {
		writeError(w, http.StatusBadRequest, "missing_device_group_members", "informe device_ids como uma lista, mesmo que vazia")
		return
	}
	desiredIDs, code, message := normalizeDeviceGroupMemberIDs(*body.DeviceIDs)
	if code != "" {
		writeError(w, http.StatusBadRequest, code, message)
		return
	}
	for _, deviceID := range desiredIDs {
		_, err := s.queries.GetDeviceByID(r.Context(), deviceID)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusBadRequest, "device_group_member_not_found", "a lista de membros contém um dispositivo inexistente")
			return
		}
		if err != nil {
			s.logger.Error("validar dispositivo para grupo", "group_id", groupID, "device_id", deviceID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.logger.Error("iniciar transação de membros de grupo", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	defer tx.Rollback()
	queries := s.queries.WithTx(tx)
	if _, err := queries.GetDeviceGroupByID(r.Context(), groupID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_group_not_found", "grupo de dispositivos não encontrado")
		return
	} else if err != nil {
		s.logger.Error("revalidar grupo de dispositivos", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	existingIDs, err := queries.ListDeviceGroupMemberIDs(r.Context(), groupID)
	if err != nil {
		s.logger.Error("listar membros atuais do grupo", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	existing := make(map[string]struct{}, len(existingIDs))
	for _, deviceID := range existingIDs {
		existing[deviceID] = struct{}{}
	}
	desired := make(map[string]struct{}, len(desiredIDs))
	for _, deviceID := range desiredIDs {
		desired[deviceID] = struct{}{}
	}
	added := make([]string, 0)
	for _, deviceID := range desiredIDs {
		if _, exists := existing[deviceID]; !exists {
			added = append(added, deviceID)
		}
	}
	removed := make([]string, 0)
	for _, deviceID := range existingIDs {
		if _, wanted := desired[deviceID]; !wanted {
			removed = append(removed, deviceID)
		}
	}
	now := time.Now().UnixMilli()
	for _, deviceID := range removed {
		if _, err := queries.DeleteDeviceGroupMembership(r.Context(), storegen.DeleteDeviceGroupMembershipParams{GroupID: groupID, DeviceID: deviceID}); err != nil {
			s.logger.Error("remover membro de grupo", "group_id", groupID, "device_id", deviceID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
	}
	for _, deviceID := range added {
		if err := queries.CreateDeviceGroupMembership(r.Context(), storegen.CreateDeviceGroupMembershipParams{
			GroupID: groupID, DeviceID: deviceID, CreatedBy: nullString(current.User.ID), CreatedAt: now,
		}); err != nil {
			s.logger.Error("adicionar membro de grupo", "group_id", groupID, "device_id", deviceID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
	}
	if len(added) > 0 || len(removed) > 0 {
		if err := queries.TouchDeviceGroup(r.Context(), storegen.TouchDeviceGroupParams{UpdatedAt: now, ID: groupID}); err != nil {
			s.logger.Error("atualizar timestamp do grupo", "group_id", groupID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		s.logger.Error("confirmar membros de grupo", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if len(added) > 0 || len(removed) > 0 {
		s.audit(r.Context(), nullString(current.User.ID), "device_group.membership_updated", "device_group", groupID, map[string]any{
			"added_device_ids": added, "removed_device_ids": removed, "added_count": len(added), "removed_count": len(removed), "member_count": len(desiredIDs),
		}, requestIP(r))
		// A proteção contra desinstalação depende da composição dos grupos:
		// dispositivos que entraram ou saíram precisam receber o novo conjunto
		// efetivo de verificadores.
		affected := append(append([]string{}, added...), removed...)
		go func() {
			for _, deviceID := range affected {
				s.pushUninstallProtection(context.Background(), deviceID)
			}
		}()
	}
	response, err := s.deviceGroupResponseByID(r, groupID)
	if err != nil {
		s.logger.Error("consultar grupo após atualizar membros", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"group": response})
}

// handleAddDeviceGroupMember adiciona um único dispositivo ao grupo — caminho
// usado pelo menu de ações rápidas da lista de dispositivos, onde o operador
// não está editando a composição inteira do grupo.
func (s *Server) handleAddDeviceGroupMember(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	groupID := chi.URLParam(r, "id")
	deviceID := chi.URLParam(r, "deviceId")
	if _, ok := s.loadDeviceGroupForAdminMutation(w, r, groupID); !ok {
		return
	}
	if _, err := s.queries.GetDeviceByID(r.Context(), deviceID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	} else if err != nil {
		s.logger.Error("validar dispositivo para grupo", "group_id", groupID, "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	memberIDs, err := s.queries.ListDeviceGroupMemberIDs(r.Context(), groupID)
	if err != nil {
		s.logger.Error("listar membros do grupo", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	for _, existing := range memberIDs {
		if existing == deviceID {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "already_member": true})
			return
		}
	}
	now := time.Now().UnixMilli()
	if err := s.queries.CreateDeviceGroupMembership(r.Context(), storegen.CreateDeviceGroupMembershipParams{
		GroupID: groupID, DeviceID: deviceID, CreatedBy: nullString(current.User.ID), CreatedAt: now,
	}); err != nil {
		s.logger.Error("adicionar membro de grupo", "group_id", groupID, "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.queries.TouchDeviceGroup(r.Context(), storegen.TouchDeviceGroupParams{UpdatedAt: now, ID: groupID}); err != nil {
		s.logger.Error("atualizar timestamp do grupo", "group_id", groupID, "error", err)
	}
	s.audit(r.Context(), nullString(current.User.ID), "device_group.membership_updated", "device_group", groupID, map[string]any{
		"added_device_ids": []string{deviceID}, "removed_device_ids": []string{}, "added_count": 1, "removed_count": 0, "member_count": len(memberIDs) + 1,
	}, requestIP(r))
	go s.pushUninstallProtection(context.Background(), deviceID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleRemoveDeviceGroupMember remove um único dispositivo do grupo — par do
// endpoint de adição individual usado pelo menu de ações rápidas.
func (s *Server) handleRemoveDeviceGroupMember(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	groupID := chi.URLParam(r, "id")
	deviceID := chi.URLParam(r, "deviceId")
	if _, ok := s.loadDeviceGroupForAdminMutation(w, r, groupID); !ok {
		return
	}
	removed, err := s.queries.DeleteDeviceGroupMembership(r.Context(), storegen.DeleteDeviceGroupMembershipParams{
		GroupID: groupID, DeviceID: deviceID,
	})
	if err != nil {
		s.logger.Error("remover membro de grupo", "group_id", groupID, "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if removed != 1 {
		writeError(w, http.StatusNotFound, "device_group_member_not_found", "o dispositivo não pertence a este grupo")
		return
	}
	now := time.Now().UnixMilli()
	if err := s.queries.TouchDeviceGroup(r.Context(), storegen.TouchDeviceGroupParams{UpdatedAt: now, ID: groupID}); err != nil {
		s.logger.Error("atualizar timestamp do grupo", "group_id", groupID, "error", err)
	}
	memberIDs, err := s.queries.ListDeviceGroupMemberIDs(r.Context(), groupID)
	memberCount := 0
	if err == nil {
		memberCount = len(memberIDs)
	}
	s.audit(r.Context(), nullString(current.User.ID), "device_group.membership_updated", "device_group", groupID, map[string]any{
		"added_device_ids": []string{}, "removed_device_ids": []string{deviceID}, "added_count": 0, "removed_count": 1, "member_count": memberCount,
	}, requestIP(r))
	go s.pushUninstallProtection(context.Background(), deviceID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
