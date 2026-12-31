package httpapi

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/anducore/anducore-dmc/apps/portal-api/internal/config"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/store"
)

func newContractTestHandler(t *testing.T) http.Handler {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave de teste: %v", err)
	}
	cfg := config.Default()
	cfg.Environment = "test"
	cfg.PublicURL = "https://portal.exemplo.com"
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return NewServer(cfg, logger, store.NewMemory(), privateKey, publicKey, "test-version", &captureEmailSender{}).Handler()
}

func TestContractIndexListsVersionsWithImmutableURLs(t *testing.T) {
	handler := newContractTestHandler(t)
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/contracts/eula", nil, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	if decoded["contract"] != "eula" {
		t.Fatalf("contract=%v", decoded["contract"])
	}
	versions, ok := decoded["versions"].([]any)
	if !ok || len(versions) != 2 {
		t.Fatalf("versions=%#v", decoded["versions"])
	}
	entry := versions[0].(map[string]any)
	if entry["version"] != "agpl-1" || entry["status"] != "current" {
		t.Fatalf("entry=%#v", entry)
	}
	if entry["url"] != "https://portal.exemplo.com/#/contrato/v/agpl-1" {
		t.Fatalf("url=%v", entry["url"])
	}
	legacy := versions[1].(map[string]any)
	if legacy["version"] != "beta-1" || legacy["status"] != "superseded" {
		t.Fatalf("legacy=%#v", legacy)
	}
}

func TestContractIndexRejectsUnknownContract(t *testing.T) {
	handler := newContractTestHandler(t)
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/contracts/nao-existe", nil, nil, nil)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestContractVersionReturnsDocument(t *testing.T) {
	handler := newContractTestHandler(t)
	response := portalJSONRequest(t, handler, http.MethodGet, "/api/v1/contracts/eula/versions/beta-1", nil, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	decoded := portalDecode(t, response)
	doc, ok := decoded["document"].(map[string]any)
	if !ok {
		t.Fatalf("document ausente: %#v", decoded)
	}
	if doc["version"] != "beta-1" || doc["language"] != "pt-BR" || doc["contract"] != "eula" {
		t.Fatalf("document=%#v", doc)
	}
	sections, ok := doc["sections"].([]any)
	if !ok || len(sections) == 0 {
		t.Fatalf("sections=%#v", doc["sections"])
	}
	if decoded["url"] != "https://portal.exemplo.com/#/contrato/v/beta-1" {
		t.Fatalf("url=%v", decoded["url"])
	}
}

func TestContractVersionRejectsUnregisteredVersion(t *testing.T) {
	handler := newContractTestHandler(t)
	for _, path := range []string{
		"/api/v1/contracts/eula/versions/beta-999",
		"/api/v1/contracts/eula/versions/beta-1?lang=xx-YY",
	} {
		response := portalJSONRequest(t, handler, http.MethodGet, path, nil, nil, nil)
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s status=%d body=%s", path, response.Code, response.Body.String())
		}
	}
}
