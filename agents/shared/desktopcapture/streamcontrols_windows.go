//go:build windows

package desktopcapture

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Spawn dos helpers de controles de sessão no Windows. Bloqueio de input e
// cortina rodam no próprio binário do agente (subcomando
// desktop-session-helper) dentro da sessão WTS alvo, mesmo desenho de
// privilégio dos helpers de captura: token SYSTEM retargetado quando
// possível, token do usuário como fallback — exceto o bloqueio de input,
// que precisa do privilégio de serviço para ainda enxergar o desktop seguro
// (quando não há, ele simplesmente opera com o alcance do usuário).
// O áudio vem do helper nativo Rust dmc-stream-audio.exe (WASAPI loopback).

// spawnSessionHelperProcess dispara "<exe> desktop-session-helper <mode>
// [args...]" na sessão indicada com pipes de controle/diagnóstico.
// selection é a escolha WTS do operador (vazio = automática).
func spawnSessionHelperProcess(selection, mode string, extraArgs ...string) (*desktopStreamProcess, error) {
	session, err := selectWindowsCaptureSession(selection)
	if err != nil {
		return nil, err
	}
	args := append([]string{"desktop-session-helper", mode}, extraArgs...)

	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("localizar executável do agente: %w", err)
	}
	if stat, err := os.Stat(executable); err != nil || stat.IsDir() {
		return nil, fmt.Errorf("executável do agente não encontrado para o helper de sessão")
	}

	if ownSession, sessErr := windowsProcessSessionId(); sessErr == nil && ownSession == session.SessionID {
		return spawnSessionHelperDirect(executable, args)
	}
	return spawnSessionHelperAsUser(executable, session.SessionID, args)
}

func spawnSessionHelperDirect(executable string, args []string) (*desktopStreamProcess, error) {
	command := exec.Command(executable, args...)
	stdinPipe, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stderrPipe, err := command.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("iniciar helper de sessão: %w", err)
	}
	return &desktopStreamProcess{
		Stdin: stdinPipe, Stdout: nopStreamReader{}, Stderr: stderrPipe,
		Kill: func() error {
			if command.Process == nil {
				return nil
			}
			return command.Process.Kill()
		},
		Wait: func() error { _, err := command.Process.Wait(); return err },
	}, nil
}

func spawnSessionHelperAsUser(executable string, sessionID uint32, args []string) (*desktopStreamProcess, error) {
	primaryToken, sysErr := duplicateSystemTokenForSession(sessionID)
	if sysErr != nil {
		sessionToken, err := queryWTSCaptureUserToken(sessionID)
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
		return nil, fmt.Errorf("criar pipe de controle do helper de sessão: %w", err)
	}
	stderrRead, stderrWrite, err := createInheritableCapturePipe()
	if err != nil {
		stdinRead.Close()
		stdinWrite.Close()
		return nil, fmt.Errorf("criar pipe de diagnóstico do helper de sessão: %w", err)
	}
	_ = windows.SetHandleInformation(windows.Handle(stdinRead.Fd()), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT)
	for _, file := range []*os.File{stdinWrite, stderrRead} {
		_ = windows.SetHandleInformation(windows.Handle(file.Fd()), windows.HANDLE_FLAG_INHERIT, 0)
	}

	commandLine := `"` + executable + `"`
	for _, arg := range args {
		commandLine += " " + arg
	}
	commandLineUTF16, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return nil, err
	}
	desktopUTF16, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return nil, err
	}
	workingDirUTF16, err := windows.UTF16PtrFromString(filepath.Join(captureSystemRoot(), "System32"))
	if err != nil {
		return nil, err
	}
	startupInfo := windows.StartupInfo{
		Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Desktop: desktopUTF16, Flags: windows.STARTF_USESTDHANDLES,
		StdInput: windows.Handle(stdinRead.Fd()), StdErr: windows.Handle(stderrWrite.Fd()),
	}
	var processInfo windows.ProcessInformation
	creationFlags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NO_WINDOW)
	if err := windows.CreateProcessAsUser(primaryToken, nil, commandLineUTF16, nil, nil, true, creationFlags, nil, workingDirUTF16, &startupInfo, &processInfo); err != nil {
		stdinRead.Close()
		stdinWrite.Close()
		stderrRead.Close()
		stderrWrite.Close()
		return nil, fmt.Errorf("iniciar helper de sessão na sessão interativa: %w", err)
	}
	_ = windows.CloseHandle(processInfo.Thread)
	stdinRead.Close()
	stderrWrite.Close()

	process := processInfo.Process
	return &desktopStreamProcess{
		Stdin: stdinWrite, Stdout: nopStreamReader{}, Stderr: stderrRead,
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
	}, nil
}

// nopStreamReader satisfaz o campo Stdout de helpers que não produzem saída —
// ninguém lê, mas o zero-value nil quebraria o drain do runSession se usado.
type nopStreamReader struct{}

func (nopStreamReader) Read([]byte) (int, error) { return 0, fmt.Errorf("helper de sessão não produz stdout") }

func spawnInputBlockHelper(sessionSel string, timeoutSeconds int) (*desktopStreamProcess, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 300
	}
	return spawnSessionHelperProcess(sessionSel, "block", strconv.Itoa(timeoutSeconds))
}

func spawnCurtainHelper(sessionSel string) (*desktopStreamProcess, error) {
	return spawnSessionHelperProcess(sessionSel, "curtain")
}

// spawnAudioHelper localiza e dispara o helper nativo WASAPI loopback na
// sessão alvo, mesma disciplina de descoberta do helper h264.
func spawnAudioHelper(sessionSel string) (*desktopStreamProcess, error) {
	helper, err := locateSessionAudioHelper()
	if err != nil {
		return nil, err
	}
	session, err := selectWindowsCaptureSession(sessionSel)
	if err != nil {
		return nil, err
	}
	if ownSession, sessErr := windowsProcessSessionId(); sessErr == nil && ownSession == session.SessionID {
		return spawnAudioHelperDirect(helper)
	}
	return spawnAudioHelperAsUser(helper, session.SessionID)
}

func locateSessionAudioHelper() (string, error) {
	if executable, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(executable), "dmc-stream-audio.exe")
		if stat, statErr := os.Stat(candidate); statErr == nil && !stat.IsDir() {
			return candidate, nil
		}
	}
	for _, base := range []string{os.Getenv("ProgramData"), `C:\ProgramData`} {
		if base == "" {
			continue
		}
		candidate := filepath.Join(base, "DMC", "dmc-stream-audio.exe")
		if stat, statErr := os.Stat(candidate); statErr == nil && !stat.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("helper nativo de áudio (dmc-stream-audio.exe) não está instalado neste dispositivo")
}

func spawnAudioHelperDirect(helper string) (*desktopStreamProcess, error) {
	command := exec.Command(helper)
	stdinPipe, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdoutPipe, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderrPipe, err := command.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("iniciar helper de áudio na sessão interativa: %w", err)
	}
	return &desktopStreamProcess{
		Stdin: stdinPipe, Stdout: stdoutPipe, Stderr: stderrPipe,
		Kill: func() error {
			if command.Process == nil {
				return nil
			}
			return command.Process.Kill()
		},
		Wait: func() error { _, err := command.Process.Wait(); return err },
	}, nil
}

func spawnAudioHelperAsUser(helper string, sessionID uint32) (*desktopStreamProcess, error) {
	sessionToken, err := queryWTSCaptureUserToken(sessionID)
	if err != nil {
		return nil, fmt.Errorf("obter token da sessão interativa: %w", err)
	}
	defer sessionToken.Close()
	// O áudio é mídia da sessão do usuário — token do próprio usuário basta e
	// mantém o endpoint WASAPI da sessão correta (SYSTEM apontaria para o
	// endpoint do serviço, que não carrega o mix da sessão).
	var primaryToken windows.Token
	desiredAccess := uint32(captureTokenAssignPrimary | captureTokenDuplicate | captureTokenQuery | captureTokenAdjustDefault)
	if err := windows.DuplicateTokenEx(sessionToken, desiredAccess, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primaryToken); err != nil {
		return nil, fmt.Errorf("duplicar token da sessão interativa: %w", err)
	}
	defer primaryToken.Close()

	stdinRead, stdinWrite, err := createInheritableCapturePipe()
	if err != nil {
		return nil, fmt.Errorf("criar pipe de controle do áudio: %w", err)
	}
	stdoutRead, stdoutWrite, err := createInheritableCapturePipe()
	if err != nil {
		stdinRead.Close()
		stdinWrite.Close()
		return nil, fmt.Errorf("criar pipe de áudio: %w", err)
	}
	stderrRead, stderrWrite, err := createInheritableCapturePipe()
	if err != nil {
		stdinRead.Close()
		stdinWrite.Close()
		stdoutRead.Close()
		stdoutWrite.Close()
		return nil, fmt.Errorf("criar pipe de diagnóstico do áudio: %w", err)
	}
	_ = windows.SetHandleInformation(windows.Handle(stdinRead.Fd()), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT)
	for _, file := range []*os.File{stdinWrite, stdoutRead, stderrRead} {
		_ = windows.SetHandleInformation(windows.Handle(file.Fd()), windows.HANDLE_FLAG_INHERIT, 0)
	}
	commandLineUTF16, err := windows.UTF16PtrFromString(`"` + helper + `"`)
	if err != nil {
		return nil, err
	}
	desktopUTF16, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return nil, err
	}
	workingDirUTF16, err := windows.UTF16PtrFromString(filepath.Join(captureSystemRoot(), "System32"))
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
		return nil, fmt.Errorf("iniciar helper de áudio na sessão interativa: %w", err)
	}
	_ = windows.CloseHandle(processInfo.Thread)
	stdinRead.Close()
	stdoutWrite.Close()
	stderrWrite.Close()

	waitHandle := processInfo.Process
	return &desktopStreamProcess{
		Stdin: stdinWrite, Stdout: stdoutRead, Stderr: stderrRead,
		Kill: func() error {
			_ = windows.TerminateProcess(waitHandle, 1)
			return nil
		},
		Wait: func() error {
			_, err := windows.WaitForSingleObject(waitHandle, windows.INFINITE)
			_ = windows.CloseHandle(waitHandle)
			return err
		},
	}, nil
}

// RunDesktopSessionHelper é o ponto de entrada do subcomando
// desktop-session-helper no Windows — implementado em sessionhelper_windows.go.
