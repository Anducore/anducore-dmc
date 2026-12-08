package auth

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/pquerna/otp/totp"
)

func NewTOTP(accountName string) (secret, otpauthURL string, err error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "Anducore DMC",
		AccountName: accountName,
		SecretSize:  20,
	})
	if err != nil {
		return "", "", fmt.Errorf("gerar segredo TOTP: %w", err)
	}
	return key.Secret(), key.URL(), nil
}

func ValidateTOTP(secret, code string) bool {
	return totp.Validate(normalizeTOTPCode(code), secret)
}

func normalizeTOTPCode(code string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, code)
}

func TOTPURL(secret, accountName string) string {
	const issuer = "Anducore DMC"
	values := url.Values{}
	values.Set("secret", secret)
	values.Set("issuer", issuer)
	values.Set("period", "30")
	values.Set("algorithm", "SHA1")
	values.Set("digits", "6")
	return "otpauth://totp/" + url.PathEscape(issuer) + ":" + url.PathEscape(accountName) + "?" + values.Encode()
}
