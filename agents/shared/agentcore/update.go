package agentcore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/anducore/anducore-dmc/packages/updatemeta"
)

func ManifestFromUpdateCommand(command *agentv1.UpdateAgentCommand) updatemeta.Manifest {
	return updatemeta.Manifest{
		Schema:    updatemeta.Schema,
		OSType:    command.OsType,
		Arch:      command.Arch,
		Version:   command.Version,
		FileName:  command.FileName,
		SizeBytes: command.SizeBytes,
		SHA256:    strings.ToLower(command.Sha256),
		Signature: command.Signature,
	}
}

func updateDownloadURL(serverURL, downloadPath string) (string, error) {
	if !strings.HasPrefix(downloadPath, "/api/v1/agent-updates/") || strings.ContainsAny(downloadPath, "\\?#") {
		return "", errors.New("caminho de download de atualização inválido")
	}
	parsed, err := url.Parse(serverURL)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("esquema de servidor não suportado: %s", parsed.Scheme)
	}
	parsed.Path = strings.TrimSuffix(parsed.Path, "/") + downloadPath
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

// DownloadVerifiedUpdate valida metadados assinados, anti-rollback, SHA-256 e tamanho antes
// de devolver o caminho local do pacote pronto para instalação.
func DownloadVerifiedUpdate(ctx context.Context, cfg Config, command *agentv1.UpdateAgentCommand, destinationDir, currentVersion, publicKeyBase64 string) (string, error) {
	comparison, err := updatemeta.CompareVersions(command.Version, currentVersion)
	if err != nil {
		return "", err
	}
	if comparison <= 0 {
		return "", fmt.Errorf("atualização recusada: versão %s não é mais nova que a versão atual %s", command.Version, currentVersion)
	}
	manifest := ManifestFromUpdateCommand(command)
	if err := updatemeta.Verify(manifest, publicKeyBase64); err != nil {
		return "", err
	}
	endpoint, err := updateDownloadURL(cfg.ServerURL, command.DownloadPath)
	if err != nil {
		return "", err
	}
	if manifest.SizeBytes > 1<<40 {
		return "", errors.New("pacote de atualização grande demais")
	}
	if err := os.MkdirAll(destinationDir, 0o755); err != nil {
		return "", err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("baixar pacote de atualização: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("baixar pacote de atualização: HTTP %d", response.StatusCode)
	}

	finalPath := filepath.Join(destinationDir, manifest.FileName)
	temporaryPath := finalPath + ".download"
	_ = os.Remove(temporaryPath)
	file, err := os.OpenFile(temporaryPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	removeTemporary := true
	defer func() {
		_ = file.Close()
		if removeTemporary {
			_ = os.Remove(temporaryPath)
		}
	}()

	hash := sha256.New()
	limited := io.LimitReader(response.Body, int64(manifest.SizeBytes)+1)
	written, err := io.Copy(io.MultiWriter(file, hash), limited)
	if err != nil {
		return "", fmt.Errorf("gravar pacote de atualização: %w", err)
	}
	if uint64(written) != manifest.SizeBytes {
		return "", fmt.Errorf("tamanho do pacote diverge do manifesto: recebido %d, esperado %d", written, manifest.SizeBytes)
	}
	if hex.EncodeToString(hash.Sum(nil)) != strings.ToLower(manifest.SHA256) {
		return "", errors.New("sha256 do pacote de atualização não confere")
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	_ = os.Remove(finalPath)
	if err := os.Rename(temporaryPath, finalPath); err != nil {
		return "", err
	}
	removeTemporary = false
	return finalPath, nil
}
