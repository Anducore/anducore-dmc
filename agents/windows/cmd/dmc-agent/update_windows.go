//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
)

var windowsUpdateInProgress atomic.Bool

func newPlatformUpdateHandler(cfg agentcore.Config) agentcore.UpdateHandler {
	return func(ctx context.Context, command *agentv1.UpdateAgentCommand, report agentcore.UpdateReporter) {
		runWindowsAgentUpdate(ctx, cfg, command, report)
	}
}

func runWindowsAgentUpdate(ctx context.Context, cfg agentcore.Config, command *agentv1.UpdateAgentCommand, report agentcore.UpdateReporter) {
	if !windowsUpdateInProgress.CompareAndSwap(false, true) {
		_ = report("duplicate", "já existe uma atualização de agente em andamento")
		return
	}
	defer windowsUpdateInProgress.Store(false)

	fail := func(err error) {
		_ = report("failed", err.Error())
	}
	_ = report("validating", "validando pacote de atualização assinado")
	// O domínio de atualização esperado deriva do sabor do agente: o legado
	// reporta x64-legacy (via -X main.reportArch) e só aceita pacotes desse
	// domínio; o moderno normaliza amd64→x64. Ver ADR 0007.
	if command.OsType != "windows" || command.Arch != expectedUpdateArch() {
		fail(fmt.Errorf("atualização rejeitada: pacote para plataforma incompatível (%s/%s)", command.OsType, command.Arch))
		return
	}
	updatesRoot := os.Getenv("ProgramData")
	if updatesRoot == "" {
		updatesRoot = os.TempDir()
	}
	updatesDir := filepath.Join(updatesRoot, "Anducore", "DMC", "Agent", "updates")
	packagePath, err := agentcore.DownloadVerifiedUpdate(ctx, cfg, command, updatesDir, version, updatePublicKey)
	if err != nil {
		fail(fmt.Errorf("atualização rejeitada: %w", err))
		return
	}

	scriptPath := filepath.Join(updatesDir, "apply-agent-update.cmd")
	logPath := filepath.Join(updatesDir, "apply-agent-update.log")
	script := "@echo off\r\n" +
		"msiexec /i \"" + packagePath + "\" /qn /l*v \"" + logPath + "\"\r\n" +
		"set RC=%ERRORLEVEL%\r\n" +
		"echo msiexec_exit_code=%RC% >> \"" + logPath + "\"\r\n" +
		"if %RC% NEQ 0 net start DMCAgent >nul 2>&1\r\n" +
		"exit /b %RC%\r\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		fail(fmt.Errorf("preparar instalador de atualização: %w", err))
		return
	}

	_ = report("installing", "iniciando instalação silenciosa do novo agente")
	process := exec.Command("cmd.exe", "/c", scriptPath)
	process.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
	if err := process.Start(); err != nil {
		fail(fmt.Errorf("iniciar instalação de atualização: %w", err))
		return
	}
	_ = process.Process.Release()
}
