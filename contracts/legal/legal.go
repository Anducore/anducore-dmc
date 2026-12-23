// Package legal disponibiliza os documentos contratuais versionados publicados
// pelo portal comercial (EULA e demais termos aplicáveis).
//
// Os documentos vivem neste diretório como fonte de verdade e são embutidos no
// binário via go:embed: versões publicadas são imutáveis e uma nova versão
// contratual é sempre um arquivo novo com identificador próprio, registrado no
// index.json. O ciclo de status é draft (minuta) -> current (vigente) ->
// superseded (substituída, mantida em histórico imutável).
package legal

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
)

//go:embed index.json *-*.json
var content embed.FS

// Status do ciclo de vida de uma versão contratual.
const (
	StatusDraft      = "draft"
	StatusCurrent    = "current"
	StatusSuperseded = "superseded"
)

// ErrNotFound indica contrato, versão ou idioma inexistente no índice/documentos.
var ErrNotFound = errors.New("documento contratual não encontrado")

// VersionEntry é o registro de uma versão contratual no índice.
type VersionEntry struct {
	Version       string   `json:"version"`
	Status        string   `json:"status"`
	EffectiveDate string   `json:"effective_date"`
	Languages     []string `json:"languages"`
	Supersedes    string   `json:"supersedes"`
	Note          string   `json:"note,omitempty"`
}

// ContractIndex é o índice de um contrato (ex.: "eula"): rota pública no portal,
// versão vigente e histórico imutável de versões.
type ContractIndex struct {
	Route    string         `json:"route"`
	Current  string         `json:"current"`
	Versions []VersionEntry `json:"versions"`
}

type indexFile struct {
	Contracts map[string]ContractIndex `json:"contracts"`
}

// Block é um bloco de conteúdo dentro de uma seção: "paragraph", "list" ou "note".
type Block struct {
	Type    string   `json:"type"`
	Text    string   `json:"text,omitempty"`
	Ordered bool     `json:"ordered,omitempty"`
	Items   []string `json:"items,omitempty"`
}

// Section é uma cláusula numerada do documento.
type Section struct {
	Number string  `json:"number"`
	Title  string  `json:"title"`
	Blocks []Block `json:"blocks"`
}

// Document é uma versão contratual completa em um idioma.
type Document struct {
	Contract           string    `json:"contract"`
	Version            string    `json:"version"`
	Status             string    `json:"status"`
	EffectiveDate      string    `json:"effective_date"`
	Language           string    `json:"language"`
	PrevailingLanguage string    `json:"prevailing_language"`
	Supersedes         string    `json:"supersedes"`
	Title              string    `json:"title"`
	Notice             string    `json:"notice,omitempty"`
	Preamble           []string  `json:"preamble"`
	Sections           []Section `json:"sections"`
}

func loadIndex() (*indexFile, error) {
	data, err := content.ReadFile("index.json")
	if err != nil {
		return nil, fmt.Errorf("index.json: %w", err)
	}
	var idx indexFile
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("index.json: %w", err)
	}
	return &idx, nil
}

// Index retorna o índice do contrato (ex.: "eula") ou ErrNotFound.
func Index(contract string) (*ContractIndex, error) {
	idx, err := loadIndex()
	if err != nil {
		return nil, err
	}
	ci, ok := idx.Contracts[contract]
	if !ok {
		return nil, ErrNotFound
	}
	return &ci, nil
}

// VersionEntry retorna o registro do índice para contract/version ou ErrNotFound.
func VersionEntryFor(contract, version string) (*VersionEntry, error) {
	ci, err := Index(contract)
	if err != nil {
		return nil, err
	}
	for i := range ci.Versions {
		if ci.Versions[i].Version == version {
			return &ci.Versions[i], nil
		}
	}
	return nil, ErrNotFound
}

// DocumentFor retorna o documento de contract/version no idioma pedido. Idioma
// vazio resolve para o primeiro idioma registrado no índice (por convenção, o
// idioma prevalente). Versões não registradas no índice não são servidas mesmo
// que o arquivo exista — o índice é a lista publicada autoritativa.
func DocumentFor(contract, version, language string) (*Document, error) {
	entry, err := VersionEntryFor(contract, version)
	if err != nil {
		return nil, err
	}
	if language == "" {
		if len(entry.Languages) == 0 {
			return nil, ErrNotFound
		}
		language = entry.Languages[0]
	}
	path := fmt.Sprintf("%s-%s.%s.json", contract, version, language)
	data, err := content.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var doc Document
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if doc.Contract != contract || doc.Version != version || doc.Language != language {
		return nil, fmt.Errorf("%s: metadados inconsistentes com o nome do arquivo", path)
	}
	return &doc, nil
}
