//go:build windows

package desktopcapture

import (
	"context"
	"fmt"
	"os"
	"os/exec"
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
// interativa, mesmo desenho de privilégio do helper GDI desde a 0.6.6:
// preferencialmente SYSTEM na sessão (input alcança processos elevados pela
// hierarquia de integridade), com fallback para o token do usuário. O
// acompanhamento de desktop seguro/UAC/tela de logon está implementado no
// próprio helper Rust desde a 0.8.x — porte do followInputDesktop com troca
// automática DXGI↔GDI (DXGI não opera sobre o desktop seguro).
func spawnDesktopStreamH264Helper(ctx context.Context, params streamParams) (*desktopStreamProcess, error) {
	helper, err := locateH264StreamHelper()
	if err != nil {
		return nil, err
	}
	session, err := selectWindowsCaptureSession(params.Session)
	if err != nil {
		return nil, err
	}
	if ownSession, sessErr := windowsProcessSessionId(); sessErr == nil && ownSession == session.SessionID {
		return spawnH264HelperDirect(helper, params)
	}
	primaryToken, sysErr := duplicateSystemTokenForSession(session.SessionID)
	if sysErr != nil {
		sessionToken, err := queryWTSCaptureUserToken(session.SessionID)
		if err != nil {
			return nil, fmt.Errorf("obter token da sessão interativa: %w", err)
		}
		defer sessionToken.Close()
		desiredAccess := uint32(captureTokenAssignPrimary | captureTokenDuplicate | captureTokenQuery | captureTokenAdjustDefault)
		if err := windows.DuplicateTokenEx(sessionToken, desiredAccess, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primaryToken); err != nil {
			return nil, fmt.Errorf("duplicar token da sessão interativa: %w", err)
		}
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
		BitrateKbps: params.BitrateKbps, Keyframe: true, Monitor: params.Monitor,
	}
	encoder := &streamControlWriter{writer: stdinWrite}
	if err := encoder.send(initial); err != nil {
		_ = process.Kill()
		return nil, fmt.Errorf("enviar configuração inicial ao helper h264: %w", err)
	}
	return process, nil
}

// spawnH264HelperDirect dispara o helper nativo como filho direto quando o
// agente já executa dentro da sessão interativa alvo — mesmo raciocínio do
// fallback GDI em streamspawn_windows.go.
func spawnH264HelperDirect(helper string, params streamParams) (*desktopStreamProcess, error) {
	command := exec.Command(helper)
	stdinPipe, err := command.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("criar pipe de controle do streaming h264: %w", err)
	}
	stdoutPipe, err := command.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("criar pipe de frames do streaming h264: %w", err)
	}
	stderrPipe, err := command.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("criar pipe de diagnóstico do streaming h264: %w", err)
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("disparar helper h264 na sessão interativa: %w", err)
	}
	process := &desktopStreamProcess{
		Stdin: stdinPipe, Stdout: stdoutPipe, Stderr: stderrPipe,
		Kill: func() error {
			if command.Process == nil {
				return nil
			}
			return command.Process.Kill()
		},
		Wait: func() error {
			_, err := command.Process.Wait()
			return err
		},
	}
	initial := streamParams{
		FPS: params.FPS, MaxWidth: params.MaxWidth, MaxHeight: params.MaxHeight,
		BitrateKbps: params.BitrateKbps, Keyframe: true, Monitor: params.Monitor,
	}
	encoder := &streamControlWriter{writer: stdinPipe}
	if err := encoder.send(initial); err != nil {
		_ = process.Kill()
		return nil, fmt.Errorf("enviar configuração inicial ao helper h264: %w", err)
	}
	return process, nil
}
