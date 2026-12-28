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
	storegen "github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const (
	fileDeleteJobHistoryDefaultLimit = 100
	fileDeleteJobHistoryMaxLimit     = 500
)

type fileDeleteJobSnapshot struct {
	ID                string `json:"id"`
	DeviceID          string `json:"device_id"`
	Path              string `json:"path"`
	State             string `json:"state"`
	Stage             string `json:"stage"`
	Error             string `json:"error,omitempty"`
	EntriesProcessed  int64  `json:"entries_processed"`
	EntriesDiscovered int64  `json:"entries_discovered"`
	CurrentPath       string `json:"current_path,omitempty"`
	CancelRequested   bool   `json:"cancel_requested"`
	CreatedAt         int64  `json:"created_at"`
	StartedAt         int64  `json:"started_at,omitempty"`
	CompletedAt       int64  `json:"completed_at,omitempty"`
	UpdatedAt         int64  `json:"updated_at"`
}

func fileDeleteJobSnapshotFromRow(row storegen.FileDeleteJob) fileDeleteJobSnapshot {
	snapshot := fileDeleteJobSnapshot{
		ID: row.ID, DeviceID: row.DeviceID, Path: row.Path, State: row.State, Stage: row.Stage,
		Error: row.ErrorMessage.String, EntriesProcessed: row.EntriesProcessed, EntriesDiscovered: row.EntriesDiscovered,
		CurrentPath: row.CurrentPath.String, CancelRequested: row.CancelRequested != 0,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if row.StartedAt.Valid {
		snapshot.StartedAt = row.StartedAt.Int64
	}
	if row.CompletedAt.Valid {
		snapshot.CompletedAt = row.CompletedAt.Int64
	}
	return snapshot
}

func fileDeleteJobStateActive(state string) bool {
	return state == "queued" || state == "running"
}

func (s *Server) sendFileDeleteCancel(deviceID, requestID, reason string) error {
	return s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileOperationCancel{
		FileOperationCancel: &agentv1.FileOperationCancel{RequestId: requestID, Reason: reason},
	}})
}

func (s *Server) finishFileDeleteJob(ctx context.Context, row storegen.FileDeleteJob, state, stage, errorMessage string) {
	now := time.Now().UnixMilli()
	updated, err := s.queries.FinishFileDeleteJob(ctx, storegen.FinishFileDeleteJobParams{
		State: state, Stage: stage, ErrorMessage: nullString(errorMessage), CompletedAt: nullInt64(now, true), UpdatedAt: now, ID: row.ID,
	})
	if err != nil {
		s.logger.Error("finalizar exclusão recursiva", "job_id", row.ID, "error", err)
		return
	}
	if updated == 0 {
		return
	}
	if latest, err := s.queries.GetFileDeleteJobByID(context.Background(), row.ID); err == nil {
		row = latest
	}
	s.audit(context.Background(), row.CreatedBy, "device.file_operation", "device", row.DeviceID, map[string]any{
		"operation": "delete", "path": row.Path, "recursive": true, "delete_job_id": row.ID,
		"state": state, "error": errorMessage, "entries_processed": row.EntriesProcessed, "entries_discovered": row.EntriesDiscovered,
	}, row.CreatedIp.String)
}

func (s *Server) runFileDeleteJob(job storegen.FileDeleteJob, device storegen.Device, request *fileRequest) {
	defer s.fileDeleteRuns.Delete(job.ID)
	defer s.remoteOps.removeFileRequest(request.id)
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileOperation{
		FileOperation: &agentv1.FileOperationRequest{RequestId: request.id, Operation: "delete", Path: job.Path, Recursive: true},
	}}); err != nil {
		s.finishFileDeleteJob(context.Background(), job, "failed", "finished", "não foi possível entregar a exclusão recursiva ao agente conectado")
		return
	}
	result := <-request.operationResult
	state := "failed"
	if result.State == "ok" {
		state = "completed"
	} else if result.State == "cancelled" {
		state = "cancelled"
	}
	errorMessage := result.Error
	stage := "finished"
	if state == "failed" && strings.Contains(errorMessage, "agente desconectado") {
		stage = "interrupted"
		errorMessage = "a conexão do agente foi interrompida durante a exclusão recursiva; o agente recebeu cancelamento local ao desconectar, mas entradas já removidas não foram restauradas"
	}
	if state == "failed" && errorMessage == "" {
		errorMessage = "exclusão recursiva falhou sem detalhe informado pelo agente"
	}
	s.finishFileDeleteJob(context.Background(), job, state, stage, errorMessage)
}

func rowUserID(row storegen.FileDeleteJob) string {
	if row.CreatedBy.Valid {
		return row.CreatedBy.String
	}
	return ""
}

func rowIP(row storegen.FileDeleteJob) string {
	if row.CreatedIp.Valid {
		return row.CreatedIp.String
	}
	return ""
}

func (s *Server) dispatchFileDeleteJob(ctx context.Context, job storegen.FileDeleteJob) {
	device, err := s.queries.GetDeviceByID(ctx, job.DeviceID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.logger.Error("consultar dispositivo de exclusão recursiva", "job_id", job.ID, "error", err)
		}
		return
	}
	if device.Status != "online" {
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsRecursiveFileDelete(device.AgentVersion.String) {
		s.finishFileDeleteJob(ctx, job, "failed", "finished", fmt.Sprintf("exclusão recursiva exige agente %s ou superior", minimumRecursiveFileDeleteAgentVersion))
		return
	}
	if _, _, message := s.validateDeviceFileAccessForUserID(ctx, job.CreatedBy, device, job.Path, "write"); message != "" {
		s.finishFileDeleteJob(ctx, job, "failed", "finished", message)
		return
	}
	running, err := s.queries.CountRunningFileDeleteJobsForDevice(ctx, job.DeviceID)
	if err != nil {
		s.logger.Error("contar exclusões recursivas do dispositivo", "job_id", job.ID, "error", err)
		return
	}
	if running > 0 {
		return
	}
	request := &fileRequest{
		id: job.OperationRequestID, deviceID: job.DeviceID, kind: "operation", userID: rowUserID(job), ip: rowIP(job), path: job.Path,
		createdAt: time.Now(), operationResult: make(chan *agentv1.FileOperationResult, 1),
	}
	if err := s.remoteOps.registerFileRequest(request); err != nil {
		s.logger.Error("registrar exclusão recursiva", "job_id", job.ID, "error", err)
		return
	}
	now := time.Now().UnixMilli()
	started, err := s.queries.StartFileDeleteJob(ctx, storegen.StartFileDeleteJobParams{StartedAt: nullInt64(now, true), UpdatedAt: now, ID: job.ID})
	if err != nil {
		s.remoteOps.removeFileRequest(request.id)
		s.logger.Error("iniciar exclusão recursiva", "job_id", job.ID, "error", err)
		return
	}
	if started == 0 {
		s.remoteOps.removeFileRequest(request.id)
		return
	}
	job.State = "running"
	job.Stage = "deleting"
	job.StartedAt = nullInt64(now, true)
	s.fileDeleteRuns.Store(job.ID, struct{}{})
	go s.runFileDeleteJob(job, device, request)
}

func (s *Server) reconcileInterruptedFileDeleteJob(ctx context.Context, job storegen.FileDeleteJob) {
	if s.remoteOps.hasFileRequest(job.OperationRequestID) {
		return
	}
	if job.Stage != "interrupted" {
		if err := s.queries.UpdateFileDeleteJobStage(ctx, storegen.UpdateFileDeleteJobStageParams{Stage: "interrupted", UpdatedAt: time.Now().UnixMilli(), ID: job.ID}); err != nil {
			s.logger.Error("marcar exclusão recursiva interrompida", "job_id", job.ID, "error", err)
		}
		job.Stage = "interrupted"
	}
	device, err := s.queries.GetDeviceByID(ctx, job.DeviceID)
	if err != nil || device.Status != "online" {
		return
	}
	// Após reinício do servidor não há como correlacionar o resultado antigo. O
	// cancelamento é enviado por segurança e o trabalho é finalizado como incerto,
	// sem afirmar que a árvore remota foi totalmente removida ou preservada.
	_ = s.sendFileDeleteCancel(job.DeviceID, job.OperationRequestID, "servidor reiniciado durante a exclusão recursiva")
	s.finishFileDeleteJob(ctx, job, "failed", "interrupted", "o servidor foi reiniciado durante a exclusão recursiva; o cancelamento foi solicitado ao agente e o estado final do diretório é incerto")
}

func (s *Server) processFileDeleteJobs(ctx context.Context) {
	if !s.fileDeleteJobMu.TryLock() {
		return
	}
	defer s.fileDeleteJobMu.Unlock()
	jobs, err := s.queries.ListActiveFileDeleteJobs(ctx)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			s.logger.Error("listar exclusões recursivas ativas", "error", err)
		}
		return
	}
	for _, job := range jobs {
		if ctx.Err() != nil {
			return
		}
		_, runActive := s.fileDeleteRuns.Load(job.ID)
		if job.State == "running" && !runActive && !s.remoteOps.hasFileRequest(job.OperationRequestID) && time.Now().UnixMilli()-job.UpdatedAt > 3000 {
			s.reconcileInterruptedFileDeleteJob(ctx, job)
			continue
		}
		if job.CancelRequested != 0 {
			if job.State == "queued" {
				s.finishFileDeleteJob(ctx, job, "cancelled", "finished", "exclusão recursiva cancelada antes do início")
				continue
			}
			if job.State == "running" && job.Stage != "cancelling" {
				_ = s.sendFileDeleteCancel(job.DeviceID, job.OperationRequestID, "cancelamento solicitado pelo administrador")
				if err := s.queries.UpdateFileDeleteJobStage(ctx, storegen.UpdateFileDeleteJobStageParams{Stage: "cancelling", UpdatedAt: time.Now().UnixMilli(), ID: job.ID}); err != nil {
					s.logger.Error("marcar cancelamento de exclusão recursiva", "job_id", job.ID, "error", err)
				}
			}
			continue
		}
		if job.State == "queued" {
			s.dispatchFileDeleteJob(ctx, job)
		}
	}
}

func (s *Server) triggerFileDeleteJobs() {
	go s.processFileDeleteJobs(context.Background())
}

func (s *Server) FileDeleteJobLoop(ctx context.Context) {
	s.processFileDeleteJobs(ctx)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.processFileDeleteJobs(ctx)
		}
	}
}

func (s *Server) ReconcileInterruptedFileDeleteJobs(ctx context.Context) {
	s.processFileDeleteJobs(ctx)
}

func (s *Server) recordFileOperationProgress(deviceID string, progress *agentv1.FileOperationProgress) {
	if progress == nil || strings.TrimSpace(progress.RequestId) == "" {
		return
	}
	ctx := context.Background()
	job, err := s.queries.GetFileDeleteJobByOperationRequestID(ctx, progress.RequestId)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		s.logger.Error("consultar exclusão recursiva para progresso", "request_id", progress.RequestId, "error", err)
		return
	}
	if job.DeviceID != deviceID || job.State != "running" {
		return
	}
	if err := s.queries.UpdateFileDeleteJobProgress(ctx, storegen.UpdateFileDeleteJobProgressParams{
		EntriesProcessed: int64(progress.EntriesProcessed), EntriesDiscovered: int64(progress.EntriesDiscovered),
		CurrentPath: nullString(progress.CurrentPath), UpdatedAt: time.Now().UnixMilli(), ID: job.ID,
	}); err != nil {
		s.logger.Error("persistir progresso de exclusão recursiva", "job_id", job.ID, "error", err)
	}
}

func (s *Server) createFileDeleteJob(w http.ResponseWriter, r *http.Request, device storegen.Device, path string) (storegen.FileDeleteJob, bool) {
	current, _ := currentAuth(r)
	if status, code, message := s.validateDeviceFileAccessWithUser(r.Context(), current.User, device, path, "write"); code != "" {
		writeError(w, status, code, message)
		return storegen.FileDeleteJob{}, false
	}
	activeJobs, err := s.queries.ListActiveFileDeleteJobs(r.Context())
	if err != nil {
		s.logger.Error("verificar exclusões recursivas ativas", "device_id", device.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return storegen.FileDeleteJob{}, false
	}
	for _, active := range activeJobs {
		if active.DeviceID != device.ID {
			continue
		}
		if sameOrDescendantFileCopyPath(path, active.Path, device.OsType.String) || sameOrDescendantFileCopyPath(active.Path, path, device.OsType.String) {
			writeError(w, http.StatusConflict, "delete_job_conflict", "já existe uma exclusão recursiva ativa para este diretório ou para um diretório relacionado")
			return storegen.FileDeleteJob{}, false
		}
	}
	jobID, err := auth.NewID("fdj")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return storegen.FileDeleteJob{}, false
	}
	operationRequestID, err := auth.NewID("file")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return storegen.FileDeleteJob{}, false
	}
	now := time.Now().UnixMilli()
	job, err := s.queries.CreateFileDeleteJob(r.Context(), storegen.CreateFileDeleteJobParams{
		ID: jobID, DeviceID: device.ID, Path: path, OperationRequestID: operationRequestID,
		State: "queued", Stage: "queued", CreatedBy: nullString(current.User.ID), CreatedIp: nullString(requestIP(r)),
		CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		s.logger.Error("criar trabalho de exclusão recursiva", "device_id", device.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return storegen.FileDeleteJob{}, false
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.file_operation_requested", "device", device.ID, map[string]any{
		"operation": "delete", "path": path, "recursive": true, "delete_job_id": jobID,
	}, requestIP(r))
	s.triggerFileDeleteJobs()
	writeJSON(w, http.StatusAccepted, map[string]any{"delete_job": fileDeleteJobSnapshotFromRow(job)})
	return job, true
}

func (s *Server) handleListFileDeleteJobs(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	limit := int64(fileDeleteJobHistoryDefaultLimit)
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, err := strconv.ParseInt(rawLimit, 10, 64)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "invalid_limit", "limite de histórico inválido")
			return
		}
		limit = parsed
	}
	if limit > fileDeleteJobHistoryMaxLimit {
		limit = fileDeleteJobHistoryMaxLimit
	}
	var rows []storegen.FileDeleteJob
	var err error
	if hasFullAccessRole(current.User.Role) {
		rows, err = s.queries.ListFileDeleteJobs(r.Context(), limit)
	} else {
		rows, err = s.queries.ListFileDeleteJobsByCreator(r.Context(), storegen.ListFileDeleteJobsByCreatorParams{CreatedBy: nullString(current.User.ID), LimitCount: limit})
	}
	if err != nil {
		s.logger.Error("listar exclusões recursivas", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	jobs := make([]fileDeleteJobSnapshot, 0, len(rows))
	for _, row := range rows {
		jobs = append(jobs, fileDeleteJobSnapshotFromRow(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"delete_jobs": jobs})
}

func (s *Server) handleGetFileDeleteJob(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	jobID := chi.URLParam(r, "id")
	row, err := s.queries.GetFileDeleteJobByID(r.Context(), jobID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "delete_job_not_found", "exclusão recursiva não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar exclusão recursiva", "job_id", jobID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if !userCanAccessFileJob(current.User, row.CreatedBy) {
		writeFileJobForbidden(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"delete_job": fileDeleteJobSnapshotFromRow(row)})
}

func (s *Server) handleCancelFileDeleteJob(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	jobID := chi.URLParam(r, "id")
	row, err := s.queries.GetFileDeleteJobByID(r.Context(), jobID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "delete_job_not_found", "exclusão recursiva não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar exclusão recursiva para cancelamento", "job_id", jobID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if !userCanAccessFileJob(current.User, row.CreatedBy) {
		writeFileJobForbidden(w)
		return
	}
	if !fileDeleteJobStateActive(row.State) {
		writeError(w, http.StatusConflict, "delete_job_not_running", "exclusão recursiva não está em execução ou na fila")
		return
	}
	if row.CancelRequested == 0 {
		marked, err := s.queries.MarkFileDeleteJobCancelRequested(r.Context(), storegen.MarkFileDeleteJobCancelRequestedParams{ID: jobID, UpdatedAt: time.Now().UnixMilli()})
		if err != nil {
			s.logger.Error("marcar cancelamento de exclusão recursiva", "job_id", jobID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		if marked == 0 {
			writeError(w, http.StatusConflict, "delete_job_not_running", "exclusão recursiva não está mais em execução ou na fila")
			return
		}
		s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.file_delete_cancel_requested", "device", row.DeviceID, map[string]any{
			"delete_job_id": row.ID, "path": row.Path,
		}, requestIP(r))
		row.CancelRequested = 1
	}
	if row.State == "running" {
		_ = s.sendFileDeleteCancel(row.DeviceID, row.OperationRequestID, "cancelamento solicitado pelo administrador")
		if err := s.queries.UpdateFileDeleteJobStage(r.Context(), storegen.UpdateFileDeleteJobStageParams{Stage: "cancelling", UpdatedAt: time.Now().UnixMilli(), ID: row.ID}); err != nil {
			s.logger.Error("atualizar estágio de cancelamento de exclusão recursiva", "job_id", jobID, "error", err)
		}
	}
	s.triggerFileDeleteJobs()
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "cancelling"})
}
