package uninstallprot

// Linhas de comando disparadas pela desinstalação remota, mantidas fora dos
// arquivos por plataforma para poderem ser verificadas em teste em qualquer
// sistema operacional.

// windowsRemoteUninstallArgs monta a linha do `cmd /c` que remove o agente
// por completo: `msiexec /x` seguido da limpeza do estado que a desinstalação
// preserva deliberadamente — a pasta de estado em %ProgramData% e a chave de
// bootstrap do registro — para que a desinstalação via servidor não deixe
// resíduos. O encadeamento com && só limpa se o msiexec concluir; os
// diretórios-pai só são removidos se vazios, preservando qualquer outro
// produto Anducore na mesma máquina.
func windowsRemoteUninstallArgs(productCode string) []string {
	return []string{"/c",
		"timeout", "/t", "3", "/nobreak", ">nul",
		"&&", "msiexec.exe", "/x", productCode, "/qn", "/norestart",
		"&&", "reg", "delete", `HKLM\SOFTWARE\Anducore\DMC\Agent`, "/f",
		"&&", "rmdir", "/s", "/q", `"%ProgramData%\Anducore\DMC\Agent"`,
		"&&", "rmdir", `"%ProgramData%\Anducore\DMC"`,
		"&&", "rmdir", `"%ProgramData%\Anducore"`,
	}
}

// linuxRemoteUninstallScript remove o pacote por completo: `dpkg -P` (purge,
// que também remove conffiles) seguido da limpeza do estado criado em tempo
// de execução que o dpkg não conhece — a configuração e a proteção de
// desinstalação em /etc/dmc. Os comandos são separados por `;` para que a
// limpeza execute mesmo se o dpkg falhar; os rmdirs sem -r só apagam pastas
// vazias, preservando conteúdo que não seja do agente.
const linuxRemoteUninstallScript = "sleep 3; " +
	"dpkg -P dmc-agent >/var/log/dmc-agent-uninstall.log 2>&1; " +
	"rm -f /etc/dmc/dmc-agent.json /etc/dmc/uninstall-protection.json; " +
	"rmdir /etc/dmc 2>/dev/null; " +
	"rmdir --ignore-fail-on-non-empty /opt/anducore/dmc-agent /opt/anducore 2>/dev/null; " +
	"true"
