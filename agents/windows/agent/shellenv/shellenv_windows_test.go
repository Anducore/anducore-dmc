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

func TestEnsureUnpackagedWingetStagesOnlyLauncherSupportFiles(t *testing.T) {
	root := t.TempDir()
	installer := writePackage(t, root, "Microsoft.DesktopAppInstaller_1.29.380.0_x64__8wekyb3d8bbwe", true, "")
	for name, content := range map[string]string{
		"WindowsPackageManager.dll":                 "dll",
		"resources.pri":                             "resources",
		"AppInstaller.winmd":                        "metadata",
		"microsoft.winget.source.dsc.resource.json": "json",
		"AppInstaller.exe":                          "nao copiar executavel auxiliar",
		"NOTICE.txt":                                "nao copiar texto",
	} {
		if err := os.WriteFile(filepath.Join(installer, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(installer, "DotNet"), 0o755); err != nil {
		t.Fatal(err)
	}

	stagingRoot := filepath.Join(root, "staging")
	staged, err := ensureUnpackagedWinget(installer, stagingRoot)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(staged) != filepath.Base(installer) {
		t.Fatalf("diretório final inesperado: %q", staged)
	}
	for _, name := range []string{"winget.exe", "WindowsPackageManager.dll", "resources.pri", "AppInstaller.winmd", "microsoft.winget.source.dsc.resource.json", ".dmc-winget-staging-v1"} {
		if !fileExists(filepath.Join(staged, name)) {
			t.Fatalf("arquivo necessário ausente no cache: %s", name)
		}
	}
	for _, name := range []string{"AppInstaller.exe", "NOTICE.txt", "DotNet"} {
		if _, err := os.Lstat(filepath.Join(staged, name)); !os.IsNotExist(err) {
			t.Fatalf("arquivo que deveria ser omitido presente no cache: %s", name)
		}
	}

	again, err := ensureUnpackagedWinget(installer, stagingRoot)
	if err != nil || again != staged {
		t.Fatalf("cache válido não reutilizado: staged=%q again=%q err=%v", staged, again, err)
	}
}

func TestEnsureUnpackagedWingetRemovesOnlyOlderStagedVersionsAfterSuccess(t *testing.T) {
	root := t.TempDir()
	installer := writePackage(t, root, "Microsoft.DesktopAppInstaller_1.30.0.0_x64__8wekyb3d8bbwe", true, "")
	if err := os.WriteFile(filepath.Join(installer, "WindowsPackageManager.dll"), []byte("dll"), 0o644); err != nil {
		t.Fatal(err)
	}
	stagingRoot := filepath.Join(root, "staging")
	oldVersion := filepath.Join(stagingRoot, "Microsoft.DesktopAppInstaller_1.29.0.0_x64__8wekyb3d8bbwe")
	if err := os.MkdirAll(oldVersion, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureUnpackagedWinget(installer, stagingRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(oldVersion); !os.IsNotExist(err) {
		t.Fatalf("versão antiga não removida após sucesso: %v", err)
	}
}

func TestPrependPathEntriesPutsAdditionsBeforeUserAliases(t *testing.T) {
	staged := `C:\Program Files\Anducore\DMC Agent\winget-unpackaged\Microsoft.DesktopAppInstaller_1.29.380.0_x64__8wekyb3d8bbwe`
	environment := prependPathEntries([]string{`Path=C:\Users\operador\AppData\Local\Microsoft\WindowsApps;C:\Windows\System32`}, []string{staged, staged})
	_, pathValue, _ := strings.Cut(environment[0], "=")
	if !strings.HasPrefix(pathValue, staged+`;C:\Users\operador`) {
		t.Fatalf("cache não foi colocado antes do alias do usuário: %q", pathValue)
	}
	if strings.Count(strings.ToLower(pathValue), strings.ToLower(staged)) != 1 {
		t.Fatalf("cache duplicado no PATH: %q", pathValue)
	}
}

func TestWingetStagingFileNeeded(t *testing.T) {
	for _, name := range []string{"winget.exe", "WindowsPackageManager.dll", "resources.pri", "AppInstaller.winmd", "microsoft.winget.source.dsc.resource.json"} {
		if !wingetStagingFileNeeded(name) {
			t.Fatalf("arquivo necessário rejeitado: %s", name)
		}
	}
	for _, name := range []string{"AppInstaller.exe", "WindowsPackageManagerServer.exe", "NOTICE.txt", "settings.json", "DotNet"} {
		if wingetStagingFileNeeded(name) {
			t.Fatalf("arquivo desnecessário aceito: %s", name)
		}
	}
}
