package uninstallprot

import (
	"fmt"
	"os"
	"strings"
)

// RunUninstallGuard é o ponto de entrada do subcomando interno
// `uninstall-guard`, invocado pelos fluxos de desinstalação da plataforma
// (custom action do MSI no Windows, prerm do pacote DEB no Linux) antes de
// remover qualquer arquivo. Código de saída zero autoriza a desinstalação;
// qualquer outro código a bloqueia.
//
// Ordem de verificação:
//  1. sem proteção ativa (ausente, desabilitada ou sem verificadores): permite;
//  2. senha fornecida não interativamente (--password ou variável de ambiente
//     DMC_UNINSTALL_PASSWORD): valida e encerra sem prompt — errada falha
//     imediatamente para não pendurar automações;
//  3. prompt interativo na plataforma, quando houver sessão/terminal.
func RunUninstallGuard(args []string) int {
	state, err := LoadState(StatePath())
	if err != nil || !state.Enabled || len(state.Verifiers) == 0 {
		return 0
	}

	password := strings.TrimSpace(os.Getenv("DMC_UNINSTALL_PASSWORD"))
	provided := password != ""
	for index := 0; index < len(args); index++ {
		if args[index] == "--password" && index+1 < len(args) {
			if args[index+1] != "" {
				password = args[index+1]
				provided = true
			}
			index++
			continue
		}
		if strings.HasPrefix(args[index], "--password=") {
			if value := strings.TrimPrefix(args[index], "--password="); value != "" {
				password = value
				provided = true
			}
		}
	}
	if provided {
		if VerifyPassword(state, password) {
			return 0
		}
		fmt.Fprintln(os.Stderr, "desinstalação bloqueada: a senha de desinstalação informada está incorreta")
		return 1
	}

	verified, promptErr := promptUninstallPassword(state)
	if promptErr != nil {
		fmt.Fprintf(os.Stderr, "desinstalação bloqueada: %s\n", promptErr.Error())
		return 1
	}
	if !verified {
		fmt.Fprintln(os.Stderr, "desinstalação bloqueada: senha de desinstalação não confirmada")
		return 1
	}
	return 0
}
