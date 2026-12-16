//go:build windows

package inventory

import (
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestCollectWindowsStartupProgramsShape(t *testing.T) {
	inventory := collectWindowsStartupPrograms()
	if inventory == nil {
		t.Fatal("inventário de inicialização ausente")
	}
	if inventory.CollectionState == "" || inventory.CollectionState == "unsupported" {
		t.Fatalf("estado de coleta inválido: %q", inventory.CollectionState)
	}
	seen := map[string]bool{}
	for _, item := range inventory.Items {
		if item.Id == "" || item.Name == "" || item.Mechanism == "" || item.Scope == "" {
			t.Fatalf("entrada incompleta: %#v", item)
		}
		if seen[item.Id] {
			t.Fatalf("ID duplicado no inventário: %s", item.Id)
		}
		seen[item.Id] = true
	}
}

func writeWindowsStartupTestValue(t *testing.T, path, name, value string) {
	t.Helper()
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		t.Fatalf("criar chave de teste %s: %v", path, err)
	}
	defer key.Close()
	if err := key.SetStringValue(name, value); err != nil {
		t.Fatalf("gravar valor de teste %s: %v", name, err)
	}
}

func readWindowsStartupTestValue(t *testing.T, path, name string) string {
	t.Helper()
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("abrir chave de teste %s: %v", path, err)
	}
	defer key.Close()
	value, _, err := key.GetStringValue(name)
	if err != nil {
		t.Fatalf("ler valor de teste %s: %v", name, err)
	}
	return value
}

func TestMoveWindowsStartupRegistryValueRefusesDifferentCollision(t *testing.T) {
	canonicalPath := `Software\AnducoreDMC-Test-Startup-` + strconv.FormatInt(time.Now().UnixNano(), 36)
	disabledPath := canonicalPath + `\` + windowsStartupDisabledSubkey
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, disabledPath)
		_ = registry.DeleteKey(registry.CURRENT_USER, canonicalPath)
	})
	writeWindowsStartupTestValue(t, canonicalPath, "One", `C:\apps\active.exe`)
	writeWindowsStartupTestValue(t, disabledPath, "One", `C:\apps\disabled.exe`)

	reference := windowsStartupReference{hive: registry.CURRENT_USER, currentPath: disabledPath, canonicalPath: canonicalPath, valueName: "One", enabled: false}
	if err := moveWindowsStartupRegistryValue(reference, true); err == nil {
		t.Fatal("colisão com valor diferente deveria ser recusada")
	}
	if got := readWindowsStartupTestValue(t, canonicalPath, "One"); got != `C:\apps\active.exe` {
		t.Fatalf("valor ativo foi sobrescrito: %q", got)
	}
	if got := readWindowsStartupTestValue(t, disabledPath, "One"); got != `C:\apps\disabled.exe` {
		t.Fatalf("valor desabilitado foi perdido: %q", got)
	}
}

func TestMoveWindowsStartupRegistryValuePreservesOtherDisabledEntries(t *testing.T) {
	canonicalPath := `Software\AnducoreDMC-Test-Startup-` + strconv.FormatInt(time.Now().UnixNano(), 36)
	disabledPath := canonicalPath + `\` + windowsStartupDisabledSubkey
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, disabledPath)
		_ = registry.DeleteKey(registry.CURRENT_USER, canonicalPath)
	})
	writeWindowsStartupTestValue(t, canonicalPath, "One", `C:\apps\one.exe`)
	writeWindowsStartupTestValue(t, disabledPath, "Two", `C:\apps\two.exe`)

	reference := windowsStartupReference{hive: registry.CURRENT_USER, currentPath: canonicalPath, canonicalPath: canonicalPath, valueName: "One", enabled: true}
	if err := moveWindowsStartupRegistryValue(reference, false); err != nil {
		t.Fatalf("desabilitar valor de teste: %v", err)
	}
	reference.currentPath = disabledPath
	reference.enabled = false
	if err := moveWindowsStartupRegistryValue(reference, true); err != nil {
		t.Fatalf("reabilitar valor de teste: %v", err)
	}

	if got := readWindowsStartupTestValue(t, canonicalPath, "One"); got != `C:\apps\one.exe` {
		t.Fatalf("valor reabilitado incorreto: %q", got)
	}
	if got := readWindowsStartupTestValue(t, disabledPath, "Two"); got != `C:\apps\two.exe` {
		t.Fatalf("outra entrada desabilitada foi perdida ou alterada: %q", got)
	}
}
