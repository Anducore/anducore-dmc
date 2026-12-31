//go:build linux

package remoteconsent

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
)

type linuxInteractivePromptPayload struct {
	Mode           string `json:"mode"`
	Operation      string `json:"operation"`
	Detail         string `json:"detail"`
	RequestedBy    string `json:"requested_by"`
	TimeoutSeconds uint32 `json:"timeout_seconds"`
}

// RunInteractiveHelper executa dentro da sessao grafica do usuario, com as
// credenciais dela, e apresenta o dialogo nativo X11 do consentimento local.
// Codigos de saida: 0 aprovado/apresentado; 1 recusado ou tempo limite;
// 2 uso invalido; 3 falha de conexao com o servidor X (o processo servico
// usa esse codigo para acionar o caminho legado zenity/kdialog).
func RunInteractiveHelper(args []string) int {
	if len(args) != 1 {
		return 2
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(args[0])
	if err != nil {
		return 2
	}
	var payload linuxInteractivePromptPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return 2
	}
	request := agentcore.LocalConsentRequest{
		Mode: payload.Mode, Operation: payload.Operation, Detail: payload.Detail,
		RequestedBy: payload.RequestedBy, TimeoutSeconds: payload.TimeoutSeconds,
	}
	text := promptText(request)
	if payload.Mode == "consent" {
		approved, displayFailed := showX11ConsentDialog(text, payload.TimeoutSeconds)
		if displayFailed {
			_, _ = fmt.Fprintln(os.Stderr, "dialogo nativo indisponivel: sem conexao com o servidor X da sessao")
			return 3
		}
		if approved {
			return 0
		}
		return 1
	}
	if !showX11IndicationDialog(text) {
		return 3
	}
	return 0
}
