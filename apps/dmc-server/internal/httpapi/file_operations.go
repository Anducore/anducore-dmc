package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/updatemeta"
)

var errFileTransferCancelled = errors.New("transferência cancelada pelo administrador")

const (
	minimumFileOperationsAgentVersion = "0.1.39"
	maxFilePathRequestBytes           = 4096
	maxFileRequestsPerDevice          = 8
	maxFileTransfersPerDevice         = 2
	maxFileTransfersTotal             = 16
	fileRequestTimeout                = 15 * time.Second
	fileTransferStepTimeout           = 45 * time.Second
	fileTransferResultRetention       = 10 * time.Minute
	fileTransferChunkBytes            = 256 * 1024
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
	id               string
	sourceDeviceID   string
	targetDeviceID   string
	sourcePath       string
	targetPath       string
	userID           string
	ip               string
	overwrite        bool
	state            string
	stage            string
	errorMessage     string
	sizeBytes        uint64
	transferredBytes uint64
	sha256           string
	createdAt        time.Time
	startedAt        time.Time
	completedAt      time.Time
	readCh           chan *agentv1.FileReadChunk
	writeCh          chan *agentv1.FileWriteAck
	cancel           context.CancelCauseFunc
}

type fileTransferSnapshot struct {
	ID               string `json:"id"`
	SourceDeviceID   string `json:"source_device_id"`
	TargetDeviceID   string `json:"target_device_id"`
	SourcePath       string `json:"source_path"`
	TargetPath       string `json:"target_path"`
	Overwrite        bool   `json:"overwrite"`
	State            string `json:"state"`
	Stage            string `json:"stage"`
	Error            string `json:"error,omitempty"`
	SizeBytes        uint64 `json:"size_bytes"`
	TransferredBytes uint64 `json:"transferred_bytes"`
	SHA256           string `json:"sha256,omitempty"`
	CreatedAt        int64  `json:"created_at"`
	StartedAt        int64  `json:"started_at"`
	CompletedAt      int64  `json:"completed_at,omitempty"`
}

func snapshotFileTransfer(transfer *fileTransfer) fileTransferSnapshot {
	snapshot := fileTransferSnapshot{
		ID: transfer.id, SourceDeviceID: transfer.sourceDeviceID, TargetDeviceID: transfer.targetDeviceID,
		SourcePath: transfer.sourcePath, TargetPath: transfer.targetPath, Overwrite: transfer.overwrite,
		State: transfer.state, Stage: transfer.stage, Error: transfer.errorMessage, SizeBytes: transfer.sizeBytes,
		TransferredBytes: transfer.transferredBytes, SHA256: transfer.sha256, CreatedAt: transfer.createdAt.UnixMilli(),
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

func (ops *remoteOperations) purgeFileTransfersLocked() {
	cutoff := time.Now().Add(-fileTransferResultRetention)
	for id, transfer := range ops.fileTransfers {
		if !transfer.completedAt.IsZero() && transfer.completedAt.Before(cutoff) {
			delete(ops.fileTransfers, id)
		}
	}
}

func (ops *remoteOperations) registerFileTransfer(transfer *fileTransfer) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeFileTransfersLocked()
	total := 0
	sourceCount := 0
	targetCount := 0
	for _, active := range ops.fileTransfers {
		if active.state != "running" {
			continue
		}
		total++
		if active.sourceDeviceID == transfer.sourceDeviceID || active.targetDeviceID == transfer.sourceDeviceID {
			sourceCount++
		}
		if active.sourceDeviceID == transfer.targetDeviceID || active.targetDeviceID == transfer.targetDeviceID {
			targetCount++
		}
	}
	if total >= maxFileTransfersTotal || sourceCount >= maxFileTransfersPerDevice || targetCount >= maxFileTransfersPerDevice {
		return errors.New("limite de transferências simultâneas atingido para um dos dispositivos")
	}
	ops.fileTransfers[transfer.id] = transfer
	return nil
}

func (ops *remoteOperations) mutateFileTransfer(transferID string, mutate func(*fileTransfer)) bool {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	transfer := ops.fileTransfers[transferID]
	if transfer == nil {
		return false
	}
	mutate(transfer)
	return true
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
	ops.purgeFileTransfersLocked()
	return &copyTransfer, true
}

func (ops *remoteOperations) getFileTransferSnapshot(transferID string) (fileTransferSnapshot, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeFileTransfersLocked()
	transfer := ops.fileTransfers[transferID]
	if transfer == nil {
		return fileTransferSnapshot{}, false
	}
	return snapshotFileTransfer(transfer), true
}

func (ops *remoteOperations) listFileTransferSnapshots() []fileTransferSnapshot {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeFileTransfersLocked()
	result := make([]fileTransferSnapshot, 0, len(ops.fileTransfers))
	for _, transfer := range ops.fileTransfers {
		result = append(result, snapshotFileTransfer(transfer))
	}
	return result
}

func (ops *remoteOperations) routeFileReadChunk(deviceID string, chunk *agentv1.FileReadChunk) {
	ops.mu.Lock()
	transfer := ops.fileTransfers[chunk.TransferId]
	if transfer != nil && transfer.sourceDeviceID != deviceID {
		transfer = nil
	}
	ops.mu.Unlock()
	if transfer == nil {
		return
	}
	select {
	case transfer.readCh <- chunk:
	default:
	}
}

func (ops *remoteOperations) routeFileWriteAck(deviceID string, ack *agentv1.FileWriteAck) {
	ops.mu.Lock()
	transfer := ops.fileTransfers[ack.TransferId]
	if transfer != nil && transfer.targetDeviceID != deviceID {
		transfer = nil
	}
	ops.mu.Unlock()
	if transfer == nil {
		return
	}
	select {
	case transfer.writeCh <- ack:
	default:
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
		FileOperation: &agentv1.FileOperationRequest{RequestId: requestID, Operation: body.Operation, Path: body.Path, NewPath: body.NewPath},
	}}); err != nil {
		return nil, errors.New("não foi possível entregar a operação ao agente conectado")
	}
	select {
	case result := <-request.operationResult:
		return result, nil
	case <-time.After(fileRequestTimeout):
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
	if !validRequestedFilePath(body.Path) || (body.Operation == "rename" && !validRequestedFilePath(body.NewPath)) {
		writeError(w, http.StatusBadRequest, "invalid_path", "informe caminhos válidos de até 4096 bytes")
		return
	}
	device, status, code, message := s.getValidatedFileDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	result, err := s.performFileOperationRequest(r.Context(), device, body, current.User.ID, requestIP(r))
	if err != nil {
		writeError(w, http.StatusGatewayTimeout, "file_request_timeout", err.Error())
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.file_operation", "device", device.ID, map[string]any{
		"operation": body.Operation, "path": body.Path, "new_path": body.NewPath, "state": result.State, "error": result.Error,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"state": result.State, "error": result.Error, "path": result.Path})
}

type createFileTransferBody struct {
	SourceDeviceID string `json:"source_device_id"`
	SourcePath     string `json:"source_path"`
	TargetDeviceID string `json:"target_device_id"`
	TargetPath     string `json:"target_path"`
	Overwrite      bool   `json:"overwrite"`
}

func (s *Server) sendFileTransferAbort(transfer *fileTransfer, reason string) {
	abort := &agentv1.FileTransferAbort{TransferId: transfer.id, Reason: reason}
	for _, deviceID := range []string{transfer.sourceDeviceID, transfer.targetDeviceID} {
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
	if state != "completed" {
		s.sendFileTransferAbort(transfer, errorMessage)
	}
	s.audit(context.Background(), sql.NullString{String: transfer.userID, Valid: true}, "device.file_transfer_finished", "device", transfer.sourceDeviceID, map[string]any{
		"transfer_id": transfer.id, "state": state, "stage": transfer.stage, "error": errorMessage,
		"source_device_id": transfer.sourceDeviceID, "target_device_id": transfer.targetDeviceID,
		"source_path": transfer.sourcePath, "target_path": transfer.targetPath, "size_bytes": transfer.sizeBytes,
		"transferred_bytes": transfer.transferredBytes, "sha256": sha256,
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
	var offset uint64
	var declaredSize uint64
	sizeKnown := false
	for {
		s.remoteOps.mutateFileTransfer(transferID, func(transfer *fileTransfer) {
			transfer.stage = "reading"
		})
		var snapshot fileTransferSnapshot
		var ok bool
		snapshot, ok = s.remoteOps.getFileTransferSnapshot(transferID)
		if !ok {
			return
		}
		readRequest := &agentv1.FileReadRequest{TransferId: transferID, Path: snapshot.SourcePath, Offset: offset, MaxBytes: fileTransferChunkBytes}
		if err := s.agents.send(snapshot.SourceDeviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileRead{FileRead: readRequest}}); err != nil {
			s.finishFileTransfer(transferID, "failed", errors.New("não foi possível solicitar leitura ao agente de origem"), "")
			return
		}
		transferForChannels, ok := s.remoteOps.fileTransferByID(transferID)
		if !ok {
			return
		}
		chunk, err := transferWait(ctx, transferForChannels.readCh, fileTransferStepTimeout)
		if err != nil {
			state := "failed"
			if errors.Is(err, errFileTransferCancelled) {
				state = "cancelled"
			}
			s.finishFileTransfer(transferID, state, err, "")
			return
		}
		if chunk.State != "ok" {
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
			s.remoteOps.mutateFileTransfer(transferID, func(transfer *fileTransfer) {
				transfer.sizeBytes = declaredSize
			})
		} else if chunk.SizeBytes != declaredSize {
			s.finishFileTransfer(transferID, "failed", errors.New("tamanho declarado pela origem mudou durante a transferência"), "")
			return
		}
		if chunk.EndOfFile && chunk.Sha256 == "" {
			s.finishFileTransfer(transferID, "failed", errors.New("origem não informou o SHA-256 final"), "")
			return
		}

		s.remoteOps.mutateFileTransfer(transferID, func(transfer *fileTransfer) {
			transfer.stage = "writing"
		})
		writeRequest := &agentv1.FileWriteChunk{
			TransferId: transferID, Path: snapshot.TargetPath, Offset: offset, Data: chunk.Data,
			Final: chunk.EndOfFile, SizeBytes: declaredSize, Sha256: chunk.Sha256, Overwrite: snapshot.Overwrite,
		}
		if err := s.agents.send(snapshot.TargetDeviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileWrite{FileWrite: writeRequest}}); err != nil {
			s.finishFileTransfer(transferID, "failed", errors.New("não foi possível enviar escrita ao agente de destino"), "")
			return
		}
		ack, err := transferWait(ctx, transferForChannels.writeCh, fileTransferStepTimeout)
		if err != nil {
			state := "failed"
			if errors.Is(err, errFileTransferCancelled) {
				state = "cancelled"
			}
			s.finishFileTransfer(transferID, state, err, "")
			return
		}
		if ack.State != "ok" {
			s.finishFileTransfer(transferID, "failed", fmt.Errorf("destino: %s", ack.Error), "")
			return
		}
		if ack.Offset != offset || ack.Final != chunk.EndOfFile {
			s.finishFileTransfer(transferID, "failed", fmt.Errorf("destino confirmou offset/final inesperado: offset %d, final %t", ack.Offset, ack.Final), "")
			return
		}
		offset += uint64(len(chunk.Data))
		s.remoteOps.mutateFileTransfer(transferID, func(transfer *fileTransfer) {
			transfer.transferredBytes = offset
		})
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
	source, status, code, message := s.getValidatedFileDevice(r.Context(), body.SourceDeviceID)
	if code != "" {
		writeError(w, status, code, "origem: "+message)
		return
	}
	target, status, code, message := s.getValidatedFileDevice(r.Context(), body.TargetDeviceID)
	if code != "" {
		writeError(w, status, code, "destino: "+message)
		return
	}
	transferID, err := auth.NewID("xfer")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	transferCtx, cancel := context.WithCancelCause(context.Background())
	now := time.Now()
	transfer := &fileTransfer{
		id: transferID, sourceDeviceID: source.ID, targetDeviceID: target.ID, sourcePath: body.SourcePath, targetPath: body.TargetPath,
		userID: current.User.ID, ip: requestIP(r), overwrite: body.Overwrite, state: "running", stage: "starting",
		createdAt: now, startedAt: now, readCh: make(chan *agentv1.FileReadChunk, 1), writeCh: make(chan *agentv1.FileWriteAck, 1), cancel: cancel,
	}
	if err := s.remoteOps.registerFileTransfer(transfer); err != nil {
		cancel(errors.New("transferência não registrada"))
		writeError(w, http.StatusTooManyRequests, "too_many_transfers", err.Error())
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.file_transfer_requested", "device", source.ID, map[string]any{
		"transfer_id": transferID, "source_device_id": source.ID, "target_device_id": target.ID,
		"source_path": body.SourcePath, "target_path": body.TargetPath, "overwrite": body.Overwrite,
	}, requestIP(r))
	go s.runFileTransfer(transferCtx, transferID)
	snapshot, _ := s.remoteOps.getFileTransferSnapshot(transferID)
	writeJSON(w, http.StatusAccepted, map[string]any{"transfer": snapshot})
}

func (s *Server) handleListFileTransfers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"transfers": s.remoteOps.listFileTransferSnapshots()})
}

func (s *Server) handleGetFileTransfer(w http.ResponseWriter, r *http.Request) {
	transferID := chi.URLParam(r, "id")
	snapshot, ok := s.remoteOps.getFileTransferSnapshot(transferID)
	if !ok {
		writeError(w, http.StatusNotFound, "transfer_not_found", "transferência não encontrada ou expirada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transfer": snapshot})
}

func (s *Server) handleCancelFileTransfer(w http.ResponseWriter, r *http.Request) {
	transferID := chi.URLParam(r, "id")
	if !s.remoteOps.cancelFileTransfer(transferID, errFileTransferCancelled) {
		writeError(w, http.StatusConflict, "transfer_not_running", "transferência não está em execução")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "cancelling"})
}

func (s *Server) failFileOperationsForDevice(deviceID, message string) {
	s.remoteOps.failFileRequestsForDevice(deviceID, message)
	s.remoteOps.cancelFileTransfersForDevice(deviceID, errors.New(message))
}
