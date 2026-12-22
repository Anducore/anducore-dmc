package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestRenameDeviceValidationPermissionsAndAudit(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	viewerCookie := createVerifiedCopiedUserSession(t, handler, db, "viewer_rename", "viewer")
	deviceID := seedDeviceForGroupsTest(t, db, "dev_rename_1", "Estação Antiga")

	renameBody, _ := json.Marshal(map[string]any{"name": "  Estação Nova  "})
	response := performJSONRequest(t, handler, http.MethodPatch, "/api/v1/devices/"+deviceID, renameBody, viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer renomeou dispositivo status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPatch, "/api/v1/devices/"+deviceID, renameBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("renomear dispositivo status=%d body=%s", response.Code, response.Body.String())
	}
	body := decodeResponse(t, response)
	if body["name"] != "Estação Nova" {
		t.Fatalf("nome retornado inesperado: %#v", body)
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices", nil, viewerCookie, false)
	devices := decodeResponse(t, response)["devices"].([]any)
	found := false
	for _, value := range devices {
		device := value.(map[string]any)
		if device["id"] == deviceID && device["name"] == "Estação Nova" {
			found = true
		}
	}
	if !found {
		t.Fatalf("listagem não refletiu o novo nome")
	}

	emptyBody, _ := json.Marshal(map[string]any{"name": "   "})
	response = performJSONRequest(t, handler, http.MethodPatch, "/api/v1/devices/"+deviceID, emptyBody, adminCookie, true)
	if response.Code != http.StatusBadRequest || responseErrorCode(t, decodeResponse(t, response)) != "empty_device_name" {
		t.Fatalf("nome vazio aceito status=%d body=%s", response.Code, response.Body.String())
	}

	longName := make([]rune, 121)
	for index := range longName {
		longName[index] = 'a'
	}
	longBody, _ := json.Marshal(map[string]any{"name": string(longName)})
	response = performJSONRequest(t, handler, http.MethodPatch, "/api/v1/devices/"+deviceID, longBody, adminCookie, true)
	if response.Code != http.StatusBadRequest || responseErrorCode(t, decodeResponse(t, response)) != "device_name_too_long" {
		t.Fatalf("nome longo aceito status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPatch, "/api/v1/devices/dev_inexistente", renameBody, adminCookie, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("renomear inexistente status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/audit-events?limit=20", nil, adminCookie, false)
	if response.Code == http.StatusOK {
		events := decodeResponse(t, response)["audit_events"].([]any)
		renamed := false
		for _, value := range events {
			event := value.(map[string]any)
			if event["action"] == "device.renamed" {
				renamed = true
			}
		}
		if !renamed {
			t.Fatalf("auditoria device.renamed não registrada")
		}
	}
}

func TestDeviceGroupIndividualMembership(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	viewerCookie := createVerifiedCopiedUserSession(t, handler, db, "viewer_members", "viewer")
	deviceID := seedDeviceForGroupsTest(t, db, "dev_member_1", "Estação Membro")

	createBody, _ := json.Marshal(map[string]any{"name": "Grupo Individual"})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/device-groups", createBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar grupo status=%d body=%s", response.Code, response.Body.String())
	}
	groupID := decodeResponse(t, response)["group"].(map[string]any)["id"].(string)
	membershipPath := "/api/v1/device-groups/" + groupID + "/members/" + deviceID

	response = performJSONRequest(t, handler, http.MethodPost, membershipPath, nil, viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer adicionou membro status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, membershipPath, nil, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("adicionar membro status=%d body=%s", response.Code, response.Body.String())
	}

	// segunda adição é idempotente e sinalizada
	response = performJSONRequest(t, handler, http.MethodPost, membershipPath, nil, adminCookie, true)
	if response.Code != http.StatusOK || decodeResponse(t, response)["already_member"] != true {
		t.Fatalf("adição idempotente inesperada status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/device-groups/"+groupID, nil, adminCookie, false)
	group := decodeResponse(t, response)["group"].(map[string]any)
	if group["member_count"] != float64(1) {
		t.Fatalf("contagem após adições inesperada: %#v", group)
	}

	response = performJSONRequest(t, handler, http.MethodDelete, membershipPath, nil, viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer removeu membro status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodDelete, membershipPath, nil, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("remover membro status=%d body=%s", response.Code, response.Body.String())
	}

	// remoção de não-membro responde 404
	response = performJSONRequest(t, handler, http.MethodDelete, membershipPath, nil, adminCookie, true)
	if response.Code != http.StatusNotFound || responseErrorCode(t, decodeResponse(t, response)) != "device_group_member_not_found" {
		t.Fatalf("remoção de não-membro inesperada status=%d body=%s", response.Code, response.Body.String())
	}

	// dispositivo inexistente na adição responde 404
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/device-groups/"+groupID+"/members/dev_inexistente", nil, adminCookie, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("adição de inexistente status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDashboardShortcutsPreferencesValidation(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	_ = db

	// padrão sem o campo: preferência ausente
	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/users/me/preferences", nil, adminCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("ler preferências status=%d body=%s", response.Code, response.Body.String())
	}

	validBody, _ := json.Marshal(map[string]any{
		"language":            "pt-BR",
		"theme":               "dark",
		"dashboard_shortcuts": []string{"devices", "audit", "devices"},
	})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/users/me/preferences", validBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar atalhos válidos status=%d body=%s", response.Code, response.Body.String())
	}
	shortcuts := decodeResponse(t, response)["preferences"].(map[string]any)["dashboard_shortcuts"].([]any)
	if len(shortcuts) != 2 {
		t.Fatalf("duplicados deveriam ser eliminados: %#v", shortcuts)
	}

	// lista vazia é válida e sobrevive ao round-trip (zero atalhos explícito)
	emptyBody, _ := json.Marshal(map[string]any{
		"language":            "pt-BR",
		"theme":               "dark",
		"dashboard_shortcuts": []string{},
	})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/users/me/preferences", emptyBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar lista vazia status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/users/me/preferences", nil, adminCookie, false)
	preferences := decodeResponse(t, response)["preferences"].(map[string]any)
	shortcutsValue, present := preferences["dashboard_shortcuts"]
	if !present {
		t.Fatalf("lista vazia não sobreviveu ao round-trip: %#v", preferences)
	}
	if len(shortcutsValue.([]any)) != 0 {
		t.Fatalf("atalhos deveriam estar vazios: %#v", shortcutsValue)
	}

	tooManyBody, _ := json.Marshal(map[string]any{
		"language":            "pt-BR",
		"theme":               "dark",
		"dashboard_shortcuts": []string{"devices", "groups", "codes", "audit", "backup"},
	})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/users/me/preferences", tooManyBody, adminCookie, true)
	if response.Code != http.StatusBadRequest || responseErrorCode(t, decodeResponse(t, response)) != "invalid_dashboard_shortcuts" {
		t.Fatalf("mais de 4 atalhos aceito status=%d body=%s", response.Code, response.Body.String())
	}

	unknownBody, _ := json.Marshal(map[string]any{
		"language":            "pt-BR",
		"theme":               "dark",
		"dashboard_shortcuts": []string{"pagina-inventada"},
	})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/users/me/preferences", unknownBody, adminCookie, true)
	if response.Code != http.StatusBadRequest || responseErrorCode(t, decodeResponse(t, response)) != "invalid_dashboard_shortcuts" {
		t.Fatalf("atalho desconhecido aceito status=%d body=%s", response.Code, response.Body.String())
	}
}
