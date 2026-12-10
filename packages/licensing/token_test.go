package licensing

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func testKeys(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	privateKey := ed25519.NewKeyFromSeed(seed)
	return privateKey.Public().(ed25519.PublicKey), privateKey
}

func validClaims() Claims {
	return Claims{
		Issuer:         "https://www.anducore.com",
		Subject:        "ins_test",
		Audience:       Audience,
		IssuedAt:       1760000000,
		NotBefore:      1760000000,
		ExpiresAt:      1760000000 + 7*24*60*60,
		TokenID:        "tok_test",
		LicenseID:      "lic_test",
		AccountID:      "acc_test",
		InstallationID: "ins_test",
		Plan:           "free",
		DeviceLimit:    5,
		LicenseVersion: 1,
	}
}

func TestSignAndVerifyRoundTrip(t *testing.T) {
	publicKey, privateKey := testKeys(t)
	claims := validClaims()
	token, err := Sign(claims, privateKey, "dev-key-1")
	if err != nil {
		t.Fatalf("assinar token: %v", err)
	}
	if len(strings.Split(token, ".")) != 3 {
		t.Fatalf("token não está no formato compacto: %q", token)
	}
	verified, err := Verify(token, publicKey, time.Unix(claims.IssuedAt+60, 0), Audience)
	if err != nil {
		t.Fatalf("verificar token: %v", err)
	}
	if verified != claims {
		t.Fatalf("claims divergentes: %#v != %#v", verified, claims)
	}
}

func TestVerifyRejectsTamperingAndWrongKey(t *testing.T) {
	publicKey, privateKey := testKeys(t)
	token, err := Sign(validClaims(), privateKey, "dev-key-1")
	if err != nil {
		t.Fatalf("assinar token: %v", err)
	}
	parts := strings.Split(token, ".")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decodificar payload: %v", err)
	}
	payload[10] ^= 0x01
	parts[1] = base64.RawURLEncoding.EncodeToString(payload)
	if _, err := Verify(strings.Join(parts, "."), publicKey, time.Unix(1760000060, 0), Audience); err == nil {
		t.Fatal("token adulterado foi aceito")
	}

	otherPublic, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("gerar outra chave: %v", err)
	}
	if _, err := Verify(token, otherPublic, time.Unix(1760000060, 0), Audience); err == nil {
		t.Fatal("token verificado com chave errada foi aceito")
	}
}

func TestVerifyRejectsExpirationAndAudience(t *testing.T) {
	publicKey, privateKey := testKeys(t)
	claims := validClaims()
	token, err := Sign(claims, privateKey, "dev-key-1")
	if err != nil {
		t.Fatalf("assinar token: %v", err)
	}
	if _, err := Verify(token, publicKey, time.Unix(claims.ExpiresAt+int64(ClockSkewTolerance/time.Second)+1, 0), Audience); err == nil {
		t.Fatal("token expirado além da tolerância foi aceito")
	}
	if _, err := Verify(token, publicKey, time.Unix(claims.IssuedAt+60, 0), "outro-audience"); err == nil {
		t.Fatal("audience incorreta foi aceita")
	}
}

func TestVerifyToleratesSmallClockSkew(t *testing.T) {
	publicKey, privateKey := testKeys(t)
	claims := validClaims()
	token, err := Sign(claims, privateKey, "dev-key-1")
	if err != nil {
		t.Fatalf("assinar token: %v", err)
	}

	withinSkew := time.Unix(claims.NotBefore-int64(ClockSkewTolerance/time.Second)+1, 0)
	if _, err := Verify(token, publicKey, withinSkew, Audience); err != nil {
		t.Fatalf("token dentro da tolerância de relógio foi rejeitado: %v", err)
	}
	beyondSkew := time.Unix(claims.NotBefore-int64(ClockSkewTolerance/time.Second)-1, 0)
	if _, err := Verify(token, publicKey, beyondSkew, Audience); err == nil {
		t.Fatal("token futuro além da tolerância de relógio foi aceito")
	}
}

func TestVerifyWithKeyResolverSelectsKeyByKid(t *testing.T) {
	_, oldPrivate := testKeys(t)
	newPublic, newPrivate, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("gerar segunda chave: %v", err)
	}
	token, err := Sign(validClaims(), newPrivate, "new-key")
	if err != nil {
		t.Fatalf("assinar token com nova chave: %v", err)
	}
	resolver := func(keyID string) (ed25519.PublicKey, bool) {
		if keyID == "new-key" {
			return newPublic, true
		}
		return nil, false
	}
	if _, err := VerifyWithKeyResolver(token, resolver, time.Unix(1760000060, 0), Audience); err != nil {
		t.Fatalf("resolver não selecionou a chave pelo kid: %v", err)
	}

	oldToken, err := Sign(validClaims(), oldPrivate, "old-key")
	if err != nil {
		t.Fatalf("assinar token com chave antiga: %v", err)
	}
	if _, err := VerifyWithKeyResolver(oldToken, resolver, time.Unix(1760000060, 0), Audience); err == nil {
		t.Fatal("token com kid desconhecido foi aceito")
	}
}

func TestParseVerifiedStructureAcceptsExpiredTokenForGraceEvaluation(t *testing.T) {
	publicKey, privateKey := testKeys(t)
	claims := validClaims()
	token, err := Sign(claims, privateKey, "dev-key-1")
	if err != nil {
		t.Fatalf("assinar token: %v", err)
	}
	parsed, err := ParseVerifiedStructure(token, publicKey, Audience)
	if err != nil {
		t.Fatalf("analisar estrutura assinada: %v", err)
	}
	if parsed.LicenseID != claims.LicenseID || parsed.DeviceLimit != claims.DeviceLimit {
		t.Fatalf("claims estruturais inesperadas: %#v", parsed)
	}
}

func TestAntiRollbackComparison(t *testing.T) {
	current := validClaims()
	candidate := current
	candidate.LicenseVersion = 2
	if !IsNewerLicense(candidate, current) {
		t.Fatal("versão mais nova não foi reconhecida")
	}
	candidate.LicenseVersion = 1
	if IsNewerLicense(candidate, current) {
		t.Fatal("mesma versão foi tratada como mais nova")
	}
	candidate.LicenseVersion = 2
	candidate.InstallationID = "outra-instalacao"
	if IsNewerLicense(candidate, current) {
		t.Fatal("licença de outra instalação foi tratada como substituta")
	}
}

func TestOperationalStateGraceAndExpiration(t *testing.T) {
	now := time.Unix(1760000000, 0)
	issued := now.Unix()
	expires := now.Add(7 * 24 * time.Hour).Unix()

	state := EvaluateOperationalState(expires, issued, now.Add(time.Hour))
	if state.Status != StatusValid || state.RenewalDue {
		t.Fatalf("estado inicial inesperado: %#v", state)
	}
	state = EvaluateOperationalState(expires, issued, now.Add(25*time.Hour))
	if state.Status != StatusValid || !state.RenewalDue {
		t.Fatalf("renovação devida não calculada: %#v", state)
	}
	state = EvaluateOperationalState(expires, issued, now.Add(8*24*time.Hour))
	if state.Status != StatusGrace || !CanUseCapacity(state.Status) {
		t.Fatalf("tolerância não calculada: %#v", state)
	}
	state = EvaluateOperationalState(expires, issued, now.Add(31*24*time.Hour))
	if state.Status != StatusExpired || CanUseCapacity(state.Status) {
		t.Fatalf("expiração após tolerância não calculada: %#v", state)
	}
}
