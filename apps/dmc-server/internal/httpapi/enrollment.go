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

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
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
	id, err := auth.NewID("enc")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	now := time.Now()
	record, err := s.queries.CreateEnrollmentCode(r.Context(), storegen.CreateEnrollmentCodeParams{
		ID:        id,
		CodeHash:  auth.HashToken(auth.NormalizeEnrollmentCode(code)),
		Label:     nullString(strings.TrimSpace(request.Label)),
		ExpiresAt: now.Add(time.Duration(request.ExpiresInMinutes) * time.Minute).UnixMilli(),
		MaxUses:   request.MaxUses,
		CreatedBy: nullString(current.User.ID),
		CreatedAt: now.UnixMilli(),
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

type agentEnrollRequest struct {
	Code         string `json:"code"`
	Hostname     string `json:"hostname"`
	OSType       string `json:"os_type"`
	OSVersion    string `json:"os_version"`
	AgentVersion string `json:"agent_version"`
	PublicKey    string `json:"public_key"`
}

func (s *Server) handleAgentEnroll(w http.ResponseWriter, r *http.Request) {
	var request agentEnrollRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Hostname = strings.TrimSpace(request.Hostname)
	if request.Code == "" || len(request.Hostname) > 120 || len(request.OSType) > 40 || len(request.OSVersion) > 120 || len(request.AgentVersion) > 40 {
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
	updated, err := s.queries.ApproveDevice(r.Context(), storegen.ApproveDeviceParams{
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
	s.audit(r.Context(), nullString(current.User.ID), "device.approved", "device", deviceID, nil, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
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
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
