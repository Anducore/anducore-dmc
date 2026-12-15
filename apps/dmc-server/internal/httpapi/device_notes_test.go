package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func seedDeviceForNotesTest(t *testing.T, db *sql.DB) string {
	t.Helper()
	now := time.Now().UnixMilli()
	_, err := db.Exec(`INSERT INTO devices (id, name, status, hostname, os_type, os_version, os_arch, agent_version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"dev_notes_test", "Estação de teste", "offline", "estacao-teste", "windows", "Windows 11", "x64", "0.2.8", now, now)
	if err != nil {
		t.Fatalf("criar dispositivo de teste para anotações: %v", err)
	}
	return "dev_notes_test"
}

func TestDeviceNotesCRUDAndPermissions(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	deviceID := seedDeviceForNotesTest(t, db)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "operator_notes", "operator")
	otherOperatorCookie := createVerifiedCopiedUserSession(t, handler, db, "other_operator_notes", "operator")
	viewerCookie := createVerifiedCopiedUserSession(t, handler, db, "viewer_notes", "viewer")
	notesPath := "/api/v1/devices/" + deviceID + "/notes"

	response := performJSONRequest(t, handler, http.MethodGet, notesPath, nil, viewerCookie, false)
	if response.Code != http.StatusOK || len(decodeResponse(t, response)["notes"].([]any)) != 0 {
		t.Fatalf("listagem inicial de anotações status=%d body=%s", response.Code, response.Body.String())
	}

	createBody, _ := json.Marshal(map[string]any{"content": "  Primeira anotação operacional\naguardando validação.  "})
	response = performJSONRequest(t, handler, http.MethodPost, notesPath, createBody, viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer criou anotação status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, notesPath, createBody, operatorCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar anotação status=%d body=%s", response.Code, response.Body.String())
	}
	note := decodeResponse(t, response)["note"].(map[string]any)
	noteID, _ := note["id"].(string)
	if noteID == "" || note["content"] != "Primeira anotação operacional\naguardando validação." || note["created_by_user_id"] != "usr_operator_notes" {
		t.Fatalf("anotação criada inesperada: %#v", note)
	}

	response = performJSONRequest(t, handler, http.MethodGet, notesPath, nil, viewerCookie, false)
	if response.Code != http.StatusOK || len(decodeResponse(t, response)["notes"].([]any)) != 1 {
		t.Fatalf("viewer não leu anotações status=%d body=%s", response.Code, response.Body.String())
	}

	updateBody, _ := json.Marshal(map[string]any{"content": "Anotação alterada pelo autor."})
	response = performJSONRequest(t, handler, http.MethodPatch, notesPath+"/"+noteID, updateBody, viewerCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer alterou anotação status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPatch, notesPath+"/"+noteID, updateBody, otherOperatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator alterou anotação de outro operator status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPatch, notesPath+"/"+noteID, updateBody, operatorCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("atualizar anotação pelo autor status=%d body=%s", response.Code, response.Body.String())
	}
	updated := decodeResponse(t, response)["note"].(map[string]any)
	if updated["content"] != "Anotação alterada pelo autor." || updated["created_by_user_id"] != "usr_operator_notes" || updated["updated_by_user_id"] != "usr_operator_notes" {
		t.Fatalf("anotação atualizada inesperada: %#v", updated)
	}

	adminUpdateBody, _ := json.Marshal(map[string]any{"content": "Anotação moderada pelo administrador."})
	response = performJSONRequest(t, handler, http.MethodPatch, notesPath+"/"+noteID, adminUpdateBody, adminCookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("admin não moderou anotação status=%d body=%s", response.Code, response.Body.String())
	}
	updated = decodeResponse(t, response)["note"].(map[string]any)
	if updated["created_by_user_id"] != "usr_operator_notes" || updated["updated_by_user_id"] == "usr_operator_notes" || updated["updated_by_user_id"] == "" {
		t.Fatalf("trilha de autor/editor incorreta após moderação: %#v", updated)
	}

	response = performJSONRequest(t, handler, http.MethodDelete, notesPath+"/"+noteID, nil, otherOperatorCookie, true)
	if response.Code != http.StatusForbidden {
		t.Fatalf("operator excluiu anotação de outro operator status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodDelete, notesPath+"/"+noteID, nil, adminCookie, true)
	if response.Code != http.StatusNoContent {
		t.Fatalf("excluir anotação como admin status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, notesPath, nil, adminCookie, false)
	if len(decodeResponse(t, response)["notes"].([]any)) != 0 {
		t.Fatalf("anotação permaneceu após exclusão: %s", response.Body.String())
	}

	for _, action := range []string{"device.note_created", "device.note_updated", "device.note_deleted"} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM audit_events WHERE action = ? AND target_type = 'device' AND target_id = ?", action, deviceID).Scan(&count); err != nil {
			t.Fatalf("consultar auditoria %s: %v", action, err)
		}
		if count == 0 {
			t.Fatalf("auditoria %s não registrada", action)
		}
	}
}

func TestDeviceNoteValidation(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID := seedDeviceForNotesTest(t, db)
	notesPath := "/api/v1/devices/" + deviceID + "/notes"

	response := performJSONRequest(t, handler, http.MethodPost, notesPath, []byte(`{"content":"   "}`), cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "empty_note" {
		t.Fatalf("anotação vazia aceita status=%d body=%s", response.Code, response.Body.String())
	}

	longBody, _ := json.Marshal(map[string]any{"content": strings.Repeat(" ", 4001)})
	response = performJSONRequest(t, handler, http.MethodPost, notesPath, longBody, cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "empty_note" {
		t.Fatalf("anotação longa de espaços teve validação inesperada status=%d body=%s", response.Code, response.Body.String())
	}

	longBody, _ = json.Marshal(map[string]any{"content": strings.Repeat("x", 4001)})
	response = performJSONRequest(t, handler, http.MethodPost, notesPath, longBody, cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "note_too_long" {
		t.Fatalf("anotação longa aceita status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/dev_inexistente/notes", []byte(`{"content":"teste"}`), cookie, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("criação em dispositivo inexistente status=%d body=%s", response.Code, response.Body.String())
	}
}
