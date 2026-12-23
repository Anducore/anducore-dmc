package httpapi

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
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
	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

func writeServerUpdateArtifact(t *testing.T, artifactDir, id, version string, content []byte, signed bool) artifacts.Artifact {
	t.Helper()
	return writeServerUpdateArtifactForPlatform(t, artifactDir, id, version, content, signed, "windows", "x64")
}

func writeServerUpdateArtifactForPlatform(t *testing.T, artifactDir, id, version string, content []byte, signed bool, osType, arch string) artifacts.Artifact {
	t.Helper()
	sum := sha256.Sum256(content)
	extension := "msi"
	fileName := "Anducore-DMC-Server-" + version + "-x64.msi"
	contentType := "application/x-msi"
	if osType == "linux" {
		extension = "deb"
		fileName = "dmc-server_" + version + "_" + arch + ".deb"
		contentType = "application/vnd.debian.binary-package"
	}
	artifact := artifacts.Artifact{
		ID:          id,
		Product:     "server",
		Name:        "Servidor DMC",
		Description: "Instalador de teste",
		Version:     version,
		OS:          osType,
		Arch:        arch,
		Channel:     "stable",
		File:        "files/" + id + "." + extension,
		FileName:    fileName,
		ContentType: contentType,
		SizeBytes:   int64(len(content)),
		SHA256:      hex.EncodeToString(sum[:]),
		ReleasedAt:  time.Now().UTC().Format(time.RFC3339Nano),
	}
	if signed {
		artifact.UpdateSignature = base64.RawURLEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	}
	if err := os.MkdirAll(filepath.Join(artifactDir, "files"), 0o755); err != nil {
		t.Fatalf("criar diretório de artefatos: %v", err)
	}
	if err := os.WriteFile(filepath.Join(artifactDir, filepath.FromSlash(artifact.File)), content, 0o644); err != nil {
		t.Fatalf("escrever artefato: %v", err)
	}
	return artifact
}

func newServerUpdateTestHandler(t *testing.T) (http.Handler, string) {
	t.Helper()
	artifactDir := t.TempDir()
	older := writeServerUpdateArtifact(t, artifactDir, "server-windows-x64-0-1-28", "0.1.28", []byte("msi antigo"), true)
	newer := writeServerUpdateArtifact(t, artifactDir, "server-windows-x64-0-1-29", "0.1.29", []byte("msi novo"), true)
	newer.ContractVersion = "beta-1"
	unsigned := writeServerUpdateArtifact(t, artifactDir, "server-windows-x64-0-1-30", "0.1.30", []byte("msi sem assinatura"), false)
	linux := writeServerUpdateArtifactForPlatform(t, artifactDir, "server-linux-amd64-0-1-29", "0.1.29", []byte("deb novo"), true, "linux", "amd64")
	manifest := artifacts.Manifest{SchemaVersion: 1, GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano), Artifacts: []artifacts.Artifact{older, newer, unsigned, linux}}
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
	memoryStore := store.NewMemory()
	credential := "credencial-de-teste"
	now := time.Now().UnixMilli()
	if err := memoryStore.CreateInstallation(t.Context(), store.Installation{
		ID:             "ins_test",
		AccountID:      "acc_test",
		Name:           "Servidor de teste",
		PublicKey:      "chave",
		Fingerprint:    "fingerprint",
		CredentialHash: portalauth.HashToken(credential),
		Plan:           "free",
		DeviceLimit:    5,
		Status:         "active",
		ActivatedAt:    now,
		LastSeenAt:     now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("criar instalação de teste: %v", err)
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	server := NewServer(cfg, logger, memoryStore, privateKey, publicKey, "test-version", &captureEmailSender{})
	return server.Handler(), credential
}

func TestServerUpdateLatestUsesInstallationCredentialAndSelectsNewestSignedArtifact(t *testing.T) {
	handler, credential := newServerUpdateTestHandler(t)
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/server-updates/latest?os=windows&arch=x64&current_version=0.1.28", nil, nil, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("sem credencial status=%d body=%s", response.Code, response.Body.String())
	}

	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/server-updates/latest?os=windows&arch=x64&current_version=0.1.28", nil, nil, map[string]string{"Authorization": "Bearer " + credential})
	if response.Code != http.StatusOK {
		t.Fatalf("latest status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	if decoded["supported"] != true {
		t.Fatalf("supported=%v", decoded["supported"])
	}
	update, ok := decoded["update"].(map[string]any)
	if !ok {
		t.Fatalf("update ausente: %#v", decoded)
	}
	if update["artifact_id"] != "server-windows-x64-0-1-29" || update["version"] != "0.1.29" {
		t.Fatalf("artefato selecionado inválido: %#v", update)
	}
	if update["signature"] == "" || update["download_path"] == "" || update["os_type"] != "windows" || update["arch"] != "x64" {
		t.Fatalf("metadados incompletos: %#v", update)
	}
	if update["contract_version"] != "beta-1" || update["contract_url"] != "http://127.0.0.1:8090/#/contrato/v/beta-1" {
		t.Fatalf("vinculação contratual ausente: %#v", update)
	}
}

func TestServerUpdateLatestSupportsLinuxAmd64AndArm64(t *testing.T) {
	handler, credential := newServerUpdateTestHandler(t)
	for _, arch := range []string{"amd64", "arm64"} {
		response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/server-updates/latest?os=linux&arch="+arch+"&current_version=0.1.28", nil, nil, map[string]string{"Authorization": "Bearer " + credential})
		if response.Code != http.StatusOK {
			t.Fatalf("latest linux/%s status=%d body=%s", arch, response.Code, response.Body.String())
		}
		decoded := portalDecode(t, response)
		if decoded["supported"] != true {
			t.Fatalf("linux/%s supported=%v", arch, decoded["supported"])
		}
		if arch == "amd64" {
			update, ok := decoded["update"].(map[string]any)
			if !ok || update["artifact_id"] != "server-linux-amd64-0-1-29" || update["os_type"] != "linux" || update["arch"] != "amd64" {
				t.Fatalf("artefato linux inválido: %#v", decoded["update"])
			}
		}
	}
}

func TestServerUpdateArtifactDownloadUsesInstallationCredential(t *testing.T) {
	handler, credential := newServerUpdateTestHandler(t)
	path := "/api/v1/server-updates/artifacts/server-windows-x64-0-1-29/download"
	response := portalJSONRequest(t, handler, http.MethodGet, path, nil, nil, map[string]string{"Authorization": "Bearer " + credential})
	if response.Code != http.StatusOK {
		t.Fatalf("download status=%d body=%s", response.Code, response.Body.String())
	}
	if response.Body.String() != "msi novo" {
		t.Fatalf("conteúdo=%q", response.Body.String())
	}
	if response.Header().Get("X-Checksum-Sha256") == "" {
		t.Fatalf("checksum ausente")
	}
}
