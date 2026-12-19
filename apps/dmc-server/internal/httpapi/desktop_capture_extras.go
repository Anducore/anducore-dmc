package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/updatemeta"
)

const (
	minimumDesktopCaptureExtrasAgentVersion = "0.2.27"
	desktopCapabilitiesProbeTimeout         = 15 * time.Second
	desktopCaptureToolInstallTimeout        = 9 * time.Minute
	desktopCaptureToolInstallRetention      = 10 * time.Minute
	maxDesktopCaptureToolOutputLength       = 3072
)

func agentSupportsDesktopCaptureExtras(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumDesktopCaptureExtrasAgentVersion)
	return err == nil && comparison >= 0
}

// desktopCapabilitiesProbeRegistry correlaciona sondagens de capacidades em
// andamento com as respostas recebidas pelo canal do agente.
type desktopCapabilitiesProbeRegistry struct {
	mu     sync.Mutex
	probes map[string]chan *agentv1.DesktopCaptureCapabilitiesReport
}

func newDesktopCapabilitiesProbeRegistry() *desktopCapabilitiesProbeRegistry {
	return &desktopCapabilitiesProbeRegistry{probes: map[string]chan *agentv1.DesktopCaptureCapabilitiesReport{}}
}

func (registry *desktopCapabilitiesProbeRegistry) register(requestID string) chan *agentv1.DesktopCaptureCapabilitiesReport {
	channel := make(chan *agentv1.DesktopCaptureCapabilitiesReport, 1)
	registry.mu.Lock()
	registry.probes[requestID] = channel
	registry.mu.Unlock()
	return channel
}

func (registry *desktopCapabilitiesProbeRegistry) remove(requestID string) {
	registry.mu.Lock()
	delete(registry.probes, requestID)
	registry.mu.Unlock()
}

func (registry *desktopCapabilitiesProbeRegistry) deliver(report *agentv1.DesktopCaptureCapabilitiesReport) bool {
	registry.mu.Lock()
	channel := registry.probes[report.RequestId]
	delete(registry.probes, report.RequestId)
	registry.mu.Unlock()
	if channel == nil {
		return false
	}
	channel <- report
	return true
}

type desktopCapabilitiesResponse struct {
	State                     string   `json:"state"`
	Error                     string   `json:"error,omitempty"`
	SessionType               string   `json:"session_type,omitempty"`
	SessionUsername           string   `json:"session_username,omitempty"`
	DesktopEnvironment        string   `json:"desktop_environment,omitempty"`
	DistroID                  string   `json:"distro_id,omitempty"`
	AvailableMethods          []string `json:"available_methods,omitempty"`
	GnomeScreenshotInstalled  bool     `json:"gnome_screenshot_installed"`
	AptAvailable              bool     `json:"apt_available"`
	CanInstallGnomeScreenshot bool     `json:"can_install_gnome_screenshot"`
}

// desktopCaptureToolInstallOperations acompanha instalações em andamento e
// retém os resultados recentes para consulta pelo operador.
type desktopCaptureToolInstallOperations struct {
	mu         sync.Mutex
	operations map[string]*desktopCaptureToolInstallOperation
}

type desktopCaptureToolInstallOperation struct {
	id          string
	deviceID    string
	userID      string
	ip          string
	createdAt   time.Time
	completedAt time.Time
	result      *agentv1.DesktopCaptureToolInstallResult
}

type desktopCaptureToolInstallSnapshot struct {
	ID                       string `json:"id"`
	DeviceID                 string `json:"device_id"`
	State                    string `json:"state"`
	Error                    string `json:"error,omitempty"`
	OutputTail               string `json:"output_tail,omitempty"`
	GnomeScreenshotInstalled bool   `json:"gnome_screenshot_installed"`
	CreatedAt                int64  `json:"created_at"`
	CompletedAt              int64  `json:"completed_at,omitempty"`
}

func newDesktopCaptureToolInstallOperations() *desktopCaptureToolInstallOperations {
	return &desktopCaptureToolInstallOperations{operations: map[string]*desktopCaptureToolInstallOperation{}}
}

func (ops *desktopCaptureToolInstallOperations) create(operation *desktopCaptureToolInstallOperation) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	for _, active := range ops.operations {
		if active.deviceID == operation.deviceID && active.result == nil {
			return errors.New("já existe uma instalação de ferramenta em andamento para este dispositivo")
		}
	}
	ops.operations[operation.id] = operation
	return nil
}

func (ops *desktopCaptureToolInstallOperations) complete(result *agentv1.DesktopCaptureToolInstallResult) (*desktopCaptureToolInstallOperation, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	operation := ops.operations[result.InstallId]
	if operation == nil || operation.result != nil {
		return nil, false
	}
	result.OutputTail = truncateDesktopCaptureText(result.OutputTail, maxDesktopCaptureToolOutputLength)
	result.Error = truncateDesktopCaptureText(result.Error, 240)
	operation.result = result
	operation.completedAt = time.Now()
	return operation, true
}

func (ops *desktopCaptureToolInstallOperations) finishFailed(installID, message string) bool {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	operation := ops.operations[installID]
	if operation == nil || operation.result != nil {
		return false
	}
	operation.result = &agentv1.DesktopCaptureToolInstallResult{InstallId: installID, State: "failed", Error: message, TimestampMs: time.Now().UnixMilli()}
	operation.completedAt = time.Now()
	return true
}

func (ops *desktopCaptureToolInstallOperations) failForDevice(deviceID, message string) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	for _, operation := range ops.operations {
		if operation.deviceID == deviceID && operation.result == nil {
			operation.result = &agentv1.DesktopCaptureToolInstallResult{InstallId: operation.id, State: "failed", Error: message, TimestampMs: time.Now().UnixMilli()}
			operation.completedAt = time.Now()
		}
	}
}

func (ops *desktopCaptureToolInstallOperations) snapshot(installID string) (desktopCaptureToolInstallSnapshot, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	operation := ops.operations[installID]
	if operation == nil {
		return desktopCaptureToolInstallSnapshot{}, false
	}
	return desktopCaptureToolInstallSnapshotResponse(operation), true
}

func (ops *desktopCaptureToolInstallOperations) listForDevice(deviceID string) []desktopCaptureToolInstallSnapshot {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	snapshots := make([]desktopCaptureToolInstallSnapshot, 0)
	for _, operation := range ops.operations {
		if operation.deviceID == deviceID {
			snapshots = append(snapshots, desktopCaptureToolInstallSnapshotResponse(operation))
		}
	}
	return snapshots
}

func (ops *desktopCaptureToolInstallOperations) purgeExpired() {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	cutoff := time.Now().Add(-desktopCaptureToolInstallRetention)
	for id, operation := range ops.operations {
		if operation.result != nil && operation.completedAt.Before(cutoff) {
			delete(ops.operations, id)
		}
	}
}

func desktopCaptureToolInstallSnapshotResponse(operation *desktopCaptureToolInstallOperation) desktopCaptureToolInstallSnapshot {
	snapshot := desktopCaptureToolInstallSnapshot{ID: operation.id, DeviceID: operation.deviceID, State: "running", CreatedAt: operation.createdAt.UnixMilli()}
	if operation.result != nil {
		snapshot.State = operation.result.State
		snapshot.Error = operation.result.Error
		snapshot.OutputTail = operation.result.OutputTail
		snapshot.GnomeScreenshotInstalled = operation.result.GnomeScreenshotInstalled
		snapshot.CompletedAt = operation.completedAt.UnixMilli()
	}
	return snapshot
}

func truncateDesktopCaptureText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[len(text)-limit:]
}

// completeDesktopCaptureToolInstall recebe o resultado do canal do agente.
func (s *Server) completeDesktopCaptureToolInstall(deviceID string, result *agentv1.DesktopCaptureToolInstallResult) {
	operation, ok := s.desktopCaptureToolInstallOps.complete(result)
	if !ok {
		return
	}
	s.audit(context.Background(), sql.NullString{String: operation.userID, Valid: true}, "device.desktop_capture_tool_install_finished", "device", deviceID, map[string]any{
		"install_id": result.InstallId, "state": result.State, "error": result.Error,
		"gnome_screenshot_installed": result.GnomeScreenshotInstalled,
	}, operation.ip)
}

func (s *Server) failDesktopCaptureToolInstallsForDevice(deviceID, message string) {
	s.desktopCaptureToolInstallOps.failForDevice(deviceID, message)
}

func (s *Server) desktopCaptureToolInstallTimeout(installID string) {
	timer := time.NewTimer(desktopCaptureToolInstallTimeout)
	defer timer.Stop()
	<-timer.C
	s.desktopCaptureToolInstallOps.finishFailed(installID, "o agente não concluiu a instalação dentro do tempo limite")
}

func (s *Server) handleGetDesktopCaptureCapabilities(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	device, status, code, message := s.desktopCaptureDeviceForUser(r.Context(), current.User, deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	if device.Status != "online" {
		writeError(w, http.StatusConflict, "device_offline", "o dispositivo precisa estar online para a sondagem de capacidades")
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsDesktopCaptureExtras(device.AgentVersion.String) {
		writeJSON(w, http.StatusOK, map[string]any{"capabilities": desktopCapabilitiesResponse{
			State: "unsupported",
			Error: fmt.Sprintf("a sondagem de capacidades exige agente na versão %s ou superior", minimumDesktopCaptureExtrasAgentVersion),
		}})
		return
	}
	requestID, err := auth.NewID("deskprobe")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	channel := s.desktopCapabilitiesProbes.register(requestID)
	defer s.desktopCapabilitiesProbes.remove(requestID)
	request := &agentv1.DesktopCaptureCapabilitiesRequest{RequestId: requestID}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopCaptureCapabilities{DesktopCaptureCapabilities: request}}); err != nil {
		writeError(w, http.StatusBadGateway, "agent_unreachable", "não foi possível entregar a sondagem ao agente conectado")
		return
	}
	timer := time.NewTimer(desktopCapabilitiesProbeTimeout)
	defer timer.Stop()
	select {
	case report := <-channel:
		writeJSON(w, http.StatusOK, map[string]any{"capabilities": desktopCapabilitiesResponse{
			State:                     report.State,
			Error:                     report.Error,
			SessionType:               report.SessionType,
			SessionUsername:           report.SessionUsername,
			DesktopEnvironment:        report.DesktopEnvironment,
			DistroID:                  report.DistroId,
			AvailableMethods:          report.AvailableMethods,
			GnomeScreenshotInstalled:  report.GnomeScreenshotInstalled,
			AptAvailable:              report.AptAvailable,
			CanInstallGnomeScreenshot: report.CanInstallGnomeScreenshot,
		}})
	case <-timer.C:
		writeError(w, http.StatusGatewayTimeout, "probe_timeout", "o agente não respondeu a sondagem de capacidades dentro do tempo limite")
	case <-r.Context().Done():
	}
}

type desktopCaptureToolInstallRequestBody struct {
	Tool string `json:"tool"`
}

func (s *Server) handleCreateDesktopCaptureToolInstall(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	var body desktopCaptureToolInstallRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	tool := strings.ToLower(strings.TrimSpace(body.Tool))
	if tool == "" {
		tool = "gnome-screenshot"
	}
	if tool != "gnome-screenshot" {
		writeError(w, http.StatusBadRequest, "unsupported_capture_tool", "somente gnome-screenshot pode ser instalado nesta etapa")
		return
	}
	device, status, code, message := s.desktopCaptureDeviceForUser(r.Context(), current.User, deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	if device.Status != "online" {
		writeError(w, http.StatusConflict, "device_offline", "o dispositivo precisa estar online para a instalação")
		return
	}
	if strings.ToLower(device.OsType.String) != "linux" {
		writeError(w, http.StatusConflict, "unsupported_platform", "a instalação remota de ferramentas de captura está disponível somente em agentes Linux")
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsDesktopCaptureExtras(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "desktop_capture_extras_unsupported", fmt.Sprintf("a instalação de ferramentas exige agente na versão %s ou superior", minimumDesktopCaptureExtrasAgentVersion))
		return
	}
	s.desktopCaptureToolInstallOps.purgeExpired()
	installID, err := auth.NewID("desktool")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	operation := &desktopCaptureToolInstallOperation{id: installID, deviceID: device.ID, userID: current.User.ID, ip: requestIP(r), createdAt: time.Now()}
	if err := s.desktopCaptureToolInstallOps.create(operation); err != nil {
		writeError(w, http.StatusConflict, "tool_install_in_progress", err.Error())
		return
	}
	request := &agentv1.DesktopCaptureToolInstallRequest{InstallId: installID, Tool: tool, RequestedBy: remoteAccessRequesterName(current.User)}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopCaptureToolInstall{DesktopCaptureToolInstall: request}}); err != nil {
		s.desktopCaptureToolInstallOps.finishFailed(installID, "não foi possível entregar a instalação ao agente conectado")
		writeError(w, http.StatusBadGateway, "agent_unreachable", "não foi possível entregar a instalação ao agente conectado")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.desktop_capture_tool_install_requested", "device", device.ID, map[string]any{
		"install_id": installID, "tool": tool,
	}, requestIP(r))
	go s.desktopCaptureToolInstallTimeout(installID)
	snapshot, _ := s.desktopCaptureToolInstallOps.snapshot(installID)
	writeJSON(w, http.StatusAccepted, map[string]any{"install": snapshot})
}

func (s *Server) handleGetDesktopCaptureToolInstall(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	installID := chi.URLParam(r, "installId")
	if _, status, code, message := s.desktopCaptureDeviceForUser(r.Context(), current.User, deviceID); code != "" {
		writeError(w, status, code, message)
		return
	}
	snapshot, ok := s.desktopCaptureToolInstallOps.snapshot(installID)
	if !ok || snapshot.DeviceID != deviceID {
		writeError(w, http.StatusNotFound, "tool_install_not_found", "instalação de ferramenta não encontrada ou expirada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"install": snapshot})
}

func (s *Server) handleListDesktopCaptureToolInstalls(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	if _, status, code, message := s.desktopCaptureDeviceForUser(r.Context(), current.User, deviceID); code != "" {
		writeError(w, status, code, message)
		return
	}
	s.desktopCaptureToolInstallOps.purgeExpired()
	writeJSON(w, http.StatusOK, map[string]any{"installs": s.desktopCaptureToolInstallOps.listForDevice(deviceID)})
}
