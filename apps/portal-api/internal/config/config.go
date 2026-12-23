// Package config carrega a configuração do portal comercial e serviço de licenciamento.
package config

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	HTTPAddress                        string `json:"http_address"`
	DatabaseURL                        string `json:"database_url"`
	Environment                        string `json:"environment"`
	PublicURL                          string `json:"public_url"`
	LogLevel                           string `json:"log_level"`
	SecureCookies                      bool   `json:"secure_cookies"`
	Issuer                             string `json:"issuer"`
	LicenseKeyID                       string `json:"license_key_id"`
	LicenseSigningPrivateKey           string `json:"license_signing_private_key"`
	LicenseSigningPrivateFile          string `json:"license_signing_private_key_file"`
	EmailDelivery                      string `json:"email_delivery"`
	EmailFrom                          string `json:"email_from"`
	PostmarkServerToken                string `json:"postmark_server_token"`
	PostmarkServerTokenFile            string `json:"postmark_server_token_file"`
	SMTPHost                           string `json:"smtp_host"`
	SMTPPort                           int    `json:"smtp_port"`
	SMTPUsername                       string `json:"smtp_username"`
	SMTPPassword                       string `json:"smtp_password"`
	SMTPPasswordFile                   string `json:"smtp_password_file"`
	SMTPTLSMode                        string `json:"smtp_tls_mode"`
	ArtifactsDir                       string `json:"artifacts_dir"`
	BackupStatusDir                    string `json:"backup_status_dir"`
	PaddleEnvironment                  string `json:"paddle_environment"`
	PaddleAPIBaseURL                   string `json:"paddle_api_base_url"`
	PaddleClientToken                  string `json:"paddle_client_token"`
	PaddleCheckoutURL                  string `json:"paddle_checkout_url"`
	PaddleAPIKey                       string `json:"paddle_api_key"`
	PaddleAPIKeyFile                   string `json:"paddle_api_key_file"`
	PaddleWebhookSecret                string `json:"paddle_webhook_secret"`
	PaddleWebhookSecretFile            string `json:"paddle_webhook_secret_file"`
	PaddlePriceDeviceMonthly           string `json:"paddle_price_device_monthly"`
	PaddlePriceDeviceAnnual            string `json:"paddle_price_device_annual"`
	PaddlePricePack10Monthly           string `json:"paddle_price_pack10_monthly"`
	PaddlePricePack10Annual            string `json:"paddle_price_pack10_annual"`
	PaddlePricePack50Monthly           string `json:"paddle_price_pack50_monthly"`
	PaddlePricePack50Annual            string `json:"paddle_price_pack50_annual"`
	PaddlePricePack100Monthly          string `json:"paddle_price_pack100_monthly"`
	PaddlePricePack100Annual           string `json:"paddle_price_pack100_annual"`
	PaddlePriceUnlimitedMonthly        string `json:"paddle_price_unlimited_monthly"`
	PaddlePriceUnlimitedAnnual         string `json:"paddle_price_unlimited_annual"`
	InternalAdminBootstrapEmail        string `json:"internal_admin_bootstrap_email"`
	InternalAdminBootstrapDisplayName  string `json:"internal_admin_bootstrap_display_name"`
	InternalAdminBootstrapPassword     string `json:"internal_admin_bootstrap_password"`
	InternalAdminBootstrapPasswordFile string `json:"internal_admin_bootstrap_password_file"`
}

func Default() Config {
	return Config{
		HTTPAddress:       "127.0.0.1:8090",
		DatabaseURL:       "postgres://portal:portal@127.0.0.1:5432/portal?sslmode=disable",
		Environment:       "development",
		PublicURL:         "http://127.0.0.1:8090",
		LogLevel:          "info",
		SecureCookies:     false,
		Issuer:            "https://www.anducore.com",
		LicenseKeyID:      "dev-key-1",
		EmailDelivery:     "disabled",
		EmailFrom:         "Anducore DMC <no-reply@anducore.com>",
		SMTPPort:          587,
		SMTPTLSMode:       "starttls",
		ArtifactsDir:      "./artifacts",
		PaddleEnvironment: "disabled",
	}
}

func Load(path string) (Config, ed25519.PrivateKey, ed25519.PublicKey, error) {
	cfg := Default()
	if path == "" {
		path = os.Getenv("PORTAL_CONFIG")
	}
	if path == "" {
		path = "portal-api.json"
	}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&cfg); err != nil {
			return Config{}, nil, nil, fmt.Errorf("decodificar configuração %s: %w", path, err)
		}
	case errors.Is(err, fs.ErrNotExist):
	default:
		return Config{}, nil, nil, fmt.Errorf("ler configuração %s: %w", path, err)
	}

	setString(&cfg.HTTPAddress, "PORTAL_HTTP_ADDRESS")
	setString(&cfg.DatabaseURL, "PORTAL_DATABASE_URL")
	setString(&cfg.Environment, "PORTAL_ENVIRONMENT")
	setString(&cfg.PublicURL, "PORTAL_PUBLIC_URL")
	setString(&cfg.LogLevel, "PORTAL_LOG_LEVEL")
	setString(&cfg.Issuer, "PORTAL_ISSUER")
	setString(&cfg.LicenseKeyID, "PORTAL_LICENSE_KEY_ID")
	setString(&cfg.LicenseSigningPrivateKey, "PORTAL_LICENSE_SIGNING_PRIVATE_KEY")
	setString(&cfg.LicenseSigningPrivateFile, "PORTAL_LICENSE_SIGNING_PRIVATE_KEY_FILE")
	setString(&cfg.EmailDelivery, "PORTAL_EMAIL_DELIVERY")
	setString(&cfg.EmailFrom, "PORTAL_EMAIL_FROM")
	setString(&cfg.PostmarkServerToken, "PORTAL_POSTMARK_SERVER_TOKEN")
	setString(&cfg.PostmarkServerTokenFile, "PORTAL_POSTMARK_SERVER_TOKEN_FILE")
	setString(&cfg.SMTPHost, "PORTAL_SMTP_HOST")
	setInt(&cfg.SMTPPort, "PORTAL_SMTP_PORT")
	setString(&cfg.SMTPUsername, "PORTAL_SMTP_USERNAME")
	setString(&cfg.SMTPPassword, "PORTAL_SMTP_PASSWORD")
	setString(&cfg.SMTPPasswordFile, "PORTAL_SMTP_PASSWORD_FILE")
	setString(&cfg.SMTPTLSMode, "PORTAL_SMTP_TLS_MODE")
	setString(&cfg.ArtifactsDir, "PORTAL_ARTIFACTS_DIR")
	setString(&cfg.BackupStatusDir, "PORTAL_BACKUP_STATUS_DIR")
	setString(&cfg.PaddleEnvironment, "PORTAL_PADDLE_ENVIRONMENT")
	setString(&cfg.PaddleAPIBaseURL, "PORTAL_PADDLE_API_BASE_URL")
	setString(&cfg.PaddleClientToken, "PORTAL_PADDLE_CLIENT_TOKEN")
	setString(&cfg.PaddleCheckoutURL, "PORTAL_PADDLE_CHECKOUT_URL")
	setString(&cfg.PaddleAPIKey, "PORTAL_PADDLE_API_KEY")
	setString(&cfg.PaddleAPIKeyFile, "PORTAL_PADDLE_API_KEY_FILE")
	setString(&cfg.PaddleWebhookSecret, "PORTAL_PADDLE_WEBHOOK_SECRET")
	setString(&cfg.PaddleWebhookSecretFile, "PORTAL_PADDLE_WEBHOOK_SECRET_FILE")
	setString(&cfg.PaddlePriceDeviceMonthly, "PORTAL_PADDLE_PRICE_DEVICE_MONTHLY")
	setString(&cfg.PaddlePriceDeviceAnnual, "PORTAL_PADDLE_PRICE_DEVICE_ANNUAL")
	setString(&cfg.PaddlePricePack10Monthly, "PORTAL_PADDLE_PRICE_PACK10_MONTHLY")
	setString(&cfg.PaddlePricePack10Annual, "PORTAL_PADDLE_PRICE_PACK10_ANNUAL")
	setString(&cfg.PaddlePricePack50Monthly, "PORTAL_PADDLE_PRICE_PACK50_MONTHLY")
	setString(&cfg.PaddlePricePack50Annual, "PORTAL_PADDLE_PRICE_PACK50_ANNUAL")
	setString(&cfg.PaddlePricePack100Monthly, "PORTAL_PADDLE_PRICE_PACK100_MONTHLY")
	setString(&cfg.PaddlePricePack100Annual, "PORTAL_PADDLE_PRICE_PACK100_ANNUAL")
	setString(&cfg.PaddlePriceUnlimitedMonthly, "PORTAL_PADDLE_PRICE_UNLIMITED_MONTHLY")
	setString(&cfg.PaddlePriceUnlimitedAnnual, "PORTAL_PADDLE_PRICE_UNLIMITED_ANNUAL")
	setString(&cfg.InternalAdminBootstrapEmail, "PORTAL_INTERNAL_ADMIN_BOOTSTRAP_EMAIL")
	setString(&cfg.InternalAdminBootstrapDisplayName, "PORTAL_INTERNAL_ADMIN_BOOTSTRAP_DISPLAY_NAME")
	setString(&cfg.InternalAdminBootstrapPassword, "PORTAL_INTERNAL_ADMIN_BOOTSTRAP_PASSWORD")
	setString(&cfg.InternalAdminBootstrapPasswordFile, "PORTAL_INTERNAL_ADMIN_BOOTSTRAP_PASSWORD_FILE")
	if value := os.Getenv("PORTAL_SECURE_COOKIES"); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			cfg.SecureCookies = parsed
		}
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, nil, nil, err
	}
	privateKey, publicKey, err := cfg.SigningKeys()
	if err != nil {
		return Config{}, nil, nil, err
	}
	return cfg, privateKey, publicKey, nil
}

func setString(target *string, key string) {
	if value := os.Getenv(key); value != "" {
		*target = value
	}
}

func setInt(target *int, key string) {
	if value := os.Getenv(key); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			*target = parsed
		}
	}
}

func (c Config) Validate() error {
	if c.HTTPAddress == "" {
		return errors.New("http_address não pode ser vazio")
	}
	if c.DatabaseURL == "" {
		return errors.New("database_url não pode ser vazio")
	}
	if c.Environment == "" {
		return errors.New("environment não pode ser vazio")
	}
	if c.Issuer == "" {
		return errors.New("issuer não pode ser vazio")
	}
	if c.LicenseKeyID == "" {
		return errors.New("license_key_id não pode ser vazio")
	}
	if c.EmailDelivery == "" {
		return errors.New("email_delivery não pode ser vazio")
	}
	if c.EmailFrom == "" {
		return errors.New("email_from não pode ser vazio")
	}
	if c.ArtifactsDir == "" {
		return errors.New("artifacts_dir não pode ser vazio")
	}
	switch c.PaddleEnvironment {
	case "disabled", "sandbox", "production":
	default:
		return errors.New("paddle_environment deve ser disabled, sandbox ou production")
	}
	bootstrapPasswordConfigured := c.InternalAdminBootstrapPassword != "" || c.InternalAdminBootstrapPasswordFile != ""
	if c.InternalAdminBootstrapEmail == "" && bootstrapPasswordConfigured {
		return errors.New("internal_admin_bootstrap_email é obrigatório quando uma senha bootstrap interna é configurada")
	}
	if c.InternalAdminBootstrapEmail != "" && !bootstrapPasswordConfigured {
		return errors.New("internal_admin_bootstrap_password ou internal_admin_bootstrap_password_file é obrigatório quando o e-mail bootstrap interno é configurado")
	}
	if c.InternalAdminBootstrapEmail != "" && !strings.Contains(c.InternalAdminBootstrapEmail, "@") {
		return errors.New("internal_admin_bootstrap_email inválido")
	}
	return nil
}

func (c Config) SigningKeys() (ed25519.PrivateKey, ed25519.PublicKey, error) {
	encoded := c.LicenseSigningPrivateKey
	if encoded == "" && c.LicenseSigningPrivateFile != "" {
		data, err := os.ReadFile(c.LicenseSigningPrivateFile)
		if err != nil {
			return nil, nil, fmt.Errorf("ler chave privada de licenciamento: %w", err)
		}
		encoded = string(bytes.TrimSpace(data))
	}
	if encoded != "" {
		key, err := base64.RawURLEncoding.DecodeString(encoded)
		if err != nil || len(key) != ed25519.PrivateKeySize {
			key, err = base64.RawStdEncoding.DecodeString(encoded)
		}
		if err != nil || len(key) != ed25519.PrivateKeySize {
			return nil, nil, errors.New("license_signing_private_key deve ser Ed25519 privada em base64")
		}
		privateKey := ed25519.PrivateKey(key)
		return privateKey, privateKey.Public().(ed25519.PublicKey), nil
	}
	if c.Environment != "development" && c.Environment != "test" {
		return nil, nil, errors.New("chave privada de licenciamento obrigatória fora de desenvolvimento/teste")
	}
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("gerar chave temporária de licenciamento: %w", err)
	}
	return privateKey, publicKey, nil
}

func (c Config) PaddleCheckoutPageURL() string {
	if c.PaddleCheckoutURL != "" {
		return c.PaddleCheckoutURL
	}
	return strings.TrimRight(c.PublicURL, "/") + "/checkout"
}

func (c Config) PaddleBaseURL() string {
	if c.PaddleAPIBaseURL != "" {
		return c.PaddleAPIBaseURL
	}
	if c.PaddleEnvironment == "production" {
		return "https://api.paddle.com"
	}
	return "https://sandbox-api.paddle.com"
}

func (c Config) PaddlePriceIDs() map[string]string {
	return map[string]string{
		"device.monthly":    c.PaddlePriceDeviceMonthly,
		"device.annual":     c.PaddlePriceDeviceAnnual,
		"pack10.monthly":    c.PaddlePricePack10Monthly,
		"pack10.annual":     c.PaddlePricePack10Annual,
		"pack50.monthly":    c.PaddlePricePack50Monthly,
		"pack50.annual":     c.PaddlePricePack50Annual,
		"pack100.monthly":   c.PaddlePricePack100Monthly,
		"pack100.annual":    c.PaddlePricePack100Annual,
		"unlimited.monthly": c.PaddlePriceUnlimitedMonthly,
		"unlimited.annual":  c.PaddlePriceUnlimitedAnnual,
	}
}

func (c Config) PaddleEnabled() bool {
	return c.PaddleEnvironment == "sandbox" || c.PaddleEnvironment == "production"
}

func readSecretInlineOrFile(inline, file string) (string, error) {
	if inline != "" {
		return inline, nil
	}
	if file == "" {
		return "", nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	return string(bytes.TrimSpace(data)), nil
}

func (c Config) PaddleAPIKeyValue() (string, error) {
	return readSecretInlineOrFile(c.PaddleAPIKey, c.PaddleAPIKeyFile)
}

func (c Config) PaddleWebhookSecretValue() (string, error) {
	return readSecretInlineOrFile(c.PaddleWebhookSecret, c.PaddleWebhookSecretFile)
}

func (c Config) InternalAdminBootstrapPasswordValue() (string, error) {
	return readSecretInlineOrFile(c.InternalAdminBootstrapPassword, c.InternalAdminBootstrapPasswordFile)
}
