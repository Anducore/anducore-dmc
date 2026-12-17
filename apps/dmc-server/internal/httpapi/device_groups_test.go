package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func seedDeviceForGroupsTest(t *testing.T, db *sql.DB, id, name string) string {
	t.Helper()
	now := time.Now().UnixMilli()
	_, err := db.Exec(`INSERT INTO devices (id, name, status, hostname, os_type, os_version, os_arch, agent_version, created_at, updated_at)
		VALUES (?, ?, 'offline', ?, 'windows', 'Windows 11', 'x64', '0.2.19', ?, ?)`, id, name, strings.ToLower(id), now, now)
	if err != nil {
		t.Fatalf("criar dispositivo %s de teste para grupos: %v", id, err)
	}
	return id
}

func responseErrorCode(t *testing.T, responseBody map[string]any) string {
	t.Helper()
	errorValue, ok := responseBody["error"].(map[string]any)
	if !ok {
		t.Fatalf("resposta sem erro estruturado: %#v", responseBody)
	}
	code, _ := errorValue["code"].(string)
	return code
}

func TestDeviceGroupsCRUDMembershipPermissionsAndAudit(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	viewerCookie := createVerifiedCopiedUserSession(t, handler, db, "viewer_groups", "viewer")
	firstDeviceID := seedDeviceForGroupsTest(t, db, "dev_group_test_1", "Estação Financeira")
	secondDeviceID := seedDeviceForGroupsTest(t, db, "dev_group_test_2", "Estação Estoque")
	thirdDeviceID := seedDeviceForGroupsTest(t, db, "dev_group_test_3", "Estação Produção")

	createBody, _ := json.Marshal(map[string]any{"name": "  Controladoria  ", "description": "  Equipamentos da controladoria  "})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/device-groups", createBody, viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer criou grupo status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/device-groups", createBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar grupo status=%d body=%s", response.Code, response.Body.String())
	}
	group := decodeResponse(t, response)["group"].(map[string]any)
	groupID, _ := group["id"].(string)
	if groupID == "" || group["name"] != "Controladoria" || group["description"] != "Equipamentos da controladoria" || group["member_count"] != float64(0) {
		t.Fatalf("grupo criado inesperado: %#v", group)
	}

	duplicateBody, _ := json.Marshal(map[string]any{"name": "controladoria"})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/device-groups", duplicateBody, adminCookie, true)
	if response.Code != http.StatusConflict || responseErrorCode(t, decodeResponse(t, response)) != "device_group_name_conflict" {
		t.Fatalf("nome duplicado aceito status=%d body=%s", response.Code, response.Body.String())
	}

	membersBody, _ := json.Marshal(map[string]any{"device_ids": []string{firstDeviceID, secondDeviceID, firstDeviceID}})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/device-groups/"+groupID+"/members", membersBody, viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer alterou membros status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/device-groups/"+groupID+"/members", membersBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("definir membros status=%d body=%s", response.Code, response.Body.String())
	}
	group = decodeResponse(t, response)["group"].(map[string]any)
	if group["member_count"] != float64(2) {
		t.Fatalf("contagem de membros inesperada: %#v", group)
	}
	deviceIDs, ok := group["device_ids"].([]any)
	if !ok || len(deviceIDs) != 2 {
		t.Fatalf("ids de membros inesperados: %#v", group["device_ids"])
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/device-groups", nil, viewerCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("viewer não listou grupos status=%d body=%s", response.Code, response.Body.String())
	}
	groups := decodeResponse(t, response)["groups"].([]any)
	if len(groups) != 1 || groups[0].(map[string]any)["member_count"] != float64(2) {
		t.Fatalf("listagem de grupos inesperada: %#v", groups)
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices", nil, viewerCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("listar dispositivos status=%d body=%s", response.Code, response.Body.String())
	}
	devices := decodeResponse(t, response)["devices"].([]any)
	seenGroupedDevices := 0
	for _, value := range devices {
		device := value.(map[string]any)
		deviceGroups, _ := device["groups"].([]any)
		if len(deviceGroups) == 1 {
			seenGroupedDevices++
			if deviceGroups[0].(map[string]any)["name"] != "Controladoria" {
				t.Fatalf("grupo incorreto no dispositivo: %#v", device)
			}
		}
	}
	if seenGroupedDevices != 2 {
		t.Fatalf("dispositivos agrupados esperados=2 obtidos=%d", seenGroupedDevices)
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+firstDeviceID, nil, viewerCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("detalhar dispositivo status=%d body=%s", response.Code, response.Body.String())
	}
	detailDevice := decodeResponse(t, response)["device"].(map[string]any)
	if len(detailDevice["groups"].([]any)) != 1 {
		t.Fatalf("detalhe sem grupo do dispositivo: %#v", detailDevice)
	}

	updateBody, _ := json.Marshal(map[string]any{"name": "Controladoria central", "description": "Grupo operacional revisado"})
	response = performJSONRequest(t, handler, http.MethodPatch, "/api/v1/device-groups/"+groupID, updateBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("atualizar grupo status=%d body=%s", response.Code, response.Body.String())
	}
	updated := decodeResponse(t, response)["group"].(map[string]any)
	if updated["name"] != "Controladoria central" || updated["description"] != "Grupo operacional revisado" || updated["member_count"] != float64(2) {
		t.Fatalf("grupo atualizado inesperado: %#v", updated)
	}

	replaceBody, _ := json.Marshal(map[string]any{"device_ids": []string{secondDeviceID, thirdDeviceID}})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/device-groups/"+groupID+"/members", replaceBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("substituir membros status=%d body=%s", response.Code, response.Body.String())
	}
	var firstMembershipCount, secondMembershipCount, thirdMembershipCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM device_group_memberships WHERE group_id = ? AND device_id = ?", groupID, firstDeviceID).Scan(&firstMembershipCount); err != nil {
		t.Fatalf("consultar associação do primeiro dispositivo: %v", err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM device_group_memberships WHERE group_id = ? AND device_id = ?", groupID, secondDeviceID).Scan(&secondMembershipCount); err != nil {
		t.Fatalf("consultar associação do segundo dispositivo: %v", err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM device_group_memberships WHERE group_id = ? AND device_id = ?", groupID, thirdDeviceID).Scan(&thirdMembershipCount); err != nil {
		t.Fatalf("consultar associação do terceiro dispositivo: %v", err)
	}
	if firstMembershipCount != 0 || secondMembershipCount != 1 || thirdMembershipCount != 1 {
		t.Fatalf("associações finais incorretas: primeiro=%d segundo=%d terceiro=%d", firstMembershipCount, secondMembershipCount, thirdMembershipCount)
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/device-groups/"+groupID, nil, viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer excluiu grupo status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/device-groups/"+groupID, nil, adminCookie, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("excluir grupo status=%d body=%s", response.Code, response.Body.String())
	}
	var membershipCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM device_group_memberships WHERE group_id = ?", groupID).Scan(&membershipCount); err != nil {
		t.Fatalf("consultar associações após exclusão: %v", err)
	}
	if membershipCount != 0 {
		t.Fatalf("associações não foram removidas em cascata: %d", membershipCount)
	}

	for _, action := range []string{"device_group.created", "device_group.updated", "device_group.membership_updated", "device_group.deleted"} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM audit_events WHERE action = ? AND target_type = 'device_group'", action).Scan(&count); err != nil {
			t.Fatalf("consultar auditoria %s: %v", action, err)
		}
		if count == 0 {
			t.Fatalf("auditoria %s não registrada", action)
		}
	}
}

func TestDeviceGroupValidation(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	deviceID := seedDeviceForGroupsTest(t, db, "dev_group_validation", "Estação validação")

	for _, testCase := range []struct {
		name string
		body map[string]any
		code string
	}{
		{name: "vazio", body: map[string]any{"name": "   "}, code: "empty_device_group_name"},
		{name: "longo", body: map[string]any{"name": strings.Repeat("x", 81)}, code: "device_group_name_too_long"},
		{name: "controle", body: map[string]any{"name": "Grupo\nproibido"}, code: "invalid_device_group_text"},
		{name: "descrição longa", body: map[string]any{"name": "Valido", "description": strings.Repeat("x", 241)}, code: "device_group_description_too_long"},
	} {
		body, _ := json.Marshal(testCase.body)
		response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/device-groups", body, adminCookie, true)
		if response.Code != http.StatusBadRequest || responseErrorCode(t, decodeResponse(t, response)) != testCase.code {
			t.Fatalf("%s: validação inesperada status=%d body=%s", testCase.name, response.Code, response.Body.String())
		}
	}

	createBody, _ := json.Marshal(map[string]any{"name": "Validação"})
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/device-groups", createBody, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar grupo para validação status=%d body=%s", response.Code, response.Body.String())
	}
	groupID := decodeResponse(t, response)["group"].(map[string]any)["id"].(string)

	missingMembersBody := []byte(`{}`)
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/device-groups/"+groupID+"/members", missingMembersBody, adminCookie, true)
	if response.Code != http.StatusBadRequest || responseErrorCode(t, decodeResponse(t, response)) != "missing_device_group_members" {
		t.Fatalf("membros omitidos aceitos status=%d body=%s", response.Code, response.Body.String())
	}

	unknownMembersBody, _ := json.Marshal(map[string]any{"device_ids": []string{deviceID, "dev_inexistente"}})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/device-groups/"+groupID+"/members", unknownMembersBody, adminCookie, true)
	if response.Code != http.StatusBadRequest || responseErrorCode(t, decodeResponse(t, response)) != "device_group_member_not_found" {
		t.Fatalf("dispositivo inexistente aceito status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPatch, "/api/v1/device-groups/"+groupID, []byte(`{}`), adminCookie, true)
	if response.Code != http.StatusBadRequest || responseErrorCode(t, decodeResponse(t, response)) != "empty_device_group_update" {
		t.Fatalf("atualização vazia aceita status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/device-groups/grp_inexistente", nil, adminCookie, false)
	if response.Code != http.StatusNotFound {
		t.Fatalf("grupo inexistente status=%d body=%s", response.Code, response.Body.String())
	}
}
