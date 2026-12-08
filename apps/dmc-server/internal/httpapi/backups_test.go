package httpapi

import (
	"bytes"
	"database/sql"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

const testBackupPassphrase = "senha-local-de-backup#http"

func performBackupUploadRequest(t *testing.T, handler http.Handler, cookie *http.Cookie, path, passphrase, confirmation, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("passphrase", passphrase); err != nil {
		t.Fatalf("gravar senha multipart: %v", err)
	}
	if confirmation != "" {
		if err := writer.WriteField("confirmation", confirmation); err != nil {
			t.Fatalf("gravar confirmação multipart: %v", err)
		}
	}
	part, err := writer.CreateFormFile("backup", filename)
	if err != nil {
		t.Fatalf("criar arquivo multipart: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("gravar arquivo multipart: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("fechar multipart: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-DMC-Requested-With", "XMLHttpRequest")
	req.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func TestBackupExportAndVerifyEndpoints(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/backups/export", []byte(`{"passphrase":"curta"}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("senha curta deveria ser rejeitada, status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/backups/export", []byte(`{"passphrase":"`+testBackupPassphrase+`"}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("exportar backup status=%d body=%s", response.Code, response.Body.String())
	}
	backupContent := response.Body.Bytes()
	if !bytes.HasPrefix(backupContent, []byte("DMCBKUP1")) {
		t.Fatal("download não possui magic do formato de backup")
	}
	if bytes.Contains(backupContent, []byte("SQLite format 3\x00")) {
		t.Fatal("backup exportado contém SQLite em claro")
	}
	if disposition := response.Header().Get("Content-Disposition"); !bytes.Contains([]byte(disposition), []byte(".dmcbackup")) {
		t.Fatalf("Content-Disposition inesperado: %q", disposition)
	}

	response = performBackupUploadRequest(t, handler, cookie, "/api/v1/backups/verify", testBackupPassphrase, "", "backup.dmcbackup", backupContent)
	if response.Code != http.StatusOK {
		t.Fatalf("verificar backup válido status=%d body=%s", response.Code, response.Body.String())
	}
	result := decodeResponse(t, response)
	if result["valid"] != true || result["server_version"] != "test-version" {
		t.Fatalf("resultado de verificação inesperado: %#v", result)
	}

	response = performBackupUploadRequest(t, handler, cookie, "/api/v1/backups/verify", "senha-incorreta#1", "", "backup.dmcbackup", backupContent)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("senha incorreta deveria falhar, status=%d body=%s", response.Code, response.Body.String())
	}

	corrupted := append([]byte(nil), backupContent...)
	corrupted[len(corrupted)-2] ^= 0x01
	response = performBackupUploadRequest(t, handler, cookie, "/api/v1/backups/verify", testBackupPassphrase, "", "backup.dmcbackup", corrupted)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("backup corrompido deveria falhar, status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestBackupImportEndpointRestoresDatabase(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/backups/export", []byte(`{"passphrase":"`+testBackupPassphrase+`"}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("exportar backup para importação status=%d body=%s", response.Code, response.Body.String())
	}
	backupContent := append([]byte(nil), response.Body.Bytes()...)

	if _, err := db.Exec("INSERT INTO server_settings(key, value_json, updated_at) VALUES ('import_test', '\"depois-do-backup\"', 1)"); err != nil {
		t.Fatalf("inserir alteração posterior ao backup: %v", err)
	}

	response = performBackupUploadRequest(t, handler, cookie, "/api/v1/backups/import", testBackupPassphrase, "errado", "backup.dmcbackup", backupContent)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("confirmação incorreta deveria ser rejeitada, status=%d body=%s", response.Code, response.Body.String())
	}

	response = performBackupUploadRequest(t, handler, cookie, "/api/v1/backups/import", testBackupPassphrase, "RESTAURAR", "backup.dmcbackup", backupContent)
	if response.Code != http.StatusOK {
		t.Fatalf("importar backup válido status=%d body=%s", response.Code, response.Body.String())
	}
	result := decodeResponse(t, response)
	if result["restored"] != true || result["config_applied"] != false || result["agents_disconnected"] != true {
		t.Fatalf("resultado de importação inesperado: %#v", result)
	}

	var value string
	err := db.QueryRow("SELECT value_json FROM server_settings WHERE key = 'import_test'").Scan(&value)
	if err != sql.ErrNoRows {
		t.Fatalf("alteração posterior ao backup deveria ter sido removida, err=%v value=%q", err, value)
	}
	var importedEvents int
	if err := db.QueryRow("SELECT COUNT(*) FROM audit_events WHERE action = 'backup.imported'").Scan(&importedEvents); err != nil {
		t.Fatalf("consultar auditoria de importação: %v", err)
	}
	if importedEvents != 1 {
		t.Fatalf("eventos backup.imported=%d, esperado=1", importedEvents)
	}

	response = performBackupUploadRequest(t, handler, cookie, "/api/v1/backups/import", "senha-incorreta#1", "RESTAURAR", "backup.dmcbackup", backupContent)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("senha incorreta na importação deveria falhar, status=%d body=%s", response.Code, response.Body.String())
	}
}
