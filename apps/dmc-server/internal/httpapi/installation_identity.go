package httpapi

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
)

// Identidade pública da instalação (companion app desktop, roadmap R2).
// O servidor self-hosted não tem TLS próprio — a identidade Ed25519 da
// instalação (mesma usada na ativação de licença) faz o papel do certificado:
// o companion faz pin do fingerprint na primeira conexão (TOFU) e verifica a
// posse da chave privada por assinatura de nonce em cada conexão.

// handleInstallationIdentity expõe a chave pública e o fingerprint SHA-256
// da instalação — dado público, sem autenticação, mesmo desenho de um
// certificado TLS. O proof com nonce prova a posse da chave privada.
func (s *Server) handleInstallationIdentity(w http.ResponseWriter, r *http.Request) {
	identity, err := s.ensureInstallationIdentity(r.Context())
	if err != nil {
		s.logger.Error("identidade da instalação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	response := map[string]any{
		"public_key":     identity.PublicKey,
		"fingerprint":    identity.Fingerprint,
		"server_version": s.version,
	}

	// Prova de posse: quando o cliente envia ?nonce=, a resposta carrega a
	// assinatura Ed25519 de "dmc-installation-proof|<fingerprint>|<nonce>" —
	// um fingerprint estático copiado não reproduz isso sem a chave privada.
	if nonce := strings.TrimSpace(r.URL.Query().Get("nonce")); nonce != "" && len(nonce) <= 128 {
		if privateKey, err := s.decodeInstallationPrivateKey(identity); err == nil {
			message := "dmc-installation-proof|" + identity.Fingerprint + "|" + nonce
			response["proof"] = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, []byte(message)))
			response["nonce"] = nonce
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}
