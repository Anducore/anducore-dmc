package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/superard/anducore-dmc/contracts/legal"
)

// contractPublicURL monta a URL imutável da versão contratual no portal-web.
// A rota pública de cada contrato vem do índice (eula -> "contrato").
func (s *Server) contractPublicURL(route, version string) string {
	base := strings.TrimRight(s.cfg.PublicURL, "/")
	if version == "" {
		return base + "/#/" + route
	}
	return base + "/#/" + route + "/v/" + version
}

// eulaContractURL retorna a URL imutável da versão contratual do EULA no
// portal-web, ou vazio para artefatos sem vinculação contratual.
func (s *Server) eulaContractURL(contractVersion string) string {
	if contractVersion == "" {
		return ""
	}
	idx, err := legal.Index("eula")
	if err != nil {
		return ""
	}
	return s.contractPublicURL(idx.Route, contractVersion)
}

type contractVersionResponse struct {
	Version       string   `json:"version"`
	Status        string   `json:"status"`
	EffectiveDate string   `json:"effective_date"`
	Languages     []string `json:"languages"`
	Supersedes    string   `json:"supersedes"`
	URL           string   `json:"url"`
}

// handleContractIndex atende GET /api/v1/contracts/{contract} com o índice
// público do contrato: versão vigente e histórico imutável de versões.
func (s *Server) handleContractIndex(w http.ResponseWriter, r *http.Request) {
	contract := chi.URLParam(r, "contract")
	idx, err := legal.Index(contract)
	if errors.Is(err, legal.ErrNotFound) {
		writeError(w, http.StatusNotFound, "contract_not_found", "Contrato não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("falha ao carregar índice contratual", "contract", contract, "error", err)
		writeError(w, http.StatusInternalServerError, "contract_index_error", "Falha ao carregar índice contratual")
		return
	}
	versions := make([]contractVersionResponse, 0, len(idx.Versions))
	for _, v := range idx.Versions {
		versions = append(versions, contractVersionResponse{
			Version:       v.Version,
			Status:        v.Status,
			EffectiveDate: v.EffectiveDate,
			Languages:     v.Languages,
			Supersedes:    v.Supersedes,
			URL:           s.contractPublicURL(idx.Route, v.Version),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contract":        contract,
		"current_version": idx.Current,
		"index_url":       s.contractPublicURL(idx.Route, ""),
		"versions":        versions,
	})
}

// handleContractVersion atende GET /api/v1/contracts/{contract}/versions/{version}?lang=
// servindo uma versão contratual completa e imutável no idioma solicitado.
func (s *Server) handleContractVersion(w http.ResponseWriter, r *http.Request) {
	contract := chi.URLParam(r, "contract")
	version := chi.URLParam(r, "version")
	lang := r.URL.Query().Get("lang")

	doc, err := legal.DocumentFor(contract, version, lang)
	if errors.Is(err, legal.ErrNotFound) {
		writeError(w, http.StatusNotFound, "contract_version_not_found", "Versão contratual não encontrada")
		return
	}
	if err != nil {
		s.logger.Error("falha ao carregar documento contratual", "contract", contract, "version", version, "lang", lang, "error", err)
		writeError(w, http.StatusInternalServerError, "contract_document_error", "Falha ao carregar documento contratual")
		return
	}
	idx, err := legal.Index(contract)
	if err != nil {
		s.logger.Error("falha ao carregar índice contratual", "contract", contract, "error", err)
		writeError(w, http.StatusInternalServerError, "contract_index_error", "Falha ao carregar índice contratual")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"document":        doc,
		"current_version": idx.Current,
		"url":             s.contractPublicURL(idx.Route, version),
	})
}
