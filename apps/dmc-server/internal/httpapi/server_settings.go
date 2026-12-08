package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const agentUpdateSettingsKey = "agent_update_settings"

type serverSettings struct {
	AgentAutoUpdate bool `json:"agent_auto_update"`
}

func defaultServerSettings() serverSettings {
	return serverSettings{AgentAutoUpdate: false}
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
	return settings
}

func (s *Server) handleGetServerSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"settings": s.readServerSettings(r.Context())})
}

func (s *Server) handlePutServerSettings(w http.ResponseWriter, r *http.Request) {
	var settings serverSettings
	if !decodeJSON(w, r, &settings) {
		return
	}
	previous := s.readServerSettings(r.Context())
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
		"agent_auto_update":          settings.AgentAutoUpdate,
		"previous_agent_auto_update": previous.AgentAutoUpdate,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}
