package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	dmbackup "github.com/anducore/anducore-dmc/apps/dmc-server/internal/backup"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/serverupdate"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	"github.com/anducore/anducore-dmc/packages/updatemeta"
)

const (
	serverUpdateStateKey                = "server_update_state"
	serverUpdateCheckInterval           = 6 * time.Hour
	serverUpdateFailureTimeout          = 20 * time.Minute
	serverUpdatePreparationStaleTimeout = 45 * time.Minute
	maxServerUpdateBytes                = uint64(1) << 40
)

type serverUpdateInfo struct {
	Schema          string `json:"schema"`
	ArtifactID      string `json:"artifact_id"`
	OSType          string `json:"os_type"`
	Arch            string `json:"arch"`
	Version         string `json:"version"`
	FileName        string `json:"file_name"`
	SizeBytes       uint64 `json:"size_bytes"`
	SHA256          string `json:"sha256"`
	Signature       string `json:"signature"`
	ReleasedAt      string `json:"released_at,omitempty"`
	DownloadPath    string `json:"download_path"`
	ContractVersion string `json:"contract_version,omitempty"`
	ContractURL     string `json:"contract_url,omitempty"`
}

type serverUpdateState struct {
	Status                  string            `json:"status"`
	Supported               bool              `json:"supported"`
	CurrentVersion          string            `json:"current_version"`
	PlatformOS              string            `json:"platform_os"`
	PlatformArch            string            `json:"platform_arch"`
	LastCheckedAt           int64             `json:"last_checked_at,omitempty"`
	LastError               string            `json:"last_error,omitempty"`
	Update                  *serverUpdateInfo `json:"update,omitempty"`
	StartedAt               int64             `json:"started_at,omitempty"`
	OperationInstance       string            `json:"operation_instance,omitempty"`
	ProgressStage           string            `json:"progress_stage,omitempty"`
	DownloadedBytes         uint64            `json:"downloaded_bytes,omitempty"`
	ProgressUpdatedAt       int64             `json:"progress_updated_at,omitempty"`
	LastCompletedVersion    string            `json:"last_completed_version,omitempty"`
	LastCompletedAt         int64             `json:"last_completed_at,omitempty"`
	AcceptedContractVersion string            `json:"accepted_contract_version,omitempty"`
	ContractChanged         bool              `json:"contract_changed,omitempty"`
}

type portalServerUpdateResponse struct {
	Supported bool              `json:"supported"`
	Update    *serverUpdateInfo `json:"update"`
}

// serverUpdateCatalog é o manifesto estático publicado fora do portal
// (ex.: GitHub Pages/Releases) listando todos os artefatos disponíveis;
// o servidor filtra localmente por OS/arquitetura e versão.
type serverUpdateCatalog struct {
	Schema    string             `json:"schema"`
	Artifacts []serverUpdateInfo `json:"artifacts"`
}

// bundledContractVersion é a versão contratual do EULA embutida no build
// (ldflags -X main.contractVersion), usada como versão aceita inicial —
// o instalador exibiu essa versão e a execução da instalação constitui o
// aceite. Vazia em builds de desenvolvimento.
var bundledContractVersion = ""

// SetBundledContractVersion registra a versão contratual embutida no build.
func SetBundledContractVersion(v string) {
	bundledContractVersion = strings.TrimSpace(v)
}

func defaultServerUpdateState(version string) serverUpdateState {
	platformOS, platformArch := serverupdate.PortalPlatform()
	return serverUpdateState{Status: "unknown", Supported: serverupdate.Supported(), CurrentVersion: version, PlatformOS: platformOS, PlatformArch: platformArch, AcceptedContractVersion: bundledContractVersion}
}

func (s *Server) readServerUpdateState(ctx context.Context) serverUpdateState {
	state := defaultServerUpdateState(s.version)
	record, err := s.queries.GetServerSetting(ctx, serverUpdateStateKey)
	if errors.Is(err, sql.ErrNoRows) {
		return state
	}
	if err != nil {
		s.logger.Error("ler estado de atualização do servidor", "error", err)
		return state
	}
	if err := json.Unmarshal([]byte(record.ValueJson), &state); err != nil {
		s.logger.Warn("estado de atualização do servidor inválido no banco", "key", serverUpdateStateKey)
		return defaultServerUpdateState(s.version)
	}
	state.CurrentVersion = s.version
	state.Supported = serverupdate.Supported()
	state.PlatformOS, state.PlatformArch = serverupdate.PortalPlatform()
	if state.AcceptedContractVersion == "" {
		state.AcceptedContractVersion = bundledContractVersion
	}
	return state
}

func (s *Server) writeServerUpdateState(ctx context.Context, state serverUpdateState) {
	state.CurrentVersion = s.version
	state.Supported = serverupdate.Supported()
	state.PlatformOS, state.PlatformArch = serverupdate.PortalPlatform()
	encoded, err := json.Marshal(state)
	if err != nil {
		s.logger.Error("serializar estado de atualização do servidor", "error", err)
		return
	}
	if err := s.queries.UpsertServerSetting(ctx, storegen.UpsertServerSettingParams{
		Key:       serverUpdateStateKey,
		ValueJson: string(encoded),
		UpdatedAt: time.Now().UnixMilli(),
	}); err != nil {
		s.logger.Error("persistir estado de atualização do servidor", "error", err)
	}
}

func clearServerUpdateProgress(state *serverUpdateState) {
	state.ProgressStage = ""
	state.DownloadedBytes = 0
	state.ProgressUpdatedAt = 0
}

func (s *Server) reconcileServerUpdateState(ctx context.Context) serverUpdateState {
	state := s.readServerUpdateState(ctx)
	if (state.Status != "installing" && state.Status != "downloading") || state.Update == nil {
		return state
	}
	now := time.Now().UnixMilli()
	if s.version == state.Update.Version {
		completedVersion := state.Update.Version
		state.Status = "current"
		state.Update = nil
		state.StartedAt = 0
		state.OperationInstance = ""
		state.LastError = ""
		state.LastCompletedVersion = completedVersion
		state.LastCompletedAt = now
		clearServerUpdateProgress(&state)
		s.writeServerUpdateState(ctx, state)
		s.audit(ctx, sql.NullString{}, "server.update_completed", "server", "local", map[string]any{"version": completedVersion}, "")
		return state
	}
	staleTimeout := serverUpdateFailureTimeout
	wasDownloading := state.Status == "downloading"
	if wasDownloading {
		staleTimeout = serverUpdatePreparationStaleTimeout
	}
	if wasDownloading && state.OperationInstance != s.serverUpdateInstance {
		failedVersion := state.Update.Version
		state.Status = "failed"
		state.StartedAt = 0
		state.OperationInstance = ""
		state.LastError = "o servidor reiniciou durante o download ou a preparação da atualização; verifique novamente antes de tentar aplicar"
		clearServerUpdateProgress(&state)
		s.writeServerUpdateState(ctx, state)
		s.audit(ctx, sql.NullString{}, "server.update_failed", "server", "local", map[string]any{"target_version": failedVersion, "error": state.LastError}, "")
		return state
	}
	if state.Status == "installing" {
		if installerFailure, found := serverupdate.ConsumeLinuxUpdateResultFailure(s.serverUpdateWorkDir(), state.Update.Version); found {
			failedVersion := state.Update.Version
			state.Status = "failed"
			state.StartedAt = 0
			state.OperationInstance = ""
			state.LastError = installerFailure
			clearServerUpdateProgress(&state)
			s.writeServerUpdateState(ctx, state)
			s.audit(ctx, sql.NullString{}, "server.update_failed", "server", "local", map[string]any{"target_version": failedVersion, "error": state.LastError}, "")
			return state
		}
	}
	if state.StartedAt > 0 && now-state.StartedAt > staleTimeout.Milliseconds() {
		failedVersion := state.Update.Version
		state.Status = "failed"
		state.StartedAt = 0
		state.OperationInstance = ""
		if wasDownloading {
			state.LastError = "o servidor reiniciou durante o download ou a preparação da atualização; verifique novamente antes de tentar aplicar"
		} else {
			state.LastError = serverUpdateInstallInterruptedMessage()
		}
		clearServerUpdateProgress(&state)
		s.writeServerUpdateState(ctx, state)
		s.audit(ctx, sql.NullString{}, "server.update_failed", "server", "local", map[string]any{"target_version": failedVersion, "error": state.LastError}, "")
	}
	return state
}

func serverUpdateManifest(info serverUpdateInfo) updatemeta.Manifest {
	return updatemeta.Manifest{
		Schema:    info.Schema,
		OSType:    strings.ToLower(info.OSType),
		Arch:      strings.ToLower(info.Arch),
		Version:   info.Version,
		FileName:  info.FileName,
		SizeBytes: info.SizeBytes,
		SHA256:    strings.ToLower(info.SHA256),
		Signature: info.Signature,
	}
}

// contractVersionPattern restringe o formato do identificador contratual
// recebido do portal (ex.: "beta-1").
var contractVersionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// serverUpdateCatalogResponse converte o manifesto estático na resposta
// equivalente do portal: escolhe o artefato mais novo da plataforma atual.
func serverUpdateCatalogResponse(catalog *serverUpdateCatalog, osType, arch string) portalServerUpdateResponse {
	var best *serverUpdateInfo
	for i := range catalog.Artifacts {
		artifact := &catalog.Artifacts[i]
		if !strings.EqualFold(artifact.OSType, osType) || !strings.EqualFold(artifact.Arch, arch) {
			continue
		}
		if best == nil || updatemeta.IsNewer(artifact.Version, best.Version) {
			best = artifact
		}
	}
	if best == nil {
		return portalServerUpdateResponse{Supported: false}
	}
	return portalServerUpdateResponse{Supported: true, Update: best}
}

// isServerUpdateDownloadURL reconhece tanto o caminho relativo legado do
// portal quanto URLs absolutas https (manifesto estático, GitHub Releases).
func isServerUpdateDownloadURL(path string) bool {
	if strings.HasPrefix(path, "/api/v1/server-updates/artifacts/") && strings.HasSuffix(path, "/download") && !strings.ContainsAny(path, "\\?#") {
		return true
	}
	parsed, err := url.Parse(path)
	return err == nil && parsed.Scheme == "https" && parsed.Host != ""
}

func (s *Server) validateServerUpdateInfo(info serverUpdateInfo) error {
	if info.ArtifactID == "" || info.DownloadPath == "" {
		return errors.New("metadados de atualização incompletos")
	}
	if !isServerUpdateDownloadURL(info.DownloadPath) {
		return errors.New("caminho de download da atualização inválido")
	}
	platformOS, platformArch := serverupdate.PortalPlatform()
	if !strings.EqualFold(info.OSType, platformOS) || !strings.EqualFold(info.Arch, platformArch) {
		return fmt.Errorf("pacote de atualização para plataforma incompatível (%s/%s)", info.OSType, info.Arch)
	}
	manifest := serverUpdateManifest(info)
	if err := updatemeta.ValidateServerUnsigned(manifest); err != nil {
		return err
	}
	if info.SizeBytes > maxServerUpdateBytes {
		return errors.New("pacote de atualização do servidor grande demais")
	}
	if err := s.validateContractMetadata(info); err != nil {
		return err
	}
	return nil
}

// validateContractMetadata confere a vinculação contratual não assinada dos
// metadados: a URL exibida no aviso de aceite deve apontar para a página de
// contrato do portal de licenciamento configurado, nunca para origem externa.
func (s *Server) validateContractMetadata(info serverUpdateInfo) error {
	if info.ContractVersion == "" {
		if info.ContractURL != "" {
			return errors.New("metadados de atualização com URL contratual sem versão contratual")
		}
		return nil
	}
	if !contractVersionPattern.MatchString(info.ContractVersion) {
		return errors.New("versão contratual inválida nos metadados de atualização")
	}
	contractURL, err := url.Parse(info.ContractURL)
	if err != nil || contractURL.Host == "" || (contractURL.Scheme != "https" && contractURL.Scheme != "http") {
		return errors.New("URL contratual inválida nos metadados de atualização")
	}
	allowed := false
	for _, base := range []string{s.cfg.LicensePortalURL, s.cfg.UpdateManifestURL} {
		baseURL, err := url.Parse(strings.TrimRight(strings.TrimSpace(base), "/"))
		if err == nil && baseURL.Host != "" && strings.EqualFold(contractURL.Host, baseURL.Host) && contractURL.Scheme == baseURL.Scheme {
			allowed = true
			break
		}
	}
	if !allowed {
		return errors.New("URL contratual fora da origem de licenciamento/atualização configurada")
	}
	if !strings.HasPrefix(contractURL.Fragment, "/contrato/v/") {
		return errors.New("URL contratual não aponta para uma versão do contrato")
	}
	return nil
}

func (s *Server) getPortalJSON(ctx context.Context, path, bearer string, target any) (int, string, error) {
	return s.getAbsoluteJSON(ctx, s.licensePortalURL(path), bearer, target)
}

func (s *Server) getAbsoluteJSON(ctx context.Context, endpoint, bearer string, target any) (int, string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, "", err
	}
	request.Header.Set("Accept", "application/json")
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		message := fmt.Sprintf("falha ao contatar %s", request.URL.Host)
		return 0, message, fmt.Errorf("%s: %w", message, err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var errorBody struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&errorBody)
		message := errorBody.Message
		if message == "" {
			message = fmt.Sprintf("%s respondeu HTTP %d", request.URL.Redacted(), response.StatusCode)
		}
		return response.StatusCode, message, fmt.Errorf("%s respondeu HTTP %d", request.URL.Redacted(), response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1024*1024)).Decode(target); err != nil {
		return response.StatusCode, "", err
	}
	return response.StatusCode, "", nil
}

func (s *Server) installationCredentialForUpdates(ctx context.Context) (string, error) {
	state, err := s.queries.GetLicenseState(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errors.New("a instalação ainda não foi ativada no portal")
	}
	if err != nil {
		return "", err
	}
	credential := nullStringValue(state.InstallationCredential)
	if credential == "" {
		return "", errors.New("credencial de licenciamento ausente; reative a instalação")
	}
	return credential, nil
}

func (s *Server) performServerUpdateCheck(ctx context.Context) (serverUpdateState, error) {
	s.serverUpdateMu.Lock()
	defer s.serverUpdateMu.Unlock()
	return s.performServerUpdateCheckLocked(ctx)
}

func (s *Server) performServerUpdateCheckLocked(ctx context.Context) (serverUpdateState, error) {
	state := s.reconcileServerUpdateState(ctx)
	previousStatus := state.Status
	previousVersion := serverUpdateAvailableVersion(state)
	if state.Status == "downloading" || state.Status == "installing" {
		return state, nil
	}
	now := time.Now().UnixMilli()
	state.LastCheckedAt = now
	state.CurrentVersion = s.version
	state.Supported = serverupdate.Supported()
	if !state.Supported {
		state.Status = "unsupported"
		state.LastError = "a autoatualização do servidor não é suportada nesta plataforma"
		state.Update = nil
		s.writeServerUpdateState(ctx, state)
		return state, errors.New(state.LastError)
	}
	if strings.TrimSpace(s.cfg.UpdatePublicKey) == "" {
		state.Status = "unknown"
		state.LastError = "chave pública de verificação de atualizações não configurada"
		s.writeServerUpdateState(ctx, state)
		return state, errors.New(state.LastError)
	}
	osType, arch := serverupdate.PortalPlatform()
	var portalResponse portalServerUpdateResponse
	var fetchErr error
	var portalMessage string
	if manifestURL := strings.TrimSpace(s.cfg.UpdateManifestURL); manifestURL != "" {
		// Fluxo de código aberto: manifesto estático único, sem credencial
		// de instalação; o servidor filtra os artefatos localmente.
		var catalog serverUpdateCatalog
		_, portalMessage, fetchErr = s.getAbsoluteJSON(ctx, manifestURL, "", &catalog)
		if fetchErr == nil {
			portalResponse = serverUpdateCatalogResponse(&catalog, osType, arch)
		}
	} else {
		credential, credErr := s.installationCredentialForUpdates(ctx)
		if credErr != nil {
			state.LastError = credErr.Error()
			s.writeServerUpdateState(ctx, state)
			return state, credErr
		}
		path := fmt.Sprintf("/api/v1/server-updates/latest?os=%s&arch=%s&current_version=%s", url.QueryEscape(osType), url.QueryEscape(arch), url.QueryEscape(s.version))
		_, portalMessage, fetchErr = s.getPortalJSON(ctx, path, credential, &portalResponse)
	}
	if fetchErr != nil {
		message := "falha de comunicação com o portal de atualizações"
		if portalMessage != "" {
			message = portalMessage
		}
		state.Status = "failed"
		state.LastError = message
		s.writeServerUpdateState(ctx, state)
		return state, fmt.Errorf("verificar atualização do servidor: %w", fetchErr)
	}
	if !portalResponse.Supported {
		state.Status = "unsupported"
		state.Update = nil
		state.LastError = "o portal não possui canal de atualização para esta plataforma"
		s.writeServerUpdateState(ctx, state)
		return state, errors.New(state.LastError)
	}
	if portalResponse.Update == nil {
		state.Status = "current"
		state.Update = nil
		state.LastError = ""
		s.writeServerUpdateState(ctx, state)
		return state, nil
	}
	candidate := *portalResponse.Update
	if err := s.validateServerUpdateInfo(candidate); err != nil {
		state.Status = "failed"
		state.LastError = "metadados de atualização inválidos: " + err.Error()
		s.writeServerUpdateState(ctx, state)
		return state, err
	}
	if err := updatemeta.VerifyServer(serverUpdateManifest(candidate), s.cfg.UpdatePublicKey); err != nil {
		state.Status = "failed"
		state.LastError = "assinatura dos metadados de atualização inválida"
		s.writeServerUpdateState(ctx, state)
		return state, err
	}
	if !updatemeta.IsNewer(candidate.Version, s.version) {
		state.Status = "current"
		state.Update = nil
		state.LastError = ""
		s.writeServerUpdateState(ctx, state)
		return state, nil
	}
	state.Status = "available"
	state.Update = &candidate
	state.LastError = ""
	s.writeServerUpdateState(ctx, state)
	if previousStatus != "available" || previousVersion != candidate.Version {
		s.audit(ctx, sql.NullString{}, "server.update_available", "server", "local", map[string]any{
			"current_version": s.version,
			"target_version":  candidate.Version,
			"artifact_id":     candidate.ArtifactID,
			"sha256":          candidate.SHA256,
		}, "")
	}
	return state, nil
}

func (s *Server) serverUpdateWorkDir() string {
	fallback := filepath.Join(filepath.Dir(s.cfg.DatabasePath), "server-updates")
	if s.cfg.DatabasePath == ":memory:" {
		fallback = filepath.Join(os.TempDir(), "dmc-server-updates")
	}
	return serverupdate.UpdateWorkDir(fallback)
}

func serverUpdateInstallInterruptedMessage() string {
	if runtime.GOOS == "linux" {
		return "o servidor reiniciou sem concluir a atualização; revise o log do helper systemd de atualização e o backup local de contingência anterior à atualização"
	}
	return "o servidor reiniciou sem concluir a atualização; revise o log do Windows Installer e o backup local de contingência anterior à atualização"
}

func (s *Server) updateServerUpdateProgress(ctx context.Context, info serverUpdateInfo, stage string, downloadedBytes uint64) {
	state := s.readServerUpdateState(ctx)
	if state.Update == nil || state.Update.Version != info.Version || (state.Status != "downloading" && state.Status != "installing") {
		return
	}
	state.ProgressStage = stage
	state.DownloadedBytes = downloadedBytes
	state.ProgressUpdatedAt = time.Now().UnixMilli()
	s.writeServerUpdateState(ctx, state)
}

type serverUpdateProgressReader struct {
	reader     io.Reader
	written    uint64
	lastReport time.Time
	report     func(uint64)
}

func (r *serverUpdateProgressReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n <= 0 {
		return n, err
	}
	r.written += uint64(n)
	now := time.Now()
	if now.Sub(r.lastReport) >= 250*time.Millisecond {
		r.lastReport = now
		r.report(r.written)
	}
	return n, err
}

func (s *Server) downloadServerUpdatePackage(ctx context.Context, info serverUpdateInfo, credential, destinationDir string) (string, error) {
	if err := updatemeta.VerifyServer(serverUpdateManifest(info), s.cfg.UpdatePublicKey); err != nil {
		return "", err
	}
	endpoint := info.DownloadPath
	parsed, parseErr := url.Parse(endpoint)
	isAbsolute := parseErr == nil && parsed.Scheme == "https" && parsed.Host != ""
	if !isAbsolute {
		endpoint = s.licensePortalURL(info.DownloadPath)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	if credential != "" && !isAbsolute {
		request.Header.Set("Authorization", "Bearer "+credential)
	}
	client := &http.Client{Timeout: 15 * time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("baixar pacote de atualização do servidor: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("baixar pacote de atualização do servidor em %s: HTTP %d", request.URL.Redacted(), response.StatusCode)
	}
	if err := os.MkdirAll(destinationDir, 0o700); err != nil {
		return "", err
	}
	if err := serverupdate.SecurePrivateDirectory(destinationDir); err != nil {
		return "", err
	}
	finalPath := filepath.Join(destinationDir, info.FileName)
	temporaryPath := finalPath + ".download"
	_ = os.Remove(temporaryPath)
	file, err := os.OpenFile(temporaryPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	removeTemporary := true
	defer func() {
		_ = file.Close()
		if removeTemporary {
			_ = os.Remove(temporaryPath)
		}
	}()
	hash := sha256.New()
	progressReader := &serverUpdateProgressReader{
		reader: io.LimitReader(response.Body, int64(info.SizeBytes)+1),
		report: func(downloaded uint64) {
			s.updateServerUpdateProgress(ctx, info, "download", downloaded)
		},
	}
	written, err := io.Copy(io.MultiWriter(file, hash), progressReader)
	if err != nil {
		return "", fmt.Errorf("gravar pacote de atualização do servidor: %w", err)
	}
	s.updateServerUpdateProgress(ctx, info, "verify", uint64(written))
	if uint64(written) != info.SizeBytes {
		return "", fmt.Errorf("tamanho do pacote baixado diverge do manifesto: esperado=%d recebido=%d", info.SizeBytes, written)
	}
	if actual := hex.EncodeToString(hash.Sum(nil)); actual != strings.ToLower(info.SHA256) {
		return "", errors.New("sha256 do pacote baixado diverge do manifesto assinado")
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	_ = os.Remove(finalPath)
	if err := os.Rename(temporaryPath, finalPath); err != nil {
		return "", err
	}
	removeTemporary = false
	return finalPath, nil
}

func createPreUpdateBackup(ctx context.Context, db *sql.DB, configSnapshot any, workDir, currentVersion, targetVersion string) (string, error) {
	backupDir := filepath.Join(workDir, "rollback")
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return "", err
	}
	if err := serverupdate.SecurePrivateDirectory(backupDir); err != nil {
		return "", err
	}
	randomKey := make([]byte, 32)
	if _, err := rand.Read(randomKey); err != nil {
		return "", fmt.Errorf("gerar senha aleatória do backup de contingência: %w", err)
	}
	passphrase := base64.RawURLEncoding.EncodeToString(randomKey)
	timestamp := time.Now().UTC().Format("20060102T150405Z")
	name := fmt.Sprintf("dmc-server-before-%s-to-%s-%s.dmcbackup", strings.ReplaceAll(currentVersion, ".", "-"), strings.ReplaceAll(targetVersion, ".", "-"), timestamp)
	backupPath := filepath.Join(backupDir, name)
	file, err := os.OpenFile(backupPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	removeBackup := true
	defer func() {
		_ = file.Close()
		if removeBackup {
			_ = os.Remove(backupPath)
		}
	}()
	if _, err := dmbackup.Create(ctx, db, passphrase, currentVersion, configSnapshot, file); err != nil {
		return "", err
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	keyPath := backupPath + ".key"
	if err := os.WriteFile(keyPath, []byte(passphrase+"\n"), 0o600); err != nil {
		_ = os.Remove(keyPath)
		_ = os.Remove(backupPath)
		return "", fmt.Errorf("gravar senha local do backup de contingência: %w", err)
	}
	removeBackup = false
	return backupPath, nil
}

type applyServerUpdateRequest struct {
	Version         string `json:"version"`
	ContractVersion string `json:"contract_version,omitempty"`
}

// startServerUpdate inicia a aplicação da atualização disponível. Quando o
// artefato está vinculado a uma versão contratual do EULA diferente da aceita
// anteriormente nesta instalação, acceptedContractVersion deve repeti-la —
// a confirmação enviada pelo console após o aviso contratual constitui o
// aceite, que fica persistido e auditado.
func (s *Server) startServerUpdate(ctx context.Context, requestedVersion, acceptedContractVersion, actorUserID, ip string) (serverUpdateState, error) {
	s.serverUpdateMu.Lock()
	state := s.reconcileServerUpdateState(ctx)
	if !state.Supported {
		s.serverUpdateMu.Unlock()
		return state, errors.New("autoatualização do servidor não suportada nesta plataforma")
	}
	if state.Status != "available" || state.Update == nil {
		s.serverUpdateMu.Unlock()
		return state, errors.New("não há uma atualização de servidor disponível para aplicar")
	}
	if requestedVersion == "" || requestedVersion != state.Update.Version {
		s.serverUpdateMu.Unlock()
		return state, errors.New("a versão confirmada não corresponde à atualização disponível; verifique novamente")
	}
	info := *state.Update
	if err := s.validateServerUpdateInfo(info); err != nil {
		s.serverUpdateMu.Unlock()
		return state, err
	}
	if err := updatemeta.VerifyServer(serverUpdateManifest(info), s.cfg.UpdatePublicKey); err != nil {
		s.serverUpdateMu.Unlock()
		return state, err
	}
	if info.ContractVersion != "" && info.ContractVersion != state.AcceptedContractVersion && acceptedContractVersion != info.ContractVersion {
		s.serverUpdateMu.Unlock()
		return state, fmt.Errorf("a atualização está vinculada à versão contratual %s do EULA — confirme o aceite no aviso contratual para prosseguir", info.ContractVersion)
	}
	// Credencial de instalação só é exigida para downloads relativos ao
	// portal legado; URLs absolutas (manifesto estático) são públicas.
	credential := ""
	if parsed, parseErr := url.Parse(info.DownloadPath); parseErr != nil || parsed.Scheme != "https" || parsed.Host == "" {
		var credErr error
		credential, credErr = s.installationCredentialForUpdates(ctx)
		if credErr != nil {
			s.serverUpdateMu.Unlock()
			return state, credErr
		}
	}
	workDir := s.serverUpdateWorkDir()
	now := time.Now().UnixMilli()
	state.Status = "downloading"
	state.StartedAt = now
	state.OperationInstance = s.serverUpdateInstance
	state.ProgressStage = "download"
	state.DownloadedBytes = 0
	state.ProgressUpdatedAt = now
	state.LastError = ""
	if info.ContractVersion != "" && info.ContractVersion != state.AcceptedContractVersion {
		state.AcceptedContractVersion = info.ContractVersion
		s.audit(ctx, nullString(actorUserID), "server.contract_version_accepted", "server", "local", map[string]any{
			"contract_version": info.ContractVersion,
			"contract_url":     info.ContractURL,
			"target_version":   info.Version,
		}, ip)
	}
	s.writeServerUpdateState(ctx, state)
	s.audit(ctx, nullString(actorUserID), "server.update_requested", "server", "local", map[string]any{
		"current_version": s.version,
		"target_version":  info.Version,
		"artifact_id":     info.ArtifactID,
		"sha256":          info.SHA256,
	}, ip)
	s.serverUpdateMu.Unlock()

	go func() {
		operationCtx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		s.finishServerUpdate(operationCtx, info, credential, workDir, actorUserID, ip)
	}()
	return state, nil
}

func (s *Server) failServerUpdateOperation(ctx context.Context, stage string, info serverUpdateInfo, actorUserID, ip string, err error) serverUpdateState {
	state := s.readServerUpdateState(ctx)
	if state.Update == nil || state.Update.Version != info.Version || (state.Status != "downloading" && state.Status != "installing") {
		return state
	}
	state.Status = "available"
	state.StartedAt = 0
	state.OperationInstance = ""
	state.LastError = err.Error()
	clearServerUpdateProgress(&state)
	s.writeServerUpdateState(ctx, state)
	s.audit(ctx, nullString(actorUserID), "server.update_failed", "server", "local", map[string]any{"target_version": info.Version, "stage": stage, "error": err.Error()}, ip)
	return state
}

func (s *Server) finishServerUpdate(ctx context.Context, info serverUpdateInfo, credential, workDir, actorUserID, ip string) {
	packagePath, err := s.downloadServerUpdatePackage(ctx, info, credential, workDir)
	if err != nil {
		s.failServerUpdateOperation(ctx, "download", info, actorUserID, ip, err)
		return
	}
	backupCreated := false
	if s.cfg.DatabasePath != ":memory:" {
		s.updateServerUpdateProgress(ctx, info, "backup", info.SizeBytes)
		backupPath, err := createPreUpdateBackup(ctx, s.db, s.cfg, workDir, s.version, info.Version)
		if err != nil {
			s.failServerUpdateOperation(ctx, "backup", info, actorUserID, ip, err)
			return
		}
		backupCreated = backupPath != ""
	}

	state := s.readServerUpdateState(ctx)
	if state.Update == nil || state.Update.Version != info.Version || state.Status != "downloading" {
		return
	}
	state.Status = "installing"
	state.StartedAt = time.Now().UnixMilli()
	state.OperationInstance = ""
	state.ProgressStage = "install"
	state.DownloadedBytes = info.SizeBytes
	state.ProgressUpdatedAt = time.Now().UnixMilli()
	state.LastError = ""
	s.writeServerUpdateState(ctx, state)

	logDir := filepath.Join(workDir, "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		s.failServerUpdateOperation(ctx, "prepare_installer", info, actorUserID, ip, err)
		return
	}
	logPath := filepath.Join(logDir, fmt.Sprintf("server-update-%s-%s.log", strings.ReplaceAll(info.Version, ".", "-"), time.Now().UTC().Format("20060102T150405Z")))
	if err := serverupdate.WriteInstallerMetadata(packagePath, serverUpdateManifest(info)); err != nil {
		s.failServerUpdateOperation(ctx, "prepare_installer", info, actorUserID, ip, err)
		return
	}
	if err := serverupdate.StartInstaller(packagePath, logPath); err != nil {
		s.failServerUpdateOperation(ctx, "start_installer", info, actorUserID, ip, err)
		return
	}
	s.audit(ctx, nullString(actorUserID), "server.update_installer_started", "server", "local", map[string]any{
		"current_version": s.version,
		"target_version":  info.Version,
		"artifact_id":     info.ArtifactID,
		"sha256":          info.SHA256,
		"backup":          backupCreated,
	}, ip)
}

func publicServerUpdateState(state serverUpdateState) serverUpdateState {
	state.OperationInstance = ""
	state.ContractChanged = state.Update != nil && state.Update.ContractVersion != "" && state.Update.ContractVersion != state.AcceptedContractVersion
	return state
}

func (s *Server) handleGetServerUpdateStatus(w http.ResponseWriter, r *http.Request) {
	state := s.reconcileServerUpdateState(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"server_update": publicServerUpdateState(state)})
}

func (s *Server) handleCheckServerUpdate(w http.ResponseWriter, r *http.Request) {
	state, err := s.performServerUpdateCheck(r.Context())
	current, _ := currentAuth(r)
	if err != nil {
		s.audit(r.Context(), nullString(current.User.ID), "server.update_check_failed", "server", "local", map[string]any{"error": err.Error()}, requestIP(r))
		writeError(w, http.StatusBadGateway, "server_update_check_failed", state.LastError)
		return
	}
	s.audit(r.Context(), nullString(current.User.ID), "server.update_checked", "server", "local", map[string]any{"status": state.Status, "available_version": serverUpdateAvailableVersion(state)}, requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"server_update": publicServerUpdateState(state)})
}

func serverUpdateAvailableVersion(state serverUpdateState) string {
	if state.Update == nil {
		return ""
	}
	return state.Update.Version
}

func (s *Server) handleApplyServerUpdate(w http.ResponseWriter, r *http.Request) {
	var request applyServerUpdateRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	request.Version = strings.TrimSpace(request.Version)
	request.ContractVersion = strings.TrimSpace(request.ContractVersion)
	current, _ := currentAuth(r)
	state, err := s.startServerUpdate(r.Context(), request.Version, request.ContractVersion, current.User.ID, requestIP(r))
	if err != nil {
		writeError(w, http.StatusConflict, "server_update_not_started", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"server_update": publicServerUpdateState(state)})
}

func (s *Server) ServerUpdateCheckLoop(ctx context.Context) {
	initial := time.NewTimer(30 * time.Second)
	select {
	case <-ctx.Done():
		initial.Stop()
		return
	case <-initial.C:
		_, err := s.performServerUpdateCheck(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			s.logger.Warn("verificação inicial de atualização do servidor falhou", "error", err)
		}
	}
	ticker := time.NewTicker(serverUpdateCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, err := s.performServerUpdateCheck(ctx)
			if err != nil && !errors.Is(err, context.Canceled) {
				s.logger.Warn("verificação periódica de atualização do servidor falhou", "error", err)
			}
		}
	}
}
