package agentcore

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/updatemeta"
)

func TestDownloadVerifiedUpdate(t *testing.T) {
	payload := []byte("conteudo-msi-de-teste")
	sum := sha256.Sum256(payload)
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/agent-updates/windows/x64/download" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	manifest := updatemeta.Manifest{
		Schema: updatemeta.Schema, OSType: "windows", Arch: "x64", Version: "0.1.4",
		FileName: "agent.msi", SizeBytes: uint64(len(payload)), SHA256: hex.EncodeToString(sum[:]),
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, updatemeta.CanonicalPayload(manifest)))
	command := &agentv1.UpdateAgentCommand{
		Version: manifest.Version, DownloadPath: "/api/v1/agent-updates/windows/x64/download", Sha256: manifest.SHA256,
		SizeBytes: manifest.SizeBytes, Signature: manifest.Signature, OsType: manifest.OSType, Arch: manifest.Arch, FileName: manifest.FileName,
	}
	destination := t.TempDir()
	path, err := DownloadVerifiedUpdate(context.Background(), Config{ServerURL: server.URL}, command, destination, "0.1.3", base64.RawURLEncoding.EncodeToString(publicKey))
	if err != nil {
		t.Fatalf("download válido rejeitado: %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != string(payload) {
		t.Fatal("conteúdo baixado diverge")
	}
	if filepath.Base(path) != "agent.msi" {
		t.Fatal("nome final do pacote incorreto")
	}

	if _, err := DownloadVerifiedUpdate(context.Background(), Config{ServerURL: server.URL}, command, destination, "0.1.4", base64.RawURLEncoding.EncodeToString(publicKey)); err == nil || !strings.Contains(err.Error(), "não é mais nova") {
		t.Fatalf("anti-rollback não rejeitou mesma versão: %v", err)
	}
}
