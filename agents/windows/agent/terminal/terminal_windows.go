//go:build windows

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

	"github.com/UserExistsError/conpty"
	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	"github.com/anducore/anducore-dmc/agents/windows/agent/shellenv"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const (
	minCols = 20
	maxCols = 320
	minRows = 5
	maxRows = 120
)

// Manager mantém as sessões ConPTY ativas do agente Windows.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*session
	inputs   chan inputRequest
}

type inputRequest struct {
	sessionID string
	data      []byte
}

type terminalPTY interface {
	Read([]byte) (int, error)
	Write([]byte) (int, error)
	Close() error
	Resize(width, height int) error
	Wait(context.Context) (uint32, error)
	Pid() int
}

type session struct {
	id         string
	pty        terminalPTY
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

func shellCommandLine(shell string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "", "powershell":
		return `powershell.exe -NoLogo`, nil
	case "cmd":
		return `cmd.exe`, nil
	case "pwsh":
		return `pwsh.exe -NoLogo`, nil
	default:
		return "", fmt.Errorf("shell não suportado: %s", shell)
	}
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

// Open cria um shell real anexado a um ConPTY. Saída, redimensionamento e input
// preservam o protocolo ANSI/VT para que o navegador reproduza o terminal.
func (m *Manager) Open(ctx context.Context, request *agentv1.TerminalOpenRequest, reporter agentcore.TerminalReporter) {
	if request == nil || request.SessionId == "" {
		return
	}
	if len(request.Password) > 0 {
		defer clearBytes(request.Password)
	}
	commandLine, err := shellCommandLine(request.Shell)
	if err != nil {
		_ = reporter.State(request.SessionId, "failed", err.Error(), -1)
		return
	}
	cols, rows := normalizeDimensions(request.Cols, request.Rows)
	var pty terminalPTY
	if strings.TrimSpace(request.Username) == "" {
		pty, err = conpty.Start(commandLine, conpty.ConPtyDimensions(cols, rows), conpty.ConPtyEnv(terminalEnvironment(shellenv.WithDesktopAppInstallerPath(os.Environ()))))
	} else {
		var userPTY *userConPTY
		userPTY, err = createUserConPTY(commandLine, cols, rows, request.Username, request.Domain, request.Password)
		clearBytes(request.Password)
		pty = userPTY
	}
	if err != nil {
		_ = reporter.State(request.SessionId, "failed", fmt.Sprintf("não foi possível abrir o terminal Windows: %v", err), -1)
		return
	}

	active := &session{id: request.SessionId, pty: pty, reporter: reporter, outputDone: make(chan struct{}), done: make(chan struct{})}
	if !m.register(active) {
		_ = pty.Close()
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
	if err := reporter.State(active.id, "open", fmt.Sprintf("terminal aberto (pid %d)", pty.Pid()), 0); err != nil {
		m.closeSession(active, "report_failed", true)
	}
}

func (m *Manager) copyOutput(active *session) {
	defer close(active.outputDone)
	buffer := make([]byte, 8192)
	for {
		count, err := active.pty.Read(buffer)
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
	exitCode, err := active.pty.Wait(context.Background())
	select {
	case <-active.outputDone:
	case <-time.After(500 * time.Millisecond):
	}
	if err != nil {
		m.finishSession(active, "failed", fmt.Sprintf("terminal encerrado: %v", err), -1)
		return
	}
	m.finishSession(active, "exited", "processo do terminal encerrado", int32(exitCode))
}

func terminateProcessTree(pid int) {
	if pid <= 0 {
		return
	}
	command := exec.Command("taskkill.exe", "/PID", fmt.Sprintf("%d", pid), "/T", "/F")
	_ = command.Run()
}

func (m *Manager) closeSession(active *session, reason string, terminate bool) {
	if active == nil {
		return
	}
	if terminate {
		terminateProcessTree(active.pty.Pid())
	}
	active.closeOnce.Do(func() {
		_ = active.pty.Close()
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
		_ = active.pty.Close()
	})
	if m.remove(active.id) == nil {
		return
	}
	active.finalOnce.Do(func() {
		close(active.done)
		_ = active.reporter.State(active.id, state, message, exitCode)
	})
}

// Close encerra uma sessão solicitada pelo servidor.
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

// Input enfileira exatamente os bytes recebidos para o stdin do ConPTY sem
// bloquear o loop de leitura do agente quando um aplicativo demora a consumir
// entrada. A fila única preserva a ordem das teclas e também serve como limite
// de memória/backpressure; se estiver saturada, o fragmento mais recente é
// descartado em vez de bloquear o controle de encerramento da sessão.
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
		written, err := active.pty.Write(data)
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

// Resize aplica imediatamente o novo tamanho do terminal, permitindo que
// aplicativos de tela cheia reordenem seu layout como em um terminal local.
func (m *Manager) Resize(sessionID string, cols, rows uint32) {
	active := m.get(sessionID)
	if active == nil {
		return
	}
	width, height := normalizeDimensions(cols, rows)
	_ = active.pty.Resize(width, height)
}
