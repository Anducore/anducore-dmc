package agentcore

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const (
	speedTestDefaultChunkBytes         = 128 * 1024
	speedTestMinimumChunkBytes         = 16 * 1024
	speedTestMaximumChunkBytes         = 256 * 1024
	speedTestDefaultDurationSeconds    = 6
	speedTestMaximumDurationSeconds    = 30
	speedTestDefaultMaxDirectionBytes  = 32 * 1024 * 1024
	speedTestMaximumMaxDirectionBytes  = 256 * 1024 * 1024
	speedTestMillisecondsMinimumUint32 = 1
)

type speedTestRun struct {
	start *agentv1.SpeedTestStart

	mu                sync.Mutex
	cancelled         bool
	cancelReason      string
	downloadBytes     uint64
	downloadStartedAt time.Time
	downloadEndedAt   time.Time
	uploadBytes       uint64
	uploadStartedAt   time.Time
	uploadEndedAt     time.Time
	uploadStarted     bool
	finishOnce        sync.Once
}

type speedTestManager struct {
	writer *clientEnvelopeWriter
	mu     sync.Mutex
	active *speedTestRun
	closed bool
}

func newSpeedTestManager(writer *clientEnvelopeWriter) *speedTestManager {
	return &speedTestManager{writer: writer}
}

func normalizeSpeedTestStart(request *agentv1.SpeedTestStart) *agentv1.SpeedTestStart {
	normalized := &agentv1.SpeedTestStart{
		TestId: request.TestId, ChunkBytes: request.ChunkBytes, DurationSeconds: request.DurationSeconds,
		MaxDirectionBytes: request.MaxDirectionBytes, IncludeDownload: request.IncludeDownload, IncludeUpload: request.IncludeUpload,
	}
	if normalized.ChunkBytes == 0 {
		normalized.ChunkBytes = speedTestDefaultChunkBytes
	}
	if normalized.ChunkBytes < speedTestMinimumChunkBytes {
		normalized.ChunkBytes = speedTestMinimumChunkBytes
	}
	if normalized.ChunkBytes > speedTestMaximumChunkBytes {
		normalized.ChunkBytes = speedTestMaximumChunkBytes
	}
	if normalized.DurationSeconds == 0 {
		normalized.DurationSeconds = speedTestDefaultDurationSeconds
	}
	if normalized.DurationSeconds > speedTestMaximumDurationSeconds {
		normalized.DurationSeconds = speedTestMaximumDurationSeconds
	}
	if normalized.MaxDirectionBytes == 0 {
		normalized.MaxDirectionBytes = speedTestDefaultMaxDirectionBytes
	}
	if normalized.MaxDirectionBytes > speedTestMaximumMaxDirectionBytes {
		normalized.MaxDirectionBytes = speedTestMaximumMaxDirectionBytes
	}
	return normalized
}

func (m *speedTestManager) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

func (m *speedTestManager) activeRun(testID string) *speedTestRun {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil || m.active.start.TestId != testID {
		return nil
	}
	return m.active
}

func (m *speedTestManager) clearActive(run *speedTestRun) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == run {
		m.active = nil
	}
}

func (m *speedTestManager) start(request *agentv1.SpeedTestStart) {
	if request == nil || request.TestId == "" {
		return
	}
	run := &speedTestRun{start: normalizeSpeedTestStart(request)}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if m.active != nil {
		m.mu.Unlock()
		_ = m.writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_SpeedTestResult{
			SpeedTestResult: &agentv1.SpeedTestResult{TestId: request.TestId, State: "failed", Error: "já existe um teste de velocidade ativo neste agente", TimestampMs: time.Now().UnixMilli()},
		}})
		return
	}
	m.active = run
	m.mu.Unlock()
	if err := m.writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_SpeedTestReady{
		SpeedTestReady: &agentv1.SpeedTestReady{TestId: run.start.TestId, TimestampMs: time.Now().UnixMilli()},
	}}); err != nil {
		m.clearActive(run)
	}
}

func (run *speedTestRun) markCancelled(reason string) {
	run.mu.Lock()
	defer run.mu.Unlock()
	if !run.cancelled {
		run.cancelled = true
		run.cancelReason = reason
	}
}

func (run *speedTestRun) cancellation() (bool, string) {
	run.mu.Lock()
	defer run.mu.Unlock()
	return run.cancelled, run.cancelReason
}

func (run *speedTestRun) recordDownloadChunk(chunk *agentv1.SpeedTestDownloadChunk) bool {
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.cancelled {
		return false
	}
	now := time.Now()
	if run.downloadStartedAt.IsZero() {
		run.downloadStartedAt = now
	}
	if len(chunk.Data) > 0 {
		run.downloadBytes += uint64(len(chunk.Data))
		run.downloadEndedAt = now
	}
	if chunk.EndOfTest {
		run.downloadEndedAt = now
		return true
	}
	return false
}

func (run *speedTestRun) markUploadStarted() bool {
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.uploadStarted {
		return false
	}
	run.uploadStarted = true
	run.uploadStartedAt = time.Now()
	return true
}

func (run *speedTestRun) addUploadBytes(count uint64) {
	run.mu.Lock()
	defer run.mu.Unlock()
	run.uploadBytes += count
}

func (run *speedTestRun) markUploadEnded() {
	run.mu.Lock()
	defer run.mu.Unlock()
	run.uploadEndedAt = time.Now()
}

func speedTestDurationMilliseconds(start, end time.Time, bytes uint64) uint32 {
	if start.IsZero() || end.IsZero() || !end.After(start) {
		if bytes > 0 {
			return speedTestMillisecondsMinimumUint32
		}
		return 0
	}
	milliseconds := end.Sub(start).Milliseconds()
	if milliseconds <= 0 && bytes > 0 {
		return speedTestMillisecondsMinimumUint32
	}
	if milliseconds > int64(^uint32(0)) {
		return ^uint32(0)
	}
	return uint32(milliseconds)
}

func (m *speedTestManager) finish(run *speedTestRun, state, message string) {
	run.finishOnce.Do(func() {
		run.mu.Lock()
		now := time.Now()
		downloadEndedAt := run.downloadEndedAt
		if downloadEndedAt.IsZero() && !run.downloadStartedAt.IsZero() {
			downloadEndedAt = now
		}
		uploadEndedAt := run.uploadEndedAt
		if uploadEndedAt.IsZero() && !run.uploadStartedAt.IsZero() {
			uploadEndedAt = now
		}
		result := &agentv1.SpeedTestResult{
			TestId: run.start.TestId, State: state, Error: message, TimestampMs: now.UnixMilli(),
			DownloadBytes: run.downloadBytes, DownloadDurationMs: speedTestDurationMilliseconds(run.downloadStartedAt, downloadEndedAt, run.downloadBytes),
			UploadBytes: run.uploadBytes, UploadDurationMs: speedTestDurationMilliseconds(run.uploadStartedAt, uploadEndedAt, run.uploadBytes),
		}
		run.mu.Unlock()
		if !m.isClosed() {
			_ = m.writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_SpeedTestResult{SpeedTestResult: result}})
		}
		m.clearActive(run)
	})
}

func (m *speedTestManager) downloadChunk(chunk *agentv1.SpeedTestDownloadChunk) {
	if chunk == nil {
		return
	}
	run := m.activeRun(chunk.TestId)
	if run == nil {
		return
	}
	if !run.recordDownloadChunk(chunk) {
		return
	}
	if run.start.IncludeUpload {
		return
	}
	cancelled, reason := run.cancellation()
	if cancelled {
		m.finish(run, "cancelled", reason)
		return
	}
	m.finish(run, "completed", "")
}

func (m *speedTestManager) startUpload(ctx context.Context, control *agentv1.SpeedTestStartUpload) {
	if control == nil {
		return
	}
	run := m.activeRun(control.TestId)
	if run == nil || !run.start.IncludeUpload {
		return
	}
	if cancelled, reason := run.cancellation(); cancelled {
		m.finish(run, "cancelled", reason)
		return
	}
	if !run.markUploadStarted() {
		return
	}
	go m.uploadLoop(ctx, run)
}

func (m *speedTestManager) uploadLoop(ctx context.Context, run *speedTestRun) {
	chunkBytes := int(run.start.ChunkBytes)
	payload := make([]byte, chunkBytes)
	if _, err := rand.Read(payload); err != nil {
		for index := range payload {
			payload[index] = byte(index*31 + 7)
		}
	}
	maxBytes := run.start.MaxDirectionBytes
	deadline := time.Now().Add(time.Duration(run.start.DurationSeconds) * time.Second)
	sequence := uint64(0)
	sent := uint64(0)
	writeFailed := false

	for sent < maxBytes && time.Now().Before(deadline) {
		if ctx.Err() != nil {
			break
		}
		if cancelled, _ := run.cancellation(); cancelled {
			break
		}
		remaining := maxBytes - sent
		size := chunkBytes
		if remaining < uint64(size) {
			size = int(remaining)
		}
		sequence++
		if err := m.writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_SpeedTestUploadChunk{
			SpeedTestUploadChunk: &agentv1.SpeedTestUploadChunk{TestId: run.start.TestId, Sequence: sequence, Data: payload[:size]},
		}}); err != nil {
			writeFailed = true
			break
		}
		sent += uint64(size)
		run.addUploadBytes(uint64(size))
	}

	var endErr error
	if !writeFailed && ctx.Err() == nil && !m.isClosed() {
		sequence++
		endErr = m.writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_SpeedTestUploadChunk{
			SpeedTestUploadChunk: &agentv1.SpeedTestUploadChunk{TestId: run.start.TestId, Sequence: sequence, EndOfTest: true},
		}})
	}
	run.markUploadEnded()
	if writeFailed || endErr != nil {
		m.finish(run, "failed", "falha ao enviar dados de teste ao servidor")
		return
	}
	if cancelled, reason := run.cancellation(); cancelled {
		m.finish(run, "cancelled", reason)
		return
	}
	m.finish(run, "completed", "")
}

func (m *speedTestManager) cancel(cancel *agentv1.SpeedTestCancel) {
	if cancel == nil {
		return
	}
	run := m.activeRun(cancel.TestId)
	if run == nil {
		return
	}
	reason := cancel.Reason
	if reason == "" {
		reason = "cancelamento solicitado pelo servidor"
	}
	run.markCancelled(reason)
	m.finish(run, "cancelled", reason)
}

func (m *speedTestManager) close() {
	m.mu.Lock()
	m.closed = true
	active := m.active
	m.active = nil
	m.mu.Unlock()
	if active != nil {
		active.markCancelled("conexão encerrada")
	}
}
