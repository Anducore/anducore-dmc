package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func putRemoteAccessOverride(t *testing.T, handler http.Handler, cookie *http.Cookie, userID, scopeType, scopeID, permission, access string, expectedStatus int) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"user_id": userID, "scope_type": scopeType, "scope_id": scopeID, "permission": permission, "access": access})
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/remote-access-overrides", body, cookie, true)
	if response.Code != expectedStatus {
		t.Fatalf("salvar override remoto %s/%s/%s status=%d body=%s", userID, scopeType, access, response.Code, response.Body.String())
	}
	if expectedStatus >= 400 {
		return nil
	}
	return decodeResponse(t, response)["override"].(map[string]any)
}

func commandProbeStatus(t *testing.T, handler http.Handler, cookie *http.Cookie, deviceID string) (int, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"shell": "powershell", "command": "Get-Location", "timeout_seconds": 1})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/commands", body, cookie, true)
	return response.Code, response.Body.String()
}

func TestRemoteAccessRBACPrecedenceEnforcement(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_remote_rbac", "operator")
	createVerifiedCopiedUserSession(t, handler, db, "viewer_remote_rbac", "viewer")
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumTerminalAgentVersion)

	status, body := commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusForbidden || !json.Valid([]byte(body)) {
		t.Fatalf("operator sem concessão não recebeu 403 JSON: status=%d body=%s", status, body)
	}

	grantBody, _ := json.Marshal(map[string]any{"role": "operator", "permission": "command"})
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/remote-access-grants", grantBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar concessão base de comando status=%d body=%s", response.Code, response.Body.String())
	}
	status, body = commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusConflict {
		t.Fatalf("concessão base não passou na autorização (esperava offline 409): status=%d body=%s", status, body)
	}

	denyGroupID := createDeviceGroupForRBAC(t, handler, adminCookie, "Negar comandos", []string{deviceID})
	allowGroupID := createDeviceGroupForRBAC(t, handler, adminCookie, "Permitir comandos", []string{deviceID})
	putRemoteAccessOverride(t, handler, adminCookie, "usr_operator_remote_rbac", "device_group", denyGroupID, "command", "deny", http.StatusCreated)
	putRemoteAccessOverride(t, handler, adminCookie, "usr_operator_remote_rbac", "device_group", allowGroupID, "command", "allow", http.StatusCreated)
	status, body = commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusForbidden {
		t.Fatalf("deny de grupo não venceu allow de grupo/grant base: status=%d body=%s", status, body)
	}

	individual := putRemoteAccessOverride(t, handler, adminCookie, "usr_operator_remote_rbac", "device", deviceID, "command", "allow", http.StatusCreated)
	status, body = commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusConflict {
		t.Fatalf("exceção individual allow não prevaleceu sobre grupo deny: status=%d body=%s", status, body)
	}
	putRemoteAccessOverride(t, handler, adminCookie, "usr_operator_remote_rbac", "device", deviceID, "command", "deny", http.StatusOK)
	status, body = commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusForbidden {
		t.Fatalf("exceção individual deny não bloqueou comando: status=%d body=%s", status, body)
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/remote-access-overrides/"+individual["id"].(string), nil, adminCookie, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("remover exceção individual status=%d body=%s", response.Code, response.Body.String())
	}
	status, body = commandProbeStatus(t, handler, operatorCookie, deviceID)
	if status != http.StatusForbidden {
		t.Fatalf("remoção da exceção individual não restaurou deny de grupo: status=%d body=%s", status, body)
	}

	// A concessão de comando não habilita terminal: são permissões separadas.
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/remote-access", nil, operatorCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("consultar acesso efetivo status=%d body=%s", response.Code, response.Body.String())
	}
	access := decodeResponse(t, response)["access"].(map[string]any)
	if access["terminal"].(map[string]any)["allowed"].(bool) {
		t.Fatalf("terminal foi permitido por concessão/exceção de command: %#v", access)
	}

	// Viewer é somente leitura operacional e não pode receber controle remoto.
	putRemoteAccessOverride(t, handler, adminCookie, "usr_viewer_remote_rbac", "device", deviceID, "command", "allow", http.StatusBadRequest)
}

func TestRemoteAccessOverrideCRUDAndAdminOnly(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_remote_crud", "operator")
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumTerminalAgentVersion)
	groupID := createDeviceGroupForRBAC(t, handler, adminCookie, "Suporte", []string{deviceID})

	putRemoteAccessOverride(t, handler, adminCookie, "usr_operator_remote_crud", "invalid_scope", groupID, "terminal", "allow", http.StatusBadRequest)
	putRemoteAccessOverride(t, handler, adminCookie, "usr_operator_remote_crud", "device_group", groupID, "invalid", "allow", http.StatusBadRequest)
	created := putRemoteAccessOverride(t, handler, adminCookie, "usr_operator_remote_crud", "device_group", groupID, "terminal", "allow", http.StatusCreated)
	if created["permission"] != "terminal" || created["scope_name"] != "Suporte" {
		t.Fatalf("override remoto criado inesperado: %#v", created)
	}
	updated := putRemoteAccessOverride(t, handler, adminCookie, "usr_operator_remote_crud", "device_group", groupID, "terminal", "deny", http.StatusOK)
	if updated["id"] != created["id"] || updated["access"] != "deny" {
		t.Fatalf("upsert remoto não atualizou a mesma exceção: %#v", updated)
	}

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/remote-access-overrides", nil, adminCookie, false)
	if response.Code != http.StatusOK || len(decodeResponse(t, response)["overrides"].([]any)) != 1 {
		t.Fatalf("listar overrides remotos status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/remote-access-overrides", nil, operatorCookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator listou overrides administrativos status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/remote-access-overrides/"+created["id"].(string), nil, adminCookie, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("remover override remoto status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestRemoteAccessGrantCRUD(t *testing.T) {
	handler, _ := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumTerminalAgentVersion)

	body, _ := json.Marshal(map[string]any{"role": "viewer", "permission": "terminal"})
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/remote-access-grants", body, adminCookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("grant para viewer aceito indevidamente status=%d body=%s", response.Code, response.Body.String())
	}
	body, _ = json.Marshal(map[string]any{"role": "operator", "permission": "terminal"})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/remote-access-grants", body, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar grant remoto status=%d body=%s", response.Code, response.Body.String())
	}
	grant := decodeResponse(t, response)["grant"].(map[string]any)
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/remote-access-grants", body, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("grant idempotente status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/remote-access-grants", nil, adminCookie, false)
	if response.Code != http.StatusOK || len(decodeResponse(t, response)["grants"].([]any)) != 1 {
		t.Fatalf("listar grants remotos status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/remote-access-grants/"+grant["id"].(string), nil, adminCookie, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("remover grant remoto status=%d body=%s", response.Code, response.Body.String())
	}
}
