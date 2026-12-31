//go:build windows

package devicelock

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
)

const (
	wtsConnectStateActive       = 0
	wtsConnectStateConnected    = 1
	wtsConnectStateDisconnected = 4
	wtsInfoUserName             = 5

	win32WaitObject0 = 0
	win32WaitTimeout = 0x102

	tokenAssignPrimary     = 0x0001
	tokenDuplicate         = 0x0002
	tokenQuery             = 0x0008
	tokenAdjustDefault     = 0x0080
	lockProcessWaitMS      = 3000
	maxWindowsLockSessions = 16
	lockMechanismWindows   = "wts_create_process_as_user"
)

var (
	lockUser32                   = windows.NewLazySystemDLL("user32.dll")
	procLockWorkStation          = lockUser32.NewProc("LockWorkStation")
	lockWTSAPI32                 = windows.NewLazySystemDLL("wtsapi32.dll")
	procLockWTSEnumerateSessions = lockWTSAPI32.NewProc("WTSEnumerateSessionsW")
	procLockWTSFreeMemory        = lockWTSAPI32.NewProc("WTSFreeMemory")
	procLockWTSQuerySessionInfo  = lockWTSAPI32.NewProc("WTSQuerySessionInformationW")
	procLockWTSQueryUserToken    = lockWTSAPI32.NewProc("WTSQueryUserToken")
)

type wtsSessionInfo struct {
	SessionID      uint32
	WinStationName *uint16
	State          uint32
}

type windowsInteractiveSession struct {
	SessionID uint32
	State     uint32
	User      string
}

type Controller struct {
	enumerateSessions func() ([]windowsInteractiveSession, error)
	launchLockProcess func(sessionID uint32) error
}

func NewController() *Controller {
	return &Controller{enumerateSessions: enumerateWindowsInteractiveSessions, launchLockProcess: launchWindowsSessionLock}
}

func (c *Controller) ApplyDeviceLock(ctx context.Context, request *agentv1.DeviceLockRequest) *agentv1.DeviceLockResult {
	action := strings.ToLower(strings.TrimSpace(request.GetAction()))
	if action != "lock" && action != "unlock" {
		return invalidActionResult(request)
	}
	if action == "unlock" {
		return resultFor(request, "unsupported", "o Windows não oferece um mecanismo legítimo de desbloqueio remoto sem credenciais; o usuário precisa desbloquear localmente", "", "", 0, 0)
	}
	if err := ctx.Err(); err != nil {
		return resultFor(request, "failed", "operação cancelada antes do bloqueio", "", lockMechanismWindows, 0, 0)
	}

	sessions, err := c.enumerateSessions()
	if err != nil {
		return resultFor(request, "failed", fmt.Sprintf("não foi possível enumerar sessões interativas: %v", err), "", lockMechanismWindows, 0, 0)
	}
	targets := make([]windowsInteractiveSession, 0, len(sessions))
	for _, session := range sessions {
		if session.User == "" || (session.State != wtsConnectStateActive && session.State != wtsConnectStateConnected) {
			continue
		}
		targets = append(targets, session)
	}
	if len(targets) == 0 {
		return resultFor(request, "ok", "", "não havia sessão interativa ativa; a tela de logon já representa o estado bloqueado", lockMechanismWindows, 0, 0)
	}

	totalTargets := len(targets)
	failures := make([]string, 0)
	if len(targets) > maxWindowsLockSessions {
		failures = append(failures, fmt.Sprintf("limite defensivo de %d sessões atingido", maxWindowsLockSessions))
		targets = targets[:maxWindowsLockSessions]
	}
	affected := uint32(0)
	for _, session := range targets {
		if err := ctx.Err(); err != nil {
			failures = append(failures, "operação cancelada")
			break
		}
		if err := c.launchLockProcess(session.SessionID); err != nil {
			failures = append(failures, fmt.Sprintf("sessão %d: %v", session.SessionID, err))
			continue
		}
		affected++
	}
	state := "ok"
	errorText := ""
	if affected == 0 {
		state = "failed"
		errorText = compactErrorList(failures)
	} else if len(failures) > 0 {
		state = "partial"
		errorText = compactErrorList(failures)
	}
	detail := fmt.Sprintf("bloqueio de tela emitido para %d de %d sessão(ões) interativa(s)", affected, totalTargets)
	return resultFor(request, state, errorText, detail, lockMechanismWindows, uint32(totalTargets), affected)
}

func enumerateWindowsInteractiveSessions() ([]windowsInteractiveSession, error) {
	var raw *wtsSessionInfo
	var count uint32
	result, _, callErr := procLockWTSEnumerateSessions.Call(
		0,
		0,
		1,
		uintptr(unsafe.Pointer(&raw)),
		uintptr(unsafe.Pointer(&count)),
	)
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return nil, callErr
		}
		return nil, syscall.EINVAL
	}
	if raw == nil || count == 0 {
		return nil, nil
	}
	defer freeWTSLockMemory(unsafe.Pointer(raw))

	sessions := make([]windowsInteractiveSession, 0, count)
	for _, row := range unsafe.Slice(raw, int(count)) {
		user, _ := queryWTSLockString(row.SessionID, wtsInfoUserName)
		sessions = append(sessions, windowsInteractiveSession{SessionID: row.SessionID, State: row.State, User: user})
	}
	return sessions, nil
}

func freeWTSLockMemory(pointer unsafe.Pointer) {
	if pointer != nil {
		_, _, _ = procLockWTSFreeMemory.Call(uintptr(pointer))
	}
}

func queryWTSLockString(sessionID uint32, infoClass uint32) (string, error) {
	var buffer *uint16
	var byteCount uint32
	result, _, callErr := procLockWTSQuerySessionInfo.Call(
		0,
		uintptr(sessionID),
		uintptr(infoClass),
		uintptr(unsafe.Pointer(&buffer)),
		uintptr(unsafe.Pointer(&byteCount)),
	)
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return "", callErr
		}
		return "", syscall.EINVAL
	}
	if buffer == nil || byteCount < 2 {
		return "", nil
	}
	defer freeWTSLockMemory(unsafe.Pointer(buffer))
	return strings.TrimSpace(windows.UTF16PtrToString(buffer)), nil
}

func queryWTSUserToken(sessionID uint32) (windows.Token, error) {
	var token windows.Token
	result, _, callErr := procLockWTSQueryUserToken.Call(uintptr(sessionID), uintptr(unsafe.Pointer(&token)))
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return 0, callErr
		}
		return 0, syscall.EINVAL
	}
	if token == 0 {
		return 0, fmt.Errorf("token de sessão vazio")
	}
	return token, nil
}

func RunSessionLockHelper() int {
	result, _, _ := procLockWorkStation.Call()
	if result == 0 {
		return 1
	}
	return 0
}

func windowsSystemRoot() string {
	root := strings.TrimSpace(os.Getenv("SystemRoot"))
	if root == "" {
		root = `C:\Windows`
	}
	return root
}

func launchWindowsSessionLock(sessionID uint32) error {
	sessionToken, err := queryWTSUserToken(sessionID)
	if err != nil {
		return fmt.Errorf("obter token da sessão: %w", err)
	}
	defer sessionToken.Close()

	var primaryToken windows.Token
	desiredAccess := uint32(tokenAssignPrimary | tokenDuplicate | tokenQuery | tokenAdjustDefault)
	if err := windows.DuplicateTokenEx(sessionToken, desiredAccess, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primaryToken); err != nil {
		return fmt.Errorf("duplicar token da sessão: %w", err)
	}
	defer primaryToken.Close()

	system32 := filepath.Join(windowsSystemRoot(), "System32")
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("localizar executável do agente: %w", err)
	}
	if stat, err := os.Stat(executable); err != nil || stat.IsDir() {
		return fmt.Errorf("executável do agente não encontrado para helper de bloqueio")
	}
	commandLine := `"` + executable + `" lock-workstation-helper`
	commandLineUTF16, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return err
	}
	desktopUTF16, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return err
	}
	workingDirUTF16, err := windows.UTF16PtrFromString(system32)
	if err != nil {
		return err
	}
	startupInfo := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Desktop: desktopUTF16}
	var processInfo windows.ProcessInformation
	creationFlags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NO_WINDOW)
	if err := windows.CreateProcessAsUser(primaryToken, nil, commandLineUTF16, nil, nil, false, creationFlags, nil, workingDirUTF16, &startupInfo, &processInfo); err != nil {
		return fmt.Errorf("iniciar bloqueio na sessão: %w", err)
	}
	defer windows.CloseHandle(processInfo.Process)
	defer windows.CloseHandle(processInfo.Thread)

	event, waitErr := windows.WaitForSingleObject(processInfo.Process, lockProcessWaitMS)
	if waitErr != nil {
		_ = windows.TerminateProcess(processInfo.Process, 1)
		return fmt.Errorf("aguardar processo de bloqueio: %w", waitErr)
	}
	if event == win32WaitTimeout {
		_ = windows.TerminateProcess(processInfo.Process, 1)
		return fmt.Errorf("processo de bloqueio excedeu o tempo limite")
	}
	if event != win32WaitObject0 {
		return fmt.Errorf("aguardar processo de bloqueio retornou estado inesperado %d", event)
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(processInfo.Process, &exitCode); err != nil {
		return fmt.Errorf("ler resultado do processo de bloqueio: %w", err)
	}
	if exitCode != 0 {
		return fmt.Errorf("processo de bloqueio retornou código %d", exitCode)
	}
	return nil
}
