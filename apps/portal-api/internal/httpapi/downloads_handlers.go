package httpapi

import (
	"errors"
	"mime"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/portal-api/internal/artifacts"
)

type downloadArtifactResponse struct {
	ID              string `json:"id"`
	Product         string `json:"product"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	Version         string `json:"version"`
	OS              string `json:"os"`
	Arch            string `json:"arch"`
	Channel         string `json:"channel"`
	FileName        string `json:"file_name"`
	ContentType     string `json:"content_type"`
	SizeBytes       int64  `json:"size_bytes"`
	SHA256          string `json:"sha256"`
	ReleasedAt      string `json:"released_at"`
	ContractVersion string `json:"contract_version,omitempty"`
	ContractURL     string `json:"contract_url,omitempty"`
}

func (s *Server) publicDownloadArtifact(artifact artifacts.Artifact) downloadArtifactResponse {
	return downloadArtifactResponse{
		ID:              artifact.ID,
		Product:         artifact.Product,
		Name:            artifact.Name,
		Description:     artifact.Description,
		Version:         artifact.Version,
		OS:              artifact.OS,
		Arch:            artifact.Arch,
		Channel:         artifact.Channel,
		FileName:        artifact.FileName,
		ContentType:     artifact.ContentType,
		SizeBytes:       artifact.SizeBytes,
		SHA256:          artifact.SHA256,
		ReleasedAt:      artifact.ReleasedAt,
		ContractVersion: artifact.ContractVersion,
		ContractURL:     s.eulaContractURL(artifact.ContractVersion),
	}
}

func (s *Server) handleListDownloadArtifacts(w http.ResponseWriter, r *http.Request) {
	manifest, err := s.artifacts.List()
	if err != nil {
		s.logger.Error("carregar catálogo de artefatos do portal", "error", err)
		writeError(w, http.StatusServiceUnavailable, "artifact_catalog_unavailable", "catálogo de downloads temporariamente indisponível")
		return
	}
	response := make([]downloadArtifactResponse, 0, len(manifest.Artifacts))
	for _, artifact := range manifest.Artifacts {
		response = append(response, s.publicDownloadArtifact(artifact))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": manifest.GeneratedAt,
		"artifacts":    response,
	})
}

func (s *Server) handleDownloadArtifactFile(w http.ResponseWriter, r *http.Request) {
	artifactID := chi.URLParam(r, "artifactID")
	artifact, artifactPath, err := s.artifacts.Resolve(artifactID)
	if errors.Is(err, artifacts.ErrNotFound) {
		writeError(w, http.StatusNotFound, "artifact_not_found", "artefato não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("resolver artefato do portal", "artifact_id", artifactID, "error", err)
		writeError(w, http.StatusServiceUnavailable, "artifact_catalog_unavailable", "catálogo de downloads temporariamente indisponível")
		return
	}
	current, _ := currentAuth(r)
	s.audit(r.Context(), nullString(current.Account.ID), "downloads.artifact_requested", "download_artifact", artifact.ID, map[string]any{
		"product":   artifact.Product,
		"version":   artifact.Version,
		"os":        artifact.OS,
		"arch":      artifact.Arch,
		"file_name": artifact.FileName,
	}, requestIP(r))
	w.Header().Set("Content-Type", artifact.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": artifact.FileName}))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Checksum-Sha256", artifact.SHA256)
	http.ServeFile(w, r, artifactPath)
}
