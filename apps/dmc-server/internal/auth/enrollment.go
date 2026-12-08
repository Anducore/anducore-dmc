package auth

import (
	"crypto/rand"
	"fmt"
	"strings"
)

const crockfordAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewEnrollmentCode gera um código com 128 bits de entropia em Base32 estilo Crockford.
func NewEnrollmentCode() (string, error) {
	entropy := make([]byte, 16)
	if _, err := rand.Read(entropy); err != nil {
		return "", fmt.Errorf("gerar código de ativação: %w", err)
	}

	var bits uint32
	var bitCount uint
	plain := make([]byte, 0, 26)
	for _, value := range entropy {
		bits = (bits << 8) | uint32(value)
		bitCount += 8
		for bitCount >= 5 {
			bitCount -= 5
			plain = append(plain, crockfordAlphabet[(bits>>bitCount)&31])
		}
	}
	if bitCount > 0 {
		plain = append(plain, crockfordAlphabet[(bits<<(5-bitCount))&31])
	}

	grouped := make([]string, 0, 7)
	for len(plain) > 4 {
		grouped = append(grouped, string(plain[:4]))
		plain = plain[4:]
	}
	if len(plain) > 0 {
		grouped = append(grouped, string(plain))
	}
	return strings.Join(grouped, "-"), nil
}

// NormalizeEnrollmentCode remove formatação e normaliza letras para comparação segura.
func NormalizeEnrollmentCode(code string) string {
	var builder strings.Builder
	for _, value := range strings.ToUpper(strings.TrimSpace(code)) {
		if value == '-' || value == ' ' {
			continue
		}
		builder.WriteRune(value)
	}
	return builder.String()
}
