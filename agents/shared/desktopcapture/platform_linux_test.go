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
	// wayland online ve x11 active eşit skor alır — deterministik kural ilk
	// eşleşeni kazanır; tty olan root oturumu skor dışı kalır.
	if !ok || session.ID != "2" {
		t.Fatalf("sessão escolhida inesperada: %#v ok=%v", session, ok)
	}
}

func TestLinuxCaptureCandidatesSeparateWaylandAndX11(t *testing.T) {
	wayland := linuxCaptureCandidates("wayland")
	hasGrim := false
	for _, c := range wayland {
		if c.binary == "grim" {
			hasGrim = true
		}
	}
	if !hasGrim {
		t.Fatalf("wayland adayları grim içermeli: %#v", wayland)
	}
	x11 := linuxCaptureCandidates("x11")
	hasImport := false
	for _, c := range x11 {
		if c.binary == "import" {
			hasImport = true
		}
	}
	if !hasImport {
		t.Fatalf("x11 adayları import içermeli: %#v", x11)
	}
	for _, candidate := range x11[:2] {
		if candidate.binary == "grim" {
			t.Fatalf("grim ilk iki x11 adayında olmamalı: %#v", x11)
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
