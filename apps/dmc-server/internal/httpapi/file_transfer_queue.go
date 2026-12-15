package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/protocol/resumehash"
)

func fileTransferSnapshotFromRow(row storegen.FileTransfer) fileTransferSnapshot {
	snapshot := fileTransferSnapshot{
		ID: row.ID, SourceDeviceID: row.SourceDeviceID, TargetDeviceID: row.TargetDeviceID,
		SourcePath: row.SourcePath, TargetPath: row.TargetPath, Overwrite: row.OverwriteExisting != 0,
		CollisionStrategy: fileCollisionStrategyOrLegacy(row.CollisionStrategy, row.OverwriteExisting != 0), State: row.State, Stage: row.Stage, Error: row.ErrorMessage.String, SizeBytes: uint64(row.SizeBytes),
		TransferredBytes: uint64(row.TransferredBytes), SHA256: row.Sha256.String, CopyJobID: row.CopyJobID.String, CreatedAt: row.CreatedAt,
	}
	if row.StartedAt.Valid {
		snapshot.StartedAt = row.StartedAt.Int64
	}
	if row.CompletedAt.Valid {
		snapshot.CompletedAt = row.CompletedAt.Int64
	}
	return snapshot
}

func fileTransferTime(value sql.NullInt64) time.Time {
	if !value.Valid {
		return time.Time{}
	}
	return time.UnixMilli(value.Int64)
}

func fileTransferFromRow(row storegen.FileTransfer) *fileTransfer {
	return &fileTransfer{
		id: row.ID, sourceDeviceID: row.SourceDeviceID, targetDeviceID: row.TargetDeviceID,
		sourcePath: row.SourcePath, targetPath: row.TargetPath, userID: row.CreatedBy.String, ip: row.CreatedIp.String,
		overwrite: row.OverwriteExisting != 0, collisionStrategy: fileCollisionStrategyOrLegacy(row.CollisionStrategy, row.OverwriteExisting != 0),
		state: row.State, stage: row.Stage, errorMessage: row.ErrorMessage.String,
		sizeBytes: uint64(row.SizeBytes), transferredBytes: uint64(row.TransferredBytes), sha256: row.Sha256.String, resumeSHA256: row.ResumeSha256.String,
		createdAt: time.UnixMilli(row.CreatedAt), startedAt: fileTransferTime(row.StartedAt), completedAt: fileTransferTime(row.CompletedAt),
		copyJobID: row.CopyJobID.String,
	}
}

func (ops *remoteOperations) removeFileTransfer(transferID string) (*fileTransfer, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	transfer := ops.fileTransfers[transferID]
	if transfer == nil {
		return nil, false
	}
	delete(ops.fileTransfers, transferID)
	copyTransfer := *transfer
	return &copyTransfer, true
}

func (s *Server) persistFileTransfer(ctx context.Context, transfer *fileTransfer) {
	err := s.queries.UpdateFileTransferProgress(ctx, storegen.UpdateFileTransferProgressParams{
		ID: transfer.id, TargetPath: transfer.targetPath, State: transfer.state, Stage: transfer.stage, ErrorMessage: nullString(transfer.errorMessage),
		SizeBytes: int64(transfer.sizeBytes), TransferredBytes: int64(transfer.transferredBytes), Sha256: nullString(transfer.sha256), ResumeSha256: nullString(transfer.resumeSHA256),
		StartedAt:   nullInt64(transfer.startedAt.UnixMilli(), !transfer.startedAt.IsZero()),
		CompletedAt: nullInt64(transfer.completedAt.UnixMilli(), !transfer.completedAt.IsZero()),
		UpdatedAt:   time.Now().UnixMilli(),
	})
	if err != nil {
		s.logger.Error("persistir transferência de arquivos", "transfer_id", transfer.id, "error", err)
	}
}

func (s *Server) mutateAndPersistFileTransfer(transferID string, mutate func(*fileTransfer)) bool {
	s.remoteOps.mu.Lock()
	transfer := s.remoteOps.fileTransfers[transferID]
	if transfer == nil {
		s.remoteOps.mu.Unlock()
		return false
	}
	before := *transfer
	mutate(transfer)
	now := time.Now()
	shouldPersist := transfer.state != before.state ||
		transfer.targetPath != before.targetPath ||
		transfer.errorMessage != before.errorMessage ||
		transfer.sha256 != before.sha256 ||
		transfer.sizeBytes != before.sizeBytes ||
		!transfer.completedAt.Equal(before.completedAt) ||
		(before.stage == "starting" && transfer.stage != before.stage)
	if (transfer.transferredBytes != before.transferredBytes || transfer.resumeSHA256 != before.resumeSHA256) &&
		(transfer.transferredBytes-transfer.lastPersistBytes >= 1024*1024 || now.Sub(transfer.lastPersistAt) >= time.Second) {
		shouldPersist = true
	}
	if shouldPersist {
		transfer.lastPersistAt = now
		transfer.lastPersistBytes = transfer.transferredBytes
	}
	copyTransfer := *transfer
	s.remoteOps.mu.Unlock()
	if shouldPersist {
		s.persistFileTransfer(context.Background(), &copyTransfer)
	}
	return true
}

func (s *Server) resetActiveFileTransferProgress(transferID string) bool {
	s.remoteOps.mu.Lock()
	transfer := s.remoteOps.fileTransfers[transferID]
	if transfer == nil {
		s.remoteOps.mu.Unlock()
		return false
	}
	transfer.stage = "starting"
	transfer.errorMessage = ""
	transfer.sizeBytes = 0
	transfer.transferredBytes = 0
	transfer.sha256 = ""
	transfer.resumeSHA256 = ""
	transfer.lastPersistBytes = 0
	transfer.lastPersistAt = time.Time{}
	copyTransfer := *transfer
	s.remoteOps.mu.Unlock()
	s.persistFileTransfer(context.Background(), &copyTransfer)
	return true
}

func validateFileTransferDevice(device storegen.Device) (string, string) {
	if device.Status == "pending" {
		return "device_pending", "dispositivos pendentes não podem receber transferências de arquivos"
	}
	if device.Status == "disabled" {
		return "device_disabled", "dispositivo desativado não pode receber transferências de arquivos"
	}
	osType := ""
	if device.OsType.Valid {
		osType = device.OsType.String
	}
	if !device.OsType.Valid || !remoteOperationsPlatformSupported(osType) {
		return "unsupported_platform", "transferências de arquivos estão disponíveis apenas para agentes Windows e Linux"
	}
	if !device.AgentVersion.Valid || !agentSupportsFileOperations(device.AgentVersion.String) {
		return "files_unsupported", "este agente não suporta operações de arquivos; atualize o agente para a versão 0.1.39 ou superior"
	}
	return "", ""
}

func (s *Server) getValidatedFileTransferDevice(ctx context.Context, deviceID string) (storegen.Device, int, string, string) {
	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return device, 404, "device_not_found", "dispositivo não encontrado"
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para transferência de arquivos", "device_id", deviceID, "error", err)
		return device, 500, "internal_error", "erro interno"
	}
	code, message := validateFileTransferDevice(device)
	if code != "" {
		status := 409
		if code == "device_pending" || code == "device_disabled" {
			status = 403
		}
		return device, status, code, message
	}
	return device, 0, "", ""
}

func (s *Server) sendTerminalFileTransferCleanup(targetDeviceID, transferID, targetPath, reason string) {
	_ = s.agents.send(targetDeviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileTransferAbort{
		FileTransferAbort: &agentv1.FileTransferAbort{TransferId: transferID, Reason: reason, Path: targetPath},
	}})
}

func (s *Server) cleanupTerminalFileTransfersForDevice(deviceID string) {
	rows, err := s.queries.ListTerminalFileTransfersForTargetCleanup(context.Background(), deviceID)
	if err != nil {
		s.logger.Error("listar transferências terminais para limpeza de temporários", "device_id", deviceID, "error", err)
		return
	}
	for _, row := range rows {
		s.sendTerminalFileTransferCleanup(row.TargetDeviceID, row.ID, row.TargetPath, "limpeza de temporário de transferência finalizada")
	}
}

func (s *Server) markQueuedFileTransferFailed(row storegen.FileTransfer, message string) {
	now := time.Now().UnixMilli()
	if err := s.queries.UpdateFileTransferProgress(context.Background(), storegen.UpdateFileTransferProgressParams{
		ID: row.ID, TargetPath: row.TargetPath, State: "failed", Stage: "finished", ErrorMessage: nullString(message),
		SizeBytes: row.SizeBytes, TransferredBytes: row.TransferredBytes, Sha256: row.Sha256, ResumeSha256: row.ResumeSha256,
		StartedAt: row.StartedAt, CompletedAt: nullInt64(now, true), UpdatedAt: now,
	}); err != nil {
		s.logger.Error("marcar transferência como falha", "transfer_id", row.ID, "error", err)
		return
	}
	if row.TransferredBytes > 0 {
		s.sendTerminalFileTransferCleanup(row.TargetDeviceID, row.ID, row.TargetPath, "transferência falhou antes da retomada; temporário descartado")
	}
	s.audit(context.Background(), row.CreatedBy, "device.file_transfer_finished", "device", row.SourceDeviceID, map[string]any{
		"transfer_id": row.ID, "copy_job_id": row.CopyJobID.String, "state": "failed", "stage": "finished", "error": message,
		"source_device_id": row.SourceDeviceID, "target_device_id": row.TargetDeviceID,
		"source_path": row.SourcePath, "target_path": row.TargetPath,
	}, row.CreatedIp.String)
}

func (s *Server) startQueuedFileTransfer(row storegen.FileTransfer) bool {
	if !s.remoteOps.fileTransferCapacityAvailable(row.SourceDeviceID, row.TargetDeviceID) {
		return false
	}
	source, err := s.queries.GetDeviceByID(context.Background(), row.SourceDeviceID)
	if err != nil {
		s.markQueuedFileTransferFailed(row, "dispositivo de origem não encontrado")
		return false
	}
	target, err := s.queries.GetDeviceByID(context.Background(), row.TargetDeviceID)
	if err != nil {
		s.markQueuedFileTransferFailed(row, "dispositivo de destino não encontrado")
		return false
	}
	if code, message := validateFileTransferDevice(source); code != "" {
		s.markQueuedFileTransferFailed(row, "origem: "+message)
		return false
	}
	if code, message := validateFileTransferDevice(target); code != "" {
		s.markQueuedFileTransferFailed(row, "destino: "+message)
		return false
	}
	if _, _, message := s.validateDeviceFileAccessForUserID(context.Background(), row.CreatedBy, source, row.SourcePath, "read"); message != "" {
		s.markQueuedFileTransferFailed(row, "origem: "+message)
		return false
	}
	if _, _, message := s.validateDeviceFileAccessForUserID(context.Background(), row.CreatedBy, target, row.TargetPath, "write"); message != "" {
		s.markQueuedFileTransferFailed(row, "destino: "+message)
		return false
	}
	transferCollisionStrategy := fileCollisionStrategyOrLegacy(row.CollisionStrategy, row.OverwriteExisting != 0)
	if _, _, message := validateFileCollisionStrategyForTarget(target, transferCollisionStrategy); message != "" {
		s.markQueuedFileTransferFailed(row, message)
		return false
	}
	if source.Status != "online" || target.Status != "online" || !s.agents.connected(source.ID) || !s.agents.connected(target.ID) {
		return false
	}

	transfer := fileTransferFromRow(row)
	if source.OsType.Valid {
		transfer.sourceOS = source.OsType.String
	}
	if target.OsType.Valid {
		transfer.targetOS = target.OsType.String
	}
	transfer.state = "running"
	transfer.stage = "starting"
	transfer.startedAt = time.Now()
	transfer.completedAt = time.Time{}
	transfer.readCh = make(chan *agentv1.FileReadChunk, 1)
	transfer.writeCh = make(chan *agentv1.FileWriteAck, 1)
	transfer.resumable = source.AgentVersion.Valid && target.AgentVersion.Valid && agentSupportsResumableFileTransfer(source.AgentVersion.String) && agentSupportsResumableFileTransfer(target.AgentVersion.String)
	canResume := transfer.resumable && row.TransferredBytes > 0 && row.SizeBytes >= row.TransferredBytes && resumehash.ValidHex(row.ResumeSha256.String)
	if !canResume {
		transfer.sizeBytes = 0
		transfer.transferredBytes = 0
		transfer.sha256 = ""
		transfer.resumeSHA256 = ""
		if row.TransferredBytes > 0 {
			s.sendTerminalFileTransferCleanup(target.ID, row.ID, row.TargetPath, "progresso de retomada indisponível; temporário descartado")
		}
	}
	if transfer.resumable {
		transfer.attemptID = transfer.id
	} else {
		transfer.attemptID = transfer.id + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	transferCtx, cancel := context.WithCancelCause(context.Background())
	transfer.cancel = cancel
	if err := s.remoteOps.registerFileTransfer(transfer); err != nil {
		cancel(errors.New("transferência não iniciada"))
		return false
	}
	s.persistFileTransfer(context.Background(), transfer)
	go s.runFileTransfer(transferCtx, transfer.id)
	return true
}

func (s *Server) processFileTransferQueue(ctx context.Context) {
	s.fileTransferQueueMu.Lock()
	defer s.fileTransferQueueMu.Unlock()
	rows, err := s.queries.ListQueuedFileTransfers(ctx)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			s.logger.Error("listar fila de transferências", "error", err)
		}
		return
	}
	for _, row := range rows {
		if ctx.Err() != nil {
			return
		}
		s.startQueuedFileTransfer(row)
	}
}

func (s *Server) triggerFileTransferQueue() {
	go s.processFileTransferQueue(context.Background())
}

func (s *Server) FileTransferQueueLoop(ctx context.Context) {
	s.processFileTransferQueue(ctx)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.processFileTransferQueue(ctx)
		}
	}
}

func (s *Server) ReconcileInterruptedFileTransfers(ctx context.Context) {
	rows, err := s.queries.ListInterruptedFileTransfers(ctx)
	if err != nil {
		s.logger.Error("listar transferências interrompidas", "error", err)
		return
	}
	for _, row := range rows {
		now := time.Now().UnixMilli()
		if row.CancelRequested != 0 {
			cancelled, err := s.queries.CancelFileTransferRequest(ctx, storegen.CancelFileTransferRequestParams{
				ID: row.ID, ErrorMessage: nullString(errFileTransferCancelled.Error()), CompletedAt: nullInt64(now, true), UpdatedAt: now,
			})
			if err != nil {
				s.logger.Error("concluir transferência cancelada durante reinício", "transfer_id", row.ID, "error", err)
				continue
			}
			if cancelled > 0 {
				s.audit(context.Background(), row.CreatedBy, "device.file_transfer_finished", "device", row.SourceDeviceID, map[string]any{
					"transfer_id": row.ID, "copy_job_id": row.CopyJobID.String, "state": "cancelled", "stage": "finished", "error": errFileTransferCancelled.Error(),
					"source_device_id": row.SourceDeviceID, "target_device_id": row.TargetDeviceID,
					"source_path": row.SourcePath, "target_path": row.TargetPath,
				}, row.CreatedIp.String)
			}
			continue
		}
		requeued, err := s.queries.RequeueRunningFileTransfer(ctx, storegen.RequeueRunningFileTransferParams{ID: row.ID, UpdatedAt: now})
		if err != nil {
			s.logger.Error("recolocar transferência interrompida na fila", "transfer_id", row.ID, "error", err)
			continue
		}
		if requeued > 0 {
			s.audit(context.Background(), row.CreatedBy, "device.file_transfer_requeued", "device", row.SourceDeviceID, map[string]any{
				"transfer_id": row.ID, "copy_job_id": row.CopyJobID.String, "cause": "servidor reiniciado durante a transferência", "source_device_id": row.SourceDeviceID,
				"target_device_id": row.TargetDeviceID, "source_path": row.SourcePath, "target_path": row.TargetPath,
			}, row.CreatedIp.String)
		}
	}
}

func (s *Server) requeueFileTransfer(transferID string, cause error) {
	transfer, ok := s.remoteOps.removeFileTransfer(transferID)
	if !ok || transfer.state != "running" {
		return
	}
	if !transfer.resumable || transfer.transferredBytes == 0 || !resumehash.ValidHex(transfer.resumeSHA256) {
		transfer.sizeBytes = 0
		transfer.transferredBytes = 0
		transfer.sha256 = ""
		transfer.resumeSHA256 = ""
	}
	s.sendFileTransferAbort(transfer, cause.Error(), transfer.resumable)
	s.persistFileTransfer(context.Background(), transfer)
	now := time.Now().UnixMilli()
	requeued, err := s.queries.RequeueRunningFileTransfer(context.Background(), storegen.RequeueRunningFileTransferParams{
		ID: transferID, UpdatedAt: now,
	})
	if err != nil {
		s.logger.Error("recolocar transferência na fila", "transfer_id", transferID, "error", err)
		return
	}
	if requeued == 0 {
		row, err := s.queries.GetFileTransferByID(context.Background(), transferID)
		if err != nil || row.State != "running" || row.CancelRequested == 0 {
			return
		}
		cancelled, err := s.queries.CancelFileTransferRequest(context.Background(), storegen.CancelFileTransferRequestParams{
			ID: transferID, ErrorMessage: nullString(errFileTransferCancelled.Error()), CompletedAt: nullInt64(now, true), UpdatedAt: now,
		})
		if err != nil {
			s.logger.Error("concluir cancelamento de transferência interrompida", "transfer_id", transferID, "error", err)
			return
		}
		if cancelled > 0 {
			s.audit(context.Background(), row.CreatedBy, "device.file_transfer_finished", "device", row.SourceDeviceID, map[string]any{
				"transfer_id": row.ID, "copy_job_id": row.CopyJobID.String, "state": "cancelled", "stage": "finished", "error": errFileTransferCancelled.Error(),
				"source_device_id": row.SourceDeviceID, "target_device_id": row.TargetDeviceID,
				"source_path": row.SourcePath, "target_path": row.TargetPath,
			}, row.CreatedIp.String)
		}
		return
	}
	s.audit(context.Background(), sql.NullString{String: transfer.userID, Valid: transfer.userID != ""}, "device.file_transfer_requeued", "device", transfer.sourceDeviceID, map[string]any{
		"transfer_id": transfer.id, "copy_job_id": transfer.copyJobID, "cause": cause.Error(), "source_device_id": transfer.sourceDeviceID,
		"target_device_id": transfer.targetDeviceID, "source_path": transfer.sourcePath, "target_path": transfer.targetPath,
		"transferred_bytes": transfer.transferredBytes, "resumable": transfer.resumable,
	}, transfer.ip)
	if transfer.copyJobID != "" {
		s.triggerFileCopyJobs()
	}
}

func (s *Server) cancelQueuedFileTransfer(row storegen.FileTransfer) bool {
	s.fileTransferQueueMu.Lock()
	defer s.fileTransferQueueMu.Unlock()
	current, err := s.queries.GetFileTransferByID(context.Background(), row.ID)
	if err != nil || current.State != "queued" {
		return false
	}
	now := time.Now().UnixMilli()
	if err := s.queries.UpdateFileTransferProgress(context.Background(), storegen.UpdateFileTransferProgressParams{
		ID: current.ID, TargetPath: current.TargetPath, State: "cancelled", Stage: "finished", ErrorMessage: nullString(errFileTransferCancelled.Error()),
		SizeBytes: current.SizeBytes, TransferredBytes: current.TransferredBytes, Sha256: current.Sha256, ResumeSha256: current.ResumeSha256,
		StartedAt: current.StartedAt, CompletedAt: nullInt64(now, true), UpdatedAt: now,
	}); err != nil {
		s.logger.Error("cancelar transferência enfileirada", "transfer_id", current.ID, "error", err)
		return false
	}
	s.audit(context.Background(), current.CreatedBy, "device.file_transfer_finished", "device", current.SourceDeviceID, map[string]any{
		"transfer_id": current.ID, "copy_job_id": current.CopyJobID.String, "state": "cancelled", "stage": "finished", "error": errFileTransferCancelled.Error(),
		"source_device_id": current.SourceDeviceID, "target_device_id": current.TargetDeviceID,
		"source_path": current.SourcePath, "target_path": current.TargetPath,
	}, current.CreatedIp.String)
	if current.TransferredBytes > 0 {
		s.sendTerminalFileTransferCleanup(current.TargetDeviceID, current.ID, current.TargetPath, "transferência cancelada; temporário descartado")
	}
	if current.CopyJobID.Valid {
		s.triggerFileCopyJobs()
	}
	return true
}
