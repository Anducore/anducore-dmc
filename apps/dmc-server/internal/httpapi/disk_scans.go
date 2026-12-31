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
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/anducore/anducore-dmc/packages/updatemeta"
)

const (
	minimumDiskScanAgentVersion = "0.2.6"
	diskScanDefaultDepth        = 3
	diskScanMaximumDepth        = 5
	diskScanDefaultEntries      = 100000
	diskScanMaximumEntries      = 250000
	diskScanDefaultChildren     = 24
	diskScanMaximumChildren     = 48
	diskScanMaximumChildrenMin  = 4
	diskScanTimeout             = 20 * time.Minute
	maxDiskScanJobsRetained     = 50
)

type diskScanNode struct {
	Path              string          `json:"path"`
	Name              string          `json:"name"`
	IsDir             bool            `json:"is_dir"`
	SizeBytes         uint64          `json:"size_bytes"`
	FileCount         uint64          `json:"file_count"`
	DirCount          uint64          `json:"dir_count"`
	ErrorCount        uint64          `json:"error_count"`
	Children          []*diskScanNode `json:"children,omitempty"`
	ChildrenTruncated bool            `json:"children_truncated"`
	OtherSizeBytes    uint64          `json:"other_size_bytes"`
	OtherFileCount    uint64          `json:"other_file_count"`
	OtherDirCount     uint64          `json:"other_dir_count"`
	OtherErrorCount   uint64          `json:"other_error_count"`
}

type diskScanJob struct {
	id             string
	deviceID       string
	path           string
	userID         string
	ip             string
	state          string
	errorMessage   string
	currentPath    string
	maxDepth       uint32
	maxEntries     uint32
	maxChildren    uint32
	entriesScanned uint64
	bytesScanned   uint64
	scanErrors     uint64
	totalSizeBytes uint64
	totalFiles     uint64
	totalDirs      uint64
	truncated      bool
	root           *diskScanNode
	createdAt      time.Time
	startedAt      time.Time
	completedAt    time.Time
	done           chan struct{}
}

type diskScanOperations struct {
	mu   sync.Mutex
	jobs map[string]*diskScanJob
}

func newDiskScanOperations() *diskScanOperations {
	return &diskScanOperations{jobs: map[string]*diskScanJob{}}
}

type diskScanSnapshot struct {
	ID             string        `json:"id"`
	DeviceID       string        `json:"device_id"`
	Path           string        `json:"path"`
	State          string        `json:"state"`
	Error          string        `json:"error,omitempty"`
	CurrentPath    string        `json:"current_path,omitempty"`
	MaxDepth       uint32        `json:"max_depth"`
	MaxEntries     uint32        `json:"max_entries"`
	MaxChildren    uint32        `json:"max_children"`
	EntriesScanned uint64        `json:"entries_scanned"`
	BytesScanned   uint64        `json:"bytes_scanned"`
	ScanErrors     uint64        `json:"scan_errors"`
	TotalSizeBytes uint64        `json:"total_size_bytes"`
	TotalFiles     uint64        `json:"total_files"`
	TotalDirs      uint64        `json:"total_dirs"`
	Truncated      bool          `json:"truncated"`
	Root           *diskScanNode `json:"root,omitempty"`
	CreatedAt      int64         `json:"created_at"`
	StartedAt      int64         `json:"started_at"`
	CompletedAt    int64         `json:"completed_at,omitempty"`
}

func snapshotDiskScanJob(job *diskScanJob, includeRoot bool) diskScanSnapshot {
	snapshot := diskScanSnapshot{
		ID: job.id, DeviceID: job.deviceID, Path: job.path, State: job.state, Error: job.errorMessage,
		CurrentPath: job.currentPath, MaxDepth: job.maxDepth, MaxEntries: job.maxEntries, MaxChildren: job.maxChildren,
		EntriesScanned: job.entriesScanned, BytesScanned: job.bytesScanned, ScanErrors: job.scanErrors,
		TotalSizeBytes: job.totalSizeBytes, TotalFiles: job.totalFiles, TotalDirs: job.totalDirs,
		Truncated: job.truncated, CreatedAt: job.createdAt.UnixMilli(), StartedAt: job.startedAt.UnixMilli(),
	}
	if includeRoot {
		snapshot.Root = job.root
	}
	if !job.completedAt.IsZero() {
		snapshot.CompletedAt = job.completedAt.UnixMilli()
	}
	return snapshot
}

func diskScanNodeFromProto(node *agentv1.FileScanNode) *diskScanNode {
	if node == nil {
		return nil
	}
	converted := &diskScanNode{
		Path: node.Path, Name: node.Name, IsDir: node.IsDir, SizeBytes: node.SizeBytes,
		FileCount: node.FileCount, DirCount: node.DirCount, ErrorCount: node.ErrorCount,
		ChildrenTruncated: node.ChildrenTruncated, OtherSizeBytes: node.OtherSizeBytes,
		OtherFileCount: node.OtherFileCount, OtherDirCount: node.OtherDirCount, OtherErrorCount: node.OtherErrorCount,
	}
	if len(node.Children) > 0 {
		converted.Children = make([]*diskScanNode, 0, len(node.Children))
		for _, child := range node.Children {
			converted.Children = append(converted.Children, diskScanNodeFromProto(child))
		}
	}
	return converted
}

func normalizeDiskScanLimits(depth, entries, children uint32) (uint32, uint32, uint32) {
	if depth == 0 {
		depth = diskScanDefaultDepth
	}
	if depth > diskScanMaximumDepth {
		depth = diskScanMaximumDepth
	}
	if entries == 0 {
		entries = diskScanDefaultEntries
	}
	if entries > diskScanMaximumEntries {
		entries = diskScanMaximumEntries
	}
	if children == 0 {
		children = diskScanDefaultChildren
	}
	if children > diskScanMaximumChildren {
		children = diskScanMaximumChildren
	}
	if children < diskScanMaximumChildrenMin {
		children = diskScanMaximumChildrenMin
	}
	return depth, entries, children
}

func agentSupportsDiskScan(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumDiskScanAgentVersion)
	return err == nil && comparison >= 0
}

func validateDiskScanDevice(device storegen.Device) (int, string, string) {
	status, code, message := validateFileOperationDevice(device)
	if code != "" {
		return status, code, message
	}
	if !device.AgentVersion.Valid || !agentSupportsDiskScan(device.AgentVersion.String) {
		return http.StatusConflict, "disk_scan_unsupported", "análise de uso de disco exige agente na versão 0.2.6 ou superior"
	}
	return 0, "", ""
}

func (ops *diskScanOperations) hasActiveScanForDevice(deviceID string) bool {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	for _, job := range ops.jobs {
		if job.deviceID == deviceID && (job.state == "running" || job.state == "cancelling") {
			return true
		}
	}
	return false
}

func (ops *diskScanOperations) pruneLocked() {
	if len(ops.jobs) <= maxDiskScanJobsRetained {
		return
	}
	type candidate struct {
		id          string
		completedAt time.Time
	}
	candidates := make([]candidate, 0, len(ops.jobs))
	for id, job := range ops.jobs {
		if job.state == "running" || job.state == "cancelling" {
			continue
		}
		candidates = append(candidates, candidate{id: id, completedAt: job.completedAt})
	}
	for len(ops.jobs) > maxDiskScanJobsRetained && len(candidates) > 0 {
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

func (ops *diskScanOperations) register(job *diskScanJob) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	for _, existing := range ops.jobs {
		if existing.deviceID == job.deviceID && (existing.state == "running" || existing.state == "cancelling") {
			return errors.New("já existe uma análise de uso de disco ativa para este dispositivo")
		}
	}
	ops.jobs[job.id] = job
	ops.pruneLocked()
	return nil
}

func (ops *diskScanOperations) get(scanID string) (diskScanJob, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	job, ok := ops.jobs[scanID]
	if !ok {
		return diskScanJob{}, false
	}
	return *job, true
}

func (ops *diskScanOperations) snapshot(scanID string, includeRoot bool) (diskScanSnapshot, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	job, ok := ops.jobs[scanID]
	if !ok {
		return diskScanSnapshot{}, false
	}
	return snapshotDiskScanJob(job, includeRoot), true
}

func (ops *diskScanOperations) listForDevice(deviceID string) []diskScanSnapshot {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	snapshots := make([]diskScanSnapshot, 0)
	for _, job := range ops.jobs {
		if job.deviceID == deviceID {
			snapshots = append(snapshots, snapshotDiskScanJob(job, false))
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

func (ops *diskScanOperations) mutate(scanID string, mutate func(*diskScanJob)) bool {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	job := ops.jobs[scanID]
	if job == nil {
		return false
	}
	mutate(job)
	return true
}

func diskScanTerminal(state string) bool {
	return state == "completed" || state == "failed" || state == "cancelled"
}

func (s *Server) auditDiskScanFinished(job *diskScanJob) {
	s.audit(context.Background(), sql.NullString{String: job.userID, Valid: job.userID != ""}, "device.disk_scan_finished", "device", job.deviceID, map[string]any{
		"scan_id": job.id, "path": job.path, "state": job.state, "error": job.errorMessage,
		"entries_scanned": job.entriesScanned, "bytes_scanned": job.bytesScanned, "scan_errors": job.scanErrors,
		"total_size_bytes": job.totalSizeBytes, "total_files": job.totalFiles, "total_dirs": job.totalDirs,
		"truncated": job.truncated,
	}, job.ip)
}

func closeDiskScanDone(job *diskScanJob) {
	if job.done == nil {
		return
	}
	select {
	case <-job.done:
	default:
		close(job.done)
	}
}

func (s *Server) finishDiskScan(scanID, state, message string) bool {
	finished := false
	var finishedJob diskScanJob
	s.diskScanOps.mutate(scanID, func(job *diskScanJob) {
		if diskScanTerminal(job.state) {
			return
		}
		job.state = state
		job.errorMessage = message
		job.completedAt = time.Now()
		closeDiskScanDone(job)
		finished = true
		finishedJob = *job
	})
	if finished {
		s.auditDiskScanFinished(&finishedJob)
	}
	return finished
}

func (s *Server) failDiskScansForDevice(deviceID, message string) {
	type finishedJobCopy struct {
		id   string
		copy diskScanJob
	}
	finished := make([]finishedJobCopy, 0)
	s.diskScanOps.mu.Lock()
	for _, job := range s.diskScanOps.jobs {
		if job.deviceID != deviceID || diskScanTerminal(job.state) {
			continue
		}
		job.state = "failed"
		job.errorMessage = message
		job.completedAt = time.Now()
		closeDiskScanDone(job)
		finished = append(finished, finishedJobCopy{id: job.id, copy: *job})
	}
	s.diskScanOps.mu.Unlock()
	for _, item := range finished {
		s.auditDiskScanFinished(&item.copy)
	}
}

func (s *Server) recordDiskScanProgress(deviceID string, progress *agentv1.FileScanProgress) {
	if progress == nil || strings.TrimSpace(progress.RequestId) == "" {
		return
	}
	s.diskScanOps.mutate(progress.RequestId, func(job *diskScanJob) {
		if job.deviceID != deviceID || diskScanTerminal(job.state) {
			return
		}
		job.currentPath = progress.CurrentPath
		job.entriesScanned = progress.EntriesScanned
		job.bytesScanned = progress.BytesScanned
		job.scanErrors = progress.ErrorCount
	})
}

func (s *Server) completeDiskScanResult(deviceID string, result *agentv1.FileScanResult) {
	if result == nil || strings.TrimSpace(result.RequestId) == "" {
		return
	}
	finished := false
	var finishedJob diskScanJob
	s.diskScanOps.mutate(result.RequestId, func(job *diskScanJob) {
		if job.deviceID != deviceID || diskScanTerminal(job.state) {
			return
		}
		job.entriesScanned = result.EntriesScanned
		job.scanErrors = result.ErrorCount
		job.totalSizeBytes = result.TotalSizeBytes
		job.totalFiles = result.TotalFiles
		job.totalDirs = result.TotalDirs
		job.truncated = result.Truncated
		job.root = diskScanNodeFromProto(result.Root)
		job.completedAt = time.Now()
		switch result.State {
		case "ok":
			job.state = "completed"
			job.errorMessage = ""
		case "cancelled":
			job.state = "cancelled"
			job.errorMessage = result.Error
		default:
			job.state = "failed"
			if result.Error == "" {
				job.errorMessage = "o agente não concluiu a análise de uso de disco"
			} else {
				job.errorMessage = result.Error
			}
		}
		closeDiskScanDone(job)
		finished = true
		finishedJob = *job
	})
	if finished {
		s.auditDiskScanFinished(&finishedJob)
	}
}

func (s *Server) diskScanTimeout(scanID string) {
	job, ok := s.diskScanOps.get(scanID)
	if !ok {
		return
	}
	timer := time.NewTimer(diskScanTimeout)
	select {
	case <-job.done:
		timer.Stop()
		return
	case <-timer.C:
	}
	job, ok = s.diskScanOps.get(scanID)
	if !ok || diskScanTerminal(job.state) {
		return
	}
	_ = s.agents.send(job.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileOperationCancel{
		FileOperationCancel: &agentv1.FileOperationCancel{RequestId: scanID, Reason: "tempo limite da análise de uso de disco excedido"},
	}})
	s.finishDiskScan(scanID, "failed", "a análise de uso de disco excedeu o tempo limite")
}

type createDiskScanBody struct {
	Path        string `json:"path"`
	MaxDepth    uint32 `json:"max_depth"`
	MaxEntries  uint32 `json:"max_entries"`
	MaxChildren uint32 `json:"max_children"`
}

func userCanAccessDiskScan(user storegen.User, job diskScanJob) bool {
	return hasFullAccessRole(user.Role) || user.ID == job.userID
}

func (s *Server) handleCreateDiskScan(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	var body createDiskScanBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Path = strings.TrimSpace(body.Path)
	if !validRequestedFilePath(body.Path) {
		writeError(w, http.StatusBadRequest, "invalid_path", "informe um caminho válido de até 4096 bytes")
		return
	}
	device, status, code, message := s.getValidatedFileDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	if status, code, message := validateDiskScanDevice(device); code != "" {
		writeError(w, status, code, message)
		return
	}
	if status, code, message := s.validateDeviceFileAccessWithUser(r.Context(), current.User, device, body.Path, "read"); code != "" {
		writeError(w, status, code, message)
		return
	}
	maxDepth, maxEntries, maxChildren := normalizeDiskScanLimits(body.MaxDepth, body.MaxEntries, body.MaxChildren)
	scanID, err := auth.NewID("scan")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now()
	job := &diskScanJob{
		id: scanID, deviceID: device.ID, path: body.Path, userID: current.User.ID, ip: requestIP(r),
		state: "running", maxDepth: maxDepth, maxEntries: maxEntries, maxChildren: maxChildren,
		createdAt: now, startedAt: now, done: make(chan struct{}),
	}
	if err := s.diskScanOps.register(job); err != nil {
		writeError(w, http.StatusConflict, "disk_scan_active", err.Error())
		return
	}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileScan{
		FileScan: &agentv1.FileScanRequest{RequestId: scanID, Path: body.Path, MaxDepth: maxDepth, MaxEntries: maxEntries, MaxChildren: maxChildren},
	}}); err != nil {
		s.finishDiskScan(scanID, "failed", "não foi possível entregar a análise ao agente conectado")
		writeError(w, http.StatusBadGateway, "agent_unreachable", "não foi possível entregar a análise ao agente conectado")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.disk_scan_requested", "device", device.ID, map[string]any{
		"scan_id": scanID, "path": body.Path, "max_depth": maxDepth, "max_entries": maxEntries, "max_children": maxChildren,
	}, requestIP(r))
	go s.diskScanTimeout(scanID)
	snapshot, _ := s.diskScanOps.snapshot(scanID, false)
	writeJSON(w, http.StatusAccepted, map[string]any{"scan": snapshot})
}

func (s *Server) handleListDiskScans(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	device, status, code, message := s.getPolicyDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	scans := s.diskScanOps.listForDevice(device.ID)
	if !hasFullAccessRole(current.User.Role) {
		filtered := make([]diskScanSnapshot, 0, len(scans))
		for _, scan := range scans {
			if job, ok := s.diskScanOps.get(scan.ID); ok && job.userID == current.User.ID {
				filtered = append(filtered, scan)
			}
		}
		scans = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"scans": scans})
}

func (s *Server) handleGetDiskScan(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	scanID := chi.URLParam(r, "scanId")
	job, ok := s.diskScanOps.get(scanID)
	if !ok || job.deviceID != deviceID {
		writeError(w, http.StatusNotFound, "disk_scan_not_found", "análise de uso de disco não encontrada")
		return
	}
	if !userCanAccessDiskScan(current.User, job) {
		writeError(w, http.StatusNotFound, "disk_scan_not_found", "análise de uso de disco não encontrada")
		return
	}
	snapshot, _ := s.diskScanOps.snapshot(scanID, true)
	writeJSON(w, http.StatusOK, map[string]any{"scan": snapshot})
}

func (s *Server) handleCancelDiskScan(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	scanID := chi.URLParam(r, "scanId")
	job, ok := s.diskScanOps.get(scanID)
	if !ok || job.deviceID != deviceID {
		writeError(w, http.StatusNotFound, "disk_scan_not_found", "análise de uso de disco não encontrada")
		return
	}
	if !userCanAccessDiskScan(current.User, job) {
		writeError(w, http.StatusNotFound, "disk_scan_not_found", "análise de uso de disco não encontrada")
		return
	}
	if diskScanTerminal(job.state) {
		writeError(w, http.StatusConflict, "disk_scan_finished", "a análise de uso de disco já terminou")
		return
	}
	if err := s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileOperationCancel{
		FileOperationCancel: &agentv1.FileOperationCancel{RequestId: scanID, Reason: "cancelamento solicitado pelo operador"},
	}}); err != nil {
		s.finishDiskScan(scanID, "failed", "agente desconectado antes do cancelamento")
		writeError(w, http.StatusBadGateway, "agent_unreachable", "agente desconectado antes do cancelamento")
		return
	}
	s.diskScanOps.mutate(scanID, func(job *diskScanJob) {
		if !diskScanTerminal(job.state) {
			job.state = "cancelling"
		}
	})
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.disk_scan_cancel_requested", "device", deviceID, map[string]any{
		"scan_id": scanID, "path": job.path,
	}, requestIP(r))
	snapshot, _ := s.diskScanOps.snapshot(scanID, false)
	writeJSON(w, http.StatusAccepted, map[string]any{"scan": snapshot})
}
