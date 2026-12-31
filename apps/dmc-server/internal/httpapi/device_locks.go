package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/anducore/anducore-dmc/packages/updatemeta"
)

const (
	minimumDeviceLockAgentVersion    = "0.2.19"
	maxRunningDeviceLocksGlobal      = 8
	deviceLockResultRetention        = 10 * time.Minute
	deviceLockTimeout                = 15 * time.Second
	maxDeviceLockTextCharacters      = 500
	maxDeviceLockMechanismCharacters = 80
)

type deviceLockOperations struct {
	mu      sync.Mutex
	running map[string]*deviceLockOperation
	results map[string]*deviceLockOperation
}

type deviceLockOperation struct {
	id          string
	deviceID    string
	userID      string
	ip          string
	action      string
	createdAt   time.Time
	completedAt time.Time
	result      *agentv1.DeviceLockResult
	done        chan struct{}
}

type deviceLockRequestBody struct {
	Action string `json:"action"`
}

type deviceLockSnapshot struct {
	ID               string `json:"id"`
	DeviceID         string `json:"device_id"`
	State            string `json:"state"`
	Action           string `json:"action"`
	Error            string `json:"error,omitempty"`
	Detail           string `json:"detail,omitempty"`
	Mechanism        string `json:"mechanism,omitempty"`
	TargetedSessions uint32 `json:"targeted_sessions"`
	AffectedSessions uint32 `json:"affected_sessions"`
	CreatedAt        int64  `json:"created_at"`
	CompletedAt      int64  `json:"completed_at,omitempty"`
}

func newDeviceLockOperations() *deviceLockOperations {
	return &deviceLockOperations{running: map[string]*deviceLockOperation{}, results: map[string]*deviceLockOperation{}}
}

func agentSupportsDeviceLock(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumDeviceLockAgentVersion)
	return err == nil && comparison >= 0
}

func (ops *deviceLockOperations) register(operation *deviceLockOperation) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	for _, active := range ops.running {
		if active.deviceID == operation.deviceID {
			return errors.New("já existe uma operação de bloqueio/desbloqueio em andamento para este dispositivo")
		}
	}
	if len(ops.running) >= maxRunningDeviceLocksGlobal {
		return errors.New("limite global de operações de bloqueio simultâneas atingido; tente novamente em instantes")
	}
	ops.running[operation.id] = operation
	return nil
}

func (ops *deviceLockOperations) remove(operationID string) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	delete(ops.running, operationID)
}

func (ops *deviceLockOperations) runningOperation(operationID string) *deviceLockOperation {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	return ops.running[operationID]
}

func closeDeviceLockDone(operation *deviceLockOperation) {
	select {
	case <-operation.done:
	default:
		close(operation.done)
	}
}

func (ops *deviceLockOperations) complete(result *agentv1.DeviceLockResult) (*deviceLockOperation, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	operation := ops.running[result.RequestId]
	if operation == nil {
		return nil, false
	}
	delete(ops.running, result.RequestId)
	operation.result = result
	operation.completedAt = time.Now()
	closeDeviceLockDone(operation)
	ops.results[operation.id] = operation
	ops.scheduleExpiryLocked(operation)
	ops.purgeExpiredLocked()
	return operation, true
}

func (ops *deviceLockOperations) failForDevice(deviceID, message string) []*deviceLockOperation {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	failed := make([]*deviceLockOperation, 0)
	for id, operation := range ops.running {
		if operation.deviceID != deviceID {
			continue
		}
		delete(ops.running, id)
		operation.result = &agentv1.DeviceLockResult{RequestId: id, State: "failed", Error: message, TimestampMs: time.Now().UnixMilli()}
		operation.completedAt = time.Now()
		closeDeviceLockDone(operation)
		ops.results[id] = operation
		ops.scheduleExpiryLocked(operation)
		failed = append(failed, operation)
	}
	ops.purgeExpiredLocked()
	return failed
}

func (ops *deviceLockOperations) snapshot(operationID string) (deviceLockSnapshot, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeExpiredLocked()
	operation := ops.running[operationID]
	if operation == nil {
		operation = ops.results[operationID]
	}
	if operation == nil {
		return deviceLockSnapshot{}, false
	}
	return deviceLockSnapshotResponse(operation), true
}

func (ops *deviceLockOperations) scheduleExpiryLocked(operation *deviceLockOperation) {
	time.AfterFunc(deviceLockResultRetention, func() {
		ops.mu.Lock()
		defer ops.mu.Unlock()
		if ops.results[operation.id] == operation && time.Since(operation.completedAt) >= deviceLockResultRetention {
			delete(ops.results, operation.id)
		}
	})
}

func (ops *deviceLockOperations) purgeExpiredLocked() {
	cutoff := time.Now().Add(-deviceLockResultRetention)
	for id, operation := range ops.results {
		if operation.completedAt.Before(cutoff) {
			delete(ops.results, id)
		}
	}
}

func deviceLockSnapshotResponse(operation *deviceLockOperation) deviceLockSnapshot {
	snapshot := deviceLockSnapshot{
		ID: operation.id, DeviceID: operation.deviceID, State: "running", Action: operation.action, CreatedAt: operation.createdAt.UnixMilli(),
	}
	if operation.result == nil {
		return snapshot
	}
	snapshot.State = operation.result.GetState()
	if snapshot.State == "ok" {
		snapshot.State = "completed"
	}
	snapshot.Error = operation.result.GetError()
	snapshot.Detail = operation.result.GetDetail()
	snapshot.Mechanism = operation.result.GetMechanism()
	snapshot.TargetedSessions = operation.result.GetTargetedSessions()
	snapshot.AffectedSessions = operation.result.GetAffectedSessions()
	snapshot.CompletedAt = operation.completedAt.UnixMilli()
	return snapshot
}

func sanitizeDeviceLockResult(result *agentv1.DeviceLockResult) {
	if result == nil {
		return
	}
	switch result.GetState() {
	case "ok", "partial", "failed", "unsupported":
	default:
		result.State = "failed"
		if result.GetError() == "" {
			result.Error = "o agente retornou um estado inválido"
		}
	}
	result.Error = cleanLogQueryText(result.GetError(), maxDeviceLockTextCharacters)
	result.Detail = cleanLogQueryText(result.GetDetail(), maxDeviceLockTextCharacters)
	result.Mechanism = cleanLogQueryText(result.GetMechanism(), maxDeviceLockMechanismCharacters)
	if result.TargetedSessions > 1024 {
		result.TargetedSessions = 1024
	}
	if result.AffectedSessions > result.TargetedSessions {
		result.AffectedSessions = result.TargetedSessions
	}
	if result.TimestampMs == 0 {
		result.TimestampMs = time.Now().UnixMilli()
	}
}

func (s *Server) auditDeviceLockFinished(operation *deviceLockOperation) {
	if operation == nil || operation.result == nil {
		return
	}
	s.audit(context.Background(), sql.NullString{String: operation.userID, Valid: operation.userID != ""}, "device.lock_operation_finished", "device", operation.deviceID, map[string]any{
		"operation_id": operation.id, "action": operation.action, "state": operation.result.GetState(), "error": operation.result.GetError(),
		"mechanism": operation.result.GetMechanism(), "targeted_sessions": operation.result.GetTargetedSessions(), "affected_sessions": operation.result.GetAffectedSessions(),
		"duration_ms": time.Since(operation.createdAt).Milliseconds(),
	}, operation.ip)
}

func (s *Server) completeDeviceLock(deviceID string, result *agentv1.DeviceLockResult) {
	if result == nil || strings.TrimSpace(result.RequestId) == "" {
		return
	}
	running := s.deviceLockOps.runningOperation(result.RequestId)
	if running == nil || running.deviceID != deviceID {
		return
	}
	sanitizeDeviceLockResult(result)
	operation, ok := s.deviceLockOps.complete(result)
	if !ok {
		return
	}
	s.auditDeviceLockFinished(operation)
}

func (s *Server) finishDeviceLock(operationID, state, message string) bool {
	finished := false
	var finishedOperation *deviceLockOperation
	s.deviceLockOps.mu.Lock()
	operation := s.deviceLockOps.running[operationID]
	if operation != nil {
		delete(s.deviceLockOps.running, operationID)
		operation.result = &agentv1.DeviceLockResult{RequestId: operationID, State: state, Error: message, TimestampMs: time.Now().UnixMilli()}
		operation.completedAt = time.Now()
		closeDeviceLockDone(operation)
		s.deviceLockOps.results[operationID] = operation
		s.deviceLockOps.scheduleExpiryLocked(operation)
		finished = true
		finishedOperation = operation
	}
	s.deviceLockOps.mu.Unlock()
	if finished {
		s.auditDeviceLockFinished(finishedOperation)
	}
	return finished
}

func (s *Server) failDeviceLocksForDevice(deviceID, message string) {
	for _, operation := range s.deviceLockOps.failForDevice(deviceID, message) {
		s.auditDeviceLockFinished(operation)
	}
}

func (s *Server) deviceLockTimeout(operationID string) {
	operation := s.deviceLockOps.runningOperation(operationID)
	if operation == nil {
		return
	}
	timer := time.NewTimer(deviceLockTimeout)
	select {
	case <-operation.done:
		timer.Stop()
		return
	case <-timer.C:
	}
	s.finishDeviceLock(operationID, "failed", "a operação de bloqueio/desbloqueio excedeu o tempo limite")
}

func (s *Server) handleCreateDeviceLockOperation(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	var body deviceLockRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	if action != "lock" && action != "unlock" {
		writeError(w, http.StatusBadRequest, "invalid_action", "ação deve ser lock ou unlock")
		return
	}

	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para operação de bloqueio", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if device.Status == "pending" {
		writeError(w, http.StatusForbidden, "device_pending", "dispositivos pendentes não podem ser bloqueados ou desbloqueados")
		return
	}
	if device.Status != "online" {
		writeError(w, http.StatusConflict, "device_offline", "o dispositivo precisa estar online para receber a operação")
		return
	}
	osType := strings.ToLower(device.OsType.String)
	if !device.OsType.Valid || (osType != "windows" && osType != "linux") {
		writeError(w, http.StatusConflict, "unsupported_platform", "bloqueio remoto básico está disponível apenas para agentes Windows e Linux")
		return
	}
	if action == "unlock" && osType == "windows" {
		writeError(w, http.StatusConflict, "device_unlock_unsupported", "o Windows não oferece mecanismo legítimo de desbloqueio remoto sem credenciais; o usuário deve desbloquear localmente")
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsDeviceLock(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "device_lock_unsupported", "bloqueio remoto básico exige agente na versão 0.2.19 ou superior")
		return
	}

	operationID, err := auth.NewID("lockop")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	operation := &deviceLockOperation{
		id: operationID, deviceID: device.ID, userID: current.User.ID, ip: requestIP(r), action: action,
		createdAt: time.Now(), done: make(chan struct{}),
	}
	if err := s.deviceLockOps.register(operation); err != nil {
		writeError(w, http.StatusTooManyRequests, "too_many_lock_operations", err.Error())
		return
	}
	request := &agentv1.DeviceLockRequest{RequestId: operationID, Action: action}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DeviceLock{DeviceLock: request}}); err != nil {
		s.deviceLockOps.remove(operationID)
		writeError(w, http.StatusBadGateway, "agent_unreachable", "não foi possível entregar a operação ao agente conectado")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.lock_operation_requested", "device", device.ID, map[string]any{
		"operation_id": operationID, "action": action,
	}, requestIP(r))
	go s.deviceLockTimeout(operationID)
	snapshot, _ := s.deviceLockOps.snapshot(operationID)
	writeJSON(w, http.StatusAccepted, map[string]any{"operation": snapshot})
}

func (s *Server) handleGetDeviceLockOperation(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	operationID := chi.URLParam(r, "operationId")
	snapshot, ok := s.deviceLockOps.snapshot(operationID)
	if !ok || snapshot.DeviceID != deviceID {
		writeError(w, http.StatusNotFound, "lock_operation_not_found", "operação de bloqueio/desbloqueio não encontrada ou expirada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"operation": snapshot})
}
