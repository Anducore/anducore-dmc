//go:build windows

package commands

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	"github.com/anducore/anducore-dmc/agents/windows/agent/shellenv"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
)

const (
	maxCommandBytes = 8192
	maxOutputBytes  = 256 * 1024
	defaultTimeout  = 30 * time.Second
	maxTimeout      = 5 * time.Minute
)

type limitedBuffer struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(data []byte) (int, error) {
	remaining := b.limit - b.buffer.Len()
	if remaining > 0 {
		if len(data) <= remaining {
			_, _ = b.buffer.Write(data)
		} else {
			_, _ = b.buffer.Write(data[:remaining])
			b.truncated = true
		}
	} else {
		b.truncated = true
	}
	return len(data), nil
}

func commandLine(shell, command string) (string, []string, error) {
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "", "powershell":
		wrapped := "[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; $OutputEncoding=[System.Text.Encoding]::UTF8; " + command
		return "powershell.exe", []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", wrapped}, nil
	case "cmd":
		return "cmd.exe", []string{"/D", "/S", "/C", "chcp 65001>nul & " + command}, nil
	case "pwsh":
		wrapped := "[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; $OutputEncoding=[System.Text.Encoding]::UTF8; " + command
		return "pwsh.exe", []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", wrapped}, nil
	default:
		return "", nil, fmt.Errorf("shell não suportado: %s", shell)
	}
}

func terminateTree(pid int) {
	if pid <= 0 {
		return
	}
	_ = exec.Command("taskkill.exe", "/PID", fmt.Sprintf("%d", pid), "/T", "/F").Run()
}

// Execute executa um comando não interativo com captura limitada, timeout e
// encerramento da árvore de processos quando o tempo expira.
func Execute(ctx context.Context, request *agentv1.ExecuteCommandRequest, report agentcore.ExecuteCommandReporter) {
	started := time.Now()
	result := &agentv1.ExecuteCommandResult{
		CommandId:   request.GetCommandId(),
		State:       "failed",
		ExitCode:    -1,
		TimestampMs: time.Now().UnixMilli(),
	}
	defer func() {
		result.DurationMs = uint32(time.Since(started).Milliseconds())
		_ = report(result)
	}()

	commandText := strings.TrimSpace(request.GetCommand())
	if commandText == "" {
		result.Error = "comando vazio"
		return
	}
	if len(request.GetCommand()) > maxCommandBytes {
		result.Error = fmt.Sprintf("comando excede o limite de %d bytes", maxCommandBytes)
		return
	}
	executable, args, err := commandLine(request.GetShell(), request.GetCommand())
	if err != nil {
		result.Error = err.Error()
		return
	}
	timeout := time.Duration(request.GetTimeoutSeconds()) * time.Second
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if timeout > maxTimeout {
		timeout = maxTimeout
	}

	process := exec.Command(executable, args...)
	process.Env = shellenv.WithDesktopAppInstallerPath(os.Environ())
	process.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	stdout := &limitedBuffer{limit: maxOutputBytes}
	stderr := &limitedBuffer{limit: maxOutputBytes}
	process.Stdout = stdout
	process.Stderr = stderr
	if err := process.Start(); err != nil {
		result.Error = fmt.Sprintf("iniciar comando: %v", err)
		return
	}

	waitResult := make(chan error, 1)
	go func() {
		waitResult <- process.Wait()
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	timedOut := false
	cancelled := false
	var waitErr error
	select {
	case waitErr = <-waitResult:
	case <-timer.C:
		timedOut = true
		terminateTree(process.Process.Pid)
		waitErr = <-waitResult
	case <-ctx.Done():
		cancelled = true
		terminateTree(process.Process.Pid)
		waitErr = <-waitResult
	}

	result.Stdout = append([]byte(nil), stdout.buffer.Bytes()...)
	result.Stderr = append([]byte(nil), stderr.buffer.Bytes()...)
	result.StdoutTruncated = stdout.truncated
	result.StderrTruncated = stderr.truncated
	if process.ProcessState != nil {
		result.ExitCode = int32(process.ProcessState.ExitCode())
	}

	switch {
	case timedOut:
		result.State = "timeout"
		result.Error = fmt.Sprintf("comando excedeu o tempo limite de %s", timeout)
	case cancelled:
		result.State = "failed"
		result.Error = "execução cancelada pela desconexão do agente"
	case waitErr == nil:
		result.State = "completed"
	case errors.As(waitErr, new(*exec.ExitError)):
		result.State = "completed"
		if len(result.Stderr) == 0 {
			result.Error = fmt.Sprintf("comando retornou código %d", result.ExitCode)
		}
	default:
		result.State = "failed"
		result.Error = fmt.Sprintf("aguardar comando: %v", waitErr)
	}
}
