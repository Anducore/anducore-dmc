//go:build windows

package terminal

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"github.com/anducore/anducore-dmc/agents/windows/agent/shellenv"
	"golang.org/x/sys/windows"
)

const (
	logon32LogonInteractive = 2
	logon32ProviderDefault  = 0
	stillActive             = 259

	maxTerminalUsernameBytes = 320
	maxTerminalDomainBytes   = 256
	maxTerminalPasswordBytes = 1024
)

var (
	advapi32dll                   = windows.NewLazySystemDLL("advapi32.dll")
	procLogonUserW                = advapi32dll.NewProc("LogonUserW")
	userenvdll                    = windows.NewLazySystemDLL("userenv.dll")
	procLoadUserProfileW          = userenvdll.NewProc("LoadUserProfileW")
	procUnloadUserProfileW        = userenvdll.NewProc("UnloadUserProfileW")
	kernel32dll                   = windows.NewLazySystemDLL("kernel32.dll")
	procUpdateProcThreadAttribute = kernel32dll.NewProc("UpdateProcThreadAttribute")
	kernelbasedll                 = windows.NewLazySystemDLL("kernelbase.dll")
	// CreatePseudoConsoleAsUser é exportada pelo Windows, embora não conste no SDK
	// público. Ela cria também o conhost do ConPTY no contexto do usuário; sem
	// isso, o conhost herdaria SYSTEM e aplicativos de console do usuário poderiam
	// falhar em APIs como WriteConsoleInput. Se ela não existir, o modo usuário
	// falha explicitamente em vez de criar um terminal com contexto incorreto.
	procCreatePseudoConsoleAsUser = kernelbasedll.NewProc("CreatePseudoConsoleAsUser")
)

type userConPTY struct {
	console       windows.Handle
	process       windows.Handle
	thread        windows.Handle
	processID     uint32
	inputWrite    windows.Handle
	outputRead    windows.Handle
	token         windows.Token
	profileHandle windows.Handle
	closeOnce     sync.Once
}

type profileInfo struct {
	Size          uint32
	Flags         uint32
	UserName      *uint16
	ProfilePath   *uint16
	DefaultPath   *uint16
	ServerName    *uint16
	PolicyPath    *uint16
	ProfileHandle windows.Handle
}

type terminalUserCredentials struct {
	username string
	domain   string
	upn      bool
	password []byte
}

func normalizeTerminalUserCredentials(username, domain string, password []byte) (terminalUserCredentials, error) {
	username = strings.TrimSpace(username)
	domain = strings.TrimSpace(domain)
	if username == "" {
		return terminalUserCredentials{}, fmt.Errorf("usuário do terminal não informado")
	}
	if len(username) > maxTerminalUsernameBytes {
		return terminalUserCredentials{}, fmt.Errorf("usuário do terminal excede %d bytes", maxTerminalUsernameBytes)
	}
	if len(domain) > maxTerminalDomainBytes {
		return terminalUserCredentials{}, fmt.Errorf("domínio do terminal excede %d bytes", maxTerminalDomainBytes)
	}
	if len(password) == 0 {
		return terminalUserCredentials{}, fmt.Errorf("senha do terminal não informada")
	}
	if len(password) > maxTerminalPasswordBytes {
		return terminalUserCredentials{}, fmt.Errorf("senha do terminal excede %d bytes", maxTerminalPasswordBytes)
	}
	if strings.ContainsAny(username, "\r\n\x00") || strings.ContainsAny(domain, "\r\n\x00") {
		return terminalUserCredentials{}, fmt.Errorf("usuário ou domínio contém caracteres inválidos")
	}

	credentials := terminalUserCredentials{username: username, domain: domain, password: password}
	if strings.Contains(username, "@") {
		credentials.upn = true
		if domain != "" {
			return terminalUserCredentials{}, fmt.Errorf("não informe domínio separado ao usar UPN")
		}
		return credentials, nil
	}
	if strings.Contains(username, `\`) {
		parts := strings.SplitN(username, `\`, 2)
		if parts[0] == "" || parts[1] == "" || strings.Contains(parts[1], "@") {
			return terminalUserCredentials{}, fmt.Errorf("formato de usuário inválido")
		}
		if domain != "" && !strings.EqualFold(domain, parts[0]) {
			return terminalUserCredentials{}, fmt.Errorf("domínio divergente do prefixo do usuário")
		}
		credentials.domain = parts[0]
		credentials.username = parts[1]
		return credentials, nil
	}
	if credentials.domain == "" {
		credentials.domain = "."
	}
	return credentials, nil
}

func passwordUTF16(password []byte) ([]uint16, error) {
	result := make([]uint16, 0, len(password)+1)
	for len(password) > 0 {
		r, size := utf8.DecodeRune(password)
		if r == utf8.RuneError && size == 1 {
			return nil, fmt.Errorf("senha não está em UTF-8 válido")
		}
		password = password[size:]
		if r < 0x10000 {
			result = append(result, uint16(r))
			continue
		}
		r -= 0x10000
		result = append(result, uint16(0xd800+(r>>10)), uint16(0xdc00+(r&0x3ff)))
	}
	return append(result, 0), nil
}

func clearBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

func clearUTF16(value []uint16) {
	for index := range value {
		value[index] = 0
	}
}

func logonUser(credentials terminalUserCredentials) (windows.Token, error) {
	username, err := windows.UTF16PtrFromString(credentials.username)
	if err != nil {
		return 0, err
	}
	var domain *uint16
	if !credentials.upn {
		domain, err = windows.UTF16PtrFromString(credentials.domain)
		if err != nil {
			return 0, err
		}
	}
	password, err := passwordUTF16(credentials.password)
	if err != nil {
		return 0, err
	}
	defer clearUTF16(password)

	var token windows.Token
	result, _, callErr := procLogonUserW.Call(
		uintptr(unsafe.Pointer(username)),
		uintptr(unsafe.Pointer(domain)),
		uintptr(unsafe.Pointer(&password[0])),
		uintptr(logon32LogonInteractive),
		uintptr(logon32ProviderDefault),
		uintptr(unsafe.Pointer(&token)),
	)
	if result == 0 {
		return 0, fmt.Errorf("LogonUser: %w", callErr)
	}
	return token, nil
}

func loadUserProfile(token windows.Token, credentials terminalUserCredentials) (windows.Handle, error) {
	displayName := credentials.username
	if !credentials.upn && credentials.domain != "" && credentials.domain != "." {
		displayName = credentials.domain + `\` + credentials.username
	}
	username, err := windows.UTF16PtrFromString(displayName)
	if err != nil {
		return 0, err
	}
	profile := profileInfo{Size: uint32(unsafe.Sizeof(profileInfo{})), UserName: username}
	result, _, callErr := procLoadUserProfileW.Call(uintptr(token), uintptr(unsafe.Pointer(&profile)))
	if result == 0 {
		return 0, fmt.Errorf("LoadUserProfile: %w", callErr)
	}
	return profile.ProfileHandle, nil
}

func unloadUserProfile(token windows.Token, profileHandle windows.Handle) error {
	result, _, callErr := procUnloadUserProfileW.Call(uintptr(token), uintptr(profileHandle))
	if result == 0 {
		return fmt.Errorf("UnloadUserProfile: %w", callErr)
	}
	return nil
}

func sortEnvironment(environment []string) []string {
	result := append([]string(nil), environment...)
	sort.Slice(result, func(left, right int) bool {
		leftName, _, _ := strings.Cut(result[left], "=")
		rightName, _, _ := strings.Cut(result[right], "=")
		return strings.ToUpper(leftName) < strings.ToUpper(rightName)
	})
	return result
}

func environmentValue(environment []string, wanted string) string {
	for _, item := range environment {
		name, value, found := strings.Cut(item, "=")
		if found && strings.EqualFold(name, wanted) {
			return value
		}
	}
	return ""
}

func expandEnvironmentValue(value string, values map[string]string, selfName string) string {
	if !strings.Contains(value, "%") {
		return value
	}
	var result strings.Builder
	result.Grow(len(value))
	for index := 0; index < len(value); {
		if value[index] != '%' {
			result.WriteByte(value[index])
			index++
			continue
		}
		closingOffset := strings.IndexByte(value[index+1:], '%')
		if closingOffset < 0 {
			result.WriteString(value[index:])
			break
		}
		end := index + 1 + closingOffset
		name := value[index+1 : end]
		replacement, found := values[strings.ToUpper(name)]
		if !found || name == "" || strings.EqualFold(name, selfName) {
			result.WriteString(value[index : end+1])
		} else {
			result.WriteString(replacement)
		}
		index = end + 1
	}
	return result.String()
}

// expandEnvironment resolve referências REG_EXPAND_SZ comuns como %USERPROFILE%
// antes de montar o bloco Unicode. CreateEnvironmentBlock pode preservar algumas
// referências dependentes da ordem de leitura do registro; PATH não expande esse
// aninhamento dinamicamente durante a resolução de executáveis.
func expandEnvironment(environment []string) []string {
	result := append([]string(nil), environment...)
	values := map[string]string{}
	for _, entry := range result {
		name, value, found := strings.Cut(entry, "=")
		if found {
			values[strings.ToUpper(name)] = value
		}
	}
	for pass := 0; pass < 8; pass++ {
		changed := false
		for index, entry := range result {
			name, value, found := strings.Cut(entry, "=")
			if !found || !strings.Contains(value, "%") {
				continue
			}
			expanded := expandEnvironmentValue(value, values, name)
			if expanded == value {
				continue
			}
			result[index] = name + "=" + expanded
			values[strings.ToUpper(name)] = expanded
			changed = true
		}
		if !changed {
			break
		}
	}
	return result
}

func environmentBlock(environment []string) (*uint16, error) {
	environment = sortEnvironment(environment)
	var block []uint16
	for _, entry := range environment {
		if entry == "" || strings.ContainsRune(entry, 0) {
			continue
		}
		encoded, err := windows.UTF16FromString(entry)
		if err != nil {
			return nil, err
		}
		block = append(block, encoded[:len(encoded)-1]...)
		block = append(block, 0)
	}
	block = append(block, 0)
	return &block[0], nil
}

// updatePseudoConsoleAttribute chama UpdateProcThreadAttribute diretamente
// porque o valor PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE é o handle em si, não um
// ponteiro. Passar pela conversão unsafe.Pointer exigida pelo wrapper de x/sys
// produz falso positivo permanente no vet.
func updatePseudoConsoleAttribute(list *windows.ProcThreadAttributeList, console windows.Handle) error {
	result, _, callErr := procUpdateProcThreadAttribute.Call(
		uintptr(unsafe.Pointer(list)),
		0,
		windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE,
		uintptr(console),
		unsafe.Sizeof(console),
		0,
		0,
	)
	if result == 0 {
		return callErr
	}
	return nil
}

func createPseudoConsoleForUser(token windows.Token, coord windows.Coord, input, output windows.Handle, console *windows.Handle) error {
	if err := procCreatePseudoConsoleAsUser.Find(); err != nil {
		return fmt.Errorf("CreatePseudoConsoleAsUser indisponível neste Windows")
	}
	result, _, _ := procCreatePseudoConsoleAsUser.Call(
		uintptr(token),
		uintptr(*(*uint32)(unsafe.Pointer(&coord))),
		uintptr(input),
		uintptr(output),
		0,
		uintptr(unsafe.Pointer(console)),
	)
	if uint32(result) != 0 {
		return syscall.Errno(uint32(result))
	}
	return nil
}

func closeHandle(handle windows.Handle) error {
	if handle == 0 || handle == windows.InvalidHandle {
		return nil
	}
	return windows.CloseHandle(handle)
}

func createUserConPTY(commandLine string, cols, rows int, username, domain string, password []byte) (*userConPTY, error) {
	defer clearBytes(password)
	credentials, err := normalizeTerminalUserCredentials(username, domain, password)
	if err != nil {
		return nil, err
	}

	token, err := logonUser(credentials)
	if err != nil {
		return nil, fmt.Errorf("autenticar usuário do terminal: %w", err)
	}

	success := false
	profileHandle := windows.Handle(0)
	inputRead := windows.Handle(0)
	inputWrite := windows.Handle(0)
	outputRead := windows.Handle(0)
	outputWrite := windows.Handle(0)
	console := windows.Handle(0)
	var processInfo windows.ProcessInformation
	defer func() {
		if success {
			return
		}
		_ = closeHandle(inputRead)
		_ = closeHandle(inputWrite)
		_ = closeHandle(outputRead)
		_ = closeHandle(outputWrite)
		if console != 0 {
			windows.ClosePseudoConsole(console)
		}
		_ = closeHandle(processInfo.Process)
		_ = closeHandle(processInfo.Thread)
		if profileHandle != 0 {
			_ = unloadUserProfile(token, profileHandle)
		}
		_ = windows.CloseHandle(windows.Handle(token))
	}()

	profileHandle, err = loadUserProfile(token, credentials)
	if err != nil {
		return nil, fmt.Errorf("carregar perfil do usuário: %w", err)
	}
	environment, err := token.Environ(false)
	if err != nil {
		return nil, fmt.Errorf("montar ambiente do usuário: %w", err)
	}
	environment = terminalEnvironment(shellenv.WithDesktopAppInstallerPath(expandEnvironment(environment)))
	envBlock, err := environmentBlock(environment)
	if err != nil {
		return nil, fmt.Errorf("serializar ambiente do usuário: %w", err)
	}

	if err := windows.CreatePipe(&inputRead, &inputWrite, nil, 0); err != nil {
		return nil, fmt.Errorf("criar pipe de entrada ConPTY: %w", err)
	}
	if err := windows.CreatePipe(&outputRead, &outputWrite, nil, 0); err != nil {
		return nil, fmt.Errorf("criar pipe de saída ConPTY: %w", err)
	}
	coord := windows.Coord{X: int16(cols), Y: int16(rows)}
	if err := createPseudoConsoleForUser(token, coord, inputRead, outputWrite, &console); err != nil {
		return nil, fmt.Errorf("CreatePseudoConsoleAsUser: %w", err)
	}

	attributeList, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, fmt.Errorf("criar lista de atributos ConPTY: %w", err)
	}
	defer attributeList.Delete()
	if err := updatePseudoConsoleAttribute(attributeList.List(), console); err != nil {
		return nil, fmt.Errorf("associar processo ao ConPTY: %w", err)
	}
	startupInfo := &windows.StartupInfoEx{
		StartupInfo:             windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfoEx{})), Flags: windows.STARTF_USESTDHANDLES},
		ProcThreadAttributeList: attributeList.List(),
	}

	commandLineUTF16, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return nil, err
	}
	workDir := environmentValue(environment, "USERPROFILE")
	if workDir != "" {
		if info, statErr := os.Stat(workDir); statErr != nil || !info.IsDir() {
			workDir = ""
		}
	}
	var workDirUTF16 *uint16
	if workDir != "" {
		workDirUTF16, err = windows.UTF16PtrFromString(workDir)
		if err != nil {
			return nil, err
		}
	}

	creationFlags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcessAsUser(token, nil, commandLineUTF16, nil, nil, false, creationFlags, envBlock, workDirUTF16, &startupInfo.StartupInfo, &processInfo); err != nil {
		return nil, fmt.Errorf("CreateProcessAsUser: %w", err)
	}

	// O pseudoconsole retém as extremidades consumidas por ele. O agente mantém
	// somente a escrita de entrada e a leitura de saída usadas pelo stream remoto.
	_ = closeHandle(inputRead)
	inputRead = 0
	_ = closeHandle(outputWrite)
	outputWrite = 0

	result := &userConPTY{
		console: console, process: processInfo.Process, thread: processInfo.Thread, processID: processInfo.ProcessId,
		inputWrite: inputWrite, outputRead: outputRead, token: token, profileHandle: profileHandle,
	}
	processInfo.Process = 0
	processInfo.Thread = 0
	success = true
	return result, nil
}

func (pty *userConPTY) Read(data []byte) (int, error) {
	var read uint32
	err := windows.ReadFile(pty.outputRead, data, &read, nil)
	return int(read), err
}

func (pty *userConPTY) Write(data []byte) (int, error) {
	var written uint32
	err := windows.WriteFile(pty.inputWrite, data, &written, nil)
	return int(written), err
}

func (pty *userConPTY) Resize(width, height int) error {
	return windows.ResizePseudoConsole(pty.console, windows.Coord{X: int16(width), Y: int16(height)})
}

func (pty *userConPTY) Wait(ctx context.Context) (uint32, error) {
	for {
		if err := ctx.Err(); err != nil {
			return stillActive, err
		}
		result, _ := windows.WaitForSingleObject(pty.process, 1000)
		if result != uint32(windows.WAIT_TIMEOUT) {
			var exitCode uint32 = stillActive
			err := windows.GetExitCodeProcess(pty.process, &exitCode)
			return exitCode, err
		}
	}
}

func (pty *userConPTY) Pid() int {
	return int(pty.processID)
}

func (pty *userConPTY) Close() error {
	var firstErr error
	pty.closeOnce.Do(func() {
		if pty.console != 0 {
			windows.ClosePseudoConsole(pty.console)
			pty.console = 0
		}
		for _, handle := range []windows.Handle{pty.process, pty.thread, pty.inputWrite, pty.outputRead} {
			if err := closeHandle(handle); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		pty.process = 0
		pty.thread = 0
		pty.inputWrite = 0
		pty.outputRead = 0
		if pty.profileHandle != 0 {
			if err := unloadUserProfile(pty.token, pty.profileHandle); err != nil && firstErr == nil {
				firstErr = err
			}
			pty.profileHandle = 0
		}
		if pty.token != 0 {
			if err := windows.CloseHandle(windows.Handle(pty.token)); err != nil && firstErr == nil {
				firstErr = err
			}
			pty.token = 0
		}
	})
	return firstErr
}
