package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

// setGlobalConsentPolicy fixa o modo de consentimento global do servidor em
// testes que exercitam pipelines em agentes antigos: desde a 0.8.4 o padrão de
// fábrica é notify, que exige agente 0.2.24 ou superior.
func setGlobalConsentPolicy(t *testing.T, handler http.Handler, cookie *http.Cookie, mode string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"remote_access_consent_mode": mode})
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/server-settings", body, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("fixar política global %s status=%d body=%s", mode, response.Code, response.Body.String())
	}
}

func TestDeviceConsentPolicyCRUD(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)

	// Estado inicial: herda a política global (indicação local por padrão).
	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/consent-policy", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("buscar política padrão status=%d body=%s", response.Code, response.Body.String())
	}
	body := decodeResponse(t, response)
	policy := body["policy"].(map[string]any)
	if policy["inherited"] != true || policy["source"] != "global" {
		t.Fatalf("política inicial deveria ser herdada da global: %#v", policy)
	}
	if policy["effective"].(map[string]any)["consent_mode"] != "notify" {
		t.Fatalf("modo efetivo inicial inesperado: %#v", policy)
	}

	// Validações de entrada.
	invalid, _ := json.Marshal(map[string]any{"consent_mode": "bloquear-tudo"})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/consent-policy", invalid, cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "invalid_consent_mode" {
		t.Fatalf("modo inválido aceito: status=%d body=%s", response.Code, response.Body.String())
	}
	invalidTimeout, _ := json.Marshal(map[string]any{"consent_mode": "consent", "consent_timeout_seconds": 5})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/consent-policy", invalidTimeout, cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "invalid_consent_timeout" {
		t.Fatalf("tempo limite inválido aceito: status=%d body=%s", response.Code, response.Body.String())
	}

	// Grava exceção exigindo consentimento sem tempo limite próprio (herda global).
	valid, _ := json.Marshal(map[string]any{"consent_mode": "consent"})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/consent-policy", valid, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar exceção status=%d body=%s", response.Code, response.Body.String())
	}
	policy = decodeResponse(t, response)["policy"].(map[string]any)
	if policy["inherited"] != false || policy["effective"].(map[string]any)["consent_mode"] != "consent" {
		t.Fatalf("exceção não aplicada: %#v", policy)
	}
	if policy["effective"].(map[string]any)["consent_timeout_seconds"] != float64(60) {
		t.Fatalf("tempo limite deveria herdar o global de 60s: %#v", policy)
	}

	// Tempo limite próprio na exceção.
	withTimeout, _ := json.Marshal(map[string]any{"consent_mode": "consent", "consent_timeout_seconds": 30})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/consent-policy", withTimeout, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar exceção com tempo limite status=%d body=%s", response.Code, response.Body.String())
	}
	policy = decodeResponse(t, response)["policy"].(map[string]any)
	if policy["effective"].(map[string]any)["consent_timeout_seconds"] != float64(30) {
		t.Fatalf("tempo limite próprio não vigorou: %#v", policy)
	}

	// Exceção para máquina não supervisionada: desativada mesmo com global mais restritiva.
	unattended, _ := json.Marshal(map[string]any{"consent_mode": "disabled"})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/consent-policy", unattended, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar exceção desativada status=%d body=%s", response.Code, response.Body.String())
	}
	policy = decodeResponse(t, response)["policy"].(map[string]any)
	if policy["effective"].(map[string]any)["consent_mode"] != "disabled" {
		t.Fatalf("exceção desativada não vigorou: %#v", policy)
	}

	// Remoção retorna à herança; segunda remoção responde 404.
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/devices/"+deviceID+"/consent-policy", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("remover exceção status=%d body=%s", response.Code, response.Body.String())
	}
	policy = decodeResponse(t, response)["policy"].(map[string]any)
	if policy["inherited"] != true {
		t.Fatalf("remoção não restaurou herança: %#v", policy)
	}
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/devices/"+deviceID+"/consent-policy", nil, cookie, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("segunda remoção deveria responder 404: status=%d", response.Code)
	}

	// Dispositivo inexistente.
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/inexistente/consent-policy", nil, cookie, false)
	if response.Code != http.StatusNotFound {
		t.Fatalf("dispositivo inexistente deveria responder 404: status=%d", response.Code)
	}
}

func TestDeviceConsentPolicyRequiresAdmin(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumFileOperationsAgentVersion)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operador-consent", "operator")

	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		payload, _ := json.Marshal(map[string]any{"consent_mode": "disabled"})
		response := performJSONRequest(t, handler, method, "/api/v1/devices/"+deviceID+"/consent-policy", payload, operatorCookie, method != http.MethodGet)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s de operador deveria ser negado: status=%d body=%s", method, response.Code, response.Body.String())
		}
	}
}
