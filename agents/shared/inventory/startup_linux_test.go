//go:build linux

package inventory

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseLinuxPasswdHomes(t *testing.T) {
	homes := parseLinuxPasswdHomes(`root:x:0:0:root:/root:/bin/bash
daemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin
ana:x:1000:1000:Ana:/home/ana:/bin/bash
semhome:x:1001:1001::/nonexistent:/usr/sbin/nologin
`)
	if len(homes) != 2 || homes[0].username != "root" || homes[1].username != "ana" {
		t.Fatalf("homes interpretados incorretamente: %#v", homes)
	}
}

func TestScanLinuxStartupLocationMarksSymlinkReadOnly(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "target.desktop")
	if err := os.WriteFile(target, []byte("[Desktop Entry]\nName=Linked\nExec=/opt/linked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	autostart := filepath.Join(directory, "autostart")
	if err := os.Mkdir(autostart, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(autostart, "linked.desktop")); err != nil {
		t.Fatal(err)
	}
	references, err := scanLinuxStartupLocation(linuxStartupLocation{path: autostart, scope: "user", user: "ana"})
	if err != nil {
		t.Fatal(err)
	}
	if len(references) != 1 {
		t.Fatalf("referências encontradas: %d", len(references))
	}
	if references[0].canToggle || references[0].item.CanToggle {
		t.Fatalf("symlink deveria permanecer somente leitura: %#v", references[0].item)
	}
}

func TestLinuxDesktopAutostartTogglePreservesRegularFile(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "example.desktop")
	original := "[Desktop Entry]\nType=Application\nName=Example\nExec=/opt/example/start\nHidden=false\nX-GNOME-Autostart-enabled=true\n"
	if err := os.WriteFile(path, []byte(original), 0o640); err != nil {
		t.Fatal(err)
	}
	reference := linuxStartupReference{path: path, enabled: true, canToggle: true}
	if err := setLinuxDesktopAutostartEnabled(reference, false); err != nil {
		t.Fatalf("desabilitar autostart: %v", err)
	}
	content, err := readLinuxDesktopFile(path)
	if err != nil {
		t.Fatal(err)
	}
	parsed := parseDesktopAutostart(content)
	if !parsed.Hidden || parsed.GNOMEAutostartBool {
		t.Fatalf("arquivo não foi desabilitado: %q %+v", content, parsed)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("permissão não preservada: %o", info.Mode().Perm())
	}
	if err := setLinuxDesktopAutostartEnabled(reference, true); err != nil {
		t.Fatalf("reabilitar autostart: %v", err)
	}
	content, err = readLinuxDesktopFile(path)
	if err != nil {
		t.Fatal(err)
	}
	parsed = parseDesktopAutostart(content)
	if parsed.Hidden || !parsed.GNOMEAutostartBool {
		t.Fatalf("arquivo não foi reabilitado: %q %+v", content, parsed)
	}
}
