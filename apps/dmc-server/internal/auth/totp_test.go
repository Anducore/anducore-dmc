package auth

import (
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

func TestTOTPURLIncludesExplicitAuthenticatorParameters(t *testing.T) {
	const secret = "JBSWY3DPEHPK3PXP"

	key, err := otp.NewKeyFromURL(TOTPURL(secret, "admin@example.com"))
	if err != nil {
		t.Fatalf("interpretar URL otpauth: %v", err)
	}

	if key.Type() != "totp" {
		t.Fatalf("tipo inesperado: %q", key.Type())
	}
	if key.Issuer() != "Anducore DMC" {
		t.Fatalf("emissor inesperado: %q", key.Issuer())
	}
	if key.AccountName() != "admin@example.com" {
		t.Fatalf("conta inesperada: %q", key.AccountName())
	}
	if key.Secret() != secret {
		t.Fatalf("segredo inesperado: %q", key.Secret())
	}
	if key.Period() != 30 {
		t.Fatalf("período inesperado: %d", key.Period())
	}
	if key.Algorithm() != otp.AlgorithmSHA1 {
		t.Fatalf("algoritmo inesperado: %v", key.Algorithm())
	}
	if key.Digits() != otp.DigitsSix {
		t.Fatalf("dígitos inesperados: %v", key.Digits())
	}
}

func TestValidateTOTPAcceptsWhitespaceFormatting(t *testing.T) {
	const secret = "JBSWY3DPEHPK3PXP"

	code, err := totp.GenerateCode(secret, time.Now().UTC())
	if err != nil {
		t.Fatalf("gerar código TOTP: %v", err)
	}

	for _, formatted := range []string{
		code,
		code[:3] + " " + code[3:],
		"\t" + code + "\n",
	} {
		if !ValidateTOTP(secret, formatted) {
			t.Fatalf("código válido %q não foi aceito", formatted)
		}
	}
}
