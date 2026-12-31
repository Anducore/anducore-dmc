package httpapi

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
	"github.com/anducore/anducore-dmc/packages/licensing"
)

const licenseTokenValidity = 7 * 24 * time.Hour

func (s *Server) handleLicensingPublicKey(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"key_id":     s.cfg.LicenseKeyID,
		"algorithm":  licensing.Algorithm,
		"public_key": base64.RawURLEncoding.EncodeToString(s.publicKey),
		"issuer":     s.cfg.Issuer,
		"audience":   licensing.Audience,
	})
}

type createActivationCodeRequest struct {
	Label            string `json:"label"`
	ExpiresInMinutes int64  `json:"expires_in_minutes"`
	MaxUses          int64  `json:"max_uses"`
}

func (s *Server) handleCreateActivationCode(w http.ResponseWriter, r *http.Request) {
	var request createActivationCodeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.ExpiresInMinutes == 0 {
		request.ExpiresInMinutes = 60
	}
	if request.MaxUses == 0 {
		request.MaxUses = 1
	}
	if len(request.Label) > 120 || request.ExpiresInMinutes < 5 || request.ExpiresInMinutes > 7*24*60 || request.MaxUses < 1 || request.MaxUses > 100 {
		writeError(w, http.StatusBadRequest, "invalid_request", "dados do código de ativação inválidos")
		return
	}
	current, _ := currentAuth(r)
	if !current.Account.EmailVerifiedAt.Valid {
		writeError(w, http.StatusForbidden, "email_verification_required", "confirme o e-mail da conta antes de emitir códigos de ativação")
		return
	}
	codeValue, err := portalauth.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	id, err := portalauth.NewID("pac")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now().UnixMilli()
	code := store.ActivationCode{
		ID:        id,
		AccountID: current.Account.ID,
		CodeHash:  portalauth.HashToken(codeValue),
		Label:     nullString(strings.TrimSpace(request.Label)),
		ExpiresAt: time.Now().Add(time.Duration(request.ExpiresInMinutes) * time.Minute).UnixMilli(),
		MaxUses:   request.MaxUses,
		CreatedBy: nullString(current.Account.ID),
		CreatedAt: now,
	}
	if err := s.store.CreateActivationCode(r.Context(), code); err != nil {
		s.logger.Error("criar código de ativação do portal", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.Account.ID), "activation_code.created", "activation_code", code.ID, map[string]any{"expires_at": code.ExpiresAt, "max_uses": code.MaxUses}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         code.ID,
		"code":       codeValue,
		"label":      request.Label,
		"expires_at": code.ExpiresAt,
		"max_uses":   code.MaxUses,
	})
}

func (s *Server) handleListActivationCodes(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	codes, err := s.store.ListActivationCodes(r.Context(), current.Account.ID, 100)
	if err != nil {
		s.logger.Error("listar códigos de ativação do portal", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	response := make([]map[string]any, 0, len(codes))
	for _, code := range codes {
		item := map[string]any{
			"id":         code.ID,
			"expires_at": code.ExpiresAt,
			"max_uses":   code.MaxUses,
			"use_count":  code.UseCount,
			"created_at": code.CreatedAt,
		}
		if code.Label.Valid {
			item["label"] = code.Label.String
		}
		if code.RevokedAt.Valid {
			item["revoked_at"] = code.RevokedAt.Int64
		}
		response = append(response, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"activation_codes": response})
}

func (s *Server) handleListInstallations(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	installations, err := s.store.ListInstallations(r.Context(), current.Account.ID, 100)
	if err != nil {
		s.logger.Error("listar instalações do portal", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	response := make([]map[string]any, 0, len(installations))
	for _, installation := range installations {
		freeCapacity, commercialCapacity, totalCapacity, unlimited, _, capacityErr := s.installationCapacity(r, installation, time.Now())
		if capacityErr != nil {
			s.logger.Error("calcular capacidade atual da instalação", "installation_id", installation.ID, "error", capacityErr)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		item := map[string]any{
			"id":                  installation.ID,
			"name":                installation.Name,
			"fingerprint":         installation.Fingerprint,
			"plan":                licensePlanForCapacity(installation, commercialCapacity, unlimited),
			"device_limit":        totalCapacity,
			"base_device_limit":   installation.DeviceLimit,
			"free_capacity":       freeCapacity,
			"commercial_capacity": commercialCapacity,
			"unlimited":           unlimited,
			"status":              installation.Status,
			"activated_at":        installation.ActivatedAt,
			"last_seen_at":        installation.LastSeenAt,
			"created_at":          installation.CreatedAt,
			"updated_at":          installation.UpdatedAt,
		}
		if installation.PublicURL.Valid {
			item["public_url"] = installation.PublicURL.String
		}
		if installation.ServerVersion.Valid {
			item["server_version"] = installation.ServerVersion.String
		}
		if installation.RevokedAt.Valid {
			item["revoked_at"] = installation.RevokedAt.Int64
		}
		licenseRow, err := s.store.GetLatestLicense(r.Context(), installation.ID)
		if err == nil {
			item["latest_license"] = map[string]any{
				"license_id":      "lic_" + strings.TrimPrefix(installation.ID, "ins_"),
				"plan":            licenseRow.Plan,
				"device_limit":    licenseRow.DeviceLimit,
				"license_version": licenseRow.LicenseVersion,
				"status":          licenseRow.Status,
				"issued_at":       licenseRow.IssuedAt,
				"expires_at":      licenseRow.ExpiresAt,
			}
		} else if !errors.Is(err, store.ErrNotFound) {
			s.logger.Error("consultar licença mais recente da instalação", "installation_id", installation.ID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
		response = append(response, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"installations": response})
}

func (s *Server) sendInstallationActionNotification(r *http.Request, account store.Account, installation store.Installation, action, reason string) {
	if strings.TrimSpace(reason) == "" {
		reason = "não informado"
	}
	subject, body := mailInstallationAction(account, installation, action, reason)
	if err := s.emailSender.Send(r.Context(), account.Email, subject, body); err != nil {
		s.logger.Error("enviar notificação de alteração de instalação", "installation_id", installation.ID, "error", err)
	}
}

type installationActionRequest struct {
	Confirmation string `json:"confirmation"`
	TOTPCode     string `json:"totp_code"`
	Reason       string `json:"reason"`
}

func (s *Server) validateInstallationAction(w http.ResponseWriter, r *http.Request, expectedConfirmation string) (authContext, store.Installation, installationActionRequest, bool) {
	current, _ := currentAuth(r)
	if !current.Account.EmailVerifiedAt.Valid {
		writeError(w, http.StatusForbidden, "email_verification_required", "confirme o e-mail da conta antes de alterar instalações")
		return current, store.Installation{}, installationActionRequest{}, false
	}
	var request installationActionRequest
	if !decodeJSON(w, r, &request) {
		return current, store.Installation{}, request, false
	}
	request.Confirmation = strings.ToUpper(strings.TrimSpace(request.Confirmation))
	request.Reason = strings.TrimSpace(request.Reason)
	if request.Confirmation != expectedConfirmation || len(request.Reason) > 300 {
		writeError(w, http.StatusBadRequest, "invalid_confirmation", "confirmação da operação inválida")
		return current, store.Installation{}, request, false
	}
	if !current.Account.TotpSecret.Valid || !portalauth.ValidateTOTP(current.Account.TotpSecret.String, request.TOTPCode) {
		writeError(w, http.StatusUnauthorized, "invalid_totp", "código MFA inválido para confirmar a operação")
		return current, store.Installation{}, request, false
	}
	installationID := chi.URLParam(r, "installationID")
	installation, err := s.store.GetInstallationByID(r.Context(), installationID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "installation_not_found", "instalação não encontrada")
		return current, store.Installation{}, request, false
	}
	if err != nil {
		s.logger.Error("consultar instalação para ação administrativa", "installation_id", installationID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return current, store.Installation{}, request, false
	}
	if installation.AccountID != current.Account.ID {
		writeError(w, http.StatusNotFound, "installation_not_found", "instalação não encontrada")
		return current, store.Installation{}, request, false
	}
	return current, installation, request, true
}

func (s *Server) handleRevokeInstallation(w http.ResponseWriter, r *http.Request) {
	current, installation, request, ok := s.validateInstallationAction(w, r, "REVOGAR")
	if !ok {
		return
	}
	now := time.Now().UnixMilli()
	if err := s.store.RevokeInstallation(r.Context(), installation.ID, current.Account.ID, now); errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "installation_not_active", "a instalação já está revogada ou bloqueada")
		return
	} else if err != nil {
		s.logger.Error("revogar instalação", "installation_id", installation.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.Account.ID), "installation.revoked", "installation", installation.ID, map[string]any{"reason": request.Reason}, requestIP(r))
	s.sendInstallationActionNotification(r, current.Account, installation, "revogada", request.Reason)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "installation_id": installation.ID, "status": "revoked", "revoked_at": now})
}

func (s *Server) handleMigrateInstallation(w http.ResponseWriter, r *http.Request) {
	current, installation, request, ok := s.validateInstallationAction(w, r, "MIGRAR")
	if !ok {
		return
	}
	codeValue, err := portalauth.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	codeID, err := portalauth.NewID("pac")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	now := time.Now()
	label := "Migração de " + installation.Name
	if len(label) > 120 {
		label = label[:120]
	}
	code := store.ActivationCode{
		ID:        codeID,
		AccountID: current.Account.ID,
		CodeHash:  portalauth.HashToken(codeValue),
		Label:     nullString(label),
		ExpiresAt: now.Add(time.Hour).UnixMilli(),
		MaxUses:   1,
		CreatedBy: nullString(current.Account.ID),
		CreatedAt: now.UnixMilli(),
	}
	if err := s.store.MigrateInstallation(r.Context(), installation.ID, current.Account.ID, now.UnixMilli(), code); errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "installation_not_active", "a instalação já está revogada ou bloqueada")
		return
	} else if err != nil {
		s.logger.Error("iniciar migração de instalação", "installation_id", installation.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	s.audit(r.Context(), nullString(current.Account.ID), "installation.migration_started", "installation", installation.ID, map[string]any{"reason": request.Reason, "activation_code_id": code.ID}, requestIP(r))
	s.sendInstallationActionNotification(r, current.Account, installation, "preparada para migração e revogada", request.Reason)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"installation_id": installation.ID,
		"status":          "revoked",
		"revoked_at":      now.UnixMilli(),
		"migration_code": map[string]any{
			"id":         code.ID,
			"code":       codeValue,
			"label":      label,
			"expires_at": code.ExpiresAt,
			"max_uses":   code.MaxUses,
		},
	})
}

type activateInstallationRequest struct {
	ActivationCode string `json:"activation_code"`
	Name           string `json:"name"`
	PublicURL      string `json:"public_url"`
	ServerVersion  string `json:"server_version"`
	PublicKey      string `json:"public_key"`
	IdentityProof  string `json:"identity_proof"`
}

func (s *Server) handleActivateInstallation(w http.ResponseWriter, r *http.Request) {
	var request activateInstallationRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	if request.ActivationCode == "" || len(request.Name) > 120 || len(request.PublicURL) > 300 || len(request.ServerVersion) > 40 {
		writeError(w, http.StatusBadRequest, "invalid_request", "dados de ativação inválidos")
		return
	}
	publicKey, err := base64.RawURLEncoding.DecodeString(request.PublicKey)
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		writeError(w, http.StatusBadRequest, "invalid_public_key", "chave pública da instalação inválida")
		return
	}
	fingerprintBytes := sha256.Sum256(publicKey)
	fingerprint := hex.EncodeToString(fingerprintBytes[:])
	proof, err := base64.RawURLEncoding.DecodeString(request.IdentityProof)
	if err != nil || len(proof) != ed25519.SignatureSize || !ed25519.Verify(ed25519.PublicKey(publicKey), licensing.InstallationActivationMessage(fingerprint, request.ActivationCode), proof) {
		writeError(w, http.StatusUnauthorized, "invalid_identity_proof", "prova de posse da identidade da instalação inválida")
		return
	}
	now := time.Now()
	codeHash := portalauth.HashToken(strings.TrimSpace(request.ActivationCode))

	code, err := s.store.GetActivationCodeByHash(r.Context(), codeHash)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "invalid_activation_code", "código de ativação inválido")
		return
	}
	if err != nil {
		s.logger.Error("consultar código de ativação do portal", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	existing, existingErr := s.store.GetInstallationByFingerprint(r.Context(), fingerprint)
	if existingErr == nil {
		s.handleReactivateInstallation(w, r, request, code, codeHash, fingerprint, existing, now)
		return
	}
	if !errors.Is(existingErr, store.ErrNotFound) {
		s.logger.Error("consultar instalação por fingerprint", "error", existingErr)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if code.RevokedAt.Valid || code.ExpiresAt <= now.UnixMilli() || code.UseCount >= code.MaxUses {
		writeError(w, http.StatusUnauthorized, "invalid_activation_code", "código de ativação expirado, revogado ou esgotado")
		return
	}
	installationID, err := portalauth.NewID("ins")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	credential, err := portalauth.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	name := request.Name
	if name == "" {
		name = "Servidor DMC"
	}
	hasFreeInstallation, err := s.store.HasActiveFreeInstallation(r.Context(), code.AccountID)
	if err != nil {
		s.logger.Error("verificar franquia gratuita da conta", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	plan := "free"
	baseDeviceLimit := int64(5)
	if hasFreeInstallation {
		plan = "commercial"
		baseDeviceLimit = 0
	}
	nowMillis := now.UnixMilli()
	installation := store.Installation{
		ID:               installationID,
		AccountID:        code.AccountID,
		Name:             name,
		PublicURL:        nullString(strings.TrimSpace(request.PublicURL)),
		ServerVersion:    nullString(strings.TrimSpace(request.ServerVersion)),
		PublicKey:        request.PublicKey,
		Fingerprint:      fingerprint,
		CredentialHash:   portalauth.HashToken(credential),
		ActivationCodeID: nullString(code.ID),
		Plan:             plan,
		DeviceLimit:      baseDeviceLimit,
		Status:           "active",
		ActivatedAt:      nowMillis,
		LastSeenAt:       nowMillis,
		CreatedAt:        nowMillis,
		UpdatedAt:        nowMillis,
	}
	licenseRow, token, err := s.issueLicenseToken(r, installation, 1, now)
	if err != nil {
		s.logger.Error("emitir licença inicial", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	consumedCode, err := s.store.ActivateFreeInstallation(r.Context(), store.ActivateFreeInstallationParams{
		CodeHash:     codeHash,
		Now:          nowMillis,
		Installation: installation,
		License:      licenseRow,
	})
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrCodeExhausted) {
		writeError(w, http.StatusUnauthorized, "invalid_activation_code", "código de ativação expirado, revogado ou esgotado")
		return
	}
	if errors.Is(err, store.ErrFreeLicenseAssigned) {
		writeError(w, http.StatusConflict, "free_license_already_assigned", "a franquia gratuita da conta já está atribuída a outra instalação")
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "installation_already_exists", "esta instalação já foi ativada; migração/reativação será tratada em etapa posterior")
		return
	}
	if err != nil {
		s.logger.Error("persistir ativação gratuita", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	s.audit(r.Context(), nullString(consumedCode.AccountID), "installation.activated", "installation", installation.ID, map[string]any{"plan": installation.Plan, "device_limit": installation.DeviceLimit}, requestIP(r))
	writeJSON(w, http.StatusCreated, licenseResponse(installation, licenseRow, token, credential))
}

func (s *Server) handleReactivateInstallation(w http.ResponseWriter, r *http.Request, request activateInstallationRequest, code store.ActivationCode, codeHash, fingerprint string, existing store.Installation, now time.Time) {
	if existing.AccountID != code.AccountID {
		writeError(w, http.StatusConflict, "installation_already_exists", "esta instalação já está vinculada a outra conta comercial")
		return
	}
	wasRevoked := existing.Status == "revoked" || existing.RevokedAt.Valid
	if existing.Status != "active" && !wasRevoked {
		writeError(w, http.StatusConflict, "installation_not_active", "a instalação existente não está em estado ativável")
		return
	}
	latest, err := s.store.GetLatestLicense(r.Context(), existing.ID)
	if err != nil {
		s.logger.Error("consultar licença atual para reativação", "installation_id", existing.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	credential, err := portalauth.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	nowMillis := now.UnixMilli()
	installation := existing
	if strings.TrimSpace(request.Name) != "" {
		installation.Name = strings.TrimSpace(request.Name)
	}
	installation.PublicURL = nullString(strings.TrimSpace(request.PublicURL))
	installation.ServerVersion = nullString(strings.TrimSpace(request.ServerVersion))
	installation.CredentialHash = portalauth.HashToken(credential)
	installation.ActivationCodeID = nullString(code.ID)
	installation.LastSeenAt = nowMillis
	installation.UpdatedAt = nowMillis
	licenseRow, token, err := s.issueLicenseToken(r, installation, latest.LicenseVersion+1, now)
	if err != nil {
		s.logger.Error("emitir licença de reativação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	consumedCode, err := s.store.ReactivateInstallation(r.Context(), store.ReactivateInstallationParams{
		CodeHash:     codeHash,
		Now:          nowMillis,
		Installation: installation,
		License:      licenseRow,
	})
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrCodeExhausted) {
		writeError(w, http.StatusUnauthorized, "invalid_activation_code", "código de ativação expirado, revogado ou esgotado")
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "installation_already_exists", "esta instalação não pode ser reativada com este código ou estado atual")
		return
	}
	if err != nil {
		s.logger.Error("persistir reativação da instalação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	s.audit(r.Context(), nullString(consumedCode.AccountID), "installation.reactivated", "installation", installation.ID, map[string]any{"license_version": licenseRow.LicenseVersion}, requestIP(r))
	writeJSON(w, http.StatusOK, licenseResponse(installation, licenseRow, token, credential))
}

type renewLicenseRequest struct {
	ServerVersion string `json:"server_version"`
	// DeviceCount é a quantidade de dispositivos gerenciados na instalação,
	// reportada pelo servidor apenas como número agregado para controle de
	// licenciamento. Opcional — servidores antigos não enviam.
	DeviceCount *int64 `json:"device_count"`
}

func (s *Server) handleRenewLicense(w http.ResponseWriter, r *http.Request) {
	authorization := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if authorization == "" || authorization == r.Header.Get("Authorization") {
		writeError(w, http.StatusUnauthorized, "credential_required", "credencial de instalação obrigatória")
		return
	}
	var request renewLicenseRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !decodeJSON(w, r, &request) {
			return
		}
	}
	if len(request.ServerVersion) > 40 {
		writeError(w, http.StatusBadRequest, "invalid_request", "versão do servidor inválida")
		return
	}
	if request.DeviceCount != nil && (*request.DeviceCount < 0 || *request.DeviceCount > 10000000) {
		writeError(w, http.StatusBadRequest, "invalid_request", "contagem de dispositivos inválida")
		return
	}
	installation, err := s.store.GetInstallationByCredentialHash(r.Context(), portalauth.HashToken(authorization))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "invalid_installation_credential", "credencial de instalação inválida")
		return
	}
	if err != nil {
		s.logger.Error("consultar instalação por credencial", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if installation.Status != "active" || installation.RevokedAt.Valid {
		writeError(w, http.StatusForbidden, "installation_revoked", "instalação revogada ou bloqueada")
		return
	}
	latest, err := s.store.GetLatestLicense(r.Context(), installation.ID)
	if err != nil {
		s.logger.Error("consultar licença atual", "installation_id", installation.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if latest.Status != "active" {
		writeError(w, http.StatusForbidden, "license_revoked", "licença revogada")
		return
	}
	now := time.Now()
	licenseRow, token, err := s.issueLicenseToken(r, installation, latest.LicenseVersion+1, now)
	if err != nil {
		s.logger.Error("renovar licença", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if err := s.store.CreateLicense(r.Context(), licenseRow); err != nil {
		s.logger.Error("persistir licença renovada", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	_ = s.store.TouchInstallation(r.Context(), installation.ID, strings.TrimSpace(request.ServerVersion), now.UnixMilli())
	if request.DeviceCount != nil {
		_ = s.store.SetInstallationReportedDevices(r.Context(), installation.ID, *request.DeviceCount, now.UnixMilli())
	}
	s.audit(r.Context(), nullString(installation.AccountID), "license.renewed", "installation", installation.ID, map[string]any{"license_version": licenseRow.LicenseVersion}, requestIP(r))
	writeJSON(w, http.StatusOK, licenseResponse(installation, licenseRow, token, ""))
}

func (s *Server) issueLicenseToken(r *http.Request, installation store.Installation, version int64, now time.Time) (store.License, string, error) {
	rowID, err := portalauth.NewID("lrow")
	if err != nil {
		return store.License{}, "", err
	}
	tokenID, err := portalauth.NewID("tok")
	if err != nil {
		return store.License{}, "", err
	}
	licenseID := "lic_" + strings.TrimPrefix(installation.ID, "ins_")
	issuedAt := now.Unix()
	expiresAt := now.Add(licenseTokenValidity).Unix()
	freeCapacity, paidCapacity, totalCapacity, unlimited, endsAtMillis, err := s.installationCapacity(r, installation, now)
	if err != nil {
		return store.License{}, "", err
	}
	plan := licensePlanForCapacity(installation, paidCapacity, unlimited)
	claims := licensing.Claims{
		Issuer:          s.cfg.Issuer,
		Subject:         installation.ID,
		Audience:        licensing.Audience,
		IssuedAt:        issuedAt,
		NotBefore:       issuedAt,
		ExpiresAt:       expiresAt,
		TokenID:         tokenID,
		LicenseID:       licenseID,
		AccountID:       installation.AccountID,
		InstallationID:  installation.ID,
		Plan:            plan,
		DeviceLimit:     totalCapacity,
		LicenseVersion:  version,
		FreeDeviceLimit: freeCapacity,
		PaidDeviceLimit: totalCapacity - freeCapacity,
	}
	if endsAtMillis > 0 {
		claims.SubscriptionEndsAt = endsAtMillis / 1000
	}
	token, err := licensing.Sign(claims, s.signingKey, s.cfg.LicenseKeyID)
	if err != nil {
		return store.License{}, "", err
	}
	nowMillis := now.UnixMilli()
	row := store.License{
		ID:             rowID,
		AccountID:      installation.AccountID,
		InstallationID: installation.ID,
		Plan:           plan,
		DeviceLimit:    totalCapacity,
		LicenseVersion: version,
		Status:         "active",
		IssuedAt:       nowMillis,
		ExpiresAt:      now.Add(licenseTokenValidity).UnixMilli(),
		CreatedAt:      nowMillis,
		UpdatedAt:      nowMillis,
	}
	return row, token, nil
}

func licenseResponse(installation store.Installation, licenseRow store.License, token, credential string) map[string]any {
	response := map[string]any{
		"installation_id": installation.ID,
		"license_token":   token,
		"license": map[string]any{
			"license_id":      "lic_" + strings.TrimPrefix(installation.ID, "ins_"),
			"account_id":      installation.AccountID,
			"installation_id": installation.ID,
			"plan":            licenseRow.Plan,
			"device_limit":    licenseRow.DeviceLimit,
			"license_version": licenseRow.LicenseVersion,
			"issued_at":       licenseRow.IssuedAt,
			"expires_at":      licenseRow.ExpiresAt,
		},
	}
	if credential != "" {
		response["installation_credential"] = credential
	}
	return response
}
