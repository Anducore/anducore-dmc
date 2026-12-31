// Package uninstallprot implementa a proteção contra desinstalação do agente
// por senha. O servidor calcula o conjunto efetivo de verificadores bcrypt
// (senha global, senhas dos grupos dos quais o dispositivo é membro e senha
// individual) e o propaga pelo canal autenticado; o agente persiste a última
// configuração recebida e continua aplicando-a mesmo offline, conforme
// decisão de produto. A desinstalação remota iniciada pelo servidor dispensa
// senha porque a autorização efetiva já é a do administrador no servidor.
//
// Limitação documentada: um administrador local determinado pode remover o
// software fora do fluxo normal (modo de segurança, edição de scripts,
// exclusão manual de arquivos). A proteção barre a desinstalação casual e
// o fluxo padrão dos gerenciadores de pacotes, não um adversário com controle
// total e persistente da máquina.
package uninstallprot

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/crypto/bcrypt"
)

// State é a configuração de proteção persistida localmente pelo agente.
type State struct {
	Enabled   bool     `json:"enabled"`
	Verifiers []string `json:"verifiers,omitempty"`
	Revision  uint64   `json:"revision"`
	UpdatedAt int64    `json:"updated_at"`
}

// StatePath espelha a lógica de localização da configuração do agente: o
// estado fica no mesmo diretório protegido do dmc-agent.json.
func StatePath() string {
	configPath := os.Getenv("DMC_AGENT_CONFIG")
	if configPath != "" {
		return filepath.Join(filepath.Dir(configPath), "uninstall-protection.json")
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("ProgramData"), "Anducore", "DMC", "Agent", "uninstall-protection.json")
	}
	return "/etc/dmc/uninstall-protection.json"
}

func LoadState(path string) (State, error) {
	state := State{}
	data, err := os.ReadFile(path)
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return state, err
	}
	return state, nil
}

func SaveState(path string, state State) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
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

// ApplyConfig persiste a configuração efetiva recebida do servidor. Uma
// revisão mais antiga que a persistida é ignorada para não regredir o estado
// em reenvios fora de ordem.
func ApplyConfig(config *agentv1.UninstallProtectionConfig) error {
	if config == nil {
		return errors.New("configuração de proteção ausente")
	}
	path := StatePath()
	existing, err := LoadState(path)
	if err == nil && existing.Revision > 0 && config.Revision > 0 && existing.Revision >= config.Revision {
		return nil
	}
	state := State{
		Enabled:   config.Enabled,
		Verifiers: append([]string{}, config.PasswordVerifiers...),
		Revision:  config.Revision,
		UpdatedAt: time.Now().UnixMilli(),
	}
	return SaveState(path, state)
}

// ClearState remove o estado de proteção. Usado exclusivamente pelo fluxo de
// desinstalação remota autorizada pelo servidor antes de disparar o
// desinstalador da plataforma.
func ClearState() {
	_ = os.Remove(StatePath())
}

// VerifyPassword confere a senha informada contra qualquer verificador do
// estado. bcrypt torna a verificação propositalmente cara, dificultando
// tentativas offline mesmo se o arquivo de estado for lido localmente.
func VerifyPassword(state State, password string) bool {
	if password == "" {
		return false
	}
	for _, verifier := range state.Verifiers {
		if bcrypt.CompareHashAndPassword([]byte(verifier), []byte(password)) == nil {
			return true
		}
	}
	return false
}

// ProtectionActive informa se a desinstalação local deve exigir senha.
// Ausência de estado significa agente nunca protegido — e a desinstalação
// precisa ser permitida para não prender instalações que jamais receberam
// configuração (por exemplo, enrolamento nunca concluído).
func ProtectionActive() bool {
	state, err := LoadState(StatePath())
	return err == nil && state.Enabled && len(state.Verifiers) > 0
}

// CheckPassword carrega o estado e informa se a senha autoriza a
// desinstalação. Retorna (false, nil) quando a proteção está ativa e a senha
// é inválida.
func CheckPassword(password string) bool {
	state, err := LoadState(StatePath())
	if err != nil || !state.Enabled || len(state.Verifiers) == 0 {
		return true
	}
	return VerifyPassword(state, password)
}
