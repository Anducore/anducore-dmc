package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const agentUpdateSettingsKey = "agent_update_settings"

const (
	remoteAccessConsentDisabled = "disabled"
	remoteAccessConsentNotify   = "notify"
	remoteAccessConsentRequired = "consent"

	defaultRemoteAccessConsentTimeoutSeconds = 60
	minRemoteAccessConsentTimeoutSeconds     = 15
	maxRemoteAccessConsentTimeoutSeconds     = 120
)

type serverSettings struct {
	AgentAutoUpdate                   bool   `json:"agent_auto_update"`
	RemoteAccessConsentMode           string `json:"remote_access_consent_mode"`
	RemoteAccessConsentTimeoutSeconds uint32 `json:"remote_access_consent_timeout_seconds"`
}

// serverSettingsUpdate usa ponteiros para distinguir campos omitidos de
// valores zero explícitos. Isso preserva clientes antigos que enviavam apenas
// agent_auto_update: uma atualização parcial não pode desativar sem intenção
// uma política de consentimento já configurada.
type serverSettingsUpdate struct {
	AgentAutoUpdate                   *bool   `json:"agent_auto_update"`
	RemoteAccessConsentMode           *string `json:"remote_access_consent_mode"`
	RemoteAccessConsentTimeoutSeconds *uint32 `json:"remote_access_consent_timeout_seconds"`
}

// O modo notify é o padrão global: operações remotas sempre exibem indicação
// local a menos que um administrador reduza explicitamente o nível para o
// servidor, um grupo ou um dispositivo.
func defaultServerSettings() serverSettings {
	return serverSettings{
		AgentAutoUpdate:                   false,
		RemoteAccessConsentMode:           remoteAccessConsentNotify,
		RemoteAccessConsentTimeoutSeconds: defaultRemoteAccessConsentTimeoutSeconds,
	}
}

func remoteAccessConsentModeValid(mode string) bool {
	switch mode {
	case remoteAccessConsentDisabled, remoteAccessConsentNotify, remoteAccessConsentRequired:
		return true
	default:
		return false
	}
}

// Valores inválidos persistidos são normalizados para notify — falha na
// direção da indicação local, nunca na do acesso silencioso.
func normalizeServerSettings(settings serverSettings) serverSettings {
	if !remoteAccessConsentModeValid(settings.RemoteAccessConsentMode) {
		settings.RemoteAccessConsentMode = remoteAccessConsentNotify
	}
	if settings.RemoteAccessConsentTimeoutSeconds == 0 ||
		settings.RemoteAccessConsentTimeoutSeconds < minRemoteAccessConsentTimeoutSeconds ||
		settings.RemoteAccessConsentTimeoutSeconds > maxRemoteAccessConsentTimeoutSeconds {
		settings.RemoteAccessConsentTimeoutSeconds = defaultRemoteAccessConsentTimeoutSeconds
	}
	return settings
}

func (s *Server) readServerSettings(ctx context.Context) serverSettings {
	settings := defaultServerSettings()
	record, err := s.queries.GetServerSetting(ctx, agentUpdateSettingsKey)
	if errors.Is(err, sql.ErrNoRows) {
		return settings
	}
	if err != nil {
		s.logger.Error("ler configurações do servidor", "error", err)
		return settings
	}
	if err := json.Unmarshal([]byte(record.ValueJson), &settings); err != nil {
		s.logger.Warn("configurações do servidor inválidas no banco", "key", agentUpdateSettingsKey)
		return defaultServerSettings()
	}
	return normalizeServerSettings(settings)
}

func (s *Server) handleGetServerSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"settings": s.readServerSettings(r.Context())})
}

func (s *Server) handlePutServerSettings(w http.ResponseWriter, r *http.Request) {
	var update serverSettingsUpdate
	if !decodeJSON(w, r, &update) {
		return
	}
	previous := s.readServerSettings(r.Context())
	settings := previous
	if update.AgentAutoUpdate != nil {
		settings.AgentAutoUpdate = *update.AgentAutoUpdate
	}
	if update.RemoteAccessConsentMode != nil {
		settings.RemoteAccessConsentMode = *update.RemoteAccessConsentMode
		if !remoteAccessConsentModeValid(settings.RemoteAccessConsentMode) {
			writeError(w, http.StatusBadRequest, "invalid_consent_mode", "modo de consentimento deve ser disabled, notify ou consent")
			return
		}
	}
	if update.RemoteAccessConsentTimeoutSeconds != nil {
		settings.RemoteAccessConsentTimeoutSeconds = *update.RemoteAccessConsentTimeoutSeconds
		if settings.RemoteAccessConsentTimeoutSeconds < minRemoteAccessConsentTimeoutSeconds || settings.RemoteAccessConsentTimeoutSeconds > maxRemoteAccessConsentTimeoutSeconds {
			writeError(w, http.StatusBadRequest, "invalid_consent_timeout", "tempo limite de consentimento deve ficar entre 15 e 120 segundos")
			return
		}
	}
	settings = normalizeServerSettings(settings)
	encoded, err := json.Marshal(settings)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.queries.UpsertServerSetting(r.Context(), storegen.UpsertServerSettingParams{
		Key:       agentUpdateSettingsKey,
		ValueJson: string(encoded),
		UpdatedAt: time.Now().UnixMilli(),
	}); err != nil {
		s.logger.Error("salvar configurações do servidor", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	current, _ := currentAuth(r)
	s.audit(r.Context(), nullString(current.User.ID), "server.settings_updated", "server_setting", agentUpdateSettingsKey, map[string]any{
		"agent_auto_update":                              settings.AgentAutoUpdate,
		"previous_agent_auto_update":                     previous.AgentAutoUpdate,
		"remote_access_consent_mode":                     settings.RemoteAccessConsentMode,
		"previous_remote_access_consent_mode":            previous.RemoteAccessConsentMode,
		"remote_access_consent_timeout_seconds":          settings.RemoteAccessConsentTimeoutSeconds,
		"previous_remote_access_consent_timeout_seconds": previous.RemoteAccessConsentTimeoutSeconds,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}
