package httpapi

import (
	"net/http"
	"testing"
	"time"
)

func TestRestartServerUnsupportedWithoutHooks(t *testing.T) {
	handler, _ := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/server/restart", []byte(`{}`), adminCookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("reinício sem suporte: código %d, esperava 409", response.Code)
	}
}

func TestRestartServerInvokesPrepareAndShutdown(t *testing.T) {
	server, _ := newTestServer(t)
	handler := server.Handler()
	adminCookie := createVerifiedAdminSession(t, handler)

	prepared := make(chan struct{})
	shutdown := make(chan struct{})
	server.SetServerRestartHooks(ServerRestartHooks{
		Supported: true,
		Prepare:   func() error { close(prepared); return nil },
		Shutdown:  func() { close(shutdown) },
	})

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/server/restart", []byte(`{}`), adminCookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("reinício suportado: código %d, esperava 202", response.Code)
	}
	select {
	case <-prepared:
	default:
		t.Fatal("prepare não executado antes da resposta")
	}
	select {
	case <-shutdown:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown não disparado após o reinício ser aceito")
	}
}

func TestRestartServerFailsWhenPrepareFails(t *testing.T) {
	server, _ := newTestServer(t)
	handler := server.Handler()
	adminCookie := createVerifiedAdminSession(t, handler)

	shutdownCalled := false
	server.SetServerRestartHooks(ServerRestartHooks{
		Supported: true,
		Prepare:   func() error { return errTestPrepare },
		Shutdown:  func() { shutdownCalled = true },
	})

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/server/restart", []byte(`{}`), adminCookie, true)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("prepare com falha: código %d, esperava 500", response.Code)
	}
	time.Sleep(2 * time.Second)
	if shutdownCalled {
		t.Fatal("shutdown não deveria ser chamado quando a preparação falha")
	}
}

type testPrepareError struct{}

func (testPrepareError) Error() string { return "falha de preparação de teste" }

var errTestPrepare = testPrepareError{}
