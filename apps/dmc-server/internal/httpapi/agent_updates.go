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
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/updatemeta"
)

const windowsX64AgentUpdateDownloadPath = "/api/v1/agent-updates/windows/x64/download"
const minimumRemoteUpdateAgentVersion = "0.1.4"

type agentUpdateInfoResponse struct {
	OSType              string `json:"os_type"`
	Arch                string `json:"arch"`
	Version             string `json:"version"`
	SizeBytes           uint64 `json:"size_bytes"`
	SHA256              string `json:"sha256"`
	MinimumAgentVersion string `json:"minimum_agent_version"`
}

func (s *Server) windowsX64UpdateManifestPath() string {
	return filepath.Join(s.cfg.UpdateRoot, "windows", "x64", "agent-update.json")
}

func (s *Server) loadWindowsX64UpdateManifest() (updatemeta.Manifest, error) {
	data, err := os.ReadFile(s.windowsX64UpdateManifestPath())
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
	if manifest.OSType != "windows" || manifest.Arch != "x64" || manifest.Signature == "" {
		return updatemeta.Manifest{}, errors.New("manifesto de atualização incompatível ou sem assinatura")
	}
	packagePath := filepath.Join(s.cfg.UpdateRoot, "windows", "x64", manifest.FileName)
	stat, err := os.Stat(packagePath)
	if err != nil {
		return updatemeta.Manifest{}, fmt.Errorf("pacote de atualização não encontrado: %w", err)
	}
	if stat.Size() != int64(manifest.SizeBytes) {
		return updatemeta.Manifest{}, errors.New("tamanho do pacote de atualização diverge do manifesto")
	}
	return manifest, nil
}

func agentUpdateInfo(manifest updatemeta.Manifest) agentUpdateInfoResponse {
	return agentUpdateInfoResponse{
		OSType: manifest.OSType, Arch: manifest.Arch, Version: manifest.Version,
		SizeBytes: manifest.SizeBytes, SHA256: manifest.SHA256, MinimumAgentVersion: minimumRemoteUpdateAgentVersion,
	}
}

func agentUpdateCommand(manifest updatemeta.Manifest) *agentv1.UpdateAgentCommand {
	return &agentv1.UpdateAgentCommand{
		Version: manifest.Version, DownloadPath: windowsX64AgentUpdateDownloadPath,
		Sha256: manifest.SHA256, SizeBytes: manifest.SizeBytes, Signature: manifest.Signature,
		OsType: manifest.OSType, Arch: manifest.Arch, FileName: manifest.FileName,
	}
}

func (s *Server) sendAutomaticAgentUpdateIfNeeded(ctx context.Context, device storegen.Device, hello *agentv1.AgentHello) {
	if !s.readServerSettings(ctx).AgentAutoUpdate || (device.Status != "offline" && device.Status != "online") {
		return
	}
	osType := strings.ToLower(hello.OsType)
	if osType == "" && device.OsType.Valid {
		osType = strings.ToLower(device.OsType.String)
	}
	agentVersion := hello.AgentVersion
	if agentVersion == "" && device.AgentVersion.Valid {
		agentVersion = device.AgentVersion.String
	}
	if osType != "windows" || agentVersion == "" {
		return
	}
	manifest, err := s.loadWindowsX64UpdateManifest()
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.logger.Warn("verificar atualização automática de agente", "device_id", device.ID, "error", err)
		}
		return
	}
	supportsRemoteUpdate, err := updatemeta.CompareVersions(agentVersion, minimumRemoteUpdateAgentVersion)
	if err != nil || supportsRemoteUpdate < 0 || !updatemeta.IsNewer(manifest.Version, agentVersion) {
		return
	}

	err = s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_UpdateAgent{UpdateAgent: agentUpdateCommand(manifest)}})
	metadata := map[string]any{"target_version": manifest.Version, "current_version": agentVersion, "automatic": true}
	if err != nil {
		s.logger.Warn("enviar atualização automática de agente", "device_id", device.ID, "error", err)
		s.audit(ctx, sql.NullString{}, "device.agent_auto_update_failed", "device", device.ID, metadata, "")
		return
	}
	s.audit(ctx, sql.NullString{}, "device.agent_auto_update_requested", "device", device.ID, metadata, "")
}

func (s *Server) handleGetCurrentAgentUpdate(w http.ResponseWriter, r *http.Request) {
	manifest, err := s.loadWindowsX64UpdateManifest()
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusOK, map[string]any{"update": nil})
		return
	}
	if err != nil {
		s.logger.Error("carregar manifesto de atualização", "error", err)
		writeError(w, http.StatusInternalServerError, "update_unavailable", "pacote de atualização indisponível")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"update": agentUpdateInfo(manifest)})
}

func (s *Server) handleDownloadWindowsX64AgentUpdate(w http.ResponseWriter, r *http.Request) {
	manifest, err := s.loadWindowsX64UpdateManifest()
	if err != nil {
		writeError(w, http.StatusNotFound, "update_not_available", "pacote de atualização indisponível")
		return
	}
	packagePath := filepath.Join(s.cfg.UpdateRoot, "windows", "x64", manifest.FileName)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", manifest.FileName))
	http.ServeFile(w, r, packagePath)
}

func (s *Server) handleRequestAgentUpdate(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	manifest, err := s.loadWindowsX64UpdateManifest()
	if err != nil {
		writeError(w, http.StatusNotFound, "update_not_available", "nenhum pacote de atualização válido está instalado no servidor")
		return
	}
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
	if !device.OsType.Valid || strings.ToLower(device.OsType.String) != "windows" {
		writeError(w, http.StatusConflict, "unsupported_platform", "este pacote de atualização é apenas para agentes Windows")
		return
	}
	if !device.AgentVersion.Valid {
		writeError(w, http.StatusConflict, "agent_version_unknown", "a versão atual do agente é desconhecida")
		return
	}
	supportsRemoteUpdate, err := updatemeta.CompareVersions(device.AgentVersion.String, minimumRemoteUpdateAgentVersion)
	if err != nil || supportsRemoteUpdate < 0 {
		writeError(w, http.StatusConflict, "remote_update_unsupported", "este agente não possui suporte a atualização remota; atualize manualmente para uma versão compatível")
		return
	}
	if !updatemeta.IsNewer(manifest.Version, device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "already_current", "o agente já está na versão mais recente disponível")
		return
	}

	command := agentUpdateCommand(manifest)
	err = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_UpdateAgent{UpdateAgent: command}})
	metadata := map[string]any{"target_version": manifest.Version, "current_version": device.AgentVersion.String}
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
