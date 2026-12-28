//go:build linux

package desktopcapture

import "testing"

func testX11Geometry() x11InputGeometry {
	// Raiz 3840x1080, região capturada do monitor direito 1920x1080 em x=1920.
	return x11InputGeometry{
		valid:   true,
		originX: 1920, originY: 0, width: 1920, height: 1080,
		rootW: 3840, rootH: 1080,
	}
}

func TestX11RootPointMapsRegionOffset(t *testing.T) {
	geo := testX11Geometry()
	x, y, ok := x11RootPoint(0, 0, geo)
	if !ok || x != 1920 || y != 0 {
		t.Fatalf("canto inicial: x=%d y=%d ok=%v", x, y, ok)
	}
	x, y, ok = x11RootPoint(1, 1, geo)
	if !ok || x != 3839 || y != 1079 {
		t.Fatalf("canto final: x=%d y=%d ok=%v", x, y, ok)
	}
	x, y, ok = x11RootPoint(0.5, 0.5, geo)
	if !ok || x != 2880 || y != 540 {
		t.Fatalf("centro: x=%d y=%d ok=%v", x, y, ok)
	}
}

func TestX11RootPointRejectsInvalidInput(t *testing.T) {
	geo := testX11Geometry()
	cases := []struct {
		name   string
		fx, fy float64
		geo    x11InputGeometry
	}{
		{"fração negativa", -0.01, 0.5, geo},
		{"fração acima de 1", 0.5, 1.01, geo},
		{"NaN", 0.5, nanFloat(), geo},
		{"sem geometria", 0.5, 0.5, x11InputGeometry{}},
	}
	for _, tc := range cases {
		if _, _, ok := x11RootPoint(tc.fx, tc.fy, tc.geo); ok {
			t.Fatalf("%s deveria ser descartado", tc.name)
		}
	}
}

func nanFloat() float64 {
	z := 0.0
	return z / z
}

func TestX11KeycodeTranslation(t *testing.T) {
	// Letra A: scan code set 1 = 30, evdev KEY_A = 30, keycode X = 38.
	if code := x11Keycode(30, false); code != 38 {
		t.Fatalf("keycode de A: %d", code)
	}
	// Seta direita (E0 77): evdev KEY_RIGHT = 106, keycode X = 114.
	if code := x11Keycode(77, true); code != 114 {
		t.Fatalf("keycode de seta direita: %d", code)
	}
	// Sem prefixo E0 o mesmo código é o scan code base.
	if code := x11Keycode(77, false); code != 85 {
		t.Fatalf("keycode sem extensão: %d", code)
	}
	// Códigos não injetáveis.
	for _, scan := range [][2]uint32{{0, 0}, {0x100, 0}, {70, 1}} {
		if code := x11Keycode(scan[0], scan[1] != 0); code != 0 {
			t.Fatalf("scan %v esperado 0, veio %d", scan, code)
		}
	}
}

func TestX11PhysicalButtonLeftHanded(t *testing.T) {
	// Mapa padrão: físico 1→lógico 1, 2→2, 3→3.
	normal := &x11InputInjector{pointerMap: []byte{1, 2, 3, 4, 5, 6, 7, 8, 9}}
	if b := normal.x11PhysicalButton(1); b != 1 {
		t.Fatalf("botão primário sem inversão: %d", b)
	}
	// Mapa invertido (mão esquerda): físico 3 emite o lógico 1.
	swapped := &x11InputInjector{pointerMap: []byte{3, 2, 1, 4, 5, 6, 7, 8, 9}}
	if b := swapped.x11PhysicalButton(1); b != 3 {
		t.Fatalf("botão primário com inversão: %d", b)
	}
	if b := swapped.x11PhysicalButton(3); b != 1 {
		t.Fatalf("botão secundário com inversão: %d", b)
	}
	// Sem mapa consultável, o lógico é usado direto.
	bare := &x11InputInjector{}
	if b := bare.x11PhysicalButton(2); b != 2 {
		t.Fatalf("botão sem mapa: %d", b)
	}
}
