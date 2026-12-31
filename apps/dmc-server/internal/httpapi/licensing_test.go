package httpapi

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/config"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/database"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	"github.com/anducore/anducore-dmc/packages/licensing"
)

type fakeLicensePortal struct {
	server                 *httptest.Server
	privateKey             ed25519.PrivateKey
	publicKey              ed25519.PublicKey
	encodedPublicKey       string
	mu                     sync.Mutex
	installationID         string
	installationCredential string
	licenseVersion         int64
	renewalUnauthorized    bool
	notBeforeOffset        time.Duration
	subscriptionEndsAt     time.Time
}

func newFakeLicensePortal(t *testing.T) *fakeLicensePortal {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	portal := &fakeLicensePortal{
		privateKey:       privateKey,
		publicKey:        publicKey,
		encodedPublicKey: base64.RawURLEncoding.EncodeToString(publicKey),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/installations/activate", portal.handleActivate)
	mux.HandleFunc("/api/v1/licenses/renew", portal.handleRenew)
	portal.server = httptest.NewServer(mux)
	t.Cleanup(portal.server.Close)
	return portal
}

func (p *fakeLicensePortal) issueToken(version int64) (string, error) {
	issuedAt := time.Now().Add(p.notBeforeOffset).Unix()
	return licensing.Sign(licensing.Claims{
		Issuer:         "https://portal.test",
		Subject:        p.installationID,
		Audience:       licensing.Audience,
		IssuedAt:       issuedAt,
		NotBefore:      issuedAt,
		ExpiresAt:      time.Now().Add(p.notBeforeOffset + 7*24*time.Hour).Unix(),
		TokenID:        "tok_test",
		LicenseID:      "lic_test",
		AccountID:      "acc_test",
		InstallationID: p.installationID,
		Plan:               "free",
		DeviceLimit:        5,
		LicenseVersion:     version,
		SubscriptionEndsAt: subscriptionEndsAtUnix(p.subscriptionEndsAt),
	}, p.privateKey, "test-key")
}

func subscriptionEndsAtUnix(endsAt time.Time) int64 {
	if endsAt.IsZero() {
		return 0
	}
	return endsAt.Unix()
}

func (p *fakeLicensePortal) licensePayload(version int64) (map[string]any, error) {
	token, err := p.issueToken(version)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	return map[string]any{
		"installation_id": p.installationID,
		"license_token":   token,
		"license": map[string]any{
			"license_id":      "lic_test",
			"account_id":      "acc_test",
			"installation_id": p.installationID,
			"plan":            "free",
			"device_limit":    int64(5),
			"license_version": version,
			"issued_at":       now.UnixMilli(),
			"expires_at":      now.Add(7 * 24 * time.Hour).UnixMilli(),
		},
	}, nil
}

func writePortalJSON(w http.ResponseWriter, status int, payload map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (p *fakeLicensePortal) handleActivate(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ActivationCode string `json:"activation_code"`
		PublicKey      string `json:"public_key"`
		IdentityProof  string `json:"identity_proof"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writePortalJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_json"})
		return
	}
	if request.ActivationCode != "codigo-valido" {
		writePortalJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_activation_code", "message": "código inválido"})
		return
	}
	publicKey, err := base64.RawURLEncoding.DecodeString(request.PublicKey)
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		writePortalJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_public_key"})
		return
	}
	fingerprintSum := sha256.Sum256(publicKey)
	proof, err := base64.RawURLEncoding.DecodeString(request.IdentityProof)
	if err != nil || !ed25519.Verify(ed25519.PublicKey(publicKey), licensing.InstallationActivationMessage(hex.EncodeToString(fingerprintSum[:]), request.ActivationCode), proof) {
		writePortalJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_identity_proof"})
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.installationID = "ins_portal_test"
	p.installationCredential = "credencial-portal-teste"
	p.licenseVersion = 1
	response, err := p.licensePayload(1)
	if err != nil {
		writePortalJSON(w, http.StatusInternalServerError, map[string]any{"error": "sign_failed"})
		return
	}
	response["installation_credential"] = p.installationCredential
	writePortalJSON(w, http.StatusCreated, response)
}

func (p *fakeLicensePortal) handleRenew(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.renewalUnauthorized || r.Header.Get("Authorization") != "Bearer "+p.installationCredential {
		writePortalJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_installation_credential", "message": "credencial inválida"})
		return
	}
	p.licenseVersion++
	response, err := p.licensePayload(p.licenseVersion)
	if err != nil {
		writePortalJSON(w, http.StatusInternalServerError, map[string]any{"error": "sign_failed"})
		return
	}
	writePortalJSON(w, http.StatusOK, response)
}

func newLicensingTestHandler(t *testing.T) (http.Handler, *fakeLicensePortal) {
	t.Helper()
	portal := newFakeLicensePortal(t)
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("abrir banco em memória: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("aplicar migrações: %v", err)
	}
	cfg := config.Default()
	cfg.LicensingEnabled = true
	cfg.LicensePortalURL = portal.server.URL
	cfg.LicensePublicKey = portal.encodedPublicKey
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	server := NewServer(cfg, logger, db, storegen.New(db), "test-version")
	return server.Handler(), portal
}

func TestLicenseActivationStatusAndManualRenewal(t *testing.T) {
	handler, portal := newLicensingTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/license", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("status inicial status=%d body=%s", response.Code, response.Body.String())
	}
	initial := decodeResponse(t, response)["license_status"].(map[string]any)
	if initial["status"] != "unactivated" || initial["activation_required"] != true {
		t.Fatalf("estado inicial inesperado: %#v", initial)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/license/activate", []byte(`{"activation_code":"codigo-invalido"}`), cookie, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("ativação inválida status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/license/activate", []byte(`{"activation_code":"codigo-valido"}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("ativação status=%d body=%s", response.Code, response.Body.String())
	}
	activated := decodeResponse(t, response)["license_status"].(map[string]any)
	if activated["status"] != "valid" || activated["device_limit"].(float64) != 5 || activated["installation_id"] != "ins_portal_test" {
		t.Fatalf("estado ativado inesperado: %#v", activated)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/license/activate", []byte(`{"activation_code":"codigo-valido"}`), cookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("reativação status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/license/renew", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("renovação status=%d body=%s", response.Code, response.Body.String())
	}
	renewed := decodeResponse(t, response)["license_status"].(map[string]any)
	if renewed["license_version"].(float64) != 2 || renewed["status"] != "valid" {
		t.Fatalf("estado renovado inesperado: %#v", renewed)
	}

	portal.mu.Lock()
	portal.renewalUnauthorized = true
	portal.mu.Unlock()
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/license/renew", nil, cookie, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("renovação rejeitada status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/license", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("status após erro status=%d body=%s", response.Code, response.Body.String())
	}
	withError := decodeResponse(t, response)["license_status"].(map[string]any)
	if withError["last_error"] == "" || withError["license_version"].(float64) != 2 {
		t.Fatalf("erro de renovação não preservou estado válido: %#v", withError)
	}
}

func TestLicenseActivationAcceptsSmallPortalClockSkew(t *testing.T) {
	handler, portal := newLicensingTestHandler(t)
	portal.notBeforeOffset = 30 * time.Second
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/license/activate", []byte(`{"activation_code":"codigo-valido"}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("ativação com pequena diferença de relógio status=%d body=%s", response.Code, response.Body.String())
	}
	activated := decodeResponse(t, response)["license_status"].(map[string]any)
	if activated["status"] != "valid" {
		t.Fatalf("estado ativado inesperado com clock skew: %#v", activated)
	}
}

func TestLicenseStatusReportsSubscriptionEndsAt(t *testing.T) {
	handler, portal := newLicensingTestHandler(t)
	endsAt := time.Now().Add(30 * 24 * time.Hour).Truncate(time.Second)
	portal.subscriptionEndsAt = endsAt
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/license/activate", []byte(`{"activation_code":"codigo-valido"}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("ativação status=%d body=%s", response.Code, response.Body.String())
	}
	activated := decodeResponse(t, response)["license_status"].(map[string]any)
	if activated["subscription_ends_at"].(float64) != float64(endsAt.UnixMilli()) {
		t.Fatalf("subscription_ends_at=%v, esperado %d", activated["subscription_ends_at"], endsAt.UnixMilli())
	}
}

func enrollPendingDeviceForLicenseTest(t *testing.T, handler http.Handler, cookie *http.Cookie, hostname string) string {
	t.Helper()
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"licenca","expires_in_minutes":60}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar código status=%d body=%s", response.Code, response.Body.String())
	}
	code := decodeResponse(t, response)["code"].(string)
	devicePublicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enrollBody, _ := json.Marshal(map[string]string{
		"code": code, "hostname": hostname, "os_type": "windows", "os_version": "Windows 11", "agent_version": "0.1.4",
		"public_key": base64.RawURLEncoding.EncodeToString(devicePublicKey),
	})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/agents/enroll", enrollBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("enroll status=%d body=%s", response.Code, response.Body.String())
	}
	return decodeResponse(t, response)["device_id"].(string)
}

func TestUnactivatedLicenseStatusDoesNotReportNegativeCapacity(t *testing.T) {
	handler, db := newTestHandlerWithoutLicense(t)
	cookie := createVerifiedAdminSession(t, handler)
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO devices (id, name, status, created_at, updated_at) VALUES ('dev_existing', 'Existente', 'offline', ?, ?)`, now, now); err != nil {
		t.Fatalf("inserir dispositivo pré-existente: %v", err)
	}

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/license", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("status não ativado status=%d body=%s", response.Code, response.Body.String())
	}
	status := decodeResponse(t, response)["license_status"].(map[string]any)
	if status["devices_used"].(float64) != 1 || status["devices_available"].(float64) != 0 {
		t.Fatalf("capacidade não ativada inesperada: %#v", status)
	}
}

// newLicensedTestHandler monta um servidor de teste com o licenciamento
// comercial habilitado explicitamente (o padrão do produto é desligado).
func newLicensedTestHandler(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("abrir banco em memória: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("aplicar migrações: %v", err)
	}
	cfg := config.Default()
	cfg.LicensingEnabled = true
	licensePublicKey, _ := testLicenseKeys(t)
	cfg.LicensePublicKey = licensePublicKey
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return NewServer(cfg, logger, db, storegen.New(db), "test-version").Handler(), db
}

func TestLicenseCapacityBlocksApprovalWhenLimitReached(t *testing.T) {
	handler, db := newLicensedTestHandler(t)
	seedTestLicense(t, db, 1)
	cookie := createVerifiedAdminSession(t, handler)
	firstID := enrollPendingDeviceForLicenseTest(t, handler, cookie, "primeiro")
	secondID := enrollPendingDeviceForLicenseTest(t, handler, cookie, "segundo")

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+firstID+"/approve", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("primeira aprovação status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+secondID+"/approve", nil, cookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("segunda aprovação status=%d body=%s", response.Code, response.Body.String())
	}
	if decodeResponse(t, response)["error"].(map[string]any)["code"] != "license_capacity_exceeded" {
		t.Fatalf("erro inesperado de capacidade: %s", response.Body.String())
	}
	var auditCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action='license.approval_blocked'`).Scan(&auditCount); err != nil {
		t.Fatalf("consultar auditoria de bloqueio: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("bloqueio por capacidade não foi auditado, count=%d", auditCount)
	}
}

func TestLicensingDisabledOperatesWithoutActivation(t *testing.T) {
	handler, _ := newTestHandlerWithoutLicense(t)
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/license", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("status com licenciamento desligado status=%d body=%s", response.Code, response.Body.String())
	}
	status := decodeResponse(t, response)["license_status"].(map[string]any)
	if status["status"] != "unmanaged" || status["activation_required"] != false {
		t.Fatalf("estado unmanaged inesperado: %#v", status)
	}

	deviceID := enrollPendingDeviceForLicenseTest(t, handler, cookie, "dispositivo-livre")
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/approve", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("aprovação sem licença status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/license/activate", []byte(`{"activation_code":"codigo"}`), cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "licensing_disabled" {
		t.Fatalf("ativação desligada status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/license/renew", nil, cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "licensing_disabled" {
		t.Fatalf("renovação desligada status=%d body=%s", response.Code, response.Body.String())
	}
}
