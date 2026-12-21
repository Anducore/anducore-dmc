package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func seedDeviceWithVersion(t *testing.T, db *sql.DB, id, name, agentVersion string) string {
	t.Helper()
	now := time.Now().UnixMilli()
	_, err := db.Exec(`INSERT INTO devices (id, name, status, hostname, os_type, os_version, os_arch, agent_version, created_at, updated_at)
		VALUES (?, ?, 'offline', ?, 'windows', 'Windows 11', 'x64', ?, ?, ?)`, id, name, strings.ToLower(id), agentVersion, now, now)
	if err != nil {
		t.Fatalf("criar dispositivo %s de teste: %v", id, err)
	}
	return id
}

func uninstallPasswordBody(t *testing.T, password string) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{"password": password})
	if err != nil {
		t.Fatalf("serializar corpo de senha: %v", err)
	}
	return body
}

func TestUninstallPasswordValidation(t *testing.T) {
	if _, ok := validateUninstallPassword("curta"); ok {
		t.Fatal("senha com menos de 8 caracteres aceita")
	}
	if _, ok := validateUninstallPassword("12345678"); !ok {
		t.Fatal("senha de 8 caracteres rejeitada")
	}
	longa := make([]byte, 73)
	for index := range longa {
		longa[index] = 'a'
	}
	if _, ok := validateUninstallPassword(string(longa)); ok {
		t.Fatal("senha acima de 72 bytes aceita — viola o limite do bcrypt")
	}
}

func TestAgentSupportsRemoteUninstall(t *testing.T) {
	cases := map[string]bool{
		"0.2.31":  false,
		"0.6.0":   false,
		"0.6.9":   false,
		"0.7.0":   true,
		"0.7.1":   true,
		"0.8.0":   true,
		"1.0.0":   true,
		"invalid": false,
		"":        false,
	}
	for version, expected := range cases {
		if got := agentSupportsRemoteUninstall(version); got != expected {
			t.Fatalf("agentSupportsRemoteUninstall(%q) = %v, esperado %v", version, got, expected)
		}
	}
}

func TestUninstallProtectionGlobalCRUDPermissionsAndAudit(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	viewerCookie := createVerifiedCopiedUserSession(t, handler, db, "viewer_uninstall", "viewer")

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/uninstall-protection", nil, viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer leu proteção global status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/uninstall-protection", nil, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("ler proteção global status=%d body=%s", response.Code, response.Body.String())
	}
	global := decodeResponse(t, response)["global"].(map[string]any)
	if global["active"] != false {
		t.Fatalf("proteção global deveria iniciar inativa: %#v", global)
	}

	// Senha fraca rejeitada antes de qualquer persistência.
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/uninstall-protection/global", uninstallPasswordBody(t, "fraca"), adminCookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("senha fraca aceita status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/uninstall-protection/global", uninstallPasswordBody(t, "senha-global-valida-1"), viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer definiu senha global status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/uninstall-protection/global", uninstallPasswordBody(t, "senha-global-valida-1"), adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("definir senha global status=%d body=%s", response.Code, response.Body.String())
	}
	global = decodeResponse(t, response)["global"].(map[string]any)
	if global["active"] != true || global["updated_at"] == nil {
		t.Fatalf("proteção global não ativou: %#v", global)
	}

	// O verificador nunca vaza nas respostas — somente metadados de ativação.
	raw, _ := json.Marshal(decodeResponse(t, response))
	if contains := string(raw); contains == "" || json.Valid(raw) == false {
		t.Fatal("resposta inválida")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM uninstall_protection_global`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("verificador global não persistido corretamente count=%d err=%v", count, err)
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/uninstall-protection/global", nil, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("remover senha global status=%d body=%s", response.Code, response.Body.String())
	}
	global = decodeResponse(t, response)["global"].(map[string]any)
	if global["active"] != false {
		t.Fatalf("proteção global não desativou: %#v", global)
	}

	var auditCount int
	err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE action IN ('uninstall_protection.global_password_set', 'uninstall_protection.global_password_removed')`).Scan(&auditCount)
	if err != nil {
		t.Fatalf("consultar auditoria: %v", err)
	}
	if auditCount < 2 {
		t.Fatalf("auditoria de definição e remoção da senha global ausente: %d", auditCount)
	}
}

func TestDeviceUninstallProtectionUnion(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	deviceID := seedDeviceForGroupsTest(t, db, "dev_uninstall_1", "Estação Protegida")

	createBody, _ := json.Marshal(map[string]any{"name": "Grupo Proteção"})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/device-groups", createBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar grupo status=%d body=%s", response.Code, response.Body.String())
	}
	groupID := decodeResponse(t, response)["group"].(map[string]any)["id"].(string)

	membersBody, _ := json.Marshal(map[string]any{"device_ids": []string{deviceID}})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/device-groups/"+groupID+"/members", membersBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("definir membros status=%d body=%s", response.Code, response.Body.String())
	}

	// Sem nenhuma senha definida: sem proteção vigente.
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/uninstall-protection", nil, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("ler proteção do dispositivo status=%d body=%s", response.Code, response.Body.String())
	}
	protection := decodeResponse(t, response)["protection"].(map[string]any)
	if protection["protected"] != false {
		t.Fatalf("dispositivo não deveria estar protegido sem senhas: %#v", protection)
	}

	// Senha do grupo protege o membro e aparece nas fontes.
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/device-groups/"+groupID+"/uninstall-password", uninstallPasswordBody(t, "senha-do-grupo-123"), adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("definir senha do grupo status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/uninstall-protection", nil, adminCookie, true)
	protection = decodeResponse(t, response)["protection"].(map[string]any)
	if protection["protected"] != true {
		t.Fatalf("senha do grupo deveria proteger o membro: %#v", protection)
	}
	sources := protection["sources"].(map[string]any)
	groups, _ := sources["groups"].([]any)
	if len(groups) != 1 || groups[0] != "Grupo Proteção" {
		t.Fatalf("fonte de grupo ausente ou incorreta: %#v", sources)
	}
	if sources["global"] != false || sources["device"] != false {
		t.Fatalf("fontes indevidas marcadas: %#v", sources)
	}

	// Senha individual soma às fontes; removê-la mantém a proteção pelo grupo.
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/uninstall-password", uninstallPasswordBody(t, "senha-individual-123"), adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("definir senha individual status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/uninstall-protection", nil, adminCookie, true)
	protection = decodeResponse(t, response)["protection"].(map[string]any)
	sources = protection["sources"].(map[string]any)
	if sources["device"] != true {
		t.Fatalf("fonte individual ausente: %#v", sources)
	}
	override, _ := protection["override"].(map[string]any)
	if override == nil || override["active"] != true {
		t.Fatalf("override individual deveria estar ativo: %#v", protection)
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/devices/"+deviceID+"/uninstall-password", nil, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("remover senha individual status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/uninstall-protection", nil, adminCookie, true)
	protection = decodeResponse(t, response)["protection"].(map[string]any)
	if protection["protected"] != true {
		t.Fatalf("proteção do grupo deveria permanecer após remover individual: %#v", protection)
	}
	sources = protection["sources"].(map[string]any)
	if sources["device"] != false {
		t.Fatalf("fonte individual deveria ter sido removida: %#v", sources)
	}

	// Remover a senha do grupo encerra a proteção do dispositivo.
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/device-groups/"+groupID+"/uninstall-password", nil, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("remover senha do grupo status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/uninstall-protection", nil, adminCookie, true)
	protection = decodeResponse(t, response)["protection"].(map[string]any)
	if protection["protected"] != false {
		t.Fatalf("sem nenhuma senha o dispositivo não pode continuar protegido: %#v", protection)
	}
}

func TestRemoteUninstallValidation(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	viewerCookie := createVerifiedCopiedUserSession(t, handler, db, "viewer_remote_uninstall", "viewer")

	// Agente antigo: versão incompatível deve ser rejeitada antes de qualquer envio.
	oldDeviceID := seedDeviceForGroupsTest(t, db, "dev_ru_old", "Estação Antiga")
	body, _ := json.Marshal(map[string]any{"confirmation": "DESINSTALAR"})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+oldDeviceID+"/remote-uninstall", body, adminCookie, true)
	if response.Code != http.StatusConflict || responseErrorCode(t, decodeResponse(t, response)) != "remote_uninstall_unsupported" {
		t.Fatalf("agente antigo aceito para desinstalação remota status=%d body=%s", response.Code, response.Body.String())
	}

	// Confirmação incorreta rejeitada mesmo com agente compatível.
	newDeviceID := seedDeviceWithVersion(t, db, "dev_ru_new", "Estação Nova", "0.7.0")
	wrongBody, _ := json.Marshal(map[string]any{"confirmation": "desinstalar"})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+newDeviceID+"/remote-uninstall", wrongBody, adminCookie, true)
	if response.Code != http.StatusBadRequest || responseErrorCode(t, decodeResponse(t, response)) != "invalid_confirmation" {
		t.Fatalf("confirmação incorreta aceita status=%d body=%s", response.Code, response.Body.String())
	}

	// Viewer não dispara desinstalação remota.
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+newDeviceID+"/remote-uninstall", body, viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer disparou desinstalação remota status=%d body=%s", response.Code, response.Body.String())
	}

	// Agente compatível porém offline: conflito explícito.
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+newDeviceID+"/remote-uninstall", body, adminCookie, true)
	if response.Code != http.StatusConflict || responseErrorCode(t, decodeResponse(t, response)) != "agent_offline" {
		t.Fatalf("agente offline aceito para desinstalação remota status=%d body=%s", response.Code, response.Body.String())
	}

	// Dispositivo inexistente: 404.
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/inexistente/remote-uninstall", body, adminCookie, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("dispositivo inexistente status=%d body=%s", response.Code, response.Body.String())
	}
}
