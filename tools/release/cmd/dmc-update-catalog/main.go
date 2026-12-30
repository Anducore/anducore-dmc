// dmc-update-catalog gera o manifesto estático de atualizações do servidor
// publicado em hosting estático (GitHub Pages) e consumido pela configuração
// update_manifest_url do dmc-server. Cada artefato recebe assinatura Ed25519
// no mesmo domínio criptográfico do fluxo legado do portal.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/packages/updatemeta"
)

const catalogSchema = "dmc.server.update-catalog/v1"

type signingKeyFile struct {
	PrivateKey string `json:"private_key"`
	PublicKey  string `json:"public_key"`
}

type catalogArtifact struct {
	Schema          string `json:"schema"`
	ArtifactID      string `json:"artifact_id"`
	OSType          string `json:"os_type"`
	Arch            string `json:"arch"`
	Version         string `json:"version"`
	FileName        string `json:"file_name"`
	SizeBytes       uint64 `json:"size_bytes"`
	SHA256          string `json:"sha256"`
	Signature       string `json:"signature"`
	ReleasedAt      string `json:"released_at,omitempty"`
	DownloadPath    string `json:"download_path"`
	ContractVersion string `json:"contract_version,omitempty"`
	ContractURL     string `json:"contract_url,omitempty"`
}

type catalog struct {
	Schema    string            `json:"schema"`
	Artifacts []catalogArtifact `json:"artifacts"`
}

// artifactSpecs acumula os flags -artifact repetidos no formato
// file=<caminho>,os=<windows|linux>,arch=<x64|amd64|arm64>,version=<x.y.z>.
type artifactSpecs []map[string]string

func (specs *artifactSpecs) String() string { return fmt.Sprintf("%d artefato(s)", len(*specs)) }

func (specs *artifactSpecs) Set(value string) error {
	entry := map[string]string{}
	for _, pair := range strings.Split(value, ",") {
		key, val, found := strings.Cut(strings.TrimSpace(pair), "=")
		if !found || key == "" || val == "" {
			return fmt.Errorf("especificação de artefato inválida: %q", pair)
		}
		switch key {
		case "file", "os", "arch", "version", "released_at":
			entry[key] = val
		default:
			return fmt.Errorf("campo de artefato desconhecido: %q", key)
		}
	}
	for _, required := range []string{"file", "os", "arch", "version"} {
		if entry[required] == "" {
			return fmt.Errorf("artefato sem campo obrigatório %q: %q", required, value)
		}
	}
	*specs = append(*specs, entry)
	return nil
}

var artifactIDSanitizer = regexp.MustCompile(`[^a-z0-9-]`)

func artifactID(osType, arch, version string) string {
	slug := strings.ToLower("server-" + osType + "-" + arch + "-" + strings.ReplaceAll(version, ".", "-"))
	return artifactIDSanitizer.ReplaceAllString(slug, "-")
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "dmc-update-catalog: %v\n", err)
	os.Exit(1)
}

func loadOrCreateKey(path string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		var stored signingKeyFile
		if err := json.Unmarshal(data, &stored); err != nil {
			return nil, fmt.Errorf("ler chave de assinatura: %w", err)
		}
		privateKeyBytes, err := base64.RawURLEncoding.DecodeString(stored.PrivateKey)
		if err != nil || len(privateKeyBytes) != ed25519.PrivateKeySize {
			return nil, errors.New("arquivo de chave de assinatura inválido")
		}
		return ed25519.PrivateKey(privateKeyBytes), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("ler chave de assinatura: %w", err)
	}
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	stored := signingKeyFile{
		PrivateKey: base64.RawURLEncoding.EncodeToString(privateKey),
		PublicKey:  base64.RawURLEncoding.EncodeToString(publicKey),
	}
	encoded, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, append(encoded, '\n'), 0o600); err != nil {
		return nil, fmt.Errorf("gravar chave de assinatura: %w", err)
	}
	return privateKey, nil
}

func signArtifact(privateKey ed25519.PrivateKey, spec map[string]string, downloadBase, contractVersion, contractURL, releasedAt string) (catalogArtifact, error) {
	file, err := os.Open(spec["file"])
	if err != nil {
		return catalogArtifact{}, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return catalogArtifact{}, err
	}
	manifest := updatemeta.Manifest{
		Schema:    updatemeta.ServerSchema,
		OSType:    strings.ToLower(spec["os"]),
		Arch:      strings.ToLower(spec["arch"]),
		Version:   spec["version"],
		FileName:  filepath.Base(spec["file"]),
		SizeBytes: uint64(size),
		SHA256:    hex.EncodeToString(hash.Sum(nil)),
	}
	if err := updatemeta.ValidateServerUnsigned(manifest); err != nil {
		return catalogArtifact{}, fmt.Errorf("%s: %w", spec["file"], err)
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, updatemeta.CanonicalPayloadForSchema(manifest)))
	downloadPath := strings.TrimSuffix(downloadBase, "/") + "/" + url.PathEscape(manifest.FileName)
	artifactReleasedAt := releasedAt
	if spec["released_at"] != "" {
		artifactReleasedAt = spec["released_at"]
	}
	return catalogArtifact{
		Schema:          updatemeta.ServerSchema,
		ArtifactID:      artifactID(manifest.OSType, manifest.Arch, manifest.Version),
		OSType:          manifest.OSType,
		Arch:            manifest.Arch,
		Version:         manifest.Version,
		FileName:        manifest.FileName,
		SizeBytes:       manifest.SizeBytes,
		SHA256:          manifest.SHA256,
		Signature:       manifest.Signature,
		ReleasedAt:      artifactReleasedAt,
		DownloadPath:    downloadPath,
		ContractVersion: contractVersion,
		ContractURL:     contractURL,
	}, nil
}

func main() {
	keyPath := flag.String("key", "", "caminho da chave Ed25519 de assinatura de release")
	ensureKey := flag.Bool("ensure-key", false, "cria a chave se necessário e imprime a chave pública")
	downloadBase := flag.String("download-base", "", "URL base dos artefatos (ex.: https://github.com/<org>/<repo>/releases/download/vX.Y.Z)")
	contractVersion := flag.String("contract-version", "", "versão contratual vinculada aos artefatos")
	contractURL := flag.String("contract-url", "", "URL do contrato vinculado aos artefatos")
	releasedAt := flag.String("released-at", time.Now().UTC().Format(time.RFC3339), "data de publicação (RFC3339)")
	merge := flag.Bool("merge", false, "mescla com o catálogo existente em -out, substituindo entradas com mesmo artifact_id")
	outputPath := flag.String("out", "", "caminho do catálogo JSON de saída")
	var specs artifactSpecs
	flag.Var(&specs, "artifact", "artefato no formato file=<caminho>,os=<so>,arch=<arq>,version=<x.y.z> (repetível)")
	flag.Parse()

	if *keyPath == "" {
		fatal(errors.New("informe -key"))
	}
	key, err := loadOrCreateKey(*keyPath)
	if err != nil {
		fatal(err)
	}
	if *ensureKey {
		fmt.Println(base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)))
		return
	}
	if *outputPath == "" {
		fatal(errors.New("informe -out"))
	}
	if len(specs) > 0 && strings.TrimSpace(*downloadBase) == "" {
		fatal(errors.New("informe -download-base quando adicionar artefatos"))
	}
	if *downloadBase != "" {
		parsed, err := url.Parse(*downloadBase)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
			fatal(errors.New("-download-base deve ser uma URL https válida"))
		}
	}
	if _, err := time.Parse(time.RFC3339, *releasedAt); err != nil {
		fatal(errors.New("-released-at deve estar em RFC3339"))
	}

	result := catalog{Schema: catalogSchema}
	existing := map[string]int{}
	if *merge {
		data, err := os.ReadFile(*outputPath)
		if err == nil {
			var prior catalog
			if err := json.Unmarshal(data, &prior); err != nil {
				fatal(fmt.Errorf("ler catálogo existente para mesclar: %w", err))
			}
			result.Artifacts = prior.Artifacts
			for index, artifact := range result.Artifacts {
				existing[artifact.ArtifactID] = index
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			fatal(fmt.Errorf("ler catálogo existente para mesclar: %w", err))
		}
	}
	for _, spec := range specs {
		artifact, err := signArtifact(key, spec, *downloadBase, *contractVersion, *contractURL, *releasedAt)
		if err != nil {
			fatal(err)
		}
		if index, found := existing[artifact.ArtifactID]; found {
			result.Artifacts[index] = artifact
		} else {
			existing[artifact.ArtifactID] = len(result.Artifacts)
			result.Artifacts = append(result.Artifacts, artifact)
		}
	}
	if err := os.MkdirAll(filepath.Dir(*outputPath), 0o755); err != nil {
		fatal(err)
	}
	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(*outputPath, append(encoded, '\n'), 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("catálogo assinado: %s (%d artefato(s))\n", *outputPath, len(result.Artifacts))
}
