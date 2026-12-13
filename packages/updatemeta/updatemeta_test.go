package updatemeta

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"
)

func TestVerifyManifest(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		Schema:    Schema,
		OSType:    "windows",
		Arch:      "x64",
		Version:   "0.1.4",
		FileName:  "agent.msi",
		SizeBytes: 123,
		SHA256:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, CanonicalPayload(manifest)))
	if err := Verify(manifest, base64.RawURLEncoding.EncodeToString(publicKey)); err != nil {
		t.Fatalf("assinatura válida rejeitada: %v", err)
	}
	manifest.Version = "0.1.5"
	if err := Verify(manifest, base64.RawURLEncoding.EncodeToString(publicKey)); err == nil {
		t.Fatal("assinatura adulterada foi aceita")
	}
}

func TestServerManifestUsesSeparateSignatureDomain(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		Schema:    ServerSchema,
		OSType:    "windows",
		Arch:      "x64",
		Version:   "0.1.31",
		FileName:  "server.msi",
		SizeBytes: 123,
		SHA256:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, CanonicalPayloadForSchema(manifest)))
	encodedPublicKey := base64.RawURLEncoding.EncodeToString(publicKey)
	if err := VerifyServer(manifest, encodedPublicKey); err != nil {
		t.Fatalf("assinatura válida de servidor rejeitada: %v", err)
	}

	agentPayloadManifest := manifest
	agentPayloadManifest.Schema = Schema
	crossDomainSignature := base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, CanonicalPayloadForSchema(agentPayloadManifest)))
	manifest.Signature = crossDomainSignature
	if err := VerifyServer(manifest, encodedPublicKey); err == nil {
		t.Fatal("assinatura no domínio de agente foi aceita para manifesto de servidor")
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.4", "0.1.3", 1},
		{"0.1.3", "0.1.3", 0},
		{"0.1.3", "0.2.0", -1},
		{"1.0", "1.0.0", 0},
	}
	for _, testCase := range cases {
		got, err := CompareVersions(testCase.a, testCase.b)
		if err != nil {
			t.Fatal(err)
		}
		if got != testCase.want {
			t.Fatalf("CompareVersions(%q,%q)=%d, esperado %d", testCase.a, testCase.b, got, testCase.want)
		}
	}
}
