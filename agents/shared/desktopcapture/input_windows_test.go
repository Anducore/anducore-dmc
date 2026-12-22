//go:build windows

package desktopcapture

import "testing"

func TestInputAbsoluteVirtualDesktopEdges(t *testing.T) {
	region := streamInputGeometry{width: 5760, height: 2160, originX: -1920, originY: -1080, valid: true}
	if nx, ny, ok := inputAbsoluteInVirtual(0, 0, region, -1920, -1080, 5760, 2160); !ok || nx != 0 || ny != 0 {
		t.Fatalf("canto inicial da área virtual incorreto: nx=%d ny=%d ok=%v", nx, ny, ok)
	}
	if nx, ny, ok := inputAbsoluteInVirtual(1, 1, region, -1920, -1080, 5760, 2160); !ok || nx != 65535 || ny != 65535 {
		t.Fatalf("canto final da área virtual incorreto: nx=%d ny=%d ok=%v", nx, ny, ok)
	}
}

func TestInputAbsoluteMonitorWithNegativeOrigin(t *testing.T) {
	// Monitor à esquerda/acima do primário: a origem negativa precisa entrar
	// na normalização do desktop virtual em vez de ser tratada como zero.
	region := streamInputGeometry{width: 1920, height: 1080, originX: -1920, originY: -1080, valid: true}
	nx, ny, ok := inputAbsoluteInVirtual(0, 0, region, -1920, -1080, 5760, 2160)
	if !ok || nx != 0 || ny != 0 {
		t.Fatalf("início do monitor negativo incorreto: nx=%d ny=%d ok=%v", nx, ny, ok)
	}
	nx, ny, ok = inputAbsoluteInVirtual(1, 1, region, -1920, -1080, 5760, 2160)
	if !ok || nx <= 0 || ny <= 0 || nx >= 65535 || ny >= 65535 {
		t.Fatalf("fim do monitor negativo deve ser interior ao desktop virtual: nx=%d ny=%d ok=%v", nx, ny, ok)
	}
}

func TestInputAbsoluteRejectsTopologyMismatch(t *testing.T) {
	region := streamInputGeometry{width: 1920, height: 1080, originX: 5000, originY: 0, valid: true}
	if _, _, ok := inputAbsoluteInVirtual(1, 1, region, 0, 0, 3840, 2160); ok {
		t.Fatal("geometria fora do desktop virtual atual deve ser rejeitada")
	}
}
