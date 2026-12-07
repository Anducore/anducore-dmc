package auth

import (
	"fmt"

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
