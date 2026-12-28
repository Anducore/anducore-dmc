package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/protocol/resumehash"
	"github.com/superard/anducore-dmc/packages/updatemeta"
)

var (
	errFileTransferCancelled = errors.New("transferência cancelada pelo administrador")
	errFileTransferRequeue   = errors.New("transferência interrompida e recolocada na fila")
)

const (
	minimumFileOperationsAgentVersion      = "0.1.39"
	minimumRecursiveFileDeleteAgentVersion = "0.2.4"
	minimumResumableTransferAgentVersion   = "0.2.4"
	minimumFileCopyFidelityAgentVersion    = "0.2.5"
	maxFilePathRequestBytes                = 4096
	maxFileRequestsPerDevice               = 8
	maxFileTransfersPerDevice              = 2
	maxFileTransfersTotal                  = 16
	fileRequestTimeout                     = 15 * time.Second
	recursiveFileDeleteRequestTimeout      = 2 * time.Minute
	fileTransferStepTimeout                = 45 * time.Second
	fileTransferHistoryDefaultLimit        = 100
	fileTransferHistoryMaxLimit            = 500
	fileTransferChunkBytes                 = resumehash.ChunkBytes
)

type fileRequest struct {
	id              string
	deviceID        string
	kind            string
	userID          string
	ip              string
	path            string
	createdAt       time.Time
	listResult      chan *agentv1.FileListResult
	operationResult chan *agentv1.FileOperationResult
}

type fileTransfer struct {
	id                string
	sourceDeviceID    string
	targetDeviceID    string
	sourcePath        string
	targetPath        string
	userID            string
	ip                string
	overwrite         bool
	collisionStrategy string
	state             string
	stage             string
	errorMessage      string
	sizeBytes         uint64
	transferredBytes  uint64
	sha256            string
	resumeSHA256      string
	resumable         bool
	createdAt         time.Time
	startedAt         time.Time
	completedAt       time.Time
	readCh            chan *agentv1.FileReadChunk
	writeCh           chan *agentv1.FileWriteAck
	cancel            context.CancelCauseFunc
	attemptID         string
	copyJobID         string
	sourceOS          string
	targetOS          string
	lastPersistAt     time.Time
	lastPersistBytes  uint64
}

type fileTransferSnapshot struct {
	ID                string `json:"id"`
	SourceDeviceID    string `json:"source_device_id"`
	TargetDeviceID    string `json:"target_device_id"`
	SourcePath        string `json:"source_path"`
	TargetPath        string `json:"target_path"`
	Overwrite         bool   `json:"overwrite"`
	CollisionStrategy string `json:"collision_strategy"`
	State             string `json:"state"`
	Stage             string `json:"stage"`
	Error             string `json:"error,omitempty"`
	SizeBytes         uint64 `json:"size_bytes"`
	TransferredBytes  uint64 `json:"transferred_bytes"`
	SHA256            string `json:"sha256,omitempty"`
	CopyJobID         string `json:"copy_job_id,omitempty"`
	CreatedAt         int64  `json:"created_at"`
	StartedAt         int64  `json:"started_at"`
	CompletedAt       int64  `json:"completed_at,omitempty"`
}

func snapshotFileTransfer(transfer *fileTransfer) fileTransferSnapshot {
	snapshot := fileTransferSnapshot{
		ID: transfer.id, SourceDeviceID: transfer.sourceDeviceID, TargetDeviceID: transfer.targetDeviceID,
		SourcePath: transfer.sourcePath, TargetPath: transfer.targetPath, Overwrite: transfer.overwrite,
		CollisionStrategy: transfer.collisionStrategy, State: transfer.state, Stage: transfer.stage, Error: transfer.errorMessage, SizeBytes: transfer.sizeBytes,
		TransferredBytes: transfer.transferredBytes, SHA256: transfer.sha256, CopyJobID: transfer.copyJobID, CreatedAt: transfer.createdAt.UnixMilli(),
		StartedAt: transfer.startedAt.UnixMilli(),
	}
	if !transfer.completedAt.IsZero() {
		snapshot.CompletedAt = transfer.completedAt.UnixMilli()
	}
	return snapshot
}

func (ops *remoteOperations) registerFileRequest(request *fileRequest) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	count := 0
	for _, active := range ops.fileRequests {
		if active.deviceID == request.deviceID {
			count++
		}
	}
	if count >= maxFileRequestsPerDevice {
		return errors.New("limite de operações de arquivo simultâneas atingido para este dispositivo")
	}
	ops.fileRequests[request.id] = request
	return nil
}

func (ops *remoteOperations) removeFileRequest(requestID string) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	delete(ops.fileRequests, requestID)
}

func (ops *remoteOperations) hasFileRequest(requestID string) bool {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	_, exists := ops.fileRequests[requestID]
	return exists
}

func (ops *remoteOperations) completeFileListResult(deviceID string, result *agentv1.FileListResult) {
	ops.mu.Lock()
	request := ops.fileRequests[result.RequestId]
	if request != nil && (request.deviceID != deviceID || request.kind != "list") {
		request = nil
	}
	if request != nil {
		delete(ops.fileRequests, request.id)
	}
	ops.mu.Unlock()
	if request != nil {
		request.listResult <- result
	}
}

func (ops *remoteOperations) completeFileOperationResult(deviceID string, result *agentv1.FileOperationResult) {
	ops.mu.Lock()
	request := ops.fileRequests[result.RequestId]
	if request != nil && (request.deviceID != deviceID || request.kind != "operation") {
		request = nil
	}
	if request != nil {
		delete(ops.fileRequests, request.id)
	}
	ops.mu.Unlock()
	if request != nil {
		request.operationResult <- result
	}
}

func (ops *remoteOperations) failFileRequestsForDevice(deviceID, message string) {
	ops.mu.Lock()
	failed := make([]*fileRequest, 0)
	for id, request := range ops.fileRequests {
		if request.deviceID == deviceID {
			failed = append(failed, request)
			delete(ops.fileRequests, id)
		}
	}
	ops.mu.Unlock()
	for _, request := range failed {
		if request.kind == "list" {
			request.listResult <- &agentv1.FileListResult{RequestId: request.id, State: "failed", Error: message, Path: request.path}
		} else {
			request.operationResult <- &agentv1.FileOperationResult{RequestId: request.id, State: "failed", Error: message, Path: request.path}
		}
	}
}

func (ops *remoteOperations) fileTransferCountsLocked() (int, map[string]int) {
	total := 0
	deviceCounts := map[string]int{}
	countDevice := func(deviceID string) {
		if deviceID != "" {
			deviceCounts[deviceID]++
		}
	}
	for _, active := range ops.fileTransfers {
		if active.state != "running" {
			continue
		}
		total++
		countDevice(active.sourceDeviceID)
		countDevice(active.targetDeviceID)
	}
	for _, active := range ops.browserFiles {
		total++
		countDevice(active.deviceID)
	}
	return total, deviceCounts
}

func (ops *remoteOperations) fileTransferCapacityAvailable(sourceDeviceID, targetDeviceID string) bool {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	total, deviceCounts := ops.fileTransferCountsLocked()
	return total < maxFileTransfersTotal && deviceCounts[sourceDeviceID] < maxFileTransfersPerDevice && deviceCounts[targetDeviceID] < maxFileTransfersPerDevice
}

func (ops *remoteOperations) registerFileTransfer(transfer *fileTransfer) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	total, deviceCounts := ops.fileTransferCountsLocked()
	if total >= maxFileTransfersTotal || deviceCounts[transfer.sourceDeviceID] >= maxFileTransfersPerDevice || deviceCounts[transfer.targetDeviceID] >= maxFileTransfersPerDevice {
		return errors.New("limite de transferências simultâneas atingido para um dos dispositivos")
	}
	if ops.fileTransfers[transfer.id] != nil {
		return errors.New("transferência já está em execução")
	}
	ops.fileTransfers[transfer.id] = transfer
	return nil
}

func (ops *remoteOperations) finishFileTransfer(transferID, state, errorMessage, sha256 string) (*fileTransfer, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	transfer := ops.fileTransfers[transferID]
	if transfer == nil || transfer.state != "running" {
		return nil, false
	}
	transfer.state = state
	transfer.stage = "finished"
	transfer.errorMessage = errorMessage
	transfer.sha256 = sha256
	transfer.completedAt = time.Now()
	copyTransfer := *transfer
	delete(ops.fileTransfers, transferID)
	return &copyTransfer, true
}

func (ops *remoteOperations) getFileTransferSnapshot(transferID string) (fileTransferSnapshot, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	transfer := ops.fileTransfers[transferID]
	if transfer == nil {
		return fileTransferSnapshot{}, false
	}
	return snapshotFileTransfer(transfer), true
}

func (ops *remoteOperations) routeFileReadChunk(deviceID string, chunk *agentv1.FileReadChunk) {
	ops.mu.Lock()
	var transfer *fileTransfer
	for _, candidate := range ops.fileTransfers {
		if candidate.attemptID == chunk.TransferId {
			transfer = candidate
			break
		}
	}
	if transfer != nil && transfer.sourceDeviceID != deviceID {
		transfer = nil
	}
	var browserTransfer *browserFileTransfer
	if transfer == nil {
		candidate := ops.browserFiles[chunk.TransferId]
		if candidate != nil && candidate.direction == "download" && candidate.deviceID == deviceID {
			browserTransfer = candidate
		}
	}
	ops.mu.Unlock()
	if transfer != nil {
		select {
		case transfer.readCh <- chunk:
		default:
		}
		return
	}
	if browserTransfer != nil {
		select {
		case browserTransfer.readCh <- chunk:
		default:
		}
	}
}

func (ops *remoteOperations) routeFileWriteAck(deviceID string, ack *agentv1.FileWriteAck) {
	ops.mu.Lock()
	var transfer *fileTransfer
	for _, candidate := range ops.fileTransfers {
		if candidate.attemptID == ack.TransferId {
			transfer = candidate
			break
		}
	}
	if transfer != nil && transfer.targetDeviceID != deviceID {
		transfer = nil
	}
	var browserTransfer *browserFileTransfer
	if transfer == nil {
		candidate := ops.browserFiles[ack.TransferId]
		if candidate != nil && candidate.direction == "upload" && candidate.deviceID == deviceID {
			browserTransfer = candidate
		}
	}
	ops.mu.Unlock()
	if transfer != nil {
		select {
		case transfer.writeCh <- ack:
		default:
		}
		return
	}
	if browserTransfer != nil {
		select {
		case browserTransfer.writeCh <- ack:
		default:
		}
	}
}

func (ops *remoteOperations) cancelFileTransfersForDevice(deviceID string, cause error) {
	ops.mu.Lock()
	cancels := make([]context.CancelCauseFunc, 0)
	for _, transfer := range ops.fileTransfers {
		if transfer.state == "running" && (transfer.sourceDeviceID == deviceID || transfer.targetDeviceID == deviceID) {
			cancels = append(cancels, transfer.cancel)
		}
	}
	ops.mu.Unlock()
	for _, cancel := range cancels {
		cancel(cause)
	}
}

func (ops *remoteOperations) cancelFileTransfer(transferID string, cause error) bool {
	ops.mu.Lock()
	transfer := ops.fileTransfers[transferID]
	if transfer == nil || transfer.state != "running" {
		ops.mu.Unlock()
		return false
	}
	cancel := transfer.cancel
	ops.mu.Unlock()
	cancel(cause)
	return true
}

func agentSupportsFileOperations(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumFileOperationsAgentVersion)
	return err == nil && comparison >= 0
}

func agentSupportsRecursiveFileDelete(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumRecursiveFileDeleteAgentVersion)
	return err == nil && comparison >= 0
}

func agentSupportsResumableFileTransfer(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumResumableTransferAgentVersion)
	return err == nil && comparison >= 0
}

func agentSupportsFileCopyFidelity(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumFileCopyFidelityAgentVersion)
	return err == nil && comparison >= 0
}

func validateFileCollisionStrategyForTarget(target storegen.Device, collisionStrategy string) (int, string, string) {
	if collisionStrategy != "rename" {
		return 0, "", ""
	}
	if !target.AgentVersion.Valid || !agentSupportsFileCopyFidelity(target.AgentVersion.String) {
		return 409, "collision_strategy_unsupported", "manter ambos os arquivos em colisões exige agente de destino na versão 0.2.5 ou superior"
	}
	return 0, "", ""
}

func fileTransferModeBitsForTarget(modeBits uint32, sourceOS, targetOS string) uint32 {
	if modeBits == 0 {
		return 0
	}
	source := strings.ToLower(strings.TrimSpace(sourceOS))
	target := strings.ToLower(strings.TrimSpace(targetOS))
	if source == "" || target == "" {
		return 0
	}
	if source == target {
		return modeBits
	}
	if source == "windows" && target == "linux" {
		return 0
	}
	if source == "linux" && target == "windows" {
		return modeBits
	}
	return 0
}

func validRequestedFilePath(path string) bool {
	trimmed := strings.TrimSpace(path)
	return trimmed != "" && len(trimmed) <= maxFilePathRequestBytes && !strings.ContainsRune(trimmed, '\x00')
}

func validateFileOperationDevice(device storegen.Device) (int, string, string) {
	if device.Status == "pending" {
		return http.StatusForbidden, "device_pending", "dispositivos pendentes não podem receber operações de arquivos"
	}
	if device.Status != "online" {
		return http.StatusConflict, "device_offline", "o dispositivo precisa estar online para operações de arquivos"
	}
	osType := strings.ToLower(device.OsType.String)
	if !device.OsType.Valid || !remoteOperationsPlatformSupported(osType) {
		return http.StatusConflict, "unsupported_platform", "operações de arquivos estão disponíveis apenas para agentes Windows e Linux"
	}
	if !device.AgentVersion.Valid || !agentSupportsFileOperations(device.AgentVersion.String) {
		return http.StatusConflict, "files_unsupported", "este agente não suporta operações de arquivos; atualize o agente para a versão 0.1.39 ou superior"
	}
	return 0, "", ""
}

func (s *Server) getValidatedFileDevice(ctx context.Context, deviceID string) (storegen.Device, int, string, string) {
	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return device, http.StatusNotFound, "device_not_found", "dispositivo não encontrado"
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para operação de arquivos", "device_id", deviceID, "error", err)
		return device, http.StatusInternalServerError, "internal_error", "erro interno"
	}
	status, code, message := validateFileOperationDevice(device)
	return device, status, code, message
}

func fileEntriesResponse(entries []*agentv1.FileEntry) []map[string]any {
	response := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		response = append(response, map[string]any{
			"name": entry.Name, "path": entry.Path, "is_dir": entry.IsDir, "size_bytes": entry.SizeBytes,
			"modified_at_ms": entry.ModifiedAtMs, "mode": entry.Mode, "is_symlink": entry.IsSymlink,
		})
	}
	return response
}

func (s *Server) performFileListRequest(ctx context.Context, device storegen.Device, path, userID, ip string) (*agentv1.FileListResult, error) {
	requestID, err := auth.NewID("file")
	if err != nil {
		return nil, err
	}
	request := &fileRequest{
		id: requestID, deviceID: device.ID, kind: "list", userID: userID, ip: ip, path: path,
		createdAt: time.Now(), listResult: make(chan *agentv1.FileListResult, 1),
	}
	if err := s.remoteOps.registerFileRequest(request); err != nil {
		return nil, err
	}
	defer s.remoteOps.removeFileRequest(requestID)
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileList{
		FileList: &agentv1.FileListRequest{RequestId: requestID, Path: path},
	}}); err != nil {
		return nil, errors.New("não foi possível entregar a solicitação ao agente conectado")
	}
	select {
	case result := <-request.listResult:
		return result, nil
	case <-time.After(fileRequestTimeout):
		return nil, errors.New("o agente não respondeu à listagem dentro do tempo limite")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Server) handleListDeviceFiles(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if !validRequestedFilePath(path) {
		writeError(w, http.StatusBadRequest, "invalid_path", "informe um caminho válido de até 4096 bytes")
		return
	}
	device, status, code, message := s.getValidatedFileDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	if status, code, message := s.validateDeviceFileAccessWithUser(r.Context(), current.User, device, path, "read"); code != "" {
		writeError(w, status, code, message)
		return
	}
	result, err := s.performFileListRequest(r.Context(), device, path, current.User.ID, requestIP(r))
	if err != nil {
		writeError(w, http.StatusGatewayTimeout, "file_request_timeout", err.Error())
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.files_listed", "device", device.ID, map[string]any{
		"path": path, "state": result.State, "entries": len(result.Entries), "truncated": result.Truncated,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"state": result.State, "error": result.Error, "path": result.Path, "parent_path": result.ParentPath,
		"entries": fileEntriesResponse(result.Entries), "truncated": result.Truncated,
	})
}

type fileOperationRequestBody struct {
	Operation string `json:"operation"`
	Path      string `json:"path"`
	NewPath   string `json:"new_path"`
	Recursive bool   `json:"recursive"`
}

func (s *Server) performFileOperationRequest(ctx context.Context, device storegen.Device, body fileOperationRequestBody, userID, ip string) (*agentv1.FileOperationResult, error) {
	requestID, err := auth.NewID("file")
	if err != nil {
		return nil, err
	}
	request := &fileRequest{
		id: requestID, deviceID: device.ID, kind: "operation", userID: userID, ip: ip, path: body.Path,
		createdAt: time.Now(), operationResult: make(chan *agentv1.FileOperationResult, 1),
	}
	if err := s.remoteOps.registerFileRequest(request); err != nil {
		return nil, err
	}
	defer s.remoteOps.removeFileRequest(requestID)
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileOperation{
		FileOperation: &agentv1.FileOperationRequest{RequestId: requestID, Operation: body.Operation, Path: body.Path, NewPath: body.NewPath, Recursive: body.Recursive},
	}}); err != nil {
		return nil, errors.New("não foi possível entregar a operação ao agente conectado")
	}
	timeout := fileRequestTimeout
	if body.Operation == "delete" && body.Recursive {
		timeout = recursiveFileDeleteRequestTimeout
	}
	select {
	case result := <-request.operationResult:
		return result, nil
	case <-time.After(timeout):
		if body.Operation == "delete" && body.Recursive {
			return nil, errors.New("o agente não respondeu à exclusão recursiva dentro do tempo limite; a remoção pode continuar em execução no dispositivo")
		}
		return nil, errors.New("o agente não respondeu à operação dentro do tempo limite")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Server) handleDeviceFileOperation(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	var body fileOperationRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Operation = strings.ToLower(strings.TrimSpace(body.Operation))
	body.Path = strings.TrimSpace(body.Path)
	body.NewPath = strings.TrimSpace(body.NewPath)
	if body.Operation != "mkdir" && body.Operation != "rename" && body.Operation != "delete" {
		writeError(w, http.StatusBadRequest, "invalid_operation", "operação deve ser mkdir, rename ou delete")
		return
	}
	if body.Recursive && body.Operation != "delete" {
		writeError(w, http.StatusBadRequest, "invalid_recursive_operation", "recursive só é válido para delete")
		return
	}
	if !validRequestedFilePath(body.Path) || (body.Operation == "rename" && !validRequestedFilePath(body.NewPath)) {
		writeError(w, http.StatusBadRequest, "invalid_path", "informe caminhos válidos de até 4096 bytes")
		return
	}
	device, status, code, message := s.getValidatedFileDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	if body.Recursive && (!device.AgentVersion.Valid || !agentSupportsRecursiveFileDelete(device.AgentVersion.String)) {
		writeError(w, http.StatusConflict, "recursive_delete_unsupported", fmt.Sprintf("exclusão recursiva exige agente %s ou superior; atualize o agente", minimumRecursiveFileDeleteAgentVersion))
		return
	}
	if status, code, message := s.validateDeviceFileAccessWithUser(r.Context(), current.User, device, body.Path, "write"); code != "" {
		writeError(w, status, code, message)
		return
	}
	if body.Operation == "rename" {
		if status, code, message := s.validateDeviceFileAccessWithUser(r.Context(), current.User, device, body.NewPath, "write"); code != "" {
			writeError(w, status, code, message)
			return
		}
	}
	if body.Operation == "delete" && body.Recursive {
		s.createFileDeleteJob(w, r, device, body.Path)
		return
	}
	result, err := s.performFileOperationRequest(r.Context(), device, body, current.User.ID, requestIP(r))
	if err != nil {
		writeError(w, http.StatusGatewayTimeout, "file_request_timeout", err.Error())
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.file_operation", "device", device.ID, map[string]any{
		"operation": body.Operation, "path": body.Path, "new_path": body.NewPath, "recursive": body.Recursive, "state": result.State, "error": result.Error,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"state": result.State, "error": result.Error, "path": result.Path})
}

type createFileTransferBody struct {
	SourceDeviceID    string `json:"source_device_id"`
	SourcePath        string `json:"source_path"`
	TargetDeviceID    string `json:"target_device_id"`
	TargetPath        string `json:"target_path"`
	Overwrite         bool   `json:"overwrite"`
	CollisionStrategy string `json:"collision_strategy"`
}

func normalizeFileCollisionStrategy(strategy string, overwrite bool) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(strategy))
	if normalized == "" {
		if overwrite {
			return "overwrite", nil
		}
		return "fail", nil
	}
	switch normalized {
	case "fail", "overwrite", "rename":
		return normalized, nil
	default:
		return "", fmt.Errorf("estratégia de colisão inválida; use fail, overwrite ou rename")
	}
}

func fileCollisionStrategyOrLegacy(strategy string, overwrite bool) string {
	normalized, err := normalizeFileCollisionStrategy(strategy, overwrite)
	if err != nil {
		if overwrite {
			return "overwrite"
		}
		return "fail"
	}
	return normalized
}

func (s *Server) sendFileTransferAbort(transfer *fileTransfer, reason string, preserveTemporary bool) {
	for _, deviceID := range []string{transfer.sourceDeviceID, transfer.targetDeviceID} {
		abort := &agentv1.FileTransferAbort{TransferId: transfer.attemptID, Reason: reason}
		if deviceID == transfer.targetDeviceID {
			abort.Path = transfer.targetPath
			abort.PreserveTemporary = preserveTemporary && transfer.resumable
		}
		_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileTransferAbort{FileTransferAbort: abort}})
	}
}

func (s *Server) finishFileTransfer(transferID, state string, err error, sha256 string) {
	errorMessage := ""
	if err != nil {
		errorMessage = err.Error()
	}
	transfer, ok := s.remoteOps.finishFileTransfer(transferID, state, errorMessage, sha256)
	if !ok {
		return
	}
	s.persistFileTransfer(context.Background(), transfer)
	s.triggerFileTransferQueue()
	if transfer.copyJobID != "" {
		s.triggerFileCopyJobs()
	}
	if state != "completed" {
		s.sendFileTransferAbort(transfer, errorMessage, false)
	}
	s.audit(context.Background(), sql.NullString{String: transfer.userID, Valid: true}, "device.file_transfer_finished", "device", transfer.sourceDeviceID, map[string]any{
		"transfer_id": transfer.id, "copy_job_id": transfer.copyJobID, "state": state, "stage": transfer.stage, "error": errorMessage,
		"source_device_id": transfer.sourceDeviceID, "target_device_id": transfer.targetDeviceID,
		"source_path": transfer.sourcePath, "target_path": transfer.targetPath, "size_bytes": transfer.sizeBytes,
		"transferred_bytes": transfer.transferredBytes, "sha256": sha256, "collision_strategy": transfer.collisionStrategy,
	}, transfer.ip)
}

func transferWait[T any](ctx context.Context, channel chan T, timeout time.Duration) (T, error) {
	var zero T
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case value := <-channel:
		return value, nil
	case <-timer.C:
		return zero, errors.New("o agente não respondeu à etapa da transferência dentro do tempo limite")
	case <-ctx.Done():
		if cause := context.Cause(ctx); cause != nil {
			return zero, cause
		}
		return zero, ctx.Err()
	}
}

func (s *Server) runFileTransfer(ctx context.Context, transferID string) {
	activeTransfer, ok := s.remoteOps.fileTransferByID(transferID)
	if !ok {
		return
	}
	offset := activeTransfer.transferredBytes
	declaredSize := activeTransfer.sizeBytes
	sizeKnown := declaredSize > 0
	resumeHash := activeTransfer.resumeSHA256
	resumeValidation := activeTransfer.resumable && offset > 0 && resumehash.ValidHex(resumeHash)
	resumeStartOffset := offset
	resumeAudited := false
	if !resumeValidation {
		offset = 0
		declaredSize = 0
		sizeKnown = false
		resumeHash = ""
		resumeStartOffset = 0
	}

	for {
		s.mutateAndPersistFileTransfer(transferID, func(transfer *fileTransfer) {
			transfer.stage = "reading"
		})
		snapshot, ok := s.remoteOps.getFileTransferSnapshot(transferID)
		if !ok {
			return
		}
		activeTransfer, ok := s.remoteOps.fileTransferByID(transferID)
		if !ok {
			return
		}
		restartFromZero := func(reason string) bool {
			s.sendFileTransferAbort(activeTransfer, "retomada inválida; transferência será reiniciada do zero", false)
			if !s.resetActiveFileTransferProgress(transferID) {
				return false
			}
			rejectedBytes := resumeStartOffset
			offset = 0
			declaredSize = 0
			sizeKnown = false
			resumeHash = ""
			resumeValidation = false
			resumeStartOffset = 0
			s.audit(context.Background(), sql.NullString{String: activeTransfer.userID, Valid: activeTransfer.userID != ""}, "device.file_transfer_resume_rejected", "device", activeTransfer.sourceDeviceID, map[string]any{
				"transfer_id": transferID, "copy_job_id": activeTransfer.copyJobID, "resumed_bytes": rejectedBytes, "error": reason,
				"source_device_id": activeTransfer.sourceDeviceID, "target_device_id": activeTransfer.targetDeviceID,
				"source_path": activeTransfer.sourcePath, "target_path": activeTransfer.targetPath,
			}, activeTransfer.ip)
			return true
		}

		attemptID := activeTransfer.attemptID
		readRequest := &agentv1.FileReadRequest{TransferId: attemptID, Path: snapshot.SourcePath, Offset: offset, MaxBytes: fileTransferChunkBytes, ResumeHash: resumeHash}
		if err := s.agents.send(snapshot.SourceDeviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileRead{FileRead: readRequest}}); err != nil {
			s.requeueFileTransfer(transferID, errors.New("não foi possível solicitar leitura ao agente de origem"))
			return
		}
		chunk, err := transferWait(ctx, activeTransfer.readCh, fileTransferStepTimeout)
		if err != nil {
			if errors.Is(err, errFileTransferRequeue) {
				s.requeueFileTransfer(transferID, err)
				return
			}
			state := "failed"
			if errors.Is(err, errFileTransferCancelled) {
				state = "cancelled"
			}
			s.finishFileTransfer(transferID, state, err, "")
			return
		}
		if chunk.State != "ok" {
			if resumeValidation && chunk.State == "resume_invalid" {
				if !restartFromZero(chunk.Error) {
					return
				}
				continue
			}
			s.finishFileTransfer(transferID, "failed", fmt.Errorf("origem: %s", chunk.Error), "")
			return
		}
		if chunk.Offset != offset {
			s.finishFileTransfer(transferID, "failed", fmt.Errorf("origem retornou offset %d, esperado %d", chunk.Offset, offset), "")
			return
		}
		if len(chunk.Data) > fileTransferChunkBytes {
			s.finishFileTransfer(transferID, "failed", errors.New("origem retornou chunk maior que o permitido"), "")
			return
		}
		if len(chunk.Data) == 0 && !chunk.EndOfFile {
			s.finishFileTransfer(transferID, "failed", errors.New("origem retornou chunk vazio antes do fim do arquivo"), "")
			return
		}
		if !sizeKnown {
			declaredSize = chunk.SizeBytes
			sizeKnown = true
			s.mutateAndPersistFileTransfer(transferID, func(transfer *fileTransfer) {
				transfer.sizeBytes = declaredSize
			})
		} else if chunk.SizeBytes != declaredSize {
			if resumeValidation {
				if !restartFromZero("tamanho declarado pela origem mudou durante a retomada") {
					return
				}
				continue
			}
			s.finishFileTransfer(transferID, "failed", errors.New("tamanho declarado pela origem mudou durante a transferência"), "")
			return
		}
		if chunk.EndOfFile && chunk.Sha256 == "" {
			s.finishFileTransfer(transferID, "failed", errors.New("origem não informou o SHA-256 final"), "")
			return
		}

		s.mutateAndPersistFileTransfer(transferID, func(transfer *fileTransfer) {
			transfer.stage = "writing"
		})
		writeRequest := &agentv1.FileWriteChunk{
			TransferId: attemptID, Path: snapshot.TargetPath, Offset: offset, Data: chunk.Data,
			Final: chunk.EndOfFile, SizeBytes: declaredSize, Sha256: chunk.Sha256, Overwrite: snapshot.Overwrite,
			Resumable: activeTransfer.resumable, ResumeHash: resumeHash,
			ModifiedAtMs: chunk.ModifiedAtMs, ModeBits: fileTransferModeBitsForTarget(chunk.ModeBits, activeTransfer.sourceOS, activeTransfer.targetOS), CollisionStrategy: snapshot.CollisionStrategy,
		}
		if err := s.agents.send(snapshot.TargetDeviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileWrite{FileWrite: writeRequest}}); err != nil {
			s.requeueFileTransfer(transferID, errors.New("não foi possível enviar escrita ao agente de destino"))
			return
		}
		ack, err := transferWait(ctx, activeTransfer.writeCh, fileTransferStepTimeout)
		if err != nil {
			if errors.Is(err, errFileTransferRequeue) {
				s.requeueFileTransfer(transferID, err)
				return
			}
			state := "failed"
			if errors.Is(err, errFileTransferCancelled) {
				state = "cancelled"
			}
			s.finishFileTransfer(transferID, state, err, "")
			return
		}
		if ack.State != "ok" {
			if resumeValidation && ack.State == "resume_invalid" {
				if !restartFromZero(ack.Error) {
					return
				}
				continue
			}
			s.finishFileTransfer(transferID, "failed", fmt.Errorf("destino: %s", ack.Error), "")
			return
		}
		if ack.Offset != offset || ack.Final != chunk.EndOfFile {
			s.finishFileTransfer(transferID, "failed", fmt.Errorf("destino confirmou offset/final inesperado: offset %d, final %t", ack.Offset, ack.Final), "")
			return
		}
		if ack.Final && strings.TrimSpace(ack.Path) != "" && ack.Path != snapshot.TargetPath {
			s.mutateAndPersistFileTransfer(transferID, func(transfer *fileTransfer) {
				transfer.targetPath = ack.Path
			})
		}
		nextResumeHash, err := resumehash.AdvanceHex(resumeHash, offset, chunk.Data)
		if err != nil {
			s.finishFileTransfer(transferID, "failed", err, "")
			return
		}
		offset += uint64(len(chunk.Data))
		resumeHash = nextResumeHash
		s.mutateAndPersistFileTransfer(transferID, func(transfer *fileTransfer) {
			transfer.transferredBytes = offset
			transfer.resumeSHA256 = resumeHash
		})
		if resumeValidation {
			resumeValidation = false
			if !resumeAudited {
				resumeAudited = true
				s.audit(context.Background(), sql.NullString{String: activeTransfer.userID, Valid: activeTransfer.userID != ""}, "device.file_transfer_resumed", "device", activeTransfer.sourceDeviceID, map[string]any{
					"transfer_id": transferID, "copy_job_id": activeTransfer.copyJobID, "resumed_bytes": resumeStartOffset, "transferred_bytes": offset,
					"source_device_id": activeTransfer.sourceDeviceID, "target_device_id": activeTransfer.targetDeviceID,
					"source_path": activeTransfer.sourcePath, "target_path": activeTransfer.targetPath,
				}, activeTransfer.ip)
			}
		}
		if chunk.EndOfFile {
			if offset != declaredSize {
				s.finishFileTransfer(transferID, "failed", fmt.Errorf("transferência finalizada com %d de %d bytes", offset, declaredSize), "")
				return
			}
			if !strings.EqualFold(ack.Sha256, chunk.Sha256) {
				s.finishFileTransfer(transferID, "failed", errors.New("SHA-256 confirmado pelo destino não confere com a origem"), "")
				return
			}
			s.finishFileTransfer(transferID, "completed", nil, chunk.Sha256)
			return
		}
	}
}

func (ops *remoteOperations) fileTransferByID(transferID string) (*fileTransfer, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	transfer := ops.fileTransfers[transferID]
	return transfer, transfer != nil
}

func (s *Server) handleCreateFileTransfer(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var body createFileTransferBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.SourceDeviceID = strings.TrimSpace(body.SourceDeviceID)
	body.TargetDeviceID = strings.TrimSpace(body.TargetDeviceID)
	body.SourcePath = strings.TrimSpace(body.SourcePath)
	body.TargetPath = strings.TrimSpace(body.TargetPath)
	if body.SourceDeviceID == "" || body.TargetDeviceID == "" {
		writeError(w, http.StatusBadRequest, "invalid_devices", "informe os dispositivos de origem e destino")
		return
	}
	if !validRequestedFilePath(body.SourcePath) || !validRequestedFilePath(body.TargetPath) {
		writeError(w, http.StatusBadRequest, "invalid_path", "informe caminhos válidos de até 4096 bytes")
		return
	}
	if body.SourceDeviceID == body.TargetDeviceID && body.SourcePath == body.TargetPath {
		writeError(w, http.StatusBadRequest, "same_file", "origem e destino não podem ser o mesmo arquivo")
		return
	}
	source, status, code, message := s.getValidatedFileTransferDevice(r.Context(), body.SourceDeviceID)
	if code != "" {
		writeError(w, status, code, "origem: "+message)
		return
	}
	target, status, code, message := s.getValidatedFileTransferDevice(r.Context(), body.TargetDeviceID)
	if code != "" {
		writeError(w, status, code, "destino: "+message)
		return
	}
	if status, code, message := s.validateDeviceFileAccessWithUser(r.Context(), current.User, source, body.SourcePath, "read"); code != "" {
		writeError(w, status, code, "origem: "+message)
		return
	}
	if status, code, message := s.validateDeviceFileAccessWithUser(r.Context(), current.User, target, body.TargetPath, "write"); code != "" {
		writeError(w, status, code, "destino: "+message)
		return
	}
	collisionStrategy, err := normalizeFileCollisionStrategy(body.CollisionStrategy, body.Overwrite)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_collision_strategy", err.Error())
		return
	}
	if status, code, message := validateFileCollisionStrategyForTarget(target, collisionStrategy); code != "" {
		writeError(w, status, code, message)
		return
	}
	if strings.TrimSpace(body.CollisionStrategy) != "" {
		body.Overwrite = collisionStrategy == "overwrite"
	}
	transferID, err := auth.NewID("xfer")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	overwriteValue := int64(0)
	if body.Overwrite {
		overwriteValue = 1
	}
	row, err := s.queries.CreateFileTransfer(r.Context(), storegen.CreateFileTransferParams{
		ID: transferID, SourceDeviceID: source.ID, TargetDeviceID: target.ID, SourcePath: body.SourcePath, TargetPath: body.TargetPath,
		OverwriteExisting: overwriteValue, CollisionStrategy: collisionStrategy, State: "queued", Stage: "queued", CreatedBy: nullString(current.User.ID), CreatedIp: nullString(requestIP(r)),
		CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		s.logger.Error("criar transferência persistente", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.file_transfer_requested", "device", source.ID, map[string]any{
		"transfer_id": transferID, "source_device_id": source.ID, "target_device_id": target.ID,
		"source_path": body.SourcePath, "target_path": body.TargetPath, "overwrite": body.Overwrite, "collision_strategy": collisionStrategy, "queued": true,
	}, requestIP(r))
	s.triggerFileTransferQueue()
	writeJSON(w, http.StatusAccepted, map[string]any{"transfer": fileTransferSnapshotFromRow(row)})
}

func (s *Server) handleListFileTransfers(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	limit := int64(fileTransferHistoryDefaultLimit)
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, err := strconv.ParseInt(rawLimit, 10, 64)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "invalid_limit", "limite de histórico inválido")
			return
		}
		limit = parsed
	}
	if limit > fileTransferHistoryMaxLimit {
		limit = fileTransferHistoryMaxLimit
	}
	var rows []storegen.FileTransfer
	var err error
	if hasFullAccessRole(current.User.Role) {
		rows, err = s.queries.ListFileTransfers(r.Context(), limit)
	} else {
		rows, err = s.queries.ListFileTransfersByCreator(r.Context(), storegen.ListFileTransfersByCreatorParams{CreatedBy: nullString(current.User.ID), LimitCount: limit})
	}
	if err != nil {
		s.logger.Error("listar histórico de transferências", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	transfers := make([]fileTransferSnapshot, 0, len(rows))
	for _, row := range rows {
		transfers = append(transfers, fileTransferSnapshotFromRow(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"transfers": transfers})
}

func (s *Server) handleGetFileTransfer(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	transferID := chi.URLParam(r, "id")
	row, err := s.queries.GetFileTransferByID(r.Context(), transferID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "transfer_not_found", "transferência não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar transferência", "transfer_id", transferID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if !userCanAccessFileJob(current.User, row.CreatedBy) {
		writeFileJobForbidden(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transfer": fileTransferSnapshotFromRow(row)})
}

func (s *Server) handleCancelFileTransfer(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	transferID := chi.URLParam(r, "id")
	row, err := s.queries.GetFileTransferByID(r.Context(), transferID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "transfer_not_found", "transferência não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar transferência para cancelamento", "transfer_id", transferID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if !userCanAccessFileJob(current.User, row.CreatedBy) {
		writeFileJobForbidden(w)
		return
	}
	if row.State == "queued" {
		if s.cancelQueuedFileTransfer(row) {
			writeJSON(w, http.StatusAccepted, map[string]any{"status": "cancelled"})
			return
		}
		current, err := s.queries.GetFileTransferByID(r.Context(), transferID)
		if err != nil || current.State != "running" {
			writeError(w, http.StatusConflict, "transfer_not_running", "transferência não está mais na fila")
			return
		}
		row = current
	}
	if row.State != "running" {
		writeError(w, http.StatusConflict, "transfer_not_running", "transferência não está em execução ou na fila")
		return
	}
	now := time.Now().UnixMilli()
	marked, err := s.queries.MarkFileTransferCancelRequested(r.Context(), storegen.MarkFileTransferCancelRequestedParams{ID: transferID, UpdatedAt: now})
	if err != nil {
		s.logger.Error("marcar cancelamento de transferência", "transfer_id", transferID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if marked == 0 {
		current, err := s.queries.GetFileTransferByID(r.Context(), transferID)
		if err == nil && current.State == "queued" && s.cancelQueuedFileTransfer(current) {
			writeJSON(w, http.StatusAccepted, map[string]any{"status": "cancelled"})
			return
		}
		writeError(w, http.StatusConflict, "transfer_not_running", "transferência não está mais em execução ou na fila")
		return
	}
	_ = s.remoteOps.cancelFileTransfer(transferID, errFileTransferCancelled)
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "cancelling"})
}

func (s *Server) failFileOperationsForDevice(deviceID, message string) {
	s.remoteOps.failFileRequestsForDevice(deviceID, message)
	s.remoteOps.cancelFileTransfersForDevice(deviceID, errFileTransferRequeue)
	s.remoteOps.cancelBrowserFileTransfersForDevice(deviceID, errors.New(message))
}
