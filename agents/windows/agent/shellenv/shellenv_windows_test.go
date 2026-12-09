//go:build windows

package shellenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePackage(t *testing.T, root, name string, executable bool, manifest string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if executable {
		if err := os.WriteFile(filepath.Join(path, "winget.exe"), []byte("teste"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if manifest != "" {
		if err := os.WriteFile(filepath.Join(path, "AppxManifest.xml"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestDesktopAppInstallerRuntimeDirsChoosesNewestVersionAndDependencies(t *testing.T) {
	root := t.TempDir()
	manifest := `<?xml version="1.0" encoding="utf-8"?>
<Package><Dependencies>
<PackageDependency Name="Microsoft.VCLibs.140.00.UWPDesktop" MinVersion="14.0.0.0"/>
<PackageDependency Name="Microsoft.WindowsAppRuntime.1.8" MinVersion="8000.0.0.0"/>
</Dependencies></Package>`
	writePackage(t, root, "Microsoft.DesktopAppInstaller_1.9.100.0_x64__8wekyb3d8bbwe", true, manifest)
	newest := writePackage(t, root, "Microsoft.DesktopAppInstaller_1.29.380.0_x64__8wekyb3d8bbwe", true, manifest)
	vclibs := writePackage(t, root, "Microsoft.VCLibs.140.00.UWPDesktop_14.0.33728.0_x64__8wekyb3d8bbwe", false, "")
	runtime := writePackage(t, root, "Microsoft.WindowsAppRuntime.1.8_8000.994.2142.0_x64__8wekyb3d8bbwe", false, "")

	directories := desktopAppInstallerRuntimeDirs(root, []string{"x64"})
	if len(directories) != 3 {
		t.Fatalf("diretórios inesperados: %#v", directories)
	}
	if directories[0] != newest {
		t.Fatalf("versão mais nova não escolhida: got=%q want=%q all=%#v", directories[0], newest, directories)
	}
	joined := strings.Join(directories, "\n")
	if !strings.Contains(joined, vclibs) || !strings.Contains(joined, runtime) {
		t.Fatalf("dependências ausentes: %#v", directories)
	}
}

func TestDesktopAppInstallerRuntimeDirsPrefersNativeArchitecture(t *testing.T) {
	root := t.TempDir()
	writePackage(t, root, "Microsoft.DesktopAppInstaller_1.30.0.0_x64__8wekyb3d8bbwe", true, "")
	native := writePackage(t, root, "Microsoft.DesktopAppInstaller_1.29.0.0_arm64__8wekyb3d8bbwe", true, "")
	directories := desktopAppInstallerRuntimeDirs(root, []string{"arm64", "x64"})
	if len(directories) == 0 || directories[0] != native {
		t.Fatalf("arquitetura nativa não preferida: %#v want=%q", directories, native)
	}
}

func TestAppendPathEntriesMergesWithoutDuplicating(t *testing.T) {
	addition := `C:\Program Files\WindowsApps\Microsoft.DesktopAppInstaller_1.29.380.0_x64__8wekyb3d8bbwe`
	environment := appendPathEntries([]string{`Path=C:\Windows;C:\Windows\System32`, "TERM=xterm"}, []string{addition, addition})
	if len(environment) != 2 {
		t.Fatalf("ambiente alterado incorretamente: %#v", environment)
	}
	_, pathValue, _ := strings.Cut(environment[0], "=")
	if strings.Count(strings.ToLower(pathValue), strings.ToLower(addition)) != 1 {
		t.Fatalf("adição duplicada no PATH: %q", pathValue)
	}
	if !strings.HasPrefix(pathValue, `C:\Windows;C:\Windows\System32;`) {
		t.Fatalf("PATH original não preservado: %q", pathValue)
	}

	environment = appendPathEntries(environment, []string{addition})
	_, mergedAgain, _ := strings.Cut(environment[0], "=")
	if strings.Count(strings.ToLower(mergedAgain), strings.ToLower(addition)) != 1 {
		t.Fatalf("adição duplicada em segunda mesclagem: %q", mergedAgain)
	}
}

func TestDesktopAppInstallerRuntimeDirsRequiresExecutable(t *testing.T) {
	root := t.TempDir()
	writePackage(t, root, "Microsoft.DesktopAppInstaller_1.29.380.0_x64__8wekyb3d8bbwe", false, "")
	if directories := desktopAppInstallerRuntimeDirs(root, []string{"x64"}); len(directories) != 0 {
		t.Fatalf("diretório sem executável não deveria ser usado: %#v", directories)
	}
}
