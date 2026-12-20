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

// locateH264StreamHelper procura o helper nativo H.264 (Rust, Media
// Foundation). Ordem: mesmo diretório do executável do agente e depois o
// caminho fixo de dados do produto. A distribuição formal acontece pelo
// pacote do agente; em campo a ausência do binário recusa o codec h264 com
// erro explícito, caindo para jpeg-tiles por decisão do console.
func locateH264StreamHelper() (string, error) {
	executable, err := os.Executable()
	if err == nil {
		candidate := filepath.Join(filepath.Dir(executable), "dmc-stream-h264.exe")
		if stat, statErr := os.Stat(candidate); statErr == nil && !stat.IsDir() {
			return candidate, nil
		}
	}
	for _, base := range []string{os.Getenv("ProgramData"), `C:\ProgramData`} {
		if base == "" {
			continue
		}
		candidate := filepath.Join(base, "DMC", "dmc-stream-h264.exe")
		if stat, statErr := os.Stat(candidate); statErr == nil && !stat.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("helper nativo de streaming h264 (dmc-stream-h264.exe) não está instalado neste dispositivo")
}

// spawnDesktopStreamH264Helper dispara o helper nativo H.264 dentro da sessão
// interativa, mesmo desenho de privilégio/isolamento do helper GDI: credenciais
// do usuário da sessão, nunca SYSTEM.
func spawnDesktopStreamH264Helper(ctx context.Context, params streamParams) (*desktopStreamProcess, error) {
	helper, err := locateH264StreamHelper()
	if err != nil {
		return nil, err
	}
	session, err := selectWindowsCaptureSession()
	if err != nil {
		return nil, err
	}
	sessionToken, err := queryWTSCaptureUserToken(session.SessionID)
	if err != nil {
		return nil, fmt.Errorf("obter token da sessão interativa: %w", err)
	}
	defer sessionToken.Close()
	var primaryToken windows.Token
	desiredAccess := uint32(captureTokenAssignPrimary | captureTokenDuplicate | captureTokenQuery | captureTokenAdjustDefault)
	if err := windows.DuplicateTokenEx(sessionToken, desiredAccess, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primaryToken); err != nil {
		return nil, fmt.Errorf("duplicar token da sessão interativa: %w", err)
	}
	defer primaryToken.Close()

	stdinRead, stdinWrite, err := createInheritableCapturePipe()
	if err != nil {
		return nil, fmt.Errorf("criar pipe de controle do streaming h264: %w", err)
	}
	stdoutRead, stdoutWrite, err := createInheritableCapturePipe()
	if err != nil {
		stdinRead.Close()
		stdinWrite.Close()
		return nil, fmt.Errorf("criar pipe de frames do streaming h264: %w", err)
	}
	stderrRead, stderrWrite, err := createInheritableCapturePipe()
	if err != nil {
		stdinRead.Close()
		stdinWrite.Close()
		stdoutRead.Close()
		stdoutWrite.Close()
		return nil, fmt.Errorf("criar pipe de diagnóstico do streaming h264: %w", err)
	}
	// Mesma disciplina de herança do helper GDI — ver streamspawn_windows.go.
	_ = windows.SetHandleInformation(windows.Handle(stdinRead.Fd()), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT)
	for _, file := range []*os.File{stdinWrite, stdoutRead, stderrRead} {
		_ = windows.SetHandleInformation(windows.Handle(file.Fd()), windows.HANDLE_FLAG_INHERIT, 0)
	}

	commandLine := fmt.Sprintf(`"%s"`, helper)
	commandLineUTF16, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return nil, err
	}
	desktopUTF16, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return nil, err
	}
	workingDir := captureSystemRoot()
	workingDirUTF16, err := windows.UTF16PtrFromString(filepath.Join(workingDir, "System32"))
	if err != nil {
		return nil, err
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
		return nil, fmt.Errorf("disparar helper h264 na sessão interativa: %w", err)
	}
	// Lados do filho não servem mais ao serviço.
	stdinRead.Close()
	stdoutWrite.Close()
	stderrWrite.Close()
	_ = windows.CloseHandle(processInfo.Thread)

	waitHandle := processInfo.Process
	process := &desktopStreamProcess{
		Stdin:  stdinWrite,
		Stdout: stdoutRead,
		Stderr: stderrRead,
		Kill: func() error {
			_ = windows.TerminateProcess(waitHandle, 1)
			return nil
		},
		Wait: func() error {
			_, err := windows.WaitForSingleObject(waitHandle, windows.INFINITE)
			_ = windows.CloseHandle(waitHandle)
			return err
		},
	}
	// Configuração inicial pelo canal de controle: o helper nativo não usa
	// argumentos de linha de comando, todo parâmetro chega pelo stdin.
	initial := streamParams{
		FPS: params.FPS, MaxWidth: params.MaxWidth, MaxHeight: params.MaxHeight,
		BitrateKbps: params.BitrateKbps, Keyframe: true,
	}
	encoder := &streamControlWriter{writer: stdinWrite}
	if err := encoder.send(initial); err != nil {
		_ = process.Kill()
		return nil, fmt.Errorf("enviar configuração inicial ao helper h264: %w", err)
	}
	return process, nil
}
