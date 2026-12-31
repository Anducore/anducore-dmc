package uninstallprot

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/crypto/bcrypt"
)

func verifierFor(t *testing.T, password string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("gerar verificador: %v", err)
	}
	return string(hash)
}

// useTempState aponta o caminho de estado para um diretório temporário,
// imitando a localização ao lado do dmc-agent.json de uma instalação real.
func useTempState(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("DMC_AGENT_CONFIG", filepath.Join(dir, "dmc-agent.json"))
	return filepath.Join(dir, "uninstall-protection.json")
}

func TestStateRoundTrip(t *testing.T) {
	path := useTempState(t)
	state := State{Enabled: true, Verifiers: []string{"abc", "def"}, Revision: 7, UpdatedAt: 123}
	if err := SaveState(path, state); err != nil {
		t.Fatalf("salvar estado: %v", err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatalf("carregar estado: %v", err)
	}
	if !loaded.Enabled || loaded.Revision != 7 || len(loaded.Verifiers) != 2 {
		t.Fatalf("estado divergente: %+v", loaded)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat do estado: %v", err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("permissões do estado deveriam ser restritas: %v", info.Mode().Perm())
		}
	}
}

func TestApplyConfigIgnoresOlderRevision(t *testing.T) {
	useTempState(t)
	first := &agentv1.UninstallProtectionConfig{Enabled: true, PasswordVerifiers: []string{"v2"}, Revision: 2}
	if err := ApplyConfig(first); err != nil {
		t.Fatalf("aplicar configuração inicial: %v", err)
	}
	older := &agentv1.UninstallProtectionConfig{Enabled: false, Revision: 1}
	if err := ApplyConfig(older); err != nil {
		t.Fatalf("aplicar revisão antiga não deve falhar: %v", err)
	}
	loaded, err := LoadState(StatePath())
	if err != nil {
		t.Fatalf("carregar estado: %v", err)
	}
	if !loaded.Enabled || len(loaded.Verifiers) != 1 || loaded.Verifiers[0] != "v2" {
		t.Fatalf("revisão antiga regrediu o estado: %+v", loaded)
	}
}

func TestApplyConfigDisablesProtection(t *testing.T) {
	useTempState(t)
	if err := ApplyConfig(&agentv1.UninstallProtectionConfig{Enabled: true, PasswordVerifiers: []string{"v"}, Revision: 1}); err != nil {
		t.Fatalf("aplicar proteção: %v", err)
	}
	if !ProtectionActive() {
		t.Fatal("proteção deveria estar ativa")
	}
	if err := ApplyConfig(&agentv1.UninstallProtectionConfig{Enabled: false, Revision: 2}); err != nil {
		t.Fatalf("desativar proteção: %v", err)
	}
	if ProtectionActive() {
		t.Fatal("proteção deveria estar desativada após configuração de desligamento")
	}
}

func TestProtectionActiveWithoutStateIsFalse(t *testing.T) {
	useTempState(t)
	if ProtectionActive() {
		t.Fatal("instalação que nunca recebeu configuração não pode estar protegida")
	}
	if !CheckPassword("") {
		t.Fatal("sem estado persistido a desinstalação deve ser permitida")
	}
}

func TestVerifyPassword(t *testing.T) {
	verifier := verifierFor(t, "senha-secreta-123")
	state := State{Enabled: true, Verifiers: []string{verifier}}
	if !VerifyPassword(state, "senha-secreta-123") {
		t.Fatal("senha correta rejeitada")
	}
	if VerifyPassword(state, "senha-errada") {
		t.Fatal("senha incorreta aceita")
	}
	if VerifyPassword(state, "") {
		t.Fatal("senha vazia jamais deve ser aceita")
	}
	// Qualquer verificador do conjunto efetivo autoriza (união dos níveis).
	outro := verifierFor(t, "outra-senha-valida")
	state.Verifiers = append(state.Verifiers, outro)
	if !VerifyPassword(state, "outra-senha-valida") {
		t.Fatal("segundo verificador do conjunto deveria autorizar")
	}
}

func TestGuardAllowsWhenUnprotected(t *testing.T) {
	useTempState(t)
	if code := RunUninstallGuard(nil); code != 0 {
		t.Fatalf("sem proteção a guarda deve permitir, saiu %d", code)
	}
}

func TestGuardPasswordByEnvironment(t *testing.T) {
	useTempState(t)
	verifier := verifierFor(t, "segredo-correto-456")
	if err := ApplyConfig(&agentv1.UninstallProtectionConfig{Enabled: true, PasswordVerifiers: []string{verifier}, Revision: 1}); err != nil {
		t.Fatalf("aplicar configuração: %v", err)
	}

	t.Setenv("DMC_UNINSTALL_PASSWORD", "senha-errada")
	if code := RunUninstallGuard(nil); code == 0 {
		t.Fatal("senha incorreta pela variável de ambiente deveria bloquear")
	}

	t.Setenv("DMC_UNINSTALL_PASSWORD", "segredo-correto-456")
	if code := RunUninstallGuard(nil); code != 0 {
		t.Fatalf("senha correta pela variável de ambiente deveria autorizar, saiu %d", code)
	}
}

func TestGuardPasswordByArgument(t *testing.T) {
	useTempState(t)
	verifier := verifierFor(t, "senha-com espacos")
	if err := ApplyConfig(&agentv1.UninstallProtectionConfig{Enabled: true, PasswordVerifiers: []string{verifier}, Revision: 1}); err != nil {
		t.Fatalf("aplicar configuração: %v", err)
	}
	t.Setenv("DMC_UNINSTALL_PASSWORD", "")
	if code := RunUninstallGuard([]string{"--password=senha-com espacos"}); code != 0 {
		t.Fatalf("senha com espaços por argumento deveria autorizar, saiu %d", code)
	}
	if code := RunUninstallGuard([]string{"--password", "senha-com espacos"}); code != 0 {
		t.Fatalf("senha por argumento separado deveria autorizar, saiu %d", code)
	}
}

func TestClearStateDisablesProtection(t *testing.T) {
	useTempState(t)
	if err := ApplyConfig(&agentv1.UninstallProtectionConfig{Enabled: true, PasswordVerifiers: []string{"v"}, Revision: 1}); err != nil {
		t.Fatalf("aplicar configuração: %v", err)
	}
	ClearState()
	if ProtectionActive() {
		t.Fatal("após ClearState a proteção não pode permanecer ativa")
	}
	if code := RunUninstallGuard(nil); code != 0 {
		t.Fatalf("após ClearState a guarda deve permitir a desinstalação, saiu %d", code)
	}
}

func TestWindowsRemoteUninstallArgsPurgeLocalState(t *testing.T) {
	args := windowsRemoteUninstallArgs("{PRODUCT-1}")
	joined := " " + strings.Join(args, " ") + " "
	for _, want := range []string{
		" msiexec.exe /x {PRODUCT-1} ",
		` reg delete HKLM\SOFTWARE\Anducore\DMC\Agent /f `,
		` rmdir /s /q "%ProgramData%\Anducore\DMC\Agent" `,
		` rmdir "%ProgramData%\Anducore\DMC" `,
		` rmdir "%ProgramData%\Anducore" `,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("argumentos da desinstalação remota sem %q: %v", want, args)
		}
	}
}

func TestLinuxRemoteUninstallScriptPurgesState(t *testing.T) {
	for _, want := range []string{
		"dpkg -P dmc-agent",
		"rm -f /etc/dmc/dmc-agent.json /etc/dmc/uninstall-protection.json",
		"rmdir /etc/dmc",
		"/opt/anducore/dmc-agent",
	} {
		if !strings.Contains(linuxRemoteUninstallScript, want) {
			t.Fatalf("script de desinstalação remota sem %q: %s", want, linuxRemoteUninstallScript)
		}
	}
}
