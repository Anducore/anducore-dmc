package httpapi

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/apps/portal-api/internal/artifacts"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/config"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

func newPortalDownloadTestHandler(t *testing.T) (http.Handler, *captureEmailSender) {
	t.Helper()
	content := []byte("msi de teste")
	artifactDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(artifactDir, "files"), 0o755); err != nil {
		t.Fatalf("criar diretório de artefatos: %v", err)
	}
	sum := sha256.Sum256(content)
	artifact := artifacts.Artifact{
		ID:          "server-windows-x64-0-1-20",
		Product:     "server",
		Name:        "Servidor DMC",
		Description: "Instalador de teste",
		Version:     "0.1.20",
		OS:          "windows",
		Arch:        "x64",
		Channel:     "stable",
		File:        "files/server-windows-x64-0-1-20.msi",
		FileName:    "Anducore-DMC-Server-0.1.20-x64.msi",
		ContentType: "application/x-msi",
		SizeBytes:   int64(len(content)),
		SHA256:      hex.EncodeToString(sum[:]),
		ReleasedAt:  time.Now().UTC().Format(time.RFC3339Nano),
	}
	if err := os.WriteFile(filepath.Join(artifactDir, filepath.FromSlash(artifact.File)), content, 0o644); err != nil {
		t.Fatalf("escrever artefato: %v", err)
	}
	manifest := artifacts.Manifest{SchemaVersion: 1, GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano), Artifacts: []artifacts.Artifact{artifact}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("serializar manifesto: %v", err)
	}
	if err := os.WriteFile(filepath.Join(artifactDir, "manifest.json"), data, 0o644); err != nil {
		t.Fatalf("escrever manifesto: %v", err)
	}

	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave de teste: %v", err)
	}
	cfg := config.Default()
	cfg.Environment = "test"
	cfg.ArtifactsDir = artifactDir
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	sender := &captureEmailSender{}
	server := NewServer(cfg, logger, store.NewMemory(), privateKey, publicKey, "test-version", sender)
	return server.Handler(), sender
}

func TestPortalDownloadArtifactsRequireAuthentication(t *testing.T) {
	handler, _ := newPortalDownloadTestHandler(t)
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/downloads", nil, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("listagem sem autenticação status=%d body=%s", response.Code, response.Body.String())
	}
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/downloads/server-windows-x64-0-1-20/file", nil, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("arquivo sem autenticação status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPortalDownloadArtifactCatalogAndFile(t *testing.T) {
	handler, sender := newPortalDownloadTestHandler(t)
	cookie := createVerifiedAccount(t, handler, sender)

	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/downloads", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("listagem status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	items, ok := decoded["artifacts"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("artifacts inválidos: %#v", decoded["artifacts"])
	}
	item := items[0].(map[string]any)
	if item["id"] != "server-windows-x64-0-1-20" || item["sha256"] == "" || item["file_name"] != "Anducore-DMC-Server-0.1.20-x64.msi" {
		t.Fatalf("metadados inválidos: %#v", item)
	}
	if _, exists := item["file"]; exists {
		t.Fatalf("caminho interno exposto: %#v", item)
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/downloads/server-windows-x64-0-1-20/file", nil, cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("download status=%d body=%s", response.Code, response.Body.String())
	}
	if response.Body.String() != "msi de teste" {
		t.Fatalf("conteúdo=%q", response.Body.String())
	}
	if response.Header().Get("Content-Disposition") == "" || response.Header().Get("X-Checksum-Sha256") == "" {
		t.Fatalf("cabeçalhos ausentes: %#v", response.Header())
	}
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("cache-control=%q", response.Header().Get("Cache-Control"))
	}
}

func TestPortalDownloadUnknownArtifact(t *testing.T) {
	handler, sender := newPortalDownloadTestHandler(t)
	cookie := createVerifiedAccount(t, handler, sender)
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/downloads/inexistente/file", nil, cookie, nil)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
