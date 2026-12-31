package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

func createVerifiedAdminSession(t *testing.T, handler http.Handler) *http.Cookie {
	t.Helper()
	bootstrapBody := []byte(`{"username":"admin","email":"admin@example.com","display_name":"Administrador","password":"SenhaForte#2026!"}`)
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/bootstrap/admin", bootstrapBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("bootstrap status=%d body=%s", response.Code, response.Body.String())
	}
	loginBody := []byte(`{"username":"admin","password":"SenhaForte#2026!"}`)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", loginBody, nil, true)
	if response.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", response.Code, response.Body.String())
	}
	cookie := sessionCookie(t, response)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/mfa/setup/start", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("mfa start status=%d body=%s", response.Code, response.Body.String())
	}
	secret, _ := decodeResponse(t, response)["secret"].(string)
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatalf("gerar código TOTP: %v", err)
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/mfa/setup/verify", []byte(`{"code":"`+code+`"}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("mfa verify status=%d body=%s", response.Code, response.Body.String())
	}
	return cookie
}

func TestEnrollmentApprovalAndAgentWebsocket(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"laboratório","expires_in_minutes":60}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar código status=%d body=%s", response.Code, response.Body.String())
	}
	enrollment := decodeResponse(t, response)
	code, _ := enrollment["code"].(string)
	if code == "" {
		t.Fatal("código de ativação ausente")
	}

	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave: %v", err)
	}
	enrollBody, _ := json.Marshal(map[string]string{
		"code":          code,
		"hostname":      "lab-windows",
		"os_type":       "windows",
		"os_version":    "Windows 11",
		"agent_version": "test-enroll",
		"public_key":    base64.RawURLEncoding.EncodeToString(publicKey),
	})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/agents/enroll", enrollBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("enroll status=%d body=%s", response.Code, response.Body.String())
	}
	enrollResult := decodeResponse(t, response)
	deviceID, _ := enrollResult["device_id"].(string)
	if deviceID == "" || enrollResult["status"] != "pending" {
		t.Fatalf("resultado de enrollment inesperado: %#v", enrollResult)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/approve", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("aprovar dispositivo status=%d body=%s", response.Code, response.Body.String())
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cfg := agentcore.Config{
		ServerURL:         httpServer.URL,
		DeviceID:          deviceID,
		PrivateKey:        base64.RawURLEncoding.EncodeToString(privateKey),
		PublicKey:         base64.RawURLEncoding.EncodeToString(publicKey),
		AllowInsecureHTTP: true,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	if err := agentcore.ConnectAndServe(ctx, cfg, agentcore.SystemInfo{Hostname: "lab-windows", OSType: "windows", OSVersion: "Windows 11"}, "test-connect"); err != nil {
		t.Fatalf("conexão do agente: %v", err)
	}

	device, err := storegen.New(db).GetDeviceByID(context.Background(), deviceID)
	if err != nil {
		t.Fatalf("consultar dispositivo: %v", err)
	}
	if device.Status != "online" {
		t.Fatalf("status final do dispositivo=%s", device.Status)
	}
	if !device.AgentVersion.Valid || device.AgentVersion.String != "test-connect" {
		t.Fatalf("agent_version final=%q", device.AgentVersion.String)
	}
	if !device.LastSeenAt.Valid {
		t.Fatal("last_seen_at não foi registrado")
	}
}

func TestReusableEnrollmentCode(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"inválido","max_uses":10001}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("max_uses acima do limite deveria ser rejeitado, status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"implantação em massa","expires_in_minutes":10080,"max_uses":2}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar código reutilizável status=%d body=%s", response.Code, response.Body.String())
	}
	enrollment := decodeResponse(t, response)
	code, _ := enrollment["code"].(string)
	if enrollment["max_uses"].(float64) != 2 {
		t.Fatalf("max_uses retornado incorreto: %#v", enrollment["max_uses"])
	}

	enrollDevice := func(hostname string) *httptest.ResponseRecorder {
		publicKey, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatalf("gerar chave: %v", err)
		}
		body, _ := json.Marshal(map[string]string{
			"code": code, "hostname": hostname, "os_type": "windows", "os_version": "Windows 11",
			"agent_version": "test-enroll", "public_key": base64.RawURLEncoding.EncodeToString(publicKey),
		})
		return performJSONRequest(t, handler, http.MethodPost, "/api/v1/agents/enroll", body, nil, true)
	}

	if response := enrollDevice("computador-1"); response.Code != http.StatusCreated {
		t.Fatalf("primeiro enrollment status=%d body=%s", response.Code, response.Body.String())
	}
	if response := enrollDevice("computador-2"); response.Code != http.StatusCreated {
		t.Fatalf("segundo enrollment status=%d body=%s", response.Code, response.Body.String())
	}
	if response := enrollDevice("computador-3"); response.Code != http.StatusUnauthorized {
		t.Fatalf("terceiro enrollment deveria esgotar o código, status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestEnrollmentCodeManagement(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"gerenciável","expires_in_minutes":60}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar código status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)
	codeID, _ := created["id"].(string)
	code, _ := created["code"].(string)
	if codeID == "" || code == "" {
		t.Fatalf("resposta de criação incompleta: %#v", created)
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/enrollment-codes", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("listar códigos status=%d body=%s", response.Code, response.Body.String())
	}
	list := decodeResponse(t, response)
	codes, _ := list["enrollment_codes"].([]any)
	if len(codes) != 1 {
		t.Fatalf("esperava 1 código, veio %#v", list)
	}
	entry, _ := codes[0].(map[string]any)
	if entry["id"] != codeID {
		t.Fatalf("id listado divergente: %#v", entry)
	}
	if _, exists := entry["code"]; exists {
		t.Fatal("listagem não deve expor o código em texto claro")
	}
	if _, exists := entry["code_hash"]; exists {
		t.Fatal("listagem não deve expor o hash do código")
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes/"+codeID+"/extend", []byte(`{"expires_in_minutes":1}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("extensão abaixo do mínimo deveria ser rejeitada, status=%d body=%s", response.Code, response.Body.String())
	}

	before := time.Now().Add(24 * time.Hour).UnixMilli()
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes/"+codeID+"/extend", []byte(`{"expires_in_minutes":1440}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("estender código status=%d body=%s", response.Code, response.Body.String())
	}
	extended := decodeResponse(t, response)
	expiresAt, _ := extended["expires_at"].(float64)
	if int64(expiresAt) < before {
		t.Fatalf("expires_at estendido inconsistente: %#v", extended)
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/enrollment-codes/"+codeID, nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("revogar código status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/enrollment-codes/"+codeID, nil, cookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("segunda revogação deveria falhar, status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes/"+codeID+"/extend", []byte(`{"expires_in_minutes":60}`), cookie, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("extensão de código revogado deveria falhar, status=%d body=%s", response.Code, response.Body.String())
	}

	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave: %v", err)
	}
	enrollBody, _ := json.Marshal(map[string]string{
		"code": code, "hostname": "lab-revogado", "os_type": "windows", "os_version": "Windows 11",
		"agent_version": "test-enroll", "public_key": base64.RawURLEncoding.EncodeToString(publicKey),
	})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/agents/enroll", enrollBody, nil, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("enrollment com código revogado deveria falhar, status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/enrollment-codes", nil, cookie, true)
	list = decodeResponse(t, response)
	codes, _ = list["enrollment_codes"].([]any)
	entry, _ = codes[0].(map[string]any)
	if _, exists := entry["revoked_at"]; !exists {
		t.Fatalf("código revogado deveria expor revoked_at: %#v", entry)
	}
}
