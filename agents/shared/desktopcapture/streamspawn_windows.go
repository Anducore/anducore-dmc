//go:build windows

package desktopcapture

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// spawnDesktopStreamHelper localiza a sessão interativa e dispara o próprio
// binário do agente dentro dela via CreateProcessAsUser, com pipes
// bidirecionais: stdin para controle e stdout para frames. O helper executa
// com as credenciais do usuário da sessão, nunca como SYSTEM, e falha
// explicitamente em desktop seguro/bloqueado dentro da própria captura.
func spawnDesktopStreamHelper(ctx context.Context, params streamParams, method string) (*desktopStreamProcess, string, error) {
	if method != "" && method != "auto" && method != "windows-gdi" {
		return nil, "", fmt.Errorf("o método de streaming %s não é aplicável a este dispositivo Windows", method)
	}
	session, err := selectWindowsCaptureSession()
	if err != nil {
		return nil, "", err
	}

	sessionToken, err := queryWTSCaptureUserToken(session.SessionID)
	if err != nil {
		return nil, "", fmt.Errorf("obter token da sessão interativa: %w", err)
	}
	defer sessionToken.Close()
	var primaryToken windows.Token
	desiredAccess := uint32(captureTokenAssignPrimary | captureTokenDuplicate | captureTokenQuery | captureTokenAdjustDefault)
	if err := windows.DuplicateTokenEx(sessionToken, desiredAccess, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primaryToken); err != nil {
		return nil, "", fmt.Errorf("duplicar token da sessão interativa: %w", err)
	}
	defer primaryToken.Close()

	executable, err := os.Executable()
	if err != nil {
		return nil, "", fmt.Errorf("localizar executável do agente: %w", err)
	}
	if stat, err := os.Stat(executable); err != nil || stat.IsDir() {
		return nil, "", fmt.Errorf("executável do agente não encontrado para o streaming")
	}

	// Pipes: o filho herda stdinRead/stdoutWrite/stderrWrite; o serviço fica
	// com stdinWrite/stdoutRead/stderrRead.
	stdinRead, stdinWrite, err := createInheritableCapturePipe()
	if err != nil {
		return nil, "", fmt.Errorf("criar pipe de controle do streaming: %w", err)
	}
	stdoutRead, stdoutWrite, err := createInheritableCapturePipe()
	if err != nil {
		stdinRead.Close()
		stdinWrite.Close()
		return nil, "", fmt.Errorf("criar pipe de frames do streaming: %w", err)
	}
	stderrRead, stderrWrite, err := createInheritableCapturePipe()
	if err != nil {
		stdinRead.Close()
		stdinWrite.Close()
		stdoutRead.Close()
		stdoutWrite.Close()
		return nil, "", fmt.Errorf("criar pipe de diagnóstico do streaming: %w", err)
	}
	// Herança precisa por lado: o filho herda stdinRead/stdoutWrite/
	// stderrWrite; os lados do serviço jamais podem vazar para o filho,
	// senão cópias extras dos descritores impediriam a detecção de EOF.
	// createInheritableCapturePipe remove a herança do lado de leitura, por
	// isso stdinRead precisa tê-la restaurada explicitamente.
	_ = windows.SetHandleInformation(windows.Handle(stdinRead.Fd()), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT)
	for _, file := range []*os.File{stdinWrite, stdoutRead, stderrRead} {
		_ = windows.SetHandleInformation(windows.Handle(file.Fd()), windows.HANDLE_FLAG_INHERIT, 0)
	}

	commandLine := fmt.Sprintf(`"%s" desktop-stream-helper %d %d %d %d`, executable, params.FPS, params.Quality, params.MaxWidth, params.MaxHeight)
	commandLineUTF16, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return nil, "", err
	}
	desktopUTF16, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return nil, "", err
	}
	workingDir := captureSystemRoot()
	workingDirUTF16, err := windows.UTF16PtrFromString(filepath.Join(workingDir, "System32"))
	if err != nil {
		return nil, "", err
	}
	startupInfo := windows.StartupInfo{
		Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Desktop: desktopUTF16, Flags: windows.STARTF_USESTDHANDLES,
		StdInput: windows.Handle(stdinRead.Fd()), StdOutput: windows.Handle(stdoutWrite.Fd()), StdErr: windows.Handle(stderrWrite.Fd()),
	}
	var processInfo windows.ProcessInformation
	creationFlags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NO_WINDOW)
	if err := windows.CreateProcessAsUser(primaryToken, nil, commandLineUTF16, nil, nil, true, creationFlags, nil, workingDirUTF16, &startupInfo, &processInfo); err != nil {
		stdinRead.Close()
		stdinWrite.Close()
		stdoutRead.Close()
		stdoutWrite.Close()
		stderrRead.Close()
		stderrWrite.Close()
		return nil, "", fmt.Errorf("iniciar streaming na sessão interativa: %w", err)
	}
	_ = windows.CloseHandle(processInfo.Thread)
	// Os lados do filho pertencem ao processo criado; fechar as cópias do
	// serviço é essencial para que EOF funcione quando o helper morrer.
	stdinRead.Close()
	stdoutWrite.Close()
	stderrWrite.Close()

	process := processInfo.Process
	return &desktopStreamProcess{
		Stdin: stdinWrite, Stdout: stdoutRead, Stderr: stderrRead,
		Kill: func() error {
			return windows.TerminateProcess(process, 1)
		},
		Wait: func() error {
			for {
				event, err := windows.WaitForSingleObject(process, 200)
				if err != nil {
					return err
				}
				if event == captureWaitObject0 {
					windows.CloseHandle(process)
					return nil
				}
			}
		},
	}, "windows_gdi_stream_helper", nil
}
