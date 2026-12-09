//go:build windows

package commands

import (
	"context"
	"strings"
	"testing"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func executeForTest(t *testing.T, shell, command string, timeout uint32) *agentv1.ExecuteCommandResult {
	t.Helper()
	results := make(chan *agentv1.ExecuteCommandResult, 1)
	Execute(context.Background(), &agentv1.ExecuteCommandRequest{
		CommandId: "cmd_test", Shell: shell, Command: command, TimeoutSeconds: timeout,
	}, func(result *agentv1.ExecuteCommandResult) error {
		results <- result
		return nil
	})
	select {
	case result := <-results:
		return result
	case <-time.After(10 * time.Second):
		t.Fatal("comando não retornou resultado")
		return nil
	}
}

func TestExecuteCommandCapturesOutput(t *testing.T) {
	result := executeForTest(t, "cmd", "echo DMC_COMMAND_TEST", 10)
	if result.State != "completed" || result.ExitCode != 0 {
		t.Fatalf("resultado inesperado: state=%s exit=%d error=%q stderr=%q", result.State, result.ExitCode, result.Error, result.Stderr)
	}
	if !strings.Contains(string(result.Stdout), "DMC_COMMAND_TEST") {
		t.Fatalf("stdout não contém marcador: %q", result.Stdout)
	}
}

func TestExecuteCommandPreservesExitCode(t *testing.T) {
	result := executeForTest(t, "cmd", "exit 7", 10)
	if result.State != "completed" || result.ExitCode != 7 {
		t.Fatalf("código de saída não preservado: state=%s exit=%d error=%q", result.State, result.ExitCode, result.Error)
	}
}

func TestExecuteCommandTimeout(t *testing.T) {
	result := executeForTest(t, "powershell", "Start-Sleep -Seconds 10", 1)
	if result.State != "timeout" {
		t.Fatalf("timeout esperado, resultado: state=%s exit=%d error=%q", result.State, result.ExitCode, result.Error)
	}
}
