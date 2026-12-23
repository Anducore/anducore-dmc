package artifacts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTestArtifactCatalog(t *testing.T, content []byte, mutate func(*Artifact)) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o755); err != nil {
		t.Fatalf("criar files: %v", err)
	}
	sum := sha256.Sum256(content)
	artifact := Artifact{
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
	if mutate != nil {
		mutate(&artifact)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(artifact.File)), content, 0o644); err != nil {
		t.Fatalf("escrever artefato: %v", err)
	}
	manifest := Manifest{SchemaVersion: 1, GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano), Artifacts: []Artifact{artifact}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("serializar manifesto: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0o644); err != nil {
		t.Fatalf("escrever manifesto: %v", err)
	}
	return dir
}

func TestManagerValidatesContractVersion(t *testing.T) {
	content := []byte("conteudo do instalador")

	dir := writeTestArtifactCatalog(t, content, func(a *Artifact) { a.ContractVersion = "beta-1" })
	manager := NewManager(dir)
	if _, err := manager.List(); err != nil {
		t.Fatalf("contract_version registrada rejeitada: %v", err)
	}

	dir = writeTestArtifactCatalog(t, content, func(a *Artifact) { a.ContractVersion = "beta-999" })
	manager = NewManager(dir)
	if _, err := manager.List(); err == nil {
		t.Fatal("contract_version não registrada deveria ser rejeitada")
	}
}

func TestManagerLoadsValidManifest(t *testing.T) {
	content := []byte("conteudo do instalador")
	dir := writeTestArtifactCatalog(t, content, nil)
	manager := NewManager(dir)

	manifest, err := manager.List()
	if err != nil {
		t.Fatalf("listar manifesto: %v", err)
	}
	if len(manifest.Artifacts) != 1 {
		t.Fatalf("artifacts=%d", len(manifest.Artifacts))
	}
	artifact, artifactPath, err := manager.Resolve("server-windows-x64-0-1-20")
	if err != nil {
		t.Fatalf("resolver artefato: %v", err)
	}
	if artifact.FileName == "" || artifactPath == "" {
		t.Fatalf("artefato incompleto: %+v path=%q", artifact, artifactPath)
	}
	data, err := os.ReadFile(artifactPath)
	if err != nil {
		t.Fatalf("ler artefato resolvido: %v", err)
	}
	if string(data) != string(content) {
		t.Fatalf("conteúdo divergente")
	}
}

func TestManagerMissingManifestReturnsEmptyCatalog(t *testing.T) {
	manifest, err := NewManager(t.TempDir()).List()
	if err != nil {
		t.Fatalf("listar diretório vazio: %v", err)
	}
	if len(manifest.Artifacts) != 0 {
		t.Fatalf("artifacts=%d", len(manifest.Artifacts))
	}
}

func TestManagerRejectsDigestMismatch(t *testing.T) {
	dir := writeTestArtifactCatalog(t, []byte("conteudo"), func(artifact *Artifact) {
		artifact.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	})
	if _, err := NewManager(dir).List(); err == nil {
		t.Fatal("esperava erro de sha256 divergente")
	}
}

func TestManagerRejectsTraversal(t *testing.T) {
	dir := writeTestArtifactCatalog(t, []byte("conteudo"), func(artifact *Artifact) {
		artifact.File = "files/../outside.msi"
	})
	if _, err := NewManager(dir).List(); err == nil {
		t.Fatal("esperava erro de path traversal")
	}
}

func TestManagerRejectsInvalidUpdateSignature(t *testing.T) {
	dir := writeTestArtifactCatalog(t, []byte("conteudo"), func(artifact *Artifact) {
		artifact.UpdateSignature = "assinatura-invalida"
	})
	if _, err := NewManager(dir).List(); err == nil {
		t.Fatal("esperava erro de update_signature inválida")
	}
}

func TestManagerResolveUnknownArtifact(t *testing.T) {
	dir := writeTestArtifactCatalog(t, []byte("conteudo"), nil)
	_, _, err := NewManager(dir).Resolve("inexistente")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}
