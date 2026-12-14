package resumehash

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestHashPrefixMatchesChunkChainAndContentHash(t *testing.T) {
	payload := make([]byte, ChunkBytes+17)
	for index := range payload {
		payload[index] = byte((index*5 + 1) % 251)
	}
	first := payload[:ChunkBytes]
	second := payload[ChunkBytes:]
	afterFirst, err := AdvanceHex("", 0, first)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := AdvanceHex(afterFirst, uint64(len(first)), second)
	if err != nil {
		t.Fatal(err)
	}
	actual, contentHash, err := HashPrefix(bytes.NewReader(payload), uint64(len(payload)))
	if err != nil {
		t.Fatal(err)
	}
	if actual != expected {
		t.Fatalf("encadeamento do prefixo diverge: got=%s want=%s", actual, expected)
	}
	contentSum := sha256.Sum256(payload)
	if hex.EncodeToString(contentHash.Sum(nil)) != hex.EncodeToString(contentSum[:]) {
		t.Fatal("hash de conteúdo semeado pelo prefixo diverge")
	}
}

func TestHashPrefixRejectsTruncatedReader(t *testing.T) {
	if _, _, err := HashPrefix(bytes.NewReader([]byte("curto")), uint64(ChunkBytes)); err == nil {
		t.Fatal("prefixo truncado deveria falhar")
	}
}

func TestAdvanceHexRejectsInvalidPreviousHash(t *testing.T) {
	if _, err := AdvanceHex("invalido", 0, []byte("dados")); err == nil {
		t.Fatal("hash anterior inválido deveria falhar")
	}
	if ValidHex("invalido") {
		t.Fatal("ValidHex aceitou valor inválido")
	}
}
