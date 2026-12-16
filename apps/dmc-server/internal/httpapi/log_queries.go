package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/updatemeta"
)

const (
	minimumLogQueryAgentVersion   = "0.2.18"
	maxLogQueryEntries            = 200
	defaultLogQueryEntries        = 100
	logQueryScanBudget            = 2000
	maxLogQueryMessageCharacters  = 2048
	maxLogQuerySourceCharacters   = 200
	maxLogQueryTextCharacters     = 300
	maxLogQueryChannels           = 8
	maxLogQueryChannelCharacters  = 160
	maxRunningLogQueriesPerDevice = 2
	maxRunningLogQueriesGlobal    = 12
	logQueryResultRetention       = 10 * time.Minute
	logQueryTimeout               = 25 * time.Second
	logQueryDefaultWindow         = 24 * time.Hour
	logQueryMaximumWindow         = 7 * 24 * time.Hour
)

var allowedLogQuerySeverities = map[string]bool{
	"critical": true, "error": true, "warning": true, "information": true, "verbose": true,
}

type logQueryOperations struct {
	mu      sync.Mutex
	running map[string]*logQueryOperation
	results map[string]*logQueryOperation
}

type logQueryOperation struct {
	id          string
	deviceID    string
	userID      string
	ip          string
	sinceMS     int64
	untilMS     int64
	channels    []string
	severities  []string
	sourceLen   int
	textLen     int
	maxEntries  uint32
	scanBudget  uint32
	createdAt   time.Time
	completedAt time.Time
	result      *agentv1.LogQueryResult
	done        chan struct{}
}

type logQueryRequestBody struct {
	SinceMS    int64    `json:"since_ms"`
	UntilMS    int64    `json:"until_ms"`
	Channels   []string `json:"channels"`
	Severities []string `json:"severities"`
	Source     string   `json:"source"`
	Text       string   `json:"text"`
	MaxEntries uint32   `json:"max_entries"`
}

type logQueryFiltersResponse struct {
	SinceMS    int64    `json:"since_ms"`
	UntilMS    int64    `json:"until_ms"`
	Channels   []string `json:"channels"`
	Severities []string `json:"severities"`
	Source     string   `json:"source,omitempty"`
	Text       string   `json:"text,omitempty"`
	MaxEntries uint32   `json:"max_entries"`
}

type logQueryEntryResponse struct {
	Channel     string `json:"channel"`
	Source      string `json:"source"`
	Severity    string `json:"severity"`
	TimestampMS int64  `json:"timestamp_ms"`
	Message     string `json:"message"`
	EventID     string `json:"event_id,omitempty"`
	Category    string `json:"category,omitempty"`
	Computer    string `json:"computer,omitempty"`
	RecordID    string `json:"record_id,omitempty"`
	ProcessID   string `json:"process_id,omitempty"`
}

type logQuerySnapshot struct {
	ID             string                  `json:"id"`
	DeviceID       string                  `json:"device_id"`
	State          string                  `json:"state"`
	Error          string                  `json:"error,omitempty"`
	Filters        logQueryFiltersResponse `json:"filters"`
	Entries        []logQueryEntryResponse `json:"entries,omitempty"`
	Truncated      bool                    `json:"truncated"`
	ScannedEntries uint64                  `json:"scanned_entries"`
	Warnings       []string                `json:"warnings,omitempty"`
	CreatedAt      int64                   `json:"created_at"`
	CompletedAt    int64                   `json:"completed_at,omitempty"`
}

func newLogQueryOperations() *logQueryOperations {
	return &logQueryOperations{running: map[string]*logQueryOperation{}, results: map[string]*logQueryOperation{}}
}

func agentSupportsLogQueries(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumLogQueryAgentVersion)
	return err == nil && comparison >= 0
}

func (ops *logQueryOperations) register(query *logQueryOperation) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	deviceCount := 0
	for _, active := range ops.running {
		if active.deviceID == query.deviceID {
			deviceCount++
		}
	}
	if deviceCount >= maxRunningLogQueriesPerDevice {
		return errors.New("limite de consultas de log simultâneas atingido para este dispositivo")
	}
	if len(ops.running) >= maxRunningLogQueriesGlobal {
		return errors.New("limite global de consultas de log simultâneas atingido; tente novamente em instantes")
	}
	ops.running[query.id] = query
	return nil
}

func (ops *logQueryOperations) remove(queryID string) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	delete(ops.running, queryID)
}

func (ops *logQueryOperations) runningQuery(queryID string) *logQueryOperation {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	return ops.running[queryID]
}

func closeLogQueryDone(query *logQueryOperation) {
	select {
	case <-query.done:
	default:
		close(query.done)
	}
}

func (ops *logQueryOperations) complete(result *agentv1.LogQueryResult) (*logQueryOperation, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	query := ops.running[result.RequestId]
	if query == nil {
		return nil, false
	}
	delete(ops.running, result.RequestId)
	query.result = result
	query.completedAt = time.Now()
	closeLogQueryDone(query)
	ops.results[query.id] = query
	ops.scheduleExpiryLocked(query)
	ops.purgeExpiredLocked()
	return query, true
}

func (ops *logQueryOperations) failForDevice(deviceID, message string) []*logQueryOperation {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	failed := make([]*logQueryOperation, 0)
	for id, query := range ops.running {
		if query.deviceID != deviceID {
			continue
		}
		delete(ops.running, id)
		query.result = &agentv1.LogQueryResult{RequestId: id, State: "failed", Error: message, TimestampMs: time.Now().UnixMilli()}
		query.completedAt = time.Now()
		closeLogQueryDone(query)
		ops.results[id] = query
		ops.scheduleExpiryLocked(query)
		failed = append(failed, query)
	}
	ops.purgeExpiredLocked()
	return failed
}

func (ops *logQueryOperations) get(queryID string) (*logQueryOperation, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeExpiredLocked()
	if query := ops.running[queryID]; query != nil {
		return query, true
	}
	if query := ops.results[queryID]; query != nil {
		return query, true
	}
	return nil, false
}

func (ops *logQueryOperations) snapshot(queryID string, includeEntries bool) (logQuerySnapshot, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeExpiredLocked()
	query := ops.running[queryID]
	if query == nil {
		query = ops.results[queryID]
	}
	if query == nil {
		return logQuerySnapshot{}, false
	}
	return logQuerySnapshotResponse(query, includeEntries), true
}

func (ops *logQueryOperations) listSnapshotsForDevice(deviceID string) []logQuerySnapshot {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeExpiredLocked()
	queries := make([]*logQueryOperation, 0)
	for _, query := range ops.running {
		if query.deviceID == deviceID {
			queries = append(queries, query)
		}
	}
	for _, query := range ops.results {
		if query.deviceID == deviceID {
			queries = append(queries, query)
		}
	}
	sort.Slice(queries, func(i, j int) bool { return queries[i].createdAt.After(queries[j].createdAt) })
	snapshots := make([]logQuerySnapshot, 0, len(queries))
	for _, query := range queries {
		snapshots = append(snapshots, logQuerySnapshotResponse(query, false))
	}
	return snapshots
}

func (ops *logQueryOperations) scheduleExpiryLocked(query *logQueryOperation) {
	time.AfterFunc(logQueryResultRetention, func() {
		ops.mu.Lock()
		defer ops.mu.Unlock()
		if ops.results[query.id] == query && time.Since(query.completedAt) >= logQueryResultRetention {
			delete(ops.results, query.id)
		}
	})
}

func (ops *logQueryOperations) purgeExpiredLocked() {
	cutoff := time.Now().Add(-logQueryResultRetention)
	for id, query := range ops.results {
		if query.completedAt.Before(cutoff) {
			delete(ops.results, id)
		}
	}
}

func cleanLogQueryText(value string, maxCharacters int) string {
	var builder strings.Builder
	builder.Grow(len(value))
	for _, character := range value {
		if character == '\n' || character == '\r' || character == '\t' {
			builder.WriteRune(character)
			continue
		}
		if unicode.IsControl(character) || unicode.Is(unicode.Cf, character) {
			continue
		}
		builder.WriteRune(character)
	}
	value = strings.TrimSpace(builder.String())
	if utf8.RuneCountInString(value) <= maxCharacters {
		return value
	}
	return string([]rune(value)[:maxCharacters])
}

func normalizeLogQueryChannels(channels []string, osType string) ([]string, string) {
	if len(channels) == 0 {
		if osType == "windows" {
			return []string{"Application", "System"}, ""
		}
		return []string{"journal"}, ""
	}
	if len(channels) > maxLogQueryChannels {
		return nil, "too_many_channels"
	}
	result := make([]string, 0, len(channels))
	seen := map[string]bool{}
	for _, channel := range channels {
		channel = cleanLogQueryText(channel, maxLogQueryChannelCharacters)
		if channel == "" || strings.ContainsAny(channel, "\r\n") {
			return nil, "invalid_channel"
		}
		key := strings.ToLower(channel)
		if !seen[key] {
			seen[key] = true
			result = append(result, channel)
		}
	}
	if len(result) == 0 {
		return nil, "invalid_channel"
	}
	return result, ""
}

func normalizeLogQuerySeverities(severities []string) ([]string, bool) {
	result := make([]string, 0, len(severities))
	seen := map[string]bool{}
	for _, severity := range severities {
		normalized := strings.ToLower(strings.TrimSpace(severity))
		if !allowedLogQuerySeverities[normalized] {
			return nil, false
		}
		if !seen[normalized] {
			seen[normalized] = true
			result = append(result, normalized)
		}
	}
	sort.Strings(result)
	return result, true
}

func normalizeLogQueryTimeRange(sinceMS, untilMS int64) (int64, int64, bool) {
	nowMS := time.Now().UnixMilli()
	if untilMS == 0 {
		untilMS = nowMS
	}
	if untilMS < 0 || sinceMS < 0 {
		return 0, 0, false
	}
	if untilMS > nowMS+60_000 {
		untilMS = nowMS
	}
	if sinceMS == 0 {
		sinceMS = time.UnixMilli(untilMS).Add(-logQueryDefaultWindow).UnixMilli()
	}
	if sinceMS >= untilMS {
		return 0, 0, false
	}
	if time.UnixMilli(untilMS).Sub(time.UnixMilli(sinceMS)) > logQueryMaximumWindow {
		return 0, 0, false
	}
	return sinceMS, untilMS, true
}

func logQueryEntryFromProto(entry *agentv1.LogEntry) logQueryEntryResponse {
	return logQueryEntryResponse{
		Channel:     cleanLogQueryText(entry.GetChannel(), 160),
		Source:      cleanLogQueryText(entry.GetSource(), 240),
		Severity:    cleanLogQueryText(entry.GetSeverity(), 32),
		TimestampMS: entry.GetTimestampMs(),
		Message:     cleanLogQueryText(entry.GetMessage(), maxLogQueryMessageCharacters),
		EventID:     cleanLogQueryText(entry.GetEventId(), 80),
		Category:    cleanLogQueryText(entry.GetCategory(), 160),
		Computer:    cleanLogQueryText(entry.GetComputer(), 160),
		RecordID:    cleanLogQueryText(entry.GetRecordId(), 240),
		ProcessID:   cleanLogQueryText(entry.GetProcessId(), 40),
	}
}

func logQuerySnapshotResponse(query *logQueryOperation, includeEntries bool) logQuerySnapshot {
	snapshot := logQuerySnapshot{
		ID: query.id, DeviceID: query.deviceID, State: "running",
		Filters: logQueryFiltersResponse{
			SinceMS: query.sinceMS, UntilMS: query.untilMS, Channels: append([]string(nil), query.channels...),
			Severities: append([]string(nil), query.severities...), MaxEntries: query.maxEntries,
		},
		CreatedAt: query.createdAt.UnixMilli(),
	}
	if query.result == nil {
		return snapshot
	}
	switch query.result.GetState() {
	case "ok":
		snapshot.State = "completed"
	case "unsupported":
		snapshot.State = "unsupported"
	default:
		snapshot.State = "failed"
	}
	snapshot.Error = query.result.GetError()
	snapshot.Truncated = query.result.GetTruncated()
	snapshot.ScannedEntries = query.result.GetScannedEntries()
	snapshot.Warnings = append([]string(nil), query.result.GetWarnings()...)
	if !query.completedAt.IsZero() {
		snapshot.CompletedAt = query.completedAt.UnixMilli()
	}
	if includeEntries {
		entries := query.result.GetEntries()
		snapshot.Entries = make([]logQueryEntryResponse, 0, len(entries))
		for _, entry := range entries {
			snapshot.Entries = append(snapshot.Entries, logQueryEntryFromProto(entry))
		}
	}
	return snapshot
}

func logQueryAuditFilterDetails(query *logQueryOperation) map[string]any {
	return map[string]any{
		"query_id": query.id, "since_ms": query.sinceMS, "until_ms": query.untilMS,
		"channels": query.channels, "severities": query.severities, "max_entries": query.maxEntries,
		"source_filter_length": query.sourceLen, "text_filter_length": query.textLen,
		"scan_budget": query.scanBudget,
	}
}

func (s *Server) auditLogQueryFinished(query *logQueryOperation) {
	state := "failed"
	entriesCount := 0
	scannedEntries := uint64(0)
	truncated := false
	errorMessage := ""
	if query.result != nil {
		state = query.result.GetState()
		entriesCount = len(query.result.GetEntries())
		scannedEntries = query.result.GetScannedEntries()
		truncated = query.result.GetTruncated()
		errorMessage = query.result.GetError()
	}
	details := logQueryAuditFilterDetails(query)
	details["state"] = state
	details["entries_returned"] = entriesCount
	details["scanned_entries"] = scannedEntries
	details["truncated"] = truncated
	details["error"] = errorMessage
	details["duration_ms"] = time.Since(query.createdAt).Milliseconds()
	s.audit(context.Background(), sql.NullString{String: query.userID, Valid: query.userID != ""}, "device.log_query_finished", "device", query.deviceID, details, query.ip)
}

func sanitizeLogQueryResult(result *agentv1.LogQueryResult, maxEntries uint32) {
	if result == nil {
		return
	}
	if len(result.Entries) > int(maxEntries) {
		result.Entries = result.Entries[:maxEntries]
		result.Truncated = true
	}
	for _, entry := range result.Entries {
		entry.Message = cleanLogQueryText(entry.GetMessage(), maxLogQueryMessageCharacters)
		entry.Channel = cleanLogQueryText(entry.GetChannel(), 160)
		entry.Source = cleanLogQueryText(entry.GetSource(), 240)
		entry.Category = cleanLogQueryText(entry.GetCategory(), 160)
		entry.Computer = cleanLogQueryText(entry.GetComputer(), 160)
		entry.EventId = cleanLogQueryText(entry.GetEventId(), 80)
		entry.RecordId = cleanLogQueryText(entry.GetRecordId(), 240)
		entry.ProcessId = cleanLogQueryText(entry.GetProcessId(), 40)
	}
	if len(result.Warnings) > 8 {
		result.Warnings = result.Warnings[:8]
	}
	for index, warning := range result.Warnings {
		result.Warnings[index] = cleanLogQueryText(warning, 240)
	}
}

func (s *Server) completeLogQuery(deviceID string, result *agentv1.LogQueryResult) {
	if result == nil || strings.TrimSpace(result.RequestId) == "" {
		return
	}
	running := s.logQueryOps.runningQuery(result.RequestId)
	if running == nil || running.deviceID != deviceID {
		return
	}
	sanitizeLogQueryResult(result, running.maxEntries)
	query, ok := s.logQueryOps.complete(result)
	if !ok {
		return
	}
	s.auditLogQueryFinished(query)
}

func (s *Server) finishLogQuery(queryID, state, message string) bool {
	finished := false
	var finishedQuery *logQueryOperation
	s.logQueryOps.mu.Lock()
	query := s.logQueryOps.running[queryID]
	if query != nil {
		delete(s.logQueryOps.running, queryID)
		query.result = &agentv1.LogQueryResult{RequestId: queryID, State: state, Error: message, TimestampMs: time.Now().UnixMilli()}
		query.completedAt = time.Now()
		closeLogQueryDone(query)
		s.logQueryOps.results[queryID] = query
		s.logQueryOps.scheduleExpiryLocked(query)
		finished = true
		finishedQuery = query
	}
	s.logQueryOps.mu.Unlock()
	if finished {
		s.auditLogQueryFinished(finishedQuery)
	}
	return finished
}

func (s *Server) failLogQueriesForDevice(deviceID, message string) {
	for _, query := range s.logQueryOps.failForDevice(deviceID, message) {
		s.auditLogQueryFinished(query)
	}
}

func (s *Server) logQueryTimeout(queryID string) {
	query, ok := s.logQueryOps.get(queryID)
	if !ok {
		return
	}
	timer := time.NewTimer(logQueryTimeout)
	select {
	case <-query.done:
		timer.Stop()
		return
	case <-timer.C:
	}
	s.finishLogQuery(queryID, "failed", "a consulta de logs excedeu o tempo limite")
}

func (s *Server) handleCreateLogQuery(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	var body logQueryRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para consulta de logs", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if device.Status == "pending" {
		writeError(w, http.StatusForbidden, "device_pending", "dispositivos pendentes não podem ser consultados")
		return
	}
	if device.Status != "online" {
		writeError(w, http.StatusConflict, "device_offline", "o dispositivo precisa estar online para consultar logs")
		return
	}
	osType := strings.ToLower(device.OsType.String)
	if !device.OsType.Valid || (osType != "windows" && osType != "linux") {
		writeError(w, http.StatusConflict, "unsupported_platform", "consulta remota de logs está disponível apenas para agentes Windows e Linux")
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsLogQueries(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "log_query_unsupported", "consulta remota de logs exige agente na versão 0.2.18 ou superior")
		return
	}

	channels, channelError := normalizeLogQueryChannels(body.Channels, osType)
	if channelError == "too_many_channels" {
		writeError(w, http.StatusBadRequest, "too_many_channels", "informe no máximo 8 canais de log por consulta")
		return
	}
	if channelError != "" {
		writeError(w, http.StatusBadRequest, "invalid_channel", "canal de log inválido")
		return
	}
	severities, validSeverities := normalizeLogQuerySeverities(body.Severities)
	if !validSeverities {
		writeError(w, http.StatusBadRequest, "invalid_severity", "severidade deve ser critical, error, warning, information ou verbose")
		return
	}
	sinceMS, untilMS, validRange := normalizeLogQueryTimeRange(body.SinceMS, body.UntilMS)
	if !validRange {
		writeError(w, http.StatusBadRequest, "invalid_time_range", "período inválido; use início anterior ao fim e intervalo máximo de 7 dias")
		return
	}
	source := cleanLogQueryText(body.Source, maxLogQuerySourceCharacters)
	if utf8.RuneCountInString(strings.TrimSpace(body.Source)) > maxLogQuerySourceCharacters {
		writeError(w, http.StatusBadRequest, "source_filter_too_large", "filtro de fonte excede 200 caracteres")
		return
	}
	text := cleanLogQueryText(body.Text, maxLogQueryTextCharacters)
	if utf8.RuneCountInString(strings.TrimSpace(body.Text)) > maxLogQueryTextCharacters {
		writeError(w, http.StatusBadRequest, "text_filter_too_large", "filtro de texto excede 300 caracteres")
		return
	}
	maxEntries := body.MaxEntries
	if maxEntries == 0 {
		maxEntries = defaultLogQueryEntries
	}
	if maxEntries > maxLogQueryEntries {
		maxEntries = maxLogQueryEntries
	}

	queryID, err := auth.NewID("logq")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	query := &logQueryOperation{
		id: queryID, deviceID: device.ID, userID: current.User.ID, ip: requestIP(r),
		sinceMS: sinceMS, untilMS: untilMS, channels: channels, severities: severities,
		sourceLen: utf8.RuneCountInString(source), textLen: utf8.RuneCountInString(text), maxEntries: maxEntries, scanBudget: logQueryScanBudget,
		createdAt: time.Now(), done: make(chan struct{}),
	}
	if err := s.logQueryOps.register(query); err != nil {
		writeError(w, http.StatusTooManyRequests, "too_many_log_queries", err.Error())
		return
	}
	request := &agentv1.LogQueryRequest{
		RequestId: queryID, SinceMs: sinceMS, UntilMs: untilMS, Channels: channels, Severities: severities,
		SourceContains: source, TextContains: text, MaxEntries: maxEntries, ScanBudget: logQueryScanBudget,
	}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_LogQuery{LogQuery: request}}); err != nil {
		s.logQueryOps.remove(queryID)
		writeError(w, http.StatusBadGateway, "agent_unreachable", "não foi possível entregar a consulta ao agente conectado")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.log_query_requested", "device", device.ID, logQueryAuditFilterDetails(query), requestIP(r))
	go s.logQueryTimeout(queryID)
	snapshot, _ := s.logQueryOps.snapshot(queryID, false)
	writeJSON(w, http.StatusAccepted, map[string]any{"query": snapshot})
}

func (s *Server) handleGetLogQuery(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	queryID := chi.URLParam(r, "queryId")
	snapshot, ok := s.logQueryOps.snapshot(queryID, true)
	if !ok || snapshot.DeviceID != deviceID {
		writeError(w, http.StatusNotFound, "log_query_not_found", "consulta de logs não encontrada ou expirada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"query": snapshot})
}

func (s *Server) handleListLogQueries(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	snapshots := s.logQueryOps.listSnapshotsForDevice(deviceID)
	writeJSON(w, http.StatusOK, map[string]any{"queries": snapshots})
}
