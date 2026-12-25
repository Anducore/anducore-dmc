package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func getConsentPolicy(t *testing.T, handler interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
}, cookie *http.Cookie, deviceID string) map[string]any {
	t.Helper()
	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/consent-policy", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("buscar política do dispositivo status=%d body=%s", response.Code, response.Body.String())
	}
	return decodeResponse(t, response)["policy"].(map[string]any)
}

func putGroupConsentPolicy(t *testing.T, handler interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
}, cookie *http.Cookie, groupID string, body map[string]any, expectedStatus int) {
	t.Helper()
	payload, _ := json.Marshal(body)
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/device-groups/"+groupID+"/consent-policy", payload, cookie, true)
	if response.Code != expectedStatus {
		t.Fatalf("salvar política do grupo status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDeviceGroupConsentPolicyCRUD(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)
	groupID := createDeviceGroupForRBAC(t, handler, cookie, "Servidores", []string{deviceID})

	// Estado inicial: o grupo herda a política global.
	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/device-groups/"+groupID+"/consent-policy", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("buscar política do grupo status=%d body=%s", response.Code, response.Body.String())
	}
	policy := decodeResponse(t, response)["policy"].(map[string]any)
	if policy["inherited"] != true || policy["override"] != nil {
		t.Fatalf("política inicial do grupo deveria ser herdada: %#v", policy)
	}

	// Validações de entrada.
	putGroupConsentPolicy(t, handler, cookie, groupID, map[string]any{"consent_mode": "secreto"}, http.StatusBadRequest)
	putGroupConsentPolicy(t, handler, cookie, groupID, map[string]any{"consent_mode": "consent", "consent_timeout_seconds": 500}, http.StatusBadRequest)

	// Grava exceção do grupo.
	putGroupConsentPolicy(t, handler, cookie, groupID, map[string]any{"consent_mode": "disabled"}, http.StatusOK)
	policy = decodeResponse(t, performJSONRequest(t, handler, http.MethodGet, "/api/v1/device-groups/"+groupID+"/consent-policy", nil, cookie, false))["policy"].(map[string]any)
	if policy["inherited"] != false || policy["override"].(map[string]any)["consent_mode"] != "disabled" || policy["override"].(map[string]any)["group_name"] != "Servidores" {
		t.Fatalf("exceção do grupo não aplicada: %#v", policy)
	}

	// Membro passa a herdar a política do grupo.
	devicePolicy := getConsentPolicy(t, handler, cookie, deviceID)
	if devicePolicy["source"] != "group" || devicePolicy["inherited"] != true {
		t.Fatalf("dispositivo deveria herdar a política do grupo: %#v", devicePolicy)
	}
	if devicePolicy["effective"].(map[string]any)["consent_mode"] != "disabled" {
		t.Fatalf("modo efetivo do membro inesperado: %#v", devicePolicy)
	}
	if devicePolicy["group"].(map[string]any)["group_name"] != "Servidores" {
		t.Fatalf("grupo vencedor não reportado na política efetiva: %#v", devicePolicy)
	}

	// Remoção restaura a herança global; segunda remoção responde 404.
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/device-groups/"+groupID+"/consent-policy", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("remover política do grupo status=%d body=%s", response.Code, response.Body.String())
	}
	devicePolicy = getConsentPolicy(t, handler, cookie, deviceID)
	if devicePolicy["source"] != "global" || devicePolicy["effective"].(map[string]any)["consent_mode"] != "notify" {
		t.Fatalf("remoção deveria restaurar a herança global: %#v", devicePolicy)
	}
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/device-groups/"+groupID+"/consent-policy", nil, cookie, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("segunda remoção deveria responder 404: status=%d", response.Code)
	}

	// Grupo inexistente.
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/device-groups/grp_inexistente/consent-policy", nil, cookie, false)
	if response.Code != http.StatusNotFound {
		t.Fatalf("grupo inexistente deveria responder 404: status=%d", response.Code)
	}
}

// Precedência dispositivo > grupo > global: a exceção individual decide sozinha
// e, removida, volta a viger a política do grupo.
func TestDeviceConsentPolicyPrecedence(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)
	groupID := createDeviceGroupForRBAC(t, handler, cookie, "Laboratório", []string{deviceID})

	putGroupConsentPolicy(t, handler, cookie, groupID, map[string]any{"consent_mode": "consent", "consent_timeout_seconds": 30}, http.StatusOK)
	devicePolicy := getConsentPolicy(t, handler, cookie, deviceID)
	if devicePolicy["source"] != "group" || devicePolicy["effective"].(map[string]any)["consent_mode"] != "consent" || devicePolicy["effective"].(map[string]any)["consent_timeout_seconds"] != float64(30) {
		t.Fatalf("política do grupo não vigorou no membro: %#v", devicePolicy)
	}

	// Exceção do dispositivo prevalece sobre a do grupo — inclusive para
	// afrouxar (disabled sob consent de grupo).
	deviceBody, _ := json.Marshal(map[string]any{"consent_mode": "disabled"})
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/consent-policy", deviceBody, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar exceção do dispositivo status=%d body=%s", response.Code, response.Body.String())
	}
	devicePolicy = getConsentPolicy(t, handler, cookie, deviceID)
	if devicePolicy["source"] != "device" || devicePolicy["inherited"] != false || devicePolicy["effective"].(map[string]any)["consent_mode"] != "disabled" {
		t.Fatalf("exceção do dispositivo não prevaleceu sobre o grupo: %#v", devicePolicy)
	}

	// Tempo limite nulo na exceção do dispositivo herda o definido pelo grupo.
	deviceBody, _ = json.Marshal(map[string]any{"consent_mode": "consent"})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/consent-policy", deviceBody, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar exceção sem timeout status=%d body=%s", response.Code, response.Body.String())
	}
	devicePolicy = getConsentPolicy(t, handler, cookie, deviceID)
	if devicePolicy["effective"].(map[string]any)["consent_timeout_seconds"] != float64(30) {
		t.Fatalf("timeout nulo deveria herdar o do grupo (30s): %#v", devicePolicy)
	}

	// Removida a exceção individual, a do grupo volta a decidir.
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/devices/"+deviceID+"/consent-policy", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("remover exceção do dispositivo status=%d body=%s", response.Code, response.Body.String())
	}
	devicePolicy = getConsentPolicy(t, handler, cookie, deviceID)
	if devicePolicy["source"] != "group" || devicePolicy["effective"].(map[string]any)["consent_mode"] != "consent" {
		t.Fatalf("política do grupo não retomou a precedência: %#v", devicePolicy)
	}
}

// Com vários grupos portando política, vale o modo mais protetivo do usuário
// local (consent > notify > disabled); em empate, o menor tempo limite definido.
func TestDeviceGroupConsentPolicyMostProtectiveWins(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)
	silentGroup := createDeviceGroupForRBAC(t, handler, cookie, "Unattended", []string{deviceID})
	watchedGroup := createDeviceGroupForRBAC(t, handler, cookie, "Monitorados", []string{deviceID})

	putGroupConsentPolicy(t, handler, cookie, silentGroup, map[string]any{"consent_mode": "disabled"}, http.StatusOK)
	devicePolicy := getConsentPolicy(t, handler, cookie, deviceID)
	if devicePolicy["effective"].(map[string]any)["consent_mode"] != "disabled" {
		t.Fatalf("política única do grupo não aplicada: %#v", devicePolicy)
	}

	// Um segundo grupo mais protetivo prevalece sobre o silencioso.
	putGroupConsentPolicy(t, handler, cookie, watchedGroup, map[string]any{"consent_mode": "consent", "consent_timeout_seconds": 45}, http.StatusOK)
	devicePolicy = getConsentPolicy(t, handler, cookie, deviceID)
	if devicePolicy["source"] != "group" || devicePolicy["effective"].(map[string]any)["consent_mode"] != "consent" || devicePolicy["group"].(map[string]any)["group_name"] != "Monitorados" {
		t.Fatalf("modo mais protetivo deveria vencer: %#v", devicePolicy)
	}

	// Empate de modo entre grupos: menor tempo limite definido decide.
	otherConsentGroup := createDeviceGroupForRBAC(t, handler, cookie, "Restritos", []string{deviceID})
	putGroupConsentPolicy(t, handler, cookie, otherConsentGroup, map[string]any{"consent_mode": "consent", "consent_timeout_seconds": 20}, http.StatusOK)
	devicePolicy = getConsentPolicy(t, handler, cookie, deviceID)
	if devicePolicy["effective"].(map[string]any)["consent_timeout_seconds"] != float64(20) || devicePolicy["group"].(map[string]any)["group_name"] != "Restritos" {
		t.Fatalf("menor tempo limite deveria decidir o empate: %#v", devicePolicy)
	}

	// Afrouxar um grupo não afrouxa o dispositivo enquanto outro grupo
	// mantiver proteção maior.
	putGroupConsentPolicy(t, handler, cookie, otherConsentGroup, map[string]any{"consent_mode": "disabled"}, http.StatusOK)
	devicePolicy = getConsentPolicy(t, handler, cookie, deviceID)
	if devicePolicy["effective"].(map[string]any)["consent_mode"] != "consent" || devicePolicy["group"].(map[string]any)["group_name"] != "Monitorados" {
		t.Fatalf("grupo protetivo restante deveria continuar vencendo: %#v", devicePolicy)
	}
}

func TestDeviceGroupConsentPolicyRequiresAdmin(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumFileOperationsAgentVersion)
	groupID := createDeviceGroupForRBAC(t, handler, adminCookie, "Restrito", []string{deviceID})
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operador-group-consent", "operator")

	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		payload, _ := json.Marshal(map[string]any{"consent_mode": "disabled"})
		response := performJSONRequest(t, handler, method, "/api/v1/device-groups/"+groupID+"/consent-policy", payload, operatorCookie, method != http.MethodGet)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s de operador deveria ser negado: status=%d body=%s", method, response.Code, response.Body.String())
		}
	}
}
