package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	pathpkg "path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	storegen "github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const (
	fileCopyJobHistoryDefaultLimit = 100
	fileCopyJobHistoryMaxLimit     = 500
	fileCopyJobMaxDepth            = 32
	fileCopyJobDirectoriesPerSweep = 4
)

type fileCopyJobSnapshot struct {
	ID                       string `json:"id"`
	SourceDeviceID           string `json:"source_device_id"`
	TargetDeviceID           string `json:"target_device_id"`
	SourcePath               string `json:"source_path"`
	TargetPath               string `json:"target_path"`
	Overwrite                bool   `json:"overwrite"`
	CollisionStrategy        string `json:"collision_strategy"`
	IncompatibleNameStrategy string `json:"incompatible_name_strategy"`
	State                    string `json:"state"`
	Stage                    string `json:"stage"`
	Error                    string `json:"error,omitempty"`
	TotalDirectories         int64  `json:"total_directories"`
	CompletedDirectories     int64  `json:"completed_directories"`
	FailedDirectories        int64  `json:"failed_directories"`
	TotalFiles               int64  `json:"total_files"`
	CompletedFiles           int64  `json:"completed_files"`
	FailedFiles              int64  `json:"failed_files"`
	CancelledFiles           int64  `json:"cancelled_files"`
	ActiveFiles              int64  `json:"active_files"`
	SkippedEntries           int64  `json:"skipped_entries"`
	TotalBytes               int64  `json:"total_bytes"`
	TransferredBytes         int64  `json:"transferred_bytes"`
	CreatedAt                int64  `json:"created_at"`
	StartedAt                int64  `json:"started_at"`
	CompletedAt              int64  `json:"completed_at,omitempty"`
}

func fileCopyInt64(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	case float64:
		return int64(typed)
	case nil:
		return 0
	default:
		return 0
	}
}

func fileCopyJobStateActive(state string) bool {
	return state == "queued" || state == "running"
}

func fileCopyPathSeparator(osType string) string {
	if strings.EqualFold(osType, "linux") {
		return "/"
	}
	return `\`
}

func joinFileCopyPath(directory, name, osType string) string {
	trimmed := strings.TrimSpace(directory)
	if !strings.EqualFold(osType, "linux") {
		trimmed = strings.ReplaceAll(trimmed, "/", `\`)
	}
	if trimmed == "" {
		return name
	}
	if strings.HasSuffix(trimmed, "/") || strings.HasSuffix(trimmed, `\`) {
		return trimmed + name
	}
	return trimmed + fileCopyPathSeparator(osType) + name
}

func normalizeFileCopyPath(path, osType string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(path), `\`, "/")
	windows := !strings.EqualFold(osType, "linux")
	if windows {
		normalized = strings.ToLower(normalized)
	}
	normalized = pathpkg.Clean(normalized)
	if windows {
		normalized = strings.ReplaceAll(normalized, "/", `\`)
	}
	return normalized
}

func sameOrDescendantFileCopyPath(path, ancestor, osType string) bool {
	normalizedPath := normalizeFileCopyPath(path, osType)
	normalizedAncestor := normalizeFileCopyPath(ancestor, osType)
	if normalizedPath == normalizedAncestor {
		return true
	}
	separator := fileCopyPathSeparator(osType)
	prefix := normalizedAncestor
	if !strings.HasSuffix(prefix, separator) {
		prefix += separator
	}
	return strings.HasPrefix(normalizedPath, prefix)
}

func fileCopyEntryNameCompatibleForTarget(name, targetOS string) bool {
	if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
		return false
	}
	if strings.EqualFold(targetOS, "linux") {
		return true
	}
	if strings.Contains(name, `\`) || strings.ContainsAny(name, `<>:"|?*`) || strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return false
	}
	for _, r := range name {
		if r < 32 {
			return false
		}
	}
	base := strings.ToUpper(strings.TrimSuffix(name, "."))
	if dot := strings.Index(base, "."); dot >= 0 {
		base = base[:dot]
	}
	switch base {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return false
	}
	return true
}

func fileCopyIncompatibleNameStrategyOrDefault(strategy string) string {
	if strings.EqualFold(strings.TrimSpace(strategy), "rename") {
		return "rename"
	}
	return "skip"
}

func validFileCopyIncompatibleNameStrategy(strategy string) bool {
	return strategy == "" || strategy == "skip" || strategy == "rename"
}

func sanitizeFileCopyEntryNameForTarget(name, targetOS string) string {
	if strings.EqualFold(targetOS, "linux") {
		return name
	}
	var builder strings.Builder
	for _, r := range name {
		if r < 32 || strings.ContainsRune(`\<>:"|?*`, r) {
			builder.WriteRune('_')
			continue
		}
		builder.WriteRune(r)
	}
	sanitized := builder.String()
	for strings.HasSuffix(sanitized, " ") || strings.HasSuffix(sanitized, ".") {
		sanitized = sanitized[:len(sanitized)-1] + "_"
	}
	if sanitized == "" || sanitized == "." || sanitized == ".." {
		sanitized = "_"
	}
	base := strings.ToUpper(strings.TrimSuffix(sanitized, "."))
	if dot := strings.Index(base, "."); dot >= 0 {
		base = base[:dot]
	}
	switch base {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		sanitized = "_" + sanitized
	}
	return sanitized
}

func fileCopyEntryNameKey(name, targetOS string) string {
	if strings.EqualFold(targetOS, "linux") {
		return name
	}
	return strings.ToLower(name)
}

func fileCopyEntryNameWithIndex(name string, index int) string {
	if index == 0 {
		return name
	}
	extension := pathpkg.Ext(name)
	stem := strings.TrimSuffix(name, extension)
	if stem == "" {
		stem = name
		extension = ""
	}
	return fmt.Sprintf("%s (%d)%s", stem, index, extension)
}

func fileCopyJobSnapshotWithStats(row storegen.FileCopyJob, stats storegen.GetFileCopyJobStatsRow) fileCopyJobSnapshot {
	snapshot := fileCopyJobSnapshot{
		ID: row.ID, SourceDeviceID: row.SourceDeviceID, TargetDeviceID: row.TargetDeviceID,
		SourcePath: row.SourcePath, TargetPath: row.TargetPath, Overwrite: row.OverwriteExisting != 0,
		CollisionStrategy:        fileCollisionStrategyOrLegacy(row.CollisionStrategy, row.OverwriteExisting != 0),
		IncompatibleNameStrategy: fileCopyIncompatibleNameStrategyOrDefault(row.IncompatibleNameStrategy),
		State:                    row.State, Stage: row.Stage, Error: row.ErrorMessage.String,
		TotalDirectories: stats.TotalDirectories, CompletedDirectories: stats.CompletedDirectories, FailedDirectories: stats.FailedDirectories,
		TotalFiles: stats.TotalFiles, CompletedFiles: stats.CompletedFiles, FailedFiles: stats.FailedFiles,
		CancelledFiles: stats.CancelledFiles, ActiveFiles: stats.ActiveFiles, SkippedEntries: stats.SkippedEntries,
		TotalBytes: fileCopyInt64(stats.TotalBytes), TransferredBytes: fileCopyInt64(stats.TransferredBytes),
		CreatedAt: row.CreatedAt,
	}
	if row.StartedAt.Valid {
		snapshot.StartedAt = row.StartedAt.Int64
	}
	if row.CompletedAt.Valid {
		snapshot.CompletedAt = row.CompletedAt.Int64
	}
	return snapshot
}

func (s *Server) fileCopyJobSnapshot(ctx context.Context, row storegen.FileCopyJob) fileCopyJobSnapshot {
	stats, err := s.queries.GetFileCopyJobStats(ctx, row.ID)
	if err != nil {
		s.logger.Error("calcular estatísticas de cópia recursiva", "job_id", row.ID, "error", err)
		stats = storegen.GetFileCopyJobStatsRow{}
	}
	return fileCopyJobSnapshotWithStats(row, stats)
}

func fileCopyJobCreateTransferParams(transferID string, job storegen.FileCopyJob, sourcePath, targetPath string, now int64) storegen.CreateFileTransferParams {
	return storegen.CreateFileTransferParams{
		ID: transferID, SourceDeviceID: job.SourceDeviceID, TargetDeviceID: job.TargetDeviceID,
		SourcePath: sourcePath, TargetPath: targetPath, OverwriteExisting: job.OverwriteExisting,
		CollisionStrategy: fileCollisionStrategyOrLegacy(job.CollisionStrategy, job.OverwriteExisting != 0), State: "queued", Stage: "queued", CreatedBy: job.CreatedBy, CreatedIp: job.CreatedIp,
		CreatedAt: now, UpdatedAt: now, CopyJobID: nullString(job.ID),
	}
}

func (s *Server) updateFileCopyJobState(ctx context.Context, row storegen.FileCopyJob, state, stage, errorMessage string, startedAt, completedAt sql.NullInt64) {
	if err := s.queries.UpdateFileCopyJob(ctx, storegen.UpdateFileCopyJobParams{
		ID: row.ID, State: state, Stage: stage, ErrorMessage: nullString(errorMessage),
		StartedAt: startedAt, CompletedAt: completedAt, UpdatedAt: time.Now().UnixMilli(),
	}); err != nil {
		s.logger.Error("atualizar trabalho de cópia recursiva", "job_id", row.ID, "error", err)
	}
}

func (s *Server) ensureFileCopyJobRunning(ctx context.Context, row storegen.FileCopyJob) storegen.FileCopyJob {
	if row.State != "queued" {
		return row
	}
	now := time.Now().UnixMilli()
	startedAt := nullInt64(now, true)
	s.updateFileCopyJobState(ctx, row, "running", "expanding", "", startedAt, sql.NullInt64{})
	row.State = "running"
	row.Stage = "expanding"
	row.StartedAt = startedAt
	return row
}

func (s *Server) finishFileCopyItem(ctx context.Context, item storegen.FileCopyItem, state, message string) {
	now := time.Now().UnixMilli()
	completedAt := sql.NullInt64{}
	if state == "completed" || state == "failed" || state == "cancelled" || state == "skipped" {
		completedAt = nullInt64(now, true)
	}
	if err := s.queries.UpdateFileCopyItem(ctx, storegen.UpdateFileCopyItemParams{
		ID: item.ID, State: state, TransferID: item.TransferID, ErrorMessage: nullString(message),
		StartedAt: item.StartedAt, CompletedAt: completedAt, UpdatedAt: now,
	}); err != nil {
		s.logger.Error("atualizar item de cópia recursiva", "item_id", item.ID, "job_id", item.JobID, "error", err)
	}
}

func transientFileCopyRemoteError(message string) bool {
	normalized := strings.ToLower(message)
	return strings.Contains(normalized, "agente desconectado") ||
		strings.Contains(normalized, "dentro do tempo limite") ||
		strings.Contains(normalized, "não foi possível entregar") ||
		strings.Contains(normalized, "context canceled")
}

func (s *Server) requeueFileCopyItem(ctx context.Context, item storegen.FileCopyItem, message string) {
	if err := s.queries.UpdateFileCopyItem(ctx, storegen.UpdateFileCopyItemParams{
		ID: item.ID, State: "pending", TransferID: item.TransferID, ErrorMessage: nullString(message),
		StartedAt: sql.NullInt64{}, CompletedAt: sql.NullInt64{}, UpdatedAt: time.Now().UnixMilli(),
	}); err != nil {
		s.logger.Error("recolocar expansão de cópia recursiva na fila", "item_id", item.ID, "job_id", item.JobID, "error", err)
	}
}

func (s *Server) failFileCopyJob(ctx context.Context, row storegen.FileCopyJob, message string) {
	now := time.Now().UnixMilli()
	startedAt := row.StartedAt
	if !startedAt.Valid {
		startedAt = nullInt64(now, true)
	}
	s.updateFileCopyJobState(context.Background(), row, "failed", "finished", message, startedAt, nullInt64(now, true))
	s.audit(context.Background(), row.CreatedBy, "device.file_copy_finished", "device", row.SourceDeviceID, map[string]any{
		"copy_job_id": row.ID, "state": "failed", "error": message, "source_device_id": row.SourceDeviceID,
		"target_device_id": row.TargetDeviceID, "source_path": row.SourcePath, "target_path": row.TargetPath,
	}, row.CreatedIp.String)
}

func (s *Server) fileCopyJobDevices(ctx context.Context, row storegen.FileCopyJob) (storegen.Device, storegen.Device, string) {
	source, err := s.queries.GetDeviceByID(ctx, row.SourceDeviceID)
	if err != nil {
		return source, storegen.Device{}, "dispositivo de origem não encontrado"
	}
	target, err := s.queries.GetDeviceByID(ctx, row.TargetDeviceID)
	if err != nil {
		return source, target, "dispositivo de destino não encontrado"
	}
	if code, message := validateFileTransferDevice(source); code != "" {
		return source, target, "origem: " + message
	}
	if code, message := validateFileTransferDevice(target); code != "" {
		return source, target, "destino: " + message
	}
	if _, _, message := s.validateDeviceFileAccessForUserID(ctx, row.CreatedBy, source, row.SourcePath, "read"); message != "" {
		return source, target, "origem: " + message
	}
	if _, _, message := s.validateDeviceFileAccessForUserID(ctx, row.CreatedBy, target, row.TargetPath, "write"); message != "" {
		return source, target, "destino: " + message
	}
	return source, target, ""
}

func fileCopyJobDevicesConnected(s *Server, source, target storegen.Device) bool {
	return source.Status == "online" && target.Status == "online" && s.agents.connected(source.ID) && s.agents.connected(target.ID)
}

func (s *Server) expandFileCopyDirectory(ctx context.Context, job storegen.FileCopyJob, item storegen.FileCopyItem, target storegen.Device, entries []*agentv1.FileEntry) ([]storegen.FileTransfer, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	queries := s.queries.WithTx(tx)
	now := time.Now().UnixMilli()
	createdTransfers := make([]storegen.FileTransfer, 0)
	expandUsedTargetNames := map[string]bool{}
	for _, entry := range entries {
		if entry == nil || entry.Name == "" {
			continue
		}
		_, err := queries.GetFileCopyItemByJobSourcePath(ctx, storegen.GetFileCopyItemByJobSourcePathParams{JobID: job.ID, SourcePath: entry.Path})
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		itemID, err := auth.NewID("fci")
		if err != nil {
			return nil, err
		}
		targetName := entry.Name
		nameCompatible := fileCopyEntryNameCompatibleForTarget(targetName, target.OsType.String)
		if !nameCompatible && fileCopyIncompatibleNameStrategyOrDefault(job.IncompatibleNameStrategy) == "rename" {
			targetName = sanitizeFileCopyEntryNameForTarget(targetName, target.OsType.String)
			nameCompatible = fileCopyEntryNameCompatibleForTarget(targetName, target.OsType.String)
		}
		childTargetPath := joinFileCopyPath(item.TargetPath, targetName, target.OsType.String)
		targetPathCollision := false
		if nameCompatible && !strings.EqualFold(target.OsType.String, "linux") {
			targetPathInUse := func(candidatePath string) (bool, error) {
				_, err := queries.GetFileCopyItemByJobTargetPathFold(ctx, storegen.GetFileCopyItemByJobTargetPathFoldParams{
					JobID: job.ID, TargetPath: normalizeFileCopyPath(candidatePath, target.OsType.String),
				})
				if err == nil {
					return true, nil
				}
				if errors.Is(err, sql.ErrNoRows) {
					return false, nil
				}
				return false, err
			}
			_, batchHasName := expandUsedTargetNames[fileCopyEntryNameKey(targetName, target.OsType.String)]
			pathInUse, err := targetPathInUse(childTargetPath)
			if err != nil {
				return nil, err
			}
			if batchHasName || pathInUse {
				if fileCollisionStrategyOrLegacy(job.CollisionStrategy, job.OverwriteExisting != 0) != "rename" {
					targetPathCollision = true
				} else {
					renamed := false
					for index := 1; index < 1000; index++ {
						candidateName := fileCopyEntryNameWithIndex(targetName, index)
						candidatePath := joinFileCopyPath(item.TargetPath, candidateName, target.OsType.String)
						_, batchHasCandidate := expandUsedTargetNames[fileCopyEntryNameKey(candidateName, target.OsType.String)]
						candidateInUse, err := targetPathInUse(candidatePath)
						if err != nil {
							return nil, err
						}
						if !batchHasCandidate && !candidateInUse {
							targetName = candidateName
							childTargetPath = candidatePath
							renamed = true
							break
						}
					}
					if !renamed {
						targetPathCollision = true
					}
				}
			}
			if !targetPathCollision {
				expandUsedTargetNames[fileCopyEntryNameKey(targetName, target.OsType.String)] = true
			}
		}
		childDepth := item.Depth + 1
		kind := "file"
		state := "queued"
		transferID := sql.NullString{}
		errorMessage := sql.NullString{}
		completedAt := sql.NullInt64{}
		if !nameCompatible || targetPathCollision {
			if entry.IsSymlink {
				kind = "symlink"
			} else if entry.IsDir {
				kind = "directory"
			}
			state = "skipped"
			if targetPathCollision {
				errorMessage = nullString("nome colide com outra entrada da cópia no sistema de destino; entrada ignorada")
			} else {
				errorMessage = nullString("nome incompatível com o sistema de arquivos de destino; entrada ignorada")
			}
			completedAt = nullInt64(now, true)
		} else if entry.IsSymlink {
			kind = "symlink"
			state = "skipped"
			errorMessage = nullString("link simbólico ignorado pela política de cópia recursiva")
			completedAt = nullInt64(now, true)
		} else if entry.IsDir {
			kind = "directory"
			state = "pending"
			if childDepth > fileCopyJobMaxDepth {
				state = "failed"
				errorMessage = nullString("aninhamento máximo da cópia recursiva excedido")
				completedAt = nullInt64(now, true)
			}
		} else {
			transferIDValue, err := auth.NewID("xfer")
			if err != nil {
				return nil, err
			}
			transfer, err := queries.CreateFileTransfer(ctx, fileCopyJobCreateTransferParams(transferIDValue, job, entry.Path, childTargetPath, now))
			if err != nil {
				return nil, err
			}
			transferID = nullString(transferIDValue)
			createdTransfers = append(createdTransfers, transfer)
		}
		if _, err := queries.CreateFileCopyItem(ctx, storegen.CreateFileCopyItemParams{
			ID: itemID, JobID: job.ID, Kind: kind, SourcePath: entry.Path, TargetPath: childTargetPath,
			Depth: childDepth, SizeBytes: int64(entry.SizeBytes), State: state, TransferID: transferID,
			ErrorMessage: errorMessage, CreatedAt: now, CompletedAt: completedAt, UpdatedAt: now,
		}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return createdTransfers, nil
}

func (s *Server) processFileCopyDirectory(ctx context.Context, job storegen.FileCopyJob, item storegen.FileCopyItem, source, target storegen.Device) {
	userID := job.CreatedBy.String
	ip := job.CreatedIp.String
	listing, err := s.performFileListRequest(ctx, source, item.SourcePath, userID, ip)
	if err != nil {
		if transientFileCopyRemoteError(err.Error()) {
			s.requeueFileCopyItem(context.Background(), item, err.Error())
		} else {
			s.finishFileCopyItem(context.Background(), item, "failed", err.Error())
		}
		return
	}
	s.audit(context.Background(), job.CreatedBy, "device.files_listed", "device", source.ID, map[string]any{
		"path": item.SourcePath, "state": listing.State, "entries": len(listing.Entries), "truncated": listing.Truncated, "copy_job_id": job.ID,
	}, job.CreatedIp.String)
	if listing.State != "ok" {
		if transientFileCopyRemoteError(listing.Error) {
			s.requeueFileCopyItem(context.Background(), item, listing.Error)
		} else {
			s.finishFileCopyItem(context.Background(), item, "failed", listing.Error)
		}
		return
	}
	if listing.Truncated {
		s.finishFileCopyItem(context.Background(), item, "failed", "uma pasta de origem excede o limite de 5000 entradas por listagem")
		return
	}
	mkdirResult, err := s.performFileOperationRequest(ctx, target, fileOperationRequestBody{Operation: "mkdir", Path: item.TargetPath}, userID, ip)
	if err != nil {
		if transientFileCopyRemoteError(err.Error()) {
			s.requeueFileCopyItem(context.Background(), item, err.Error())
		} else {
			s.finishFileCopyItem(context.Background(), item, "failed", err.Error())
		}
		return
	}
	s.audit(context.Background(), job.CreatedBy, "device.file_operation", "device", target.ID, map[string]any{
		"operation": "mkdir", "path": item.TargetPath, "new_path": "", "state": mkdirResult.State, "error": mkdirResult.Error, "copy_job_id": job.ID,
	}, job.CreatedIp.String)
	if mkdirResult.State != "ok" {
		if transientFileCopyRemoteError(mkdirResult.Error) {
			s.requeueFileCopyItem(context.Background(), item, mkdirResult.Error)
		} else {
			s.finishFileCopyItem(context.Background(), item, "failed", mkdirResult.Error)
		}
		return
	}
	currentJob, err := s.queries.GetFileCopyJobByID(context.Background(), job.ID)
	if err == nil && currentJob.CancelRequested != 0 {
		s.finishFileCopyItem(context.Background(), item, "cancelled", errFileTransferCancelled.Error())
		return
	}
	createdTransfers, err := s.expandFileCopyDirectory(context.Background(), job, item, target, listing.Entries)
	if err != nil {
		s.logger.Error("expandir cópia recursiva", "job_id", job.ID, "item_id", item.ID, "error", err)
		s.finishFileCopyItem(context.Background(), item, "failed", "não foi possível persistir a expansão da pasta")
		return
	}
	s.finishFileCopyItem(context.Background(), item, "completed", "")
	for _, transfer := range createdTransfers {
		s.audit(context.Background(), job.CreatedBy, "device.file_transfer_requested", "device", job.SourceDeviceID, map[string]any{
			"transfer_id": transfer.ID, "copy_job_id": job.ID, "source_device_id": job.SourceDeviceID, "target_device_id": job.TargetDeviceID,
			"source_path": transfer.SourcePath, "target_path": transfer.TargetPath, "overwrite": job.OverwriteExisting != 0,
			"collision_strategy": fileCollisionStrategyOrLegacy(job.CollisionStrategy, job.OverwriteExisting != 0), "queued": true,
		}, job.CreatedIp.String)
	}
	if len(createdTransfers) > 0 {
		s.triggerFileTransferQueue()
	}
}

func (s *Server) processOneFileCopyDirectory(ctx context.Context) bool {
	items, err := s.queries.ListPendingFileCopyDirectories(ctx)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			s.logger.Error("listar expansões de cópias recursivas", "error", err)
		}
		return false
	}
	for _, item := range items {
		if ctx.Err() != nil {
			return false
		}
		job, err := s.queries.GetFileCopyJobByID(ctx, item.JobID)
		if err != nil {
			continue
		}
		source, target, validationError := s.fileCopyJobDevices(ctx, job)
		if validationError != "" {
			s.failFileCopyJob(ctx, job, validationError)
			return true
		}
		if !fileCopyJobDevicesConnected(s, source, target) {
			continue
		}
		now := time.Now().UnixMilli()
		claimed, err := s.queries.ClaimFileCopyDirectory(ctx, storegen.ClaimFileCopyDirectoryParams{ID: item.ID, StartedAt: nullInt64(now, true), UpdatedAt: now})
		if err != nil || claimed == 0 {
			continue
		}
		item.State = "processing"
		item.StartedAt = nullInt64(now, true)
		job = s.ensureFileCopyJobRunning(ctx, job)
		s.processFileCopyDirectory(ctx, job, item, source, target)
		return true
	}
	return false
}

func (s *Server) cancelPersistentFileTransfer(row storegen.FileTransfer) {
	if row.State == "queued" {
		s.cancelQueuedFileTransfer(row)
		return
	}
	if row.State != "running" {
		return
	}
	now := time.Now().UnixMilli()
	if _, err := s.queries.MarkFileTransferCancelRequested(context.Background(), storegen.MarkFileTransferCancelRequestedParams{ID: row.ID, UpdatedAt: now}); err != nil {
		s.logger.Error("marcar cancelamento de transferência de cópia recursiva", "transfer_id", row.ID, "error", err)
	}
	_ = s.remoteOps.cancelFileTransfer(row.ID, errFileTransferCancelled)
}

func (s *Server) cancelFileCopyJobExecution(ctx context.Context, row storegen.FileCopyJob) {
	now := time.Now().UnixMilli()
	if err := s.queries.CancelPendingFileCopyDirectories(ctx, storegen.CancelPendingFileCopyDirectoriesParams{
		JobID: row.ID, ErrorMessage: nullString(errFileTransferCancelled.Error()), CompletedAt: nullInt64(now, true), UpdatedAt: now,
	}); err != nil {
		s.logger.Error("cancelar diretórios pendentes de cópia recursiva", "job_id", row.ID, "error", err)
	}
	transfers, err := s.queries.ListActiveFileCopyJobTransfers(ctx, nullString(row.ID))
	if err != nil {
		s.logger.Error("listar transferências ativas de cópia recursiva", "job_id", row.ID, "error", err)
		return
	}
	for _, transfer := range transfers {
		s.cancelPersistentFileTransfer(transfer)
	}
}

func (s *Server) reconcileFileCopyJob(ctx context.Context, row storegen.FileCopyJob) {
	if row.CancelRequested != 0 {
		s.cancelFileCopyJobExecution(ctx, row)
	}
	stats, err := s.queries.GetFileCopyJobStats(ctx, row.ID)
	if err != nil {
		s.logger.Error("calcular progresso de cópia recursiva", "job_id", row.ID, "error", err)
		return
	}
	activeDirectories, err := s.queries.CountActiveFileCopyDirectories(ctx, row.ID)
	if err != nil {
		s.logger.Error("contar diretórios ativos de cópia recursiva", "job_id", row.ID, "error", err)
		return
	}
	now := time.Now().UnixMilli()
	startedAt := row.StartedAt
	if row.State == "running" && !startedAt.Valid {
		startedAt = nullInt64(now, true)
	}
	if row.CancelRequested != 0 {
		if activeDirectories == 0 && stats.ActiveFiles == 0 {
			s.updateFileCopyJobState(ctx, row, "cancelled", "finished", errFileTransferCancelled.Error(), startedAt, nullInt64(now, true))
			s.audit(context.Background(), row.CreatedBy, "device.file_copy_finished", "device", row.SourceDeviceID, map[string]any{
				"copy_job_id": row.ID, "state": "cancelled", "completed_files": stats.CompletedFiles, "failed_files": stats.FailedFiles,
				"cancelled_files": stats.CancelledFiles, "total_files": stats.TotalFiles, "source_device_id": row.SourceDeviceID,
				"target_device_id": row.TargetDeviceID, "source_path": row.SourcePath, "target_path": row.TargetPath,
			}, row.CreatedIp.String)
			return
		}
		if row.Stage != "cancelling" {
			s.updateFileCopyJobState(ctx, row, row.State, "cancelling", "", startedAt, sql.NullInt64{})
		}
		return
	}
	if activeDirectories > 0 {
		stage := "expanding"
		source, target, validationError := s.fileCopyJobDevices(ctx, row)
		if validationError != "" {
			s.failFileCopyJob(ctx, row, validationError)
			return
		}
		if !fileCopyJobDevicesConnected(s, source, target) {
			stage = "waiting_agent"
		}
		if row.State == "queued" || row.Stage != stage {
			if !startedAt.Valid {
				startedAt = nullInt64(now, true)
			}
			s.updateFileCopyJobState(ctx, row, "running", stage, "", startedAt, sql.NullInt64{})
		}
		return
	}
	if stats.ActiveFiles > 0 {
		if row.State == "queued" || row.Stage != "copying" {
			if !startedAt.Valid {
				startedAt = nullInt64(now, true)
			}
			s.updateFileCopyJobState(ctx, row, "running", "copying", "", startedAt, sql.NullInt64{})
		}
		return
	}
	state := "completed"
	errorMessage := ""
	if stats.FailedDirectories > 0 || stats.FailedFiles > 0 {
		state = "failed"
		errorMessage = fmt.Sprintf("cópia recursiva concluída com %d pasta(s) e %d arquivo(s) com falha", stats.FailedDirectories, stats.FailedFiles)
	}
	if !startedAt.Valid {
		startedAt = nullInt64(now, true)
	}
	s.updateFileCopyJobState(ctx, row, state, "finished", errorMessage, startedAt, nullInt64(now, true))
	s.audit(context.Background(), row.CreatedBy, "device.file_copy_finished", "device", row.SourceDeviceID, map[string]any{
		"copy_job_id": row.ID, "state": state, "error": errorMessage, "total_directories": stats.TotalDirectories,
		"completed_directories": stats.CompletedDirectories, "failed_directories": stats.FailedDirectories,
		"total_files": stats.TotalFiles, "completed_files": stats.CompletedFiles, "failed_files": stats.FailedFiles,
		"cancelled_files": stats.CancelledFiles, "skipped_entries": stats.SkippedEntries,
		"total_bytes": fileCopyInt64(stats.TotalBytes), "transferred_bytes": fileCopyInt64(stats.TransferredBytes),
		"source_device_id": row.SourceDeviceID, "target_device_id": row.TargetDeviceID,
		"source_path": row.SourcePath, "target_path": row.TargetPath,
	}, row.CreatedIp.String)
}

func (s *Server) reconcileActiveFileCopyJobs(ctx context.Context) {
	if err := s.queries.SyncFileCopyItemsFromTransfers(ctx, time.Now().UnixMilli()); err != nil && !errors.Is(err, context.Canceled) {
		s.logger.Error("sincronizar itens de cópias recursivas", "error", err)
	}
	jobs, err := s.queries.ListActiveFileCopyJobs(ctx)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			s.logger.Error("listar cópias recursivas ativas", "error", err)
		}
		return
	}
	for _, job := range jobs {
		if ctx.Err() != nil {
			return
		}
		s.reconcileFileCopyJob(ctx, job)
	}
}

func (s *Server) processFileCopyJobs(ctx context.Context) {
	if !s.fileCopyJobMu.TryLock() {
		return
	}
	defer s.fileCopyJobMu.Unlock()
	s.reconcileActiveFileCopyJobs(ctx)
	for range fileCopyJobDirectoriesPerSweep {
		if ctx.Err() != nil {
			return
		}
		if !s.processOneFileCopyDirectory(ctx) {
			break
		}
	}
	s.reconcileActiveFileCopyJobs(ctx)
}

func (s *Server) triggerFileCopyJobs() {
	go s.processFileCopyJobs(context.Background())
}

func (s *Server) FileCopyJobLoop(ctx context.Context) {
	s.processFileCopyJobs(ctx)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.processFileCopyJobs(ctx)
		}
	}
}

func (s *Server) ReconcileInterruptedFileCopyJobs(ctx context.Context) {
	if err := s.queries.ResetProcessingFileCopyDirectories(ctx, time.Now().UnixMilli()); err != nil {
		s.logger.Error("recolocar expansões de cópias recursivas na fila", "error", err)
	}
	s.reconcileActiveFileCopyJobs(ctx)
}

type createFileCopyJobBody struct {
	SourceDeviceID           string `json:"source_device_id"`
	SourcePath               string `json:"source_path"`
	TargetDeviceID           string `json:"target_device_id"`
	TargetPath               string `json:"target_path"`
	Overwrite                bool   `json:"overwrite"`
	CollisionStrategy        string `json:"collision_strategy"`
	IncompatibleNameStrategy string `json:"incompatible_name_strategy"`
}

func (s *Server) handleCreateFileCopyJob(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	var body createFileCopyJobBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.SourcePath = strings.TrimSpace(body.SourcePath)
	body.TargetPath = strings.TrimSpace(body.TargetPath)
	if !validRequestedFilePath(body.SourcePath) || !validRequestedFilePath(body.TargetPath) {
		writeError(w, http.StatusBadRequest, "invalid_path", "informe caminhos válidos de até 4096 bytes")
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
	if source.ID == target.ID && sameOrDescendantFileCopyPath(body.TargetPath, body.SourcePath, source.OsType.String) {
		writeError(w, http.StatusBadRequest, "invalid_copy_target", "não é possível copiar uma pasta para dentro dela mesma")
		return
	}
	collisionStrategy, err := normalizeFileCollisionStrategy(body.CollisionStrategy, body.Overwrite)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_collision_strategy", err.Error())
		return
	}
	incompatibleNameStrategy := strings.ToLower(strings.TrimSpace(body.IncompatibleNameStrategy))
	if !validFileCopyIncompatibleNameStrategy(incompatibleNameStrategy) {
		writeError(w, http.StatusBadRequest, "invalid_incompatible_name_strategy", "estratégia de nomes incompatíveis inválida; use skip ou rename")
		return
	}
	incompatibleNameStrategy = fileCopyIncompatibleNameStrategyOrDefault(incompatibleNameStrategy)
	if status, code, message := validateFileCollisionStrategyForTarget(target, collisionStrategy); code != "" {
		writeError(w, status, code, message)
		return
	}
	if strings.TrimSpace(body.CollisionStrategy) != "" {
		body.Overwrite = collisionStrategy == "overwrite"
	}
	jobID, err := auth.NewID("fcj")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	rootID, err := auth.NewID("fci")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	defer tx.Rollback()
	queries := s.queries.WithTx(tx)
	job, err := queries.CreateFileCopyJob(r.Context(), storegen.CreateFileCopyJobParams{
		ID: jobID, SourceDeviceID: source.ID, TargetDeviceID: target.ID, SourcePath: body.SourcePath, TargetPath: body.TargetPath,
		OverwriteExisting: boolToInt64(body.Overwrite), CollisionStrategy: collisionStrategy, IncompatibleNameStrategy: incompatibleNameStrategy,
		State: "queued", Stage: "queued", CreatedBy: nullString(current.User.ID),
		CreatedIp: nullString(requestIP(r)), CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		s.logger.Error("criar trabalho de cópia recursiva", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if _, err := queries.CreateFileCopyItem(r.Context(), storegen.CreateFileCopyItemParams{
		ID: rootID, JobID: jobID, Kind: "directory", SourcePath: body.SourcePath, TargetPath: body.TargetPath,
		State: "pending", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		s.logger.Error("criar raiz de cópia recursiva", "job_id", jobID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := tx.Commit(); err != nil {
		s.logger.Error("confirmar trabalho de cópia recursiva", "job_id", jobID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.file_copy_requested", "device", source.ID, map[string]any{
		"copy_job_id": jobID, "source_device_id": source.ID, "target_device_id": target.ID,
		"source_path": body.SourcePath, "target_path": body.TargetPath, "overwrite": body.Overwrite,
		"collision_strategy": collisionStrategy, "incompatible_name_strategy": incompatibleNameStrategy,
	}, requestIP(r))
	s.triggerFileCopyJobs()
	writeJSON(w, http.StatusAccepted, map[string]any{"copy_job": s.fileCopyJobSnapshot(r.Context(), job)})
}

func (s *Server) handleListFileCopyJobs(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	limit := int64(fileCopyJobHistoryDefaultLimit)
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, err := strconv.ParseInt(rawLimit, 10, 64)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "invalid_limit", "limite de histórico inválido")
			return
		}
		limit = parsed
	}
	if limit > fileCopyJobHistoryMaxLimit {
		limit = fileCopyJobHistoryMaxLimit
	}
	var rows []storegen.FileCopyJob
	var err error
	if hasFullAccessRole(current.User.Role) {
		rows, err = s.queries.ListFileCopyJobs(r.Context(), limit)
	} else {
		rows, err = s.queries.ListFileCopyJobsByCreator(r.Context(), storegen.ListFileCopyJobsByCreatorParams{CreatedBy: nullString(current.User.ID), LimitCount: limit})
	}
	if err != nil {
		s.logger.Error("listar cópias recursivas", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	jobs := make([]fileCopyJobSnapshot, 0, len(rows))
	for _, row := range rows {
		jobs = append(jobs, s.fileCopyJobSnapshot(r.Context(), row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"copy_jobs": jobs})
}

func (s *Server) handleGetFileCopyJob(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	jobID := chi.URLParam(r, "id")
	row, err := s.queries.GetFileCopyJobByID(r.Context(), jobID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "copy_job_not_found", "cópia recursiva não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar cópia recursiva", "job_id", jobID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if !userCanAccessFileJob(current.User, row.CreatedBy) {
		writeFileJobForbidden(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"copy_job": s.fileCopyJobSnapshot(r.Context(), row)})
}

func (s *Server) handleCancelFileCopyJob(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	jobID := chi.URLParam(r, "id")
	row, err := s.queries.GetFileCopyJobByID(r.Context(), jobID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "copy_job_not_found", "cópia recursiva não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar cópia recursiva para cancelamento", "job_id", jobID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if !userCanAccessFileJob(current.User, row.CreatedBy) {
		writeFileJobForbidden(w)
		return
	}
	if !fileCopyJobStateActive(row.State) {
		writeError(w, http.StatusConflict, "copy_job_not_running", "cópia recursiva não está em execução ou na fila")
		return
	}
	if row.CancelRequested == 0 {
		marked, err := s.queries.MarkFileCopyJobCancelRequested(r.Context(), storegen.MarkFileCopyJobCancelRequestedParams{ID: jobID, UpdatedAt: time.Now().UnixMilli()})
		if err != nil {
			s.logger.Error("marcar cancelamento de cópia recursiva", "job_id", jobID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		if marked == 0 {
			writeError(w, http.StatusConflict, "copy_job_not_running", "cópia recursiva não está mais em execução ou na fila")
			return
		}
	}
	s.triggerFileCopyJobs()
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "cancelling"})
}
