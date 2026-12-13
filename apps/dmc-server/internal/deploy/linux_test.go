package deploy

import (
	"strings"
	"testing"
)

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
