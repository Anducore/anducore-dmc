//go:build windows

package desktopcapture

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	captureWTSConnectStateActive    = 0
	captureWTSConnectStateConnected = 1
	captureWTSInfoUserName          = 5

	captureTokenAssignPrimary = 0x0001
	captureTokenDuplicate     = 0x0002
	captureTokenQuery         = 0x0008
	captureTokenAdjustDefault = 0x0080

	captureWaitObject0 = 0
	captureWaitTimeout = 0x102

	maxHelperOutputBytes = maxEncodedBytes + 96*1024
	maxHelperErrorBytes  = 16 * 1024
)

var (
	captureWTSAPI32                 = windows.NewLazySystemDLL("wtsapi32.dll")
	captureAdvapi32                 = windows.NewLazySystemDLL("advapi32.dll")
	captureKernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procCaptureWTSEnumerateSessions = captureWTSAPI32.NewProc("WTSEnumerateSessionsW")
	procCaptureWTSFreeMemory        = captureWTSAPI32.NewProc("WTSFreeMemory")
	procCaptureWTSQuerySessionInfo  = captureWTSAPI32.NewProc("WTSQuerySessionInformationW")
	procCaptureWTSQueryUserToken    = captureWTSAPI32.NewProc("WTSQueryUserToken")
	procSetTokenInformation         = captureAdvapi32.NewProc("SetTokenInformation")
	procWTSGetActiveConsoleSession  = captureKernel32.NewProc("WTSGetActiveConsoleSessionId")
)

type wtsCaptureSessionInfo struct {
	SessionID      uint32
	WinStationName *uint16
	State          uint32
}

type windowsCaptureSession struct {
	SessionID uint32
	State     uint32
	User      string
}

func capturePlatformDesktop(ctx context.Context, request normalizedCaptureRequest) (platformCapture, error) {
	captureCtx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	session, err := selectWindowsCaptureSession("")
	if err != nil {
		return platformCapture{}, err
	}
	output, err := runWindowsCaptureHelper(captureCtx, session.SessionID, request)
	if err != nil {
		return platformCapture{}, err
	}
	return platformCapture{
		PreencodedJPEG: output.image,
		Preencoded:     true,
		Encoding: encodingMetadata{
			Width: output.metadata.Width, Height: output.metadata.Height,
			SourceWidth: output.metadata.SourceWidth, SourceHeight: output.metadata.SourceHeight,
			EncodeDurationMS: output.metadata.EncodeDurationMS,
		},
		Mechanism:         output.metadata.Mechanism,
		CaptureDurationMS: output.metadata.CaptureDurationMS,
		Warnings:          output.metadata.Warnings,
	}, nil
}

// selectWindowsCaptureSession resolve qual sessão interativa hospeda o
// helper de captura/streaming. selection vazio aciona o modo automático; um
// valor numérico seleciona explicitamente o ID de sessão WTS alvo — usado
// pela escolha de sessão da visualização remota em hosts multi-sessão.
func selectWindowsCaptureSession(selection string) (windowsCaptureSession, error) {
	sessions, err := enumerateWindowsCaptureSessions()
	if err != nil {
		return windowsCaptureSession{}, fmt.Errorf("não foi possível localizar a sessão interativa: %w", err)
	}
	return chooseWindowsCaptureSession(sessions, activeConsoleSessionID(), selection)
}

// chooseWindowsCaptureSession implementa a política de seleção sobre uma
// enumeração já obtida — separada da chamada WTS para teste unitário.
// console é o ID da sessão presa ao console físico (0xFFFFFFFF = nenhuma).
func chooseWindowsCaptureSession(sessions []windowsCaptureSession, console uint32, selection string) (windowsCaptureSession, error) {
	if selection != "" {
		target, parseErr := strconv.ParseUint(selection, 10, 32)
		if parseErr != nil {
			return windowsCaptureSession{}, fmt.Errorf("seleção de sessão inválida")
		}
		for _, session := range sessions {
			if session.SessionID == uint32(target) {
				if session.State == captureWTSConnectStateActive || session.State == captureWTSConnectStateConnected {
					return session, nil
				}
				return windowsCaptureSession{}, fmt.Errorf("a sessão %d não está ativa para captura", target)
			}
		}
		return windowsCaptureSession{}, fmt.Errorf("a sessão %d não existe neste dispositivo", target)
	}
	// Automático: a sessão presa ao console físico é a "tela do computador"
	// que o operador espera ver — mesmo sem usuário ela exibe o desktop de
	// logon, que é capturável e permite o logon remoto. Em hosts de sessão
	// (RDS), ela prevalece sobre as sessões RDP concorrentes; em estações
	// mono-sessão ela é a própria sessão do usuário.
	if console != 0xFFFFFFFF {
		for _, session := range sessions {
			if session.SessionID == console &&
				(session.State == captureWTSConnectStateActive || session.State == captureWTSConnectStateConnected) {
				return session, nil
			}
		}
	}
	for _, state := range []uint32{captureWTSConnectStateActive, captureWTSConnectStateConnected} {
		for _, session := range sessions {
			if session.User != "" && session.State == state {
				return session, nil
			}
		}
	}
	// Pré-logon: sem nenhum usuário conectado, a sessão do console físico
	// continua existindo e exibindo o desktop de logon — capturável e
	// controlável pelo helper SYSTEM. É o caminho do logon remoto.
	if console != 0xFFFFFFFF {
		return windowsCaptureSession{SessionID: console, State: captureWTSConnectStateActive}, nil
	}
	return windowsCaptureSession{}, fmt.Errorf("não há sessão interativa ativa para capturar")
}

func enumerateWindowsCaptureSessions() ([]windowsCaptureSession, error) {
	var raw *wtsCaptureSessionInfo
	var count uint32
	result, _, callErr := procCaptureWTSEnumerateSessions.Call(0, 0, 1, uintptr(unsafe.Pointer(&raw)), uintptr(unsafe.Pointer(&count)))
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return nil, callErr
		}
		return nil, syscall.EINVAL
	}
	if raw == nil || count == 0 {
		return nil, nil
	}
	defer freeWTSCaptureMemory(unsafe.Pointer(raw))
	sessions := make([]windowsCaptureSession, 0, count)
	for _, row := range unsafe.Slice(raw, int(count)) {
		user, _ := queryWTSCaptureString(row.SessionID, captureWTSInfoUserName)
		sessions = append(sessions, windowsCaptureSession{SessionID: row.SessionID, State: row.State, User: user})
	}
	return sessions, nil
}

func freeWTSCaptureMemory(pointer unsafe.Pointer) {
	if pointer != nil {
		_, _, _ = procCaptureWTSFreeMemory.Call(uintptr(pointer))
	}
}

func queryWTSCaptureString(sessionID uint32, infoClass uint32) (string, error) {
	var buffer *uint16
	var byteCount uint32
	result, _, callErr := procCaptureWTSQuerySessionInfo.Call(0, uintptr(sessionID), uintptr(infoClass), uintptr(unsafe.Pointer(&buffer)), uintptr(unsafe.Pointer(&byteCount)))
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return "", callErr
		}
		return "", syscall.EINVAL
	}
	if buffer == nil || byteCount < 2 {
		return "", nil
	}
	defer freeWTSCaptureMemory(unsafe.Pointer(buffer))
	return strings.TrimSpace(windows.UTF16PtrToString(buffer)), nil
}

func queryWTSCaptureUserToken(sessionID uint32) (windows.Token, error) {
	var token windows.Token
	result, _, callErr := procCaptureWTSQueryUserToken.Call(uintptr(sessionID), uintptr(unsafe.Pointer(&token)))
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

// duplicateSystemTokenForSession duplica o token do próprio processo — o
// serviço executa como SYSTEM — e o retargeta para a sessão interativa via
// TokenSessionId. É a técnica documentada no estudo do agente DW Service
// (lib_core/src/windows.cpp) usada por todo RMM profissional: o processo
// filho nasce SYSTEM dentro da sessão do usuário, o que o coloca acima da
// UIPI (input injetado alcança processos elevados, como o Gerenciador de
// Tarefas) e lhe dá permissão de anexar ao desktop seguro do UAC e ao desktop
// de logon — requisitos do controle remoto pleno. Requer SeTcbPrivilege,
// presente e habilitado por padrão no SYSTEM. A confiança não se expande: o
// serviço já é SYSTEM e a autorização efetiva continua sendo a do canal
// autenticado servidor→agente.
func duplicateSystemTokenForSession(sessionID uint32) (windows.Token, error) {
	var processToken windows.Token
	access := uint32(captureTokenDuplicate | captureTokenQuery | captureTokenAssignPrimary | captureTokenAdjustDefault)
	if err := windows.OpenProcessToken(windows.CurrentProcess(), access, &processToken); err != nil {
		return 0, fmt.Errorf("abrir token do serviço: %w", err)
	}
	defer processToken.Close()
	const tokenMaximumAllowed = 0x02000000
	var primaryToken windows.Token
	if err := windows.DuplicateTokenEx(processToken, tokenMaximumAllowed, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primaryToken); err != nil {
		return 0, fmt.Errorf("duplicar token do serviço: %w", err)
	}
	const tokenSessionIDClass = 12 // TokenSessionId da TOKEN_INFORMATION_CLASS
	result, _, callErr := procSetTokenInformation.Call(
		uintptr(primaryToken), uintptr(tokenSessionIDClass),
		uintptr(unsafe.Pointer(&sessionID)), unsafe.Sizeof(sessionID),
	)
	if result == 0 {
		primaryToken.Close()
		return 0, fmt.Errorf("retargetar token para a sessão %d: %w", sessionID, syscallErr(callErr))
	}
	return primaryToken, nil
}

// activeConsoleSessionID devolve a sessão do console físico mesmo sem usuário
// logado — pré-requisito do acesso pré-logon. 0xFFFFFFFF indica ausência.
func activeConsoleSessionID() uint32 {
	result, _, _ := procWTSGetActiveConsoleSession.Call()
	return uint32(result)
}

type windowsCaptureHelperOutput struct {
	metadata captureHelperMetadata
	image    []byte
}

func runWindowsCaptureHelper(ctx context.Context, sessionID uint32, request normalizedCaptureRequest) (windowsCaptureHelperOutput, error) {
	stdoutRead, stdoutWrite, err := createInheritableCapturePipe()
	if err != nil {
		return windowsCaptureHelperOutput{}, fmt.Errorf("preparar canal de saída da captura: %w", err)
	}
	defer stdoutRead.Close()
	defer stdoutWrite.Close()
	stderrRead, stderrWrite, err := createInheritableCapturePipe()
	if err != nil {
		return windowsCaptureHelperOutput{}, fmt.Errorf("preparar canal de diagnóstico da captura: %w", err)
	}
	defer stderrRead.Close()
	defer stderrWrite.Close()

	process, err := startWindowsCaptureProcess(sessionID, request, windows.Handle(stdoutWrite.Fd()), windows.Handle(stderrWrite.Fd()))
	if err != nil {
		return windowsCaptureHelperOutput{}, err
	}
	defer windows.CloseHandle(process)
	_ = stdoutWrite.Close()
	_ = stderrWrite.Close()

	type readResult struct {
		data []byte
		err  error
	}
	stdoutChannel := make(chan readResult, 1)
	stderrChannel := make(chan readResult, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(stdoutRead, maxHelperOutputBytes+1))
		stdoutChannel <- readResult{data: data, err: err}
	}()
	go func() {
		data, err := io.ReadAll(io.LimitReader(stderrRead, maxHelperErrorBytes+1))
		stderrChannel <- readResult{data: data, err: err}
	}()

	waitErr := waitForCaptureProcess(ctx, process)
	stdoutResult := <-stdoutChannel
	stderrResult := <-stderrChannel
	stderrText := strings.TrimSpace(string(stderrResult.data))
	if waitErr != nil {
		return windowsCaptureHelperOutput{}, fmt.Errorf("executar captura na sessão interativa: %w", waitErr)
	}
	if stdoutResult.err != nil {
		return windowsCaptureHelperOutput{}, fmt.Errorf("ler resultado da captura: %w", stdoutResult.err)
	}
	if len(stdoutResult.data) > maxHelperOutputBytes {
		return windowsCaptureHelperOutput{}, fmt.Errorf("resultado da captura excede o limite seguro")
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(process, &exitCode); err != nil {
		return windowsCaptureHelperOutput{}, fmt.Errorf("ler código de saída da captura: %w", err)
	}
	if exitCode != 0 {
		message := compactWindowsCaptureStderr(stderrText)
		if message == "" {
			message = fmt.Sprintf("helper de captura terminou com código %d", exitCode)
		}
		return windowsCaptureHelperOutput{}, fmt.Errorf("%s", message)
	}
	output, err := parseWindowsCaptureHelperOutput(stdoutResult.data)
	if err != nil {
		diagnostic := compactWindowsCaptureStderr(stderrText)
		if diagnostic != "" {
			err = fmt.Errorf("%w (%s)", err, diagnostic)
		}
		return windowsCaptureHelperOutput{}, err
	}
	return output, nil
}

func compactWindowsCaptureStderr(stderr string) string {
	message := strings.Join(strings.Fields(stderr), " ")
	if len([]rune(message)) > 240 {
		runes := []rune(message)
		message = string(runes[:239]) + "…"
	}
	return message
}

func waitForCaptureProcess(ctx context.Context, process windows.Handle) error {
	for {
		event, err := windows.WaitForSingleObject(process, 100)
		if err != nil {
			_ = windows.TerminateProcess(process, 1)
			return err
		}
		if event == captureWaitObject0 {
			return nil
		}
		if event != captureWaitTimeout {
			return fmt.Errorf("estado inesperado %d ao aguardar helper de captura", event)
		}
		if ctx.Err() != nil {
			_ = windows.TerminateProcess(process, 1)
			_, _ = windows.WaitForSingleObject(process, 1000)
			return ctx.Err()
		}
	}
}

func createInheritableCapturePipe() (*os.File, *os.File, error) {
	var readHandle windows.Handle
	var writeHandle windows.Handle
	security := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), InheritHandle: 1}
	if err := windows.CreatePipe(&readHandle, &writeHandle, &security, 0); err != nil {
		return nil, nil, err
	}
	if err := windows.SetHandleInformation(readHandle, windows.HANDLE_FLAG_INHERIT, 0); err != nil {
		windows.CloseHandle(readHandle)
		windows.CloseHandle(writeHandle)
		return nil, nil, err
	}
	return os.NewFile(uintptr(readHandle), "capture-pipe-read"), os.NewFile(uintptr(writeHandle), "capture-pipe-write"), nil
}

func startWindowsCaptureProcess(sessionID uint32, request normalizedCaptureRequest, stdoutHandle, stderrHandle windows.Handle) (windows.Handle, error) {
	sessionToken, err := queryWTSCaptureUserToken(sessionID)
	if err != nil {
		return 0, fmt.Errorf("obter token da sessão interativa: %w", err)
	}
	defer sessionToken.Close()
	var primaryToken windows.Token
	desiredAccess := uint32(captureTokenAssignPrimary | captureTokenDuplicate | captureTokenQuery | captureTokenAdjustDefault)
	if err := windows.DuplicateTokenEx(sessionToken, desiredAccess, nil, windows.SecurityImpersonation, windows.TokenPrimary, &primaryToken); err != nil {
		return 0, fmt.Errorf("duplicar token da sessão interativa: %w", err)
	}
	defer primaryToken.Close()
	executable, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("localizar executável do agente: %w", err)
	}
	if stat, err := os.Stat(executable); err != nil || stat.IsDir() {
		return 0, fmt.Errorf("executável do agente não encontrado para a captura")
	}
	commandLine := fmt.Sprintf(`"%s" desktop-capture-helper %d %d %d`, executable, request.MaxWidth, request.MaxHeight, request.JPEGQuality)
	commandLineUTF16, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return 0, err
	}
	desktopUTF16, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return 0, err
	}
	workingDir := captureSystemRoot()
	workingDirUTF16, err := windows.UTF16PtrFromString(filepath.Join(workingDir, "System32"))
	if err != nil {
		return 0, err
	}
	startupInfo := windows.StartupInfo{
		Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Desktop: desktopUTF16, Flags: windows.STARTF_USESTDHANDLES,
		StdOutput: stdoutHandle, StdErr: stderrHandle,
	}
	var processInfo windows.ProcessInformation
	creationFlags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NO_WINDOW)
	if err := windows.CreateProcessAsUser(primaryToken, nil, commandLineUTF16, nil, nil, true, creationFlags, nil, workingDirUTF16, &startupInfo, &processInfo); err != nil {
		return 0, fmt.Errorf("iniciar captura na sessão interativa: %w", err)
	}
	_ = windows.CloseHandle(processInfo.Thread)
	return processInfo.Process, nil
}

func captureSystemRoot() string {
	root := strings.TrimSpace(os.Getenv("SystemRoot"))
	if root == "" {
		root = `C:\Windows`
	}
	return root
}

func parseWindowsCaptureHelperOutput(data []byte) (windowsCaptureHelperOutput, error) {
	if len(data) < 4 {
		return windowsCaptureHelperOutput{}, fmt.Errorf("resultado da captura está incompleto")
	}
	metadataLength := int(binary.BigEndian.Uint32(data[:4]))
	if metadataLength <= 0 || metadataLength > 64*1024 || len(data) < 4+metadataLength {
		return windowsCaptureHelperOutput{}, fmt.Errorf("metadados da captura estão inválidos")
	}
	var metadata captureHelperMetadata
	if err := json.Unmarshal(data[4:4+metadataLength], &metadata); err != nil {
		return windowsCaptureHelperOutput{}, fmt.Errorf("decodificar metadados da captura: %w", err)
	}
	imageData := data[4+metadataLength:]
	if len(imageData) < 4 || len(imageData) > maxEncodedBytes || !jpegData(imageData) {
		return windowsCaptureHelperOutput{}, fmt.Errorf("imagem JPEG da captura está inválida ou excede o limite seguro")
	}
	if metadata.Width == 0 || metadata.Height == 0 || metadata.SourceWidth == 0 || metadata.SourceHeight == 0 {
		return windowsCaptureHelperOutput{}, fmt.Errorf("dimensões da captura estão ausentes nos metadados")
	}
	if metadata.Mechanism == "" {
		metadata.Mechanism = "windows_gdi_session_helper"
	}
	return windowsCaptureHelperOutput{metadata: metadata, image: imageData}, nil
}
