//go:build linux

package uninstallprot

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

var errUnsupportedPlatform = errors.New("plataforma sem suporte a desinstalação remota")

// launchPlatformUninstaller dispara a remoção do pacote DEB em unidade
// transitória do systemd com atraso curto. A unidade transitória é essencial:
// o systemd encerra todo o cgroup do serviço quando o prerm para o agente, e
// um simples fork/setsid morreria junto antes de completar a remoção. Sem
// systemd-run disponível, cai no disparo em sessão separada como contingência.
func launchPlatformUninstaller() error {
	uninstallCommand := "sleep 3; dpkg -r dmc-agent >/var/log/dmc-agent-uninstall.log 2>&1"
	if systemdRun, err := exec.LookPath("systemd-run"); err == nil {
		command := exec.Command(systemdRun, "--quiet", "--no-block", "--unit", "dmc-agent-remote-uninstall", "--collect",
			"/bin/sh", "-c", uninstallCommand)
		command.Stdout = nil
		command.Stderr = nil
		if err := command.Start(); err != nil {
			return fmt.Errorf("disparar remoção do pacote pelo systemd-run: %w", err)
		}
		_ = command.Process.Release()
		return nil
	}
	if stat, err := os.Stat(filepath.Join(string(filepath.Separator), "bin", "sh")); err != nil || stat.IsDir() {
		return errors.New("shell do sistema não encontrado para a desinstalação remota")
	}
	command := exec.Command("/bin/sh", "-c", uninstallCommand)
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return fmt.Errorf("disparar remoção do pacote: %w", err)
	}
	_ = command.Process.Release()
	return nil
}
