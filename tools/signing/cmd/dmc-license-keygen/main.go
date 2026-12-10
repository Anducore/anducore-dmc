package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
)

func main() {
	keyID := flag.String("kid", "", "identificador opcional da chave para exibição")
	privateOut := flag.String("private-out", "", "opcionalmente grava a chave privada em arquivo novo com permissão 0600 em vez de exibi-la")
	publicOut := flag.String("public-out", "", "opcionalmente grava a chave pública em arquivo novo com permissão 0644")
	flag.Parse()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gerar chave Ed25519: %v\n", err)
		os.Exit(1)
	}
	encodedPrivate := base64.RawURLEncoding.EncodeToString(privateKey)
	encodedPublic := base64.RawURLEncoding.EncodeToString(publicKey)
	if *keyID != "" {
		fmt.Printf("kid=%s\n", *keyID)
	}
	if *privateOut == "" {
		fmt.Printf("private_key_base64url=%s\n", encodedPrivate)
	} else if err := writeNewFile(*privateOut, encodedPrivate, 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "gravar chave privada: %v\n", err)
		os.Exit(1)
	} else {
		fmt.Fprintf(os.Stderr, "chave privada gravada em %s\n", *privateOut)
	}
	if *publicOut == "" {
		fmt.Printf("public_key_base64url=%s\n", encodedPublic)
	} else if err := writeNewFile(*publicOut, encodedPublic, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "gravar chave pública: %v\n", err)
		os.Exit(1)
	} else {
		fmt.Printf("public_key_file=%s\n", *publicOut)
	}
	fmt.Fprintln(os.Stderr, "Guarde a chave privada fora do repositório e configure-a somente por secreto/arquivo protegido.")
}

func writeNewFile(path, value string, permission os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, permission)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(value + "\n"); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
