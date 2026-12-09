package licensing

import (
	"crypto/sha256"
	"encoding/hex"
)

// InstallationActivationMessage retorna a mensagem canônica assinada pela
// instalação para provar posse da chave privada durante a ativação inicial.
func InstallationActivationMessage(fingerprint, activationCode string) []byte {
	codeHash := sha256.Sum256([]byte(activationCode))
	return []byte("DMC-INSTALLATION-ACTIVATION\n" + fingerprint + "\n" + hex.EncodeToString(codeHash[:]))
}
