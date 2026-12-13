package update

import (
	"strings"
	"testing"
)

func TestNormalizeArch(t *testing.T) {
	tests := map[string]string{
		"amd64":   "amd64",
		"x86_64":  "amd64",
		"x64":     "amd64",
		"arm64":   "arm64",
		"aarch64": "arm64",
	}
	for input, expected := range tests {
		if got := NormalizeArch(input); got != expected {
			t.Fatalf("NormalizeArch(%q)=%q, esperado %q", input, got, expected)
		}
	}
}

func TestApplyScriptUsesDpkgAndRecovery(t *testing.T) {
	script := ApplyScript("/var/lib/dmc-agent/updates/dmc-agent_0.1.41_amd64.deb", "/var/lib/dmc-agent/updates/apply-agent-update.log")
	for _, expected := range []string{
		"dpkg -i '/var/lib/dmc-agent/updates/dmc-agent_0.1.41_amd64.deb'",
		"dpkg_exit_code=$rc",
		"systemctl start dmc-agent.service || true",
		"exec >>'/var/lib/dmc-agent/updates/apply-agent-update.log' 2>&1",
	} {
		if !strings.Contains(script, expected) {
			t.Fatalf("script não contém %q:\n%s", expected, script)
		}
	}
}

func TestApplyScriptQuotesSingleQuotes(t *testing.T) {
	script := ApplyScript("/tmp/pacote'com-aspa.deb", "/tmp/log'com-aspa")
	if !strings.Contains(script, `pacote'\''com-aspa.deb`) || !strings.Contains(script, `log'\''com-aspa`) {
		t.Fatalf("script não contém escape shell esperado:\n%s", script)
	}
}
