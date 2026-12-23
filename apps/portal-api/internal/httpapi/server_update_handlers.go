package httpapi

import (
	"errors"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/artifacts"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/portalauth"
	"github.com/superard/anducore-dmc/apps/portal-api/internal/store"
	"github.com/superard/anducore-dmc/packages/updatemeta"
)

type serverUpdateInfoResponse struct {
	Schema          string `json:"schema"`
	ArtifactID      string `json:"artifact_id"`
	OSType          string `json:"os_type"`
	Arch            string `json:"arch"`
	Version         string `json:"version"`
	FileName        string `json:"file_name"`
	SizeBytes       int64  `json:"size_bytes"`
	SHA256          string `json:"sha256"`
	Signature       string `json:"signature"`
	ReleasedAt      string `json:"released_at,omitempty"`
	DownloadPath    string `json:"download_path"`
	ContractVersion string `json:"contract_version,omitempty"`
	ContractURL     string `json:"contract_url,omitempty"`
}

func (s *Server) installationFromCredential(w http.ResponseWriter, r *http.Request) (store.Installation, bool) {
	header := r.Header.Get("Authorization")
	credential := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if credential == "" || credential == header {
		writeError(w, http.StatusUnauthorized, "credential_required", "credencial de instalação obrigatória")
		return store.Installation{}, false
	}
	installation, err := s.store.GetInstallationByCredentialHash(r.Context(), portalauth.HashToken(credential))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "invalid_installation_credential", "credencial de instalação inválida")
		return store.Installation{}, false
	}
	if err != nil {
		s.logger.Error("consultar instalação por credencial", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return store.Installation{}, false
	}
	if installation.Status != "active" || installation.RevokedAt.Valid {
		writeError(w, http.StatusForbidden, "installation_revoked", "instalação revogada ou bloqueada")
		return store.Installation{}, false
	}
	return installation, true
}

func (s *Server) serverUpdateResponse(artifact artifacts.Artifact) serverUpdateInfoResponse {
	return serverUpdateInfoResponse{
		Schema:          updatemeta.ServerSchema,
		ArtifactID:      artifact.ID,
		OSType:          artifact.OS,
		Arch:            artifact.Arch,
		Version:         artifact.Version,
		FileName:        artifact.FileName,
		SizeBytes:       artifact.SizeBytes,
		SHA256:          artifact.SHA256,
		Signature:       artifact.UpdateSignature,
		ReleasedAt:      artifact.ReleasedAt,
		DownloadPath:    "/api/v1/server-updates/artifacts/" + artifact.ID + "/download",
		ContractVersion: artifact.ContractVersion,
		ContractURL:     s.eulaContractURL(artifact.ContractVersion),
	}
}

func (s *Server) latestServerUpdateArtifact(osType, arch string) (artifacts.Artifact, bool, error) {
	manifest, err := s.artifacts.List()
	if err != nil {
		return artifacts.Artifact{}, false, err
	}
	var latest artifacts.Artifact
	found := false
	for _, artifact := range manifest.Artifacts {
		if artifact.Product != "server" || !strings.EqualFold(artifact.OS, osType) || !strings.EqualFold(artifact.Arch, arch) || artifact.Channel != "stable" || artifact.UpdateSignature == "" {
			continue
		}
		if _, err := updatemeta.ParseVersion(artifact.Version); err != nil {
			continue
		}
		if !found || updatemeta.IsNewer(artifact.Version, latest.Version) {
			latest = artifact
			found = true
		}
	}
	return latest, found, nil
}

func (s *Server) handleLatestServerUpdate(w http.ResponseWriter, r *http.Request) {
	installation, ok := s.installationFromCredential(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	osType := strings.ToLower(strings.TrimSpace(query.Get("os")))
	arch := strings.ToLower(strings.TrimSpace(query.Get("arch")))
	currentVersion := strings.TrimSpace(query.Get("current_version"))
	if osType == "" || arch == "" || len(osType) > 32 || len(arch) > 32 || len(currentVersion) > 40 {
		writeError(w, http.StatusBadRequest, "invalid_request", "parâmetros de consulta de atualização inválidos")
		return
	}
	_ = s.store.TouchInstallation(r.Context(), installation.ID, currentVersion, time.Now().UnixMilli())

	supported := (osType == "windows" && arch == "x64") || (osType == "linux" && (arch == "amd64" || arch == "arm64"))
	if !supported {
		writeJSON(w, http.StatusOK, map[string]any{"supported": false, "update": nil})
		return
	}
	artifact, found, err := s.latestServerUpdateArtifact(osType, arch)
	if err != nil {
		s.logger.Error("carregar catálogo para atualização do servidor", "error", err)
		writeError(w, http.StatusServiceUnavailable, "artifact_catalog_unavailable", "catálogo de atualizações temporariamente indisponível")
		return
	}
	if !found {
		writeJSON(w, http.StatusOK, map[string]any{"supported": true, "update": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"supported": true, "update": s.serverUpdateResponse(artifact)})
}

func (s *Server) handleDownloadServerUpdateArtifact(w http.ResponseWriter, r *http.Request) {
	installation, ok := s.installationFromCredential(w, r)
	if !ok {
		return
	}
	artifactID := chi.URLParam(r, "artifactID")
	artifact, artifactPath, err := s.artifacts.Resolve(artifactID)
	if errors.Is(err, artifacts.ErrNotFound) {
		writeError(w, http.StatusNotFound, "update_not_found", "pacote de atualização não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("resolver pacote de atualização do servidor", "artifact_id", artifactID, "error", err)
		writeError(w, http.StatusServiceUnavailable, "artifact_catalog_unavailable", "catálogo de atualizações temporariamente indisponível")
		return
	}
	if artifact.Product != "server" || artifact.UpdateSignature == "" {
		writeError(w, http.StatusNotFound, "update_not_found", "pacote de atualização não encontrado")
		return
	}
	s.audit(r.Context(), nullString(installation.AccountID), "server_update.package_downloaded", "installation", installation.ID, map[string]any{
		"artifact_id": artifact.ID,
		"version":     artifact.Version,
		"os":          artifact.OS,
		"arch":        artifact.Arch,
		"file_name":   artifact.FileName,
	}, requestIP(r))
	w.Header().Set("Content-Type", artifact.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": artifact.FileName}))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Checksum-Sha256", artifact.SHA256)
	http.ServeFile(w, r, artifactPath)
}
