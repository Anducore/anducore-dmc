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
	"os"
	"path/filepath"

	"github.com/superard/anducore-dmc/packages/updatemeta"
)

type signingKeyFile struct {
	PrivateKey string `json:"private_key"`
	PublicKey  string `json:"public_key"`
}

func main() {
	keyPath := flag.String("key", "", "caminho da chave Ed25519 de assinatura de desenvolvimento/release")
	ensureKey := flag.Bool("ensure-key", false, "cria a chave se necessário e imprime a chave pública")
	packagePath := flag.String("package", "", "arquivo MSI/pacote a assinar")
	version := flag.String("version", "", "versão do pacote")
	osType := flag.String("os", "windows", "sistema operacional alvo")
	arch := flag.String("arch", "x64", "arquitetura alvo")
	outputPath := flag.String("out", "", "caminho do manifesto JSON assinado")
	schema := flag.String("schema", updatemeta.Schema, "esquema do manifesto de atualização")
	flag.Parse()

	if *keyPath == "" {
		fatal(errors.New("informe -key"))
	}
	key, err := loadOrCreateKey(*keyPath)
	if err != nil {
		fatal(err)
	}
	publicKey := base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	if *ensureKey {
		fmt.Println(publicKey)
		return
	}
	if *packagePath == "" || *version == "" || *outputPath == "" {
		fatal(errors.New("informe -package, -version e -out"))
	}
	if err := signPackage(key, *packagePath, *version, *osType, *arch, *schema, *outputPath); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "dmc-update-sign: %v\n", err)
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

func signPackage(privateKey ed25519.PrivateKey, packagePath, version, osType, arch, schema, outputPath string) error {
	file, err := os.Open(packagePath)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return err
	}
	manifest := updatemeta.Manifest{
		Schema:    schema,
		OSType:    osType,
		Arch:      arch,
		Version:   version,
		FileName:  filepath.Base(packagePath),
		SizeBytes: uint64(size),
		SHA256:    hex.EncodeToString(hash.Sum(nil)),
	}
	if err := updatemeta.ValidateUnsignedForSchema(manifest, schema); err != nil {
		return err
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, updatemeta.CanonicalPayloadForSchema(manifest)))
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(outputPath, append(encoded, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("manifesto assinado: %s\n", outputPath)
	return nil
}
