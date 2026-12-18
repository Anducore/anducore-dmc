package deploy

import (
	"strings"
	"testing"
)

func TestNormalizeHostKeyFingerprint(t *testing.T) {
	const canonical = "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	for _, value := range []string{
		canonical,
		"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
	} {
		normalized, err := NormalizeHostKeyFingerprint(value)
		if err != nil {
			t.Fatalf("fingerprint válido rejeitado: %v", err)
		}
		if normalized != canonical {
			t.Fatalf("fingerprint normalizado incorreto: %q", normalized)
		}
	}
	if _, err := NormalizeHostKeyFingerprint("SHA256:invalido"); err == nil {
		t.Fatal("fingerprint inválido aceito")
	}
}

func TestSSHConfigRequiresPinnedHostKey(t *testing.T) {
	_, err := sshConfig(Target{OSType: "linux", Username: "root", AuthMethod: "password", Password: "segredo"})
	if err == nil || !strings.Contains(err.Error(), "host key") {
		t.Fatalf("esperava exigência de host key, obteve: %v", err)
	}
	config, err := sshConfig(Target{OSType: "linux", Username: "root", AuthMethod: "password", Password: "segredo", HostKeySHA256: "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"})
	if err != nil {
		t.Fatalf("configuração válida rejeitada: %v", err)
	}
	if config.HostKeyCallback == nil {
		t.Fatal("callback de verificação de host key ausente")
	}
}

func TestLinuxInstallScriptPreservesExistingIdentity(t *testing.T) {
	script := linuxInstallScript("/tmp/dmc-agent-deploy.deb", "/tmp/dmc-agent-deploy.json")
	if !strings.Contains(script, "if [ ! -f /etc/dmc/dmc-agent.json ]; then install -m 600 '/tmp/dmc-agent-deploy.json' /etc/dmc/dmc-agent.json; fi") {
		t.Fatalf("script não protege configuração/identidade existente: %s", script)
	}
	configIndex := strings.Index(script, "dmc-agent-deploy.json")
	dpkgIndex := strings.Index(script, "dpkg -i '/tmp/dmc-agent-deploy.deb'")
	if configIndex < 0 || dpkgIndex < 0 || configIndex > dpkgIndex {
		t.Fatalf("ordem de instalação inesperada: %s", script)
	}
}
