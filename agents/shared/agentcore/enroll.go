package agentcore

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type SystemInfo struct {
	Hostname  string
	OSType    string
	OSVersion string
	OSArch    string
}

func ValidateServerURL(raw string, allowInsecure bool) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("server_url inválida")
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && allowInsecure) {
		return "", fmt.Errorf("server_url deve usar HTTPS; HTTP exige allow_insecure_http=true")
	}
	parsed.Path = strings.TrimSuffix(parsed.Path, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return strings.TrimSuffix(parsed.String(), "/"), nil
}

func EnsureKeyPair(cfg *Config) error {
	if cfg.PrivateKey != "" && cfg.PublicKey != "" {
		return nil
	}
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("gerar chave do agente: %w", err)
	}
	cfg.PublicKey = base64.RawURLEncoding.EncodeToString(publicKey)
	cfg.PrivateKey = base64.RawURLEncoding.EncodeToString(privateKey)
	return nil
}

type EnrollmentResult struct {
	DeviceID string `json:"device_id"`
	Status   string `json:"status"`
	GroupKey string `json:"group_key"`
}

func Enroll(ctx context.Context, configPath string, cfg Config, info SystemInfo, agentVersion string) (Config, EnrollmentResult, error) {
	var result EnrollmentResult
	serverURL, err := ValidateServerURL(cfg.ServerURL, cfg.AllowInsecureHTTP)
	if err != nil {
		return cfg, result, err
	}
	cfg.ServerURL = serverURL
	if cfg.EnrollmentCode == "" {
		return cfg, result, fmt.Errorf("enrollment_code é obrigatório para o autorregistro")
	}
	if err := EnsureKeyPair(&cfg); err != nil {
		return cfg, result, err
	}

	payload, err := json.Marshal(map[string]string{
		"code":          cfg.EnrollmentCode,
		"hostname":      info.Hostname,
		"os_type":       info.OSType,
		"os_version":    info.OSVersion,
		"os_arch":       info.OSArch,
		"agent_version": agentVersion,
		"public_key":    cfg.PublicKey,
	})
	if err != nil {
		return cfg, result, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, serverURL+"/api/v1/agents/enroll", bytes.NewReader(payload))
	if err != nil {
		return cfg, result, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-DMC-Requested-With", "XMLHttpRequest")
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return cfg, result, fmt.Errorf("solicitar enrollment: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		var apiError struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.NewDecoder(response.Body).Decode(&apiError)
		if apiError.Error.Message != "" {
			return cfg, result, fmt.Errorf("enrollment recusado: %s", apiError.Error.Message)
		}
		return cfg, result, fmt.Errorf("enrollment recusado com status HTTP %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return cfg, result, fmt.Errorf("decodificar resposta de enrollment: %w", err)
	}
	cfg.DeviceID = result.DeviceID
	cfg.EnrollmentCode = ""
	if err := SaveConfig(configPath, cfg); err != nil {
		return cfg, result, fmt.Errorf("salvar configuração do agente: %w", err)
	}
	return cfg, result, nil
}
