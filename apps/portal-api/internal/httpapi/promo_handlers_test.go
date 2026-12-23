package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
)

// promoAdminSession cria operador interno com MFA verificado.
func promoAdminSession(t *testing.T, handler http.Handler, memoryStore *store.Memory, role string) (*http.Cookie, string) {
	t.Helper()
	createInternalUserForTest(t, memoryStore, "promo-"+role+"@anducore.com", role)
	return loginInternalUserWithMFA(t, handler, "promo-"+role+"@anducore.com")
}

// promoCustomerSession cria conta comercial com sessão MFA verificada e uma
// instalação ativa, direto no store de memória.
func promoCustomerSession(t *testing.T, memoryStore *store.Memory) (*http.Cookie, string, string) {
	t.Helper()
	ctx := t.Context()
	now := time.Now().UnixMilli()
	if err := memoryStore.CreateAccount(ctx, store.Account{
		ID: "acc_promo", Email: "promo@empresa.com", DisplayName: "Cliente Promo",
		IsActive: 1, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("criar conta: %v", err)
	}
	if err := memoryStore.CreateInstallation(ctx, store.Installation{
		ID: "ins_promo", AccountID: "acc_promo", Name: "Servidor Promo",
		PublicKey: "k", Fingerprint: "fp", CredentialHash: "h",
		Plan: "free", DeviceLimit: 5, Status: "active",
		ActivatedAt: now, LastSeenAt: now, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("criar instalação: %v", err)
	}
	token, err := portalauth.NewToken()
	if err != nil {
		t.Fatalf("gerar token: %v", err)
	}
	if err := memoryStore.CreateSession(ctx, store.Session{
		ID: "ses_promo", AccountID: "acc_promo", TokenHash: portalauth.HashToken(token),
		MfaVerified: 1, ExpiresAt: now + time.Hour.Milliseconds(), CreatedAt: now, LastUsedAt: now,
	}); err != nil {
		t.Fatalf("criar sessão: %v", err)
	}
	return &http.Cookie{Name: sessionCookieName, Value: token}, "acc_promo", "ins_promo"
}

func createPromoKeyForTest(t *testing.T, handler http.Handler, adminCookie *http.Cookie, adminSecret string, overrides map[string]any) (string, map[string]any) {
	t.Helper()
	code, err := totp.GenerateCode(adminSecret, time.Now())
	if err != nil {
		t.Fatalf("gerar TOTP: %v", err)
	}
	payload := map[string]any{
		"product_code": "pack10", "unit_quantity": 2, "grant_days": 90,
		"redeem_in_days": 30, "count": 1, "label": "campanha teste",
		"reason": "campanha de lançamento", "totp_code": code,
	}
	for key, value := range overrides {
		payload[key] = value
	}
	body, _ := json.Marshal(payload)
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/promo-keys", body, adminCookie, nil)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar chave promocional status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	codes, _ := decoded["codes"].([]any)
	if len(codes) == 0 {
		t.Fatalf("lote deveria ter ao menos 1 chave: %v", decoded)
	}
	return codes[0].(string), decoded
}

func TestPromoKeyCreateAndRedeemFlow(t *testing.T) {
	handler, _, _, memoryStore := newPortalTestHandlerWithStore(t)
	adminCookie, adminSecret := promoAdminSession(t, handler, memoryStore, "operator")
	customerCookie, _, installationID := promoCustomerSession(t, memoryStore)

	code, _ := createPromoKeyForTest(t, handler, adminCookie, adminSecret, nil)

	// Resgate na conta comercial, escolhendo a instalação.
	body, _ := json.Marshal(map[string]any{"code": code, "installation_id": installationID})
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/promo-keys/redeem", body, customerCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("resgate status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	if capacity, _ := decoded["capacity"].(float64); capacity != 20 {
		t.Fatalf("capacidade esperada 20 (pack10 x2), obtive %v", decoded["capacity"])
	}

	// Concessão contribui na capacidade comercial da instalação.
	grants, err := memoryStore.ListInstallationPromoGrants(t.Context(), installationID, time.Now().UnixMilli())
	if err != nil || len(grants) != 1 || grants[0].Capacity != 20 {
		t.Fatalf("concessão não registrada corretamente: %v %v", grants, err)
	}

	// Listagem do cliente mostra o benefício e a validade.
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/promo-grants", nil, customerCookie, nil)
	decoded = portalDecode(t, response)
	items, _ := decoded["grants"].([]any)
	if len(items) != 1 {
		t.Fatalf("esperava 1 concessão na conta: %v", decoded)
	}
	grant, _ := items[0].(map[string]any)
	if grant["status"] != "active" || grant["benefit"] != "Pacote 10" || grant["installation_name"] != "Servidor Promo" {
		t.Fatalf("concessão exibida incorretamente: %v", grant)
	}

	// Segunda tentativa com a mesma chave ⇒ uso único.
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/promo-keys/redeem", body, customerCookie, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("segundo resgate deveria falhar, obtive %d", response.Code)
	}
}

func TestAdminPromoKeyGuards(t *testing.T) {
	handler, _, _, memoryStore := newPortalTestHandlerWithStore(t)

	// Papel viewer não cria concessões.
	viewerCookie, viewerSecret := promoAdminSession(t, handler, memoryStore, "viewer")
	viewerCode, _ := totp.GenerateCode(viewerSecret, time.Now())
	body, _ := json.Marshal(map[string]any{
		"product_code": "device", "unit_quantity": 1, "grant_days": 30, "redeem_in_days": 30,
		"reason": "teste", "totp_code": viewerCode,
	})
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/promo-keys", body, viewerCookie, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer deveria receber 403, obtive %d", response.Code)
	}

	adminCookie, adminSecret := promoAdminSession(t, handler, memoryStore, "operator")

	// Sem motivo ⇒ 400.
	code, _ := totp.GenerateCode(adminSecret, time.Now())
	body, _ = json.Marshal(map[string]any{"product_code": "device", "unit_quantity": 1, "grant_days": 30, "redeem_in_days": 30, "reason": "", "totp_code": code})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/promo-keys", body, adminCookie, nil)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("sem motivo deveria receber 400, obtive %d", response.Code)
	}

	// TOTP inválido ⇒ 401.
	body, _ = json.Marshal(map[string]any{"product_code": "device", "unit_quantity": 1, "grant_days": 30, "redeem_in_days": 30, "reason": "campanha", "totp_code": "000000"})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/promo-keys", body, adminCookie, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("TOTP inválido deveria receber 401, obtive %d", response.Code)
	}

	// Produto inexistente ⇒ 400.
	code, _ = totp.GenerateCode(adminSecret, time.Now())
	body, _ = json.Marshal(map[string]any{"product_code": "pack5000", "unit_quantity": 1, "grant_days": 30, "redeem_in_days": 30, "reason": "campanha", "totp_code": code})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/promo-keys", body, adminCookie, nil)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("produto inválido deveria receber 400, obtive %d", response.Code)
	}
}

func TestPromoKeyBatchAndUnlimited(t *testing.T) {
	handler, _, _, memoryStore := newPortalTestHandlerWithStore(t)
	adminCookie, adminSecret := promoAdminSession(t, handler, memoryStore, "operator")

	_, decoded := createPromoKeyForTest(t, handler, adminCookie, adminSecret, map[string]any{
		"product_code": "unlimited", "unit_quantity": 999, "count": 3,
	})
	codes, _ := decoded["codes"].([]any)
	if len(codes) != 3 {
		t.Fatalf("lote deveria ter 3 chaves: %v", decoded)
	}
	// Ilimitado força quantidade unitária por concessão.
	keys, _ := decoded["keys"].([]any)
	first, _ := keys[0].(map[string]any)
	if first["unit_quantity"] != float64(1) {
		t.Fatalf("concessão ilimitada deveria forçar unit_quantity=1: %v", first)
	}
}

func TestPromoKeyRevoke(t *testing.T) {
	handler, _, _, memoryStore := newPortalTestHandlerWithStore(t)
	adminCookie, adminSecret := promoAdminSession(t, handler, memoryStore, "operator")
	customerCookie, _, installationID := promoCustomerSession(t, memoryStore)

	code, created := createPromoKeyForTest(t, handler, adminCookie, adminSecret, nil)
	keys, _ := created["keys"].([]any)
	keyID := keys[0].(map[string]any)["id"].(string)

	totpCode, _ := totp.GenerateCode(adminSecret, time.Now())
	body, _ := json.Marshal(map[string]any{"reason": "campanha cancelada", "totp_code": totpCode})
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/promo-keys/"+keyID+"/revoke", body, adminCookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("revogação status=%d body=%s", response.Code, response.Body.String())
	}

	// Chave revogada não resgata.
	body, _ = json.Marshal(map[string]any{"code": code, "installation_id": installationID})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/promo-keys/redeem", body, customerCookie, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("resgate de chave revogada deveria falhar, obtive %d", response.Code)
	}

	// Listagem interna mostra estado revogado.
	response = portalJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/promo-keys", nil, adminCookie, nil)
	items, _ := portalDecode(t, response)["keys"].([]any)
	if len(items) == 0 || items[0].(map[string]any)["status"] != "revoked" {
		t.Fatalf("estado revogado não refletido: %v", items)
	}
}

func TestPromoRedeemInvalidScenarios(t *testing.T) {
	handler, _, _, memoryStore := newPortalTestHandlerWithStore(t)
	customerCookie, _, installationID := promoCustomerSession(t, memoryStore)

	// Código desconhecido ⇒ 401.
	body, _ := json.Marshal(map[string]any{"code": "inexistente", "installation_id": installationID})
	response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/promo-keys/redeem", body, customerCookie, nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("código desconhecido deveria dar 401, obtive %d", response.Code)
	}

	// Instalação de outra conta ⇒ 404.
	adminCookie, adminSecret := promoAdminSession(t, handler, memoryStore, "operator")
	code, _ := createPromoKeyForTest(t, handler, adminCookie, adminSecret, nil)
	body, _ = json.Marshal(map[string]any{"code": code, "installation_id": "ins_inexistente"})
	response = portalJSONRequest(t, handler, http.MethodPost, "/api/v1/promo-keys/redeem", body, customerCookie, nil)
	if response.Code != http.StatusNotFound {
		t.Fatalf("instalação alheia deveria dar 404, obtive %d", response.Code)
	}
}

func TestPromoRedeemRateLimit(t *testing.T) {
	handler, _, _, memoryStore := newPortalTestHandlerWithStore(t)
	customerCookie, _, installationID := promoCustomerSession(t, memoryStore)
	body, _ := json.Marshal(map[string]any{"code": "qualquer", "installation_id": installationID})
	var last int
	for index := 0; index < promoRedeemMaxPerAccountPerHour+1; index++ {
		response := portalJSONRequest(t, handler, http.MethodPost, "/api/v1/promo-keys/redeem", body, customerCookie, nil)
		last = response.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("esperava 429 após excesso de tentativas, obtive %d", last)
	}
}
