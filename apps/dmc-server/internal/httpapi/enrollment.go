package httpapi

import (
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type createEnrollmentCodeRequest struct {
	Label            string `json:"label"`
	ExpiresInMinutes int64  `json:"expires_in_minutes"`
	MaxUses          int64  `json:"max_uses"`
}

func (s *Server) handleCreateEnrollmentCode(w http.ResponseWriter, r *http.Request) {
	var request createEnrollmentCodeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if len(request.Label) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_label", "rótulo muito longo")
		return
	}
	if request.ExpiresInMinutes == 0 {
		request.ExpiresInMinutes = 60
	}
	if request.ExpiresInMinutes < 5 || request.ExpiresInMinutes > 7*24*60 {
		writeError(w, http.StatusBadRequest, "invalid_expiration", "validade deve ficar entre 5 minutos e 7 dias")
		return
	}
	if request.MaxUses == 0 {
		request.MaxUses = 1
	}
	if request.MaxUses < 1 || request.MaxUses > 10000 {
		writeError(w, http.StatusBadRequest, "invalid_max_uses", "o número de usos deve ficar entre 1 e 10000")
		return
	}

	current, _ := currentAuth(r)
	code, err := auth.NewEnrollmentCode()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	codeCiphertext, err := s.encryptEnrollmentCode(r.Context(), code)
	if err != nil {
		s.logger.Error("cifrar cópia do código de ativação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	id, err := auth.NewID("enc")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	now := time.Now()
	record, err := s.queries.CreateEnrollmentCode(r.Context(), storegen.CreateEnrollmentCodeParams{
		ID:             id,
		CodeHash:       auth.HashToken(auth.NormalizeEnrollmentCode(code)),
		CodeCiphertext: codeCiphertext,
		Label:          nullString(strings.TrimSpace(request.Label)),
		ExpiresAt:      now.Add(time.Duration(request.ExpiresInMinutes) * time.Minute).UnixMilli(),
		MaxUses:        request.MaxUses,
		CreatedBy:      nullString(current.User.ID),
		CreatedAt:      now.UnixMilli(),
	})
	if err != nil {
		s.logger.Error("criar código de ativação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	s.audit(r.Context(), nullString(current.User.ID), "enrollment.code_created", "enrollment_code", record.ID, map[string]any{
		"label":      request.Label,
		"expires_at": record.ExpiresAt,
		"max_uses":   record.MaxUses,
	}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         record.ID,
		"code":       code,
		"label":      request.Label,
		"expires_at": record.ExpiresAt,
		"max_uses":   record.MaxUses,
	})
}

type enrollmentCodeResponse struct {
	ID         string `json:"id"`
	Label      string `json:"label,omitempty"`
	ExpiresAt  int64  `json:"expires_at"`
	MaxUses    int64  `json:"max_uses"`
	UseCount   int64  `json:"use_count"`
	RevokedAt  int64  `json:"revoked_at,omitempty"`
	CreatedAt  int64  `json:"created_at"`
	Revealable bool   `json:"revealable"`
}

func newEnrollmentCodeResponse(code storegen.EnrollmentCode) enrollmentCodeResponse {
	response := enrollmentCodeResponse{
		ID:         code.ID,
		ExpiresAt:  code.ExpiresAt,
		MaxUses:    code.MaxUses,
		UseCount:   code.UseCount,
		CreatedAt:  code.CreatedAt,
		Revealable: code.CodeCiphertext.Valid && code.CodeCiphertext.String != "",
	}
	if code.Label.Valid {
		response.Label = code.Label.String
	}
	if code.RevokedAt.Valid {
		response.RevokedAt = code.RevokedAt.Int64
	}
	return response
}

func (s *Server) handleListEnrollmentCodes(w http.ResponseWriter, r *http.Request) {
	codes, err := s.queries.ListEnrollmentCodes(r.Context(), queryLimit(r, 100, 500))
	if err != nil {
		s.logger.Error("listar códigos de ativação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	response := make([]enrollmentCodeResponse, 0, len(codes))
	for _, code := range codes {
		response = append(response, newEnrollmentCodeResponse(code))
	}
	writeJSON(w, http.StatusOK, map[string]any{"enrollment_codes": response})
}

func (s *Server) handleRevokeEnrollmentCode(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	codeID := chi.URLParam(r, "id")
	updated, err := s.queries.RevokeEnrollmentCode(r.Context(), storegen.RevokeEnrollmentCodeParams{
		ID:        codeID,
		RevokedAt: nullInt64(time.Now().UnixMilli(), true),
	})
	if err != nil {
		s.logger.Error("revogar código de ativação", "enrollment_code_id", codeID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if updated != 1 {
		writeError(w, http.StatusConflict, "enrollment_code_not_active", "código de ativação não encontrado ou já revogado")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "enrollment.code_revoked", "enrollment_code", codeID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type extendEnrollmentCodeRequest struct {
	ExpiresInMinutes int64 `json:"expires_in_minutes"`
}

func (s *Server) handleExtendEnrollmentCode(w http.ResponseWriter, r *http.Request) {
	var request extendEnrollmentCodeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.ExpiresInMinutes < 5 || request.ExpiresInMinutes > 7*24*60 {
		writeError(w, http.StatusBadRequest, "invalid_expiration", "validade deve ficar entre 5 minutos e 7 dias")
		return
	}
	current, _ := currentAuth(r)
	codeID := chi.URLParam(r, "id")
	expiresAt := time.Now().Add(time.Duration(request.ExpiresInMinutes) * time.Minute).UnixMilli()
	updated, err := s.queries.ExtendEnrollmentCodeExpiry(r.Context(), storegen.ExtendEnrollmentCodeExpiryParams{
		ID:        codeID,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		s.logger.Error("estender código de ativação", "enrollment_code_id", codeID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if updated != 1 {
		writeError(w, http.StatusNotFound, "enrollment_code_not_found", "código de ativação não encontrado ou revogado")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "enrollment.code_extended", "enrollment_code", codeID, map[string]any{
		"expires_at": expiresAt,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "expires_at": expiresAt})
}

type agentEnrollRequest struct {
	Code         string `json:"code"`
	Hostname     string `json:"hostname"`
	OSType       string `json:"os_type"`
	OSVersion    string `json:"os_version"`
	OSArch       string `json:"os_arch"`
	AgentVersion string `json:"agent_version"`
	PublicKey    string `json:"public_key"`
}

func (s *Server) handleAgentEnroll(w http.ResponseWriter, r *http.Request) {
	var request agentEnrollRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Hostname = strings.TrimSpace(request.Hostname)
	if request.Code == "" || len(request.Hostname) > 120 || len(request.OSType) > 40 || len(request.OSVersion) > 120 || len(request.OSArch) > 40 || len(request.AgentVersion) > 40 {
		writeError(w, http.StatusBadRequest, "invalid_request", "dados de enrollment inválidos")
		return
	}
	publicKey, err := base64.RawURLEncoding.DecodeString(request.PublicKey)
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		writeError(w, http.StatusBadRequest, "invalid_public_key", "chave pública do agente inválida")
		return
	}
	fingerprintBytes := sha256.Sum256(publicKey)
	fingerprint := hex.EncodeToString(fingerprintBytes[:])
	codeHash := auth.HashToken(auth.NormalizeEnrollmentCode(request.Code))
	now := time.Now().UnixMilli()

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	defer tx.Rollback()
	queries := s.queries.WithTx(tx)

	code, err := queries.GetEnrollmentCodeByHash(r.Context(), codeHash)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid_enrollment_code", "código de ativação inválido")
		return
	}
	if err != nil {
		s.logger.Error("consultar código de ativação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if code.RevokedAt.Valid || code.ExpiresAt <= now || code.UseCount >= code.MaxUses {
		writeError(w, http.StatusUnauthorized, "invalid_enrollment_code", "código de ativação expirado, revogado ou já utilizado")
		return
	}
	updated, err := queries.IncrementEnrollmentCodeUse(r.Context(), storegen.IncrementEnrollmentCodeUseParams{ID: code.ID, Now: now})
	if err != nil || updated != 1 {
		writeError(w, http.StatusUnauthorized, "invalid_enrollment_code", "código de ativação expirado, revogado ou já utilizado")
		return
	}

	deviceID, err := auth.NewID("dev")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	name := request.Hostname
	if name == "" {
		name = "Dispositivo sem nome"
	}
	device, err := queries.CreateDevice(r.Context(), storegen.CreateDeviceParams{
		ID:               deviceID,
		Name:             name,
		Status:           "pending",
		Hostname:         nullString(request.Hostname),
		OsType:           nullString(strings.ToLower(request.OSType)),
		OsVersion:        nullString(request.OSVersion),
		OsArch:           nullString(normalizeAgentArch(request.OSType, request.OSArch)),
		AgentVersion:     nullString(request.AgentVersion),
		EnrollmentCodeID: nullString(code.ID),
		PublicKey:        nullString(request.PublicKey),
		Fingerprint:      nullString(fingerprint),
		GroupKey:         "PENDING_APPROVAL",
		CreatedAt:        now,
		UpdatedAt:        now,
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "idx_devices_fingerprint") {
			writeError(w, http.StatusConflict, "duplicate_device_identity", "já existe um dispositivo com esta identidade criptográfica")
			return
		}
		s.logger.Error("criar dispositivo em enrollment", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := tx.Commit(); err != nil {
		s.logger.Error("confirmar enrollment", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	s.audit(r.Context(), sql.NullString{}, "enrollment.device_registered", "device", device.ID, map[string]any{
		"hostname":    request.Hostname,
		"fingerprint": fingerprint,
		"group_key":   device.GroupKey,
	}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{
		"device_id": device.ID,
		"status":    device.Status,
		"group_key": device.GroupKey,
	})
}

func (s *Server) handleApproveDevice(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	now := time.Now().UnixMilli()
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	defer tx.Rollback()
	queries := s.queries.WithTx(tx)
	if licenseErr := s.ensureLicenseAllowsApproval(r.Context(), queries); licenseErr != nil {
		_ = tx.Rollback()
		s.audit(r.Context(), nullString(current.User.ID), "license.approval_blocked", "device", deviceID, map[string]any{"code": licenseErr.code}, requestIP(r))
		writeError(w, licenseErr.status, licenseErr.code, licenseErr.message)
		return
	}
	updated, err := queries.ApproveDevice(r.Context(), storegen.ApproveDeviceParams{
		ID:         deviceID,
		ApprovedAt: nullInt64(now, true),
		UpdatedAt:  now,
	})
	if err != nil {
		s.logger.Error("aprovar dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if updated != 1 {
		writeError(w, http.StatusConflict, "device_not_pending", "o dispositivo não está aguardando autorização")
		return
	}
	if err := tx.Commit(); err != nil {
		s.logger.Error("confirmar aprovação de dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_Notice{
		Notice: &agentv1.ServerNotice{Severity: "info", Code: "device_approved", Message: "dispositivo aprovado"},
	}})
	s.audit(r.Context(), nullString(current.User.ID), "device.approved", "device", deviceID, nil, requestIP(r))
	if s.agents.connected(deviceID) {
		device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
		if err == nil {
			hello := &agentv1.AgentHello{}
			if device.OsType.Valid {
				hello.OsType = device.OsType.String
			}
			if device.AgentVersion.Valid {
				hello.AgentVersion = device.AgentVersion.String
			}
			if device.OsArch.Valid {
				hello.OsArch = device.OsArch.String
			}
			s.sendAutomaticAgentUpdateIfNeeded(r.Context(), device, hello)
		} else {
			s.logger.Warn("consultar dispositivo aprovado para atualização automática", "device_id", deviceID, "error", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type renameDeviceRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleRenameDevice(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	var request renameDeviceRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	name := strings.TrimSpace(request.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "empty_device_name", "o nome do dispositivo não pode estar vazio")
		return
	}
	if utf8.RuneCountInString(name) > 120 {
		writeError(w, http.StatusBadRequest, "device_name_too_long", "o nome do dispositivo excede o limite de 120 caracteres")
		return
	}
	if strings.ContainsRune(name, '\x00') {
		writeError(w, http.StatusBadRequest, "invalid_device_name", "o nome do dispositivo contém caractere inválido")
		return
	}
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para renomear", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if device.Name == name {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name})
		return
	}
	updated, err := s.queries.RenameDevice(r.Context(), storegen.RenameDeviceParams{
		ID:        deviceID,
		Name:      name,
		UpdatedAt: time.Now().UnixMilli(),
	})
	if err != nil {
		s.logger.Error("renomear dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if updated != 1 {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.renamed", "device", deviceID, map[string]any{
		"previous_name": device.Name,
		"new_name":      name,
	}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name})
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	// Avisa o agente online para que apague a identidade local e o estado da
	// proteção de desinstalação, ficando inerte e desinstalável sem senha.
	// Dispositivos offline fazem a mesma remoção na próxima tentativa de
	// conexão, quando a autenticação retorna device_not_found. Agentes
	// anteriores a este recurso ignoram o aviso e apenas perdem o acesso.
	_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_Notice{
		Notice: &agentv1.ServerNotice{Severity: "info", Code: "device_removed", Message: "dispositivo removido do servidor DMC"},
	}})
	updated, err := s.queries.DeleteDevice(r.Context(), deviceID)
	if err != nil {
		s.logger.Error("remover dispositivo", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if updated != 1 {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "device.removed", "device", deviceID, nil, requestIP(r))
	s.closeTerminalsForDevice(deviceID, "device_removed")
	s.failCommandExecutionsForDevice(deviceID, "dispositivo removido durante a execução")
	s.agents.close(deviceID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type revealEnrollmentCodeRequest struct {
	CurrentPassword string `json:"current_password"`
	TOTPCode        string `json:"totp_code"`
}

func (s *Server) validateStepUpAuthentication(w http.ResponseWriter, r *http.Request, user storegen.User, currentPassword, totpCode, auditAction, targetType, targetID string) bool {
	if currentPassword == "" {
		writeError(w, http.StatusBadRequest, "current_password_required", "senha atual obrigatória")
		return false
	}
	passwordOK, err := auth.VerifyPassword(currentPassword, user.PasswordHash)
	if err != nil || !passwordOK {
		s.audit(r.Context(), nullString(user.ID), auditAction, targetType, targetID, map[string]any{"reason": "invalid_password"}, requestIP(r))
		writeError(w, http.StatusForbidden, "step_up_failed", "senha atual inválida")
		return false
	}
	if user.TotpEnabled == 1 {
		if !user.TotpSecret.Valid || totpCode == "" || !auth.ValidateTOTP(user.TotpSecret.String, totpCode) {
			s.audit(r.Context(), nullString(user.ID), auditAction, targetType, targetID, map[string]any{"reason": "invalid_totp"}, requestIP(r))
			writeError(w, http.StatusForbidden, "step_up_failed", "código MFA inválido ou ausente")
			return false
		}
	}
	return true
}

func (s *Server) handleRevealEnrollmentCode(w http.ResponseWriter, r *http.Request) {
	var request revealEnrollmentCodeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	current, _ := currentAuth(r)
	codeID := chi.URLParam(r, "id")
	if !s.validateStepUpAuthentication(w, r, current.User, request.CurrentPassword, request.TOTPCode, "enrollment.code_reveal_failed", "enrollment_code", codeID) {
		return
	}

	code, err := s.queries.GetEnrollmentCodeByID(r.Context(), codeID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "enrollment_code_not_found", "código de ativação não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar código de ativação para exibição", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	if code.RevokedAt.Valid || code.ExpiresAt <= now || code.UseCount >= code.MaxUses {
		writeError(w, http.StatusConflict, "enrollment_code_not_active", "somente códigos válidos e ainda utilizáveis podem ser exibidos")
		return
	}
	if !code.CodeCiphertext.Valid || code.CodeCiphertext.String == "" {
		writeError(w, http.StatusNotFound, "enrollment_code_not_revealable", "este código foi criado antes do armazenamento reversível e não pode ser recuperado")
		return
	}
	plaintext, err := s.decryptEnrollmentCode(r.Context(), code.CodeCiphertext.String)
	if err != nil {
		s.logger.Error("decifrar código de ativação", "enrollment_code_id", codeID, "error", err)
		writeError(w, http.StatusInternalServerError, "enrollment_code_unavailable", "não foi possível decifrar a cópia protegida do código")
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "enrollment.code_revealed", "enrollment_code", codeID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"id": code.ID, "code": plaintext, "expires_at": code.ExpiresAt})
}
