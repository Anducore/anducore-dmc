package httpapi

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	dmbackup "github.com/superard/anducore-dmc/apps/dmc-server/internal/backup"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/database"
)

const (
	maxBackupUploadBytes      int64 = 1024 * 1024 * 1024
	backupRestoreConfirmation       = "RESTAURAR"
)

type exportBackupRequest struct {
	Passphrase string `json:"passphrase"`
}

func (s *Server) handleExportBackup(w http.ResponseWriter, r *http.Request) {
	var request exportBackupRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if dmbackup.ValidatePassphrase(request.Passphrase) != nil {
		writeError(w, http.StatusBadRequest, "invalid_backup_passphrase", "a senha do backup deve ter entre 12 e 128 caracteres")
		return
	}
	current, _ := currentAuth(r)

	file, err := os.CreateTemp("", "anducore-dmc-backup-*.dmcbackup")
	if err != nil {
		s.logger.Error("criar arquivo temporário de backup", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)
	defer file.Close()

	manifest, err := dmbackup.Create(r.Context(), s.db, request.Passphrase, s.version, s.cfg, file)
	if err != nil {
		s.logger.Error("criar backup criptografado", "error", err)
		s.audit(r.Context(), nullString(current.User.ID), "backup.export_failed", "backup", "", map[string]any{"stage": "create"}, requestIP(r))
		writeError(w, http.StatusInternalServerError, "backup_create_failed", "não foi possível criar o backup criptografado")
		return
	}
	if err := file.Sync(); err != nil {
		s.logger.Error("sincronizar backup temporário", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	info, err := file.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	encryptedSHA256 := hex.EncodeToString(hash.Sum(nil))
	filename := fmt.Sprintf("anducore-dmc-backup-%s.dmcbackup", time.Now().UTC().Format("20060102T150405Z"))

	s.audit(r.Context(), nullString(current.User.ID), "backup.exported", "backup", manifest.CreatedAt.UTC().Format(time.RFC3339), map[string]any{
		"size_bytes":          info.Size(),
		"sha256":              encryptedSHA256,
		"server_version":      manifest.ServerVersion,
		"database_sha256":     manifest.Database.SHA256,
		"database_size_bytes": manifest.Database.SizeBytes,
	}, requestIP(r))

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", info.Size()))
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, file); err != nil {
		s.logger.Warn("falha durante download do backup", "error", err)
	}
}

func (s *Server) handleVerifyBackup(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupUploadBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_backup_upload", "envie um arquivo multipart válido no campo backup")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	passphrase := r.FormValue("passphrase")
	if dmbackup.ValidatePassphrase(passphrase) != nil {
		writeError(w, http.StatusBadRequest, "invalid_backup_passphrase", "a senha do backup deve ter entre 12 e 128 caracteres")
		return
	}
	file, header, err := r.FormFile("backup")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_backup_upload", "arquivo de backup ausente no campo backup")
		return
	}
	defer file.Close()

	verification, err := dmbackup.Verify(passphrase, file)
	if err != nil {
		s.logger.Warn("verificação de backup falhou", "error", err)
		s.audit(r.Context(), nullString(current.User.ID), "backup.verify_failed", "backup", "", map[string]any{
			"file_name":  header.Filename,
			"size_bytes": header.Size,
		}, requestIP(r))
		writeError(w, http.StatusBadRequest, "backup_invalid", "senha incorreta ou backup inválido, corrompido ou adulterado")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "backup.verified", "backup", verification.Manifest.CreatedAt.UTC().Format(time.RFC3339), map[string]any{
		"file_name":           header.Filename,
		"size_bytes":          header.Size,
		"server_version":      verification.Manifest.ServerVersion,
		"database_sha256":     verification.DatabaseSHA256,
		"database_size_bytes": verification.DatabaseSizeBytes,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":               true,
		"created_at":          verification.Manifest.CreatedAt.UnixMilli(),
		"server_version":      verification.Manifest.ServerVersion,
		"database_size_bytes": verification.DatabaseSizeBytes,
		"database_sha256":     verification.DatabaseSHA256,
		"schema_migrations":   verification.Manifest.SchemaMigrations,
	})
}

func (s *Server) handleImportBackup(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupUploadBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_backup_upload", "envie um arquivo multipart válido no campo backup")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	passphrase := r.FormValue("passphrase")
	if dmbackup.ValidatePassphrase(passphrase) != nil {
		writeError(w, http.StatusBadRequest, "invalid_backup_passphrase", "a senha do backup deve ter entre 12 e 128 caracteres")
		return
	}
	if r.FormValue("confirmation") != backupRestoreConfirmation {
		writeError(w, http.StatusBadRequest, "invalid_backup_confirmation", "digite RESTAURAR para confirmar a substituição do banco atual")
		return
	}
	file, header, err := r.FormFile("backup")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_backup_upload", "arquivo de backup ausente no campo backup")
		return
	}
	defer file.Close()

	supportedMigrations, err := database.KnownMigrationVersions()
	if err != nil {
		s.logger.Error("listar migrações suportadas", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	s.backupImportMu.Lock()
	defer s.backupImportMu.Unlock()
	restoreCtx := context.WithoutCancel(r.Context())
	verification, err := dmbackup.Restore(restoreCtx, s.db, passphrase, file, supportedMigrations, database.Migrate)
	if err != nil {
		var invalidBackup *dmbackup.InvalidBackupError
		var incompatible *dmbackup.MigrationCompatibilityError
		status := http.StatusInternalServerError
		code := "backup_restore_failed"
		message := "não foi possível restaurar o backup; verifique os logs do servidor"
		if errors.As(err, &invalidBackup) {
			status = http.StatusBadRequest
			code = "backup_invalid"
			message = "senha incorreta ou backup inválido, corrompido ou adulterado"
		} else if errors.As(err, &incompatible) {
			status = http.StatusConflict
			code = "backup_incompatible"
			message = "o backup pertence a uma versão ou linha de migrações incompatível com este servidor"
		}
		s.logger.Error("importação de backup falhou", "error", err)
		s.audit(context.Background(), nullString(current.User.ID), "backup.import_failed", "backup", "", map[string]any{
			"file_name":  header.Filename,
			"size_bytes": header.Size,
			"code":       code,
		}, requestIP(r))
		writeError(w, status, code, message)
		return
	}

	s.agents.closeAll()
	s.ReconcileDevicePresence(context.Background())
	actor := sql.NullString{}
	if _, err := s.queries.GetUserByID(context.Background(), current.User.ID); err == nil {
		actor = nullString(current.User.ID)
	}
	s.audit(context.Background(), actor, "backup.imported", "backup", verification.Manifest.CreatedAt.UTC().Format(time.RFC3339), map[string]any{
		"file_name":            header.Filename,
		"size_bytes":           header.Size,
		"server_version":       verification.Manifest.ServerVersion,
		"database_sha256":      verification.DatabaseSHA256,
		"database_size_bytes":  verification.DatabaseSizeBytes,
		"requested_by_user_id": current.User.ID,
		"config_applied":       false,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"restored":            true,
		"created_at":          verification.Manifest.CreatedAt.UnixMilli(),
		"server_version":      verification.Manifest.ServerVersion,
		"database_size_bytes": verification.DatabaseSizeBytes,
		"database_sha256":     verification.DatabaseSHA256,
		"schema_migrations":   verification.Manifest.SchemaMigrations,
		"config_applied":      false,
		"agents_disconnected": true,
	})
}
