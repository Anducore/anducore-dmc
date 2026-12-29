package agentcore

import (
	"errors"
	"os"

	"github.com/superard/anducore-dmc/agents/shared/uninstallprot"
)

// ErrDeviceRemoved é retornado pelo canal do agente quando o servidor informa
// que o device_id desta instalação não existe mais — pela remoção explícita
// no console com o agente online (aviso device_removed) ou pela falha de
// autenticação device_not_found na primeira reconexão após uma remoção feita
// com o dispositivo offline. É um estado terminal: a identidade local deve
// ser apagada e o agente não deve tentar se reconectar nem se re-registrar,
// para que dispositivos removidos não voltem como pendentes consumindo
// licenças.
var ErrDeviceRemoved = errors.New("o dispositivo foi removido no servidor")

// RemoveLocalState apaga a identidade persistida do agente — o arquivo de
// configuração com device_id e par de chaves — e o estado da proteção de
// desinstalação, deixando a instalação inerte e livre para ser desinstalada
// localmente sem senha. Chamado quando o servidor revoga a identidade do
// dispositivo (ErrDeviceRemoved). A limpeza de bootstrap específica da
// plataforma (a chave de registro do agente no Windows) fica a cargo do
// chamador, que conhece o próprio layout.
func RemoveLocalState(configPath string) error {
	uninstallprot.ClearState()
	if err := os.Remove(configPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
