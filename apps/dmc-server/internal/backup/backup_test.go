package backup

import (
	"bytes"
	"encoding/binary"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/database"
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
