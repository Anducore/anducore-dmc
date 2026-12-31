//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	agentupdate "github.com/anducore/anducore-dmc/agents/linux/agent/update"
	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

var linuxUpdateInProgress atomic.Bool

func newPlatformUpdateHandler(cfg agentcore.Config) agentcore.UpdateHandler {
	return func(ctx context.Context, command *agentv1.UpdateAgentCommand, report agentcore.UpdateReporter) {
		runLinuxAgentUpdate(ctx, cfg, command, report)
	}
}

func runLinuxAgentUpdate(ctx context.Context, cfg agentcore.Config, command *agentv1.UpdateAgentCommand, report agentcore.UpdateReporter) {
	if !linuxUpdateInProgress.CompareAndSwap(false, true) {
		_ = report("duplicate", "já existe uma atualização de agente em andamento")
		return
	}
	defer linuxUpdateInProgress.Store(false)

	fail := func(err error) {
		_ = report("failed", err.Error())
	}
	_ = report("validating", "validando pacote de atualização assinado")
	agentArch := agentupdate.NormalizeArch(runtime.GOARCH)
	if command.OsType != "linux" || agentupdate.NormalizeArch(command.Arch) != agentArch || !agentupdate.SupportedArch(agentArch) {
		fail(fmt.Errorf("atualização rejeitada: pacote para plataforma incompatível (%s/%s)", command.OsType, command.Arch))
		return
	}

	updatesDir := "/var/lib/dmc-agent/updates"
	if err := os.MkdirAll(updatesDir, 0o700); err != nil {
		fail(fmt.Errorf("preparar diretório de atualização: %w", err))
		return
	}
	_ = os.Chmod(updatesDir, 0o700)
	packagePath, err := agentcore.DownloadVerifiedUpdate(ctx, cfg, command, updatesDir, version, updatePublicKey)
	if err != nil {
		fail(fmt.Errorf("atualização rejeitada: %w", err))
		return
	}

	scriptPath := filepath.Join(updatesDir, "apply-agent-update.sh")
	logPath := filepath.Join(updatesDir, "apply-agent-update.log")
	script := agentupdate.ApplyScript(packagePath, logPath)
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		fail(fmt.Errorf("preparar instalador de atualização: %w", err))
		return
	}

	unitName := fmt.Sprintf("dmc-agent-update-%d", time.Now().UnixNano())
	_ = report("installing", "iniciando instalação do novo agente em unidade systemd independente")
	process := exec.Command("systemd-run", "--quiet", "--collect", "--unit", unitName, "/bin/sh", scriptPath)
	if output, err := process.CombinedOutput(); err != nil {
		fail(fmt.Errorf("iniciar instalação de atualização: %w: %s", err, string(output)))
		return
	}
}
