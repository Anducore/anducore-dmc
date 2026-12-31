package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type staticTelemetryCollector struct{}

func (staticTelemetryCollector) CollectInventory(context.Context) (*agentv1.InventoryReport, error) {
	return &agentv1.InventoryReport{
		TimestampMs: time.Now().UnixMilli(), Architecture: "amd64", CpuModel: "CPU de teste", CpuLogicalCores: 8,
		MemoryTotalBytes: 17179869184, UptimeSeconds: 3600,
		Disks:             []*agentv1.DiskInventory{{Name: "Sistema", MountPoint: `C:\`, FileSystem: "NTFS", TotalBytes: 1000, FreeBytes: 400}},
		NetworkInterfaces: []*agentv1.NetworkInterfaceInventory{{Name: "Ethernet", MacAddress: "00:11:22:33:44:55", Mtu: 1500, IsUp: true, Addresses: []string{"192.168.1.10/24"}}},
		Hardware: &agentv1.HardwareInventory{
			CollectedAtMs: 1770000000000, CollectionState: "partial", MissingSources: []string{"fonte_teste_indisponivel"},
			Components: []*agentv1.HardwareComponent{{Category: "cpu", Name: "CPU de teste", Manufacturer: "Fabricante", Model: "Modelo X", Location: "CPU0", Connection: "internal", Properties: map[string]string{"physical_cores": "4", "logical_cores": "8"}}},
		},
	}, nil
}

func (staticTelemetryCollector) CollectMetrics(context.Context) (*agentv1.MetricsReport, error) {
	return &agentv1.MetricsReport{
		TimestampMs: time.Now().UnixMilli(), CpuUsagePercent: 25.5, MemoryTotalBytes: 17179869184, MemoryUsedBytes: 8589934592,
		MemoryUsedPercent: 50, Disks: []*agentv1.DiskUsageMetrics{{MountPoint: `C:\`, TotalBytes: 1000, FreeBytes: 400, UsedPercent: 60}},
		NetworkRxBytesPerSec: 1024, NetworkTxBytesPerSec: 2048,
	}, nil
}

func (staticTelemetryCollector) CollectUserSessions(context.Context) (*agentv1.UserSessionsReport, error) {
	return &agentv1.UserSessionsReport{
		TimestampMs: time.Now().UnixMilli(), CollectionState: "ok", LastLoggedInUser: `LAB\andre`, SupportsDisconnectedSessions: true,
		Sessions: []*agentv1.DeviceUserSession{
			{Username: "andre", Domain: "LAB", SessionId: "1", State: "active", SessionType: "console", LogonTimeMs: 1770000000000},
			{Username: "suporte", Domain: "LAB", SessionId: "3", State: "disconnected", SessionType: "rdp", LogonTimeMs: 1770000100000},
		},
	}, nil
}

func TestDeviceTelemetryPipelineAndDetailEndpoint(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"telemetria","expires_in_minutes":60}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar código status=%d body=%s", response.Code, response.Body.String())
	}
	code := decodeResponse(t, response)["code"].(string)
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enrollBody, _ := json.Marshal(map[string]string{
		"code": code, "hostname": "lab-telemetria", "os_type": "windows", "os_version": "Windows 11", "agent_version": "test-telemetry",
		"public_key": base64.RawURLEncoding.EncodeToString(publicKey),
	})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/agents/enroll", enrollBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("enroll status=%d body=%s", response.Code, response.Body.String())
	}
	deviceID := decodeResponse(t, response)["device_id"].(string)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	agentDone := make(chan error, 1)
	go func() {
		agentDone <- agentcore.ConnectAndServeWithTelemetry(ctx, agentcore.Config{
			ServerURL: httpServer.URL, DeviceID: deviceID, PrivateKey: base64.RawURLEncoding.EncodeToString(privateKey),
			PublicKey: base64.RawURLEncoding.EncodeToString(publicKey), AllowInsecureHTTP: true,
		}, agentcore.SystemInfo{Hostname: "lab-telemetria", OSType: "windows", OSVersion: "Windows 11"}, "test-telemetry", nil, staticTelemetryCollector{})
	}()
	queries := storegen.New(db)
	deadline := time.Now().Add(2 * time.Second)
	for {
		device, err := queries.GetDeviceByID(context.Background(), deviceID)
		if err == nil && device.LastSeenAt.Valid {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("agente pendente não estabeleceu heartbeat")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := queries.GetDeviceInventory(context.Background(), deviceID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("inventário não deveria existir antes da aprovação: %v", err)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/approve", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("aprovar status=%d body=%s", response.Code, response.Body.String())
	}
	if err := <-agentDone; err != nil {
		t.Fatalf("conexão do agente: %v", err)
	}

	deadline = time.Now().Add(2 * time.Second)
	for {
		_, err := queries.GetDeviceInventory(context.Background(), deviceID)
		if err == nil {
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("consultar inventário: %v", err)
		}
		if time.Now().After(deadline) {
			t.Fatal("inventário não foi persistido")
		}
		time.Sleep(20 * time.Millisecond)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		_, err := queries.GetDeviceUserSessions(context.Background(), deviceID)
		if err == nil {
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("consultar sessões de usuário: %v", err)
		}
		if time.Now().After(deadline) {
			t.Fatal("sessões de usuário não foram persistidas")
		}
		time.Sleep(20 * time.Millisecond)
	}
	device, err := queries.GetDeviceByID(context.Background(), deviceID)
	if err != nil {
		t.Fatalf("consultar dispositivo após telemetria: %v", err)
	}
	if !device.LastLoggedInUser.Valid || device.LastLoggedInUser.String != `LAB\andre` {
		t.Fatalf("último usuário persistido incorreto: %#v", device.LastLoggedInUser)
	}
	metrics, err := queries.ListDeviceMetricsSamples(context.Background(), storegen.ListDeviceMetricsSamplesParams{DeviceID: deviceID, LimitCount: 10})
	if err != nil || len(metrics) == 0 {
		t.Fatalf("métricas não persistidas: len=%d err=%v", len(metrics), err)
	}
	var inventoryAuditEvents int
	if err := db.QueryRow("SELECT COUNT(*) FROM audit_events WHERE action = 'device.inventory_received' AND target_id = ?", deviceID).Scan(&inventoryAuditEvents); err != nil {
		t.Fatalf("consultar auditoria de inventário: %v", err)
	}
	if inventoryAuditEvents != 1 {
		t.Fatalf("eventos de auditoria de inventário=%d, esperado 1", inventoryAuditEvents)
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID, nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("detalhe status=%d body=%s", response.Code, response.Body.String())
	}
	detail := decodeResponse(t, response)
	inventory, ok := detail["inventory"].(map[string]any)
	if !ok || inventory["cpuModel"] != "CPU de teste" {
		t.Fatalf("inventário retornado incorreto: %#v", detail["inventory"])
	}
	hardware, ok := inventory["hardware"].(map[string]any)
	if !ok || hardware["collectionState"] != "partial" || hardware["collectedAtMs"] != "1770000000000" {
		t.Fatalf("inventário de hardware retornado incorreto: %#v", inventory["hardware"])
	}
	if missing, ok := hardware["missingSources"].([]any); !ok || len(missing) != 1 || missing[0] != "fonte_teste_indisponivel" {
		t.Fatalf("fontes ausentes de hardware retornadas incorretamente: %#v", hardware["missingSources"])
	}
	components, ok := hardware["components"].([]any)
	if !ok || len(components) != 1 {
		t.Fatalf("componentes de hardware retornados incorretamente: %#v", hardware["components"])
	}
	component, ok := components[0].(map[string]any)
	if !ok || component["category"] != "cpu" || component["manufacturer"] != "Fabricante" {
		t.Fatalf("componente de hardware retornado incorreto: %#v", components[0])
	}
	properties, ok := component["properties"].(map[string]any)
	if !ok || properties["physical_cores"] != "4" || properties["logical_cores"] != "8" {
		t.Fatalf("propriedades de hardware retornadas incorretamente: %#v", component["properties"])
	}
	latestMetrics, ok := detail["latest_metrics"].(map[string]any)
	if !ok || latestMetrics["cpuUsagePercent"] != 25.5 {
		t.Fatalf("métricas retornadas incorretas: %#v", detail["latest_metrics"])
	}
	if _, ok := latestMetrics["timestampMs"].(string); !ok {
		t.Fatalf("timestampMs deveria ser string protobuf JSON: %#v", latestMetrics["timestampMs"])
	}
	if _, ok := latestMetrics["memoryTotalBytes"].(string); !ok {
		t.Fatalf("memoryTotalBytes deveria ser string protobuf JSON: %#v", latestMetrics["memoryTotalBytes"])
	}
	if items, ok := detail["metrics"].([]any); !ok || len(items) == 0 {
		t.Fatalf("histórico de métricas ausente: %#v", detail["metrics"])
	}
	userSessions, ok := detail["user_sessions"].(map[string]any)
	if !ok || userSessions["collectionState"] != "ok" || userSessions["lastLoggedInUser"] != `LAB\andre` {
		t.Fatalf("sessões de usuário retornadas incorretas: %#v", detail["user_sessions"])
	}
	sessionItems, ok := userSessions["sessions"].([]any)
	if !ok || len(sessionItems) != 2 {
		t.Fatalf("lista de sessões retornada incorreta: %#v", userSessions["sessions"])
	}
	secondSession, ok := sessionItems[1].(map[string]any)
	if !ok || secondSession["state"] != "disconnected" || secondSession["username"] != "suporte" {
		t.Fatalf("sessão desconectada retornada incorreta: %#v", sessionItems[1])
	}
	deviceResponse, ok := detail["device"].(map[string]any)
	if !ok || deviceResponse["last_logged_in_user"] != `LAB\andre` {
		t.Fatalf("último usuário do dispositivo retornado incorreto: %#v", detail["device"])
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("lista de dispositivos status=%d body=%s", response.Code, response.Body.String())
	}
	listedDevices, ok := decodeResponse(t, response)["devices"].([]any)
	if !ok || len(listedDevices) == 0 {
		t.Fatalf("lista de dispositivos vazia: %#v", decodeResponse(t, response))
	}
	listedDevice, ok := listedDevices[0].(map[string]any)
	if !ok || listedDevice["last_logged_in_user"] != `LAB\andre` {
		t.Fatalf("último usuário ausente na lista: %#v", listedDevices[0])
	}

	response = performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/dev-inexistente", nil, cookie, false)
	if response.Code != http.StatusNotFound {
		t.Fatalf("dispositivo inexistente status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDeviceMetricsRetentionQueries(t *testing.T) {
	_, db := newTestHandler(t)
	queries := storegen.New(db)
	if _, err := db.Exec("INSERT INTO devices (id, name, status, created_at, updated_at) VALUES ('dev-retention', 'retenção', 'online', 1, 1)"); err != nil {
		t.Fatalf("criar dispositivo de retenção: %v", err)
	}
	for _, sample := range []struct {
		id        string
		createdAt int64
	}{
		{"met-oldest", 100},
		{"met-middle", 200},
		{"met-newest", 300},
	} {
		if err := queries.InsertDeviceMetricsSample(context.Background(), storegen.InsertDeviceMetricsSampleParams{
			ID: sample.id, DeviceID: "dev-retention", ReportJson: `{}`, CreatedAt: sample.createdAt,
		}); err != nil {
			t.Fatalf("inserir amostra %s: %v", sample.id, err)
		}
	}
	if err := queries.DeleteExcessDeviceMetricsSamples(context.Background(), storegen.DeleteExcessDeviceMetricsSamplesParams{
		DeviceID: "dev-retention", KeepCount: 2,
	}); err != nil {
		t.Fatalf("limpar excesso de métricas: %v", err)
	}
	samples, err := queries.ListDeviceMetricsSamples(context.Background(), storegen.ListDeviceMetricsSamplesParams{DeviceID: "dev-retention", LimitCount: 10})
	if err != nil {
		t.Fatalf("listar métricas retidas: %v", err)
	}
	if len(samples) != 2 || samples[0].ID != "met-newest" || samples[1].ID != "met-middle" {
		t.Fatalf("amostras retidas incorretas: %#v", samples)
	}
}
