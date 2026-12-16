package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type fakeStartupProgramHandler struct {
	requests chan *agentv1.StartupProgramOperationRequest
	program  *agentv1.StartupProgram
}

func (h *fakeStartupProgramHandler) ApplyStartupProgramOperation(_ context.Context, request *agentv1.StartupProgramOperationRequest) *agentv1.StartupProgramOperationResult {
	h.requests <- request
	updated := proto.Clone(h.program).(*agentv1.StartupProgram)
	updated.Enabled = request.GetOperation() == "enable"
	return &agentv1.StartupProgramOperationResult{State: "ok", Program: updated, TimestampMs: time.Now().UnixMilli()}
}

func TestStartupProgramOperationPipelineAndInventoryPatch(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.2.16")

	program := &agentv1.StartupProgram{
		Id: strings.Repeat("a", 43), Name: "Example Startup", Command: `C:\Example\app.exe`, Scope: "system",
		Mechanism: "registry_run", Location: `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, Enabled: true, CanToggle: true,
	}
	inventory := &agentv1.InventoryReport{
		TimestampMs: time.Now().UnixMilli(),
		StartupPrograms: &agentv1.StartupProgramInventory{
			CollectedAtMs: time.Now().UnixMilli(), CollectionState: "ok", Items: []*agentv1.StartupProgram{program},
		},
	}
	encodedInventory, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(inventory)
	if err != nil {
		t.Fatal(err)
	}
	queries := storegen.New(db)
	now := time.Now().UnixMilli()
	if err := queries.UpsertDeviceInventory(context.Background(), storegen.UpsertDeviceInventoryParams{
		DeviceID: deviceID, ReportJson: string(encodedInventory), CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	startupHandler := &fakeStartupProgramHandler{requests: make(chan *agentv1.StartupProgramOperationRequest, 1), program: program}
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.2.16", agentcore.OperationHandlers{StartupPrograms: startupHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/startup-program-operations", []byte(`{"program_id":"`+program.Id+`","operation":"disable"}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar operação status=%d body=%s", response.Code, response.Body.String())
	}
	operationID := decodeResponse(t, response)["operation"].(map[string]any)["id"].(string)
	select {
	case request := <-startupHandler.requests:
		if request.GetProgramId() != program.Id || request.GetOperation() != "disable" {
			t.Fatalf("pedido recebido incorreto: %#v", request)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu operação de inicialização")
	}

	deadline := time.Now().Add(2 * time.Second)
	var operation map[string]any
	for time.Now().Before(deadline) {
		response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/startup-program-operations/"+operationID, nil, cookie, false)
		if response.Code != http.StatusOK {
			t.Fatalf("consultar operação status=%d body=%s", response.Code, response.Body.String())
		}
		operation = decodeResponse(t, response)["operation"].(map[string]any)
		if operation["state"] != "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if operation["state"] != "completed" {
		t.Fatalf("operação não concluída: %#v", operation)
	}
	returnedProgram, ok := operation["program"].(map[string]any)
	if !ok || returnedProgram["enabled"] != false {
		t.Fatalf("programa retornado não reflete desativação: %#v", operation["program"])
	}

	deadline = time.Now().Add(2 * time.Second)
	var patched *agentv1.StartupProgram
	for time.Now().Before(deadline) {
		row, err := queries.GetDeviceInventory(context.Background(), deviceID)
		if err != nil {
			t.Fatal(err)
		}
		patched = startupProgramFromInventory(row.ReportJson, program.Id)
		if patched != nil && !patched.GetEnabled() {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if patched == nil || patched.GetEnabled() {
		t.Fatalf("inventário persistido não foi corrigido: %#v", patched)
	}
}

func TestStartupProgramOperationValidation(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, "0.2.16")

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/startup-program-operations", []byte(`{"program_id":"invalid","operation":"disable"}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("ID inválido status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/startup-program-operations", []byte(`{"program_id":"`+strings.Repeat("a", 43)+`","operation":"delete"}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("operação inválida status=%d body=%s", response.Code, response.Body.String())
	}
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/startup-program-operations", []byte(`{"program_id":"`+strings.Repeat("a", 43)+`","operation":"disable"}`), cookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("dispositivo offline status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestStartupProgramCommandsAreRedactedForNonAdministrators(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	viewerCookie := createVerifiedCopiedUserSession(t, handler, db, "viewer_startup", "viewer")
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, adminCookie, "0.2.16")

	program := &agentv1.StartupProgram{
		Id: strings.Repeat("b", 43), Name: "Startup privado", Command: `C:\Tools\app.exe --token=secreto`, Scope: "system",
		Mechanism: "registry_run", Enabled: true, CanToggle: true,
	}
	encodedInventory, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(&agentv1.InventoryReport{
		TimestampMs:     time.Now().UnixMilli(),
		StartupPrograms: &agentv1.StartupProgramInventory{CollectedAtMs: time.Now().UnixMilli(), CollectionState: "ok", Items: []*agentv1.StartupProgram{program}},
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if err := storegen.New(db).UpsertDeviceInventory(context.Background(), storegen.UpsertDeviceInventoryParams{
		DeviceID: deviceID, ReportJson: string(encodedInventory), CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID, nil, viewerCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("detalhe viewer status=%d body=%s", response.Code, response.Body.String())
	}
	inventory := decodeResponse(t, response)["inventory"].(map[string]any)
	startupPrograms := inventory["startupPrograms"].(map[string]any)
	item := startupPrograms["items"].([]any)[0].(map[string]any)
	if item["command"] != "" {
		t.Fatalf("comando não foi redigido para viewer: %#v", item)
	}
	if item["name"] != "Startup privado" {
		t.Fatalf("metadados básicos foram perdidos: %#v", item)
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID, nil, adminCookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("detalhe admin status=%d body=%s", response.Code, response.Body.String())
	}
	inventory = decodeResponse(t, response)["inventory"].(map[string]any)
	item = inventory["startupPrograms"].(map[string]any)["items"].([]any)[0].(map[string]any)
	if item["command"] != program.Command {
		t.Fatalf("comando de administrador foi alterado: %#v", item)
	}
}
