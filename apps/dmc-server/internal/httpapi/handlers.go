package httpapi

import (
	"net/http"
	"strconv"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.db.PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status":   "unavailable",
			"database": "error",
			"version":  s.version,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"database": "ok",
		"version":  s.version,
	})
}

func queryLimit(r *http.Request, defaultValue, maxValue int64) int64 {
	value, err := strconv.ParseInt(r.URL.Query().Get("limit"), 10, 64)
	if err != nil || value <= 0 {
		return defaultValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

type deviceResponse struct {
	ID               string               `json:"id"`
	Name             string               `json:"name"`
	Status           string               `json:"status"`
	Hostname         string               `json:"hostname,omitempty"`
	OSType           string               `json:"os_type,omitempty"`
	OSVersion        string               `json:"os_version,omitempty"`
	OSArch           string               `json:"os_arch,omitempty"`
	AgentVersion     string               `json:"agent_version,omitempty"`
	LastSeenAt       int64                `json:"last_seen_at,omitempty"`
	LastLoggedInUser string               `json:"last_logged_in_user,omitempty"`
	Groups           []deviceGroupSummary `json:"groups,omitempty"`
	CreatedAt        int64                `json:"created_at"`
}

func newDeviceResponse(device storegen.Device) deviceResponse {
	response := deviceResponse{
		ID:        device.ID,
		Name:      device.Name,
		Status:    device.Status,
		CreatedAt: device.CreatedAt,
	}
	if device.Hostname.Valid {
		response.Hostname = device.Hostname.String
	}
	if device.OsType.Valid {
		response.OSType = device.OsType.String
	}
	if device.OsVersion.Valid {
		response.OSVersion = device.OsVersion.String
	}
	if device.OsArch.Valid {
		response.OSArch = device.OsArch.String
	}
	if device.AgentVersion.Valid {
		response.AgentVersion = device.AgentVersion.String
	}
	if device.LastSeenAt.Valid {
		response.LastSeenAt = device.LastSeenAt.Int64
	}
	if device.LastLoggedInUser.Valid {
		response.LastLoggedInUser = device.LastLoggedInUser.String
	}
	return response
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.queries.ListDevices(r.Context(), queryLimit(r, 100, 500))
	if err != nil {
		s.logger.Error("listar dispositivos", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	memberships, err := s.queries.ListDeviceGroupMemberships(r.Context())
	if err != nil {
		s.logger.Error("listar grupos dos dispositivos", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	groupsByDevice := deviceGroupSummariesByDevice(memberships)
	response := make([]deviceResponse, 0, len(devices))
	for _, device := range devices {
		item := newDeviceResponse(device)
		item.Groups = groupsByDevice[device.ID]
		response = append(response, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": response})
}

type auditEventResponse struct {
	ID          string `json:"id"`
	ActorUserID string `json:"actor_user_id,omitempty"`
	Action      string `json:"action"`
	TargetType  string `json:"target_type,omitempty"`
	TargetID    string `json:"target_id,omitempty"`
	Metadata    string `json:"metadata_json"`
	CreatedAt   int64  `json:"created_at"`
}

func newAuditEventResponse(event storegen.AuditEvent) auditEventResponse {
	response := auditEventResponse{
		ID:        event.ID,
		Action:    event.Action,
		Metadata:  event.MetadataJson,
		CreatedAt: event.CreatedAt,
	}
	if event.ActorUserID.Valid {
		response.ActorUserID = event.ActorUserID.String
	}
	if event.TargetType.Valid {
		response.TargetType = event.TargetType.String
	}
	if event.TargetID.Valid {
		response.TargetID = event.TargetID.String
	}
	return response
}

func (s *Server) handleListAuditEvents(w http.ResponseWriter, r *http.Request) {
	events, err := s.queries.ListAuditEvents(r.Context(), queryLimit(r, 50, 200))
	if err != nil {
		s.logger.Error("listar eventos de auditoria", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	response := make([]auditEventResponse, 0, len(events))
	for _, event := range events {
		response = append(response, newAuditEventResponse(event))
	}
	writeJSON(w, http.StatusOK, map[string]any{"audit_events": response})
}
