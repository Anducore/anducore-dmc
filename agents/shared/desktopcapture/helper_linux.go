//go:build linux

package desktopcapture

import (
	"fmt"
	"os"
)

// RunDesktopCaptureHelper executa dentro da sessão do usuário, com as
// credenciais e o ambiente dela, nunca como root. Subcomandos:
// x11 — captura nativa da tela raiz X11 escrevendo PNG em stdout.
// portal — captura pela interface Screenshot do portal XDG escrevendo PNG em stdout.
// portal-probe — verifica a presença do portal na sessão sem capturar.
func RunDesktopCaptureHelper(args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(os.Stderr, "modo do helper de captura não informado")
		return 2
	}
	switch args[0] {
	case "x11":
		if err := captureX11Native(os.Stdout); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err.Error())
			return 1
		}
		return 0
	case "portal":
		if err := capturePortalXDG(os.Stdout); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err.Error())
			return 1
		}
		return 0
	case "portal-probe":
		if err := probePortalXDG(); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err.Error())
			return 1
		}
		return 0
	default:
		_, _ = fmt.Fprintln(os.Stderr, "modo de helper de captura desconhecido")
		return 2
	}
}
