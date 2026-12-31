package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAppliesEnvironmentOverrides(t *testing.T) {
	t.Setenv("DMC_HTTP_ADDRESS", "127.0.0.1:9090")
	t.Setenv("DMC_SECURE_COOKIES", "true")

	cfg, err := Load(filepath.Join(t.TempDir(), "inexistente.json"))
	if err != nil {
		t.Fatalf("carregar configuração: %v", err)
	}
	if cfg.HTTPAddress != "127.0.0.1:9090" {
		t.Fatalf("http_address=%q", cfg.HTTPAddress)
	}
	if !cfg.SecureCookies {
		t.Fatal("secure_cookies não foi aplicado")
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dmc-server.json")
	if err := os.WriteFile(path, []byte(`{"unknown":true}`), 0o600); err != nil {
		t.Fatalf("gravar configuração de teste: %v", err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("campo desconhecido foi aceito")
	}
}

func TestLoadMigratesLegacyManifestHost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dmc-server.json")
	if err := os.WriteFile(path, []byte(`{"update_manifest_url":"https://superard.github.io/anducore-dmc/updates/server-updates.json"}`), 0o600); err != nil {
		t.Fatalf("gravar configuração de teste: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("carregar configuração: %v", err)
	}
	if cfg.UpdateManifestURL != "https://anducore.github.io/anducore-dmc/updates/server-updates.json" {
		t.Fatalf("update_manifest_url=%q", cfg.UpdateManifestURL)
	}
}

func TestLoadAcceptsUTF8BOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dmc-server.json")
	content := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"http_address":"127.0.0.1:18081"}`)...)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("gravar configuração de teste: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("carregar configuração com BOM: %v", err)
	}
	if cfg.HTTPAddress != "127.0.0.1:18081" {
		t.Fatalf("http_address=%q", cfg.HTTPAddress)
	}
}
