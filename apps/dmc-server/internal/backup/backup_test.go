package backup

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/database"
	"golang.org/x/crypto/chacha20poly1305"
)

const testBackupPassphrase = "senha-local-de-backup#teste"

func encryptedTestData(t *testing.T, plaintext []byte) []byte {
	t.Helper()
	var encrypted bytes.Buffer
	if err := Encrypt(testBackupPassphrase, bytes.NewReader(plaintext), &encrypted); err != nil {
		t.Fatalf("criptografar dados de teste: %v", err)
	}
	return encrypted.Bytes()
}

func TestEncryptDecryptRoundTripAcrossChunks(t *testing.T) {
	plaintext := make([]byte, defaultChunkSize+12345)
	for index := range plaintext {
		plaintext[index] = byte(index % 251)
	}
	encrypted := encryptedTestData(t, plaintext)
	if bytes.Contains(encrypted, plaintext[:1024]) {
		t.Fatal("conteúdo em claro encontrado no backup criptografado")
	}

	var decrypted bytes.Buffer
	if err := Decrypt(testBackupPassphrase, bytes.NewReader(encrypted), &decrypted); err != nil {
		t.Fatalf("descriptografar backup: %v", err)
	}
	if !bytes.Equal(decrypted.Bytes(), plaintext) {
		t.Fatal("round-trip criptográfico divergiu")
	}
}

func TestDecryptRejectsWrongPasswordTruncationAndTampering(t *testing.T) {
	encrypted := encryptedTestData(t, []byte(strings.Repeat("dados-secretos", 1000)))
	if err := Decrypt("senha-incorreta#1", bytes.NewReader(encrypted), io.Discard); err == nil {
		t.Fatal("senha incorreta foi aceita")
	}
	if err := Decrypt(testBackupPassphrase, bytes.NewReader(encrypted[:len(encrypted)-1]), io.Discard); err == nil {
		t.Fatal("backup truncado foi aceito")
	}
	tampered := append([]byte(nil), encrypted...)
	tampered[len(tampered)/2] ^= 0x01
	if err := Decrypt(testBackupPassphrase, bytes.NewReader(tampered), io.Discard); err == nil {
		t.Fatal("backup adulterado foi aceito")
	}
}

func TestDecryptRejectsTruncationAtChunkBoundary(t *testing.T) {
	plaintext := make([]byte, defaultChunkSize+1)
	encrypted := encryptedTestData(t, plaintext)
	headerLength := int(binary.BigEndian.Uint32(encrypted[len(formatMagic) : len(formatMagic)+4]))
	firstChunkEnd := len(formatMagic) + 4 + headerLength + 4 + chacha20poly1305.NonceSizeX + defaultChunkSize + 16
	if firstChunkEnd >= len(encrypted) {
		t.Fatalf("cálculo de boundary inválido: %d >= %d", firstChunkEnd, len(encrypted))
	}
	if err := Decrypt(testBackupPassphrase, bytes.NewReader(encrypted[:firstChunkEnd]), io.Discard); err == nil {
		t.Fatal("backup truncado exatamente depois de um chunk intermediário foi aceito")
	}
}

func TestCreateAndVerifyServerBackup(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "dmc-server.db"))
	if err != nil {
		t.Fatalf("abrir banco em arquivo temporário: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("aplicar migrações: %v", err)
	}
	if _, err := db.Exec("INSERT INTO server_settings(key, value_json, updated_at) VALUES ('teste', '{}', 1)"); err != nil {
		t.Fatalf("inserir configuração de teste: %v", err)
	}

	var encrypted bytes.Buffer
	manifest, err := Create(t.Context(), db, testBackupPassphrase, "test-version", map[string]any{"environment": "test", "database_path": ":memory:"}, &encrypted)
	if err != nil {
		t.Fatalf("criar backup: %v", err)
	}
	if manifest.ServerVersion != "test-version" || len(manifest.SchemaMigrations) == 0 {
		t.Fatalf("manifesto inesperado: %#v", manifest)
	}
	if bytes.Contains(encrypted.Bytes(), []byte("SQLite format 3\x00")) {
		t.Fatal("cabeçalho SQLite em claro encontrado no backup")
	}

	verification, err := Verify(testBackupPassphrase, bytes.NewReader(encrypted.Bytes()))
	if err != nil {
		t.Fatalf("verificar backup válido: %v", err)
	}
	if verification.Manifest.ServerVersion != "test-version" || verification.DatabaseSHA256 != manifest.Database.SHA256 {
		t.Fatalf("verificação inesperada: %#v", verification)
	}

	corrupted := append([]byte(nil), encrypted.Bytes()...)
	corrupted[len(corrupted)-3] ^= 0x80
	if _, err := Verify(testBackupPassphrase, bytes.NewReader(corrupted)); err == nil {
		t.Fatal("backup corrompido passou na verificação")
	}
}

func createBackupForRestoreTest(t *testing.T, dbPath, settingValue string) []byte {
	t.Helper()
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("abrir banco de origem: %v", err)
	}
	cleanup := func() { _ = db.Close() }
	if err := database.Migrate(t.Context(), db); err != nil {
		cleanup()
		t.Fatalf("aplicar migrações na origem: %v", err)
	}
	if _, err := db.Exec("INSERT INTO server_settings(key, value_json, updated_at) VALUES ('restore_test', json_quote(?), 1)", settingValue); err != nil {
		cleanup()
		t.Fatalf("inserir configuração da origem: %v", err)
	}
	var encrypted bytes.Buffer
	if _, err := Create(t.Context(), db, testBackupPassphrase, "test-version", map[string]any{"environment": "test"}, &encrypted); err != nil {
		cleanup()
		t.Fatalf("criar backup para restauração: %v", err)
	}
	cleanup()
	return encrypted.Bytes()
}

func readRestoreTestSetting(t *testing.T, db *sql.DB) string {
	t.Helper()
	var value string
	if err := db.QueryRow("SELECT value_json FROM server_settings WHERE key = 'restore_test'").Scan(&value); err != nil {
		t.Fatalf("ler configuração restaurada: %v", err)
	}
	return value
}

func TestRestoreReplacesLiveDatabaseAndAppliesMigrations(t *testing.T) {
	tempDir := t.TempDir()
	backupContent := createBackupForRestoreTest(t, filepath.Join(tempDir, "source.db"), "valor-do-backup")

	db, err := database.Open(filepath.Join(tempDir, "current.db"))
	if err != nil {
		t.Fatalf("abrir banco atual: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("aplicar migrações no atual: %v", err)
	}
	if _, err := db.Exec("INSERT INTO server_settings(key, value_json, updated_at) VALUES ('restore_test', json_quote('valor-atual'), 1)"); err != nil {
		t.Fatalf("inserir configuração atual: %v", err)
	}

	supported, err := database.KnownMigrationVersions()
	if err != nil {
		t.Fatalf("listar migrações: %v", err)
	}
	verification, err := Restore(t.Context(), db, testBackupPassphrase, bytes.NewReader(backupContent), supported, database.Migrate)
	if err != nil {
		t.Fatalf("restaurar backup válido: %v", err)
	}
	if verification.DatabaseSHA256 == "" || verification.Manifest.ServerVersion != "test-version" {
		t.Fatalf("verificação de restauração inesperada: %#v", verification)
	}
	if got := readRestoreTestSetting(t, db); got != `"valor-do-backup"` {
		t.Fatalf("configuração restaurada inesperada: %s", got)
	}
	var migrationCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&migrationCount); err != nil {
		t.Fatalf("contar migrações restauradas: %v", err)
	}
	if migrationCount != len(supported) {
		t.Fatalf("migrações restauradas=%d, esperado=%d", migrationCount, len(supported))
	}
}

func TestRestoreFailureRollsBackCurrentDatabase(t *testing.T) {
	tempDir := t.TempDir()
	backupContent := createBackupForRestoreTest(t, filepath.Join(tempDir, "source.db"), "valor-do-backup")

	db, err := database.Open(filepath.Join(tempDir, "current.db"))
	if err != nil {
		t.Fatalf("abrir banco atual: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("aplicar migrações no atual: %v", err)
	}
	if _, err := db.Exec("INSERT INTO server_settings(key, value_json, updated_at) VALUES ('restore_test', json_quote('valor-atual'), 1)"); err != nil {
		t.Fatalf("inserir configuração atual: %v", err)
	}

	supported, err := database.KnownMigrationVersions()
	if err != nil {
		t.Fatalf("listar migrações: %v", err)
	}
	migrationFailure := func(context.Context, *sql.DB) error {
		return errors.New("falha proposital de migração")
	}
	if _, err := Restore(t.Context(), db, testBackupPassphrase, bytes.NewReader(backupContent), supported, migrationFailure); err == nil {
		t.Fatal("restauração com migração falha foi aceita")
	}
	if got := readRestoreTestSetting(t, db); got != `"valor-atual"` {
		t.Fatalf("rollback não preservou valor atual: %s", got)
	}
}

func TestValidateMigrationCompatibilityRequiresKnownPrefix(t *testing.T) {
	supported := []string{"000001_initial_schema.sql", "000002_agent_enrollment.sql"}
	if err := validateMigrationCompatibility(supported, supported); err != nil {
		t.Fatalf("prefixo completo deveria ser aceito: %v", err)
	}
	if err := validateMigrationCompatibility(supported[:1], supported); err != nil {
		t.Fatalf("prefixo parcial deveria ser aceito para migração posterior: %v", err)
	}
	if err := validateMigrationCompatibility([]string{"000001_initial_schema.sql", "999999_future.sql"}, supported); err == nil {
		t.Fatal("migração futura desconhecida foi aceita")
	}
	if err := validateMigrationCompatibility([]string{"000002_agent_enrollment.sql"}, supported); err == nil {
		t.Fatal("sequência fora de ordem foi aceita")
	}
}
