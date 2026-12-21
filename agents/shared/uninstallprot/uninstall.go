package uninstallprot

import "runtime"

// PerformRemoteUninstall executa a autodesinstalação ordenada pelo servidor
// através do canal autenticado. Como a autorização efetiva é a decisão
// administrativa no servidor — autenticada mutuamente pelo canal — a senha
// local é dispensada: o estado de proteção é removido antes de disparar o
// desinstalador, fazendo a guarda da plataforma deixar o fluxo passar. O
// desinstalador é disparado com atraso curto em processo separado que
// sobrevive à parada do serviço, dando tempo de a confirmação `started`
// chegar ao servidor. Retorna erro somente quando o disparo não pôde ser
// realizado; nesse caso o estado de proteção é restaurado em melhor esforço
// pelo próprio agente na próxima sincronização de configuração.
func PerformRemoteUninstall() error {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		return errUnsupportedPlatform
	}
	ClearState()
	return launchPlatformUninstaller()
}
