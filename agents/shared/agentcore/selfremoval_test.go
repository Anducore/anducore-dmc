package agentcore

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/superard/anducore-dmc/agents/shared/uninstallprot"
)

func TestRemoveLocalStateDeletesIdentityAndProtection(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "dmc-agent.json")
	t.Setenv("DMC_AGENT_CONFIG", configPath)

	if err := SaveConfig(configPath, Config{ServerURL: "https://dmc.example", DeviceID: "dev-1", PrivateKey: "k", PublicKey: "p"}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if err := uninstallprot.SaveState(uninstallprot.StatePath(), uninstallprot.State{Enabled: true, Verifiers: []string{"hash"}, Revision: 3}); err != nil {
		t.Fatalf("SaveState: %v", err)
	}

	if err := RemoveLocalState(configPath); err != nil {
		t.Fatalf("RemoveLocalState: %v", err)
	}
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatalf("configuração deveria ter sido removida, stat err = %v", err)
	}
	if _, err := os.Stat(uninstallprot.StatePath()); !os.IsNotExist(err) {
		t.Fatalf("estado de proteção deveria ter sido removido, stat err = %v", err)
	}
}

func TestRemoveLocalStateIdempotent(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "dmc-agent.json")
	t.Setenv("DMC_AGENT_CONFIG", configPath)
	if err := RemoveLocalState(configPath); err != nil {
		t.Fatalf("RemoveLocalState sem estado existente: %v", err)
	}
}
