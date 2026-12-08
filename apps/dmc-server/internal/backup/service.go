package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	manifestArchivePath    = "manifest.json"
	databaseArchivePath    = "database/dmc-server.db"
	configArchivePath      = "config/server-effective.json"
	serverBackupFormat     = "dmc-server-backup"
	serverBackupVersion    = 1
	maxManifestArchiveSize = 1024 * 1024
)

type FileManifest struct {
	Path      string `json:"path"`
	Format    string `json:"format"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}

type Manifest struct {
	Format           string        `json:"format"`
	FormatVersion    int           `json:"format_version"`
	CreatedAt        time.Time     `json:"created_at"`
	ServerVersion    string        `json:"server_version"`
	Components       []string      `json:"components"`
	Database         FileManifest  `json:"database"`
	Config           *FileManifest `json:"config"`
	SchemaMigrations []string      `json:"schema_migrations"`
}

type Verification struct {
	Manifest          Manifest `json:"manifest"`
	DatabaseSizeBytes int64    `json:"database_size_bytes"`
	DatabaseSHA256    string   `json:"database_sha256"`
}

func sqliteQuotePath(path string) string {
	return "'" + strings.ReplaceAll(path, "'", "''") + "'"
}

func snapshotDatabase(ctx context.Context, db *sql.DB, targetPath string) error {
	if _, err := db.ExecContext(ctx, "VACUUM INTO "+sqliteQuotePath(targetPath)); err != nil {
		return fmt.Errorf("criar snapshot consistente do SQLite: %w", err)
	}
	return nil
}

func fileSHA256(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

func schemaMigrationVersions(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		return nil, fmt.Errorf("consultar migrações registradas: %w", err)
	}
	defer rows.Close()
	versions := []string{}
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		versions = append(versions, version)
	}
	return versions, rows.Err()
}

func writeTarEntry(tarWriter *tar.Writer, name string, content []byte, modTime time.Time) error {
	header := &tar.Header{
		Name:     name,
		Mode:     0o600,
		Size:     int64(len(content)),
		Typeflag: tar.TypeReg,
		ModTime:  modTime,
		Format:   tar.FormatPAX,
	}
	if err := tarWriter.WriteHeader(header); err != nil {
		return err
	}
	_, err := tarWriter.Write(content)
	return err
}

func writeArchive(manifest Manifest, databasePath string, configBytes []byte, output io.Writer) error {
	tarWriter := tar.NewWriter(output)
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("serializar manifesto do backup: %w", err)
	}
	if err := writeTarEntry(tarWriter, manifestArchivePath, manifestBytes, manifest.CreatedAt); err != nil {
		return fmt.Errorf("gravar manifesto no backup: %w", err)
	}
	if err := writeTarEntry(tarWriter, configArchivePath, configBytes, manifest.CreatedAt); err != nil {
		return fmt.Errorf("gravar configuração no backup: %w", err)
	}

	databaseFile, err := os.Open(databasePath)
	if err != nil {
		return fmt.Errorf("abrir snapshot do banco: %w", err)
	}
	defer databaseFile.Close()
	info, err := databaseFile.Stat()
	if err != nil {
		return fmt.Errorf("consultar snapshot do banco: %w", err)
	}
	header := &tar.Header{
		Name:     databaseArchivePath,
		Mode:     0o600,
		Size:     info.Size(),
		Typeflag: tar.TypeReg,
		ModTime:  manifest.CreatedAt,
		Format:   tar.FormatPAX,
	}
	if err := tarWriter.WriteHeader(header); err != nil {
		return fmt.Errorf("gravar cabeçalho do banco no backup: %w", err)
	}
	if _, err := io.Copy(tarWriter, databaseFile); err != nil {
		return fmt.Errorf("gravar banco no backup: %w", err)
	}
	if err := tarWriter.Close(); err != nil {
		return fmt.Errorf("finalizar arquivo tar do backup: %w", err)
	}
	return nil
}

// Create gera um backup do estado persistido atual usando snapshot online do
// SQLite. O snapshot temporário permanece no disco local do servidor pelo menor
// tempo necessário, como o próprio banco original; o arquivo tar transmitido ao
// destino é criptografado em streaming e não é materializado em claro.
func Create(ctx context.Context, db *sql.DB, passphrase, serverVersion string, configSnapshot any, output io.Writer) (*Manifest, error) {
	if err := ValidatePassphrase(passphrase); err != nil {
		return nil, err
	}
	if configSnapshot == nil {
		return nil, errors.New("snapshot de configuração é obrigatório no backup")
	}
	configBytes, err := json.MarshalIndent(configSnapshot, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("serializar configuração para backup: %w", err)
	}
	if len(configBytes) == 0 || len(configBytes) > maxManifestArchiveSize {
		return nil, errors.New("snapshot de configuração possui tamanho inválido")
	}
	configHash := sha256.Sum256(configBytes)

	tempDir, err := os.MkdirTemp("", "dmc-backup-create-")
	if err != nil {
		return nil, fmt.Errorf("criar diretório temporário de backup: %w", err)
	}
	defer os.RemoveAll(tempDir)

	snapshotPath := filepath.Join(tempDir, "dmc-server.db")
	if err := snapshotDatabase(ctx, db, snapshotPath); err != nil {
		return nil, err
	}
	databaseDigest, databaseSize, err := fileSHA256(snapshotPath)
	if err != nil {
		return nil, fmt.Errorf("calcular hash do snapshot: %w", err)
	}
	migrations, err := schemaMigrationVersions(ctx, db)
	if err != nil {
		return nil, err
	}
	if serverVersion == "" {
		serverVersion = "dev"
	}
	manifest := Manifest{
		Format:           serverBackupFormat,
		FormatVersion:    serverBackupVersion,
		CreatedAt:        time.Now().UTC(),
		ServerVersion:    serverVersion,
		Components:       []string{"database", "config"},
		SchemaMigrations: migrations,
		Database: FileManifest{
			Path:      databaseArchivePath,
			Format:    "sqlite3",
			SizeBytes: databaseSize,
			SHA256:    databaseDigest,
		},
		Config: &FileManifest{
			Path:      configArchivePath,
			Format:    "json",
			SizeBytes: int64(len(configBytes)),
			SHA256:    hex.EncodeToString(configHash[:]),
		},
	}

	pipeReader, pipeWriter := io.Pipe()
	writeErrors := make(chan error, 1)
	go func() {
		err := writeArchive(manifest, snapshotPath, configBytes, pipeWriter)
		if err != nil {
			_ = pipeWriter.CloseWithError(err)
		} else {
			_ = pipeWriter.Close()
		}
		writeErrors <- err
	}()

	encryptErr := Encrypt(passphrase, pipeReader, output)
	if encryptErr != nil {
		_ = pipeReader.CloseWithError(encryptErr)
	}
	writeErr := <-writeErrors
	if encryptErr != nil {
		return nil, fmt.Errorf("criptografar backup: %w", encryptErr)
	}
	if writeErr != nil {
		return nil, writeErr
	}
	return &manifest, nil
}

func parseManifest(data []byte) (*Manifest, error) {
	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return nil, errors.New("manifesto do backup inválido")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("manifesto do backup possui dados excedentes")
	}
	return &manifest, nil
}

func validateManifest(manifest Manifest) error {
	if manifest.Format != serverBackupFormat || manifest.FormatVersion != serverBackupVersion {
		return errors.New("versão ou formato do backup não suportado")
	}
	if manifest.CreatedAt.IsZero() {
		return errors.New("manifesto sem data de criação")
	}
	if strings.TrimSpace(manifest.ServerVersion) == "" {
		return errors.New("manifesto sem versão do servidor")
	}
	if len(manifest.Components) != 2 || manifest.Components[0] != "database" || manifest.Components[1] != "config" {
		return errors.New("conjunto de componentes do backup não suportado")
	}
	if manifest.Database.Path != databaseArchivePath || manifest.Database.Format != "sqlite3" {
		return errors.New("metadados do banco no manifesto são inválidos")
	}
	if manifest.Database.SizeBytes <= 0 {
		return errors.New("tamanho do banco no manifesto é inválido")
	}
	decoded, err := hex.DecodeString(manifest.Database.SHA256)
	if err != nil || len(decoded) != sha256.Size {
		return errors.New("SHA-256 do banco no manifesto é inválido")
	}
	if manifest.Config == nil || manifest.Config.Path != configArchivePath || manifest.Config.Format != "json" {
		return errors.New("metadados da configuração no manifesto são inválidos")
	}
	if manifest.Config.SizeBytes <= 0 || manifest.Config.SizeBytes > maxManifestArchiveSize {
		return errors.New("tamanho da configuração no manifesto é inválido")
	}
	decoded, err = hex.DecodeString(manifest.Config.SHA256)
	if err != nil || len(decoded) != sha256.Size {
		return errors.New("SHA-256 da configuração no manifesto é inválido")
	}
	return nil
}

func verifySQLiteIntegrity(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	header := make([]byte, 16)
	_, readErr := io.ReadFull(file, header)
	closeErr := file.Close()
	if readErr != nil {
		return errors.New("banco extraído é pequeno demais para ser SQLite")
	}
	if closeErr != nil {
		return closeErr
	}
	if string(header) != "SQLite format 3\x00" {
		return errors.New("arquivo extraído não possui cabeçalho SQLite válido")
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.Query("PRAGMA integrity_check")
	if err != nil {
		return fmt.Errorf("executar verificação de integridade SQLite: %w", err)
	}
	defer rows.Close()
	failures := []string{}
	for rows.Next() {
		var result string
		if err := rows.Scan(&result); err != nil {
			return err
		}
		if result != "ok" && len(failures) < 3 {
			failures = append(failures, result)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(failures) > 0 {
		return fmt.Errorf("verificação SQLite falhou: %s", strings.Join(failures, "; "))
	}
	return nil
}

// Verify descriptografa, valida autenticidade, estrutura, checksums do tar e
// integridade básica do SQLite sem extrair qualquer caminho controlado pelo arquivo.
func Verify(passphrase string, source io.Reader) (*Verification, error) {
	if err := ValidatePassphrase(passphrase); err != nil {
		return nil, err
	}
	decrypted, err := NewReader(passphrase, source)
	if err != nil {
		return nil, err
	}
	tempDir, err := os.MkdirTemp("", "dmc-backup-verify-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	databasePath := filepath.Join(tempDir, "dmc-server.db")

	tarReader := tar.NewReader(decrypted)
	var manifest *Manifest
	databaseSeen := false
	databaseHash := sha256.New()
	databaseSize := int64(0)
	configSeen := false
	configHash := sha256.New()
	configSize := int64(0)

	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ler conteúdo criptografado do backup: %w", err)
		}
		if header.Typeflag != tar.TypeReg {
			return nil, errors.New("backup contém entrada que não é arquivo regular")
		}
		switch header.Name {
		case manifestArchivePath:
			if manifest != nil {
				return nil, errors.New("backup contém manifesto duplicado")
			}
			if header.Size <= 0 || header.Size > maxManifestArchiveSize {
				return nil, errors.New("manifesto do backup possui tamanho inválido")
			}
			content, err := io.ReadAll(io.LimitReader(tarReader, maxManifestArchiveSize+1))
			if err != nil {
				return nil, errors.New("falha ao ler manifesto do backup")
			}
			if len(content) > maxManifestArchiveSize {
				return nil, errors.New("manifesto do backup excede o limite")
			}
			manifest, err = parseManifest(content)
			if err != nil {
				return nil, err
			}
		case configArchivePath:
			if configSeen {
				return nil, errors.New("backup contém configuração duplicada")
			}
			if header.Size <= 0 || header.Size > maxManifestArchiveSize {
				return nil, errors.New("configuração do backup possui tamanho inválido")
			}
			content, err := io.ReadAll(io.TeeReader(tarReader, configHash))
			if err != nil {
				return nil, errors.New("falha ao ler configuração do backup")
			}
			if int64(len(content)) != header.Size {
				return nil, errors.New("tamanho lido da configuração diverge do tar")
			}
			var decodedConfig any
			if err := json.Unmarshal(content, &decodedConfig); err != nil {
				return nil, errors.New("configuração do backup não é JSON válido")
			}
			configSeen = true
			configSize = header.Size
		case databaseArchivePath:
			if databaseSeen {
				return nil, errors.New("backup contém banco duplicado")
			}
			if header.Size <= 0 {
				return nil, errors.New("banco do backup possui tamanho inválido")
			}
			file, err := os.OpenFile(databasePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				return nil, err
			}
			written, copyErr := io.Copy(io.MultiWriter(file, databaseHash), tarReader)
			closeErr := file.Close()
			if copyErr != nil {
				return nil, fmt.Errorf("extrair banco do backup: %w", copyErr)
			}
			if closeErr != nil {
				return nil, closeErr
			}
			if written != header.Size {
				return nil, errors.New("tamanho extraído do banco diverge do tar")
			}
			databaseSeen = true
			databaseSize = written
		default:
			return nil, errors.New("backup contém entrada inesperada")
		}
	}

	if _, err := io.Copy(io.Discard, decrypted); err != nil {
		return nil, fmt.Errorf("validar final do backup criptografado: %w", err)
	}
	if manifest == nil {
		return nil, errors.New("backup não contém manifesto")
	}
	if !databaseSeen {
		return nil, errors.New("backup não contém banco de dados")
	}
	if !configSeen {
		return nil, errors.New("backup não contém configuração")
	}
	if err := validateManifest(*manifest); err != nil {
		return nil, err
	}
	digest := hex.EncodeToString(databaseHash.Sum(nil))
	if digest != manifest.Database.SHA256 {
		return nil, errors.New("SHA-256 do banco diverge do manifesto")
	}
	if databaseSize != manifest.Database.SizeBytes {
		return nil, errors.New("tamanho do banco diverge do manifesto")
	}
	configDigest := hex.EncodeToString(configHash.Sum(nil))
	if configDigest != manifest.Config.SHA256 {
		return nil, errors.New("SHA-256 da configuração diverge do manifesto")
	}
	if configSize != manifest.Config.SizeBytes {
		return nil, errors.New("tamanho da configuração diverge do manifesto")
	}
	if err := verifySQLiteIntegrity(databasePath); err != nil {
		return nil, err
	}
	return &Verification{Manifest: *manifest, DatabaseSizeBytes: databaseSize, DatabaseSHA256: digest}, nil
}
