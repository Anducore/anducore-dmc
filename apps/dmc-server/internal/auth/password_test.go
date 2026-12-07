package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("SenhaForte#2026!")
	if err != nil {
		t.Fatalf("hash de senha: %v", err)
	}

	valid, err := VerifyPassword("SenhaForte#2026!", hash)
	if err != nil {
		t.Fatalf("verificar senha válida: %v", err)
	}
	if !valid {
		t.Fatal("senha válida não foi aceita")
	}

	valid, err = VerifyPassword("senha-incorreta", hash)
	if err != nil {
		t.Fatalf("verificar senha inválida: %v", err)
	}
	if valid {
		t.Fatal("senha incorreta foi aceita")
	}
}

func TestHashPasswordRejectsShortPassword(t *testing.T) {
	if _, err := HashPassword("curta"); err == nil {
		t.Fatal("senha curta foi aceita")
	}
}

func TestHashPasswordRejectsLongPassword(t *testing.T) {
	if _, err := HashPassword(strings.Repeat("á", 129)); err == nil {
		t.Fatal("senha longa foi aceita")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	valid, err := VerifyPassword("SenhaForte#2026!", "hash-invalido")
	if err == nil {
		t.Fatal("hash malformado não retornou erro")
	}
	if valid {
		t.Fatal("hash malformado foi aceito")
	}
}

func TestDummyPasswordHashHasValidFormat(t *testing.T) {
	valid, err := VerifyPassword("senha-incorreta", DummyPasswordHash)
	if err != nil {
		t.Fatalf("hash dummy inválido: %v", err)
	}
	if valid {
		t.Fatal("hash dummy aceitou senha incorreta")
	}
}
