//go:build linux

package devicelock

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const lockMechanismLinux = "loginctl"

type loginctlRunner func(ctx context.Context, name string, args ...string) (string, string, error)

type Controller struct {
	lookPath func(file string) (string, error)
	run      loginctlRunner
}

func NewController() *Controller {
	return &Controller{lookPath: exec.LookPath, run: runLoginctlCommand}
}

func runLoginctlCommand(ctx context.Context, name string, args ...string) (string, string, error) {
	command := exec.CommandContext(ctx, name, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	return stdout.String(), stderr.String(), err
}

func (c *Controller) ApplyDeviceLock(ctx context.Context, request *agentv1.DeviceLockRequest) *agentv1.DeviceLockResult {
	action := strings.ToLower(strings.TrimSpace(request.GetAction()))
	if action != "lock" && action != "unlock" {
		return invalidActionResult(request)
	}
	binary, err := c.lookPath("loginctl")
	if err != nil {
		return resultFor(request, "unsupported", "loginctl não está disponível; esta distribuição não expõe controle legítimo de bloqueio de sessões ao agente", "", lockMechanismLinux, 0, 0)
	}

	operationCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	stdout, stderr, err := c.run(operationCtx, binary, "--no-pager", "list-sessions", "--no-legend")
	if err != nil {
		return resultFor(request, "failed", commandFailure("não foi possível listar sessões do logind", stderr, err), "", lockMechanismLinux, 0, 0)
	}
	sessionIDs := parseLoginctlSessionIDs(stdout)
	if len(sessionIDs) == 0 {
		return resultFor(request, "ok", "", "não havia sessões logind interativas; nenhuma tela precisava ser alterada", lockMechanismLinux, 0, 0)
	}

	lockCapable := make([]string, 0, len(sessionIDs))
	probeFailures := make([]string, 0)
	for _, sessionID := range sessionIDs {
		sessionInfo, sessionStderr, sessionErr := c.run(operationCtx, binary, "--no-pager", "show-session", sessionID)
		if sessionErr != nil {
			probeFailures = append(probeFailures, fmt.Sprintf("sessão %s: %s", sessionID, commandFailure("falha ao inspecionar", sessionStderr, sessionErr)))
			continue
		}
		if parseLoginctlCanLock(sessionInfo) {
			lockCapable = append(lockCapable, sessionID)
		}
	}
	if len(lockCapable) == 0 {
		errorText := "nenhuma sessão encontrada declarou suporte a bloqueio de tela pelo logind"
		if len(probeFailures) > 0 {
			errorText += "; " + compactErrorList(probeFailures)
		}
		return resultFor(request, "unsupported", errorText, "", lockMechanismLinux, uint32(len(sessionIDs)), 0)
	}

	command := "lock-sessions"
	operationName := "bloqueio"
	if action == "unlock" {
		command = "unlock-sessions"
		operationName = "desbloqueio"
	}
	_, stderr, err = c.run(operationCtx, binary, command)
	if err != nil {
		return resultFor(request, "failed", commandFailure("loginctl não concluiu a operação", stderr, err), "", lockMechanismLinux, uint32(len(lockCapable)), 0)
	}
	detail := fmt.Sprintf("sinal de %s enviado pelo logind para até %d sessão(ões) compatível(eis)", operationName, len(lockCapable))
	errorText := ""
	state := "ok"
	if len(probeFailures) > 0 {
		state = "partial"
		errorText = compactErrorList(probeFailures)
	}
	return resultFor(request, state, errorText, detail, lockMechanismLinux, uint32(len(lockCapable)), uint32(len(lockCapable)))
}

func commandFailure(prefix, stderr string, err error) string {
	message := strings.TrimSpace(stderr)
	if message == "" {
		message = err.Error()
	}
	if len([]rune(message)) > 240 {
		message = string([]rune(message)[:240])
	}
	return fmt.Sprintf("%s: %s", prefix, message)
}
