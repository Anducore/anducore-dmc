// Package updatemeta define os formatos assinados dos metadados de atualização de agentes e do servidor.
package updatemeta

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const Schema = "dmc.agent.update/v1"
const ServerSchema = "dmc.server.update/v1"

// Manifest descreve um pacote de atualização. A assinatura cobre CanonicalPayload.
type Manifest struct {
	Schema    string `json:"schema"`
	OSType    string `json:"os_type"`
	Arch      string `json:"arch"`
	Version   string `json:"version"`
	FileName  string `json:"file_name"`
	SizeBytes uint64 `json:"size_bytes"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
}

// CanonicalPayload é a sequência única e ordenada assinada com Ed25519.
func CanonicalPayload(m Manifest) []byte {
	return CanonicalPayloadForSchema(m)
}

// CanonicalPayloadForSchema é a sequência única e ordenada assinada com Ed25519
// para o esquema declarado no manifesto.
func CanonicalPayloadForSchema(m Manifest) []byte {
	prefix := "dmc-agent-update-v1"
	if m.Schema == ServerSchema {
		prefix = "dmc-server-update-v1"
	}
	return []byte(fmt.Sprintf(
		prefix+"\n%s\n%s\n%s\n%s\n%d\n%s\n",
		m.OSType,
		m.Arch,
		m.Version,
		m.FileName,
		m.SizeBytes,
		strings.ToLower(m.SHA256),
	))
}

func ValidateUnsigned(m Manifest) error {
	return ValidateUnsignedForSchema(m, Schema)
}

func ValidateServerUnsigned(m Manifest) error {
	return ValidateUnsignedForSchema(m, ServerSchema)
}

func ValidateUnsignedForSchema(m Manifest, schema string) error {
	if m.Schema != schema || (schema != Schema && schema != ServerSchema) {
		return errors.New("esquema de manifesto não suportado")
	}
	if m.OSType == "" || m.Arch == "" || m.Version == "" || m.FileName == "" || m.SHA256 == "" {
		return errors.New("manifesto de atualização incompleto")
	}
	if strings.ContainsAny(m.FileName, `/\\`) || m.FileName == "." || m.FileName == ".." {
		return errors.New("nome de arquivo de atualização inválido")
	}
	if len(m.SHA256) != 64 {
		return errors.New("sha256 do manifesto inválido")
	}
	if _, err := hex.DecodeString(m.SHA256); err != nil {
		return errors.New("sha256 do manifesto não é hexadecimal")
	}
	if m.SizeBytes == 0 {
		return errors.New("tamanho do pacote de atualização inválido")
	}
	if _, err := ParseVersion(m.Version); err != nil {
		return fmt.Errorf("versão do manifesto inválida: %w", err)
	}
	return nil
}

// Verify valida a assinatura Ed25519 usando a chave pública em base64url sem padding.
func Verify(m Manifest, publicKeyBase64 string) error {
	return VerifyForSchema(m, Schema, publicKeyBase64)
}

func VerifyServer(m Manifest, publicKeyBase64 string) error {
	return VerifyForSchema(m, ServerSchema, publicKeyBase64)
}

func VerifyForSchema(m Manifest, schema, publicKeyBase64 string) error {
	if err := ValidateUnsignedForSchema(m, schema); err != nil {
		return err
	}
	if publicKeyBase64 == "" {
		return errors.New("chave pública de atualização não configurada")
	}
	publicKey, err := base64.RawURLEncoding.DecodeString(publicKeyBase64)
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		return errors.New("chave pública de atualização inválida")
	}
	signature, err := base64.RawURLEncoding.DecodeString(m.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return errors.New("assinatura do manifesto inválida")
	}
	if !ed25519.Verify(ed25519.PublicKey(publicKey), CanonicalPayloadForSchema(m), signature) {
		return errors.New("assinatura do pacote de atualização não confere")
	}
	return nil
}

type Version [3]int

func ParseVersion(value string) (Version, error) {
	var parsed Version
	value = strings.TrimPrefix(strings.TrimSpace(value), "v")
	parts := strings.Split(value, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return parsed, errors.New("versão deve usar formato major.minor[.patch]")
	}
	for index := range parsed {
		if index >= len(parts) {
			continue
		}
		part := parts[index]
		if part == "" {
			return parsed, errors.New("componente de versão vazio")
		}
		for _, char := range part {
			if char < '0' || char > '9' {
				return parsed, errors.New("versão deve conter apenas números e pontos")
			}
		}
		number, err := strconv.Atoi(part)
		if err != nil {
			return parsed, err
		}
		parsed[index] = number
	}
	return parsed, nil
}

// CompareVersions retorna -1 quando a < b, 0 quando iguais e 1 quando a > b.
func CompareVersions(a, b string) (int, error) {
	left, err := ParseVersion(a)
	if err != nil {
		return 0, fmt.Errorf("versão %q inválida: %w", a, err)
	}
	right, err := ParseVersion(b)
	if err != nil {
		return 0, fmt.Errorf("versão %q inválida: %w", b, err)
	}
	for index := range left {
		if left[index] < right[index] {
			return -1, nil
		}
		if left[index] > right[index] {
			return 1, nil
		}
	}
	return 0, nil
}

func IsNewer(candidate, current string) bool {
	comparison, err := CompareVersions(candidate, current)
	return err == nil && comparison > 0
}
