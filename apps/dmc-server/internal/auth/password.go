package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory      uint32 = 128 * 1024
	argonIterations  uint32 = 4
	argonParallelism uint8  = 2
	argonSaltLength         = 16
	argonKeyLength   uint32 = 32

	DummyPasswordHash = "$argon2id$v=19$m=131072,t=4,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

var argonConcurrency = make(chan struct{}, 1)

func HashPassword(password string) (string, error) {
	passwordLength := utf8.RuneCountInString(password)
	if passwordLength < 12 {
		return "", errors.New("senha deve ter pelo menos 12 caracteres")
	}
	if passwordLength > 128 {
		return "", errors.New("senha deve ter no máximo 128 caracteres")
	}
	salt := make([]byte, argonSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("gerar salt: %w", err)
	}
	key := deriveArgonKey(password, salt, argonIterations, argonMemory, argonParallelism, argonKeyLength)
	return fmt.Sprintf(
		"$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory,
		argonIterations,
		argonParallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errors.New("formato de hash de senha inválido")
	}
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return false, errors.New("parâmetros Argon2id inválidos")
	}
	memory, err := parseUint32Param(params[0], "m=")
	if err != nil {
		return false, err
	}
	iterations, err := parseUint32Param(params[1], "t=")
	if err != nil {
		return false, err
	}
	parallelism64, err := strconv.ParseUint(strings.TrimPrefix(params[2], "p="), 10, 8)
	if err != nil || !strings.HasPrefix(params[2], "p=") {
		return false, errors.New("paralelismo Argon2id inválido")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errors.New("salt Argon2id inválido")
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, errors.New("hash Argon2id inválido")
	}
	actual := deriveArgonKey(password, salt, iterations, memory, uint8(parallelism64), uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

func deriveArgonKey(password string, salt []byte, iterations, memory uint32, parallelism uint8, keyLength uint32) []byte {
	argonConcurrency <- struct{}{}
	defer func() { <-argonConcurrency }()
	return argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, keyLength)
}

func parseUint32Param(value, prefix string) (uint32, error) {
	if !strings.HasPrefix(value, prefix) {
		return 0, errors.New("parâmetro Argon2id inválido")
	}
	parsed, err := strconv.ParseUint(strings.TrimPrefix(value, prefix), 10, 32)
	if err != nil {
		return 0, errors.New("parâmetro Argon2id inválido")
	}
	return uint32(parsed), nil
}
