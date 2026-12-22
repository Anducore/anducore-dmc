package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const interfacePreferencesSettingKey = "interface_preferences"

type userInterfacePreferences struct {
	Language            string   `json:"language"`
	Theme               string   `json:"theme"`
	OpenDevicesInNewTab *bool    `json:"open_devices_in_new_tab,omitempty"`
	DashboardShortcuts  []string `json:"dashboard_shortcuts"`
}

// Catálogo fechado de atalhos da visão geral: o servidor valida contra esta
// lista para que preferências gravadas por versões antigas ou adulteradas não
// carreguem entradas desconhecidas. O filtro de visibilidade por papel
// (algumas áreas são de administrador) é aplicado pelo console.
var validDashboardShortcuts = map[string]struct{}{
	"devices": {}, "groups": {}, "codes": {}, "deploy": {}, "audit": {},
	"backup": {}, "license": {}, "file-permissions": {}, "local-users": {}, "settings": {},
}

func normalizeDashboardShortcuts(input []string) ([]string, bool) {
	if len(input) > 4 {
		return nil, false
	}
	seen := make(map[string]struct{}, len(input))
	result := make([]string, 0, len(input))
	for _, raw := range input {
		id := strings.TrimSpace(raw)
		if _, known := validDashboardShortcuts[id]; !known {
			return nil, false
		}
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result, true
}

func defaultOpenDevicesInNewTab() *bool {
	value := true
	return &value
}

func defaultUserInterfacePreferences() userInterfacePreferences {
	return userInterfacePreferences{Language: "pt-BR", Theme: "dark", OpenDevicesInNewTab: defaultOpenDevicesInNewTab()}
}

func validUserInterfacePreferences(preferences userInterfacePreferences) bool {
	validLanguage := preferences.Language == "pt-BR" || preferences.Language == "en"
	validTheme := preferences.Theme == "dark" || preferences.Theme == "light" || preferences.Theme == "system"
	return validLanguage && validTheme
}

func (s *Server) readUserInterfacePreferences(r *http.Request, userID string) userInterfacePreferences {
	preferences := defaultUserInterfacePreferences()
	setting, err := s.queries.GetUserSetting(r.Context(), storegen.GetUserSettingParams{
		UserID: userID,
		Key:    interfacePreferencesSettingKey,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return preferences
	}
	if err != nil {
		s.logger.Error("ler preferências de interface do usuário", "error", err)
		return preferences
	}
	if err := json.Unmarshal([]byte(setting.ValueJson), &preferences); err != nil || !validUserInterfacePreferences(preferences) {
		s.logger.Warn("preferências de interface inválidas no banco", "user_id", userID)
		return defaultUserInterfacePreferences()
	}
	if preferences.OpenDevicesInNewTab == nil {
		preferences.OpenDevicesInNewTab = defaultOpenDevicesInNewTab()
	}
	return preferences
}

func (s *Server) handleGetUserInterfacePreferences(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	writeJSON(w, http.StatusOK, map[string]any{"preferences": s.readUserInterfacePreferences(r, current.User.ID)})
}

func (s *Server) handlePutUserInterfacePreferences(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var preferences userInterfacePreferences
	if !decodeJSON(w, r, &preferences) {
		return
	}
	if !validUserInterfacePreferences(preferences) {
		writeError(w, http.StatusBadRequest, "invalid_preferences", "idioma ou tema de interface inválido")
		return
	}
	if preferences.DashboardShortcuts != nil {
		normalized, ok := normalizeDashboardShortcuts(preferences.DashboardShortcuts)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_dashboard_shortcuts", "atalhos da visão geral inválidos: use até 4 identificadores conhecidos")
			return
		}
		preferences.DashboardShortcuts = normalized
	}
	if preferences.OpenDevicesInNewTab == nil {
		preferences.OpenDevicesInNewTab = defaultOpenDevicesInNewTab()
	}
	encoded, err := json.Marshal(preferences)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.queries.UpsertUserSetting(r.Context(), storegen.UpsertUserSettingParams{
		UserID:    current.User.ID,
		Key:       interfacePreferencesSettingKey,
		ValueJson: string(encoded),
		UpdatedAt: time.Now().UnixMilli(),
	}); err != nil {
		s.logger.Error("salvar preferências de interface do usuário", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "user.interface_preferences_updated", "user", current.User.ID, map[string]any{
		"language": preferences.Language,
		"theme":    preferences.Theme,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"preferences": preferences})
}
