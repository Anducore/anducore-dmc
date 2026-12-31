// Package config carrega a configuração inicial do servidor DMC.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config reúne as opções operacionais do servidor.
type Config struct {
	HTTPAddress      string `json:"http_address"`
	DatabasePath     string `json:"database_path"`
	Environment      string `json:"environment"`
	PublicURL        string `json:"public_url"`
	LogLevel         string `json:"log_level"`
	SecureCookies    bool   `json:"secure_cookies"`
	WebRoot          string `json:"web_root"`
	UpdateRoot       string `json:"update_root"`
	LicensePortalURL string `json:"license_portal_url"`
	LicensePublicKey string `json:"license_public_key"`
	// LicensingEnabled ativa o licenciamento comercial (ativação online,
	// contagem de dispositivos e renovação periódica). Desligado por padrão:
	// o servidor opera sem exigir licença.
	LicensingEnabled bool `json:"licensing_enabled"`
	// UpdateManifestURL aponta para o manifesto estático de atualizações do
	// servidor. Quando definido, a verificação de atualização não exige
	// credencial de instalação nem portal de licenciamento. Vazio usa o
	// fluxo legado do portal comercial.
	UpdateManifestURL string `json:"update_manifest_url"`
	UpdatePublicKey   string `json:"update_public_key"`
	EmailDelivery     string `json:"email_delivery"`
	EmailFrom         string `json:"email_from"`
	SMTPHost          string `json:"smtp_host"`
	SMTPPort          int    `json:"smtp_port"`
	SMTPUsername      string `json:"smtp_username"`
	SMTPPassword      string `json:"smtp_password"`
	SMTPPasswordFile  string `json:"smtp_password_file"`
	SMTPTLSMode       string `json:"smtp_tls_mode"`
	// WebRTCUDPPort é o porto UDP multiplexado das sessões WebRTC do console
	// (perna servidor↔navegador, ADR 0004). Zero desabilita o gateway WebRTC
	// e o streaming cai para o pipeline de tiles JPEG.
	WebRTCUDPPort int `json:"webrtc_udp_port"`
}

// Default retorna uma configuração segura para desenvolvimento local.
func Default() Config {
	return Config{
		HTTPAddress:       "127.0.0.1:8080",
		DatabasePath:      "data/dmc-server.db",
		Environment:       "development",
		PublicURL:         "http://127.0.0.1:8080",
		LogLevel:          "info",
		SecureCookies:     false,
		WebRoot:           "apps/admin-web/dist",
		UpdateRoot:        "",
		LicensePortalURL:  "https://portal.anducore.com",
		LicensePublicKey:  "",
		LicensingEnabled:  false,
		UpdateManifestURL: "https://anducore.github.io/anducore-dmc/updates/server-updates.json",
		UpdatePublicKey:   "",
		EmailDelivery:     "disabled",
		EmailFrom:         "no-reply@localhost",
		SMTPPort:          587,
		SMTPTLSMode:       "starttls",
		WebRTCUDPPort:     49999,
	}
}

// Load carrega configuração JSON opcional e aplica overrides de ambiente.
func Load(path string) (Config, error) {
	cfg := Default()

	if path == "" {
		path = os.Getenv("DMC_CONFIG")
	}
	if path == "" {
		path = "dmc-server.json"
	}

	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&cfg); err != nil {
			return Config{}, fmt.Errorf("decodificar configuração %s: %w", path, err)
		}
	case errors.Is(err, fs.ErrNotExist):
		// Arquivo opcional: ambiente e flags podem ser suficientes em desenvolvimento.
	default:
		return Config{}, fmt.Errorf("ler configuração %s: %w", path, err)
	}

	applyEnv(&cfg)
	migrateLegacyHosts(&cfg)
	return cfg, cfg.Validate()
}

// migrateLegacyHosts normaliza hosts desativados persistidos por instaladores
// antigos. O perfil GitHub foi renomeado de Superard para Anducore e
// superard.github.io passou a responder HTTP 404; arquivos de configuração
// existentes não são regravados em upgrades, então a URL antiga precisa ser
// corrigida aqui para continuar alcançando o manifesto.
func migrateLegacyHosts(cfg *Config) {
	const legacyPagesBase = "https://superard.github.io/"
	if strings.HasPrefix(cfg.UpdateManifestURL, legacyPagesBase) {
		cfg.UpdateManifestURL = "https://anducore.github.io/" + strings.TrimPrefix(cfg.UpdateManifestURL, legacyPagesBase)
	}
}

func applyEnv(cfg *Config) {
	setString(&cfg.HTTPAddress, "DMC_HTTP_ADDRESS")
	setString(&cfg.DatabasePath, "DMC_DATABASE_PATH")
	setString(&cfg.Environment, "DMC_ENVIRONMENT")
	setString(&cfg.PublicURL, "DMC_PUBLIC_URL")
	setString(&cfg.LogLevel, "DMC_LOG_LEVEL")
	setString(&cfg.WebRoot, "DMC_WEB_ROOT")
	setString(&cfg.UpdateRoot, "DMC_UPDATE_ROOT")
	setString(&cfg.LicensePortalURL, "DMC_LICENSE_PORTAL_URL")
	setString(&cfg.LicensePublicKey, "DMC_LICENSE_PUBLIC_KEY")
	setString(&cfg.UpdateManifestURL, "DMC_UPDATE_MANIFEST_URL")
	setString(&cfg.UpdatePublicKey, "DMC_UPDATE_PUBLIC_KEY")
	if value := os.Getenv("DMC_LICENSING_ENABLED"); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			cfg.LicensingEnabled = parsed
		}
	}
	setString(&cfg.EmailDelivery, "DMC_EMAIL_DELIVERY")
	setString(&cfg.EmailFrom, "DMC_EMAIL_FROM")
	setString(&cfg.SMTPHost, "DMC_SMTP_HOST")
	setString(&cfg.SMTPUsername, "DMC_SMTP_USERNAME")
	setString(&cfg.SMTPPassword, "DMC_SMTP_PASSWORD")
	setString(&cfg.SMTPPasswordFile, "DMC_SMTP_PASSWORD_FILE")
	setString(&cfg.SMTPTLSMode, "DMC_SMTP_TLS_MODE")
	if value := os.Getenv("DMC_SMTP_PORT"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			cfg.SMTPPort = parsed
		}
	}
	if value := os.Getenv("DMC_SECURE_COOKIES"); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			cfg.SecureCookies = parsed
		}
	}
}

func setString(target *string, key string) {
	if value := os.Getenv(key); value != "" {
		*target = value
	}
}

// Validate rejeita configurações claramente inválidas antes da inicialização.
func (c Config) Validate() error {
	if c.HTTPAddress == "" {
		return errors.New("http_address não pode ser vazio")
	}
	if c.DatabasePath == "" {
		return errors.New("database_path não pode ser vazio")
	}
	if c.Environment == "" {
		return errors.New("environment não pode ser vazio")
	}
	return nil
}

// EffectiveUpdateRoot usa configuração explícita quando presente. Sem ela, assume o
// diretório updates ao lado do executável, o que preserva upgrades instalados por MSI
// mesmo quando uma configuração antiga não possui o campo update_root.
func (c Config) EffectiveUpdateRoot() string {
	if c.UpdateRoot != "" {
		return c.UpdateRoot
	}
	executable, err := os.Executable()
	if err == nil {
		return filepath.Join(filepath.Dir(executable), "updates")
	}
	return "updates"
}
