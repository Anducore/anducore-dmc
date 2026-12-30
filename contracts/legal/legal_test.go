package legal

import (
	"errors"
	"testing"
)

func TestIndexLoadsEula(t *testing.T) {
	idx, err := Index("eula")
	if err != nil {
		t.Fatalf("Index: %v", err)
	}
	if idx.Route != "contrato" {
		t.Fatalf("route=%q", idx.Route)
	}
	if len(idx.Versions) != 2 || idx.Versions[0].Version != "agpl-1" || idx.Current != "agpl-1" {
		t.Fatalf("versions=%+v", idx.Versions)
	}
}

func TestIndexRejectsUnknownContract(t *testing.T) {
	if _, err := Index("nao-existe"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}

func TestDocumentForReturnsCurrent(t *testing.T) {
	doc, err := DocumentFor("eula", "agpl-1", "")
	if err != nil {
		t.Fatalf("DocumentFor: %v", err)
	}
	if doc.Status != StatusCurrent || doc.Language != "pt-BR" {
		t.Fatalf("doc=%+v", doc)
	}
	if len(doc.Sections) == 0 || len(doc.Preamble) == 0 {
		t.Fatal("documento sem conteúdo")
	}
}

func TestDocumentForReturnsSuperseded(t *testing.T) {
	doc, err := DocumentFor("eula", "beta-1", "")
	if err != nil {
		t.Fatalf("DocumentFor: %v", err)
	}
	if doc.Status != StatusSuperseded || doc.Language != "pt-BR" {
		t.Fatalf("doc=%+v", doc)
	}
}

func TestDocumentForReturnsEnglishTranslation(t *testing.T) {
	doc, err := DocumentFor("eula", "agpl-1", "en")
	if err != nil {
		t.Fatalf("DocumentFor: %v", err)
	}
	if doc.Status != StatusCurrent || doc.Language != "en" || doc.PrevailingLanguage != "pt-BR" {
		t.Fatalf("doc=%+v", doc)
	}
	if len(doc.Sections) == 0 || len(doc.Preamble) == 0 {
		t.Fatal("documento sem conteúdo")
	}
}

func TestDocumentForRejectsUnregisteredVersion(t *testing.T) {
	for _, tc := range []struct{ version, lang string }{
		{"beta-999", ""},
		{"beta-1", "xx-YY"},
	} {
		if _, err := DocumentFor("eula", tc.version, tc.lang); !errors.Is(err, ErrNotFound) {
			t.Fatalf("version=%s lang=%s err=%v", tc.version, tc.lang, err)
		}
	}
}
