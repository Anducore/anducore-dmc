package auth

import (
	"fmt"
	"net/url"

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
	return totp.Validate(code, secret)
}

func TOTPURL(secret, accountName string) string {
	const issuer = "Anducore DMC"
	values := url.Values{}
	values.Set("secret", secret)
	values.Set("issuer", issuer)
	return "otpauth://totp/" + url.PathEscape(issuer) + ":" + url.PathEscape(accountName) + "?" + values.Encode()
}
