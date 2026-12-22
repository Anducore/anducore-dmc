//go:build windows

package desktopcapture

import (
	"testing"

	sharedplatform "github.com/superard/anducore-dmc/agents/shared/platform"
)

func TestTranslateCursorToRegionNegativeOrigin(t *testing.T) {
	region := sharedplatform.DisplayRegion{X: -1920, Y: -120, Width: 1920, Height: 1080}
	x, y, inside := translateCursorToRegion(-1900, -100, true, region, true)
	if !inside || x != 20 || y != 20 {
		t.Fatalf("cursor dentro da região traduzido incorretamente: x=%d y=%d inside=%v", x, y, inside)
	}
	x, y, inside = translateCursorToRegion(0, -1, true, region, true)
	if inside || x != 0 || y != 0 {
		t.Fatalf("cursor fora da região deveria ficar invisível em 0,0: x=%d y=%d inside=%v", x, y, inside)
	}
}

func TestTranslateCursorToRegionRejectsInvalidGeometry(t *testing.T) {
	region := sharedplatform.DisplayRegion{X: 0, Y: 0, Width: 100, Height: 100}
	if _, _, inside := translateCursorToRegion(10, 10, true, region, false); inside {
		t.Fatal("geometria inválida não pode autorizar cursor visível")
	}
	if _, _, inside := translateCursorToRegion(10, 10, false, region, true); inside {
		t.Fatal("cursor oculto no Windows não pode ser republicado como visível")
	}
}
