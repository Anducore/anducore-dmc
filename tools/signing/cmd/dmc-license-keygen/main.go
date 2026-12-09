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
	flag.Parse()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gerar chave Ed25519: %v\n", err)
		os.Exit(1)
	}
	if *keyID != "" {
		fmt.Printf("kid=%s\n", *keyID)
	}
	fmt.Printf("private_key_base64url=%s\n", base64.RawURLEncoding.EncodeToString(privateKey))
	fmt.Printf("public_key_base64url=%s\n", base64.RawURLEncoding.EncodeToString(publicKey))
	fmt.Fprintln(os.Stderr, "Guarde a chave privada fora do repositório e configure-a somente por secreto/arquivo protegido.")
}
