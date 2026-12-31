package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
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
	minimumDesktopCaptureAgentVersion = "0.2.26"
	maxRunningDesktopCapturesGlobal   = 4
	maxRetainedDesktopCaptures        = 16
	desktopCaptureResultRetention     = 2 * time.Minute
	desktopCaptureTimeout             = 155 * time.Second
	maxDesktopCaptureImageBytes       = 3 * 1024 * 1024
	maxDesktopCaptureWarnings         = 6
	maxDesktopCaptureWarningLength    = 180
)

type desktopCaptureOperations struct {
	mu      sync.Mutex
	running map[string]*desktopCaptureOperation
	results map[string]*desktopCaptureOperation
}

type desktopCaptureOperation struct {
	id          string
	deviceID    string
	userID      string
	ip          string
	maxWidth    uint32
	maxHeight   uint32
	jpegQuality uint32
	consentMode string
	createdAt   time.Time
	completedAt time.Time
	result      *agentv1.DesktopCaptureResult
	done        chan struct{}
}

type desktopCaptureRequestBody struct {
	MaxWidth    uint32 `json:"max_width"`
	MaxHeight   uint32 `json:"max_height"`
	JPEGQuality uint32 `json:"jpeg_quality"`
	Method      string `json:"method"`
}

type desktopCaptureSnapshot struct {
	ID                string   `json:"id"`
	DeviceID          string   `json:"device_id"`
	UserID            string   `json:"-"`
	State             string   `json:"state"`
	Error             string   `json:"error,omitempty"`
	Mechanism         string   `json:"mechanism,omitempty"`
	ImageFormat       string   `json:"image_format,omitempty"`
	ImageBytes        int      `json:"image_bytes,omitempty"`
	Width             uint32   `json:"width,omitempty"`
	Height            uint32   `json:"height,omitempty"`
	SourceWidth       uint32   `json:"source_width,omitempty"`
	SourceHeight      uint32   `json:"source_height,omitempty"`
	CaptureDurationMS uint64   `json:"capture_duration_ms,omitempty"`
	EncodeDurationMS  uint64   `json:"encode_duration_ms,omitempty"`
	Warnings          []string `json:"warnings,omitempty"`
	CreatedAt         int64    `json:"created_at"`
	CompletedAt       int64    `json:"completed_at,omitempty"`
}

func newDesktopCaptureOperations() *desktopCaptureOperations {
	return &desktopCaptureOperations{running: map[string]*desktopCaptureOperation{}, results: map[string]*desktopCaptureOperation{}}
}

func agentSupportsDesktopCapture(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumDesktopCaptureAgentVersion)
	return err == nil && comparison >= 0
}

func (ops *desktopCaptureOperations) register(operation *desktopCaptureOperation) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	for _, active := range ops.running {
		if active.deviceID == operation.deviceID {
			return errors.New("já existe uma captura de desktop em andamento para este dispositivo")
		}
	}
	if len(ops.running) >= maxRunningDesktopCapturesGlobal {
		return errors.New("limite global de capturas simultâneas atingido; tente novamente em instantes")
	}
	ops.running[operation.id] = operation
	return nil
}

func (ops *desktopCaptureOperations) remove(operationID string) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	delete(ops.running, operationID)
}

func (ops *desktopCaptureOperations) runningOperation(operationID string) *desktopCaptureOperation {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	return ops.running[operationID]
}

func closeDesktopCaptureDone(operation *desktopCaptureOperation) {
	select {
	case <-operation.done:
	default:
		close(operation.done)
	}
}

func (ops *desktopCaptureOperations) complete(result *agentv1.DesktopCaptureResult) (*desktopCaptureOperation, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	operation := ops.running[result.CaptureId]
	if operation == nil {
		return nil, false
	}
	delete(ops.running, result.CaptureId)
	operation.result = result
	operation.completedAt = time.Now()
	closeDesktopCaptureDone(operation)
	ops.results[operation.id] = operation
	ops.scheduleExpiryLocked(operation)
	ops.purgeExpiredLocked()
	return operation, true
}

func (ops *desktopCaptureOperations) failForDevice(deviceID, message string) []*desktopCaptureOperation {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	failed := make([]*desktopCaptureOperation, 0)
	for id, operation := range ops.running {
		if operation.deviceID != deviceID {
			continue
		}
		delete(ops.running, id)
		operation.result = &agentv1.DesktopCaptureResult{CaptureId: id, State: "failed", Error: message, TimestampMs: time.Now().UnixMilli()}
		operation.completedAt = time.Now()
		closeDesktopCaptureDone(operation)
		ops.results[id] = operation
		ops.scheduleExpiryLocked(operation)
		failed = append(failed, operation)
	}
	ops.purgeExpiredLocked()
	return failed
}

func (ops *desktopCaptureOperations) get(operationID string) (*desktopCaptureOperation, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeExpiredLocked()
	if operation := ops.running[operationID]; operation != nil {
		return operation, true
	}
	if operation := ops.results[operationID]; operation != nil {
		return operation, true
	}
	return nil, false
}

func (ops *desktopCaptureOperations) snapshot(operationID string) (desktopCaptureSnapshot, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeExpiredLocked()
	operation := ops.running[operationID]
	if operation == nil {
		operation = ops.results[operationID]
	}
	if operation == nil {
		return desktopCaptureSnapshot{}, false
	}
	return desktopCaptureSnapshotResponse(operation), true
}

func (ops *desktopCaptureOperations) listForDevice(deviceID, userID string, includeAllUsers bool) []desktopCaptureSnapshot {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeExpiredLocked()
	snapshots := make([]desktopCaptureSnapshot, 0, len(ops.running)+len(ops.results))
	seen := make(map[string]bool, len(ops.running)+len(ops.results))
	for _, operations := range []map[string]*desktopCaptureOperation{ops.running, ops.results} {
		for id, operation := range operations {
			if seen[id] || operation.deviceID != deviceID || (!includeAllUsers && operation.userID != userID) {
				continue
			}
			seen[id] = true
			snapshots = append(snapshots, desktopCaptureSnapshotResponse(operation))
		}
	}
	sort.Slice(snapshots, func(i, j int) bool { return snapshots[i].CreatedAt > snapshots[j].CreatedAt })
	return snapshots
}

func (ops *desktopCaptureOperations) scheduleExpiryLocked(operation *desktopCaptureOperation) {
	time.AfterFunc(desktopCaptureResultRetention, func() {
		ops.mu.Lock()
		defer ops.mu.Unlock()
		if ops.results[operation.id] == operation && time.Since(operation.completedAt) >= desktopCaptureResultRetention {
			delete(ops.results, operation.id)
		}
	})
}

func (ops *desktopCaptureOperations) purgeExpiredLocked() {
	cutoff := time.Now().Add(-desktopCaptureResultRetention)
	for id, operation := range ops.results {
		if operation.completedAt.Before(cutoff) {
			delete(ops.results, id)
		}
	}
	if len(ops.results) <= maxRetainedDesktopCaptures {
		return
	}
	operations := make([]*desktopCaptureOperation, 0, len(ops.results))
	for _, operation := range ops.results {
		operations = append(operations, operation)
	}
	sort.Slice(operations, func(i, j int) bool { return operations[i].completedAt.Before(operations[j].completedAt) })
	for _, operation := range operations[:len(operations)-maxRetainedDesktopCaptures] {
		delete(ops.results, operation.id)
	}
}

type desktopCaptureImageResult struct {
	deviceID string
	userID   string
	state    string
	running  bool
	image    []byte
}

func (ops *desktopCaptureOperations) imageResult(operationID string) (desktopCaptureImageResult, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeExpiredLocked()
	operation := ops.running[operationID]
	if operation == nil {
		operation = ops.results[operationID]
	}
	if operation == nil {
		return desktopCaptureImageResult{}, false
	}
	result := desktopCaptureImageResult{deviceID: operation.deviceID, userID: operation.userID, running: operation.result == nil}
	if operation.result != nil {
		result.state = operation.result.GetState()
		result.image = append([]byte(nil), operation.result.GetImageData()...)
	}
	return result, true
}

func desktopCaptureSnapshotResponse(operation *desktopCaptureOperation) desktopCaptureSnapshot {
	snapshot := desktopCaptureSnapshot{
		ID: operation.id, DeviceID: operation.deviceID, UserID: operation.userID, State: "running", CreatedAt: operation.createdAt.UnixMilli(),
	}
	if operation.result == nil {
		return snapshot
	}
	snapshot.State = operation.result.GetState()
	if snapshot.State == "ok" {
		snapshot.State = "completed"
	}
	snapshot.Error = operation.result.GetError()
	snapshot.Mechanism = operation.result.GetMechanism()
	snapshot.ImageFormat = operation.result.GetImageFormat()
	snapshot.ImageBytes = len(operation.result.GetImageData())
	snapshot.Width = operation.result.GetWidth()
	snapshot.Height = operation.result.GetHeight()
	snapshot.SourceWidth = operation.result.GetSourceWidth()
	snapshot.SourceHeight = operation.result.GetSourceHeight()
	snapshot.CaptureDurationMS = operation.result.GetCaptureDurationMs()
	snapshot.EncodeDurationMS = operation.result.GetEncodeDurationMs()
	snapshot.Warnings = append([]string(nil), operation.result.GetWarnings()...)
	snapshot.CompletedAt = operation.completedAt.UnixMilli()
	return snapshot
}

func sanitizeDesktopCaptureResult(result *agentv1.DesktopCaptureResult) {
	if result == nil {
		return
	}
	switch result.GetState() {
	case "ok", "failed", "unsupported":
	default:
		result.State = "failed"
		if result.GetError() == "" {
			result.Error = "o agente retornou um estado inválido"
		}
	}
	result.Error = cleanLogQueryText(result.GetError(), 500)
	result.Mechanism = cleanLogQueryText(result.GetMechanism(), 100)
	result.ImageFormat = strings.ToLower(cleanLogQueryText(result.GetImageFormat(), 20))
	if len(result.Warnings) > maxDesktopCaptureWarnings {
		result.Warnings = result.Warnings[:maxDesktopCaptureWarnings]
	}
	for index, warning := range result.Warnings {
		result.Warnings[index] = cleanLogQueryText(warning, maxDesktopCaptureWarningLength)
	}
	if result.TimestampMs == 0 {
		result.TimestampMs = time.Now().UnixMilli()
	}
	if result.GetState() != "ok" {
		result.ImageData = nil
		result.ImageFormat = ""
		return
	}
	if result.ImageFormat != "jpeg" || len(result.ImageData) < 4 || len(result.ImageData) > maxDesktopCaptureImageBytes || result.ImageData[0] != 0xff || result.ImageData[1] != 0xd8 {
		result.State = "failed"
		result.Error = "o agente retornou uma imagem inválida ou acima do limite seguro"
		result.ImageData = nil
		result.ImageFormat = ""
		return
	}
	if result.Width == 0 || result.Height == 0 || result.Width > 8192 || result.Height > 8192 || result.SourceWidth == 0 || result.SourceHeight == 0 || result.SourceWidth > 16384 || result.SourceHeight > 16384 {
		result.State = "failed"
		result.Error = "o agente retornou dimensões de captura inválidas"
		result.ImageData = nil
		result.ImageFormat = ""
	}
}

func (s *Server) auditDesktopCaptureFinished(operation *desktopCaptureOperation) {
	if operation == nil || operation.result == nil {
		return
	}
	s.audit(context.Background(), sql.NullString{String: operation.userID, Valid: operation.userID != ""}, "device.desktop_capture_finished", "device", operation.deviceID, map[string]any{
		"capture_id": operation.id, "state": operation.result.GetState(), "error": operation.result.GetError(),
		"mechanism": operation.result.GetMechanism(), "image_bytes": len(operation.result.GetImageData()),
		"width": operation.result.GetWidth(), "height": operation.result.GetHeight(),
		"source_width": operation.result.GetSourceWidth(), "source_height": operation.result.GetSourceHeight(),
		"capture_duration_ms": operation.result.GetCaptureDurationMs(), "encode_duration_ms": operation.result.GetEncodeDurationMs(),
		"duration_ms": time.Since(operation.createdAt).Milliseconds(), "consent_mode": operation.consentMode,
	}, operation.ip)
}

func (s *Server) completeDesktopCapture(deviceID string, result *agentv1.DesktopCaptureResult) {
	if result == nil || strings.TrimSpace(result.CaptureId) == "" {
		return
	}
	running := s.desktopCaptureOps.runningOperation(result.CaptureId)
	if running == nil || running.deviceID != deviceID {
		return
	}
	sanitizeDesktopCaptureResult(result)
	operation, ok := s.desktopCaptureOps.complete(result)
	if !ok {
		return
	}
	s.auditDesktopCaptureFinished(operation)
}

func (s *Server) finishDesktopCapture(operationID, state, message string) bool {
	finished := false
	var finishedOperation *desktopCaptureOperation
	s.desktopCaptureOps.mu.Lock()
	operation := s.desktopCaptureOps.running[operationID]
	if operation != nil {
		delete(s.desktopCaptureOps.running, operationID)
		operation.result = &agentv1.DesktopCaptureResult{CaptureId: operationID, State: state, Error: message, TimestampMs: time.Now().UnixMilli()}
		operation.completedAt = time.Now()
		closeDesktopCaptureDone(operation)
		s.desktopCaptureOps.results[operationID] = operation
		s.desktopCaptureOps.scheduleExpiryLocked(operation)
		finished = true
		finishedOperation = operation
	}
	s.desktopCaptureOps.mu.Unlock()
	if finished {
		s.auditDesktopCaptureFinished(finishedOperation)
	}
	return finished
}

func (s *Server) failDesktopCapturesForDevice(deviceID, message string) {
	for _, operation := range s.desktopCaptureOps.failForDevice(deviceID, message) {
		s.auditDesktopCaptureFinished(operation)
	}
}

func (s *Server) desktopCaptureTimeout(operationID string) {
	timer := time.NewTimer(desktopCaptureTimeout)
	defer timer.Stop()
	operation := s.desktopCaptureOps.runningOperation(operationID)
	if operation == nil {
		return
	}
	select {
	case <-operation.done:
		return
	case <-timer.C:
		s.finishDesktopCapture(operationID, "failed", "o agente não retornou a captura dentro do tempo limite")
	}
}

func normalizeDesktopCaptureOptions(body desktopCaptureRequestBody) (uint32, uint32, uint32, string) {
	maxWidth := body.MaxWidth
	maxHeight := body.MaxHeight
	quality := body.JPEGQuality
	if maxWidth == 0 {
		maxWidth = 1920
	}
	if maxHeight == 0 {
		maxHeight = 1080
	}
	if quality == 0 {
		quality = 75
	}
	if maxWidth < 320 || maxWidth > 4096 || maxHeight < 240 || maxHeight > 4096 {
		return 0, 0, 0, "dimensões máximas devem ficar entre 320x240 e 4096x4096"
	}
	if quality < 45 || quality > 90 {
		return 0, 0, 0, "qualidade JPEG deve ficar entre 45 e 90"
	}
	return maxWidth, maxHeight, quality, ""
}

func (s *Server) desktopCaptureDeviceForUser(ctx context.Context, user storegen.User, deviceID string) (storegen.Device, int, string, string) {
	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return storegen.Device{}, http.StatusNotFound, "device_not_found", "dispositivo não encontrado"
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para captura de desktop", "device_id", deviceID, "error", err)
		return storegen.Device{}, http.StatusInternalServerError, "internal_error", "erro interno"
	}
	if status, code, message := s.validateDeviceRemoteAccess(ctx, user, device, remoteAccessPermissionDesktop); code != "" {
		return storegen.Device{}, status, code, message
	}
	return device, 0, "", ""
}

func (s *Server) handleCreateDesktopCapture(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	var body desktopCaptureRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	maxWidth, maxHeight, quality, validationMessage := normalizeDesktopCaptureOptions(body)
	if validationMessage != "" {
		writeError(w, http.StatusBadRequest, "invalid_capture_options", validationMessage)
		return
	}
	method := strings.ToLower(strings.TrimSpace(body.Method))
	if method == "" {
		method = "auto"
	}
	if !desktopCaptureMethodAllowed(method) {
		writeError(w, http.StatusBadRequest, "invalid_capture_method", "método de captura inválido; use auto ou um dos métodos anunciados pelas capacidades do dispositivo")
		return
	}
	device, status, code, message := s.desktopCaptureDeviceForUser(r.Context(), current.User, deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	if device.Status == "pending" {
		writeError(w, http.StatusForbidden, "device_pending", "dispositivos pendentes não podem receber captura de desktop")
		return
	}
	if device.Status != "online" {
		writeError(w, http.StatusConflict, "device_offline", "o dispositivo precisa estar online para receber a captura")
		return
	}
	osType := strings.ToLower(device.OsType.String)
	if !device.OsType.Valid || (osType != "windows" && osType != "linux") {
		writeError(w, http.StatusConflict, "unsupported_platform", "captura de desktop está disponível apenas para agentes Windows e Linux")
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsDesktopCapture(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "desktop_capture_unsupported", fmt.Sprintf("captura de desktop exige agente na versão %s ou superior", minimumDesktopCaptureAgentVersion))
		return
	}

	captureID, err := auth.NewID("deskcap")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	consentSettings := s.effectiveConsentSettings(r.Context(), device.ID)
	// Snapshot também é acesso remoto: sem consentimento local configurado,
	// vale a mesma permissão unattended das sessões contínuas.
	if status, code, message := s.validateUnattendedRemoteAccess(r.Context(), current.User, device, consentSettings.RemoteAccessConsentMode); code != "" {
		writeError(w, status, code, message)
		return
	}
	operation := &desktopCaptureOperation{
		id: captureID, deviceID: device.ID, userID: current.User.ID, ip: requestIP(r),
		maxWidth: maxWidth, maxHeight: maxHeight, jpegQuality: quality,
		consentMode: consentSettings.RemoteAccessConsentMode,
		createdAt:   time.Now(), done: make(chan struct{}),
	}
	if err := s.desktopCaptureOps.register(operation); err != nil {
		writeError(w, http.StatusTooManyRequests, "too_many_desktop_captures", err.Error())
		return
	}
	request := &agentv1.DesktopCaptureRequest{
		CaptureId: captureID, MaxWidth: maxWidth, MaxHeight: maxHeight, JpegQuality: quality,
		ConsentMode: consentSettings.RemoteAccessConsentMode, ConsentTimeoutSeconds: consentSettings.RemoteAccessConsentTimeoutSeconds,
		RequestedBy: remoteAccessRequesterName(current.User), Method: method,
	}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopCapture{DesktopCapture: request}}); err != nil {
		s.desktopCaptureOps.remove(captureID)
		writeError(w, http.StatusBadGateway, "agent_unreachable", "não foi possível entregar a captura ao agente conectado")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.desktop_capture_requested", "device", device.ID, map[string]any{
		"capture_id": captureID, "max_width": maxWidth, "max_height": maxHeight, "jpeg_quality": quality,
		"consent_mode": consentSettings.RemoteAccessConsentMode, "consent_timeout_seconds": consentSettings.RemoteAccessConsentTimeoutSeconds,
		"method":     method,
		"unattended": consentSettings.RemoteAccessConsentMode == remoteAccessConsentDisabled,
	}, requestIP(r))
	go s.desktopCaptureTimeout(captureID)
	snapshot, _ := s.desktopCaptureOps.snapshot(captureID)
	writeJSON(w, http.StatusAccepted, map[string]any{"capture": snapshot})
}

var desktopCaptureAllowedMethods = map[string]bool{
	"auto": true, "native-x11": true, "gnome-screenshot": true,
	"grim": true, "spectacle": true, "imagemagick": true, "portal-xdg": true,
}

func desktopCaptureMethodAllowed(method string) bool {
	return desktopCaptureAllowedMethods[method]
}

func desktopCaptureVisibleTo(user storegen.User, ownerUserID string) bool {
	return hasFullAccessRole(user.Role) || user.ID == ownerUserID
}

func (s *Server) handleListDesktopCaptures(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	if _, status, code, message := s.desktopCaptureDeviceForUser(r.Context(), current.User, deviceID); code != "" {
		writeError(w, status, code, message)
		return
	}
	captures := s.desktopCaptureOps.listForDevice(deviceID, current.User.ID, hasFullAccessRole(current.User.Role))
	writeJSON(w, http.StatusOK, map[string]any{"captures": captures})
}

func (s *Server) handleGetDesktopCapture(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	captureID := chi.URLParam(r, "captureId")
	if _, status, code, message := s.desktopCaptureDeviceForUser(r.Context(), current.User, deviceID); code != "" {
		writeError(w, status, code, message)
		return
	}
	snapshot, ok := s.desktopCaptureOps.snapshot(captureID)
	if !ok || snapshot.DeviceID != deviceID || !desktopCaptureVisibleTo(current.User, snapshot.UserID) {
		writeError(w, http.StatusNotFound, "desktop_capture_not_found", "captura de desktop não encontrada ou expirada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"capture": snapshot})
}

func (s *Server) handleGetDesktopCaptureImage(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	captureID := chi.URLParam(r, "captureId")
	if _, status, code, message := s.desktopCaptureDeviceForUser(r.Context(), current.User, deviceID); code != "" {
		writeError(w, status, code, message)
		return
	}
	imageResult, ok := s.desktopCaptureOps.imageResult(captureID)
	if !ok || imageResult.deviceID != deviceID || !desktopCaptureVisibleTo(current.User, imageResult.userID) {
		writeError(w, http.StatusNotFound, "desktop_capture_not_found", "captura de desktop não encontrada ou expirada")
		return
	}
	if imageResult.running {
		writeError(w, http.StatusConflict, "desktop_capture_running", "a captura ainda está em andamento")
		return
	}
	if imageResult.state != "ok" || len(imageResult.image) == 0 {
		writeError(w, http.StatusConflict, "desktop_capture_unavailable", "a captura não produziu uma imagem disponível")
		return
	}
	imageData := imageResult.image
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.desktop_capture_image_accessed", "device", deviceID, map[string]any{
		"capture_id": captureID, "image_bytes": len(imageData), "owner_user_id": imageResult.userID,
	}, requestIP(r))
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(imageData)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(imageData)
}
