//go:build windows

package uninstallprot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wtsConnectStateActive    = 0
	wtsConnectStateConnected = 1
	wtsInfoUserName          = 5

	tokenAssignPrimary = 0x0001
	tokenDuplicate     = 0x0002
	tokenQuery         = 0x0008
	tokenAdjustDefault = 0x0080

	win32WaitObject0 = 0
	win32WaitTimeout = 0x102

	uninstallPromptWaitMilliseconds = 240000
)

var (
	uninstallWTSAPI32                 = windows.NewLazySystemDLL("wtsapi32.dll")
	procUninstallWTSEnumerateSessions = uninstallWTSAPI32.NewProc("WTSEnumerateSessionsW")
	procUninstallWTSFreeMemory        = uninstallWTSAPI32.NewProc("WTSFreeMemory")
	procUninstallWTSQuerySessionInfo  = uninstallWTSAPI32.NewProc("WTSQuerySessionInformationW")
	procUninstallWTSQueryUserToken    = uninstallWTSAPI32.NewProc("WTSQueryUserToken")
)

type wtsUninstallSessionInfo struct {
	SessionID      uint32
	WinStationName *uint16
	State          uint32
}

type windowsUninstallSession struct {
	SessionID uint32
	State     uint32
	User      string
}

func freeWTSUninstallMemory(pointer unsafe.Pointer) {
	if pointer != nil {
		_, _, _ = procUninstallWTSFreeMemory.Call(uintptr(pointer))
	}
}

func queryWTSUninstallString(sessionID uint32, infoClass uint32) string {
	var buffer *uint16
	var byteCount uint32
	result, _, _ := procUninstallWTSQuerySessionInfo.Call(
		0, uintptr(sessionID), uintptr(infoClass),
		uintptr(unsafe.Pointer(&buffer)), uintptr(unsafe.Pointer(&byteCount)),
	)
	if result == 0 || buffer == nil || byteCount < 2 {
		return ""
	}
	defer freeWTSUninstallMemory(unsafe.Pointer(buffer))
	return strings.TrimSpace(windows.UTF16PtrToString(buffer))
}

func enumerateUninstallSessions() ([]windowsUninstallSession, error) {
	var raw *wtsUninstallSessionInfo
	var count uint32
	result, _, callErr := procUninstallWTSEnumerateSessions.Call(0, 0, 1, uintptr(unsafe.Pointer(&raw)), uintptr(unsafe.Pointer(&count)))
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return nil, callErr
		}
		return nil, syscall.EINVAL
	}
	if raw == nil || count == 0 {
		return nil, nil
	}
	defer freeWTSUninstallMemory(unsafe.Pointer(raw))
	sessions := make([]windowsUninstallSession, 0, count)
	for _, row := range unsafe.Slice(raw, int(count)) {
		sessions = append(sessions, windowsUninstallSession{SessionID: row.SessionID, State: row.State, User: queryWTSUninstallString(row.SessionID, wtsInfoUserName)})
	}
	return sessions, nil
}

func pickUninstallInteractiveSession(sessions []windowsUninstallSession) uint32 {
	for _, preferredState := range []uint32{wtsConnectStateActive, wtsConnectStateConnected} {
		for _, session := range sessions {
			if session.User != "" && session.State == preferredState {
				return session.SessionID
			}
		}
	}
	return 0
}

func startUninstallPromptProcess(sessionID uint32) (windows.Handle, error) {
	var sessionToken windows.Token
	result, _, callErr := procUninstallWTSQueryUserToken.Call(uintptr(sessionID), uintptr(unsafe.Pointer(&sessionToken)))
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return 0, fmt.Errorf("obter token da sessão interativa: %w", callErr)
		}
		return 0, fmt.Errorf("obter token da sessão interativa: %w", syscall.EINVAL)
	}
	defer sessionToken.Close()

	var primaryToken windows.Token
	desiredAccess := uint32(tokenAssignPrimary | tokenDuplicate | tokenQuery | tokenAdjustDefault)
	if err := windows.DuplicateTokenEx(sessionToken, desiredAccess, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primaryToken); err != nil {
		return 0, fmt.Errorf("duplicar token da sessão interativa: %w", err)
	}
	defer primaryToken.Close()

	executable, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("localizar executável do agente: %w", err)
	}
	commandLine := `"` + executable + `" uninstall-prompt`
	commandLineUTF16, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return 0, err
	}
	desktopUTF16, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return 0, err
	}
	systemRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	workingDirUTF16, err := windows.UTF16PtrFromString(filepath.Join(systemRoot, "System32"))
	if err != nil {
		return 0, err
	}
	startupInfo := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Desktop: desktopUTF16}
	var processInfo windows.ProcessInformation
	creationFlags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NO_WINDOW)
	if err := windows.CreateProcessAsUser(primaryToken, nil, commandLineUTF16, nil, nil, false, creationFlags, nil, workingDirUTF16, &startupInfo, &processInfo); err != nil {
		return 0, fmt.Errorf("iniciar solicitação de senha na sessão interativa: %w", err)
	}
	_ = windows.CloseHandle(processInfo.Thread)
	return processInfo.Process, nil
}

// promptUninstallPassword exibe a solicitação de senha na sessão interativa
// do usuário local através de um helper do próprio agente e valida o resultado
// pelo código de saída. Em desinstalações silenciosas sem sessão interativa,
// o caminho legítimo é a propriedade MSI UNINSTALLPASSWORD ou a variável de
// ambiente DMC_UNINSTALL_PASSWORD.
func promptUninstallPassword(state State) (bool, error) {
	sessions, err := enumerateUninstallSessions()
	if err != nil {
		return false, fmt.Errorf("localizar sessão interativa para pedir a senha de desinstalação: %w", err)
	}
	target := pickUninstallInteractiveSession(sessions)
	if target == 0 {
		return false, errors.New("proteção de desinstalação ativa e não há sessão interativa para pedir a senha; use a propriedade UNINSTALLPASSWORD do MSI ou a variável de ambiente DMC_UNINSTALL_PASSWORD com a senha definida no servidor DMC")
	}
	process, err := startUninstallPromptProcess(target)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(process)

	event, waitErr := windows.WaitForSingleObject(process, uninstallPromptWaitMilliseconds)
	if waitErr != nil {
		_ = windows.TerminateProcess(process, 1)
		return false, fmt.Errorf("aguardar resposta do usuário local: %w", waitErr)
	}
	if event == win32WaitTimeout {
		_ = windows.TerminateProcess(process, 1)
		return false, errors.New("tempo limite aguardando a senha de desinstalação do usuário local")
	}
	if event != win32WaitObject0 {
		return false, fmt.Errorf("aguardar resposta do usuário local retornou estado inesperado %d", event)
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(process, &exitCode); err != nil {
		return false, fmt.Errorf("ler resultado da solicitação de senha: %w", err)
	}
	if exitCode == 0 {
		return true, nil
	}
	return false, errors.New("senha de desinstalação não confirmada pelo usuário local")
}
