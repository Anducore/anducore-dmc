package agentcore

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

type Config struct {
	ServerURL         string `json:"server_url"`
	DeviceID          string `json:"device_id,omitempty"`
	PrivateKey        string `json:"private_key,omitempty"`
	PublicKey         string `json:"public_key,omitempty"`
	EnrollmentCode    string `json:"enrollment_code,omitempty"`
	AllowInsecureHTTP bool   `json:"allow_insecure_http,omitempty"`
}

func DefaultConfigPath() string {
	if value := os.Getenv("DMC_AGENT_CONFIG"); value != "" {
		return value
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("ProgramData"), "Anducore", "DMC", "Agent", "dmc-agent.json")
	}
	return "/etc/dmc/dmc-agent.json"
}

func LoadConfig(path string) (Config, error) {
	cfg := Config{}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("decodificar configuração do agente: %w", err)
	}
	return cfg, nil
}

func SaveConfig(path string, cfg Config) error {
	if cfg.ServerURL == "" {
		return errors.New("server_url é obrigatório")
	}
	directoryMode := os.FileMode(0o755)
	if runtime.GOOS != "windows" {
		directoryMode = 0o700
	}
	if err := os.MkdirAll(filepath.Dir(path), directoryMode); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return os.Chmod(path, 0o600)
	}
	return nil
}
