//go:build linux

package terminal

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/creack/pty"
	"github.com/superard/anducore-dmc/agents/linux/agent/procutil"
	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const (
	minCols = 20
	maxCols = 320
	minRows = 5
	maxRows = 120
)

type Manager struct {
	mu       sync.Mutex
	sessions map[string]*session
	inputs   chan inputRequest
}

type inputRequest struct {
	sessionID string
	data      []byte
}

type session struct {
	id         string
	ptyFile    *os.File
	command    *exec.Cmd
	reporter   agentcore.TerminalReporter
	outputDone chan struct{}
	done       chan struct{}
	closeOnce  sync.Once
	finalOnce  sync.Once
	writeMu    sync.Mutex
	outputSeq  atomic.Uint64
}

func NewManager() *Manager {
	manager := &Manager{sessions: map[string]*session{}, inputs: make(chan inputRequest, 256)}
	go manager.writeInputs()
	return manager
}

func normalizeDimensions(cols, rows uint32) (int, int) {
	if cols < minCols {
		cols = minCols
	}
	if cols > maxCols {
		cols = maxCols
	}
	if rows < minRows {
		rows = minRows
	}
	if rows > maxRows {
		rows = maxRows
	}
	return int(cols), int(rows)
}

func shellCommand(shell string) (string, []string, error) {
	normalized := strings.ToLower(strings.TrimSpace(shell))
	if normalized == "" {
		normalized = "bash"
	}
	var args []string
	switch normalized {
	case "bash", "sh", "zsh":
		args = []string{"-i"}
	case "pwsh":
		args = []string{"-NoLogo"}
	default:
		return "", nil, fmt.Errorf("shell não suportado: %s", shell)
	}
	executable, err := exec.LookPath(normalized)
	if err != nil {
		return "", nil, fmt.Errorf("shell %s não encontrado", normalized)
	}
	return executable, args, nil
}

func terminalEnvironment(environment []string) []string {
	overrides := map[string]string{
		"TERM":      "xterm-256color",
		"COLORTERM": "truecolor",
	}
	result := make([]string, 0, len(environment)+len(overrides))
	seen := map[string]bool{}
	for _, item := range environment {
		name, _, found := strings.Cut(item, "=")
		if !found {
			result = append(result, item)
			continue
		}
		upperName := strings.ToUpper(name)
		if value, ok := overrides[upperName]; ok {
			result = append(result, upperName+"="+value)
			seen[upperName] = true
			continue
		}
		result = append(result, item)
	}
	for name, value := range overrides {
		if !seen[name] {
			result = append(result, name+"="+value)
		}
	}
	return result
}

func clearBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

func (m *Manager) register(candidate *session) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.sessions[candidate.id]; exists {
		return false
	}
	m.sessions[candidate.id] = candidate
	return true
}

func (m *Manager) remove(sessionID string) *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := m.sessions[sessionID]
	delete(m.sessions, sessionID)
	return active
}

func (m *Manager) get(sessionID string) *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[sessionID]
}

func (m *Manager) Open(ctx context.Context, request *agentv1.TerminalOpenRequest, reporter agentcore.TerminalReporter) {
	if request == nil || request.SessionId == "" {
		return
	}
	if len(request.Password) > 0 {
		defer clearBytes(request.Password)
	}
	if strings.TrimSpace(request.Username) != "" {
		_ = reporter.State(request.SessionId, "unsupported", "terminal em contexto de usuário ainda não é suportado pelo agente Linux", -1)
		return
	}
	executable, args, err := shellCommand(request.Shell)
	if err != nil {
		_ = reporter.State(request.SessionId, "failed", err.Error(), -1)
		return
	}
	cols, rows := normalizeDimensions(request.Cols, request.Rows)
	command := exec.Command(executable, args...)
	command.Env = terminalEnvironment(os.Environ())
	ptyFile, err := pty.StartWithSize(command, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		_ = reporter.State(request.SessionId, "failed", fmt.Sprintf("não foi possível abrir o terminal Linux: %v", err), -1)
		return
	}

	active := &session{id: request.SessionId, ptyFile: ptyFile, command: command, reporter: reporter, outputDone: make(chan struct{}), done: make(chan struct{})}
	if !m.register(active) {
		_ = ptyFile.Close()
		terminateProcessTree(command.Process.Pid)
		_ = reporter.State(request.SessionId, "failed", "já existe uma sessão de terminal com este identificador", -1)
		return
	}

	go func() {
		select {
		case <-ctx.Done():
			m.closeSession(active, "connection_closed", false)
		case <-active.done:
		}
	}()

	go m.copyOutput(active)
	go m.waitForExit(active)
	if err := reporter.State(active.id, "open", fmt.Sprintf("terminal aberto (pid %d)", command.Process.Pid), 0); err != nil {
		m.closeSession(active, "report_failed", true)
	}
}

func (m *Manager) copyOutput(active *session) {
	defer close(active.outputDone)
	buffer := make([]byte, 8192)
	for {
		count, err := active.ptyFile.Read(buffer)
		if count > 0 {
			chunk := append([]byte(nil), buffer[:count]...)
			if reportErr := active.reporter.Output(active.id, chunk, active.outputSeq.Add(1)); reportErr != nil {
				m.closeSession(active, "report_failed", true)
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (m *Manager) waitForExit(active *session) {
	waitErr := active.command.Wait()
	select {
	case <-active.outputDone:
	case <-time.After(500 * time.Millisecond):
	}
	exitCode := int32(0)
	if active.command.ProcessState != nil {
		exitCode = int32(active.command.ProcessState.ExitCode())
	}
	if waitErr != nil && active.command.ProcessState == nil {
		m.finishSession(active, "failed", fmt.Sprintf("terminal encerrado: %v", waitErr), -1)
		return
	}
	m.finishSession(active, "exited", "processo do terminal encerrado", exitCode)
}

func terminateProcessTree(pid int) {
	procutil.TerminateTree(pid)
}

func (m *Manager) closeSession(active *session, reason string, terminate bool) {
	if active == nil {
		return
	}
	if terminate && active.command.Process != nil {
		terminateProcessTree(active.command.Process.Pid)
	}
	active.closeOnce.Do(func() {
		_ = active.ptyFile.Close()
	})
	if m.remove(active.id) == nil {
		return
	}
	active.finalOnce.Do(func() {
		close(active.done)
		_ = active.reporter.State(active.id, "closed", reason, -1)
	})
}

func (m *Manager) finishSession(active *session, state, message string, exitCode int32) {
	if active == nil {
		return
	}
	active.closeOnce.Do(func() {
		_ = active.ptyFile.Close()
	})
	if m.remove(active.id) == nil {
		return
	}
	active.finalOnce.Do(func() {
		close(active.done)
		_ = active.reporter.State(active.id, state, message, exitCode)
	})
}

func (m *Manager) Close(sessionID, reason string) {
	active := m.get(sessionID)
	if active == nil {
		return
	}
	if reason == "" {
		reason = "closed_by_server"
	}
	m.closeSession(active, reason, true)
}

func (m *Manager) Input(sessionID string, data []byte) {
	if len(data) == 0 {
		return
	}
	request := inputRequest{sessionID: sessionID, data: append([]byte(nil), data...)}
	select {
	case m.inputs <- request:
	default:
	}
}

func (m *Manager) writeInput(active *session, data []byte) bool {
	active.writeMu.Lock()
	defer active.writeMu.Unlock()
	for len(data) > 0 {
		written, err := active.ptyFile.Write(data)
		if err != nil || written == 0 {
			return false
		}
		data = data[written:]
	}
	return true
}

func (m *Manager) writeInputs() {
	for request := range m.inputs {
		active := m.get(request.sessionID)
		if active == nil {
			continue
		}
		if !m.writeInput(active, request.data) {
			m.closeSession(active, "input_failed", true)
		}
	}
}

func (m *Manager) Resize(sessionID string, cols, rows uint32) {
	active := m.get(sessionID)
	if active == nil {
		return
	}
	width, height := normalizeDimensions(cols, rows)
	_ = pty.Setsize(active.ptyFile, &pty.Winsize{Cols: uint16(width), Rows: uint16(height)})
}
