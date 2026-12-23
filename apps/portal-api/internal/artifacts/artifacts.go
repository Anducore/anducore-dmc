// Package artifacts carrega e valida o manifesto operacional de artefatos distribuídos pelo portal.
package artifacts

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/superard/anducore-dmc/contracts/legal"
)

var ErrNotFound = errors.New("artefato não encontrado")

type Artifact struct {
	ID          string `json:"id"`
	Product     string `json:"product"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	Channel     string `json:"channel"`
	File        string `json:"file"`
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	SHA256      string `json:"sha256"`
	ReleasedAt  string `json:"released_at"`

	UpdateSignature string `json:"update_signature,omitempty"`

	// ContractVersion é o identificador da versão contratual do EULA vigente
	// na publicação do artefato (ex.: "beta-1"), registrado em
	// contracts/legal/index.json. Vazio em artefatos publicados antes da
	// vinculação contratual.
	ContractVersion string `json:"contract_version,omitempty"`
}

type Manifest struct {
	SchemaVersion int        `json:"schema_version"`
	GeneratedAt   string     `json:"generated_at"`
	Artifacts     []Artifact `json:"artifacts"`
}

type Manager struct {
	dir string

	mu          sync.Mutex
	digestCache map[string]cachedDigest
}

type cachedDigest struct {
	size    int64
	modTime time.Time
	sha256  string
}

var artifactIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,127}$`)

func NewManager(dir string) *Manager {
	return &Manager{dir: dir, digestCache: map[string]cachedDigest{}}
}

func (m *Manager) List() (Manifest, error) {
	manifest, err := m.load()
	if err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func (m *Manager) Resolve(id string) (Artifact, string, error) {
	manifest, err := m.load()
	if err != nil {
		return Artifact{}, "", err
	}
	for _, artifact := range manifest.Artifacts {
		if artifact.ID == id {
			return artifact, m.absolutePath(artifact.File), nil
		}
	}
	return Artifact{}, "", ErrNotFound
}

func (m *Manager) load() (Manifest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	manifestPath := filepath.Join(m.dir, "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if errors.Is(err, os.ErrNotExist) {
		return Manifest{SchemaVersion: 1, Artifacts: []Artifact{}}, nil
	}
	if err != nil {
		return Manifest{}, fmt.Errorf("ler manifesto de artefatos: %w", err)
	}
	if len(data) > 1024*1024 {
		return Manifest{}, errors.New("manifesto de artefatos excede 1 MiB")
	}
	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("decodificar manifesto de artefatos: %w", err)
	}
	if manifest.SchemaVersion != 1 {
		return Manifest{}, fmt.Errorf("schema_version de artefatos não suportado: %d", manifest.SchemaVersion)
	}
	if manifest.Artifacts == nil {
		manifest.Artifacts = []Artifact{}
	}
	seen := map[string]bool{}
	for index := range manifest.Artifacts {
		artifact := &manifest.Artifacts[index]
		if err := m.validateArtifact(artifact); err != nil {
			return Manifest{}, fmt.Errorf("artefato %d inválido: %w", index, err)
		}
		if seen[artifact.ID] {
			return Manifest{}, fmt.Errorf("artefato duplicado: %s", artifact.ID)
		}
		seen[artifact.ID] = true
		if err := m.validateFileDigestLocked(*artifact); err != nil {
			return Manifest{}, fmt.Errorf("validar arquivo do artefato %s: %w", artifact.ID, err)
		}
	}
	return manifest, nil
}

func (m *Manager) validateArtifact(artifact *Artifact) error {
	if !artifactIDPattern.MatchString(artifact.ID) {
		return errors.New("id inválido")
	}
	if artifact.Product == "" || artifact.Name == "" || artifact.Version == "" || artifact.OS == "" || artifact.Arch == "" || artifact.Channel == "" {
		return errors.New("metadados obrigatórios ausentes")
	}
	if artifact.FileName == "" || strings.ContainsAny(artifact.FileName, `/\\`) {
		return errors.New("file_name inválido")
	}
	if artifact.ContentType == "" || artifact.SizeBytes <= 0 {
		return errors.New("tipo ou tamanho inválido")
	}
	if matched, _ := regexp.MatchString(`^[0-9a-f]{64}$`, artifact.SHA256); !matched {
		return errors.New("sha256 inválido")
	}
	if artifact.ReleasedAt != "" {
		if _, err := time.Parse(time.RFC3339Nano, artifact.ReleasedAt); err != nil {
			return errors.New("released_at inválido")
		}
	}
	if !strings.HasPrefix(artifact.File, "files/") || path.IsAbs(artifact.File) || path.Clean(artifact.File) != artifact.File || strings.Contains(artifact.File, "..") {
		return errors.New("file deve ficar sob files/ sem traversal")
	}
	if artifact.UpdateSignature != "" {
		signature, err := base64.RawURLEncoding.DecodeString(artifact.UpdateSignature)
		if err != nil || len(signature) != ed25519.SignatureSize {
			return errors.New("update_signature inválida")
		}
	}
	if artifact.ContractVersion != "" {
		if _, err := legal.VersionEntryFor("eula", artifact.ContractVersion); err != nil {
			return fmt.Errorf("contract_version %q não registrada em contracts/legal: %w", artifact.ContractVersion, err)
		}
	}
	return nil
}

func (m *Manager) validateFileDigestLocked(artifact Artifact) error {
	artifactPath := m.absolutePath(artifact.File)
	info, err := os.Stat(artifactPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("não é um arquivo regular")
	}
	if info.Size() != artifact.SizeBytes {
		return fmt.Errorf("tamanho divergente: manifesto=%d arquivo=%d", artifact.SizeBytes, info.Size())
	}
	if cached, ok := m.digestCache[artifactPath]; ok && cached.size == info.Size() && cached.modTime.Equal(info.ModTime()) && cached.sha256 == artifact.SHA256 {
		return nil
	}
	file, err := os.Open(artifactPath)
	if err != nil {
		return err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return err
	}
	actual := hex.EncodeToString(digest.Sum(nil))
	if actual != artifact.SHA256 {
		return fmt.Errorf("sha256 divergente: manifesto=%s arquivo=%s", artifact.SHA256, actual)
	}
	m.digestCache[artifactPath] = cachedDigest{size: info.Size(), modTime: info.ModTime(), sha256: actual}
	return nil
}

func (m *Manager) absolutePath(manifestFile string) string {
	return filepath.Join(m.dir, filepath.FromSlash(manifestFile))
}
