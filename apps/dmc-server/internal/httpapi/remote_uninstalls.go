package httpapi

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/updatemeta"
)

// Desinstalação remota do agente por decisão administrativa. O comando viaja
// pelo canal autenticado e mutuamente verificado; por isso dispensa a senha
// local de desinstalação — a autorização efetiva é a do administrador no
// servidor. O resultado é melhor esforço: depois que o desinstalador inicia,
// o próprio processo do agente é encerrado por ele. Exige agente 0.7.0 ou
// superior, versão em que o suporte foi introduzido.

const (
	minimumRemoteUninstallAgentVersion = "0.7.0"
	remoteUninstallResultRetention     = 10 * time.Minute
	remoteUninstallAckTimeout          = 90 * time.Second
)

type remoteUninstallOperations struct {
	mu      sync.Mutex
	running map[string]*remoteUninstallOperation
	results map[string]*remoteUninstallOperation
}

type remoteUninstallOperation struct {
	id          string
	deviceID    string
	userID      string
	ip          string
	createdAt   time.Time
	completedAt time.Time
	state       string
	errorText   string
}

type remoteUninstallSnapshot struct {
	ID          string `json:"id"`
	DeviceID    string `json:"device_id"`
	State       string `json:"state"`
	Error       string `json:"error,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	CompletedAt int64  `json:"completed_at,omitempty"`
}

func newRemoteUninstallOperations() *remoteUninstallOperations {
	return &remoteUninstallOperations{running: map[string]*remoteUninstallOperation{}, results: map[string]*remoteUninstallOperation{}}
}

func agentSupportsRemoteUninstall(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumRemoteUninstallAgentVersion)
	return err == nil && comparison >= 0
}

func snapshotRemoteUninstall(operation *remoteUninstallOperation) remoteUninstallSnapshot {
	snapshot := remoteUninstallSnapshot{
		ID: operation.id, DeviceID: operation.deviceID, State: operation.state,
		Error: operation.errorText, CreatedAt: operation.createdAt.UnixMilli(),
	}
	if !operation.completedAt.IsZero() {
		snapshot.CompletedAt = operation.completedAt.UnixMilli()
	}
	return snapshot
}

func (ops *remoteUninstallOperations) purgeExpiredLocked() {
	cutoff := time.Now().Add(-remoteUninstallResultRetention)
	for id, operation := range ops.results {
		if operation.completedAt.Before(cutoff) {
			delete(ops.results, id)
		}
	}
}

func (ops *remoteUninstallOperations) expireStaleLocked() {
	cutoff := time.Now().Add(-remoteUninstallAckTimeout)
	for id, operation := range ops.running {
		if operation.createdAt.Before(cutoff) {
			delete(ops.running, id)
			operation.state = "failed"
			operation.errorText = "o agente não confirmou o início da desinstalação dentro do tempo limite"
			operation.completedAt = time.Now()
			ops.results[id] = operation
		}
	}
}

func (ops *remoteUninstallOperations) register(operation *remoteUninstallOperation) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.expireStaleLocked()
	for _, active := range ops.running {
		if active.deviceID == operation.deviceID {
			return errors.New("já existe uma desinstalação remota em andamento para este dispositivo")
		}
	}
	ops.running[operation.id] = operation
	return nil
}

func (ops *remoteUninstallOperations) complete(result *agentv1.RemoteUninstallResult) (*remoteUninstallOperation, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	operation := ops.running[result.OperationId]
	if operation == nil {
		return nil, false
	}
	delete(ops.running, result.OperationId)
	operation.state = result.State
	if operation.state == "" {
		operation.state = "failed"
	}
	operation.errorText = result.Error
	operation.completedAt = time.Now()
	ops.results[operation.id] = operation
	ops.purgeExpiredLocked()
	return operation, true
}

func (ops *remoteUninstallOperations) failForDevice(deviceID, message string) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	for id, operation := range ops.running {
		if operation.deviceID != deviceID {
			continue
		}
		delete(ops.running, id)
		operation.state = "failed"
		operation.errorText = message
		operation.completedAt = time.Now()
		ops.results[id] = operation
	}
	ops.purgeExpiredLocked()
}

func (ops *remoteUninstallOperations) snapshot(operationID string) (remoteUninstallSnapshot, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.expireStaleLocked()
	ops.purgeExpiredLocked()
	operation := ops.running[operationID]
	if operation == nil {
		operation = ops.results[operationID]
	}
	if operation == nil {
		return remoteUninstallSnapshot{}, false
	}
	return snapshotRemoteUninstall(operation), true
}

func (s *Server) handleCreateRemoteUninstall(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para desinstalação remota", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	var body struct {
		Confirmation string `json:"confirmation"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Confirmation != "DESINSTALAR" {
		writeError(w, http.StatusBadRequest, "invalid_confirmation", "confirme a desinstalação remota digitando DESINSTALAR")
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsRemoteUninstall(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "remote_uninstall_unsupported", "desinstalação remota exige agente 0.7.0 ou superior no dispositivo")
		return
	}
	if !s.agents.connected(deviceID) {
		writeError(w, http.StatusConflict, "agent_offline", "o agente precisa estar online para receber o comando de desinstalação remota")
		return
	}
	idBytes := make([]byte, 8)
	if _, err := rand.Read(idBytes); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	operation := &remoteUninstallOperation{
		id: hex.EncodeToString(idBytes), deviceID: deviceID,
		userID: current.User.ID, ip: requestIP(r),
		createdAt: time.Now(), state: "sent",
	}
	if err := s.remoteUninstallOps.register(operation); err != nil {
		writeError(w, http.StatusConflict, "remote_uninstall_in_progress", err.Error())
		return
	}
	if err := s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_RemoteUninstall{
		RemoteUninstall: &agentv1.RemoteUninstallCommand{OperationId: operation.id},
	}}); err != nil {
		s.remoteUninstallOps.failForDevice(deviceID, "falha ao enviar o comando ao agente")
		s.logger.Error("enviar comando de desinstalação remota", "device_id", deviceID, "error", err)
		writeError(w, http.StatusConflict, "agent_unreachable", "falha ao enviar o comando de desinstalação ao agente")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.remote_uninstall_requested", "device", deviceID, map[string]any{
		"operation_id": operation.id,
	}, requestIP(r))
	writeJSON(w, http.StatusAccepted, map[string]any{"operation": snapshotRemoteUninstall(operation)})
}

func (s *Server) handleGetRemoteUninstall(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	operationID := chi.URLParam(r, "operationId")
	snapshot, ok := s.remoteUninstallOps.snapshot(operationID)
	if !ok || snapshot.DeviceID != deviceID {
		writeError(w, http.StatusNotFound, "remote_uninstall_not_found", "operação de desinstalação remota não encontrada ou expirada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"operation": snapshot})
}

// completeRemoteUninstall é chamado pelo loop do websocket quando o agente
// confirma o início da desinstalação ou reporta falha na tentativa.
func (s *Server) completeRemoteUninstall(result *agentv1.RemoteUninstallResult) {
	operation, ok := s.remoteUninstallOps.complete(result)
	if !ok {
		return
	}
	action := "device.remote_uninstall_started"
	if operation.state != "started" {
		action = "device.remote_uninstall_failed"
	}
	s.audit(context.Background(), nullString(operation.userID), action, "device", operation.deviceID, map[string]any{
		"operation_id": operation.id,
		"state":        operation.state,
		"error":        operation.errorText,
	}, operation.ip)
}
