package httpapi

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	enrollmentCodeEncryptionSettingKey = "enrollment_code_encryption_key"
	enrollmentCodeCiphertextPrefix     = "xcp1."
)

var errEnrollmentCodeCiphertextInvalid = errors.New("cópia cifrada do código inválida")

func encodeServerSettingString(value string) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func decodeServerSettingString(value string) (string, error) {
	var decoded string
	if err := json.Unmarshal([]byte(value), &decoded); err != nil {
		return "", err
	}
	return decoded, nil
}

func (s *Server) readEnrollmentCodeEncryptionKey(ctx context.Context) ([]byte, bool, error) {
	setting, err := s.queries.GetServerSetting(ctx, enrollmentCodeEncryptionSettingKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	encoded, err := decodeServerSettingString(setting.ValueJson)
	if err != nil {
		return nil, true, fmt.Errorf("decodificar chave de cifragem de códigos: %w", err)
	}
	key, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(key) != chacha20poly1305.KeySize {
		return nil, true, errors.New("chave de cifragem de códigos inválida")
	}
	return key, true, nil
}

// enrollmentCodeEncryptionKey obtém a chave operacional ou a cria na primeira
// utilização. Depois de gravar uma chave candidata, relê o valor persistido para
// convergir corretamente no caso raro de duas criações concorrentes.
func (s *Server) enrollmentCodeEncryptionKey(ctx context.Context) ([]byte, error) {
	s.enrollmentCodeKeyMu.Lock()
	defer s.enrollmentCodeKeyMu.Unlock()
	key, exists, err := s.readEnrollmentCodeEncryptionKey(ctx)
	if err != nil {
		return nil, err
	}
	if exists {
		return key, nil
	}

	key = make([]byte, chacha20poly1305.KeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("gerar chave de cifragem de códigos: %w", err)
	}
	encodedKey := base64.RawURLEncoding.EncodeToString(key)
	valueJSON, err := encodeServerSettingString(encodedKey)
	if err != nil {
		return nil, err
	}
	if err := s.queries.UpsertServerSetting(ctx, storegen.UpsertServerSettingParams{
		Key:       enrollmentCodeEncryptionSettingKey,
		ValueJson: valueJSON,
		UpdatedAt: time.Now().UnixMilli(),
	}); err != nil {
		return nil, fmt.Errorf("gravar chave de cifragem de códigos: %w", err)
	}
	key, exists, err = s.readEnrollmentCodeEncryptionKey(ctx)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, errors.New("chave de cifragem de códigos não persistiu")
	}
	return key, nil
}

func (s *Server) encryptEnrollmentCode(ctx context.Context, code string) (sql.NullString, error) {
	key, err := s.enrollmentCodeEncryptionKey(ctx)
	if err != nil {
		return sql.NullString{}, err
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return sql.NullString{}, err
	}
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := rand.Read(nonce); err != nil {
		return sql.NullString{}, fmt.Errorf("gerar nonce de código de ativação: %w", err)
	}
	ciphertext := aead.Seal(nil, nonce, []byte(code), []byte("dmc.enrollment-code/v1"))
	combined := append(nonce, ciphertext...)
	return nullString(enrollmentCodeCiphertextPrefix + base64.RawURLEncoding.EncodeToString(combined)), nil
}

func (s *Server) decryptEnrollmentCode(ctx context.Context, ciphertext string) (string, error) {
	if ciphertext == "" || len(ciphertext) <= len(enrollmentCodeCiphertextPrefix) || ciphertext[:len(enrollmentCodeCiphertextPrefix)] != enrollmentCodeCiphertextPrefix {
		return "", errEnrollmentCodeCiphertextInvalid
	}
	combined, err := base64.RawURLEncoding.DecodeString(ciphertext[len(enrollmentCodeCiphertextPrefix):])
	if err != nil || len(combined) <= chacha20poly1305.NonceSizeX+chacha20poly1305.Overhead {
		return "", errEnrollmentCodeCiphertextInvalid
	}
	key, err := s.enrollmentCodeEncryptionKey(ctx)
	if err != nil {
		return "", err
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return "", err
	}
	nonce := combined[:chacha20poly1305.NonceSizeX]
	plaintext, err := aead.Open(nil, nonce, combined[chacha20poly1305.NonceSizeX:], []byte("dmc.enrollment-code/v1"))
	if err != nil {
		return "", errEnrollmentCodeCiphertextInvalid
	}
	code := string(plaintext)
	if auth.NormalizeEnrollmentCode(code) == "" {
		return "", errEnrollmentCodeCiphertextInvalid
	}
	return code, nil
}
