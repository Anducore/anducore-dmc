package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
)

func createDeviceGroupForRBAC(t *testing.T, handler http.Handler, cookie *http.Cookie, name string, deviceIDs []string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"name": name, "description": "grupo de teste RBAC"})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/device-groups", body, cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar grupo %s status=%d body=%s", name, response.Code, response.Body.String())
	}
	groupID := decodeResponse(t, response)["group"].(map[string]any)["id"].(string)
	membersBody, _ := json.Marshal(map[string]any{"device_ids": deviceIDs})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/device-groups/"+groupID+"/members", membersBody, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("associar grupo %s status=%d body=%s", name, response.Code, response.Body.String())
	}
	return groupID
}

func putFileAccessOverride(t *testing.T, handler http.Handler, cookie *http.Cookie, userID, scopeType, scopeID, access string, expectedStatus int) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"user_id": userID, "scope_type": scopeType, "scope_id": scopeID, "access": access})
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/file-access-overrides", body, cookie, true)
	if response.Code != expectedStatus {
		t.Fatalf("salvar override %s/%s/%s status=%d body=%s", userID, scopeType, access, response.Code, response.Body.String())
	}
	if expectedStatus >= 400 {
		return nil
	}
	return decodeResponse(t, response)["override"].(map[string]any)
}

func TestFileAccessOverrideUpsertListAndDelete(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	createVerifiedCopiedUserSession(t, handler, db, "operator_rbac_crud", "operator")
	createVerifiedCopiedUserSession(t, handler, db, "viewer_rbac_crud", "viewer")
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumFileOperationsAgentVersion)
	groupID := createDeviceGroupForRBAC(t, handler, adminCookie, "Controladoria", []string{deviceID})

	putFileAccessOverride(t, handler, adminCookie, "usr_viewer_rbac_crud", "device_group", groupID, "write", http.StatusBadRequest)
	putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_crud", "device_group", "grp_inexistente", "read", http.StatusBadRequest)
	putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_crud", "invalid_scope", groupID, "read", http.StatusBadRequest)

	created := putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_crud", "device_group", groupID, "read", http.StatusCreated)
	overrideID := created["id"].(string)
	if created["username"] != "operator_rbac_crud" || created["scope_name"] != "Controladoria" || created["access"] != "read" {
		t.Fatalf("override criado inesperado: %#v", created)
	}
	updated := putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_crud", "device_group", groupID, "deny", http.StatusOK)
	if updated["id"] != overrideID || updated["access"] != "deny" {
		t.Fatalf("upsert não atualizou a mesma exceção: %#v", updated)
	}

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-access-overrides", nil, adminCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("listar overrides status=%d body=%s", response.Code, response.Body.String())
	}
	overrides := decodeResponse(t, response)["overrides"].([]any)
	if len(overrides) != 1 || overrides[0].(map[string]any)["id"] != overrideID {
		t.Fatalf("overrides listados inesperados: %#v", overrides)
	}

	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_rbac_sem_admin", "operator")
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-access-overrides", nil, operatorCookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator listou overrides administrativos status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/file-access-overrides/"+overrideID, nil, operatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator removeu override administrativo status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/file-access-overrides/"+overrideID, nil, adminCookie, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("remover override status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-access-overrides", nil, adminCookie, false)
	if len(decodeResponse(t, response)["overrides"].([]any)) != 0 {
		t.Fatalf("override permaneceu após remoção: %s", response.Body.String())
	}
}

func TestFileAccessOverridePrecedenceEnforcement(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_rbac_precedence", "operator")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumFileOperationsAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumFileOperationsAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer cancel()
	defer func() {
		cancel()
		select {
		case <-done:
		default:
		}
	}()
	waitForDeviceOnline(t, handler, adminCookie, deviceID)

	root := t.TempDir()
	allowedDir := filepath.Join(root, "dados")
	if err := os.MkdirAll(allowedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	listURL := "/api/v1/devices/" + deviceID + "/files?path=" + url.QueryEscape(allowedDir)
	mkdirBody, _ := json.Marshal(map[string]string{"operation": "mkdir", "path": filepath.Join(allowedDir, "nova-pasta")})

	grantBody, _ := json.Marshal(map[string]any{"role": "operator", "access": "write", "roots": []string{allowedDir}})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/file-access-grants", grantBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar grant base de escrita status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", mkdirBody, operatorCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("grant base não permitiu escrita antes das exceções: status=%d body=%s", response.Code, response.Body.String())
	}

	denyGroupID := createDeviceGroupForRBAC(t, handler, adminCookie, "Controladoria", []string{deviceID})
	writeGroupID := createDeviceGroupForRBAC(t, handler, adminCookie, "Produção", []string{deviceID})
	putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_precedence", "device_group", denyGroupID, "deny", http.StatusCreated)
	putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_precedence", "device_group", writeGroupID, "write", http.StatusCreated)

	response = performJSONRequest(t, handler, http.MethodGet, listURL, nil, operatorCookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("grupo deny não prevaleceu sobre grant base/grupo write na leitura: status=%d body=%s", response.Code, response.Body.String())
	}

	individual := putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_precedence", "device", deviceID, "read", http.StatusCreated)
	response = performJSONRequest(t, handler, http.MethodGet, listURL, nil, operatorCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("exceção individual de leitura não prevaleceu sobre grupo deny: status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", mkdirBody, operatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("exceção individual read não bloqueou escrita herdada: status=%d body=%s", response.Code, response.Body.String())
	}

	putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_precedence", "device", deviceID, "write", http.StatusOK)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", mkdirBody, operatorCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("exceção individual write não prevaleceu sobre grupo deny: status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/file-access-overrides/"+individual["id"].(string), nil, adminCookie, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("remover exceção individual status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, listURL, nil, operatorCookie, false)
	if response.Code != http.StatusForbidden {
		t.Fatalf("remoção da exceção individual não restaurou grupo deny: status=%d body=%s", response.Code, response.Body.String())
	}

	putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_precedence", "device_group", denyGroupID, "write", http.StatusOK)
	response = performJSONRequest(t, handler, http.MethodGet, listURL, nil, operatorCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("quando todos os grupos permitem, acesso do grupo não foi restaurado: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFileAccessOverrideGroupDeletionCascade(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	createVerifiedCopiedUserSession(t, handler, db, "operator_rbac_cascade", "operator")
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumFileOperationsAgentVersion)
	groupID := createDeviceGroupForRBAC(t, handler, adminCookie, "Escopo temporário", []string{deviceID})
	created := putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_cascade", "device_group", groupID, "read", http.StatusCreated)

	response := performJSONRequest(t, handler, http.MethodDelete, "/api/v1/device-groups/"+groupID, nil, adminCookie, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("excluir grupo com override status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/file-access-overrides", nil, adminCookie, false)
	if response.Code != http.StatusOK || len(decodeResponse(t, response)["overrides"].([]any)) != 0 {
		t.Fatalf("override de grupo sobreviveu à exclusão em cascata: status=%d body=%s", response.Code, response.Body.String())
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM file_access_overrides WHERE id = ?", created["id"]).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("linha de override permaneceu no banco após cascata: %d", count)
	}
}

func TestFileAccessOverrideViewerEffectiveReadAfterRoleChange(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	userCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_rbac_rebaixado", "operator")
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumFileOperationsAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, done := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumFileOperationsAgentVersion, agentcore.OperationHandlers{Files: agentcore.NewFileManager()})
	defer cancel()
	defer func() {
		cancel()
		select {
		case <-done:
		default:
		}
	}()
	waitForDeviceOnline(t, handler, adminCookie, deviceID)

	root := t.TempDir()
	putFileAccessOverride(t, handler, adminCookie, "usr_operator_rbac_rebaixado", "device", deviceID, "write", http.StatusCreated)
	firstMkdirBody, _ := json.Marshal(map[string]string{"operation": "mkdir", "path": filepath.Join(root, "como-operator")})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", firstMkdirBody, userCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("operator com override write não criou diretório: status=%d body=%s", response.Code, response.Body.String())
	}

	if _, err := db.Exec("UPDATE users SET role = 'viewer', updated_at = ? WHERE id = ?", time.Now().UnixMilli(), "usr_operator_rbac_rebaixado"); err != nil {
		t.Fatalf("rebaixar usuário de teste para viewer: %v", err)
	}
	listURL := "/api/v1/devices/" + deviceID + "/files?path=" + url.QueryEscape(root)
	response = performJSONRequest(t, handler, http.MethodGet, listURL, nil, userCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("viewer rebaixado não manteve leitura efetiva do override write: status=%d body=%s", response.Code, response.Body.String())
	}
	secondMkdirBody, _ := json.Marshal(map[string]string{"operation": "mkdir", "path": filepath.Join(root, "como-viewer")})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", secondMkdirBody, userCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer rebaixado manteve escrita efetiva indevida: status=%d body=%s", response.Code, response.Body.String())
	}
}
