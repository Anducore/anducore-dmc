package inventory

import (
	"strings"
	"testing"
)

func TestStartupProgramIDStableAndDistinct(t *testing.T) {
	first := startupProgramID("registry_run", "system", `HKLM\Software\Example`, "App")
	if first != startupProgramID("registry_run", "system", `HKLM\Software\Example`, "App") {
		t.Fatal("o ID deve ser estável para a mesma identidade canônica")
	}
	if first == startupProgramID("registry_run", "user", `HKLM\Software\Example`, "App") {
		t.Fatal("escopo diferente deve produzir ID diferente")
	}
}

func TestParseDesktopAutostart(t *testing.T) {
	parsed := parseDesktopAutostart(`[Desktop Entry]
Type=Application
Name=Example App
Exec=/opt/example/bin/start --silent
Hidden=true
X-GNOME-Autostart-enabled=false
[Other]
Name=Wrong
`)
	if parsed.Name != "Example App" || parsed.Exec != "/opt/example/bin/start --silent" {
		t.Fatalf("valores não interpretados: %+v", parsed)
	}
	if !parsed.Hidden || !parsed.GNOMEAutostartSet || parsed.GNOMEAutostartBool {
		t.Fatalf("flags não interpretadas: %+v", parsed)
	}
}

func TestUpsertDesktopEntryKeyReplacesInsideDesktopEntry(t *testing.T) {
	updated := upsertDesktopEntryKey(`[Desktop Entry]
Name=Example
Hidden=false
[Other]
Hidden=true
`, "Hidden", "true")
	if !strings.Contains(updated, "[Desktop Entry]\nName=Example\nHidden=true\n[Other]\nHidden=true") {
		t.Fatalf("chave não substituída somente na seção correta:\n%s", updated)
	}
}

func TestUpsertDesktopEntryKeyAddsBeforeNextSection(t *testing.T) {
	updated := upsertDesktopEntryKey(`[Desktop Entry]
Name=Example
[Other]
Key=Value
`, "Hidden", "true")
	if !strings.Contains(updated, "Name=Example\nHidden=true\n[Other]") {
		t.Fatalf("chave não inserida antes da próxima seção:\n%s", updated)
	}
}

func TestUpsertDesktopEntryKeyCreatesSectionWhenMissing(t *testing.T) {
	updated := upsertDesktopEntryKey("# comment\n", "Hidden", "true")
	if !strings.Contains(updated, "[Desktop Entry]\nHidden=true") {
		t.Fatalf("seção não criada:\n%s", updated)
	}
}

func TestUpsertDesktopEntryKeyRemovesDuplicateKeysInDesktopEntry(t *testing.T) {
	updated := upsertDesktopEntryKey(`[Desktop Entry]
Name=Example
Hidden=true
Hidden=false
`, "Hidden", "true")
	if strings.Count(updated, "Hidden=") != 1 || !strings.Contains(updated, "Hidden=true") {
		t.Fatalf("chaves duplicadas não foram consolidadas:\n%s", updated)
	}
}
