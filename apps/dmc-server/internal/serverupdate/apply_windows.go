//go:build windows

package serverupdate

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const detachedProcess = 0x00000008

func StartInstaller(packagePath, logPath string) error {
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	msiexecPath := filepath.Join(systemRoot, "System32", "msiexec.exe")
	command := exec.Command(msiexecPath, "/i", packagePath, "/qn", "/norestart", "/l*v", logPath)
	command.Dir = filepath.Dir(packagePath)
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess}
	if err := command.Start(); err != nil {
		return fmt.Errorf("iniciar instalador MSI do servidor: %w", err)
	}
	if err := command.Process.Release(); err != nil {
		return fmt.Errorf("liberar processo do instalador MSI: %w", err)
	}
	return nil
}
