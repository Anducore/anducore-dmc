package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	storegen "github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

// A política de consentimento local é global por padrão. Dispositivos podem
// receber uma exceção explícita (servidores não supervisionados, terminais de
// monitoração em locais inacessíveis) cadastrada em device_consent_policies.
// Somente administradores gerenciam a exceção porque reduzir consentimento
// enfraquece a proteção do usuário local; toda alteração é auditada.

type deviceConsentPolicySnapshot struct {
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
	Inherited bool                         `json:"inherited"`
	Effective consentModeTimeoutPair       `json:"effective"`
	Override  *deviceConsentPolicySnapshot `json:"override,omitempty"`
}

type deviceConsentPolicyUpdate struct {
	ConsentMode           string `json:"consent_mode"`
	ConsentTimeoutSeconds *int64 `json:"consent_timeout_seconds"`
}

// effectiveConsentSettings aplica a exceção do dispositivo sobre a política
// global. Tempo limite nulo na exceção herda o tempo limite global.
func (s *Server) effectiveConsentSettings(ctx context.Context, deviceID string) serverSettings {
	settings := s.readServerSettings(ctx)
	policy, err := s.queries.GetDeviceConsentPolicy(ctx, deviceID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.logger.Error("ler política de consentimento do dispositivo", "device_id", deviceID, "error", err)
		}
		return settings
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

func (s *Server) deviceConsentPolicyView(ctx context.Context, deviceID string) deviceConsentPolicyView {
	global := s.readServerSettings(ctx)
	effective := s.effectiveConsentSettings(ctx, deviceID)
	view := deviceConsentPolicyView{Inherited: true, Effective: consentPair(effective)}
	policy, err := s.queries.GetDeviceConsentPolicy(ctx, deviceID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.logger.Error("ler política de consentimento do dispositivo", "device_id", deviceID, "error", err)
		}
		view.Effective = consentPair(global)
		return view
	}
	view.Inherited = false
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
	var body deviceConsentPolicyUpdate
	if !decodeJSON(w, r, &body) {
		return
	}
	if !remoteAccessConsentModeValid(body.ConsentMode) {
		writeError(w, http.StatusBadRequest, "invalid_consent_mode", "modo de consentimento deve ser disabled, notify ou consent")
		return
	}
	var timeout sql.NullInt64
	if body.ConsentTimeoutSeconds != nil {
		if *body.ConsentTimeoutSeconds < minRemoteAccessConsentTimeoutSeconds || *body.ConsentTimeoutSeconds > maxRemoteAccessConsentTimeoutSeconds {
			writeError(w, http.StatusBadRequest, "invalid_consent_timeout", "tempo limite de consentimento deve ficar entre 15 e 120 segundos ou ser omitido para herdar o global")
			return
		}
		timeout = sql.NullInt64{Int64: *body.ConsentTimeoutSeconds, Valid: true}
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
