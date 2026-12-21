//go:build windows

package uninstallprot

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

var errUnsupportedPlatform = errors.New("plataforma sem suporte a desinstalação remota")

// findAgentProductCode localiza o código de produto MSI do agente instalado
// na base de desinstalação do Windows. O ProductCode muda a cada build, por
// isso não pode ser embutido no binário.
func findAgentProductCode() (string, error) {
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE|registry.READ|registry.WOW64_64KEY)
	if err != nil {
		return "", fmt.Errorf("abrir base de desinstalação do Windows: %w", err)
	}
	defer root.Close()
	names, err := root.ReadSubKeyNames(-1)
	if err != nil {
		return "", fmt.Errorf("listar produtos instalados: %w", err)
	}
	for _, name := range names {
		subkey, err := registry.OpenKey(root, name, registry.QUERY_VALUE|registry.READ|registry.WOW64_64KEY)
		if err != nil {
			continue
		}
		displayName, _, err := subkey.GetStringValue("DisplayName")
		subkey.Close()
		if err == nil && displayName == "Anducore DMC Agent" {
			return name, nil
		}
	}
	return "", errors.New("registro de instalação do agente não encontrado")
}

// launchPlatformUninstaller dispara `msiexec /x` em linha de comando cmd
// destacada e silenciosa com atraso curto. Processos filhos não morrem com a
// parada do serviço no Windows, então o cmd/miexec sobrevive ao encerramento
// do próprio agente pelo MSI e conclui a remoção.
func launchPlatformUninstaller() error {
	productCode, err := findAgentProductCode()
	if err != nil {
		return err
	}
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	cmdPath := systemRoot + `\System32\cmd.exe`
	args := []string{"/c", "timeout", "/t", "3", "/nobreak", ">nul", "&&", "msiexec.exe", "/x", productCode, "/qn", "/norestart"}
	command := exec.Command(cmdPath, args...)
	command.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x00000008 | 0x00000200, // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("disparar desinstalador MSI: %w", err)
	}
	_ = command.Process.Release()
	return nil
}
