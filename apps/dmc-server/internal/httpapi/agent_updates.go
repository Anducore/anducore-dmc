package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/anducore/anducore-dmc/packages/updatemeta"
)

const windowsX64AgentUpdateDownloadPath = "/api/v1/agent-updates/windows/x64/download"
const minimumWindowsRemoteUpdateAgentVersion = "0.1.4"
const minimumLinuxRemoteUpdateAgentVersion = "0.1.41"

type agentUpdateInfoResponse struct {
	OSType              string `json:"os_type"`
	Arch                string `json:"arch"`
	Version             string `json:"version"`
	SizeBytes           uint64 `json:"size_bytes"`
	SHA256              string `json:"sha256"`
	MinimumAgentVersion string `json:"minimum_agent_version"`
}

type agentUpdatePlatform struct {
	OSType string
	Arch   string
}

var supportedAgentUpdatePlatforms = []agentUpdatePlatform{
	{OSType: "windows", Arch: "x64"},
	// Sabor legado do agente Windows (NT 6.x: Server 2012 R2 e anteriores) —
	// domínio de atualização separado para que agentes legados jamais baixem
	// o binário moderno, que o loader de NT 6.x rejeita (ver ADR 0007).
	{OSType: "windows", Arch: "x64-legacy"},
	{OSType: "linux", Arch: "amd64"},
	{OSType: "linux", Arch: "arm64"},
}

func normalizeAgentArch(osType, arch string) string {
	normalizedOS := strings.ToLower(strings.TrimSpace(osType))
	normalizedArch := strings.ToLower(strings.TrimSpace(arch))
	switch normalizedOS {
	case "windows":
		if normalizedArch == "" || normalizedArch == "amd64" || normalizedArch == "x86_64" {
			return "x64"
		}
	case "linux":
		switch normalizedArch {
		case "x86_64", "x64":
			return "amd64"
		case "aarch64":
			return "arm64"
		}
	}
	return normalizedArch
}

func supportedAgentUpdatePlatform(osType, arch string) (agentUpdatePlatform, bool) {
	normalizedOS := strings.ToLower(strings.TrimSpace(osType))
	normalizedArch := normalizeAgentArch(normalizedOS, arch)
	for _, platform := range supportedAgentUpdatePlatforms {
		if platform.OSType == normalizedOS && platform.Arch == normalizedArch {
			return platform, true
		}
	}
	return agentUpdatePlatform{}, false
}

func minimumRemoteUpdateAgentVersion(osType string) string {
	if strings.ToLower(osType) == "linux" {
		return minimumLinuxRemoteUpdateAgentVersion
	}
	return minimumWindowsRemoteUpdateAgentVersion
}

func agentUpdateDownloadPath(osType, arch string) string {
	return fmt.Sprintf("/api/v1/agent-updates/%s/%s/download", osType, arch)
}

func (s *Server) agentUpdateManifestPath(platform agentUpdatePlatform) string {
	return filepath.Join(s.cfg.UpdateRoot, platform.OSType, platform.Arch, "agent-update.json")
}

func (s *Server) loadAgentUpdateManifest(platform agentUpdatePlatform) (updatemeta.Manifest, error) {
	data, err := os.ReadFile(s.agentUpdateManifestPath(platform))
	if err != nil {
		return updatemeta.Manifest{}, err
	}
	var manifest updatemeta.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return updatemeta.Manifest{}, fmt.Errorf("manifesto de atualização inválido: %w", err)
	}
	if err := updatemeta.ValidateUnsigned(manifest); err != nil {
		return updatemeta.Manifest{}, err
	}
	if manifest.OSType != platform.OSType || manifest.Arch != platform.Arch || manifest.Signature == "" {
		return updatemeta.Manifest{}, errors.New("manifesto de atualização incompatível ou sem assinatura")
	}
	packagePath := filepath.Join(s.cfg.UpdateRoot, platform.OSType, platform.Arch, manifest.FileName)
	stat, err := os.Stat(packagePath)
	if err != nil {
		return updatemeta.Manifest{}, fmt.Errorf("pacote de atualização não encontrado: %w", err)
	}
	if stat.Size() != int64(manifest.SizeBytes) {
		return updatemeta.Manifest{}, errors.New("tamanho do pacote de atualização diverge do manifesto")
	}
	return manifest, nil
}

func (s *Server) loadAvailableAgentUpdateManifests() (map[agentUpdatePlatform]updatemeta.Manifest, error) {
	manifests := map[agentUpdatePlatform]updatemeta.Manifest{}
	for _, platform := range supportedAgentUpdatePlatforms {
		manifest, err := s.loadAgentUpdateManifest(platform)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("carregar manifesto %s/%s: %w", platform.OSType, platform.Arch, err)
		}
		manifests[platform] = manifest
	}
	return manifests, nil
}

func agentUpdateInfo(manifest updatemeta.Manifest) agentUpdateInfoResponse {
	return agentUpdateInfoResponse{
		OSType: manifest.OSType, Arch: manifest.Arch, Version: manifest.Version,
		SizeBytes: manifest.SizeBytes, SHA256: manifest.SHA256, MinimumAgentVersion: minimumRemoteUpdateAgentVersion(manifest.OSType),
	}
}

func agentUpdateCommand(manifest updatemeta.Manifest) *agentv1.UpdateAgentCommand {
	return &agentv1.UpdateAgentCommand{
		Version: manifest.Version, DownloadPath: agentUpdateDownloadPath(manifest.OSType, manifest.Arch),
		Sha256: manifest.SHA256, SizeBytes: manifest.SizeBytes, Signature: manifest.Signature,
		OsType: manifest.OSType, Arch: manifest.Arch, FileName: manifest.FileName,
	}
}

func agentSupportsRemoteUpdate(osType, agentVersion string) bool {
	comparison, err := updatemeta.CompareVersions(agentVersion, minimumRemoteUpdateAgentVersion(osType))
	return err == nil && comparison >= 0
}

func (s *Server) sendAutomaticAgentUpdateIfNeeded(ctx context.Context, device storegen.Device, hello *agentv1.AgentHello) {
	if !s.readServerSettings(ctx).AgentAutoUpdate || (device.Status != "offline" && device.Status != "online") {
		return
	}
	osType := strings.ToLower(hello.OsType)
	if osType == "" && device.OsType.Valid {
		osType = strings.ToLower(device.OsType.String)
	}
	osArch := hello.OsArch
	if osArch == "" && device.OsArch.Valid {
		osArch = device.OsArch.String
	}
	agentVersion := hello.AgentVersion
	if agentVersion == "" && device.AgentVersion.Valid {
		agentVersion = device.AgentVersion.String
	}
	platform, supported := supportedAgentUpdatePlatform(osType, osArch)
	if !supported || agentVersion == "" {
		return
	}
	manifest, err := s.loadAgentUpdateManifest(platform)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.logger.Warn("verificar atualização automática de agente", "device_id", device.ID, "os_type", platform.OSType, "arch", platform.Arch, "error", err)
		}
		return
	}
	if !agentSupportsRemoteUpdate(platform.OSType, agentVersion) || !updatemeta.IsNewer(manifest.Version, agentVersion) {
		return
	}

	err = s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_UpdateAgent{UpdateAgent: agentUpdateCommand(manifest)}})
	metadata := map[string]any{"target_version": manifest.Version, "current_version": agentVersion, "automatic": true, "os_type": platform.OSType, "arch": platform.Arch}
	if err != nil {
		s.logger.Warn("enviar atualização automática de agente", "device_id", device.ID, "error", err)
		s.audit(ctx, sql.NullString{}, "device.agent_auto_update_failed", "device", device.ID, metadata, "")
		return
	}
	s.audit(ctx, sql.NullString{}, "device.agent_auto_update_requested", "device", device.ID, metadata, "")
}

func (s *Server) handleGetCurrentAgentUpdate(w http.ResponseWriter, r *http.Request) {
	manifests, err := s.loadAvailableAgentUpdateManifests()
	if err != nil {
		s.logger.Error("carregar manifestos de atualização", "error", err)
		writeError(w, http.StatusInternalServerError, "update_unavailable", "pacote de atualização indisponível")
		return
	}
	updates := make([]agentUpdateInfoResponse, 0, len(manifests))
	var legacyWindowsUpdate any
	for _, platform := range supportedAgentUpdatePlatforms {
		manifest, ok := manifests[platform]
		if !ok {
			continue
		}
		info := agentUpdateInfo(manifest)
		updates = append(updates, info)
		if platform.OSType == "windows" && platform.Arch == "x64" {
			legacyWindowsUpdate = info
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"update": legacyWindowsUpdate, "updates": updates})
}

func (s *Server) handleDownloadAgentUpdate(w http.ResponseWriter, r *http.Request) {
	platform, supported := supportedAgentUpdatePlatform(chi.URLParam(r, "osType"), chi.URLParam(r, "arch"))
	if !supported {
		writeError(w, http.StatusNotFound, "update_not_available", "pacote de atualização indisponível")
		return
	}
	manifest, err := s.loadAgentUpdateManifest(platform)
	if err != nil {
		writeError(w, http.StatusNotFound, "update_not_available", "pacote de atualização indisponível")
		return
	}
	packagePath := filepath.Join(s.cfg.UpdateRoot, platform.OSType, platform.Arch, manifest.FileName)
	// Estende o prazo de escrita desta resposta: o WriteTimeout global de 30s
	// truncaria downloads longos em links lentos (implantação remota por pull
	// e autoatualização de agentes dependem deste endpoint).
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Now().Add(30 * time.Minute))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", manifest.FileName))
	http.ServeFile(w, r, packagePath)
}

func (s *Server) handleRequestAgentUpdate(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para atualização", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if device.Status == "pending" {
		writeError(w, http.StatusForbidden, "device_pending", "dispositivos pendentes não podem receber comandos de atualização")
		return
	}
	if device.Status != "online" {
		writeError(w, http.StatusConflict, "device_offline", "o dispositivo precisa estar online para receber atualização")
		return
	}
	if !device.OsType.Valid {
		writeError(w, http.StatusConflict, "unsupported_platform", "sistema operacional do agente desconhecido")
		return
	}
	osArch := ""
	if device.OsArch.Valid {
		osArch = device.OsArch.String
	}
	platform, supported := supportedAgentUpdatePlatform(device.OsType.String, osArch)
	if !supported {
		writeError(w, http.StatusConflict, "unsupported_platform", "não há pacote de atualização para a plataforma/arquitetura deste agente")
		return
	}
	manifest, err := s.loadAgentUpdateManifest(platform)
	if err != nil {
		writeError(w, http.StatusNotFound, "update_not_available", "nenhum pacote de atualização válido para esta plataforma está instalado no servidor")
		return
	}
	if !device.AgentVersion.Valid {
		writeError(w, http.StatusConflict, "agent_version_unknown", "a versão atual do agente é desconhecida")
		return
	}
	if !agentSupportsRemoteUpdate(platform.OSType, device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "remote_update_unsupported", "este agente não possui suporte a atualização remota; atualize manualmente para uma versão compatível")
		return
	}
	if !updatemeta.IsNewer(manifest.Version, device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "already_current", "o agente já está na versão mais recente disponível")
		return
	}

	command := agentUpdateCommand(manifest)
	err = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_UpdateAgent{UpdateAgent: command}})
	metadata := map[string]any{"target_version": manifest.Version, "current_version": device.AgentVersion.String, "os_type": platform.OSType, "arch": platform.Arch}
	if err != nil {
		s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.agent_update_failed", "device", device.ID, metadata, requestIP(r))
		writeError(w, http.StatusConflict, "agent_unreachable", "não foi possível entregar o comando ao agente conectado")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.agent_update_requested", "device", device.ID, metadata, requestIP(r))
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status": "update_requested", "device_id": device.ID, "target_version": manifest.Version, "requested_at": time.Now().UnixMilli(),
	})
}
