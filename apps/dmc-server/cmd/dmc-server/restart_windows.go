//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows/svc"
)

// serviceRestartSupported indica se o processo executa como serviço do
// Windows, caso em que o SCM pode religá-lo após o encerramento.
func serviceRestartSupported() bool {
	isService, err := svc.IsWindowsService()
	return err == nil && isService
}

// prepareServiceRestart inicia um processo auxiliar destacado que aguarda o
// serviço parar e o religa em seguida. Como o serviço não pode religar a si
// mesmo (o encerramento mata o processo), o auxiliar precisa sobreviver à
// parada: roda fora do controle do SCM, herdando a identidade LocalSystem.
func prepareServiceRestart() error {
	// As pausas usam ping em vez de timeout: em processo destacado sem
	// console, o comando timeout falha instantaneamente ("input redirection
	// is not supported") e as tentativas se esgotariam antes da parada do
	// serviço. ping -n 4 em loopback espera cerca de 3 segundos sem depender
	// de console nem de rede externa.
	script := "@echo off\r\n" +
		"ping -n 4 127.0.0.1 >nul\r\n" +
		"set /a attempts=0\r\n" +
		":retry\r\n" +
		"net start DMCServer >nul 2>&1\r\n" +
		"if not errorlevel 1 goto done\r\n" +
		"set /a attempts+=1\r\n" +
		"if %attempts% geq 40 goto done\r\n" +
		"ping -n 3 127.0.0.1 >nul\r\n" +
		"goto retry\r\n" +
		":done\r\n" +
		"del \"%~f0\" >nul 2>&1\r\n"
	file, err := os.CreateTemp("", "dmc-server-restart-*.cmd")
	if err != nil {
		return fmt.Errorf("criar script auxiliar de reinício: %w", err)
	}
	scriptPath := file.Name()
	if _, err := file.WriteString(script); err != nil {
		file.Close()
		os.Remove(scriptPath)
		return fmt.Errorf("gravar script auxiliar de reinício: %w", err)
	}
	if err := file.Close(); err != nil {
		os.Remove(scriptPath)
		return fmt.Errorf("finalizar script auxiliar de reinício: %w", err)
	}
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	command := exec.Command(systemRoot+`\System32\cmd.exe`, "/c", scriptPath)
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008} // DETACHED_PROCESS
	if err := command.Start(); err != nil {
		os.Remove(scriptPath)
		return fmt.Errorf("iniciar processo auxiliar de reinício: %w", err)
	}
	if err := command.Process.Release(); err != nil {
		return errors.New("liberar processo auxiliar de reinício")
	}
	return nil
}
