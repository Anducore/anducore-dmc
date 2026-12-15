//go:build linux

package serverupdate

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/packages/updatemeta"
)

func signedLinuxManifestForTest(t *testing.T, version, arch string, content []byte) (updatemeta.Manifest, string) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave de teste: %v", err)
	}
	sum := sha256.Sum256(content)
	manifest := updatemeta.Manifest{
		Schema:    updatemeta.ServerSchema,
		OSType:    "linux",
		Arch:      arch,
		Version:   version,
		FileName:  "dmc-server_" + version + "_" + arch + ".deb",
		SizeBytes: uint64(len(content)),
		SHA256:    hex.EncodeToString(sum[:]),
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, updatemeta.CanonicalPayloadForSchema(manifest)))
	return manifest, base64.RawURLEncoding.EncodeToString(publicKey)
}

func overrideLinuxUpdatePathsForTest(t *testing.T, stateDir string) {
	t.Helper()
	previousStateDir := linuxUpdateStateDir
	previousStagingDir := linuxHelperStagingDir
	previousSystemdCheck := linuxSystemdPathActive
	linuxUpdateStateDir = stateDir
	linuxHelperStagingDir = filepath.Join(t.TempDir(), "staging")
	linuxSystemdPathActive = func() error { return nil }
	t.Cleanup(func() {
		linuxUpdateStateDir = previousStateDir
		linuxHelperStagingDir = previousStagingDir
		linuxSystemdPathActive = previousSystemdCheck
	})
}

func TestStartInstallerWritesAtomicLinuxUpdateRequest(t *testing.T) {
	stateDir := t.TempDir()
	overrideLinuxUpdatePathsForTest(t, stateDir)
	content := []byte("deb de teste")
	manifest, _ := signedLinuxManifestForTest(t, "0.2.8", "amd64", content)
	packagePath := filepath.Join(stateDir, manifest.FileName)
	if err := os.WriteFile(packagePath, content, 0o600); err != nil {
		t.Fatalf("escrever pacote: %v", err)
	}
	if err := WriteInstallerMetadata(packagePath, manifest); err != nil {
		t.Fatalf("escrever metadados: %v", err)
	}
	if err := StartInstaller(packagePath, filepath.Join(stateDir, "ignored.log")); err != nil {
		t.Fatalf("iniciar instalador: %v", err)
	}
	encoded, err := os.ReadFile(filepath.Join(stateDir, linuxUpdateRequestFile))
	if err != nil {
		t.Fatalf("ler solicitação: %v", err)
	}
	var request linuxUpdateRequest
	if err := json.Unmarshal(encoded, &request); err != nil {
		t.Fatalf("decodificar solicitação: %v", err)
	}
	if request.Schema != linuxUpdateRequestSchema || request.PackageFile != manifest.FileName || request.Update.Signature != manifest.Signature || !validLinuxOperationID(request.OperationID) {
		t.Fatalf("solicitação inválida: %#v", request)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "."+linuxUpdateRequestFile+".tmp")); !os.IsNotExist(err) {
		t.Fatalf("arquivo temporário não foi removido/renomeado: %v", err)
	}
}

func writeLinuxHelperRequestForTest(t *testing.T, stateDir string, request linuxUpdateRequest) {
	t.Helper()
	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("serializar solicitação: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, linuxUpdateRequestFile), append(encoded, '\n'), 0o600); err != nil {
		t.Fatalf("escrever solicitação: %v", err)
	}
}

func readLinuxHelperResultForTest(t *testing.T, stateDir string) linuxUpdateResult {
	t.Helper()
	encoded, err := os.ReadFile(filepath.Join(stateDir, linuxUpdateResultFile))
	if err != nil {
		t.Fatalf("ler resultado: %v", err)
	}
	var result linuxUpdateResult
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatalf("decodificar resultado: %v", err)
	}
	return result
}

func TestRunLinuxUpdateHelperRejectsInvalidSignatureBeforeDpkg(t *testing.T) {
	stateDir := t.TempDir()
	overrideLinuxUpdatePathsForTest(t, stateDir)
	content := []byte("deb de teste")
	manifest, _ := signedLinuxManifestForTest(t, "0.2.8", "amd64", content)
	_, otherPrivateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar segunda chave: %v", err)
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(otherPrivateKey, updatemeta.CanonicalPayloadForSchema(manifest)))
	if err := os.WriteFile(filepath.Join(stateDir, manifest.FileName), content, 0o600); err != nil {
		t.Fatalf("escrever pacote: %v", err)
	}
	writeLinuxHelperRequestForTest(t, stateDir, linuxUpdateRequest{
		Schema:      linuxUpdateRequestSchema,
		OperationID: "1700000000-teste00",
		PackageFile: manifest.FileName,
		RequestedAt: time.Now().UnixMilli(),
		Update:      manifest,
	})
	_, correctPublicKey := signedLinuxManifestForTest(t, "0.2.8", "amd64", content)
	err = RunLinuxUpdateHelper(filepath.Join(stateDir, linuxUpdateRequestFile), correctPublicKey, "0.2.7", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "validação criptográfica") {
		t.Fatalf("assinatura inválida não foi rejeitada antes do dpkg: %v", err)
	}
	result := readLinuxHelperResultForTest(t, stateDir)
	if result.Success || result.Error == "" || result.TargetVersion != "0.2.8" {
		t.Fatalf("resultado inválido: %#v", result)
	}
	if _, err := os.Stat(filepath.Join(stateDir, linuxUpdateRequestFile)); !os.IsNotExist(err) {
		t.Fatalf("solicitação não foi reivindicada: %v", err)
	}
}

func TestRunLinuxUpdateHelperRejectsRollbackBeforeDpkg(t *testing.T) {
	stateDir := t.TempDir()
	overrideLinuxUpdatePathsForTest(t, stateDir)
	content := []byte("deb de teste")
	manifest, publicKey := signedLinuxManifestForTest(t, "0.2.7", "amd64", content)
	if err := os.WriteFile(filepath.Join(stateDir, manifest.FileName), content, 0o600); err != nil {
		t.Fatalf("escrever pacote: %v", err)
	}
	writeLinuxHelperRequestForTest(t, stateDir, linuxUpdateRequest{
		Schema:      linuxUpdateRequestSchema,
		OperationID: "1700000000-teste01",
		PackageFile: manifest.FileName,
		RequestedAt: time.Now().UnixMilli(),
		Update:      manifest,
	})
	err := RunLinuxUpdateHelper(filepath.Join(stateDir, linuxUpdateRequestFile), publicKey, "0.2.7", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "não é mais nova") {
		t.Fatalf("rollback não foi rejeitado antes do dpkg: %v", err)
	}
}

func TestConsumeLinuxUpdateResultFailure(t *testing.T) {
	stateDir := t.TempDir()
	result := linuxUpdateResult{
		Schema:        linuxUpdateResultSchema,
		OperationID:   "1700000000-teste02",
		TargetVersion: "0.2.8",
		Success:       false,
		Error:         "falha simulada",
		FinishedAt:    time.Now().UnixMilli(),
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("serializar resultado: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, linuxUpdateResultFile), encoded, 0o600); err != nil {
		t.Fatalf("escrever resultado: %v", err)
	}
	message, found := ConsumeLinuxUpdateResultFailure(stateDir, "0.2.8")
	if !found || message != "falha simulada" {
		t.Fatalf("falha não consumida: found=%v message=%q", found, message)
	}
	if _, err := os.Stat(filepath.Join(stateDir, linuxUpdateResultFile)); !os.IsNotExist(err) {
		t.Fatalf("resultado consumido não foi removido: %v", err)
	}
	if _, found := ConsumeLinuxUpdateResultFailure(stateDir, "0.2.8"); found {
		t.Fatalf("falha consumida duas vezes")
	}
}

func TestParseLinuxDebFieldsAcceptsDpkgFieldPrefixes(t *testing.T) {
	fields := parseLinuxDebFields("Package: dmc-server\nVersion: 0.2.9\nArchitecture: amd64", []string{"Package", "Version", "Architecture"})
	if len(fields) != 3 || fields[0] != "dmc-server" || fields[1] != "0.2.9" || fields[2] != "amd64" {
		t.Fatalf("campos DEB não interpretados: %#v", fields)
	}
	fields = parseLinuxDebFields("dmc-server\n0.2.9\namd64", []string{"Package", "Version", "Architecture"})
	if len(fields) != 3 || fields[0] != "dmc-server" || fields[1] != "0.2.9" || fields[2] != "amd64" {
		t.Fatalf("campos DEB sem prefixo não interpretados: %#v", fields)
	}
}

func TestRunLinuxUpdateHelperRejectsWrongPlatformBeforeDpkg(t *testing.T) {
	stateDir := t.TempDir()
	overrideLinuxUpdatePathsForTest(t, stateDir)
	content := []byte("deb de teste")
	wrongArch := "arm64"
	if runtime.GOARCH == "arm64" {
		wrongArch = "amd64"
	}
	manifest, publicKey := signedLinuxManifestForTest(t, "0.2.8", wrongArch, content)
	if err := os.WriteFile(filepath.Join(stateDir, manifest.FileName), content, 0o600); err != nil {
		t.Fatalf("escrever pacote: %v", err)
	}
	writeLinuxHelperRequestForTest(t, stateDir, linuxUpdateRequest{
		Schema:      linuxUpdateRequestSchema,
		OperationID: "1700000000-teste03",
		PackageFile: manifest.FileName,
		RequestedAt: time.Now().UnixMilli(),
		Update:      manifest,
	})
	err := RunLinuxUpdateHelper(filepath.Join(stateDir, linuxUpdateRequestFile), publicKey, "0.2.7", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "plataforma incompatível") {
		t.Fatalf("pacote de plataforma errada não foi rejeitado antes do dpkg: %v", err)
	}
}

func TestRunLinuxUpdateHelperRejectsPackageHashMismatchBeforeDpkg(t *testing.T) {
	stateDir := t.TempDir()
	overrideLinuxUpdatePathsForTest(t, stateDir)
	signedContent := []byte("deb assinado")
	manifest, publicKey := signedLinuxManifestForTest(t, "0.2.8", runtime.GOARCH, signedContent)
	if err := os.WriteFile(filepath.Join(stateDir, manifest.FileName), []byte("deb adulterado"), 0o600); err != nil {
		t.Fatalf("escrever pacote adulterado: %v", err)
	}
	writeLinuxHelperRequestForTest(t, stateDir, linuxUpdateRequest{
		Schema:      linuxUpdateRequestSchema,
		OperationID: "1700000000-teste04",
		PackageFile: manifest.FileName,
		RequestedAt: time.Now().UnixMilli(),
		Update:      manifest,
	})
	err := RunLinuxUpdateHelper(filepath.Join(stateDir, linuxUpdateRequestFile), publicKey, "0.2.7", &bytes.Buffer{})
	if err == nil || (!strings.Contains(err.Error(), "sha256") && !strings.Contains(err.Error(), "tamanho do pacote")) {
		t.Fatalf("pacote adulterado não foi rejeitado antes do dpkg: %v", err)
	}
}
