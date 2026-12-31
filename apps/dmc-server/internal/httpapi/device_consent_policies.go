package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

// A política de consentimento local resolve em três níveis, do mais amplo ao
// mais específico: global do servidor, grupo de dispositivos e exceção própria
// do dispositivo. O nível mais específico prevalece (dispositivo > grupo >
// global); tempo limite nulo em um nível herda o tempo limite do nível
// seguinte que o defina. Quando o dispositivo pertence a vários grupos com
// política, vence a mais protetiva do usuário local (consent > notify >
// disabled) e, em empate de modo, o menor tempo limite não nulo. Somente
// administradores gerenciam exceções porque reduzir consentimento enfraquece
// a proteção do usuário local; toda alteração é auditada.

type deviceConsentPolicySnapshot struct {
	ConsentMode           string `json:"consent_mode"`
	ConsentTimeoutSeconds *int64 `json:"consent_timeout_seconds"`
	CreatedAt             int64  `json:"created_at"`
	UpdatedAt             int64  `json:"updated_at"`
}

type deviceGroupConsentPolicySnapshot struct {
	GroupID               string `json:"group_id"`
	GroupName             string `json:"group_name"`
	ConsentMode           string `json:"consent_mode"`
	ConsentTimeoutSeconds *int64 `json:"consent_timeout_seconds"`
	CreatedAt             int64  `json:"created_at"`
	UpdatedAt             int64  `json:"updated_at"`
}

type consentModeTimeoutPair struct {
	ConsentMode           string `json:"consent_mode"`
	ConsentTimeoutSeconds uint32 `json:"consent_timeout_seconds"`
}

type deviceConsentPolicyView struct {
	Inherited bool                              `json:"inherited"`
	Source    string                            `json:"source"`
	Effective consentModeTimeoutPair            `json:"effective"`
	Override  *deviceConsentPolicySnapshot      `json:"override,omitempty"`
	Group     *deviceGroupConsentPolicySnapshot `json:"group,omitempty"`
}

type deviceGroupConsentPolicyView struct {
	Inherited bool                              `json:"inherited"`
	Override  *deviceGroupConsentPolicySnapshot `json:"override,omitempty"`
}

type deviceConsentPolicyUpdate struct {
	ConsentMode           string `json:"consent_mode"`
	ConsentTimeoutSeconds *int64 `json:"consent_timeout_seconds"`
}

// consentModeProtectiveness ordena os modos pela proteção oferecida ao usuário
// local; usado para escolher a política de grupo aplicável quando o dispositivo
// pertence a vários grupos com exceções diferentes.
func consentModeProtectiveness(mode string) int {
	switch mode {
	case remoteAccessConsentRequired:
		return 3
	case remoteAccessConsentNotify:
		return 2
	default:
		return 1
	}
}

// deviceGroupConsentPolicy escolhe a política de grupo aplicável ao
// dispositivo: o modo mais protetivo do usuário local e, em empate, o menor
// tempo limite não nulo.
func (s *Server) deviceGroupConsentPolicy(ctx context.Context, deviceID string) (storegen.ListDeviceGroupConsentPoliciesForDeviceRow, bool) {
	policies, err := s.queries.ListDeviceGroupConsentPoliciesForDevice(ctx, deviceID)
	if err != nil {
		s.logger.Error("listar políticas de consentimento de grupos do dispositivo", "device_id", deviceID, "error", err)
		return storegen.ListDeviceGroupConsentPoliciesForDeviceRow{}, false
	}
	if len(policies) == 0 {
		return storegen.ListDeviceGroupConsentPoliciesForDeviceRow{}, false
	}
	best := policies[0]
	for _, candidate := range policies[1:] {
		if consentModeProtectiveness(candidate.ConsentMode) > consentModeProtectiveness(best.ConsentMode) {
			best = candidate
			continue
		}
		if candidate.ConsentMode == best.ConsentMode && candidate.ConsentTimeoutSeconds.Valid &&
			(!best.ConsentTimeoutSeconds.Valid || candidate.ConsentTimeoutSeconds.Int64 < best.ConsentTimeoutSeconds.Int64) {
			best = candidate
		}
	}
	return best, true
}

// effectiveConsentSettings aplica a exceção do grupo e depois a do dispositivo
// sobre a política global. Tempo limite nulo em um nível herda o tempo limite
// do nível seguinte que o defina (grupo ou global).
func (s *Server) effectiveConsentSettings(ctx context.Context, deviceID string) serverSettings {
	settings := s.readServerSettings(ctx)
	if groupPolicy, ok := s.deviceGroupConsentPolicy(ctx, deviceID); ok {
		settings.RemoteAccessConsentMode = groupPolicy.ConsentMode
		if groupPolicy.ConsentTimeoutSeconds.Valid {
			settings.RemoteAccessConsentTimeoutSeconds = uint32(groupPolicy.ConsentTimeoutSeconds.Int64)
		}
	}
	policy, err := s.queries.GetDeviceConsentPolicy(ctx, deviceID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.logger.Error("ler política de consentimento do dispositivo", "device_id", deviceID, "error", err)
		}
		return normalizeServerSettings(settings)
	}
	settings.RemoteAccessConsentMode = policy.ConsentMode
	if policy.ConsentTimeoutSeconds.Valid {
		settings.RemoteAccessConsentTimeoutSeconds = uint32(policy.ConsentTimeoutSeconds.Int64)
	}
	return normalizeServerSettings(settings)
}

func consentPair(settings serverSettings) consentModeTimeoutPair {
	return consentModeTimeoutPair{ConsentMode: settings.RemoteAccessConsentMode, ConsentTimeoutSeconds: settings.RemoteAccessConsentTimeoutSeconds}
}

func groupConsentPolicySnapshot(row storegen.ListDeviceGroupConsentPoliciesForDeviceRow) *deviceGroupConsentPolicySnapshot {
	snapshot := &deviceGroupConsentPolicySnapshot{
		GroupID:     row.GroupID,
		GroupName:   row.GroupName,
		ConsentMode: row.ConsentMode,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
	if row.ConsentTimeoutSeconds.Valid {
		value := row.ConsentTimeoutSeconds.Int64
		snapshot.ConsentTimeoutSeconds = &value
	}
	return snapshot
}

func (s *Server) deviceConsentPolicyView(ctx context.Context, deviceID string) deviceConsentPolicyView {
	effective := s.effectiveConsentSettings(ctx, deviceID)
	view := deviceConsentPolicyView{Inherited: true, Source: "global", Effective: consentPair(effective)}
	if groupPolicy, ok := s.deviceGroupConsentPolicy(ctx, deviceID); ok {
		view.Source = "group"
		view.Group = groupConsentPolicySnapshot(groupPolicy)
	}
	policy, err := s.queries.GetDeviceConsentPolicy(ctx, deviceID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.logger.Error("ler política de consentimento do dispositivo", "device_id", deviceID, "error", err)
		}
		return view
	}
	view.Inherited = false
	view.Source = "device"
	snapshot := &deviceConsentPolicySnapshot{
		ConsentMode: policy.ConsentMode,
		CreatedAt:   policy.CreatedAt,
		UpdatedAt:   policy.UpdatedAt,
	}
	if policy.ConsentTimeoutSeconds.Valid {
		value := policy.ConsentTimeoutSeconds.Int64
		snapshot.ConsentTimeoutSeconds = &value
	}
	view.Override = snapshot
	return view
}

func (s *Server) deviceGroupConsentPolicyView(ctx context.Context, groupID string) deviceGroupConsentPolicyView {
	view := deviceGroupConsentPolicyView{Inherited: true}
	policy, err := s.queries.GetDeviceGroupConsentPolicy(ctx, groupID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.logger.Error("ler política de consentimento do grupo", "group_id", groupID, "error", err)
		}
		return view
	}
	view.Inherited = false
	snapshot := &deviceGroupConsentPolicySnapshot{
		GroupID:     policy.GroupID,
		ConsentMode: policy.ConsentMode,
		CreatedAt:   policy.CreatedAt,
		UpdatedAt:   policy.UpdatedAt,
	}
	if group, err := s.queries.GetDeviceGroupByID(ctx, groupID); err == nil {
		snapshot.GroupName = group.Name
	}
	if policy.ConsentTimeoutSeconds.Valid {
		value := policy.ConsentTimeoutSeconds.Int64
		snapshot.ConsentTimeoutSeconds = &value
	}
	view.Override = snapshot
	return view
}

func (s *Server) handleGetDeviceConsentPolicy(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceByID(r.Context(), deviceID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar dispositivo para política de consentimento", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	global := s.readServerSettings(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"policy": s.deviceConsentPolicyView(r.Context(), deviceID),
		"global": consentPair(global),
	})
}

// decodeConsentPolicyUpdate decodifica e valida o corpo das políticas de
// consentimento de dispositivo e de grupo; devolve o tempo limite pronto para
// persistir (nulo = herdar o nível inferior).
func decodeConsentPolicyUpdate(w http.ResponseWriter, r *http.Request, timeoutHint string) (deviceConsentPolicyUpdate, sql.NullInt64, bool) {
	var body deviceConsentPolicyUpdate
	if !decodeJSON(w, r, &body) {
		return deviceConsentPolicyUpdate{}, sql.NullInt64{}, false
	}
	if !remoteAccessConsentModeValid(body.ConsentMode) {
		writeError(w, http.StatusBadRequest, "invalid_consent_mode", "modo de consentimento deve ser disabled, notify ou consent")
		return deviceConsentPolicyUpdate{}, sql.NullInt64{}, false
	}
	var timeout sql.NullInt64
	if body.ConsentTimeoutSeconds != nil {
		if *body.ConsentTimeoutSeconds < minRemoteAccessConsentTimeoutSeconds || *body.ConsentTimeoutSeconds > maxRemoteAccessConsentTimeoutSeconds {
			writeError(w, http.StatusBadRequest, "invalid_consent_timeout", "tempo limite de consentimento deve ficar entre 15 e 120 segundos ou ser omitido para herdar "+timeoutHint)
			return deviceConsentPolicyUpdate{}, sql.NullInt64{}, false
		}
		timeout = sql.NullInt64{Int64: *body.ConsentTimeoutSeconds, Valid: true}
	}
	return body, timeout, true
}

func (s *Server) handlePutDeviceConsentPolicy(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceByID(r.Context(), deviceID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar dispositivo para política de consentimento", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	body, timeout, ok := decodeConsentPolicyUpdate(w, r, "o nível inferior")
	if !ok {
		return
	}
	now := time.Now().UnixMilli()
	if err := s.queries.UpsertDeviceConsentPolicy(r.Context(), storegen.UpsertDeviceConsentPolicyParams{
		DeviceID:              deviceID,
		ConsentMode:           body.ConsentMode,
		ConsentTimeoutSeconds: timeout,
		CreatedBy:             nullString(current.User.ID),
		CreatedAt:             now,
		UpdatedAt:             now,
	}); err != nil {
		s.logger.Error("gravar política de consentimento do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.consent_policy_updated", "device", deviceID, map[string]any{
		"consent_mode":            body.ConsentMode,
		"consent_timeout_seconds": body.ConsentTimeoutSeconds,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"policy": s.deviceConsentPolicyView(r.Context(), deviceID)})
}

func (s *Server) handleDeleteDeviceConsentPolicy(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceByID(r.Context(), deviceID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar dispositivo para política de consentimento", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	existing, err := s.queries.GetDeviceConsentPolicy(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "consent_policy_not_found", "o dispositivo não possui política própria de consentimento")
		return
	}
	if err != nil {
		s.logger.Error("consultar política de consentimento do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.queries.DeleteDeviceConsentPolicy(r.Context(), deviceID); err != nil {
		s.logger.Error("remover política de consentimento do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.consent_policy_removed", "device", deviceID, map[string]any{
		"previous_consent_mode": existing.ConsentMode,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"policy": s.deviceConsentPolicyView(r.Context(), deviceID)})
}

func (s *Server) handleGetDeviceGroupConsentPolicy(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceGroupByID(r.Context(), groupID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_group_not_found", "grupo de dispositivos não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar grupo para política de consentimento", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	global := s.readServerSettings(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"policy": s.deviceGroupConsentPolicyView(r.Context(), groupID),
		"global": consentPair(global),
	})
}

func (s *Server) handlePutDeviceGroupConsentPolicy(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	groupID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceGroupByID(r.Context(), groupID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_group_not_found", "grupo de dispositivos não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar grupo para política de consentimento", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	body, timeout, ok := decodeConsentPolicyUpdate(w, r, "o global")
	if !ok {
		return
	}
	now := time.Now().UnixMilli()
	if err := s.queries.UpsertDeviceGroupConsentPolicy(r.Context(), storegen.UpsertDeviceGroupConsentPolicyParams{
		GroupID:               groupID,
		ConsentMode:           body.ConsentMode,
		ConsentTimeoutSeconds: timeout,
		CreatedBy:             nullString(current.User.ID),
		CreatedAt:             now,
		UpdatedAt:             now,
	}); err != nil {
		s.logger.Error("gravar política de consentimento do grupo", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device_group.consent_policy_updated", "device_group", groupID, map[string]any{
		"consent_mode":            body.ConsentMode,
		"consent_timeout_seconds": body.ConsentTimeoutSeconds,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"policy": s.deviceGroupConsentPolicyView(r.Context(), groupID)})
}

func (s *Server) handleDeleteDeviceGroupConsentPolicy(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	groupID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceGroupByID(r.Context(), groupID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_group_not_found", "grupo de dispositivos não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar grupo para política de consentimento", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	existing, err := s.queries.GetDeviceGroupConsentPolicy(r.Context(), groupID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "consent_policy_not_found", "o grupo não possui política própria de consentimento")
		return
	}
	if err != nil {
		s.logger.Error("consultar política de consentimento do grupo", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if _, err := s.queries.DeleteDeviceGroupConsentPolicy(r.Context(), groupID); err != nil {
		s.logger.Error("remover política de consentimento do grupo", "group_id", groupID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device_group.consent_policy_removed", "device_group", groupID, map[string]any{
		"previous_consent_mode": existing.ConsentMode,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"policy": s.deviceGroupConsentPolicyView(r.Context(), groupID)})
}
