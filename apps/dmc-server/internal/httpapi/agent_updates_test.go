package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/config"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/database"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/anducore/anducore-dmc/packages/updatemeta"
)

func TestAgentUpdateCommandAndDownload(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	seedTestLicense(t, db, 100)

	updateRoot := t.TempDir()
	packageDir := filepath.Join(updateRoot, "windows", "x64")
	if err := os.MkdirAll(packageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("msi-de-teste")
	if err := os.WriteFile(filepath.Join(packageDir, "agent.msi"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	manifest := updatemeta.Manifest{
		Schema: updatemeta.Schema, OSType: "windows", Arch: "x64", Version: "9.9.9",
		FileName: "agent.msi", SizeBytes: uint64(len(payload)), SHA256: hex.EncodeToString(sum[:]),
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, updatemeta.CanonicalPayload(manifest)))
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageDir, "agent-update.json"), manifestJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	licensePublicKey, _ := testLicenseKeys(t)
	cfg.LicensePublicKey = licensePublicKey
	cfg.UpdateRoot = updateRoot
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	server := NewServer(cfg, logger, db, storegen.New(db), "test-version")
	handler := server.Handler()
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/agent-updates/current", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("current update status=%d body=%s", response.Code, response.Body.String())
	}
	if decodeResponse(t, response)["update"].(map[string]any)["version"] != "9.9.9" {
		t.Fatalf("manifesto retornado incorreto: %s", response.Body.String())
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"update","expires_in_minutes":60}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar código status=%d body=%s", response.Code, response.Body.String())
	}
	code := decodeResponse(t, response)["code"].(string)
	devicePublicKey, devicePrivateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enrollBody, _ := json.Marshal(map[string]string{
		"code": code, "hostname": "lab-windows", "os_type": "windows", "os_version": "Windows 11", "agent_version": "0.1.4",
		"public_key": base64.RawURLEncoding.EncodeToString(devicePublicKey),
	})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/agents/enroll", enrollBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("enroll status=%d body=%s", response.Code, response.Body.String())
	}
	deviceID := decodeResponse(t, response)["device_id"].(string)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/approve", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("approve status=%d body=%s", response.Code, response.Body.String())
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	commands := make(chan *agentv1.UpdateAgentCommand, 1)
	agentDone := make(chan error, 1)
	go func() {
		agentDone <- agentcore.ConnectAndServeWithUpdateHandler(ctx, agentcore.Config{
			ServerURL: httpServer.URL, DeviceID: deviceID, PrivateKey: base64.RawURLEncoding.EncodeToString(devicePrivateKey),
			PublicKey: base64.RawURLEncoding.EncodeToString(devicePublicKey), AllowInsecureHTTP: true,
		}, agentcore.SystemInfo{Hostname: "lab-windows", OSType: "windows", OSVersion: "Windows 11"}, "0.1.4",
			func(ctx context.Context, command *agentv1.UpdateAgentCommand, report agentcore.UpdateReporter) {
				commands <- command
				_ = report("received", "comando recebido no teste")
			})
	}()

	deadline := time.Now().Add(2 * time.Second)
	for {
		device, err := storegen.New(db).GetDeviceByID(context.Background(), deviceID)
		if err == nil && device.Status == "online" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("agente não ficou online")
		}
		time.Sleep(20 * time.Millisecond)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/update-agent", nil, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("update-agent status=%d body=%s", response.Code, response.Body.String())
	}
	select {
	case command := <-commands:
		if command.Version != "9.9.9" || command.FileName != "agent.msi" || command.DownloadPath != windowsX64AgentUpdateDownloadPath {
			t.Fatalf("comando de atualização incorreto: %#v", command)
		}
		if command.Signature != manifest.Signature || command.Sha256 != manifest.SHA256 || command.SizeBytes != manifest.SizeBytes {
			t.Fatal("metadados assinados não foram propagados corretamente")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("comando de atualização não chegou ao agente")
	}

	downloadResponse, err := http.Get(httpServer.URL + windowsX64AgentUpdateDownloadPath)
	if err != nil {
		t.Fatal(err)
	}
	defer downloadResponse.Body.Close()
	if downloadResponse.StatusCode != http.StatusOK {
		t.Fatalf("download status=%d", downloadResponse.StatusCode)
	}
	downloaded, err := io.ReadAll(downloadResponse.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(downloaded) != string(payload) {
		t.Fatal("conteúdo do pacote baixado diverge")
	}

	cancel()
	select {
	case err := <-agentDone:
		if err != nil {
			t.Fatalf("agente terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não encerrou")
	}

	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/server-settings", []byte(`{"agent_auto_update":true}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("habilitar atualização automática status=%d body=%s", response.Code, response.Body.String())
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	commands = make(chan *agentv1.UpdateAgentCommand, 1)
	agentDone = make(chan error, 1)
	go func() {
		agentDone <- agentcore.ConnectAndServeWithUpdateHandler(ctx2, agentcore.Config{
			ServerURL: httpServer.URL, DeviceID: deviceID, PrivateKey: base64.RawURLEncoding.EncodeToString(devicePrivateKey),
			PublicKey: base64.RawURLEncoding.EncodeToString(devicePublicKey), AllowInsecureHTTP: true,
		}, agentcore.SystemInfo{Hostname: "lab-windows", OSType: "windows", OSVersion: "Windows 11"}, "0.1.4",
			func(ctx context.Context, command *agentv1.UpdateAgentCommand, report agentcore.UpdateReporter) {
				commands <- command
				_ = report("received", "comando automático recebido no teste")
			})
	}()

	select {
	case command := <-commands:
		if command.Version != "9.9.9" || command.FileName != "agent.msi" {
			t.Fatalf("comando automático de atualização incorreto: %#v", command)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("atualização automática não foi enviada na conexão do agente desatualizado")
	}

	cancel2()
	select {
	case err := <-agentDone:
		if err != nil {
			t.Fatalf("segundo agente terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("segundo agente não encerrou")
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"update-approval","expires_in_minutes":60}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar segundo código status=%d body=%s", response.Code, response.Body.String())
	}
	code = decodeResponse(t, response)["code"].(string)
	devicePublicKey, devicePrivateKey, err = ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enrollBody, _ = json.Marshal(map[string]string{
		"code": code, "hostname": "lab-windows-pending", "os_type": "windows", "os_version": "Windows 11", "agent_version": "0.1.4",
		"public_key": base64.RawURLEncoding.EncodeToString(devicePublicKey),
	})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/agents/enroll", enrollBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("segundo enroll status=%d body=%s", response.Code, response.Body.String())
	}
	pendingDeviceID := decodeResponse(t, response)["device_id"].(string)

	ctx3, cancel3 := context.WithCancel(context.Background())
	defer cancel3()
	commands = make(chan *agentv1.UpdateAgentCommand, 1)
	agentDone = make(chan error, 1)
	go func() {
		agentDone <- agentcore.ConnectAndServeWithUpdateHandler(ctx3, agentcore.Config{
			ServerURL: httpServer.URL, DeviceID: pendingDeviceID, PrivateKey: base64.RawURLEncoding.EncodeToString(devicePrivateKey),
			PublicKey: base64.RawURLEncoding.EncodeToString(devicePublicKey), AllowInsecureHTTP: true,
		}, agentcore.SystemInfo{Hostname: "lab-windows-pending", OSType: "windows", OSVersion: "Windows 11"}, "0.1.4",
			func(ctx context.Context, command *agentv1.UpdateAgentCommand, report agentcore.UpdateReporter) {
				commands <- command
				_ = report("received", "comando de aprovação recebido no teste")
			})
	}()

	deadline = time.Now().Add(2 * time.Second)
	for !server.agents.connected(pendingDeviceID) {
		if time.Now().After(deadline) {
			t.Fatal("agente pendente não se conectou")
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case command := <-commands:
		t.Fatalf("dispositivo pendente recebeu atualização indevidamente: %#v", command)
	case <-time.After(150 * time.Millisecond):
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+pendingDeviceID+"/approve", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("aprovar dispositivo conectado status=%d body=%s", response.Code, response.Body.String())
	}
	select {
	case command := <-commands:
		if command.Version != "9.9.9" || command.FileName != "agent.msi" {
			t.Fatalf("comando automático após aprovação incorreto: %#v", command)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("atualização automática não foi enviada ao aprovar agente conectado e desatualizado")
	}

	cancel3()
	select {
	case err := <-agentDone:
		if err != nil {
			t.Fatalf("terceiro agente terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("terceiro agente não encerrou")
	}
}

func writeTestAgentUpdatePackage(t *testing.T, updateRoot, osType, arch, fileName, version string, payload []byte) updatemeta.Manifest {
	t.Helper()
	packageDir := filepath.Join(updateRoot, osType, arch)
	if err := os.MkdirAll(packageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageDir, fileName), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	manifest := updatemeta.Manifest{
		Schema: updatemeta.Schema, OSType: osType, Arch: arch, Version: version,
		FileName: fileName, SizeBytes: uint64(len(payload)), SHA256: hex.EncodeToString(sum[:]),
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, updatemeta.CanonicalPayload(manifest)))
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageDir, "agent-update.json"), manifestJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func TestLinuxAgentUpdateCommandAndAutomaticDelivery(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	seedTestLicense(t, db, 100)

	updateRoot := t.TempDir()
	payload := []byte("deb-de-teste")
	manifest := writeTestAgentUpdatePackage(t, updateRoot, "linux", "amd64", "dmc-agent_9.9.9_amd64.deb", "9.9.9", payload)
	cfg := config.Default()
	licensePublicKey, _ := testLicenseKeys(t)
	cfg.LicensePublicKey = licensePublicKey
	cfg.UpdateRoot = updateRoot
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	server := NewServer(cfg, logger, db, storegen.New(db), "test-version")
	handler := server.Handler()
	cookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/agent-updates/current", nil, cookie, false)
	if response.Code != http.StatusOK {
		t.Fatalf("current update status=%d body=%s", response.Code, response.Body.String())
	}
	updates, ok := decodeResponse(t, response)["updates"].([]any)
	if !ok || len(updates) != 1 {
		t.Fatalf("lista de atualizações incorreta: %s", response.Body.String())
	}
	linuxUpdate := updates[0].(map[string]any)
	if linuxUpdate["os_type"] != "linux" || linuxUpdate["arch"] != "amd64" || linuxUpdate["minimum_agent_version"] != minimumLinuxRemoteUpdateAgentVersion {
		t.Fatalf("metadados Linux incorretos: %#v", linuxUpdate)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/enrollment-codes", []byte(`{"label":"linux-update","expires_in_minutes":60}`), cookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("criar código status=%d body=%s", response.Code, response.Body.String())
	}
	code := decodeResponse(t, response)["code"].(string)
	devicePublicKey, devicePrivateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enrollBody, _ := json.Marshal(map[string]string{
		"code": code, "hostname": "lab-linux", "os_type": "linux", "os_version": "Ubuntu 24.04", "os_arch": "amd64", "agent_version": minimumLinuxRemoteUpdateAgentVersion,
		"public_key": base64.RawURLEncoding.EncodeToString(devicePublicKey),
	})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/agents/enroll", enrollBody, nil, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("enroll status=%d body=%s", response.Code, response.Body.String())
	}
	deviceID := decodeResponse(t, response)["device_id"].(string)
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/approve", nil, cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("approve status=%d body=%s", response.Code, response.Body.String())
	}

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	ctx, cancel := context.WithCancel(context.Background())
	commands := make(chan *agentv1.UpdateAgentCommand, 1)
	agentDone := make(chan error, 1)
	go func() {
		agentDone <- agentcore.ConnectAndServeWithUpdateHandler(ctx, agentcore.Config{
			ServerURL: httpServer.URL, DeviceID: deviceID, PrivateKey: base64.RawURLEncoding.EncodeToString(devicePrivateKey),
			PublicKey: base64.RawURLEncoding.EncodeToString(devicePublicKey), AllowInsecureHTTP: true,
		}, agentcore.SystemInfo{Hostname: "lab-linux", OSType: "linux", OSVersion: "Ubuntu 24.04", OSArch: "amd64"}, minimumLinuxRemoteUpdateAgentVersion,
			func(ctx context.Context, command *agentv1.UpdateAgentCommand, report agentcore.UpdateReporter) {
				commands <- command
				_ = report("received", "comando recebido no teste Linux")
			})
	}()

	deadline := time.Now().Add(2 * time.Second)
	for {
		device, err := storegen.New(db).GetDeviceByID(context.Background(), deviceID)
		if err == nil && device.Status == "online" {
			if !device.OsArch.Valid || device.OsArch.String != "amd64" {
				t.Fatalf("arquitetura não persistida: %#v", device.OsArch)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("agente Linux não ficou online")
		}
		time.Sleep(20 * time.Millisecond)
	}

	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/update-agent", nil, cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("update-agent Linux status=%d body=%s", response.Code, response.Body.String())
	}
	select {
	case command := <-commands:
		if command.Version != "9.9.9" || command.OsType != "linux" || command.Arch != "amd64" || command.DownloadPath != "/api/v1/agent-updates/linux/amd64/download" {
			t.Fatalf("comando Linux incorreto: %#v", command)
		}
		if command.Signature != manifest.Signature || command.Sha256 != manifest.SHA256 || command.SizeBytes != manifest.SizeBytes {
			t.Fatal("metadados assinados Linux não foram propagados corretamente")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("comando de atualização Linux não chegou ao agente")
	}

	downloadResponse, err := http.Get(httpServer.URL + "/api/v1/agent-updates/linux/amd64/download")
	if err != nil {
		t.Fatal(err)
	}
	downloaded, err := io.ReadAll(downloadResponse.Body)
	_ = downloadResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if downloadResponse.StatusCode != http.StatusOK || string(downloaded) != string(payload) {
		t.Fatalf("download Linux inválido: status=%d conteúdo=%q", downloadResponse.StatusCode, string(downloaded))
	}

	cancel()
	select {
	case err := <-agentDone:
		if err != nil {
			t.Fatalf("agente Linux terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente Linux não encerrou")
	}

	response = performJSONRequest(t, handler, http.MethodPut, "/api/v1/server-settings", []byte(`{"agent_auto_update":true}`), cookie, true)
	if response.Code != http.StatusOK {
		t.Fatalf("habilitar atualização automática status=%d body=%s", response.Code, response.Body.String())
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	commands = make(chan *agentv1.UpdateAgentCommand, 1)
	agentDone = make(chan error, 1)
	go func() {
		agentDone <- agentcore.ConnectAndServeWithUpdateHandler(ctx2, agentcore.Config{
			ServerURL: httpServer.URL, DeviceID: deviceID, PrivateKey: base64.RawURLEncoding.EncodeToString(devicePrivateKey),
			PublicKey: base64.RawURLEncoding.EncodeToString(devicePublicKey), AllowInsecureHTTP: true,
		}, agentcore.SystemInfo{Hostname: "lab-linux", OSType: "linux", OSVersion: "Ubuntu 24.04", OSArch: "amd64"}, minimumLinuxRemoteUpdateAgentVersion,
			func(ctx context.Context, command *agentv1.UpdateAgentCommand, report agentcore.UpdateReporter) {
				commands <- command
				_ = report("received", "comando automático recebido no teste Linux")
			})
	}()
	select {
	case command := <-commands:
		if command.OsType != "linux" || command.Arch != "amd64" || command.Version != "9.9.9" {
			t.Fatalf("comando automático Linux incorreto: %#v", command)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("atualização automática Linux não foi enviada na conexão do agente desatualizado")
	}
	cancel2()
	select {
	case err := <-agentDone:
		if err != nil {
			t.Fatalf("segundo agente Linux terminou com erro: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("segundo agente Linux não encerrou")
	}
}
