package httpapi

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

const testBackupPassphrase = "senha-local-de-backup#http"

func performBackupVerifyRequest(t *testing.T, handler http.Handler, cookie *http.Cookie, passphrase, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("passphrase", passphrase); err != nil {
		t.Fatalf("gravar senha multipart: %v", err)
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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/backups/verify", &body)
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

	response = performBackupVerifyRequest(t, handler, cookie, testBackupPassphrase, "backup.dmcbackup", backupContent)
	if response.Code != http.StatusOK {
		t.Fatalf("verificar backup válido status=%d body=%s", response.Code, response.Body.String())
	}
	result := decodeResponse(t, response)
	if result["valid"] != true || result["server_version"] != "test-version" {
		t.Fatalf("resultado de verificação inesperado: %#v", result)
	}

	response = performBackupVerifyRequest(t, handler, cookie, "senha-incorreta#1", "backup.dmcbackup", backupContent)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("senha incorreta deveria falhar, status=%d body=%s", response.Code, response.Body.String())
	}

	corrupted := append([]byte(nil), backupContent...)
	corrupted[len(corrupted)-2] ^= 0x01
	response = performBackupVerifyRequest(t, handler, cookie, testBackupPassphrase, "backup.dmcbackup", corrupted)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("backup corrompido deveria falhar, status=%d body=%s", response.Code, response.Body.String())
	}
}
