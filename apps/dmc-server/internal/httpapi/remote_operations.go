package httpapi

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/updatemeta"
)

const (
	minimumTerminalAgentVersion            = "0.1.14"
	minimumUserTerminalAgentVersion        = "0.1.17"
	minimumRemoteAccessConsentAgentVersion = "0.2.24"
	maxTerminalInputBytes                  = 64 * 1024
	maxTerminalUsernameBytes               = 320
	maxTerminalDomainBytes                 = 256
	maxTerminalPasswordBytes               = 1024
	maxCommandRequestBytes                 = 8192
	maxRunningCommandsPerDevice            = 8
	maxTerminalsPerDevice                  = 4
	commandResultRetention                 = 10 * time.Minute
)

type remoteOperations struct {
	mu             sync.Mutex
	terminals      map[string]*serverTerminalSession
	commands       map[string]*commandExecution
	commandResults map[string]*commandExecution
	fileRequests   map[string]*fileRequest
	fileTransfers  map[string]*fileTransfer
	browserFiles   map[string]*browserFileTransfer
}

type serverTerminalSession struct {
	id        string
	deviceID  string
	userID    string
	ip        string
	shell     string
	context   string
	username  string
	conn      *websocket.Conn
	writeMu   sync.Mutex
	createdAt time.Time
	closeOnce sync.Once
}

type commandExecution struct {
	id          string
	deviceID    string
	userID      string
	ip          string
	shell       string
	command     string
	createdAt   time.Time
	completedAt time.Time
	result      *agentv1.ExecuteCommandResult
}

func newRemoteOperations() *remoteOperations {
	return &remoteOperations{
		terminals:      map[string]*serverTerminalSession{},
		commands:       map[string]*commandExecution{},
		commandResults: map[string]*commandExecution{},
		fileRequests:   map[string]*fileRequest{},
		fileTransfers:  map[string]*fileTransfer{},
		browserFiles:   map[string]*browserFileTransfer{},
	}
}

func (ops *remoteOperations) registerTerminal(session *serverTerminalSession) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	count := 0
	for _, active := range ops.terminals {
		if active.deviceID == session.deviceID {
			count++
		}
	}
	if count >= maxTerminalsPerDevice {
		return errors.New("limite de terminais simultâneos atingido para este dispositivo")
	}
	ops.terminals[session.id] = session
	return nil
}

func (ops *remoteOperations) terminal(sessionID string) *serverTerminalSession {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	return ops.terminals[sessionID]
}

func (ops *remoteOperations) removeTerminal(sessionID string) *serverTerminalSession {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	session := ops.terminals[sessionID]
	delete(ops.terminals, sessionID)
	return session
}

func (ops *remoteOperations) removeTerminalsForDevice(deviceID string) []*serverTerminalSession {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	removed := make([]*serverTerminalSession, 0)
	for id, session := range ops.terminals {
		if session.deviceID == deviceID {
			removed = append(removed, session)
			delete(ops.terminals, id)
		}
	}
	return removed
}

func (ops *remoteOperations) registerCommand(execution *commandExecution) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	count := 0
	for _, active := range ops.commands {
		if active.deviceID == execution.deviceID {
			count++
		}
	}
	if count >= maxRunningCommandsPerDevice {
		return errors.New("limite de comandos simultâneos atingido para este dispositivo")
	}
	ops.commands[execution.id] = execution
	return nil
}

func (ops *remoteOperations) removeCommand(commandID string) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	delete(ops.commands, commandID)
}

func (ops *remoteOperations) completeCommand(result *agentv1.ExecuteCommandResult) (*commandExecution, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	execution := ops.commands[result.CommandId]
	if execution == nil {
		return nil, false
	}
	delete(ops.commands, result.CommandId)
	execution.result = result
	execution.completedAt = time.Now()
	ops.commandResults[execution.id] = execution
	ops.purgeExpiredCommandResultsLocked()
	return execution, true
}

func (ops *remoteOperations) failCommandsForDevice(deviceID, message string) []*commandExecution {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	failed := make([]*commandExecution, 0)
	for id, execution := range ops.commands {
		if execution.deviceID != deviceID {
			continue
		}
		delete(ops.commands, id)
		execution.result = &agentv1.ExecuteCommandResult{
			CommandId: id, State: "failed", Error: message, ExitCode: -1, TimestampMs: time.Now().UnixMilli(),
		}
		execution.completedAt = time.Now()
		ops.commandResults[id] = execution
		failed = append(failed, execution)
	}
	ops.purgeExpiredCommandResultsLocked()
	return failed
}

func (ops *remoteOperations) getCommand(commandID string) (*commandExecution, bool) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	ops.purgeExpiredCommandResultsLocked()
	if execution := ops.commands[commandID]; execution != nil {
		return execution, false
	}
	if execution := ops.commandResults[commandID]; execution != nil {
		return execution, true
	}
	return nil, false
}

func (ops *remoteOperations) purgeExpiredCommandResultsLocked() {
	cutoff := time.Now().Add(-commandResultRetention)
	for id, execution := range ops.commandResults {
		if execution.completedAt.Before(cutoff) {
			delete(ops.commandResults, id)
		}
	}
}

func writeTerminalMessage(session *serverTerminalSession, message any) error {
	session.writeMu.Lock()
	defer session.writeMu.Unlock()
	_ = session.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return session.conn.WriteJSON(message)
}

func terminalCloseAuditDetails(session *serverTerminalSession, reason string) map[string]any {
	details := map[string]any{
		"session_id": session.id, "reason": reason, "shell": session.shell,
		"context": session.context, "duration_ms": time.Since(session.createdAt).Milliseconds(),
	}
	if session.context == "user" && session.username != "" {
		details["target_username"] = session.username
	}
	return details
}

func (s *Server) closeTerminalSession(sessionID, reason string, notifyAgent bool) {
	session := s.remoteOps.removeTerminal(sessionID)
	if session == nil {
		return
	}
	if notifyAgent {
		_ = s.agents.send(session.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_TerminalClose{
			TerminalClose: &agentv1.TerminalClose{SessionId: sessionID, Reason: reason},
		}})
	}
	session.closeOnce.Do(func() {
		s.audit(context.Background(), sql.NullString{String: session.userID, Valid: true}, "device.terminal_closed", "device", session.deviceID, terminalCloseAuditDetails(session, reason), session.ip)
		_ = session.conn.Close()
	})
}

func (s *Server) closeTerminalsForDevice(deviceID, reason string) {
	for _, session := range s.remoteOps.removeTerminalsForDevice(deviceID) {
		session.closeOnce.Do(func() {
			s.audit(context.Background(), sql.NullString{String: session.userID, Valid: true}, "device.terminal_closed", "device", session.deviceID, terminalCloseAuditDetails(session, reason), session.ip)
			_ = writeTerminalMessage(session, map[string]any{"type": "state", "session_id": session.id, "state": "closed", "message": reason})
			_ = session.conn.Close()
		})
	}
}

func terminalOriginAllowed(r *http.Request, publicURL string) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	if strings.EqualFold(parsed.Host, r.Host) {
		return true
	}
	configured, err := url.Parse(publicURL)
	return err == nil && configured.Host != "" && strings.EqualFold(parsed.Host, configured.Host)
}

func remoteOperationsPlatformSupported(osType string) bool {
	switch strings.ToLower(osType) {
	case "windows", "linux":
		return true
	default:
		return false
	}
}

func defaultShellForOS(osType string) string {
	if strings.ToLower(osType) == "linux" {
		return "bash"
	}
	return "powershell"
}

func terminalShellValidForOS(osType, shell string) bool {
	normalizedShell := strings.ToLower(shell)
	switch strings.ToLower(osType) {
	case "windows":
		switch normalizedShell {
		case "powershell", "cmd", "pwsh":
			return true
		}
	case "linux":
		switch normalizedShell {
		case "bash", "sh", "zsh", "pwsh":
			return true
		}
	}
	return false
}

func queryUint32(r *http.Request, name string, fallback, minimum, maximum uint32) uint32 {
	value, err := strconv.ParseUint(r.URL.Query().Get(name), 10, 32)
	if err != nil || value == 0 {
		return fallback
	}
	result := uint32(value)
	if result < minimum {
		return minimum
	}
	if result > maximum {
		return maximum
	}
	return result
}

func agentSupportsTerminal(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumTerminalAgentVersion)
	return err == nil && comparison >= 0
}

// windowsLegacyFlavor identifica o sabor legado do agente Windows (NT 6.x,
// os_arch=x64-legacy — ver ADR 0007). Recursos que dependem de APIs ausentes
// nessa plataforma, como ConPTY para o terminal remoto, são recusados aqui
// em vez de falhar na sessão do agente.
func windowsLegacyFlavor(device storegen.Device) bool {
	return device.OsType.Valid && strings.EqualFold(device.OsType.String, "windows") &&
		device.OsArch.Valid && strings.EqualFold(strings.TrimSpace(device.OsArch.String), "x64-legacy")
}

// deviceRemotePermissionSupported reporta suporte da PLATAFORMA/sabor do
// agente a cada permissão de acesso remoto — distinto de allowed (RBAC) e
// dos pisos de versão, que o console já sinaliza separadamente. Lacunas
// permanentes do sabor (ex.: terminal no legado) retornam false para que o
// console oculte a entrada em vez de oferecer uma ação fadada a falhar.
func deviceRemotePermissionSupported(device storegen.Device, permission string) bool {
	osType := strings.ToLower(device.OsType.String)
	switch permission {
	case remoteAccessPermissionTerminal:
		return device.OsType.Valid && remoteOperationsPlatformSupported(osType) && !windowsLegacyFlavor(device)
	case remoteAccessPermissionCommand, remoteAccessPermissionDesktop, remoteAccessPermissionDesktopControl:
		return device.OsType.Valid && remoteOperationsPlatformSupported(osType)
	default:
		return true
	}
}

func agentSupportsUserTerminal(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumUserTerminalAgentVersion)
	return err == nil && comparison >= 0
}

func agentSupportsRemoteAccessConsent(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumRemoteAccessConsentAgentVersion)
	return err == nil && comparison >= 0
}

func remoteAccessRequesterName(user storegen.User) string {
	if displayName := strings.TrimSpace(user.DisplayName); displayName != "" {
		return displayName
	}
	return strings.TrimSpace(user.Username)
}

func zeroBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

type terminalIncomingMessage struct {
	Type     string `json:"type"`
	Data     string `json:"data,omitempty"`
	Shell    string `json:"shell,omitempty"`
	Context  string `json:"context,omitempty"`
	Username string `json:"username,omitempty"`
	Domain   string `json:"domain,omitempty"`
	Password string `json:"password,omitempty"`
	Cols     uint32 `json:"cols,omitempty"`
	Rows     uint32 `json:"rows,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

func (s *Server) handleDeviceTerminal(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para terminal", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if status, code, message := s.validateDeviceRemoteAccess(r.Context(), current.User, device, remoteAccessPermissionTerminal); code != "" {
		writeError(w, status, code, message)
		return
	}
	if device.Status == "pending" {
		writeError(w, http.StatusForbidden, "device_pending", "dispositivos pendentes não podem receber terminal remoto")
		return
	}
	if device.Status != "online" {
		writeError(w, http.StatusConflict, "device_offline", "o dispositivo precisa estar online para abrir terminal")
		return
	}
	osType := strings.ToLower(device.OsType.String)
	if !device.OsType.Valid || !remoteOperationsPlatformSupported(osType) {
		writeError(w, http.StatusConflict, "unsupported_platform", "terminal remoto está disponível apenas para agentes Windows e Linux")
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsTerminal(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "terminal_unsupported", "este agente não suporta terminal remoto; atualize o agente para a versão 0.1.14 ou superior")
		return
	}
	if windowsLegacyFlavor(device) {
		writeError(w, http.StatusConflict, "terminal_unsupported", "o agente legado para Windows anterior a 10/Server 2016 (x64-legacy) não oferece terminal remoto — o recurso exige ConPTY, ausente nessa plataforma")
		return
	}
	consentSettings := s.effectiveConsentSettings(r.Context(), device.ID)
	if consentSettings.RemoteAccessConsentMode != remoteAccessConsentDisabled && !agentSupportsRemoteAccessConsent(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "local_consent_unsupported", "indicação/consentimento local exige agente na versão 0.2.24 ou superior; atualize o agente ou desative a política")
		return
	}
	// Consentimento desabilitado = acesso não supervisionado: nenhum usuário
	// local verá a solicitação, então exige a permissão unattended própria.
	if status, code, message := s.validateUnattendedRemoteAccess(r.Context(), current.User, device, consentSettings.RemoteAccessConsentMode); code != "" {
		writeError(w, status, code, message)
		return
	}
	defaultShell := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("shell")))
	if defaultShell == "" {
		defaultShell = defaultShellForOS(osType)
	}
	defaultCols := queryUint32(r, "cols", 100, 20, 320)
	defaultRows := queryUint32(r, "rows", 30, 5, 120)

	upgrader := websocket.Upgrader{
		ReadBufferSize:  8192,
		WriteBufferSize: 8192,
		CheckOrigin: func(request *http.Request) bool {
			return terminalOriginAllowed(request, s.cfg.PublicURL)
		},
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(256 * 1024)

	failOpen := func(code, message string) {
		_ = conn.WriteJSON(map[string]any{"type": "error", "code": code, "message": message})
		_ = conn.Close()
	}

	// Credenciais nunca são aceitas em query string, histórico de navegador ou
	// logs HTTP. O primeiro frame WebSocket é um handshake operacional efêmero
	// que define contexto, shell e credenciais de uso único da sessão.
	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	var openMessage terminalIncomingMessage
	if err := conn.ReadJSON(&openMessage); err != nil {
		_ = conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	if openMessage.Type != "open" {
		failOpen("invalid_open", "o terminal precisa iniciar com uma mensagem de abertura")
		return
	}

	shell := strings.ToLower(strings.TrimSpace(openMessage.Shell))
	if shell == "" {
		shell = defaultShell
	}
	if !terminalShellValidForOS(osType, shell) {
		if osType == "linux" {
			failOpen("invalid_shell", "shell deve ser bash, sh, zsh ou pwsh")
		} else {
			failOpen("invalid_shell", "shell deve ser powershell, cmd ou pwsh")
		}
		return
	}
	contextMode := strings.ToLower(strings.TrimSpace(openMessage.Context))
	if contextMode == "" {
		contextMode = "system"
	}
	if contextMode != "system" && contextMode != "user" {
		failOpen("invalid_context", "contexto deve ser system ou user")
		return
	}
	username := strings.TrimSpace(openMessage.Username)
	domain := strings.TrimSpace(openMessage.Domain)
	password := []byte(openMessage.Password)
	openMessage.Password = ""
	defer zeroBytes(password)
	if contextMode == "user" {
		switch {
		case username == "":
			failOpen("missing_username", "usuário não informado")
			return
		case len(username) > maxTerminalUsernameBytes:
			failOpen("invalid_username", "usuário excede o limite permitido")
			return
		case len(domain) > maxTerminalDomainBytes:
			failOpen("invalid_domain", "domínio excede o limite permitido")
			return
		case len(password) == 0:
			failOpen("missing_password", "senha não informada")
			return
		case len(password) > maxTerminalPasswordBytes:
			failOpen("invalid_password", "senha excede o limite permitido")
			return
		case strings.ContainsAny(username, "\r\n\x00") || strings.ContainsAny(domain, "\r\n\x00"):
			failOpen("invalid_username", "usuário ou domínio contém caracteres inválidos")
			return
		case osType != "windows":
			failOpen("user_terminal_unsupported", "terminal com credenciais de usuário está disponível atualmente apenas no agente Windows")
			return
		case !agentSupportsUserTerminal(device.AgentVersion.String):
			failOpen("user_terminal_unsupported", "terminal com credenciais exige agente na versão 0.1.17 ou superior")
			return
		}
	} else {
		username = ""
		domain = ""
		zeroBytes(password)
		password = nil
	}

	cols := openMessage.Cols
	if cols == 0 {
		cols = defaultCols
	}
	rows := openMessage.Rows
	if rows == 0 {
		rows = defaultRows
	}
	cols = min(max(cols, 20), 320)
	rows = min(max(rows, 5), 120)

	sessionID, err := auth.NewID("term")
	if err != nil {
		zeroBytes(password)
		_ = conn.Close()
		return
	}
	session := &serverTerminalSession{
		id: sessionID, deviceID: device.ID, userID: current.User.ID, ip: requestIP(r), shell: shell,
		context: contextMode, username: username, conn: conn, createdAt: time.Now(),
	}
	if err := s.remoteOps.registerTerminal(session); err != nil {
		zeroBytes(password)
		_ = conn.Close()
		return
	}

	openRequest := &agentv1.TerminalOpenRequest{
		SessionId: sessionID, Shell: shell, Cols: cols, Rows: rows,
		Username: username, Domain: domain, Password: append([]byte(nil), password...),
		ConsentMode: consentSettings.RemoteAccessConsentMode, ConsentTimeoutSeconds: consentSettings.RemoteAccessConsentTimeoutSeconds,
		RequestedBy: remoteAccessRequesterName(current.User),
	}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_TerminalOpen{TerminalOpen: openRequest}}); err != nil {
		zeroBytes(password)
		zeroBytes(openRequest.Password)
		s.remoteOps.removeTerminal(sessionID)
		_ = conn.Close()
		return
	}
	zeroBytes(password)
	zeroBytes(openRequest.Password)
	auditDetails := map[string]any{
		"session_id": sessionID, "shell": shell, "cols": cols, "rows": rows, "context": contextMode,
		"consent_mode": consentSettings.RemoteAccessConsentMode, "consent_timeout_seconds": consentSettings.RemoteAccessConsentTimeoutSeconds,
		"unattended": consentSettings.RemoteAccessConsentMode == remoteAccessConsentDisabled,
	}
	if contextMode == "user" {
		auditDetails["target_username"] = username
		if domain != "" {
			auditDetails["target_domain"] = domain
		}
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.terminal_opened", "device", device.ID, auditDetails, requestIP(r))
	_ = writeTerminalMessage(session, map[string]any{"type": "opening", "session_id": sessionID, "shell": shell, "context": contextMode})

	defer s.closeTerminalSession(sessionID, "browser_disconnected", true)
	for {
		var message terminalIncomingMessage
		if err := conn.ReadJSON(&message); err != nil {
			return
		}
		switch message.Type {
		case "input":
			data, err := base64.StdEncoding.DecodeString(message.Data)
			if err != nil || len(data) == 0 || len(data) > maxTerminalInputBytes {
				continue
			}
			if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_TerminalInput{
				TerminalInput: &agentv1.TerminalInput{SessionId: sessionID, Data: data},
			}}); err != nil {
				return
			}
		case "resize":
			if message.Cols == 0 || message.Rows == 0 {
				continue
			}
			cols = min(max(message.Cols, 20), 320)
			rows = min(max(message.Rows, 5), 120)
			if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_TerminalResize{
				TerminalResize: &agentv1.TerminalResize{SessionId: sessionID, Cols: cols, Rows: rows},
			}}); err != nil {
				return
			}
		case "close":
			return
		}
	}
}

func (s *Server) forwardTerminalOutput(output *agentv1.TerminalOutput) {
	session := s.remoteOps.terminal(output.SessionId)
	if session == nil || len(output.Data) == 0 {
		return
	}
	err := writeTerminalMessage(session, map[string]any{
		"type": "output", "session_id": output.SessionId, "sequence": output.Sequence, "data": base64.StdEncoding.EncodeToString(output.Data),
	})
	if err != nil {
		s.closeTerminalSession(output.SessionId, "browser_write_failed", true)
	}
}

func (s *Server) forwardTerminalState(state *agentv1.TerminalState) {
	session := s.remoteOps.terminal(state.SessionId)
	if session == nil {
		return
	}
	_ = writeTerminalMessage(session, map[string]any{
		"type": "state", "session_id": state.SessionId, "state": state.State, "message": state.Message,
		"exit_code": state.ExitCode, "timestamp_ms": state.TimestampMs,
	})
	switch state.State {
	case "exited", "failed", "closed", "unsupported":
		s.closeTerminalSession(state.SessionId, state.State, false)
	}
}

type executeCommandRequestBody struct {
	Shell          string `json:"shell"`
	Command        string `json:"command"`
	TimeoutSeconds uint32 `json:"timeout_seconds"`
}

func commandResultResponse(execution *commandExecution) map[string]any {
	result := execution.result
	return map[string]any{
		"command_id":       execution.id,
		"status":           result.State,
		"stdout_base64":    base64.StdEncoding.EncodeToString(result.Stdout),
		"stderr_base64":    base64.StdEncoding.EncodeToString(result.Stderr),
		"exit_code":        result.ExitCode,
		"error":            result.Error,
		"duration_ms":      result.DurationMs,
		"timestamp_ms":     result.TimestampMs,
		"stdout_truncated": result.StdoutTruncated,
		"stderr_truncated": result.StderrTruncated,
		"created_at":       execution.createdAt.UnixMilli(),
		"completed_at":     execution.completedAt.UnixMilli(),
	}
}

func (s *Server) handleExecuteCommand(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	var body executeCommandRequestBody
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Shell = strings.ToLower(strings.TrimSpace(body.Shell))
	body.Command = strings.TrimSpace(body.Command)
	if body.Command == "" {
		writeError(w, http.StatusBadRequest, "empty_command", "informe o comando a executar")
		return
	}
	if len(body.Command) > maxCommandRequestBytes {
		writeError(w, http.StatusBadRequest, "command_too_large", fmt.Sprintf("comando excede o limite de %d bytes", maxCommandRequestBytes))
		return
	}
	if body.TimeoutSeconds == 0 {
		body.TimeoutSeconds = 30
	}
	if body.TimeoutSeconds > 300 {
		body.TimeoutSeconds = 300
	}

	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para comando", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if status, code, message := s.validateDeviceRemoteAccess(r.Context(), current.User, device, remoteAccessPermissionCommand); code != "" {
		writeError(w, status, code, message)
		return
	}
	if device.Status == "pending" {
		writeError(w, http.StatusForbidden, "device_pending", "dispositivos pendentes não podem receber comandos")
		return
	}
	if device.Status != "online" {
		writeError(w, http.StatusConflict, "device_offline", "o dispositivo precisa estar online para receber comandos")
		return
	}
	osType := strings.ToLower(device.OsType.String)
	if !device.OsType.Valid || !remoteOperationsPlatformSupported(osType) {
		writeError(w, http.StatusConflict, "unsupported_platform", "execução remota está disponível apenas para agentes Windows e Linux")
		return
	}
	if body.Shell == "" {
		body.Shell = defaultShellForOS(osType)
	}
	if !terminalShellValidForOS(osType, body.Shell) {
		if osType == "linux" {
			writeError(w, http.StatusBadRequest, "invalid_shell", "shell deve ser bash, sh, zsh ou pwsh")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_shell", "shell deve ser powershell, cmd ou pwsh")
		}
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsTerminal(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "commands_unsupported", "este agente não suporta execução remota; atualize o agente para a versão 0.1.14 ou superior")
		return
	}
	consentSettings := s.effectiveConsentSettings(r.Context(), device.ID)
	if consentSettings.RemoteAccessConsentMode != remoteAccessConsentDisabled && !agentSupportsRemoteAccessConsent(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "local_consent_unsupported", "indicação/consentimento local exige agente na versão 0.2.24 ou superior; atualize o agente ou desative a política")
		return
	}
	if status, code, message := s.validateUnattendedRemoteAccess(r.Context(), current.User, device, consentSettings.RemoteAccessConsentMode); code != "" {
		writeError(w, status, code, message)
		return
	}

	commandID, err := auth.NewID("cmd")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	execution := &commandExecution{
		id: commandID, deviceID: device.ID, userID: current.User.ID, ip: requestIP(r), shell: body.Shell, command: body.Command, createdAt: time.Now(),
	}
	if err := s.remoteOps.registerCommand(execution); err != nil {
		writeError(w, http.StatusTooManyRequests, "too_many_commands", err.Error())
		return
	}
	request := &agentv1.ExecuteCommandRequest{
		CommandId: commandID, Shell: body.Shell, Command: body.Command, TimeoutSeconds: body.TimeoutSeconds,
		ConsentMode: consentSettings.RemoteAccessConsentMode, ConsentTimeoutSeconds: consentSettings.RemoteAccessConsentTimeoutSeconds,
		RequestedBy: remoteAccessRequesterName(current.User),
	}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_ExecuteCommand{ExecuteCommand: request}}); err != nil {
		s.remoteOps.removeCommand(commandID)
		writeError(w, http.StatusConflict, "agent_unreachable", "não foi possível entregar o comando ao agente conectado")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.command_requested", "device", device.ID, map[string]any{
		"command_id": commandID, "shell": body.Shell, "timeout_seconds": body.TimeoutSeconds, "command": body.Command,
		"consent_mode": consentSettings.RemoteAccessConsentMode, "consent_timeout_seconds": consentSettings.RemoteAccessConsentTimeoutSeconds,
		"unattended": consentSettings.RemoteAccessConsentMode == remoteAccessConsentDisabled,
	}, requestIP(r))
	writeJSON(w, http.StatusAccepted, map[string]any{
		"command_id": commandID, "status": "running", "created_at": execution.createdAt.UnixMilli(), "timeout_seconds": body.TimeoutSeconds,
	})
}

func (s *Server) handleGetCommandExecution(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	commandID := chi.URLParam(r, "commandId")
	current, _ := currentAuth(r)
	execution, completed := s.remoteOps.getCommand(commandID)
	if execution == nil || execution.deviceID != deviceID {
		writeError(w, http.StatusNotFound, "command_not_found", "execução de comando não encontrada ou expirada")
		return
	}
	if !hasFullAccessRole(current.User.Role) && execution.userID != current.User.ID {
		writeError(w, http.StatusForbidden, "command_forbidden", "você só pode consultar execuções de comando criadas pelo próprio usuário")
		return
	}
	if !completed {
		writeJSON(w, http.StatusOK, map[string]any{
			"command_id": commandID, "status": "running", "created_at": execution.createdAt.UnixMilli(),
		})
		return
	}
	writeJSON(w, http.StatusOK, commandResultResponse(execution))
}

func (s *Server) completeCommandExecution(result *agentv1.ExecuteCommandResult) {
	execution, ok := s.remoteOps.completeCommand(result)
	if !ok {
		return
	}
	s.audit(context.Background(), sql.NullString{String: execution.userID, Valid: true}, "device.command_finished", "device", execution.deviceID, map[string]any{
		"command_id": execution.id, "shell": execution.shell, "state": result.State, "exit_code": result.ExitCode,
		"duration_ms": result.DurationMs, "stdout_truncated": result.StdoutTruncated, "stderr_truncated": result.StderrTruncated,
	}, execution.ip)
}

func (s *Server) failCommandExecutionsForDevice(deviceID, message string) {
	for _, execution := range s.remoteOps.failCommandsForDevice(deviceID, message) {
		s.audit(context.Background(), sql.NullString{String: execution.userID, Valid: true}, "device.command_finished", "device", execution.deviceID, map[string]any{
			"command_id": execution.id, "shell": execution.shell, "state": "failed", "error": message,
		}, execution.ip)
	}
}
