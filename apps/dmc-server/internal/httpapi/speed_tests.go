package httpapi

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/anducore/anducore-dmc/packages/updatemeta"
)

const (
	minimumSpeedTestAgentVersion      = "0.2.13"
	speedTestDefaultDurationSeconds   = uint32(6)
	speedTestMinimumDurationSeconds   = uint32(3)
	speedTestMaximumDurationSeconds   = uint32(15)
	speedTestDefaultMaxDirectionBytes = uint64(32 * 1024 * 1024)
	speedTestMinimumMaxDirectionBytes = uint64(1024 * 1024)
	speedTestMaximumMaxDirectionBytes = uint64(128 * 1024 * 1024)
	speedTestChunkBytes               = uint32(128 * 1024)
	maxSpeedTestsActiveTotal          = 4
	maxSpeedTestJobsRetained          = 50
	speedTestCompletionSlack          = 20 * time.Second
)

type speedTestJob struct {
	id                 string
	deviceID           string
	userID             string
	ip                 string
	state              string
	errorMessage       string
	durationSeconds    uint32
	maxDirectionBytes  uint64
	chunkBytes         uint32
	includeDownload    bool
	includeUpload      bool
	latencyMs          uint32
	downloadBytes      uint64
	downloadDurationMs uint32
	uploadBytes        uint64
	uploadDurationMs   uint32
	uploadFirstChunkAt time.Time
	uploadLastChunkAt  time.Time
	createdAt          time.Time
	startedAt          time.Time
	completedAt        time.Time
	done               chan struct{}
}

type speedTestOperations struct {
	mu   sync.Mutex
	jobs map[string]*speedTestJob
}

func newSpeedTestOperations() *speedTestOperations {
	return &speedTestOperations{jobs: map[string]*speedTestJob{}}
}

type speedTestSnapshot struct {
	ID                  string `json:"id"`
	DeviceID            string `json:"device_id"`
	State               string `json:"state"`
	Error               string `json:"error,omitempty"`
	DurationSeconds     uint32 `json:"duration_seconds"`
	MaxDirectionBytes   uint64 `json:"max_direction_bytes"`
	IncludeDownload     bool   `json:"include_download"`
	IncludeUpload       bool   `json:"include_upload"`
	LatencyMs           uint32 `json:"latency_ms"`
	DownloadBytes       uint64 `json:"download_bytes"`
	DownloadDurationMs  uint32 `json:"download_duration_ms"`
	DownloadBytesPerSec uint64 `json:"download_bytes_per_sec"`
	UploadBytes         uint64 `json:"upload_bytes"`
	UploadDurationMs    uint32 `json:"upload_duration_ms"`
	UploadBytesPerSec   uint64 `json:"upload_bytes_per_sec"`
	CreatedAt           int64  `json:"created_at"`
	StartedAt           int64  `json:"started_at"`
	CompletedAt         int64  `json:"completed_at,omitempty"`
}

func speedTestRateBytesPerSecond(bytes uint64, durationMs uint32) uint64 {
	if bytes == 0 || durationMs == 0 {
		return 0
	}
	return (bytes * 1000) / uint64(durationMs)
}

func snapshotSpeedTestJob(job *speedTestJob) speedTestSnapshot {
	snapshot := speedTestSnapshot{
		ID: job.id, DeviceID: job.deviceID, State: job.state, Error: job.errorMessage,
		DurationSeconds: job.durationSeconds, MaxDirectionBytes: job.maxDirectionBytes,
		IncludeDownload: job.includeDownload, IncludeUpload: job.includeUpload,
		LatencyMs: job.latencyMs, DownloadBytes: job.downloadBytes, DownloadDurationMs: job.downloadDurationMs,
		DownloadBytesPerSec: speedTestRateBytesPerSecond(job.downloadBytes, job.downloadDurationMs),
		UploadBytes:         job.uploadBytes, UploadDurationMs: job.uploadDurationMs,
		UploadBytesPerSec: speedTestRateBytesPerSecond(job.uploadBytes, job.uploadDurationMs),
		CreatedAt:         job.createdAt.UnixMilli(), StartedAt: job.startedAt.UnixMilli(),
	}
	if !job.completedAt.IsZero() {
		snapshot.CompletedAt = job.completedAt.UnixMilli()
	}
	return snapshot
}

func speedTestActiveState(state string) bool {
	return state == "starting" || state == "download" || state == "upload" || state == "cancelling"
}

func speedTestTerminalState(state string) bool {
	return state == "completed" || state == "failed" || state == "cancelled"
}

func (ops *speedTestOperations) pruneLocked() {
	if len(ops.jobs) <= maxSpeedTestJobsRetained {
		return
	}
	type candidate struct {
		id          string
		completedAt time.Time
	}
	candidates := make([]candidate, 0, len(ops.jobs))
	for id, job := range ops.jobs {
		if speedTestActiveState(job.state) {
			continue
		}
		candidates = append(candidates, candidate{id: id, completedAt: job.completedAt})
	}
	for len(ops.jobs) > maxSpeedTestJobsRetained && len(candidates) > 0 {
		oldest := 0
		for index := range candidates {
			if candidates[index].completedAt.Before(candidates[oldest].completedAt) {
				oldest = index
			}
		}
		delete(ops.jobs, candidates[oldest].id)
		candidates = append(candidates[:oldest], candidates[oldest+1:]...)
	}
}

func (ops *speedTestOperations) register(job *speedTestJob) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	activeTotal := 0
	for _, existing := range ops.jobs {
		if !speedTestActiveState(existing.state) {
			continue
		}
		activeTotal++
		if existing.deviceID == job.deviceID {
			return errors.New("já existe um teste de velocidade ativo para este dispositivo")
		}
	}
	if activeTotal >= maxSpeedTestsActiveTotal {
		return errors.New("limite de testes de velocidade simultâneos atingido no servidor")
	}
	ops.jobs[job.id] = job
	ops.pruneLocked()
	return nil
}

func (ops *speedTestOperations) get(testID string) (speedTestJob, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	job, ok := ops.jobs[testID]
	if !ok {
		return speedTestJob{}, false
	}
	return *job, true
}

func (ops *speedTestOperations) snapshot(testID string) (speedTestSnapshot, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	job, ok := ops.jobs[testID]
	if !ok {
		return speedTestSnapshot{}, false
	}
	return snapshotSpeedTestJob(job), true
}

func (ops *speedTestOperations) listForDevice(deviceID string) []speedTestSnapshot {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	snapshots := make([]speedTestSnapshot, 0)
	for _, job := range ops.jobs {
		if job.deviceID == deviceID {
			snapshots = append(snapshots, snapshotSpeedTestJob(job))
		}
	}
	for left := 0; left < len(snapshots); left++ {
		for right := left + 1; right < len(snapshots); right++ {
			if snapshots[right].CreatedAt > snapshots[left].CreatedAt {
				snapshots[left], snapshots[right] = snapshots[right], snapshots[left]
			}
		}
	}
	return snapshots
}

func (ops *speedTestOperations) mutate(testID string, mutate func(*speedTestJob)) bool {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	job := ops.jobs[testID]
	if job == nil {
		return false
	}
	mutate(job)
	return true
}

func closeSpeedTestDone(job *speedTestJob) {
	if job.done == nil {
		return
	}
	select {
	case <-job.done:
	default:
		close(job.done)
	}
}

func (s *Server) auditSpeedTestFinished(job *speedTestJob) {
	s.audit(context.Background(), sql.NullString{String: job.userID, Valid: job.userID != ""}, "device.speed_test_finished", "device", job.deviceID, map[string]any{
		"test_id": job.id, "state": job.state, "error": job.errorMessage,
		"duration_seconds": job.durationSeconds, "max_direction_bytes": job.maxDirectionBytes,
		"include_download": job.includeDownload, "include_upload": job.includeUpload,
		"latency_ms":     job.latencyMs,
		"download_bytes": job.downloadBytes, "download_duration_ms": job.downloadDurationMs,
		"download_bytes_per_sec": speedTestRateBytesPerSecond(job.downloadBytes, job.downloadDurationMs),
		"upload_bytes":           job.uploadBytes, "upload_duration_ms": job.uploadDurationMs,
		"upload_bytes_per_sec": speedTestRateBytesPerSecond(job.uploadBytes, job.uploadDurationMs),
	}, job.ip)
}

func (s *Server) finishSpeedTest(testID, state, message string) bool {
	finished := false
	var finishedJob speedTestJob
	s.speedTestOps.mutate(testID, func(job *speedTestJob) {
		if speedTestTerminalState(job.state) {
			return
		}
		job.state = state
		job.errorMessage = message
		job.completedAt = time.Now()
		closeSpeedTestDone(job)
		finished = true
		finishedJob = *job
	})
	if finished {
		s.auditSpeedTestFinished(&finishedJob)
	}
	return finished
}

func (s *Server) failSpeedTestsForDevice(deviceID, message string) {
	type finishedJobCopy struct {
		copy speedTestJob
	}
	finished := make([]finishedJobCopy, 0)
	s.speedTestOps.mu.Lock()
	for _, job := range s.speedTestOps.jobs {
		if job.deviceID != deviceID || speedTestTerminalState(job.state) {
			continue
		}
		job.state = "failed"
		job.errorMessage = message
		job.completedAt = time.Now()
		closeSpeedTestDone(job)
		finished = append(finished, finishedJobCopy{copy: *job})
	}
	s.speedTestOps.mu.Unlock()
	for _, item := range finished {
		s.auditSpeedTestFinished(&item.copy)
	}
}

func speedTestOverallTimeout(job speedTestJob) time.Duration {
	phases := 0
	if job.includeDownload {
		phases++
	}
	if job.includeUpload {
		phases++
	}
	if phases == 0 {
		phases = 1
	}
	return time.Duration(phases)*time.Duration(job.durationSeconds)*time.Second + speedTestCompletionSlack
}

func (s *Server) speedTestTimeout(testID string) {
	job, ok := s.speedTestOps.get(testID)
	if !ok {
		return
	}
	timer := time.NewTimer(speedTestOverallTimeout(job))
	select {
	case <-job.done:
		timer.Stop()
		return
	case <-timer.C:
	}
	job, ok = s.speedTestOps.get(testID)
	if !ok || speedTestTerminalState(job.state) {
		return
	}
	if job.state == "cancelling" {
		s.finishSpeedTest(testID, "cancelled", "cancelamento solicitado pelo operador")
	} else {
		s.finishSpeedTest(testID, "failed", "o teste de velocidade excedeu o tempo limite")
	}
	_ = s.agents.send(job.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_SpeedTestCancel{
		SpeedTestCancel: &agentv1.SpeedTestCancel{TestId: testID, Reason: "tempo limite do teste de velocidade excedido"},
	}})
}

func agentSupportsSpeedTest(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumSpeedTestAgentVersion)
	return err == nil && comparison >= 0
}

func validateSpeedTestDevice(device storegen.Device) (int, string, string) {
	if device.Status == "pending" {
		return http.StatusForbidden, "device_pending", "dispositivos pendentes não podem executar testes de velocidade"
	}
	if device.Status != "online" {
		return http.StatusConflict, "device_offline", "o dispositivo precisa estar online para executar teste de velocidade"
	}
	osType := strings.ToLower(device.OsType.String)
	if !device.OsType.Valid || !remoteOperationsPlatformSupported(osType) {
		return http.StatusConflict, "unsupported_platform", "teste de velocidade está disponível apenas para agentes Windows e Linux"
	}
	if !device.AgentVersion.Valid || !agentSupportsSpeedTest(device.AgentVersion.String) {
		return http.StatusConflict, "speed_test_unsupported", "teste de velocidade exige agente na versão 0.2.13 ou superior"
	}
	return 0, "", ""
}

func (s *Server) getValidatedSpeedTestDevice(ctx context.Context, deviceID string) (storegen.Device, int, string, string) {
	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return device, http.StatusNotFound, "device_not_found", "dispositivo não encontrado"
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para teste de velocidade", "device_id", deviceID, "error", err)
		return device, http.StatusInternalServerError, "internal_error", "erro interno"
	}
	status, code, message := validateSpeedTestDevice(device)
	return device, status, code, message
}

func (s *Server) handleSpeedTestReady(deviceID string, ready *agentv1.SpeedTestReady) {
	if ready == nil || strings.TrimSpace(ready.TestId) == "" {
		return
	}
	launchDownload := false
	launchUpload := false
	s.speedTestOps.mutate(ready.TestId, func(job *speedTestJob) {
		if job.deviceID != deviceID || job.state != "starting" {
			return
		}
		latency := time.Since(job.startedAt).Milliseconds()
		if latency < 0 {
			latency = 0
		}
		if latency > int64(^uint32(0)) {
			latency = int64(^uint32(0))
		}
		job.latencyMs = uint32(latency)
		if job.includeDownload {
			job.state = "download"
			launchDownload = true
		} else if job.includeUpload {
			job.state = "upload"
			launchUpload = true
		}
	})
	if launchDownload {
		go s.runSpeedTestDownload(ready.TestId)
		return
	}
	if launchUpload {
		s.startSpeedTestUpload(ready.TestId)
	}
}

func (s *Server) startSpeedTestUpload(testID string) {
	job, ok := s.speedTestOps.get(testID)
	if !ok || job.state != "upload" {
		return
	}
	if err := s.agents.send(job.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_SpeedTestStartUpload{
		SpeedTestStartUpload: &agentv1.SpeedTestStartUpload{TestId: testID},
	}}); err != nil {
		s.finishSpeedTest(testID, "failed", "não foi possível solicitar a fase de upload ao agente")
	}
}

func (s *Server) runSpeedTestDownload(testID string) {
	job, ok := s.speedTestOps.get(testID)
	if !ok || job.state != "download" {
		return
	}
	payload := make([]byte, int(job.chunkBytes))
	if _, err := rand.Read(payload); err != nil {
		for index := range payload {
			payload[index] = byte(index*31 + 7)
		}
	}
	maxBytes := job.maxDirectionBytes
	deadline := time.Now().Add(time.Duration(job.durationSeconds) * time.Second)
	sequence := uint64(0)
	sent := uint64(0)
	for sent < maxBytes && time.Now().Before(deadline) {
		current, ok := s.speedTestOps.get(testID)
		if !ok || current.state != "download" {
			return
		}
		remaining := maxBytes - sent
		size := uint64(job.chunkBytes)
		if remaining < size {
			size = remaining
		}
		sequence++
		if err := s.agents.send(job.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_SpeedTestDownloadChunk{
			SpeedTestDownloadChunk: &agentv1.SpeedTestDownloadChunk{TestId: testID, Sequence: sequence, Data: payload[:size]},
		}}); err != nil {
			s.finishSpeedTest(testID, "failed", "falha ao transmitir dados de teste ao agente")
			return
		}
		sent += size
		speedTestOps := s.speedTestOps
		speedTestOps.mutate(testID, func(currentJob *speedTestJob) {
			if currentJob.state == "download" {
				currentJob.downloadBytes = sent
			}
		})
	}

	current, ok := s.speedTestOps.get(testID)
	if !ok || current.state != "download" {
		return
	}
	sequence++
	if err := s.agents.send(job.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_SpeedTestDownloadChunk{
		SpeedTestDownloadChunk: &agentv1.SpeedTestDownloadChunk{TestId: testID, Sequence: sequence, EndOfTest: true},
	}}); err != nil {
		s.finishSpeedTest(testID, "failed", "falha ao finalizar a fase de download do teste")
		return
	}
	if !job.includeUpload {
		return
	}
	startUpload := false
	s.speedTestOps.mutate(testID, func(currentJob *speedTestJob) {
		if currentJob.state == "download" {
			currentJob.state = "upload"
			startUpload = true
		}
	})
	if startUpload {
		s.startSpeedTestUpload(testID)
	}
}

func (s *Server) recordSpeedTestUploadChunk(deviceID string, chunk *agentv1.SpeedTestUploadChunk) {
	if chunk == nil || strings.TrimSpace(chunk.TestId) == "" {
		return
	}
	violation := ""
	s.speedTestOps.mutate(chunk.TestId, func(job *speedTestJob) {
		if job.deviceID != deviceID || (job.state != "upload" && job.state != "cancelling") {
			return
		}
		now := time.Now()
		if job.uploadFirstChunkAt.IsZero() {
			job.uploadFirstChunkAt = now
		}
		if len(chunk.Data) > int(job.chunkBytes) {
			violation = "o agente excedeu o tamanho máximo de chunk do teste de velocidade"
		}
		if len(chunk.Data) > 0 {
			job.uploadBytes += uint64(len(chunk.Data))
			job.uploadLastChunkAt = now
			if job.uploadBytes > job.maxDirectionBytes {
				violation = "o agente excedeu o limite de bytes do teste de velocidade"
			}
		}
		if chunk.EndOfTest {
			job.uploadLastChunkAt = now
			if !job.uploadFirstChunkAt.IsZero() {
				duration := job.uploadLastChunkAt.Sub(job.uploadFirstChunkAt).Milliseconds()
				if duration <= 0 && job.uploadBytes > 0 {
					duration = 1
				}
				if duration > int64(^uint32(0)) {
					duration = int64(^uint32(0))
				}
				job.uploadDurationMs = uint32(duration)
			}
		}
	})
	if violation == "" {
		return
	}
	_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_SpeedTestCancel{
		SpeedTestCancel: &agentv1.SpeedTestCancel{TestId: chunk.TestId, Reason: violation},
	}})
	s.finishSpeedTest(chunk.TestId, "failed", violation)
}

func (s *Server) completeSpeedTestResult(deviceID string, result *agentv1.SpeedTestResult) {
	if result == nil || strings.TrimSpace(result.TestId) == "" {
		return
	}
	finished := false
	var finishedJob speedTestJob
	s.speedTestOps.mutate(result.TestId, func(job *speedTestJob) {
		if job.deviceID != deviceID || speedTestTerminalState(job.state) {
			return
		}
		if job.includeDownload {
			job.downloadBytes = result.DownloadBytes
			job.downloadDurationMs = result.DownloadDurationMs
			if job.downloadBytes > 0 && job.downloadDurationMs == 0 {
				job.downloadDurationMs = 1
			}
		}
		if job.includeUpload && job.uploadDurationMs == 0 && result.UploadDurationMs > 0 {
			job.uploadBytes = result.UploadBytes
			job.uploadDurationMs = result.UploadDurationMs
		}
		switch result.State {
		case "completed":
			job.state = "completed"
			job.errorMessage = ""
		case "cancelled":
			job.state = "cancelled"
			job.errorMessage = result.Error
		default:
			job.state = "failed"
			if result.Error == "" {
				job.errorMessage = "o agente não concluiu o teste de velocidade"
			} else {
				job.errorMessage = result.Error
			}
		}
		job.completedAt = time.Now()
		closeSpeedTestDone(job)
		finished = true
		finishedJob = *job
	})
	if finished {
		s.auditSpeedTestFinished(&finishedJob)
	}
}

type createSpeedTestBody struct {
	DurationSeconds   uint32 `json:"duration_seconds"`
	MaxDirectionBytes uint64 `json:"max_direction_bytes"`
	IncludeDownload   *bool  `json:"include_download"`
	IncludeUpload     *bool  `json:"include_upload"`
}

func validateSpeedTestOptions(body *createSpeedTestBody) (string, string) {
	if body.DurationSeconds == 0 {
		body.DurationSeconds = speedTestDefaultDurationSeconds
	}
	if body.DurationSeconds < speedTestMinimumDurationSeconds || body.DurationSeconds > speedTestMaximumDurationSeconds {
		return "invalid_duration", "a duração por direção deve estar entre 3 e 15 segundos"
	}
	if body.MaxDirectionBytes == 0 {
		body.MaxDirectionBytes = speedTestDefaultMaxDirectionBytes
	}
	if body.MaxDirectionBytes < speedTestMinimumMaxDirectionBytes || body.MaxDirectionBytes > speedTestMaximumMaxDirectionBytes {
		return "invalid_max_bytes", "o limite por direção deve estar entre 1 MiB e 128 MiB"
	}
	if body.IncludeDownload == nil {
		include := true
		body.IncludeDownload = &include
	}
	if body.IncludeUpload == nil {
		include := true
		body.IncludeUpload = &include
	}
	if !*body.IncludeDownload && !*body.IncludeUpload {
		return "invalid_directions", "selecione ao menos uma direção para o teste de velocidade"
	}
	return "", ""
}

func (s *Server) handleCreateSpeedTest(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	var body createSpeedTestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	if code, message := validateSpeedTestOptions(&body); code != "" {
		writeError(w, http.StatusBadRequest, code, message)
		return
	}
	device, status, code, message := s.getValidatedSpeedTestDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	testID, err := auth.NewID("speed")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now()
	job := &speedTestJob{
		id: testID, deviceID: device.ID, userID: current.User.ID, ip: requestIP(r), state: "starting",
		durationSeconds: body.DurationSeconds, maxDirectionBytes: body.MaxDirectionBytes, chunkBytes: speedTestChunkBytes,
		includeDownload: *body.IncludeDownload, includeUpload: *body.IncludeUpload,
		createdAt: now, startedAt: now, done: make(chan struct{}),
	}
	if err := s.speedTestOps.register(job); err != nil {
		writeError(w, http.StatusConflict, "speed_test_active", err.Error())
		return
	}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_SpeedTestStart{
		SpeedTestStart: &agentv1.SpeedTestStart{
			TestId: testID, ChunkBytes: speedTestChunkBytes, DurationSeconds: body.DurationSeconds,
			MaxDirectionBytes: body.MaxDirectionBytes, IncludeDownload: *body.IncludeDownload, IncludeUpload: *body.IncludeUpload,
		},
	}}); err != nil {
		s.finishSpeedTest(testID, "failed", "não foi possível entregar o teste ao agente conectado")
		writeError(w, http.StatusBadGateway, "agent_unreachable", "não foi possível entregar o teste ao agente conectado")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.speed_test_requested", "device", device.ID, map[string]any{
		"test_id": testID, "duration_seconds": body.DurationSeconds, "max_direction_bytes": body.MaxDirectionBytes,
		"include_download": *body.IncludeDownload, "include_upload": *body.IncludeUpload,
	}, requestIP(r))
	go s.speedTestTimeout(testID)
	snapshot, _ := s.speedTestOps.snapshot(testID)
	writeJSON(w, http.StatusAccepted, map[string]any{"test": snapshot})
}

func (s *Server) handleListSpeedTests(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	if _, err := s.queries.GetDeviceByID(r.Context(), deviceID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	} else if err != nil {
		s.logger.Error("consultar dispositivo para listar testes de velocidade", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tests": s.speedTestOps.listForDevice(deviceID)})
}

func (s *Server) handleGetSpeedTest(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	testID := chi.URLParam(r, "testId")
	job, ok := s.speedTestOps.get(testID)
	if !ok || job.deviceID != deviceID {
		writeError(w, http.StatusNotFound, "speed_test_not_found", "teste de velocidade não encontrado")
		return
	}
	snapshot, _ := s.speedTestOps.snapshot(testID)
	writeJSON(w, http.StatusOK, map[string]any{"test": snapshot})
}

func (s *Server) handleCancelSpeedTest(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	testID := chi.URLParam(r, "testId")
	job, ok := s.speedTestOps.get(testID)
	if !ok || job.deviceID != deviceID {
		writeError(w, http.StatusNotFound, "speed_test_not_found", "teste de velocidade não encontrado")
		return
	}
	if speedTestTerminalState(job.state) {
		writeError(w, http.StatusConflict, "speed_test_finished", "o teste de velocidade já terminou")
		return
	}
	markedCancelling := false
	s.speedTestOps.mutate(testID, func(job *speedTestJob) {
		if !speedTestTerminalState(job.state) {
			job.state = "cancelling"
			markedCancelling = true
		}
	})
	if !markedCancelling {
		writeError(w, http.StatusConflict, "speed_test_finished", "o teste de velocidade já terminou")
		return
	}
	if err := s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_SpeedTestCancel{
		SpeedTestCancel: &agentv1.SpeedTestCancel{TestId: testID, Reason: "cancelamento solicitado pelo operador"},
	}}); err != nil {
		s.finishSpeedTest(testID, "failed", "agente desconectado antes do cancelamento")
		writeError(w, http.StatusBadGateway, "agent_unreachable", "agente desconectado antes do cancelamento")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.speed_test_cancel_requested", "device", deviceID, map[string]any{
		"test_id": testID,
	}, requestIP(r))
	snapshot, _ := s.speedTestOps.snapshot(testID)
	writeJSON(w, http.StatusAccepted, map[string]any{"test": snapshot})
}
