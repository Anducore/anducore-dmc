//go:build windows

package platform

import "testing"

func TestDisplayTopologyResolutionLive(t *testing.T) {
	displays := EnumerateDisplays()
	if len(displays) == 0 {
		t.Fatal("nenhum monitor ativo enumerado")
	}
	primaryCount := 0
	for _, display := range displays {
		t.Logf("monitor %s name=%q pos=%d,%d size=%dx%d primary=%v dpi=%dx%d scale=%d%%", display.DeviceName, display.Name, display.X, display.Y, display.Width, display.Height, display.Primary, display.DPIX, display.DPIY, display.ScalePercent)
		if display.DeviceName == "" || display.Width == 0 || display.Height == 0 {
			t.Fatalf("topologia inválida: %+v", display)
		}
		region, err := ResolveDisplaySelection(display.DeviceName)
		if err != nil {
			t.Fatalf("resolver monitor %s: %v", display.DeviceName, err)
		}
		if region.X != display.X || region.Y != display.Y || region.Width != int32(display.Width) || region.Height != int32(display.Height) {
			t.Fatalf("região do monitor %s diverge: topology=%+v region=%+v", display.DeviceName, display, region)
		}
		if display.Primary {
			primaryCount++
		}
	}
	if primaryCount != 1 {
		t.Fatalf("deve haver exatamente um monitor primário, vieram %d", primaryCount)
	}
	primary, err := ResolveDisplaySelection("primary")
	if err != nil {
		t.Fatalf("resolver primary: %v", err)
	}
	if !primary.Primary {
		t.Fatalf("seleção primary não retornou monitor primário: %+v", primary)
	}
	all, err := ResolveDisplaySelection("all")
	if err != nil {
		t.Fatalf("resolver all: %v", err)
	}
	for _, display := range displays {
		if display.X < all.X || display.Y < all.Y || display.X+int32(display.Width) > all.X+all.Width || display.Y+int32(display.Height) > all.Y+all.Height {
			t.Fatalf("monitor %+v fora da área virtual %+v", display, all)
		}
	}
}
