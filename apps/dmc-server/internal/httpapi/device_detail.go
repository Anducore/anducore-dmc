package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

func jsonOrNull(value string) json.RawMessage {
	encoded := json.RawMessage(value)
	if !json.Valid(encoded) {
		return json.RawMessage("null")
	}
	return encoded
}

func (s *Server) handleGetDeviceDetail(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar detalhes do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	inventory := json.RawMessage("null")
	inventoryRow, err := s.queries.GetDeviceInventory(r.Context(), deviceID)
	if err == nil {
		inventory = jsonOrNull(inventoryRow.ReportJson)
		if current, ok := currentAuth(r); ok && !hasFullAccessRole(current.User.Role) {
			inventory = redactStartupProgramCommands(inventoryRow.ReportJson)
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("consultar inventário do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	metricRows, err := s.queries.ListDeviceMetricsSamples(r.Context(), storegen.ListDeviceMetricsSamplesParams{
		DeviceID: deviceID, LimitCount: queryLimit(r, 120, 480),
	})
	if err != nil {
		s.logger.Error("consultar métricas do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	metrics := make([]json.RawMessage, 0, len(metricRows))
	for _, row := range metricRows {
		metrics = append(metrics, jsonOrNull(row.ReportJson))
	}
	latestMetrics := json.RawMessage("null")
	if len(metrics) > 0 {
		latestMetrics = metrics[0]
	}

	userSessions := json.RawMessage("null")
	userSessionsRow, err := s.queries.GetDeviceUserSessions(r.Context(), deviceID)
	if err == nil {
		userSessions = jsonOrNull(userSessionsRow.ReportJson)
	} else if !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("consultar sessões de usuário do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	memberships, err := s.queries.ListDeviceGroupMembershipsForDevice(r.Context(), deviceID)
	if err != nil {
		s.logger.Error("consultar grupos do dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	deviceDetails := newDeviceResponse(device)
	deviceDetails.Groups = deviceGroupSummariesForDevice(memberships)

	writeJSON(w, http.StatusOK, map[string]any{
		"device":         deviceDetails,
		"inventory":      inventory,
		"latest_metrics": latestMetrics,
		"metrics":        metrics,
		"user_sessions":  userSessions,
	})
}
