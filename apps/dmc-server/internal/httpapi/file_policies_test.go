package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
)

func TestDeviceFilePolicyCRUD(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/file-policy", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("buscar política padrão status=%d body=%s", response.Code, response.Body.String())
	}
	policy := decodeResponse(t, response)["policy"].(map[string]any)
	if policy["read"].(map[string]any)["mode"] != "unrestricted" || policy["write"].(map[string]any)["mode"] != "unrestricted" {
		t.Fatalf("política padrão inesperada: %#v", policy)
	}

	root := t.TempDir()
	invalidBody, _ := json.Marshal(map[string]any{"read": map[string]any{"mode": "allowlist", "roots": []string{"caminho-relativo"}}, "write": map[string]any{"mode": "unrestricted", "roots": []string{}}})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/file-policy", invalidBody, cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "invalid_file_policy" {
		t.Fatalf("política inválida aceita: status=%d body=%s", response.Code, response.Body.String())
	}
	missingModeBody, _ := json.Marshal(map[string]any{"read": map[string]any{"roots": []string{}}, "write": map[string]any{"mode": "unrestricted", "roots": []string{}}})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/file-policy", missingModeBody, cookie, true)
	if response.Code != http.StatusBadRequest || decodeResponse(t, response)["error"].(map[string]any)["code"] != "invalid_file_policy" {
		t.Fatalf("modo ausente aceito: status=%d body=%s", response.Code, response.Body.String())
	}

	validBody, _ := json.Marshal(map[string]any{
		"read":  map[string]any{"mode": "allowlist", "roots": []string{root}},
		"write": map[string]any{"mode": "denylist", "roots": []string{filepath.Join(root, "somente-leitura")}},
	})
	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/file-policy", validBody, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar política status=%d body=%s", response.Code, response.Body.String())
	}
	policy = decodeResponse(t, response)["policy"].(map[string]any)
	if policy["write"].(map[string]any)["mode"] != "denylist" || len(policy["write"].(map[string]any)["roots"].([]any)) != 1 {
		t.Fatalf("política salva inesperada: %#v", policy)
	}

	response = performJSONRequest(t, handler, http.MethodDelete, "/api/v1/devices/"+deviceID+"/file-policy", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("remover política status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDeviceFilePolicyEnforcement(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumFileOperationsAgentVersion)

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
	waitForDeviceOnline(t, handler, cookie, deviceID)

	root := t.TempDir()
	allowedDir := filepath.Join(root, "permitido")
	deniedDir := filepath.Join(root, "negado")
	if err := os.MkdirAll(allowedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(deniedDir, 0o755); err != nil {
		t.Fatal(err)
	}

	policyBody, _ := json.Marshal(map[string]any{
		"read":  map[string]any{"mode": "allowlist", "roots": []string{allowedDir}},
		"write": map[string]any{"mode": "allowlist", "roots": []string{allowedDir}},
	})
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/file-policy", policyBody, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("salvar política status=%d body=%s", response.Code, response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/files?path="+url.QueryEscape(deniedDir), nil, cookie, false)
	if response.Code != http.StatusForbidden || decodeResponse(t, response)["error"].(map[string]any)["code"] != "file_policy_denied" {
		t.Fatalf("listagem negada não retornou política: status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/files?path="+url.QueryEscape(allowedDir), nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("listagem permitida falhou: status=%d body=%s", response.Code, response.Body.String())
	}

	mkdirBody, _ := json.Marshal(map[string]string{"operation": "mkdir", "path": filepath.Join(deniedDir, "nova-pasta")})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", mkdirBody, cookie, true)
	if response.Code != http.StatusForbidden || decodeResponse(t, response)["error"].(map[string]any)["code"] != "file_policy_denied" {
		t.Fatalf("mkdir negado não retornou política: status=%d body=%s", response.Code, response.Body.String())
	}
	mkdirBody, _ = json.Marshal(map[string]string{"operation": "mkdir", "path": filepath.Join(allowedDir, "nova-pasta")})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/files/operations", mkdirBody, cookie, true)
	if response.Code != http.StatusOK || decodeResponse(t, response)["state"] != "ok" {
		t.Fatalf("mkdir permitido falhou: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFilePolicyPathRules(t *testing.T) {
	if !filePolicyPathWithin(`C:\Dados`, `C:\`, "windows") {
		t.Fatal("raiz de unidade Windows deveria conter descendente")
	}
	if !filePolicyPathWithin(`c:\dados\arquivo.txt`, `C:\Dados`, "windows") {
		t.Fatal("comparação Windows deveria ser case-insensitive")
	}
	if filePolicyPathWithin(`C:\DadosExtras`, `C:\Dados`, "windows") {
		t.Fatal("prefixo textual sem fronteira de diretório não pode ser considerado descendente")
	}
	if !filePolicyPathWithin("/srv/data/arquivo.txt", "/srv/data", "linux") {
		t.Fatal("caminho Linux descendente deveria ser permitido")
	}
	if filePolicyPathWithin("/srv/data2/arquivo.txt", "/srv/data", "linux") {
		t.Fatal("caminho Linux irmão não pode ser considerado descendente")
	}
	if filePolicyPathWithin("/srv/DATA/arquivo.txt", "/srv/data", "linux") {
		t.Fatal("comparação Linux deve preservar sensibilidade a maiúsculas")
	}
	if stored := cleanFilePolicyPathForStorage(`C:\Dados\..\DadosFinais`, "windows"); stored != `C:\DadosFinais` {
		t.Fatalf("caminho Windows normalizado para armazenamento inesperado: %q", stored)
	}
	if stored := cleanFilePolicyPathForStorage(`C:\`, "windows"); stored != `C:\` {
		t.Fatalf("raiz Windows deveria preservar barra ao armazenar: %q", stored)
	}
}
