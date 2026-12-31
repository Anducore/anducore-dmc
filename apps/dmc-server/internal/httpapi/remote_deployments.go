package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/deploy"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

const (
	maxRemoteDeploymentTargets   = 100
	remoteDeploymentParallelism  = 5
	remoteDeploymentCodeValidity = 24 * time.Hour
)

var hostPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,253}$`)

type remoteDeploymentTargetRequest struct {
	Host               string `json:"host"`
	OSType             string `json:"os_type"`
	Port               int    `json:"port"`
	Username           string `json:"username"`
	AuthMethod         string `json:"auth_method"`
	Password           string `json:"password"`
	PrivateKey         string `json:"private_key"`
	Passphrase         string `json:"passphrase"`
	UseTLS             bool   `json:"use_tls"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
	Protocol           string `json:"protocol"`
	SSHHostKeySHA256   string `json:"ssh_host_key_sha256"`
}

type createRemoteDeploymentRequest struct {
	Label             string                          `json:"label"`
	ServerURL         string                          `json:"server_url"`
	AllowInsecureHTTP bool                            `json:"allow_insecure_http"`
	Targets           []remoteDeploymentTargetRequest `json:"targets"`
}

func validateRemoteTarget(target remoteDeploymentTargetRequest) error {
	if !hostPattern.MatchString(strings.TrimSpace(target.Host)) {
		return fmt.Errorf("host inválido: %q", target.Host)
	}
	if target.OSType != "windows" && target.OSType != "linux" {
		return fmt.Errorf("sistema operacional inválido para %s (use windows ou linux)", target.Host)
	}
	if target.Port < 0 || target.Port > 65535 {
		return fmt.Errorf("porta inválida para %s", target.Host)
	}
	if strings.TrimSpace(target.Username) == "" || len(target.Username) > 256 {
		return fmt.Errorf("usuário inválido para %s", target.Host)
	}
	switch target.OSType {
	case "windows":
		protocol := target.Protocol
		if protocol == "" {
			protocol = "winrm"
		}
		if protocol != "winrm" && protocol != "smb_rpc" {
			return fmt.Errorf("método de acesso inválido para %s (use winrm ou smb_rpc)", target.Host)
		}
		method := target.AuthMethod
		if method == "" {
			method = "ntlm"
		}
		if method != "ntlm" && method != "basic" {
			return fmt.Errorf("método de autenticação WinRM inválido para %s", target.Host)
		}
		if protocol == "winrm" && method == "basic" && !target.UseTLS {
			return fmt.Errorf("autenticação Basic exige HTTPS no destino %s", target.Host)
		}
		if target.Password == "" {
			return fmt.Errorf("senha obrigatória para %s", target.Host)
		}
	case "linux":
		method := target.AuthMethod
		if method == "" {
			method = "password"
		}
		if method != "password" && method != "key" {
			return fmt.Errorf("método de autenticação SSH inválido para %s", target.Host)
		}
		if method == "password" && target.Password == "" {
			return fmt.Errorf("senha obrigatória para %s", target.Host)
		}
		if method == "key" && target.PrivateKey == "" {
			return fmt.Errorf("chave privada obrigatória para %s", target.Host)
		}
		if strings.TrimSpace(target.SSHHostKeySHA256) == "" {
			return fmt.Errorf("fingerprint da host key SSH obrigatório para %s; use a descoberta de host key antes de implantar", target.Host)
		}
		if _, err := deploy.NormalizeHostKeyFingerprint(target.SSHHostKeySHA256); err != nil {
			return fmt.Errorf("fingerprint da host key SSH inválido para %s", target.Host)
		}
	}
	return nil
}

func (s *Server) linuxDeploymentArtifacts() map[string]string {
	artifacts := map[string]string{}
	for _, arch := range []string{"amd64", "arm64"} {
		directory := filepath.Join(s.cfg.UpdateRoot, "linux", arch)
		entries, err := os.ReadDir(directory)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".deb") {
				artifacts[arch] = filepath.Join(directory, entry.Name())
				break
			}
		}
	}
	return artifacts
}

func (s *Server) deploymentArtifacts() deploy.Artifacts {
	artifacts := deploy.Artifacts{LinuxDEBPaths: s.linuxDeploymentArtifacts()}
	if manifest, err := s.loadAgentUpdateManifest(agentUpdatePlatform{OSType: "windows", Arch: "x64"}); err == nil {
		artifacts.WindowsMSIPath = filepath.Join(s.cfg.UpdateRoot, "windows", "x64", manifest.FileName)
		artifacts.WindowsMSISHA256 = strings.ToLower(manifest.SHA256)
		artifacts.WindowsMSISizeBytes = manifest.SizeBytes
	}
	if manifest, err := s.loadAgentUpdateManifest(agentUpdatePlatform{OSType: "windows", Arch: "x64-legacy"}); err == nil {
		artifacts.WindowsLegacyMSIPath = filepath.Join(s.cfg.UpdateRoot, "windows", "x64-legacy", manifest.FileName)
		artifacts.WindowsLegacyMSISHA256 = strings.ToLower(manifest.SHA256)
		artifacts.WindowsLegacyMSISizeBytes = manifest.SizeBytes
	}
	return artifacts
}

func (s *Server) handleGetRemoteDeploymentCapabilities(w http.ResponseWriter, r *http.Request) {
	artifacts := s.deploymentArtifacts()
	linux := map[string]bool{}
	for arch := range artifacts.LinuxDEBPaths {
		linux[arch] = true
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"windows_msi_available":        artifacts.WindowsMSIPath != "",
		"windows_legacy_msi_available": artifacts.WindowsLegacyMSIPath != "",
		"linux_deb_available":          linux,
		"update_root":                  s.cfg.UpdateRoot,
	})
}

type scanSSHHostKeyRequest struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

// handleScanSSHHostKey descobre a host key pública de um destino Linux para
// que o administrador a confira e aprove explicitamente antes da instalação.
// A sonda não autentica e não recebe credenciais.
func (s *Server) handleScanSSHHostKey(w http.ResponseWriter, r *http.Request) {
	var request scanSSHHostKeyRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	host := strings.TrimSpace(strings.ToLower(request.Host))
	if !hostPattern.MatchString(host) {
		writeError(w, http.StatusBadRequest, "invalid_host", "host inválido")
		return
	}
	if request.Port < 0 || request.Port > 65535 {
		writeError(w, http.StatusBadRequest, "invalid_port", "porta inválida")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	fingerprint, keyType, err := deploy.ScanSSHHostKey(ctx, host, request.Port)
	if err != nil {
		writeError(w, http.StatusBadGateway, "host_key_scan_failed", err.Error())
		return
	}
	port := request.Port
	if port == 0 {
		port = 22
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"host": host, "port": port, "fingerprint_sha256": fingerprint, "key_type": keyType,
	})
}

// batchCreationError descreve uma falha de validação/criação de lote com o
// status HTTP e o código de erro que a API deve devolver.
type batchCreationError struct {
	status  int
	code    string
	message string
}

// createRemoteDeploymentBatch valida e cria um lote de implantação remota,
// registrando código de ativação dedicado, alvos, auditoria e a goroutine de
// execução. É compartilhado pela criação direta e pela retentativa de alvos
// sem sucesso. Em caso de erro, retorna batchCreationError com os dados da
// resposta HTTP apropriada.
func (s *Server) createRemoteDeploymentBatch(r *http.Request, request createRemoteDeploymentRequest) (storegen.RemoteDeployment, *batchCreationError) {
	if len(request.Label) > 120 {
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusBadRequest, code: "invalid_label", message: "rótulo muito longo"}
	}
	serverURL := strings.TrimRight(strings.TrimSpace(request.ServerURL), "/")
	if serverURL == "" || (!strings.HasPrefix(serverURL, "http://") && !strings.HasPrefix(serverURL, "https://")) {
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusBadRequest, code: "invalid_server_url", message: "informe o endereço do servidor começando com http:// ou https://"}
	}
	if len(request.Targets) == 0 {
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusBadRequest, code: "no_targets", message: "informe ao menos um dispositivo de destino"}
	}
	if len(request.Targets) > maxRemoteDeploymentTargets {
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusBadRequest, code: "too_many_targets", message: fmt.Sprintf("um lote aceita no máximo %d dispositivos", maxRemoteDeploymentTargets)}
	}
	seenHosts := map[string]bool{}
	for index, target := range request.Targets {
		request.Targets[index].Host = strings.TrimSpace(strings.ToLower(target.Host))
		if request.Targets[index].OSType == "linux" {
			fingerprint, err := deploy.NormalizeHostKeyFingerprint(request.Targets[index].SSHHostKeySHA256)
			if err == nil {
				request.Targets[index].SSHHostKeySHA256 = fingerprint
			}
		}
		if err := validateRemoteTarget(request.Targets[index]); err != nil {
			return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusBadRequest, code: "invalid_target", message: err.Error()}
		}
		key := fmt.Sprintf("%s|%d|%s", request.Targets[index].Host, request.Targets[index].Port, request.Targets[index].OSType)
		if seenHosts[key] {
			return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusBadRequest, code: "duplicate_target", message: "há dispositivos duplicados no lote"}
		}
		seenHosts[key] = true
	}

	artifacts := s.deploymentArtifacts()
	needsWindows := false
	for _, target := range request.Targets {
		if target.OSType == "windows" {
			needsWindows = true
		}
	}
	if needsWindows && artifacts.WindowsMSIPath == "" {
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusConflict, code: "windows_package_unavailable", message: "o pacote MSI do agente não está disponível no servidor"}
	}

	// As credenciais dos alvos permanecem apenas na memória desta requisição e
	// das goroutines de instalação; nunca são persistidas.
	current, _ := currentAuth(r)
	now := time.Now()

	codePlain, err := auth.NewEnrollmentCode()
	if err != nil {
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusInternalServerError, code: "internal_error", message: "erro interno"}
	}
	codeCiphertext, err := s.encryptEnrollmentCode(r.Context(), codePlain)
	if err != nil {
		s.logger.Error("cifrar cópia do código de implantação", "error", err)
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusInternalServerError, code: "internal_error", message: "erro interno"}
	}
	codeID, err := auth.NewID("enc")
	if err != nil {
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusInternalServerError, code: "internal_error", message: "erro interno"}
	}
	deploymentID, err := auth.NewID("dep")
	if err != nil {
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusInternalServerError, code: "internal_error", message: "erro interno"}
	}
	codeLabel := fmt.Sprintf("Implantação remota %s", deploymentID)
	if _, err := s.queries.CreateEnrollmentCode(r.Context(), storegen.CreateEnrollmentCodeParams{
		ID:             codeID,
		CodeHash:       auth.HashToken(auth.NormalizeEnrollmentCode(codePlain)),
		CodeCiphertext: codeCiphertext,
		Label:          nullString(codeLabel),
		ExpiresAt:      now.Add(remoteDeploymentCodeValidity).UnixMilli(),
		MaxUses:        int64(len(request.Targets)),
		CreatedBy:      nullString(current.User.ID),
		CreatedAt:      now.UnixMilli(),
	}); err != nil {
		s.logger.Error("criar código de ativação de implantação", "error", err)
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusInternalServerError, code: "internal_error", message: "erro interno"}
	}

	deployment, err := s.queries.CreateRemoteDeployment(r.Context(), storegen.CreateRemoteDeploymentParams{
		ID:                deploymentID,
		Label:             nullString(strings.TrimSpace(request.Label)),
		ServerUrl:         serverURL,
		AllowInsecureHttp: boolToInt64(request.AllowInsecureHTTP),
		Status:            "pending",
		TotalTargets:      int64(len(request.Targets)),
		EnrollmentCodeID:  nullString(codeID),
		CreatedBy:         nullString(current.User.ID),
		CreatedAt:         now.UnixMilli(),
	})
	if err != nil {
		s.logger.Error("criar implantação remota", "error", err)
		return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusInternalServerError, code: "internal_error", message: "erro interno"}
	}

	targetIDs := make([]string, 0, len(request.Targets))
	for _, target := range request.Targets {
		targetID, err := auth.NewID("det")
		if err != nil {
			return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusInternalServerError, code: "internal_error", message: "erro interno"}
		}
		authMethod := target.AuthMethod
		if authMethod == "" {
			if target.OSType == "windows" {
				authMethod = "ntlm"
			} else {
				authMethod = "password"
			}
		}
		port := target.Port
		if port == 0 {
			switch {
			case target.OSType == "windows" && target.UseTLS:
				port = 5986
			case target.OSType == "windows":
				port = 5985
			default:
				port = 22
			}
		}
		if err := s.queries.CreateRemoteDeploymentTarget(r.Context(), storegen.CreateRemoteDeploymentTargetParams{
			ID:                 targetID,
			DeploymentID:       deploymentID,
			Host:               target.Host,
			OsType:             target.OSType,
			Port:               int64(port),
			Username:           target.Username,
			AuthMethod:         authMethod,
			Protocol:           target.Protocol,
			UseTls:             boolToInt64(target.UseTLS),
			InsecureSkipVerify: boolToInt64(target.InsecureSkipVerify),
			SshHostKeySha256:   target.SSHHostKeySHA256,
			Status:             "pending",
			CreatedAt:          now.UnixMilli(),
		}); err != nil {
			s.logger.Error("criar alvo de implantação", "error", err)
			return storegen.RemoteDeployment{}, &batchCreationError{status: http.StatusInternalServerError, code: "internal_error", message: "erro interno"}
		}
		targetIDs = append(targetIDs, targetID)
	}

	s.audit(r.Context(), nullString(current.User.ID), "deployment.remote_created", "remote_deployment", deploymentID, map[string]any{
		"label":         request.Label,
		"server_url":    serverURL,
		"total_targets": len(request.Targets),
	}, requestIP(r))

	// O contexto cancelável do lote é registrado antes da goroutine iniciar,
	// para que um cancelamento imediato encontre a função já disponível.
	batchCtx, cancelBatch := context.WithCancel(context.Background())
	s.deploymentCancels.Store(deploymentID, cancelBatch)
	go s.runRemoteDeployment(batchCtx, deploymentID, request.Targets, targetIDs, 0, 0, deploy.Options{
		ServerURL:         serverURL,
		AllowInsecureHTTP: request.AllowInsecureHTTP,
		EnrollmentCode:    codePlain,
		Artifacts:         artifacts,
	})

	return deployment, nil
}

func (s *Server) handleCreateRemoteDeployment(w http.ResponseWriter, r *http.Request) {
	var request createRemoteDeploymentRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	deployment, batchErr := s.createRemoteDeploymentBatch(r, request)
	if batchErr != nil {
		writeError(w, batchErr.status, batchErr.code, batchErr.message)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":            deployment.ID,
		"status":        deployment.Status,
		"total_targets": deployment.TotalTargets,
		"created_at":    deployment.CreatedAt,
	})
}

func boolToInt64(value bool) int64 {
	if value {
		return 1
	}
	return 0
}

func (s *Server) updateTargetProgress(targetID, status, stageName, detail string, startedAt, finishedAt sql.NullInt64) {
	err := s.queries.UpdateRemoteDeploymentTargetProgress(context.Background(), storegen.UpdateRemoteDeploymentTargetProgressParams{
		ID:         targetID,
		Status:     status,
		Stage:      stageName,
		Detail:     nullString(detail),
		StartedAt:  startedAt,
		FinishedAt: finishedAt,
	})
	if err != nil {
		s.logger.Error("atualizar progresso de alvo de implantação", "target_id", targetID, "error", err)
	}
}

// runRemoteDeployment executa o lote. O batchCtx é o contexto cancelável do
// lote, criado e registrado em deploymentCancels pelo criador do lote: alvos
// ainda não iniciados abortam imediatamente e alvos em andamento têm a
// operação interrompida na melhor oportunidade possível.
func (s *Server) runRemoteDeployment(batchCtx context.Context, deploymentID string, targets []remoteDeploymentTargetRequest, targetIDs []string, initialSucceeded, initialFailed int64, opts deploy.Options) {
	defer func() {
		s.deploymentCancels.Delete(deploymentID)
	}()
	ctx := context.Background()
	now := time.Now().UnixMilli()
	if err := s.queries.UpdateRemoteDeploymentStatus(ctx, storegen.UpdateRemoteDeploymentStatusParams{
		ID:               deploymentID,
		Status:           "running",
		StartedAt:        nullInt64(now, true),
		FinishedAt:       sql.NullInt64{},
		SucceededTargets: initialSucceeded,
		FailedTargets:    initialFailed,
	}); err != nil {
		s.logger.Error("iniciar implantação remota", "error", err)
	}

	var wg sync.WaitGroup
	semaphore := make(chan struct{}, remoteDeploymentParallelism)
	var mu sync.Mutex
	succeeded := initialSucceeded
	failed := initialFailed

	for index, target := range targets {
		target := target
		targetID := targetIDs[index]
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-batchCtx.Done():
				mu.Lock()
				s.updateTargetProgress(targetID, "canceled", "", "instalação cancelada antes de iniciar", sql.NullInt64{}, nullInt64(time.Now().UnixMilli(), true))
				mu.Unlock()
				return
			}

			if batchCtx.Err() != nil {
				mu.Lock()
				s.updateTargetProgress(targetID, "canceled", "", "instalação cancelada antes de iniciar", sql.NullInt64{}, nullInt64(time.Now().UnixMilli(), true))
				mu.Unlock()
				return
			}

			started := time.Now().UnixMilli()
			s.updateTargetProgress(targetID, "running", "connecting", "", nullInt64(started, true), sql.NullInt64{})

			deployTarget := deploy.Target{
				Host:               target.Host,
				OSType:             target.OSType,
				Port:               target.Port,
				Username:           target.Username,
				AuthMethod:         target.AuthMethod,
				Password:           target.Password,
				PrivateKey:         target.PrivateKey,
				Passphrase:         target.Passphrase,
				UseTLS:             target.UseTLS,
				InsecureSkipVerify: target.InsecureSkipVerify,
				Protocol:           target.Protocol,
				HostKeySHA256:      target.SSHHostKeySHA256,
			}
			progress := func(stageName string) {
				s.updateTargetProgress(targetID, "running", stageName, "", nullInt64(started, true), sql.NullInt64{})
			}
			err := deploy.InstallTarget(batchCtx, deployTarget, opts, progress)
			finished := time.Now().UnixMilli()
			mu.Lock()
			switch {
			case err != nil && batchCtx.Err() != nil:
				// Alvo abortado pelo cancelamento do lote: se o instalador já
				// havia sido iniciado no destino, ele pode concluir mesmo assim.
				s.updateTargetProgress(targetID, "canceled", "", "instalação cancelada a pedido do usuário; se o instalador já havia iniciado no destino, o estado do dispositivo é incerto", nullInt64(started, true), nullInt64(finished, true))
			case err != nil:
				failed++
				s.updateTargetProgress(targetID, "failed", "", err.Error(), nullInt64(started, true), nullInt64(finished, true))
			default:
				succeeded++
				s.updateTargetProgress(targetID, "succeeded", "", "", nullInt64(started, true), nullInt64(finished, true))
			}
			mu.Unlock()
		}()
	}
	wg.Wait()

	cancelled := batchCtx.Err() != nil
	finalStatus := "succeeded"
	switch {
	case cancelled:
		finalStatus = "canceled"
	case succeeded == 0 && failed > 0:
		finalStatus = "failed"
	case failed > 0:
		finalStatus = "partial"
	}
	finishedAt := time.Now().UnixMilli()
	if err := s.queries.UpdateRemoteDeploymentStatus(ctx, storegen.UpdateRemoteDeploymentStatusParams{
		ID:               deploymentID,
		Status:           finalStatus,
		StartedAt:        nullInt64(now, true),
		FinishedAt:       nullInt64(finishedAt, true),
		SucceededTargets: int64(succeeded),
		FailedTargets:    int64(failed),
	}); err != nil {
		s.logger.Error("finalizar implantação remota", "error", err)
	}
	s.audit(ctx, sql.NullString{}, "deployment.remote_finished", "remote_deployment", deploymentID, map[string]any{
		"status":     finalStatus,
		"succeeded":  succeeded,
		"failed":     failed,
		"total":      len(targets),
		"server_url": opts.ServerURL,
	}, "")
}

// handleCancelRemoteDeployment aborta um lote em andamento. Alvos aguardando
// não iniciam; alvos em execução são interrompidos pelo cancelamento do
// contexto, o que pode levar alguns instantes conforme a etapa em curso.
func (s *Server) handleCancelRemoteDeployment(w http.ResponseWriter, r *http.Request) {
	deploymentID := chi.URLParam(r, "id")
	deployment, err := s.queries.GetRemoteDeploymentByID(r.Context(), deploymentID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "deployment_not_found", "implantação não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar implantação para cancelamento", "deployment_id", deploymentID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if deployment.Status != "pending" && deployment.Status != "running" {
		writeError(w, http.StatusConflict, "deployment_not_running", "o lote não está em andamento")
		return
	}
	cancelValue, found := s.deploymentCancels.Load(deploymentID)
	if !found {
		writeError(w, http.StatusConflict, "deployment_not_running", "o lote não está em execução neste processo do servidor")
		return
	}
	current, _ := currentAuth(r)
	s.audit(r.Context(), nullString(current.User.ID), "deployment.remote_cancel_requested", "remote_deployment", deploymentID, map[string]any{
		"label": nullStringValue(deployment.Label),
	}, requestIP(r))
	cancelValue.(context.CancelFunc)()
	// Marca os alvos não terminados como cancelados imediatamente: alvos
	// pendentes nunca iniciam, e alvos em andamento podem levar alguns
	// instantes para desenrolar a operação remota — quando isso acontece, o
	// estado final real (cancelado, falha ou até sucesso tardio) sobrescreve
	// esta marcação otimista.
	if err := s.queries.MarkRemoteDeploymentTargetsCanceled(r.Context(), storegen.MarkRemoteDeploymentTargetsCanceledParams{
		DeploymentID: deploymentID,
		Detail:       nullString("instalação cancelada a pedido do usuário; se o instalador já havia iniciado no destino, o estado do dispositivo é incerto"),
		FinishedAt:   nullInt64(time.Now().UnixMilli(), true),
	}); err != nil {
		s.logger.Error("marcar alvos cancelados", "deployment_id", deploymentID, "error", err)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "canceling"})
}

// retryRemoteDeploymentRequest carrega os segredos efêmeros necessários para
// recriar alvos sem sucesso. As credenciais nunca são persistidas — por isso
// precisam ser informadas novamente a cada retentativa, assim como na
// criação original do lote.
type retryRemoteDeploymentRequest struct {
	TargetIDs       []string `json:"target_ids"`
	WindowsPassword string   `json:"windows_password"`
	LinuxPassword   string   `json:"linux_password"`
	LinuxPrivateKey string   `json:"linux_private_key"`
	LinuxPassphrase string   `json:"linux_passphrase"`
}

// retryableTargetStatus indica se um alvo terminou sem sucesso e pode ser
// reexecutado em uma retentativa. Alvos bem-sucedidos nunca são repetidos:
// reinstalar sobre um agente funcional não tem propósito operacional.
func retryableTargetStatus(status string) bool {
	return status == "failed" || status == "interrupted" || status == "canceled"
}

func cloneRemoteDeploymentTargetWithSecrets(target storegen.RemoteDeploymentTarget, secrets retryRemoteDeploymentRequest) remoteDeploymentTargetRequest {
	cloned := remoteDeploymentTargetRequest{
		Host:               target.Host,
		OSType:             target.OsType,
		Port:               int(target.Port),
		Username:           target.Username,
		AuthMethod:         target.AuthMethod,
		UseTLS:             target.UseTls != 0,
		InsecureSkipVerify: target.InsecureSkipVerify != 0,
		Protocol:           target.Protocol,
		SSHHostKeySHA256:   target.SshHostKeySha256,
	}
	switch target.OsType {
	case "windows":
		cloned.Password = secrets.WindowsPassword
	case "linux":
		if target.AuthMethod == "key" {
			cloned.PrivateKey = secrets.LinuxPrivateKey
			cloned.Passphrase = secrets.LinuxPassphrase
		} else {
			cloned.Password = secrets.LinuxPassword
		}
	}
	return cloned
}

// handleRetryRemoteDeployment cria um novo lote clonando os alvos que
// terminaram sem sucesso (falha, interrupção ou cancelamento), reutilizando
// endereço do servidor, hosts, portas, usuários, métodos e parâmetros de
// conexão persistidos no lote original. Os segredos precisam ser informados
// novamente porque as credenciais de implantação são efêmeras por decisão de
// segurança e não existem mais no servidor.
func (s *Server) handleRetryRemoteDeployment(w http.ResponseWriter, r *http.Request) {
	var request retryRemoteDeploymentRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	deploymentID := chi.URLParam(r, "id")
	deployment, err := s.queries.GetRemoteDeploymentByID(r.Context(), deploymentID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "deployment_not_found", "implantação não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar implantação para retentativa", "deployment_id", deploymentID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if deployment.Status == "pending" || deployment.Status == "running" {
		writeError(w, http.StatusConflict, "deployment_still_running", "o lote ainda está em andamento; aguarde o término ou cancele antes de tentar novamente")
		return
	}
	targets, err := s.queries.ListRemoteDeploymentTargets(r.Context(), deploymentID)
	if err != nil {
		s.logger.Error("listar alvos para retentativa", "deployment_id", deploymentID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	selected := map[string]bool{}
	for _, id := range request.TargetIDs {
		selected[id] = true
	}
	newTargets := make([]remoteDeploymentTargetRequest, 0, len(targets))
	skipped := 0
	for _, target := range targets {
		if len(selected) > 0 && !selected[target.ID] {
			continue
		}
		if !retryableTargetStatus(target.Status) {
			skipped++
			continue
		}
		newTargets = append(newTargets, cloneRemoteDeploymentTargetWithSecrets(target, request))
	}
	if len(newTargets) == 0 {
		writeError(w, http.StatusConflict, "nothing_to_retry", "não há alvos sem sucesso para tentar novamente neste lote")
		return
	}

	label := "Retentativa"
	if base := strings.TrimSpace(nullStringValue(deployment.Label)); base != "" {
		label = "Retentativa de " + base
	} else {
		label = "Retentativa de " + deploymentID
	}
	if len(label) > 120 {
		label = label[:120]
	}
	newDeployment, batchErr := s.createRemoteDeploymentBatch(r, createRemoteDeploymentRequest{
		Label:             label,
		ServerURL:         deployment.ServerUrl,
		AllowInsecureHTTP: deployment.AllowInsecureHttp != 0,
		Targets:           newTargets,
	})
	if batchErr != nil {
		writeError(w, batchErr.status, batchErr.code, batchErr.message)
		return
	}
	current, _ := currentAuth(r)
	s.audit(r.Context(), nullString(current.User.ID), "deployment.remote_retry_created", "remote_deployment", newDeployment.ID, map[string]any{
		"source_deployment_id": deploymentID,
		"retried_targets":      len(newTargets),
		"skipped_targets":      skipped,
	}, requestIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                newDeployment.ID,
		"status":            newDeployment.Status,
		"total_targets":     newDeployment.TotalTargets,
		"created_at":        newDeployment.CreatedAt,
		"source_deployment": deploymentID,
	})
}

// handleResumeRemoteDeployment retoma o próprio lote interrompido por
// reinicialização do servidor. Por segurança, credenciais não são persistidas:
// a retomada é manual e exige que o administrador as informe novamente. Somente
// alvos marcados como interrupted voltam a executar; sucessos e falhas já
// conhecidos não são repetidos nem apagados do histórico.
func (s *Server) handleResumeRemoteDeployment(w http.ResponseWriter, r *http.Request) {
	var request retryRemoteDeploymentRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	deploymentID := chi.URLParam(r, "id")
	deployment, err := s.queries.GetRemoteDeploymentByID(r.Context(), deploymentID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "deployment_not_found", "implantação não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar implantação para retomada", "deployment_id", deploymentID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if deployment.Status != "interrupted" {
		writeError(w, http.StatusConflict, "deployment_not_interrupted", "somente lotes interrompidos por reinicialização do servidor podem ser retomados")
		return
	}
	if !deployment.EnrollmentCodeID.Valid {
		writeError(w, http.StatusConflict, "deployment_code_unavailable", "o código de ativação original do lote não está disponível para retomada")
		return
	}
	code, err := s.queries.GetEnrollmentCodeByID(r.Context(), deployment.EnrollmentCodeID.String)
	if err != nil || code.RevokedAt.Valid || !code.CodeCiphertext.Valid {
		writeError(w, http.StatusConflict, "deployment_code_unavailable", "o código de ativação original do lote não está disponível para retomada")
		return
	}
	if code.UseCount >= code.MaxUses {
		writeError(w, http.StatusConflict, "deployment_code_exhausted", "o código de ativação original já esgotou o número máximo de usos; use a retentativa em novo lote")
		return
	}
	codePlain, err := s.decryptEnrollmentCode(r.Context(), code.CodeCiphertext.String)
	if err != nil {
		writeError(w, http.StatusConflict, "deployment_code_unavailable", "não foi possível recuperar o código de ativação original do lote")
		return
	}

	targets, err := s.queries.ListRemoteDeploymentTargets(r.Context(), deploymentID)
	if err != nil {
		s.logger.Error("listar alvos para retomada", "deployment_id", deploymentID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	resumeTargets := make([]remoteDeploymentTargetRequest, 0)
	targetIDs := make([]string, 0)
	for _, target := range targets {
		if target.Status != "interrupted" {
			continue
		}
		cloned := cloneRemoteDeploymentTargetWithSecrets(target, request)
		if err := validateRemoteTarget(cloned); err != nil {
			writeError(w, http.StatusConflict, "target_not_resumable", fmt.Sprintf("o alvo %s não pode ser retomado: %s", target.Host, err.Error()))
			return
		}
		resumeTargets = append(resumeTargets, cloned)
		targetIDs = append(targetIDs, target.ID)
	}
	if len(resumeTargets) == 0 {
		writeError(w, http.StatusConflict, "nothing_to_resume", "não há alvos interrompidos para retomar neste lote")
		return
	}

	now := time.Now()
	if code.ExpiresAt <= now.UnixMilli() {
		if _, err := s.queries.ExtendEnrollmentCodeExpiry(r.Context(), storegen.ExtendEnrollmentCodeExpiryParams{
			ExpiresAt: now.Add(remoteDeploymentCodeValidity).UnixMilli(),
			ID:        code.ID,
		}); err != nil {
			s.logger.Error("estender código de implantação para retomada", "deployment_id", deploymentID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
			return
		}
	}

	marked, err := s.queries.MarkRemoteDeploymentResuming(r.Context(), deploymentID)
	if err != nil {
		s.logger.Error("bloquear implantação para retomada", "deployment_id", deploymentID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if marked == 0 {
		writeError(w, http.StatusConflict, "deployment_not_interrupted", "o lote já está sendo retomado ou não está mais interrompido")
		return
	}
	reset, err := s.queries.ResetInterruptedRemoteDeploymentTargetsForResume(r.Context(), deploymentID)
	if err != nil || reset != int64(len(resumeTargets)) {
		if err != nil {
			s.logger.Error("reiniciar alvos para retomada", "deployment_id", deploymentID, "error", err)
		} else {
			s.logger.Error("quantidade inesperada de alvos reiniciados para retomada", "deployment_id", deploymentID, "expected", len(resumeTargets), "actual", reset)
		}
		_ = s.queries.UpdateRemoteDeploymentStatus(context.Background(), storegen.UpdateRemoteDeploymentStatusParams{
			ID:               deploymentID,
			Status:           "interrupted",
			StartedAt:        deployment.StartedAt,
			FinishedAt:       deployment.FinishedAt,
			SucceededTargets: deployment.SucceededTargets,
			FailedTargets:    deployment.FailedTargets,
		})
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}

	initialFailed := deployment.FailedTargets - int64(len(resumeTargets))
	if initialFailed < 0 {
		initialFailed = 0
	}
	batchCtx, cancelBatch := context.WithCancel(context.Background())
	s.deploymentCancels.Store(deploymentID, cancelBatch)
	go s.runRemoteDeployment(batchCtx, deploymentID, resumeTargets, targetIDs, deployment.SucceededTargets, initialFailed, deploy.Options{
		ServerURL:         deployment.ServerUrl,
		AllowInsecureHTTP: deployment.AllowInsecureHttp != 0,
		EnrollmentCode:    codePlain,
		Artifacts:         s.deploymentArtifacts(),
	})
	current, _ := currentAuth(r)
	s.audit(r.Context(), nullString(current.User.ID), "deployment.remote_resumed", "remote_deployment", deploymentID, map[string]any{
		"resumed_targets": len(resumeTargets),
		"label":           nullStringValue(deployment.Label),
	}, requestIP(r))
	writeJSON(w, http.StatusAccepted, map[string]any{
		"id": deploymentID, "status": "running", "resumed_targets": len(resumeTargets),
	})
}

// ReconcileInterruptedDeployments expõe a reconciliação de lotes interrompidos
// para a inicialização do processo do servidor.
func (s *Server) ReconcileInterruptedDeployments(ctx context.Context) {
	s.reconcileInterruptedDeployments(ctx)
}

// reconcileInterruptedDeployments marca alvos em andamento como interrompidos
// quando o servidor reinicia durante um lote. Não há retomada automática nesta etapa.
func (s *Server) reconcileInterruptedDeployments(ctx context.Context) {
	targets, err := s.queries.ListInterruptedRemoteDeploymentTargets(ctx)
	if err != nil {
		s.logger.Error("reconciliar implantações interrompidas", "error", err)
		return
	}
	now := time.Now().UnixMilli()
	affected := map[string]bool{}
	for _, target := range targets {
		s.updateTargetProgress(target.ID, "interrupted", "", "o servidor reiniciou durante a instalação; o resultado no dispositivo é incerto", sql.NullInt64{}, nullInt64(now, true))
		affected[target.DeploymentID] = true
	}
	for deploymentID := range affected {
		deployment, err := s.queries.GetRemoteDeploymentByID(ctx, deploymentID)
		if err != nil {
			continue
		}
		if deployment.Status != "pending" && deployment.Status != "running" {
			continue
		}
		rows, err := s.queries.ListRemoteDeploymentTargets(ctx, deploymentID)
		if err != nil {
			continue
		}
		var succeededCount, failedCount int64
		for _, row := range rows {
			switch row.Status {
			case "succeeded":
				succeededCount++
			case "failed", "interrupted":
				failedCount++
			}
		}
		if err := s.queries.UpdateRemoteDeploymentStatus(ctx, storegen.UpdateRemoteDeploymentStatusParams{
			ID:               deploymentID,
			Status:           "interrupted",
			StartedAt:        deployment.StartedAt,
			FinishedAt:       nullInt64(now, true),
			SucceededTargets: succeededCount,
			FailedTargets:    failedCount,
		}); err != nil {
			s.logger.Error("reconciliar implantação", "deployment_id", deploymentID, "error", err)
		}
	}
}

type remoteDeploymentResponse struct {
	ID               string `json:"id"`
	Label            string `json:"label,omitempty"`
	ServerURL        string `json:"server_url"`
	Status           string `json:"status"`
	TotalTargets     int64  `json:"total_targets"`
	SucceededTargets int64  `json:"succeeded_targets"`
	FailedTargets    int64  `json:"failed_targets"`
	CreatedAt        int64  `json:"created_at"`
	StartedAt        int64  `json:"started_at,omitempty"`
	FinishedAt       int64  `json:"finished_at,omitempty"`
}

func newRemoteDeploymentResponse(deployment storegen.RemoteDeployment) remoteDeploymentResponse {
	response := remoteDeploymentResponse{
		ID:               deployment.ID,
		ServerURL:        deployment.ServerUrl,
		Status:           deployment.Status,
		TotalTargets:     deployment.TotalTargets,
		SucceededTargets: deployment.SucceededTargets,
		FailedTargets:    deployment.FailedTargets,
		CreatedAt:        deployment.CreatedAt,
	}
	if deployment.Label.Valid {
		response.Label = deployment.Label.String
	}
	if deployment.StartedAt.Valid {
		response.StartedAt = deployment.StartedAt.Int64
	}
	if deployment.FinishedAt.Valid {
		response.FinishedAt = deployment.FinishedAt.Int64
	}
	return response
}

type remoteDeploymentTargetResponse struct {
	ID               string `json:"id"`
	Host             string `json:"host"`
	OSType           string `json:"os_type"`
	Port             int64  `json:"port"`
	Username         string `json:"username"`
	AuthMethod       string `json:"auth_method"`
	Protocol         string `json:"protocol,omitempty"`
	SSHHostKeySHA256 string `json:"ssh_host_key_sha256,omitempty"`
	Status           string `json:"status"`
	Stage            string `json:"stage"`
	Detail           string `json:"detail,omitempty"`
	StartedAt        int64  `json:"started_at,omitempty"`
	FinishedAt       int64  `json:"finished_at,omitempty"`
}

func newRemoteDeploymentTargetResponse(target storegen.RemoteDeploymentTarget) remoteDeploymentTargetResponse {
	response := remoteDeploymentTargetResponse{
		ID:               target.ID,
		Host:             target.Host,
		OSType:           target.OsType,
		Port:             target.Port,
		Username:         target.Username,
		AuthMethod:       target.AuthMethod,
		Protocol:         target.Protocol,
		SSHHostKeySHA256: target.SshHostKeySha256,
		Status:           target.Status,
		Stage:            target.Stage,
	}
	if target.Detail.Valid {
		response.Detail = target.Detail.String
	}
	if target.StartedAt.Valid {
		response.StartedAt = target.StartedAt.Int64
	}
	if target.FinishedAt.Valid {
		response.FinishedAt = target.FinishedAt.Int64
	}
	return response
}

func (s *Server) handleListRemoteDeployments(w http.ResponseWriter, r *http.Request) {
	deployments, err := s.queries.ListRemoteDeployments(r.Context(), queryLimit(r, 100, 500))
	if err != nil {
		s.logger.Error("listar implantações remotas", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	response := make([]remoteDeploymentResponse, 0, len(deployments))
	for _, deployment := range deployments {
		response = append(response, newRemoteDeploymentResponse(deployment))
	}
	writeJSON(w, http.StatusOK, map[string]any{"deployments": response})
}

func (s *Server) handleGetRemoteDeployment(w http.ResponseWriter, r *http.Request) {
	deploymentID := chi.URLParam(r, "id")
	deployment, err := s.queries.GetRemoteDeploymentByID(r.Context(), deploymentID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "deployment_not_found", "implantação não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("consultar implantação remota", "deployment_id", deploymentID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	targets, err := s.queries.ListRemoteDeploymentTargets(r.Context(), deploymentID)
	if err != nil {
		s.logger.Error("listar alvos de implantação", "deployment_id", deploymentID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	targetResponses := make([]remoteDeploymentTargetResponse, 0, len(targets))
	for _, target := range targets {
		targetResponses = append(targetResponses, newRemoteDeploymentTargetResponse(target))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deployment": newRemoteDeploymentResponse(deployment),
		"targets":    targetResponses,
	})
}
