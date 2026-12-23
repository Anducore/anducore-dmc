package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Execução manual de backup completo do portal pelo painel interno.
// O portal-api não executa o dump: grava um arquivo-gatilho no diretório de
// status compartilhado com o serviço portal-backup, cujo agendador consome o
// gatilho e roda backup.sh com BACKUP_FORCE_DAILY=1 (dump completo cifrado +
// cópia externa). O próprio backup.sh serializa execuções via flock.
// Diretório vazio/não configurado ⇒ recurso indisponível (503).

const (
	backupStatusFile  = "last-backup.json"
	backupTriggerFile = "manual-trigger.json"
)

type backupStatusFileContent struct {
	Timestamp   string `json:"timestamp"`
	Result      string `json:"result"`
	File        string `json:"file"`
	Bytes       int64  `json:"bytes"`
	DailyCopy   int    `json:"daily_copy"`
	Trigger     string `json:"trigger"`
	RequestedBy string `json:"requested_by"`
	Error       string `json:"error"`
}

func (s *Server) backupConfigured() bool {
	return s.cfg.BackupStatusDir != ""
}

func (s *Server) backupStatusPath(name string) string {
	return filepath.Join(s.cfg.BackupStatusDir, name)
}

func (s *Server) handleAdminBackupStatus(w http.ResponseWriter, r *http.Request) {
	if !s.backupConfigured() {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false, "last_backup": nil, "manual_pending": false})
		return
	}
	response := map[string]any{"configured": true, "last_backup": nil, "manual_pending": false}
	if data, err := os.ReadFile(s.backupStatusPath(backupStatusFile)); err == nil {
		var status backupStatusFileContent
		if json.Unmarshal(data, &status) == nil {
			response["last_backup"] = status
		}
	}
	if _, err := os.Stat(s.backupStatusPath(backupTriggerFile)); err == nil {
		response["manual_pending"] = true
	}
	writeJSON(w, http.StatusOK, response)
}

type adminBackupRunRequest struct {
	Reason   string `json:"reason"`
	TOTPCode string `json:"totp_code"`
}

func (s *Server) handleAdminBackupRun(w http.ResponseWriter, r *http.Request) {
	current, ok := currentInternalAuth(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required", "autenticação obrigatória")
		return
	}
	if !s.backupConfigured() {
		writeError(w, http.StatusServiceUnavailable, "backup_not_configured", "execução manual de backup não está configurada neste ambiente")
		return
	}
	var request adminBackupRunRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Reason = strings.TrimSpace(request.Reason)
	if !s.adminValidateStepUp(w, r, current, "admin.backup.manual_run", "portal_backup", "portal", request.Reason, request.TOTPCode) {
		return
	}
	triggerPath := s.backupStatusPath(backupTriggerFile)
	trigger := map[string]any{
		"requested_at": time.Now().UTC().Format(time.RFC3339),
		"requested_by": current.User.Email,
		"kind":         "manual_full",
		"reason":       request.Reason,
	}
	payload, _ := json.Marshal(trigger)
	// O_CREATE|O_EXCL é atômico: gatilho já existente falha — evita pedidos duplicados.
	file, err := os.OpenFile(triggerPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			writeError(w, http.StatusConflict, "backup_already_pending", "já existe uma execução manual de backup pendente")
			return
		}
		s.logger.Error("gravar gatilho de backup manual", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	_, writeErr := file.Write(payload)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(triggerPath)
		s.logger.Error("escrever gatilho de backup manual", "write_error", writeErr, "close_error", closeErr)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.auditInternal(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "admin.backup.manual_requested", "portal_backup", "portal", map[string]any{"reason": request.Reason}, requestIP(r))
	s.logger.Info("backup manual do portal solicitado", "requested_by", current.User.Email)
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "queued", "message": fmt.Sprintf("backup manual solicitado por %s; a execução ocorre em instantes", current.User.Email)})
}
