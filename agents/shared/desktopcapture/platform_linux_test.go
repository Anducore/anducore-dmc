//go:build linux

package desktopcapture

import (
	"context"
	"testing"
)

func TestChooseLinuxGraphicalSessionPrefersActiveGraphicalUser(t *testing.T) {
	sessions := []linuxGraphicalSession{
		{ID: "1", Username: "root", State: "active", Type: "tty", Class: "user"},
		{ID: "2", Username: "alice", State: "online", Type: "wayland", Class: "user", Display: "wayland-0"},
		{ID: "3", Username: "bob", State: "active", Type: "x11", Class: "user", Display: ":0"},
	}
	session, ok := chooseLinuxCaptureGraphicalSession(sessions)
	if !ok || session.ID != "3" {
		t.Fatalf("sessão escolhida inesperada: %#v ok=%v", session, ok)
	}
}

func TestLinuxCaptureCandidatesSeparateWaylandAndX11(t *testing.T) {
	wayland := linuxCaptureCandidates("wayland")
	if len(wayland) == 0 || wayland[0].binary != "grim" {
		t.Fatalf("candidatos Wayland inesperados: %#v", wayland)
	}
	x11 := linuxCaptureCandidates("x11")
	if len(x11) == 0 || x11[0].binary != "import" {
		t.Fatalf("candidatos X11 inesperados: %#v", x11)
	}
	for _, candidate := range x11[:2] {
		if candidate.binary == "grim" {
			t.Fatalf("grim não deve ser tentado em X11: %#v", x11)
		}
	}
}

func TestReadLinuxCaptureFileAsUserDelegatesReadToSessionUser(t *testing.T) {
	original := runCaptureUserBinary
	defer func() { runCaptureUserBinary = original }()
	called := false
	runCaptureUserBinary = func(_ context.Context, session linuxGraphicalSession, name string, args ...string) captureCommandOutput {
		called = true
		if name != "cat" || len(args) != 1 || args[0] != "/tmp/capture.png" || session.Username != "alice" {
			t.Fatalf("leitura delegada inesperada: user=%s name=%s args=%v", session.Username, name, args)
		}
		return captureCommandOutput{stdout: []byte("png-temporario")}
	}
	data, err := readLinuxCaptureFileAsUser(context.Background(), linuxGraphicalSession{Username: "alice"}, "/tmp/capture.png")
	if err != nil {
		t.Fatal(err)
	}
	if !called || string(data) != "png-temporario" {
		t.Fatalf("leitura delegada não ocorreu como esperado: called=%v data=%q", called, data)
	}
}
