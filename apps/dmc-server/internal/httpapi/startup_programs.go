package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/anducore/anducore-dmc/packages/updatemeta"
	"google.golang.org/protobuf/encoding/protojson"
)

const (
	minimumStartupProgramsAgentVersion = "0.2.16"
	maxStartupOperationsPerDevice      = 4
	startupOperationResultRetention    = 10 * time.Minute
)

var startupProgramIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,96}$`)

type startupProgramOperations struct {
	mu      sync.Mutex
	running map[string]*startupProgramOperation
	results map[string]*startupProgramOperation
}

type startupProgramOperation struct {
	id          string
	deviceID    string
	userID      string
	ip          string
	programID   string
	programName string
	mechanism   string
	scope       string
	targetUser  string
	operation   string
	createdAt   time.Time
	completedAt time.Time
	result      *agentv1.StartupProgramOperationResult
}

type startupProgramOperationRequestBody struct {
	ProgramID string `json:"program_id"`
	Operation string `json:"operation"`
}

func newStartupProgramOperations() *startupProgramOperations {
	return &startupProgramOperations{running: map[string]*startupProgramOperation{}, results: map[string]*startupProgramOperation{}}
}

func agentSupportsStartupPrograms(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumStartupProgramsAgentVersion)
	return err == nil && comparison >= 0
}

func (ops *startupProgramOperations) register(operation *startupProgramOperation) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	count := 0
	for _, active := range ops.running {
		if active.deviceID == operation.deviceID {
			count++
		}
	}
	if count >= maxStartupOperationsPerDevice {
		return errors.New("limite de operações de inicialização simultâneas atingido para este dispositivo")
	}
	ops.running[operation.id] = operation
	return nil
}

func (ops *startupProgramOperations) remove(operationID string) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	delete(ops.running, operationID)
}

func (ops *startupProgramOperations) complete(result *agentv1.StartupProgramOperationResult) (*startupProgramOperation, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	operation := ops.running[result.RequestId]
	if operation == nil {
		return nil, false
	}
	delete(ops.running, result.RequestId)
	operation.result = result
	operation.completedAt = time.Now()
	ops.results[operation.id] = operation
	ops.purgeExpiredLocked()
	return operation, true
}

func (ops *startupProgramOperations) failForDevice(deviceID, message string) []*startupProgramOperation {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	failed := make([]*startupProgramOperation, 0)
	for id, operation := range ops.running {
		if operation.deviceID != deviceID {
			continue
		}
		delete(ops.running, id)
		operation.result = &agentv1.StartupProgramOperationResult{RequestId: id, State: "failed", Error: message, TimestampMs: time.Now().UnixMilli()}
		operation.completedAt = time.Now()
		ops.results[id] = operation
		failed = append(failed, operation)
	}
	ops.purgeExpiredLocked()
	return failed
}

func (ops *startupProgramOperations) get(operationID string) (*startupProgramOperation, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeExpiredLocked()
	if operation := ops.running[operationID]; operation != nil {
		return operation, false
	}
	if operation := ops.results[operationID]; operation != nil {
		return operation, true
	}
	return nil, false
}

func (ops *startupProgramOperations) purgeExpiredLocked() {
	cutoff := time.Now().Add(-startupOperationResultRetention)
	for id, operation := range ops.results {
		if operation.completedAt.Before(cutoff) {
			delete(ops.results, id)
		}
	}
}

func startupProgramProtoJSON(program *agentv1.StartupProgram) json.RawMessage {
	if program == nil {
		return nil
	}
	encoded, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(program)
	if err != nil || !json.Valid(encoded) {
		return nil
	}
	return json.RawMessage(encoded)
}

func startupProgramOperationResponse(operation *startupProgramOperation) map[string]any {
	response := map[string]any{
		"id":         operation.id,
		"state":      "running",
		"program_id": operation.programID,
		"operation":  operation.operation,
		"created_at": operation.createdAt.UnixMilli(),
	}
	if operation.result == nil {
		return response
	}
	state := operation.result.State
	if state == "ok" {
		state = "completed"
	}
	response["state"] = state
	response["error"] = operation.result.Error
	response["completed_at"] = operation.completedAt.UnixMilli()
	response["timestamp_ms"] = operation.result.TimestampMs
	if program := startupProgramProtoJSON(operation.result.Program); program != nil {
		response["program"] = program
	}
	return response
}

func startupProgramFromInventory(reportJSON, programID string) *agentv1.StartupProgram {
	var report agentv1.InventoryReport
	if err := protojson.Unmarshal([]byte(reportJSON), &report); err != nil {
		return nil
	}
	for _, item := range report.GetStartupPrograms().GetItems() {
		if item.GetId() == programID {
			return item
		}
	}
	return nil
}

func redactStartupProgramCommands(reportJSON string) json.RawMessage {
	var report agentv1.InventoryReport
	if err := protojson.Unmarshal([]byte(reportJSON), &report); err != nil {
		return jsonOrNull(reportJSON)
	}
	if len(report.GetStartupPrograms().GetItems()) == 0 {
		return jsonOrNull(reportJSON)
	}
	for _, item := range report.GetStartupPrograms().GetItems() {
		item.Command = ""
	}
	encoded, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(&report)
	if err != nil || !json.Valid(encoded) {
		return jsonOrNull(reportJSON)
	}
	return json.RawMessage(encoded)
}

func (s *Server) patchInventoryStartupProgram(ctx context.Context, deviceID string, program *agentv1.StartupProgram) {
	if program == nil || program.GetId() == "" {
		return
	}
	row, err := s.queries.GetDeviceInventory(ctx, deviceID)
	if err != nil {
		return
	}
	var report agentv1.InventoryReport
	if err := protojson.Unmarshal([]byte(row.ReportJson), &report); err != nil || report.StartupPrograms == nil {
		return
	}
	replaced := false
	for index, item := range report.StartupPrograms.Items {
		if item.GetId() == program.GetId() {
			report.StartupPrograms.Items[index] = program
			replaced = true
			break
		}
	}
	if !replaced {
		return
	}
	report.StartupPrograms.CollectedAtMs = time.Now().UnixMilli()
	encoded, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(&report)
	if err != nil {
		return
	}
	now := time.Now().UnixMilli()
	if err := s.queries.UpsertDeviceInventory(ctx, storegen.UpsertDeviceInventoryParams{
		DeviceID: deviceID, ReportJson: string(encoded), CreatedAt: row.CreatedAt, UpdatedAt: now,
	}); err != nil {
		s.logger.Warn("atualizar inventário após operação de inicialização", "device_id", deviceID, "program_id", program.GetId(), "error", err)
	}
}

func (s *Server) handleCreateStartupProgramOperation(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	var body startupProgramOperationRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.ProgramID = strings.TrimSpace(body.ProgramID)
	body.Operation = strings.ToLower(strings.TrimSpace(body.Operation))
	if !startupProgramIDPattern.MatchString(body.ProgramID) {
		writeError(w, http.StatusBadRequest, "invalid_program_id", "identificador de programa de inicialização inválido")
		return
	}
	if body.Operation != "enable" && body.Operation != "disable" {
		writeError(w, http.StatusBadRequest, "invalid_operation", "operação deve ser enable ou disable")
		return
	}

	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para operação de inicialização", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if device.Status == "pending" {
		writeError(w, http.StatusForbidden, "device_pending", "dispositivos pendentes não podem alterar programas de inicialização")
		return
	}
	if device.Status != "online" {
		writeError(w, http.StatusConflict, "device_offline", "o dispositivo precisa estar online para alterar programas de inicialização")
		return
	}
	osType := strings.ToLower(device.OsType.String)
	if !device.OsType.Valid || (osType != "windows" && osType != "linux") {
		writeError(w, http.StatusConflict, "unsupported_platform", "gerenciamento de programas de inicialização está disponível apenas para agentes Windows e Linux")
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsStartupPrograms(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "startup_programs_unsupported", "este agente não suporta gerenciamento de programas de inicialização; atualize o agente para a versão 0.2.16 ou superior")
		return
	}
	inventoryRow, err := s.queries.GetDeviceInventory(r.Context(), device.ID)
	if err != nil {
		writeError(w, http.StatusConflict, "startup_inventory_unavailable", "o inventário de programas de inicialização ainda não foi recebido deste agente")
		return
	}
	program := startupProgramFromInventory(inventoryRow.ReportJson, body.ProgramID)
	if program == nil {
		writeError(w, http.StatusConflict, "startup_program_not_found", "programa de inicialização não encontrado no inventário atual; atualize os dados do dispositivo")
		return
	}
	if !program.GetCanToggle() {
		writeError(w, http.StatusConflict, "startup_program_readonly", "este mecanismo de inicialização não permite alteração reversível por este agente")
		return
	}

	operationID, err := auth.NewID("spop")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	operation := &startupProgramOperation{
		id: operationID, deviceID: device.ID, userID: current.User.ID, ip: requestIP(r), programID: body.ProgramID,
		programName: program.GetName(), mechanism: program.GetMechanism(), scope: program.GetScope(), targetUser: program.GetUser(),
		operation: body.Operation, createdAt: time.Now(),
	}
	if err := s.startupOps.register(operation); err != nil {
		writeError(w, http.StatusTooManyRequests, "too_many_operations", err.Error())
		return
	}
	request := &agentv1.StartupProgramOperationRequest{RequestId: operationID, ProgramId: body.ProgramID, Operation: body.Operation}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_StartupProgramOperation{StartupProgramOperation: request}}); err != nil {
		s.startupOps.remove(operationID)
		writeError(w, http.StatusConflict, "agent_unreachable", "não foi possível entregar a operação ao agente conectado")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.startup_program_operation_requested", "device", device.ID, map[string]any{
		"operation_id": operationID, "program_id": body.ProgramID, "program_name": program.GetName(), "operation": body.Operation,
		"mechanism": program.GetMechanism(), "scope": program.GetScope(), "target_user": program.GetUser(),
	}, requestIP(r))
	writeJSON(w, http.StatusAccepted, map[string]any{"operation": startupProgramOperationResponse(operation)})
}

func (s *Server) handleGetStartupProgramOperation(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	operationID := chi.URLParam(r, "operationId")
	operation, completed := s.startupOps.get(operationID)
	if operation == nil || operation.deviceID != deviceID {
		writeError(w, http.StatusNotFound, "operation_not_found", "operação de inicialização não encontrada ou expirada")
		return
	}
	_ = completed
	writeJSON(w, http.StatusOK, map[string]any{"operation": startupProgramOperationResponse(operation)})
}

func (s *Server) completeStartupProgramOperation(deviceID string, result *agentv1.StartupProgramOperationResult) {
	operation, ok := s.startupOps.complete(result)
	if !ok {
		return
	}
	if result.GetState() == "ok" {
		s.patchInventoryStartupProgram(context.Background(), deviceID, result.GetProgram())
	}
	s.audit(context.Background(), sql.NullString{String: operation.userID, Valid: true}, "device.startup_program_operation_finished", "device", operation.deviceID, map[string]any{
		"operation_id": operation.id, "program_id": operation.programID, "program_name": operation.programName, "operation": operation.operation,
		"mechanism": operation.mechanism, "scope": operation.scope, "target_user": operation.targetUser,
		"state": result.GetState(), "error": result.GetError(), "duration_ms": time.Since(operation.createdAt).Milliseconds(),
	}, operation.ip)
}

func (s *Server) failStartupProgramOperationsForDevice(deviceID, message string) {
	for _, operation := range s.startupOps.failForDevice(deviceID, message) {
		s.audit(context.Background(), sql.NullString{String: operation.userID, Valid: true}, "device.startup_program_operation_finished", "device", operation.deviceID, map[string]any{
			"operation_id": operation.id, "program_id": operation.programID, "program_name": operation.programName, "operation": operation.operation,
			"mechanism": operation.mechanism, "scope": operation.scope, "target_user": operation.targetUser,
			"state": "failed", "error": message, "duration_ms": time.Since(operation.createdAt).Milliseconds(),
		}, operation.ip)
	}
}
