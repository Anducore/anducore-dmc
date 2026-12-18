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
	arrayEnd := strings.Index(script, ")")
	if arrayStart < 0 || arrayEnd < 0 {
		t.Fatalf("script sem array de argumentos: %s", script)
	}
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
