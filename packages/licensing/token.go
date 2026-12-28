// Package licensing implementa o formato compartilhado dos tokens de licença do DMC.
package licensing

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// Algorithm é o algoritmo JOSE exigido para licenças DMC.
	Algorithm = "EdDSA"
	// TokenType identifica o token compacto como JWT/JWS.
	TokenType = "JWT"
	// Audience é o público esperado dos tokens consumidos pelos servidores DMC.
	Audience = "dmc-server"
	// MaxTokenSize evita decodificação ilimitada de entradas externas.
	MaxTokenSize = 16 * 1024
	// ClockSkewTolerance tolera pequenas diferenças de relógio entre portal e servidor.
	ClockSkewTolerance = 2 * time.Minute
)

var (
	ErrInvalidToken     = errors.New("token de licença inválido")
	ErrInvalidSignature = errors.New("assinatura do token de licença inválida")
	ErrExpired          = errors.New("token de licença expirado")
	ErrNotYetValid      = errors.New("token de licença ainda não é válido")
	ErrInvalidClaims    = errors.New("claims do token de licença inválidas")
)

// Claims representa a licença assinada emitida pelo portal comercial. Os campos
// comerciais são propositalmente mínimos: dados operacionais de dispositivos não
// fazem parte do token.
type Claims struct {
	Issuer         string `json:"iss"`
	Subject        string `json:"sub"`
	Audience       string `json:"aud"`
	IssuedAt       int64  `json:"iat"`
	NotBefore      int64  `json:"nbf"`
	ExpiresAt      int64  `json:"exp"`
	TokenID        string `json:"jti"`
	LicenseID      string `json:"license_id"`
	AccountID      string `json:"account_id"`
	InstallationID string `json:"installation_id"`
	Plan           string `json:"plan"`
	DeviceLimit    int64  `json:"device_limit"`
	LicenseVersion int64  `json:"license_version"`
	// FreeDeviceLimit e PaidDeviceLimit detalham a composição de DeviceLimit
	// para exibição operacional. São opcionais: servidores e tokens antigos os
	// ignoram sem impacto na imposição do limite total.
	FreeDeviceLimit int64 `json:"free_device_limit,omitempty"`
	PaidDeviceLimit int64 `json:"paid_device_limit,omitempty"`
	// SubscriptionEndsAt é a expiração comercial da assinatura (fim do período
	// pago ou da concessão vigente), em segundos Unix. Opcional: licenças sem
	// capacidade comercial, como a gratuita, não têm término comercial e o
	// campo fica ausente — distinto de ExpiresAt, que é a validade técnica do
	// token para renovação.
	SubscriptionEndsAt int64 `json:"subscription_ends_at,omitempty"`
}

type header struct {
	Type      string `json:"typ"`
	Algorithm string `json:"alg"`
	KeyID     string `json:"kid"`
}

// ValidateStructure valida somente campos obrigatórios e consistentes, sem
// considerar o relógio atual. Isso permite verificar tokens expirados para
// diagnóstico e continuidade dentro da tolerância operacional.
func (c Claims) ValidateStructure() error {
	if c.Issuer == "" || c.Subject == "" || c.Audience == "" || c.TokenID == "" ||
		c.LicenseID == "" || c.AccountID == "" || c.InstallationID == "" || c.Plan == "" {
		return fmt.Errorf("%w: campos obrigatórios ausentes", ErrInvalidClaims)
	}
	if c.Subject != c.InstallationID {
		return fmt.Errorf("%w: subject deve identificar a instalação", ErrInvalidClaims)
	}
	if c.IssuedAt <= 0 || c.NotBefore <= 0 || c.ExpiresAt <= 0 {
		return fmt.Errorf("%w: timestamps devem ser positivos", ErrInvalidClaims)
	}
	if c.NotBefore < c.IssuedAt {
		return fmt.Errorf("%w: nbf anterior a iat", ErrInvalidClaims)
	}
	if c.ExpiresAt <= c.NotBefore {
		return fmt.Errorf("%w: exp deve ser posterior a nbf", ErrInvalidClaims)
	}
	if c.DeviceLimit < 0 {
		return fmt.Errorf("%w: device_limit negativo", ErrInvalidClaims)
	}
	if c.FreeDeviceLimit < 0 || c.PaidDeviceLimit < 0 {
		return fmt.Errorf("%w: composição de device_limit negativa", ErrInvalidClaims)
	}
	if c.SubscriptionEndsAt < 0 {
		return fmt.Errorf("%w: subscription_ends_at negativo", ErrInvalidClaims)
	}
	if c.LicenseVersion <= 0 {
		return fmt.Errorf("%w: license_version deve ser positivo", ErrInvalidClaims)
	}
	return nil
}

// ValidateTime aplica validade temporal usando segundos Unix, conforme JWT.
func (c Claims) ValidateTime(now time.Time) error {
	return c.ValidateTimeWithLeeway(now, 0)
}

// ValidateTimeWithLeeway aplica validade temporal com tolerância explícita para
// diferenças pequenas de relógio entre emissor e verificador.
func (c Claims) ValidateTimeWithLeeway(now time.Time, leeway time.Duration) error {
	unixNow := now.Unix()
	leewaySeconds := int64(leeway / time.Second)
	if unixNow+leewaySeconds < c.NotBefore {
		return fmt.Errorf("%w em %d", ErrNotYetValid, c.NotBefore)
	}
	if unixNow-leewaySeconds >= c.ExpiresAt {
		return fmt.Errorf("%w em %d", ErrExpired, c.ExpiresAt)
	}
	return nil
}

// Sign emite um JWS/JWT compacto EdDSA com Ed25519.
func Sign(claims Claims, privateKey ed25519.PrivateKey, keyID string) (string, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return "", fmt.Errorf("%w: chave privada Ed25519 inválida", ErrInvalidToken)
	}
	if strings.TrimSpace(keyID) == "" {
		return "", fmt.Errorf("%w: kid obrigatório", ErrInvalidToken)
	}
	if err := claims.ValidateStructure(); err != nil {
		return "", err
	}

	headerJSON, err := json.Marshal(header{Type: TokenType, Algorithm: Algorithm, KeyID: keyID})
	if err != nil {
		return "", fmt.Errorf("serializar cabeçalho: %w", err)
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("serializar claims: %w", err)
	}

	unsigned := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	signature := ed25519.Sign(privateKey, []byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// Verify valida formato, assinatura, estrutura, audience e validade temporal.
func Verify(token string, publicKey ed25519.PublicKey, now time.Time, audience string) (Claims, error) {
	return verify(token, func(string) (ed25519.PublicKey, bool) {
		return publicKey, len(publicKey) == ed25519.PublicKeySize
	}, audience, true, now)
}

// VerifyWithKeyResolver valida um token permitindo rotação de chaves por kid.
// O resolver só é chamado depois que o cabeçalho é decodificado e validado.
func VerifyWithKeyResolver(token string, resolveKey func(keyID string) (ed25519.PublicKey, bool), now time.Time, audience string) (Claims, error) {
	return verify(token, resolveKey, audience, true, now)
}

// ParseVerifiedStructure valida assinatura e estrutura sem rejeitar expiração.
// É usado para restaurar o último estado válido durante a tolerância offline.
func ParseVerifiedStructure(token string, publicKey ed25519.PublicKey, audience string) (Claims, error) {
	return verify(token, func(string) (ed25519.PublicKey, bool) {
		return publicKey, len(publicKey) == ed25519.PublicKeySize
	}, audience, false, time.Time{})
}

func verify(token string, resolveKey func(keyID string) (ed25519.PublicKey, bool), audience string, checkTime bool, now time.Time) (Claims, error) {
	if len(token) == 0 || len(token) > MaxTokenSize {
		return Claims{}, fmt.Errorf("%w: tamanho inválido", ErrInvalidToken)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, fmt.Errorf("%w: formato compacto deve ter três partes", ErrInvalidToken)
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, fmt.Errorf("%w: cabeçalho não é base64url", ErrInvalidToken)
	}
	var tokenHeader header
	if err := json.Unmarshal(headerBytes, &tokenHeader); err != nil {
		return Claims{}, fmt.Errorf("%w: cabeçalho JSON inválido", ErrInvalidToken)
	}
	if tokenHeader.Type != TokenType || tokenHeader.Algorithm != Algorithm || tokenHeader.KeyID == "" {
		return Claims{}, fmt.Errorf("%w: cabeçalho JOSE inesperado", ErrInvalidToken)
	}

	publicKey, ok := resolveKey(tokenHeader.KeyID)
	if !ok || len(publicKey) != ed25519.PublicKeySize {
		return Claims{}, fmt.Errorf("%w: chave pública desconhecida para kid", ErrInvalidToken)
	}

	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(signature) != ed25519.SignatureSize {
		return Claims{}, fmt.Errorf("%w: assinatura inválida", ErrInvalidSignature)
	}
	if !ed25519.Verify(publicKey, []byte(parts[0]+"."+parts[1]), signature) {
		return Claims{}, ErrInvalidSignature
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, fmt.Errorf("%w: payload não é base64url", ErrInvalidToken)
	}
	var claims Claims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return Claims{}, fmt.Errorf("%w: payload JSON inválido", ErrInvalidToken)
	}
	if err := claims.ValidateStructure(); err != nil {
		return Claims{}, err
	}
	if audience == "" {
		audience = Audience
	}
	if claims.Audience != audience {
		return Claims{}, fmt.Errorf("%w: audience inesperada", ErrInvalidClaims)
	}
	if checkTime {
		if err := claims.ValidateTimeWithLeeway(now, ClockSkewTolerance); err != nil {
			return Claims{}, err
		}
	}
	return claims, nil
}

// IsNewerLicense indica se candidate pode substituir current sem rollback de
// versão para a mesma licença e instalação.
func IsNewerLicense(candidate, current Claims) bool {
	return candidate.LicenseID == current.LicenseID &&
		candidate.InstallationID == current.InstallationID &&
		candidate.LicenseVersion > current.LicenseVersion
}
