package deploy

import (
	"strings"
	"testing"
)

// TestWindowsInstallScriptQuotesAllArguments é regressão do erro de parse
// MissingArgument: elementos nus como /i ou /norestart no array do PowerShell
// são lidos como operador de divisão sem operandos e quebram o script inteiro
// antes de o msiexec executar.
func TestWindowsInstallScriptQuotesAllArguments(t *testing.T) {
	script := windowsInstallScript(`C:\Windows\Temp\dmc-deploy\agent.msi`, `C:\Windows\Temp\dmc-deploy\install.log`, Options{
		ServerURL:         "http://servidor-interno:8080",
		EnrollmentCode:    "ABCD-1234",
		AllowInsecureHTTP: true,
	})

	arrayStart := strings.Index(script, "@(")
	if arrayStart < 0 {
		t.Fatalf("script sem array de argumentos: %s", script)
	}
	arrayEnd := strings.Index(script[arrayStart:], ")")
	if arrayEnd < 0 {
		t.Fatalf("array de argumentos não fechado: %s", script)
	}
	arrayEnd += arrayStart
	arrayBody := script[arrayStart+2 : arrayEnd]
	for _, element := range strings.Split(arrayBody, ", ") {
		element = strings.TrimSpace(element)
		if !strings.HasPrefix(element, "'") || !strings.HasSuffix(element, "'") {
			t.Fatalf("elemento sem aspas simples no array do PowerShell: %q", element)
		}
	}
	for _, required := range []string{"'/i'", "'/qn'", "'/norestart'", "'/l*v'", "'SERVERURL=http://servidor-interno:8080'", "'ENROLLMENTCODE=ABCD-1234'", "'ALLOWINSECUREHTTP=1'"} {
		if !strings.Contains(script, required) {
			t.Fatalf("argumento obrigatório ausente ou sem aspas: %s", required)
		}
	}
}

// TestWindowsInstallScriptEscapesSingleQuotes garante que valores com aspas
// simples não quebram a citação do PowerShell.
func TestWindowsInstallScriptEscapesSingleQuotes(t *testing.T) {
	script := windowsInstallScript(`C:\Windows\Temp\dmc-deploy\agent.msi`, `C:\Windows\Temp\dmc-deploy\install.log`, Options{
		ServerURL:      "http://srv/it's",
		EnrollmentCode: "X",
	})
	if !strings.Contains(script, "'SERVERURL=http://srv/it''s'") {
		t.Fatalf("aspas simples não escapadas corretamente: %s", script)
	}
}

// TestWindowsInstallScriptCleansOrphanState é regressão do modo de falha em
// que um dmc-agent.json residual (identidade de instalação anterior, p.ex.
// server_url=localhost) vencia sobre o SERVERURL/ENROLLMENTCODE do bootstrap
// e o agente recém-instalado nunca aparecia para aprovação: o script precisa
// encerrar serviço/processos e remover ProgramData e registro, preservando a
// identidade somente quando o agente existente já aponta para o mesmo
// servidor (reinstall/upgrade sobre instalação saudável).
func TestWindowsInstallScriptCleansOrphanState(t *testing.T) {
	script := windowsInstallScript(`C:\Windows\Temp\dmc-deploy\agent.msi`, `C:\Windows\Temp\dmc-deploy\install.log`, Options{
		ServerURL:      "http://srv/it's",
		EnrollmentCode: "X",
	})
	for _, required := range []string{
		"$serverUrl = 'http://srv/it''s'",
		"dmc-agent.json",
		"$keepIdentity",
		"Stop-Service -Name DMCAgent",
		"'dmc-agent','dmc-stream-h264'",
		"HKLM:\\SOFTWARE\\Anducore\\DMC\\Agent",
		"Anducore\\DMC\\Agent",
		"TrimEnd('/') -eq $serverUrl.TrimEnd('/')",
	} {
		if !strings.Contains(script, required) {
			t.Fatalf("trecho de limpeza ausente no script: %q\n%s", required, script)
		}
	}
	if !strings.HasPrefix(script, "$serverUrl = 'http://srv/it''s'\n") {
		t.Fatalf("definição de $serverUrl deve anteceder a limpeza e o msiexec:\n%s", script)
	}
}

// TestWindowsAgentCleanupLineSingleLine garante que a variante embutida em
// powershell -Command e em install.cmd não contém quebras de linha — um .cmd
// não aceita múltiplas linhas dentro do argumento.
func TestWindowsAgentCleanupLineSingleLine(t *testing.T) {
	line := WindowsAgentCleanupLine()
	if strings.ContainsAny(line, "\r\n") {
		t.Fatalf("variante de linha única contém quebra de linha: %q", line)
	}
	for _, required := range []string{"$stateDir", "$keepIdentity", "DMCAgent", "HKLM:\\SOFTWARE\\Anducore\\DMC\\Agent"} {
		if !strings.Contains(line, required) {
			t.Fatalf("linha de limpeza sem trecho obrigatório %q: %s", required, line)
		}
	}
}
