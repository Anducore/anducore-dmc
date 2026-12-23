//go:build windows

package remoteconsent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	"golang.org/x/sys/windows"
)

const (
	wtsConnectStateActive    = 0
	wtsConnectStateConnected = 1
	wtsInfoUserName          = 5

	win32WaitObject0 = 0
	win32WaitTimeout = 0x102

	tokenAssignPrimary = 0x0001
	tokenDuplicate     = 0x0002
	tokenQuery         = 0x0008
	tokenAdjustDefault = 0x0080

	mbOK            = 0x00000000
	mbYesNo         = 0x00000004
	mbIconWarning   = 0x00000030
	mbSetForeground = 0x00010000
	mbTopMost       = 0x00040000
	idYes           = 6
)

var (
	consentUser32                   = windows.NewLazySystemDLL("user32.dll")
	procConsentMessageBox           = consentUser32.NewProc("MessageBoxW")
	consentWTSAPI32                 = windows.NewLazySystemDLL("wtsapi32.dll")
	procConsentWTSEnumerateSessions = consentWTSAPI32.NewProc("WTSEnumerateSessionsW")
	procConsentWTSFreeMemory        = consentWTSAPI32.NewProc("WTSFreeMemory")
	procConsentWTSQuerySessionInfo  = consentWTSAPI32.NewProc("WTSQuerySessionInformationW")
	procConsentWTSQueryUserToken    = consentWTSAPI32.NewProc("WTSQueryUserToken")
)

type interactivePromptPayload struct {
	Mode           string `json:"mode"`
	Operation      string `json:"operation"`
	Detail         string `json:"detail"`
	RequestedBy    string `json:"requested_by"`
	TimeoutSeconds uint32 `json:"timeout_seconds"`
}

type wtsConsentSessionInfo struct {
	SessionID      uint32
	WinStationName *uint16
	State          uint32
}

type windowsConsentSession struct {
	SessionID uint32
	State     uint32
	User      string
}

type Handler struct {
	enumerateSessions func() ([]windowsConsentSession, error)
	launchPrompt      func(sessionID uint32, payload string, timeoutSeconds uint32, wait bool) (int, error)
}

func NewHandler() *Handler {
	return &Handler{enumerateSessions: enumerateWindowsConsentSessions, launchPrompt: launchWindowsPrompt}
}

func (h *Handler) Evaluate(ctx context.Context, request agentcore.LocalConsentRequest) agentcore.LocalConsentResult {
	if err := ctx.Err(); err != nil {
		return agentcore.LocalConsentResult{Approved: false, Error: "operação cancelada antes do consentimento local"}
	}
	sessions, err := h.enumerateSessions()
	if err != nil {
		return agentcore.LocalConsentResult{Approved: false, Error: fmt.Sprintf("não foi possível localizar a sessão interativa: %v", err)}
	}
	target := uint32(0)
	for _, session := range sessions {
		if session.User != "" && session.State == wtsConnectStateActive {
			target = session.SessionID
			break
		}
	}
	if target == 0 {
		for _, session := range sessions {
			if session.User != "" && session.State == wtsConnectStateConnected {
				target = session.SessionID
				break
			}
		}
	}
	if target == 0 {
		return agentcore.LocalConsentResult{Approved: false, Error: "não há sessão interativa ativa para exibir a solicitação"}
	}
	payloadBytes, err := json.Marshal(interactivePromptPayload{
		Mode: request.Mode, Operation: request.Operation, Detail: request.Detail, RequestedBy: request.RequestedBy, TimeoutSeconds: request.TimeoutSeconds,
	})
	if err != nil {
		return agentcore.LocalConsentResult{Approved: false, Error: "não foi possível preparar a solicitação local"}
	}
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	wait := request.Mode == "consent"
	exitCode, err := h.launchPrompt(target, payload, request.TimeoutSeconds, wait)
	if err != nil {
		return agentcore.LocalConsentResult{Approved: false, Error: err.Error()}
	}
	if request.Mode == "notify" {
		return agentcore.LocalConsentResult{Approved: true, Detail: "indicação local enviada à sessão interativa"}
	}
	if exitCode == 0 {
		return agentcore.LocalConsentResult{Approved: true, Detail: "usuário local autorizou explicitamente a operação"}
	}
	return agentcore.LocalConsentResult{Approved: false, Error: "usuário local recusou ou não respondeu dentro do tempo limite"}
}

func enumerateWindowsConsentSessions() ([]windowsConsentSession, error) {
	var raw *wtsConsentSessionInfo
	var count uint32
	result, _, callErr := procConsentWTSEnumerateSessions.Call(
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
	defer freeWTSConsentMemory(unsafe.Pointer(raw))

	sessions := make([]windowsConsentSession, 0, count)
	for _, row := range unsafe.Slice(raw, int(count)) {
		user, _ := queryWTSConsentString(row.SessionID, wtsInfoUserName)
		sessions = append(sessions, windowsConsentSession{SessionID: row.SessionID, State: row.State, User: user})
	}
	return sessions, nil
}

func freeWTSConsentMemory(pointer unsafe.Pointer) {
	if pointer != nil {
		_, _, _ = procConsentWTSFreeMemory.Call(uintptr(pointer))
	}
}

func queryWTSConsentString(sessionID uint32, infoClass uint32) (string, error) {
	var buffer *uint16
	var byteCount uint32
	result, _, callErr := procConsentWTSQuerySessionInfo.Call(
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
	defer freeWTSConsentMemory(unsafe.Pointer(buffer))
	return strings.TrimSpace(windows.UTF16PtrToString(buffer)), nil
}

func queryWTSConsentUserToken(sessionID uint32) (windows.Token, error) {
	var token windows.Token
	result, _, callErr := procConsentWTSQueryUserToken.Call(uintptr(sessionID), uintptr(unsafe.Pointer(&token)))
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

func windowsConsentSystemRoot() string {
	root := strings.TrimSpace(os.Getenv("SystemRoot"))
	if root == "" {
		root = `C:\Windows`
	}
	return root
}

func startWindowsPromptProcess(sessionID uint32, payload string) (windows.Handle, error) {
	sessionToken, err := queryWTSConsentUserToken(sessionID)
	if err != nil {
		return 0, fmt.Errorf("obter token da sessão interativa: %w", err)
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
	if stat, err := os.Stat(executable); err != nil || stat.IsDir() {
		return 0, fmt.Errorf("executável do agente não encontrado para o aviso local")
	}
	commandLine := `"` + executable + `" remote-consent-helper ` + payload
	if len(commandLine) > 8000 {
		return 0, fmt.Errorf("solicitação local excede o limite seguro da linha de comando")
	}
	commandLineUTF16, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return 0, err
	}
	desktopUTF16, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return 0, err
	}
	workingDirUTF16, err := windows.UTF16PtrFromString(filepath.Join(windowsConsentSystemRoot(), "System32"))
	if err != nil {
		return 0, err
	}
	startupInfo := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Desktop: desktopUTF16}
	var processInfo windows.ProcessInformation
	creationFlags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NO_WINDOW)
	if err := windows.CreateProcessAsUser(primaryToken, nil, commandLineUTF16, nil, nil, false, creationFlags, nil, workingDirUTF16, &startupInfo, &processInfo); err != nil {
		return 0, fmt.Errorf("iniciar aviso na sessão interativa: %w", err)
	}
	_ = windows.CloseHandle(processInfo.Thread)
	return processInfo.Process, nil
}

func launchWindowsPrompt(sessionID uint32, payload string, timeoutSeconds uint32, wait bool) (int, error) {
	process, err := startWindowsPromptProcess(sessionID, payload)
	if err != nil {
		return -1, err
	}
	defer windows.CloseHandle(process)
	if !wait {
		return 0, nil
	}

	waitMilliseconds := uint32((timeoutSeconds + 3) * 1000)
	event, waitErr := windows.WaitForSingleObject(process, waitMilliseconds)
	if waitErr != nil {
		_ = windows.TerminateProcess(process, 1)
		return -1, fmt.Errorf("aguardar resposta do usuário local: %w", waitErr)
	}
	if event == win32WaitTimeout {
		_ = windows.TerminateProcess(process, 1)
		return 1, nil
	}
	if event != win32WaitObject0 {
		return -1, fmt.Errorf("aguardar resposta do usuário local retornou estado inesperado %d", event)
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(process, &exitCode); err != nil {
		return -1, fmt.Errorf("ler resposta do usuário local: %w", err)
	}
	return int(exitCode), nil
}

// startWindowsIndicationProcess dispara o helper de indicação na sessão
// interativa com um pipe herdável no stdin — o serviço escreve mensagens de
// controle ({"control":true/false}) para que o aviso persistente distinga
// visualização de controle sem reiniciar.
func startWindowsIndicationProcess(sessionID uint32, payload string) (windows.Handle, *os.File, error) {
	sessionToken, err := queryWTSConsentUserToken(sessionID)
	if err != nil {
		return 0, nil, fmt.Errorf("obter token da sessão interativa: %w", err)
	}
	defer sessionToken.Close()

	var primaryToken windows.Token
	desiredAccess := uint32(tokenAssignPrimary | tokenDuplicate | tokenQuery | tokenAdjustDefault)
	if err := windows.DuplicateTokenEx(sessionToken, desiredAccess, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primaryToken); err != nil {
		return 0, nil, fmt.Errorf("duplicar token da sessão interativa: %w", err)
	}
	defer primaryToken.Close()

	stdinRead, stdinWrite, err := inheritableConsentPipe()
	if err != nil {
		return 0, nil, fmt.Errorf("criar pipe de controle da indicação: %w", err)
	}

	executable, err := os.Executable()
	if err != nil {
		return 0, nil, fmt.Errorf("localizar executável do agente: %w", err)
	}
	if stat, err := os.Stat(executable); err != nil || stat.IsDir() {
		return 0, nil, fmt.Errorf("executável do agente não encontrado para o aviso local")
	}
	commandLine := `"` + executable + `" remote-consent-helper ` + payload
	if len(commandLine) > 8000 {
		return 0, nil, fmt.Errorf("solicitação local excede o limite seguro da linha de comando")
	}
	commandLineUTF16, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return 0, nil, err
	}
	desktopUTF16, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return 0, nil, err
	}
	workingDirUTF16, err := windows.UTF16PtrFromString(filepath.Join(windowsConsentSystemRoot(), "System32"))
	if err != nil {
		return 0, nil, err
	}
	startupInfo := windows.StartupInfo{
		Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Desktop: desktopUTF16,
		Flags: windows.STARTF_USESTDHANDLES, StdInput: windows.Handle(stdinRead.Fd()),
	}
	var processInfo windows.ProcessInformation
	creationFlags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NO_WINDOW)
	if err := windows.CreateProcessAsUser(primaryToken, nil, commandLineUTF16, nil, nil, true, creationFlags, nil, workingDirUTF16, &startupInfo, &processInfo); err != nil {
		stdinRead.Close()
		stdinWrite.Close()
		return 0, nil, fmt.Errorf("iniciar aviso na sessão interativa: %w", err)
	}
	_ = windows.CloseHandle(processInfo.Thread)
	stdinRead.Close()
	return processInfo.Process, stdinWrite, nil
}

func inheritableConsentPipe() (*os.File, *os.File, error) {
	var readHandle, writeHandle windows.Handle
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), InheritHandle: 1}
	if err := windows.CreatePipe(&readHandle, &writeHandle, &sa, 0); err != nil {
		return nil, nil, err
	}
	// O lado de escrita fica com o serviço e não deve ser herdado.
	_ = windows.SetHandleInformation(writeHandle, windows.HANDLE_FLAG_INHERIT, 0)
	return os.NewFile(uintptr(readHandle), "indication-stdin"), os.NewFile(uintptr(writeHandle), "indication-control"), nil
}

type windowsLocalIndication struct {
	process windows.Handle
	control *os.File
	once    sync.Once
}

func (i *windowsLocalIndication) Close() {
	i.once.Do(func() {
		if i.control != nil {
			_ = i.control.Close()
		}
		_ = windows.TerminateProcess(i.process, 0)
		_, _ = windows.WaitForSingleObject(i.process, 1000)
		_ = windows.CloseHandle(i.process)
	})
}

// SetControlEnabled alterna o aviso persistente entre visualização e
// controle escrevendo no pipe do helper. Falhas são melhor esforço — um
// helper morto ou pipe fechado não deve afetar a sessão.
func (i *windowsLocalIndication) SetControlEnabled(enabled bool) {
	if i.control == nil {
		return
	}
	message := []byte(`{"control":false}` + "\n")
	if enabled {
		message = []byte(`{"control":true}` + "\n")
	}
	_, _ = i.control.Write(message)
}

func (h *Handler) StartIndication(ctx context.Context, request agentcore.LocalConsentRequest) (agentcore.LocalIndication, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sessions, err := h.enumerateSessions()
	if err != nil {
		return nil, fmt.Errorf("não foi possível localizar a sessão interativa: %v", err)
	}
	target := uint32(0)
	for _, session := range sessions {
		if session.User != "" && session.State == wtsConnectStateActive {
			target = session.SessionID
			break
		}
	}
	if target == 0 {
		for _, session := range sessions {
			if session.User != "" && session.State == wtsConnectStateConnected {
				target = session.SessionID
				break
			}
		}
	}
	if target == 0 {
		return nil, fmt.Errorf("não há sessão interativa ativa para exibir a indicação")
	}
	payloadBytes, err := json.Marshal(interactivePromptPayload{
		Mode: "active", Operation: request.Operation, Detail: request.Detail, RequestedBy: request.RequestedBy, TimeoutSeconds: request.TimeoutSeconds,
	})
	if err != nil {
		return nil, err
	}
	process, control, err := startWindowsIndicationProcess(target, base64.RawURLEncoding.EncodeToString(payloadBytes))
	if err != nil {
		return nil, err
	}
	return &windowsLocalIndication{process: process, control: control}, nil
}

func showWindowsMessageBox(title, text string, flags uintptr) uintptr {
	titleUTF16, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return 0
	}
	textUTF16, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return 0
	}
	result, _, _ := procConsentMessageBox.Call(0, uintptr(unsafe.Pointer(textUTF16)), uintptr(unsafe.Pointer(titleUTF16)), flags)
	return result
}

// RunInteractiveHelper é o processo auxiliar executado dentro da sessão do
// usuário. O código de saída zero representa aprovação explícita; qualquer
// outro resultado é tratado como recusa pelo processo serviço.
func RunInteractiveHelper(args []string) int {
	if len(args) != 1 {
		return 2
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(args[0])
	if err != nil {
		return 2
	}
	var payload interactivePromptPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return 2
	}
	request := agentcore.LocalConsentRequest{
		Mode: payload.Mode, Operation: payload.Operation, Detail: payload.Detail, RequestedBy: payload.RequestedBy, TimeoutSeconds: payload.TimeoutSeconds,
	}
	text := promptText(request)
	flags := uintptr(mbIconWarning | mbSetForeground | mbTopMost)
	if payload.Mode == "active" {
		// Indicação persistente de sessão: faixa sempre visível no topo da
		// tela que alterna visualização↔controle via mensagens no stdin —
		// substitui a antiga MessageBox modal que sumia ao primeiro OK.
		return runActiveIndicator(payload)
	}
	if payload.Mode == "notify" {
		result := showWindowsMessageBox("Anducore DMC — acesso remoto", text, flags|mbOK)
		if result == 0 {
			return 2
		}
		return 0
	}
	result := showWindowsMessageBox("Anducore DMC — autorizar acesso remoto?", text, flags|mbYesNo)
	if result == idYes {
		return 0
	}
	return 1
}
