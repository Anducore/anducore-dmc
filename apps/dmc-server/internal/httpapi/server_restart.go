package httpapi

import (
	"net/http"
	"time"
)

// ServerRestartHooks concentra as operações de reinício do serviço do
// servidor, injetadas pelo processo principal conforme a plataforma.
// Prepare executa as ações externas necessárias antes do desligamento (no
// Windows, por exemplo, iniciar o processo auxiliar que religa o serviço);
// Shutdown dispara o encerramento gracioso do processo, que o gerenciador de
// serviços (SCM no Windows, systemd no Linux) religa em seguida.
type ServerRestartHooks struct {
	Supported bool
	Prepare   func() error
	Shutdown  func()
}

// SetServerRestartHooks registra as ações de reinício disponíveis neste
// processo. Deve ser chamado antes do início do servidor HTTP.
func (s *Server) SetServerRestartHooks(hooks ServerRestartHooks) {
	s.restartHooksMu.Lock()
	defer s.restartHooksMu.Unlock()
	s.restartHooks = hooks
}

func (s *Server) serverRestartHooks() ServerRestartHooks {
	s.restartHooksMu.RLock()
	defer s.restartHooksMu.RUnlock()
	return s.restartHooks
}

// handleRestartServer reinicia o serviço do servidor DMC. A preparação é
// validada de forma síncrona antes de responder; o desligamento real acontece
// instantes depois da resposta, para que o cliente receba a confirmação.
func (s *Server) handleRestartServer(w http.ResponseWriter, r *http.Request) {
	hooks := s.serverRestartHooks()
	if !hooks.Supported || hooks.Prepare == nil || hooks.Shutdown == nil {
		writeError(w, http.StatusConflict, "restart_unsupported", "o reinício pela interface está disponível apenas quando o servidor executa como serviço do Windows ou sob systemd no Linux; reinicie o processo manualmente")
		return
	}
	if err := hooks.Prepare(); err != nil {
		s.logger.Error("preparar reinício do serviço do servidor", "error", err)
		writeError(w, http.StatusInternalServerError, "restart_prepare_failed", "não foi possível preparar o reinício do serviço; verifique os logs do servidor")
		return
	}
	current, _ := currentAuth(r)
	s.audit(r.Context(), nullString(current.User.ID), "server.restart_requested", "server", "local", map[string]any{}, requestIP(r))
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "restarting"})
	go func() {
		time.Sleep(1200 * time.Millisecond)
		hooks.Shutdown()
	}()
}
