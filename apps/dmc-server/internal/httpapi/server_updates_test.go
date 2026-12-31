package httpapi

import (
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
	"strings"
	"testing"
	"time"

	dmbackup "github.com/anducore/anducore-dmc/apps/dmc-server/internal/backup"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/config"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/database"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/serverupdate"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	"github.com/anducore/anducore-dmc/packages/updatemeta"
)

func newServerUpdateTestServer(t *testing.T, portalURL, updatePublicKey, version string) *Server {
	t.Helper()
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("abrir banco em memória: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("aplicar migrações: %v", err)
	}
	seedTestLicense(t, db, 5)
	cfg := config.Default()
	cfg.LicensingEnabled = true
	cfg.UpdateManifestURL = ""
	cfg.LicensePortalURL = portalURL
	cfg.UpdatePublicKey = updatePublicKey
	licensePublicKey, _ := testLicenseKeys(t)
	cfg.LicensePublicKey = licensePublicKey
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return NewServer(cfg, logger, db, storegen.New(db), version)
}

func signedServerUpdateForTest(t *testing.T, version string) (serverUpdateInfo, string) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave de atualização: %v", err)
	}
	return signedServerUpdateWithKey(t, privateKey, version), base64.RawURLEncoding.EncodeToString(publicKey)
}

func signedServerUpdateWithKey(t *testing.T, privateKey ed25519.PrivateKey, version string) serverUpdateInfo {
	t.Helper()
	osType, arch := serverupdate.PortalPlatform()
	contentHash := sha256.Sum256([]byte("pacote de teste"))
	fileName := "Anducore-DMC-Server-" + version + "-x64.msi"
	artifactID := "server-windows-x64-test"
	if osType == "linux" {
		fileName = "dmc-server_" + version + "_" + arch + ".deb"
		artifactID = "server-linux-" + arch + "-test"
	}
	manifest := updatemeta.Manifest{
		Schema:    updatemeta.ServerSchema,
		OSType:    osType,
		Arch:      arch,
		Version:   version,
		FileName:  fileName,
		SizeBytes: uint64(len("pacote de teste")),
		SHA256:    hex.EncodeToString(contentHash[:]),
	}
	manifest.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(privateKey, updatemeta.CanonicalPayloadForSchema(manifest)))
	return serverUpdateInfo{
		Schema:       manifest.Schema,
		ArtifactID:   artifactID,
		OSType:       manifest.OSType,
		Arch:         manifest.Arch,
		Version:      manifest.Version,
		FileName:     manifest.FileName,
		SizeBytes:    manifest.SizeBytes,
		SHA256:       manifest.SHA256,
		Signature:    manifest.Signature,
		DownloadPath: "/api/v1/server-updates/artifacts/" + artifactID + "/download",
	}
}

func TestPerformServerUpdateCheckAcceptsSignedNewerVersion(t *testing.T) {
	if !serverupdate.Supported() {
		t.Skip("autoatualização do servidor disponível apenas em Windows x64")
	}
	update, publicKey := signedServerUpdateForTest(t, "0.1.29")
	authorizationSeen := ""
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/server-updates/latest" {
			http.NotFound(w, r)
			return
		}
		authorizationSeen = r.Header.Get("Authorization")
		expectedOS, expectedArch := serverupdate.PortalPlatform()
		if r.URL.Query().Get("os") != expectedOS || r.URL.Query().Get("arch") != expectedArch || r.URL.Query().Get("current_version") != "0.1.28" {
			http.Error(w, "consulta inválida", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"supported": true, "update": update})
	}))
	defer portal.Close()

	server := newServerUpdateTestServer(t, portal.URL, publicKey, "0.1.28")
	state, err := server.performServerUpdateCheck(t.Context())
	if err != nil {
		t.Fatalf("verificar atualização: %v", err)
	}
	if authorizationSeen != "Bearer test-credential" {
		t.Fatalf("authorization=%q", authorizationSeen)
	}
	if state.Status != "available" || state.Update == nil || state.Update.Version != "0.1.29" {
		t.Fatalf("estado inválido: %#v", state)
	}
}

func TestStartServerUpdateReturnsBeforeBackgroundDownloadFinishes(t *testing.T) {
	if !serverupdate.Supported() {
		t.Skip("autoatualização do servidor disponível apenas em Windows x64")
	}
	update, publicKey := signedServerUpdateForTest(t, "0.1.29")
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/server-updates/latest" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"supported": true, "update": update})
			return
		}
		http.NotFound(w, r)
	}))
	defer portal.Close()

	server := newServerUpdateTestServer(t, portal.URL, publicKey, "0.1.28")
	if _, err := server.performServerUpdateCheck(t.Context()); err != nil {
		t.Fatalf("verificar atualização: %v", err)
	}
	state, err := server.startServerUpdate(t.Context(), "0.1.29", "", "", "")
	if err != nil {
		t.Fatalf("iniciar atualização: %v", err)
	}
	if state.Status != "downloading" {
		t.Fatalf("status inicial=%q", state.Status)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		state = server.readServerUpdateState(t.Context())
		if state.Status == "available" && strings.Contains(state.LastError, "HTTP 404") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("falha assíncrona de download não foi persistida: %#v", server.readServerUpdateState(t.Context()))
}

func TestDownloadServerUpdatePackageVerifiesHashAndSize(t *testing.T) {
	update, publicKey := signedServerUpdateForTest(t, "0.1.29")
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != update.DownloadPath {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-credential" {
			http.Error(w, "sem credencial", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("pacote de teste"))
	}))
	defer portal.Close()

	server := newServerUpdateTestServer(t, portal.URL, publicKey, "0.1.28")
	server.writeServerUpdateState(t.Context(), serverUpdateState{
		Status:            "downloading",
		Supported:         true,
		CurrentVersion:    "0.1.28",
		Update:            &update,
		StartedAt:         time.Now().UnixMilli(),
		OperationInstance: server.serverUpdateInstance,
		ProgressStage:     "download",
	})
	packagePath, err := server.downloadServerUpdatePackage(t.Context(), update, "test-credential", t.TempDir())
	if err != nil {
		t.Fatalf("baixar pacote verificado: %v", err)
	}
	state := server.readServerUpdateState(t.Context())
	if state.ProgressStage != "verify" || state.DownloadedBytes != update.SizeBytes || state.ProgressUpdatedAt == 0 {
		t.Fatalf("progresso persistido inválido: %#v", state)
	}
	content, err := os.ReadFile(packagePath)
	if err != nil {
		t.Fatalf("ler pacote baixado: %v", err)
	}
	if string(content) != "pacote de teste" {
		t.Fatalf("conteúdo=%q", string(content))
	}
}

func TestCreatePreUpdateBackupWritesVerifiableEncryptedBackupAndKey(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("abrir banco em memória: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("aplicar migrações: %v", err)
	}

	backupPath, err := createPreUpdateBackup(t.Context(), db, config.Default(), t.TempDir(), "0.1.30", "0.1.31")
	if err != nil {
		t.Fatalf("criar backup de contingência: %v", err)
	}
	keyBytes, err := os.ReadFile(backupPath + ".key")
	if err != nil {
		t.Fatalf("ler senha local do backup: %v", err)
	}
	file, err := os.Open(backupPath)
	if err != nil {
		t.Fatalf("abrir backup de contingência: %v", err)
	}
	defer file.Close()
	verification, err := dmbackup.Verify(strings.TrimSpace(string(keyBytes)), file)
	if err != nil {
		t.Fatalf("verificar backup de contingência: %v", err)
	}
	if verification.Manifest.ServerVersion != "0.1.30" || verification.DatabaseSHA256 == "" {
		t.Fatalf("verificação inválida: %#v", verification)
	}
}

func TestPerformServerUpdateCheckRejectsInvalidSignature(t *testing.T) {
	if !serverupdate.Supported() {
		t.Skip("autoatualização do servidor disponível apenas em Windows x64")
	}
	update, publicKey := signedServerUpdateForTest(t, "0.1.29")
	signatureBytes, err := base64.RawURLEncoding.DecodeString(update.Signature)
	if err != nil {
		t.Fatalf("decodificar assinatura de teste: %v", err)
	}
	signatureBytes[0] ^= 0xff
	update.Signature = base64.RawURLEncoding.EncodeToString(signatureBytes)
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"supported": true, "update": update})
	}))
	defer portal.Close()

	server := newServerUpdateTestServer(t, portal.URL, publicKey, "0.1.28")
	state, err := server.performServerUpdateCheck(t.Context())
	if err == nil {
		t.Fatalf("assinatura inválida foi aceita: %#v", state)
	}
	if state.Status != "failed" {
		t.Fatalf("status=%q", state.Status)
	}
}

func TestReconcileServerUpdateFailsInterruptedDownloadFromPreviousProcess(t *testing.T) {
	if !serverupdate.Supported() {
		t.Skip("autoatualização do servidor disponível apenas em Windows x64")
	}
	update, publicKey := signedServerUpdateForTest(t, "0.1.29")
	server := newServerUpdateTestServer(t, "http://portal.invalid", publicKey, "0.1.28")
	server.writeServerUpdateState(t.Context(), serverUpdateState{
		Status:            "downloading",
		Supported:         true,
		CurrentVersion:    "0.1.28",
		Update:            &update,
		StartedAt:         time.Now().UnixMilli(),
		OperationInstance: "instancia-interrompida",
	})

	state := server.reconcileServerUpdateState(t.Context())
	if state.Status != "failed" || !strings.Contains(state.LastError, "reiniciou durante o download") {
		t.Fatalf("estado reconciliado inválido: %#v", state)
	}
}

func TestServerUpdateContractAcceptanceRequiredAndPersisted(t *testing.T) {
	if !serverupdate.Supported() {
		t.Skip("autoatualização do servidor disponível apenas em Windows x64")
	}
	update, publicKey := signedServerUpdateForTest(t, "0.1.29")
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/server-updates/latest" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"supported": true, "update": update})
			return
		}
		http.NotFound(w, r)
	}))
	defer portal.Close()

	server := newServerUpdateTestServer(t, portal.URL, publicKey, "0.1.28")
	update.ContractVersion = "beta-1"
	update.ContractURL = portal.URL + "/#/contrato/v/beta-1"

	if _, err := server.startServerUpdate(t.Context(), "0.1.29", "", "", ""); err == nil || !strings.Contains(err.Error(), "não há uma atualização") {
		t.Fatalf("apply sem estado disponível deveria falhar antes do aceite: %v", err)
	}
	server.writeServerUpdateState(t.Context(), serverUpdateState{
		Status:         "available",
		Supported:      true,
		CurrentVersion: "0.1.28",
		Update:         &update,
	})

	public := publicServerUpdateState(server.readServerUpdateState(t.Context()))
	if !public.ContractChanged {
		t.Fatalf("contract_changed deveria ser verdadeiro para versão contratual nova: %#v", public)
	}

	if _, err := server.startServerUpdate(t.Context(), "0.1.29", "", "", ""); err == nil || !strings.Contains(err.Error(), "versão contratual beta-1") {
		t.Fatalf("apply sem aceite contratual deveria falhar: %v", err)
	}
	if _, err := server.startServerUpdate(t.Context(), "0.1.29", "beta-0", "", ""); err == nil || !strings.Contains(err.Error(), "versão contratual beta-1") {
		t.Fatalf("apply com versão contratual divergente deveria falhar: %v", err)
	}

	state, err := server.startServerUpdate(t.Context(), "0.1.29", "beta-1", "", "")
	if err != nil {
		t.Fatalf("apply com aceite contratual: %v", err)
	}
	if state.Status != "downloading" || state.AcceptedContractVersion != "beta-1" {
		t.Fatalf("estado inválido após aceite: %#v", state)
	}
	persisted := server.readServerUpdateState(t.Context())
	if persisted.AcceptedContractVersion != "beta-1" {
		t.Fatalf("versão contratual aceita não persistida: %#v", persisted)
	}
}

func TestPerformServerUpdateCheckRejectsContractURLOutsidePortal(t *testing.T) {
	if !serverupdate.Supported() {
		t.Skip("autoatualização do servidor disponível apenas em Windows x64")
	}
	update, publicKey := signedServerUpdateForTest(t, "0.1.29")
	update.ContractVersion = "beta-1"
	update.ContractURL = "https://malicioso.example/#/contrato/v/beta-1"
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"supported": true, "update": update})
	}))
	defer portal.Close()

	server := newServerUpdateTestServer(t, portal.URL, publicKey, "0.1.28")
	if _, err := server.performServerUpdateCheck(t.Context()); err == nil || !strings.Contains(err.Error(), "origem de licenciamento") {
		t.Fatalf("URL contratual fora do portal deveria ser rejeitada: %v", err)
	}
}

func newManifestUpdateTestServer(t *testing.T, manifestURL, updatePublicKey, version string) *Server {
	t.Helper()
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("abrir banco em memória: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("aplicar migrações: %v", err)
	}
	cfg := config.Default()
	cfg.UpdateManifestURL = manifestURL
	cfg.UpdatePublicKey = updatePublicKey
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return NewServer(cfg, logger, db, storegen.New(db), version)
}

func TestPerformServerUpdateCheckUsesStaticManifestWithoutCredential(t *testing.T) {
	if !serverupdate.Supported() {
		t.Skip("autoatualização do servidor disponível apenas em Windows x64")
	}
	update, publicKey := signedServerUpdateForTest(t, "0.1.29")
	update.DownloadPath = "https://releases.example/artifacts/dmc-server-0.1.29.msi"
	authorizationSeen := "unset"
	manifest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorizationSeen = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"schema":    "dmc.server-update-catalog/v1",
			"artifacts": []serverUpdateInfo{update},
		})
	}))
	defer manifest.Close()

	server := newManifestUpdateTestServer(t, manifest.URL, publicKey, "0.1.28")
	state, err := server.performServerUpdateCheck(t.Context())
	if err != nil {
		t.Fatalf("verificar atualização por manifesto: %v", err)
	}
	if authorizationSeen != "" {
		t.Fatalf("manifesto não deveria receber credencial, authorization=%q", authorizationSeen)
	}
	if state.Status != "available" || state.Update == nil || state.Update.Version != "0.1.29" {
		t.Fatalf("estado inválido: %#v", state)
	}
}

func TestPerformServerUpdateCheckManifestPicksNewestMatchingArtifact(t *testing.T) {
	if !serverupdate.Supported() {
		t.Skip("autoatualização do servidor disponível apenas em Windows x64")
	}
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gerar chave de atualização: %v", err)
	}
	older := signedServerUpdateWithKey(t, privateKey, "0.1.28")
	newer := signedServerUpdateWithKey(t, privateKey, "0.1.29")
	publicKey := base64.RawURLEncoding.EncodeToString(privateKey.Public().(ed25519.PublicKey))
	otherOS := older
	if otherOS.OSType == "windows" {
		otherOS.OSType = "linux"
	} else {
		otherOS.OSType = "windows"
	}
	manifest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"schema":    "dmc.server-update-catalog/v1",
			"artifacts": []serverUpdateInfo{older, newer, otherOS},
		})
	}))
	defer manifest.Close()

	server := newManifestUpdateTestServer(t, manifest.URL, publicKey, "0.1.27")
	state, err := server.performServerUpdateCheck(t.Context())
	if err != nil {
		t.Fatalf("verificar atualização por manifesto: %v", err)
	}
	if state.Status != "available" || state.Update == nil || state.Update.Version != "0.1.29" {
		t.Fatalf("deveria escolher o artefato mais novo da plataforma: %#v", state)
	}
}
