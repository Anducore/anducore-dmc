//go:build windows

package desktopcapture

import (
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// invokeServiceSAS aciona Ctrl+Alt+Del de verdade a partir do processo do
// serviço do agente (sessão 0, iniciado pelo SCM). A sequência não pode ser
// injetada por SendInput — o Windows a bloqueia de propósito contra simulação
// por software — e a API documentada SendSAS (sas.dll) só é honrada quando o
// chamador é um processo de serviço: evidência de campo consistente (RustDesk,
// DW Service, FreeRDP e relatos medidos) mostra que um processo SYSTEM filho
// do serviço, executando na sessão interativa, tem a chamada ignorada
// silenciosamente. Por isso o helper da sessão não pode acionar o SAS — o
// evento ctrl_alt_del é interceptado no processo do agente, que é serviço de
// verdade, e chega aqui.
//
// A política SoftwareSASGeneration precisa permitir serviços (1 ou 3); na
// prática das implementações de referência, a chave é escrita temporariamente
// em volta da chamada e restaurada (ou removida) em seguida.
func invokeServiceSAS() {
	procSendSAS := windows.NewLazySystemDLL("sas.dll").NewProc("SendSAS")
	if err := procSendSAS.Find(); err != nil {
		return
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`,
		registry.READ|registry.WRITE)
	if err != nil {
		return
	}
	defer key.Close()
	oldValue, _, readErr := key.GetIntegerValue("SoftwareSASGeneration")
	existed := readErr == nil
	needWrite := !existed || (oldValue != 1 && oldValue != 3)
	if needWrite {
		if err := key.SetDWordValue("SoftwareSASGeneration", 1); err != nil {
			return
		}
	}
	// FALSE: o chamador é um serviço, não um aplicativo de usuário — semântica
	// documentada e confirmada pelas implementações de referência.
	_, _, _ = procSendSAS.Call(0)
	if needWrite {
		// A avaliação da política pelo winlogon pode ser posterior ao retorno
		// da chamada — espera curta antes de restaurar para não invalidar o
		// próprio pedido. A operação é rara; o custo é irrelevante.
		time.Sleep(500 * time.Millisecond)
		if existed {
			_ = key.SetDWordValue("SoftwareSASGeneration", uint32(oldValue))
		} else {
			_ = key.DeleteValue("SoftwareSASGeneration")
		}
	}
}
