//go:build windows

package uninstallprot

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Prompt de senha da desinstalação exibido dentro da sessão interativa do
// usuário local. Usa CredUIPromptForCredentialsW — a caixa de diálogo de
// credenciais nativa e legítima do próprio Windows — em vez de interface
// construída manualmente. O usuário local é quem está desinstalando; por isso
// a validação ocorre no próprio helper, que lê os verificadores persistidos
// e devolve o veredito pelo código de saída: 0 autorizado, 2 cancelado,
// 3 tentativas esgotadas, 1 erro operacional.

const (
	creduiFlagsGenericCredentials = 0x00001
	creduiFlagsDoNotPersist       = 0x00002
	creduiFlagsAlwaysShowUI       = 0x00080
	creduiFlagsIncorrectPassword  = 0x10000

	creduiMaxUsernameLength = 513
	creduiMaxPasswordLength = 256

	winErrorCancelled    = 1223
	winErrorLogonFailure = 1326

	maxUninstallPromptAttemptsWindows = 5
)

type creduiInfoW struct {
	cbSize         uint32
	hwndParent     uintptr
	pszMessageText *uint16
	pszCaptionText *uint16
	hbmBanner      uintptr
}

var (
	creduiDLL                 = windows.NewLazySystemDLL("credui.dll")
	procCredUIPromptForCreds  = creduiDLL.NewProc("CredUIPromptForCredentialsW")
	uninstallPromptCaption, _ = windows.UTF16PtrFromString("Anducore DMC — desinstalação protegida")
	uninstallPromptMessage, _ = windows.UTF16PtrFromString("O agente Anducore DMC é protegido contra desinstalação. Informe a senha de desinstalação definida no servidor DMC para continuar.")
)

// RunUninstallPrompt é o ponto de entrada do subcomando interno
// `uninstall-prompt`, executado dentro da sessão interativa do usuário.
func RunUninstallPrompt() int {
	state, err := LoadState(StatePath())
	if err != nil || !state.Enabled || len(state.Verifiers) == 0 {
		return 0
	}

	username := make([]uint16, creduiMaxUsernameLength)
	authError := uint32(0)
	for attempt := 1; attempt <= maxUninstallPromptAttemptsWindows; attempt++ {
		passwordBuffer := make([]uint16, creduiMaxPasswordLength)
		save := int32(0)
		info := creduiInfoW{
			cbSize:         uint32(unsafe.Sizeof(creduiInfoW{})),
			pszMessageText: uninstallPromptMessage,
			pszCaptionText: uninstallPromptCaption,
		}
		flags := uint32(creduiFlagsGenericCredentials | creduiFlagsAlwaysShowUI | creduiFlagsDoNotPersist | creduiFlagsIncorrectPassword)
		targetName, _ := windows.UTF16PtrFromString("Anducore DMC Agent")
		result, _, _ := procCredUIPromptForCreds.Call(
			uintptr(unsafe.Pointer(&info)),
			uintptr(unsafe.Pointer(targetName)),
			0,
			uintptr(authError),
			uintptr(unsafe.Pointer(&username[0])),
			uintptr(creduiMaxUsernameLength),
			uintptr(unsafe.Pointer(&passwordBuffer[0])),
			uintptr(creduiMaxPasswordLength),
			uintptr(unsafe.Pointer(&save)),
			uintptr(flags),
		)
		password := windows.UTF16ToString(passwordBuffer)
		zeroUint16(passwordBuffer)
		if result == winErrorCancelled {
			return 2
		}
		if result != 0 {
			return 1
		}
		if VerifyPassword(state, password) {
			return 0
		}
		if attempt == maxUninstallPromptAttemptsWindows {
			return 3
		}
		authError = winErrorLogonFailure
	}
	return 3
}

func zeroUint16(data []uint16) {
	for index := range data {
		data[index] = 0
	}
}
