package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestUserAdministration(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)

	createBody, _ := json.Marshal(map[string]any{
		"username": "operador1", "email": "operador1@example.com", "display_name": "Operador Um",
		"password": "SenhaForte#2026!", "role": "operator",
	})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/users", createBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar operator status=%d body=%s", response.Code, response.Body.String())
	}
	user := decodeResponse(t, response)["user"].(map[string]any)
	userID, _ := user["id"].(string)
	if userID == "" || user["role"] != "operator" || user["is_active"] != true || user["totp_enabled"] != false {
		t.Fatalf("usuário criado inesperado: %#v", user)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/users", createBody, adminCookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("duplicidade de username status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/users", nil, adminCookie, false)
	if response.Code != http.StatusOK || len(decodeResponse(t, response)["users"].([]any)) != 2 {
		t.Fatalf("listar usuários status=%d body=%s", response.Code, response.Body.String())
	}

	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operador_sem_admin", "operator")
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/users", nil, operatorCookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator listou usuários administrativos status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/users", createBody, operatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator criou usuário administrativo status=%d body=%s", response.Code, response.Body.String())
	}

	updateBody, _ := json.Marshal(map[string]any{
		"email": "operador1@example.com", "display_name": "Operador Um", "role": "viewer", "is_active": true,
	})
	response = performJSONRequest(t, handler, http.MethodPatch, "/api/v1/users/"+userID, updateBody, adminCookie, true)
	if response.Code != http.StatusOK || decodeResponse(t, response)["user"].(map[string]any)["role"] != "viewer" {
		t.Fatalf("atualizar papel status=%d body=%s", response.Code, response.Body.String())
	}

	partialBody, _ := json.Marshal(map[string]any{"role": "operator"})
	response = performJSONRequest(t, handler, http.MethodPatch, "/api/v1/users/"+userID, partialBody, adminCookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("atualização parcial não rejeitada status=%d body=%s", response.Code, response.Body.String())
	}

	passwordBody, _ := json.Marshal(map[string]any{"new_password": "OutraSenhaForte#2026!"})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/users/"+userID+"/password", passwordBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("redefinir senha status=%d body=%s", response.Code, response.Body.String())
	}
	loginBody, _ := json.Marshal(map[string]any{"username": "operador1", "password": "OutraSenhaForte#2026!"})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", loginBody, nil, true)
	if response.Code != http.StatusOK || decodeResponse(t, response)["mfa_setup_required"] != true {
		t.Fatalf("login com senha redefinida status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/users/"+userID+"/mfa/reset", nil, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("redefinir MFA status=%d body=%s", response.Code, response.Body.String())
	}

	updateBody, _ = json.Marshal(map[string]any{
		"email": "operador1@example.com", "display_name": "Operador Um", "role": "viewer", "is_active": false,
	})
	response = performJSONRequest(t, handler, http.MethodPatch, "/api/v1/users/"+userID, updateBody, adminCookie, true)
	if response.Code != http.StatusOK || decodeResponse(t, response)["user"].(map[string]any)["is_active"] != false {
		t.Fatalf("desativar usuário status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", loginBody, nil, true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("login de usuário desativado status=%d body=%s", response.Code, response.Body.String())
	}

	var adminID string
	if err := db.QueryRow("SELECT id FROM users WHERE username = 'admin'").Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	adminUpdateBody, _ := json.Marshal(map[string]any{
		"email": "admin@example.com", "display_name": "Administrador", "role": "viewer", "is_active": true,
	})
	response = performJSONRequest(t, handler, http.MethodPatch, "/api/v1/users/"+adminID, adminUpdateBody, adminCookie, true)
	if response.Code != http.StatusConflict || decodeResponse(t, response)["error"].(map[string]any)["code"] != "self_lockout_rejected" {
		t.Fatalf("rebaixamento do próprio admin status=%d body=%s", response.Code, response.Body.String())
	}
}
