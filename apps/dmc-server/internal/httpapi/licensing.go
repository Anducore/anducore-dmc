package httpapi

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	"github.com/anducore/anducore-dmc/packages/licensing"
)

type licenseAPIError struct {
	status  int
	code    string
	message string
}

func (e *licenseAPIError) Error() string { return e.message }

func newLicenseError(status int, code, message string) *licenseAPIError {
	return &licenseAPIError{status: status, code: code, message: message}
}

type licenseStatusResponse struct {
	Status              string `json:"status"`
	ActivationRequired  bool   `json:"activation_required"`
	RenewalDue          bool   `json:"renewal_due"`
	GraceEndsAt         int64  `json:"grace_ends_at,omitempty"`
	SecondsUntilEnd     int64  `json:"seconds_until_end,omitempty"`
	InstallationID      string `json:"installation_id,omitempty"`
	AccountID           string `json:"account_id,omitempty"`
	LicenseID           string `json:"license_id,omitempty"`
	Plan                string `json:"plan,omitempty"`
	DeviceLimit         int64  `json:"device_limit"`
	FreeDeviceLimit     int64  `json:"free_device_limit,omitempty"`
	PaidDeviceLimit     int64  `json:"paid_device_limit,omitempty"`
	DevicesUsed         int64  `json:"devices_used"`
	DevicesAvailable    int64  `json:"devices_available"`
	LicenseVersion      int64  `json:"license_version,omitempty"`
	IssuedAt            int64  `json:"issued_at,omitempty"`
	ExpiresAt           int64  `json:"expires_at,omitempty"`
	SubscriptionEndsAt  int64  `json:"subscription_ends_at,omitempty"`
	LastValidatedAt     int64  `json:"last_validated_at,omitempty"`
	LastRenewalAt       int64  `json:"last_renewal_at,omitempty"`
	LastError           string `json:"last_error,omitempty"`
	PortalURL           string `json:"portal_url"`
	PublicKeyConfigured bool   `json:"public_key_configured"`
}

func (s *Server) licensePublicKey() (ed25519.PublicKey, error) {
	encoded := strings.TrimSpace(s.cfg.LicensePublicKey)
	if encoded == "" {
		return nil, errors.New("chave pública de licenciamento não configurada")
	}
	key, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		key, err = base64.RawStdEncoding.DecodeString(encoded)
	}
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("chave pública de licenciamento inválida")
	}
	return ed25519.PublicKey(key), nil
}

func (s *Server) licensePortalURL(path string) string {
	return strings.TrimRight(s.cfg.LicensePortalURL, "/") + path
}

func nullStringValue(value sql.NullString) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func nullInt64Value(value sql.NullInt64) int64 {
	if !value.Valid {
		return 0
	}
	return value.Int64
}

func (s *Server) validateStoredLicenseToken(state storegen.LicenseState) (licensing.Claims, error) {
	publicKey, err := s.licensePublicKey()
	if err != nil {
		return licensing.Claims{}, err
	}
	token := nullStringValue(state.Token)
	if token == "" {
		return licensing.Claims{}, errors.New("token de licença ausente")
	}
	claims, err := licensing.ParseVerifiedStructure(token, publicKey, licensing.Audience)
	if err != nil {
		return licensing.Claims{}, err
	}
	if claims.InstallationID != nullStringValue(state.InstallationID) ||
		claims.AccountID != nullStringValue(state.AccountID) ||
		claims.LicenseID != nullStringValue(state.LicenseID) ||
		claims.Plan != nullStringValue(state.Plan) ||
		claims.DeviceLimit != state.DeviceLimit ||
		claims.LicenseVersion != state.LicenseVersion ||
		claims.IssuedAt*1000 != nullInt64Value(state.IssuedAt) ||
		claims.ExpiresAt*1000 != nullInt64Value(state.ExpiresAt) {
		return licensing.Claims{}, errors.New("estado local diverge do token assinado")
	}
	return claims, nil
}

func (s *Server) currentLicenseStatus(ctx context.Context) licenseStatusResponse {
	response := licenseStatusResponse{
		Status:              string(licensing.StatusUnactivated),
		ActivationRequired:  true,
		PortalURL:           s.cfg.LicensePortalURL,
		PublicKeyConfigured: strings.TrimSpace(s.cfg.LicensePublicKey) != "",
	}
	if used, err := s.queries.CountManagedDevices(ctx); err == nil {
		response.DevicesUsed = used
	} else {
		s.logger.Error("contar dispositivos licenciados", "error", err)
	}
	if !s.cfg.LicensingEnabled {
		response.Status = "unmanaged"
		response.ActivationRequired = false
		return response
	}

	state, err := s.queries.GetLicenseState(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return response
	}
	if err != nil {
		s.logger.Error("ler estado de licenciamento", "error", err)
		response.LastError = "erro ao ler estado local de licenciamento"
		return response
	}

	response.ActivationRequired = false
	response.InstallationID = nullStringValue(state.InstallationID)
	response.AccountID = nullStringValue(state.AccountID)
	response.LicenseID = nullStringValue(state.LicenseID)
	response.Plan = nullStringValue(state.Plan)
	response.DeviceLimit = state.DeviceLimit
	response.LicenseVersion = state.LicenseVersion
	response.IssuedAt = nullInt64Value(state.IssuedAt)
	response.ExpiresAt = nullInt64Value(state.ExpiresAt)
	response.LastValidatedAt = nullInt64Value(state.LastValidatedAt)
	response.LastRenewalAt = nullInt64Value(state.LastRenewalAt)
	response.LastError = nullStringValue(state.LastError)
	claims, err := s.validateStoredLicenseToken(state)
	if err != nil {
		s.logger.Warn("estado local de licenciamento inválido", "error", err)
		response.Status = string(licensing.StatusExpired)
		response.DevicesAvailable = 0
		response.LastError = "licença local inválida ou adulterada; renove ou reative a instalação"
		return response
	}
	response.FreeDeviceLimit = claims.FreeDeviceLimit
	response.PaidDeviceLimit = claims.PaidDeviceLimit
	response.SubscriptionEndsAt = claims.SubscriptionEndsAt * 1000

	response.DevicesAvailable = state.DeviceLimit - response.DevicesUsed
	if response.DevicesAvailable < 0 {
		response.DevicesAvailable = 0
	}

	operational := licensing.EvaluateOperationalState(response.ExpiresAt/1000, response.LastValidatedAt/1000, time.Now())
	response.Status = string(operational.Status)
	response.RenewalDue = operational.RenewalDue
	response.GraceEndsAt = operational.GraceEndsAt * 1000
	response.SecondsUntilEnd = operational.SecondsUntilEnd
	return response
}

func (s *Server) ensureInstallationIdentity(ctx context.Context) (storegen.InstallationIdentity, error) {
	identity, err := s.queries.GetInstallationIdentity(ctx)
	if err == nil {
		return identity, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return storegen.InstallationIdentity{}, err
	}
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		return storegen.InstallationIdentity{}, err
	}
	fingerprintBytes := sha256.Sum256(publicKey)
	now := time.Now().UnixMilli()
	record := storegen.CreateInstallationIdentityIfAbsentParams{
		PublicKey:   base64.RawURLEncoding.EncodeToString(publicKey),
		PrivateKey:  base64.RawURLEncoding.EncodeToString(privateKey),
		Fingerprint: hex.EncodeToString(fingerprintBytes[:]),
		CreatedAt:   now,
	}
	if err := s.queries.CreateInstallationIdentityIfAbsent(ctx, record); err != nil {
		return storegen.InstallationIdentity{}, err
	}
	return s.queries.GetInstallationIdentity(ctx)
}

func (s *Server) decodeInstallationPrivateKey(identity storegen.InstallationIdentity) (ed25519.PrivateKey, error) {
	key, err := base64.RawURLEncoding.DecodeString(identity.PrivateKey)
	if err != nil || len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("chave privada da instalação inválida")
	}
	return ed25519.PrivateKey(key), nil
}

type activateLicenseRequest struct {
	ActivationCode string `json:"activation_code"`
}

type portalLicenseAPIResponse struct {
	InstallationID         string `json:"installation_id"`
	LicenseToken           string `json:"license_token"`
	InstallationCredential string `json:"installation_credential"`
	License                struct {
		LicenseID      string `json:"license_id"`
		AccountID      string `json:"account_id"`
		InstallationID string `json:"installation_id"`
		Plan           string `json:"plan"`
		DeviceLimit    int64  `json:"device_limit"`
		LicenseVersion int64  `json:"license_version"`
		IssuedAt       int64  `json:"issued_at"`
		ExpiresAt      int64  `json:"expires_at"`
	} `json:"license"`
}

func (s *Server) postPortalJSON(ctx context.Context, path string, payload any, bearer string, target any) (int, string, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return 0, "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.licensePortalURL(path), bytes.NewReader(encoded))
	if err != nil {
		return 0, "", err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		message := fmt.Sprintf("falha ao contatar %s", request.URL.Host)
		return 0, message, fmt.Errorf("%s: %w", message, err)
	}
	defer response.Body.Close()
	var errorBody struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_ = json.NewDecoder(response.Body).Decode(&errorBody)
		message := errorBody.Message
		if message == "" {
			message = fmt.Sprintf("%s respondeu HTTP %d", request.URL.Redacted(), response.StatusCode)
		}
		return response.StatusCode, message, fmt.Errorf("%s respondeu HTTP %d", request.URL.Redacted(), response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return response.StatusCode, "", err
	}
	return response.StatusCode, "", nil
}

func (s *Server) handleActivateLicense(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.LicensingEnabled {
		writeError(w, http.StatusBadRequest, "licensing_disabled", "o licenciamento comercial está desativado nesta instalação")
		return
	}
	var request activateLicenseRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.ActivationCode = strings.TrimSpace(request.ActivationCode)
	if request.ActivationCode == "" || len(request.ActivationCode) > 256 {
		writeError(w, http.StatusBadRequest, "invalid_request", "código de ativação inválido")
		return
	}
	if _, err := s.licensePublicKey(); err != nil {
		writeError(w, http.StatusPreconditionFailed, "license_public_key_not_configured", "configure a chave pública de licenciamento do portal antes de ativar")
		return
	}
	if existing, err := s.queries.GetLicenseState(r.Context()); err == nil && existing.InstallationID.Valid {
		writeError(w, http.StatusConflict, "license_already_activated", "esta instalação já possui licença ativada; migração/reativação será tratada em etapa posterior")
		return
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	identity, err := s.ensureInstallationIdentity(r.Context())
	if err != nil {
		s.logger.Error("preparar identidade da instalação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	privateKey, err := s.decodeInstallationPrivateKey(identity)
	if err != nil {
		s.logger.Error("decodificar identidade da instalação", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	proof := ed25519.Sign(privateKey, licensing.InstallationActivationMessage(identity.Fingerprint, request.ActivationCode))
	payload := map[string]any{
		"activation_code": request.ActivationCode,
		"name":            "Servidor DMC",
		"public_url":      s.cfg.PublicURL,
		"server_version":  s.version,
		"public_key":      identity.PublicKey,
		"identity_proof":  base64.RawURLEncoding.EncodeToString(proof),
	}
	var portalResponse portalLicenseAPIResponse
	status, portalMessage, err := s.postPortalJSON(r.Context(), "/api/v1/installations/activate", payload, "", &portalResponse)
	if err != nil {
		message := "não foi possível ativar a licença no portal"
		if portalMessage != "" {
			message = portalMessage
		}
		writeError(w, statusOrBadGateway(status), "license_activation_rejected", message)
		return
	}
	if portalResponse.InstallationID == "" || portalResponse.LicenseToken == "" || portalResponse.InstallationCredential == "" {
		writeError(w, http.StatusBadGateway, "invalid_portal_response", "resposta de ativação do portal incompleta")
		return
	}
	publicKey, _ := s.licensePublicKey()
	claims, err := licensing.Verify(portalResponse.LicenseToken, publicKey, time.Now(), licensing.Audience)
	if err != nil {
		s.logger.Error("token de licença inválido na ativação", "error", err)
		writeError(w, http.StatusBadGateway, "invalid_license_token", "o portal retornou um token de licença inválido")
		return
	}
	if claims.InstallationID != portalResponse.InstallationID {
		writeError(w, http.StatusBadGateway, "invalid_license_token", "o token de licença não corresponde à instalação ativada")
		return
	}

	now := time.Now().UnixMilli()
	if err := s.queries.UpsertLicenseState(r.Context(), storegen.UpsertLicenseStateParams{
		InstallationID:         nullString(claims.InstallationID),
		AccountID:              nullString(claims.AccountID),
		LicenseID:              nullString(claims.LicenseID),
		Plan:                   nullString(claims.Plan),
		DeviceLimit:            claims.DeviceLimit,
		LicenseVersion:         claims.LicenseVersion,
		Token:                  nullString(portalResponse.LicenseToken),
		InstallationCredential: nullString(portalResponse.InstallationCredential),
		IssuedAt:               nullInt64(claims.IssuedAt*1000, true),
		ExpiresAt:              nullInt64(claims.ExpiresAt*1000, true),
		LastValidatedAt:        nullInt64(now, true),
		LastRenewalAt:          nullInt64(now, true),
		LastError:              sql.NullString{},
		CreatedAt:              now,
		UpdatedAt:              now,
	}); err != nil {
		s.logger.Error("persistir licença ativada", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	current, _ := currentAuth(r)
	s.audit(r.Context(), nullString(current.User.ID), "license.activated", "installation", claims.InstallationID, map[string]any{
		"plan":            claims.Plan,
		"device_limit":    claims.DeviceLimit,
		"license_version": claims.LicenseVersion,
	}, requestIP(r))
	go func() {
		checkCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := s.performServerUpdateCheck(checkCtx); err != nil {
			s.logger.Warn("verificação de atualização após ativação falhou", "error", err)
		}
	}()
	writeJSON(w, http.StatusCreated, map[string]any{"license_status": s.currentLicenseStatus(r.Context())})
}

func statusOrBadGateway(status int) int {
	if status >= 400 && status < 500 {
		return status
	}
	return http.StatusBadGateway
}

func (s *Server) saveLicenseError(ctx context.Context, state storegen.LicenseState, message string) {
	now := time.Now().UnixMilli()
	params := storegen.UpsertLicenseStateParams{
		InstallationID:         state.InstallationID,
		AccountID:              state.AccountID,
		LicenseID:              state.LicenseID,
		Plan:                   state.Plan,
		DeviceLimit:            state.DeviceLimit,
		LicenseVersion:         state.LicenseVersion,
		Token:                  state.Token,
		InstallationCredential: state.InstallationCredential,
		IssuedAt:               state.IssuedAt,
		ExpiresAt:              state.ExpiresAt,
		LastValidatedAt:        state.LastValidatedAt,
		LastRenewalAt:          state.LastRenewalAt,
		LastError:              nullString(message),
		CreatedAt:              state.CreatedAt,
		UpdatedAt:              now,
	}
	if err := s.queries.UpsertLicenseState(ctx, params); err != nil {
		s.logger.Error("persistir erro de licenciamento", "error", err)
	}
}

func (s *Server) performLicenseRenewal(ctx context.Context, actorUserID sql.NullString, ip string, automatic bool) (licenseStatusResponse, *licenseAPIError) {
	state, err := s.queries.GetLicenseState(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return licenseStatusResponse{}, newLicenseError(http.StatusPreconditionFailed, "license_activation_required", "a instalação ainda não foi ativada")
	}
	if err != nil {
		return licenseStatusResponse{}, newLicenseError(http.StatusInternalServerError, "internal_error", "erro interno")
	}
	credential := nullStringValue(state.InstallationCredential)
	if credential == "" {
		return licenseStatusResponse{}, newLicenseError(http.StatusPreconditionFailed, "license_activation_required", "credencial de licenciamento ausente; reative a instalação")
	}
	publicKey, err := s.licensePublicKey()
	if err != nil {
		return licenseStatusResponse{}, newLicenseError(http.StatusPreconditionFailed, "license_public_key_not_configured", "configure a chave pública de licenciamento do portal")
	}

	deviceCount, countErr := s.queries.CountManagedDevices(ctx)
	if countErr != nil {
		s.logger.Warn("contar dispositivos gerenciados para renovação de licença", "error", countErr)
	}
	payload := map[string]any{"server_version": s.version}
	if countErr == nil {
		payload["device_count"] = deviceCount
	}

	var portalResponse portalLicenseAPIResponse
	status, portalMessage, err := s.postPortalJSON(ctx, "/api/v1/licenses/renew", payload, credential, &portalResponse)
	if err != nil {
		message := "falha de comunicação com o portal de licenciamento"
		if portalMessage != "" {
			message = portalMessage
		}
		s.saveLicenseError(ctx, state, message)
		s.audit(ctx, actorUserID, "license.renewal_failed", "installation", nullStringValue(state.InstallationID), map[string]any{"automatic": automatic, "error": message}, ip)
		return licenseStatusResponse{}, newLicenseError(statusOrBadGateway(status), "license_renewal_rejected", message)
	}
	if portalResponse.LicenseToken == "" {
		s.saveLicenseError(ctx, state, "resposta de renovação incompleta")
		return licenseStatusResponse{}, newLicenseError(http.StatusBadGateway, "invalid_portal_response", "resposta de renovação do portal incompleta")
	}
	claims, err := licensing.Verify(portalResponse.LicenseToken, publicKey, time.Now(), licensing.Audience)
	if err != nil {
		s.saveLicenseError(ctx, state, "token de renovação inválido")
		s.audit(ctx, actorUserID, "license.renewal_failed", "installation", nullStringValue(state.InstallationID), map[string]any{"automatic": automatic, "error": "invalid_token"}, ip)
		return licenseStatusResponse{}, newLicenseError(http.StatusBadGateway, "invalid_license_token", "o portal retornou um token de licença inválido")
	}
	currentClaims := licensing.Claims{LicenseID: nullStringValue(state.LicenseID), InstallationID: nullStringValue(state.InstallationID), LicenseVersion: state.LicenseVersion}
	if !licensing.IsNewerLicense(claims, currentClaims) {
		s.saveLicenseError(ctx, state, "token de renovação não incrementa a versão")
		return licenseStatusResponse{}, newLicenseError(http.StatusConflict, "license_version_not_advanced", "o token renovado não incrementa a versão da licença")
	}

	now := time.Now().UnixMilli()
	params := storegen.UpsertLicenseStateParams{
		InstallationID:         nullString(claims.InstallationID),
		AccountID:              nullString(claims.AccountID),
		LicenseID:              nullString(claims.LicenseID),
		Plan:                   nullString(claims.Plan),
		DeviceLimit:            claims.DeviceLimit,
		LicenseVersion:         claims.LicenseVersion,
		Token:                  nullString(portalResponse.LicenseToken),
		InstallationCredential: state.InstallationCredential,
		IssuedAt:               nullInt64(claims.IssuedAt*1000, true),
		ExpiresAt:              nullInt64(claims.ExpiresAt*1000, true),
		LastValidatedAt:        nullInt64(now, true),
		LastRenewalAt:          nullInt64(now, true),
		LastError:              sql.NullString{},
		CreatedAt:              state.CreatedAt,
		UpdatedAt:              now,
	}
	if err := s.queries.UpsertLicenseState(ctx, params); err != nil {
		return licenseStatusResponse{}, newLicenseError(http.StatusInternalServerError, "internal_error", "erro interno")
	}
	s.audit(ctx, actorUserID, "license.renewed", "installation", claims.InstallationID, map[string]any{
		"automatic":       automatic,
		"license_version": claims.LicenseVersion,
		"device_limit":    claims.DeviceLimit,
	}, ip)
	return s.currentLicenseStatus(ctx), nil
}

func (s *Server) handleGetLicenseStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"license_status": s.currentLicenseStatus(r.Context())})
}

func (s *Server) handleRenewLicense(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.LicensingEnabled {
		writeError(w, http.StatusBadRequest, "licensing_disabled", "o licenciamento comercial está desativado nesta instalação")
		return
	}
	current, _ := currentAuth(r)
	status, renewalErr := s.performLicenseRenewal(r.Context(), nullString(current.User.ID), requestIP(r), false)
	if renewalErr != nil {
		writeError(w, renewalErr.status, renewalErr.code, renewalErr.message)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"license_status": status})
}

func (s *Server) LicenseRenewalLoop(ctx context.Context) {
	if !s.cfg.LicensingEnabled {
		return
	}
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		status := s.currentLicenseStatus(ctx)
		if !status.ActivationRequired && status.RenewalDue {
			if _, renewalErr := s.performLicenseRenewal(ctx, sql.NullString{}, "", true); renewalErr != nil {
				s.logger.Warn("renovação automática de licença falhou", "code", renewalErr.code, "error", renewalErr.message)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) ensureLicenseAllowsApproval(ctx context.Context, queries *storegen.Queries) *licenseAPIError {
	if !s.cfg.LicensingEnabled {
		return nil
	}
	state, err := queries.GetLicenseState(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return newLicenseError(http.StatusPreconditionFailed, "license_activation_required", "ative a licença da instalação antes de aprovar dispositivos")
	}
	if err != nil {
		return newLicenseError(http.StatusInternalServerError, "internal_error", "erro interno")
	}
	claims, err := s.validateStoredLicenseToken(state)
	if err != nil {
		return newLicenseError(http.StatusForbidden, "license_invalid", "a licença local é inválida; renove ou reative a instalação")
	}
	operational := licensing.EvaluateOperationalState(nullInt64Value(state.ExpiresAt)/1000, nullInt64Value(state.LastValidatedAt)/1000, time.Now())
	if !licensing.CanUseCapacity(operational.Status) {
		return newLicenseError(http.StatusForbidden, "license_not_active", "a licença está vencida, revogada ou fora da tolerância offline")
	}
	used, err := queries.CountManagedDevices(ctx)
	if err != nil {
		return newLicenseError(http.StatusInternalServerError, "internal_error", "erro interno")
	}
	if used >= claims.DeviceLimit {
		return newLicenseError(http.StatusConflict, "license_capacity_exceeded", "capacidade licenciada esgotada; remova dispositivos ou amplie a licença")
	}
	return nil
}
