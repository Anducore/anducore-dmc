//go:build windows

package shellenv

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type packageCandidate struct {
	path    string
	version string
}

type appxManifest struct {
	Dependencies []struct {
		Name string `xml:"Name,attr"`
	} `xml:"Dependencies>PackageDependency"`
}

// WithDesktopAppInstallerPath acrescenta ao ambiente os diretórios do pacote
// MSIX do winget e de suas dependências. O winget é exposto aos usuários por
// App Execution Aliases no perfil, mas esses aliases não existem para o
// LocalSystem usado pelo serviço. Os diretórios reais ficam em WindowsApps e
// são protegidos pelo sistema operacional; não importamos PATH de usuários
// interativos porque isso permitiria que binários controlados por usuários
// fossem resolvidos em um shell privilegiado.
//
// Quando possível, um launcher não empacotado é preparado em uma área controlada
// do agente e colocado no início do PATH. Executar o binário fora do diretório
// MSIX faz o winget usar seu modo não empacotado, no qual o índice da fonte é
// um arquivo local atualizável. Isso evita a implantação MSIX por usuário que
// falha em sessões criadas por serviços.
func WithDesktopAppInstallerPath(environment []string) []string {
	programFiles := os.Getenv("ProgramFiles")
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}
	additions := desktopAppInstallerRuntimeDirs(filepath.Join(programFiles, "WindowsApps"), packageArchitectures(runtime.GOARCH))
	if len(additions) == 0 {
		return environment
	}
	environment = appendPathEntries(environment, additions)
	if staged := stageUnpackagedWinget(additions[0]); staged != "" {
		environment = prependPathEntries(environment, []string{staged})
	}
	return environment
}

func packageArchitectures(goarch string) []string {
	switch goarch {
	case "amd64":
		return []string{"x64"}
	case "arm64":
		return []string{"arm64", "x64"}
	case "386":
		return []string{"x86"}
	default:
		return []string{goarch}
	}
}

func desktopAppInstallerRuntimeDirs(root string, architectures []string) []string {
	installerDir := latestPackageDir(root, "Microsoft.DesktopAppInstaller", architectures)
	if installerDir == "" {
		return nil
	}
	if !fileExists(filepath.Join(installerDir, "winget.exe")) && !fileExists(filepath.Join(installerDir, "AppInstallerCLI.exe")) {
		return nil
	}

	directories := []string{installerDir}
	seen := map[string]bool{normalizePath(installerDir): true}
	for _, dependency := range manifestDependencies(filepath.Join(installerDir, "AppxManifest.xml")) {
		dependencyDir := latestPackageDir(root, dependency, architectures)
		if dependencyDir == "" {
			continue
		}
		key := normalizePath(dependencyDir)
		if seen[key] {
			continue
		}
		seen[key] = true
		directories = append(directories, dependencyDir)
	}
	return directories
}

func manifestDependencies(manifestPath string) []string {
	content, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil
	}
	manifest := appxManifest{}
	if err := xml.Unmarshal(content, &manifest); err != nil {
		return nil
	}
	dependencies := make([]string, 0, len(manifest.Dependencies))
	seen := map[string]bool{}
	for _, dependency := range manifest.Dependencies {
		name := strings.TrimSpace(dependency.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		dependencies = append(dependencies, name)
	}
	return dependencies
}

func latestPackageDir(root, packageName string, architectures []string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	for _, architecture := range architectures {
		candidates := make([]packageCandidate, 0, 2)
		prefix := packageName + "_"
		for _, entry := range entries {
			if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
				continue
			}
			version, packageArchitecture, ok := splitPackageDirectoryName(entry.Name())
			if !ok || !strings.EqualFold(packageArchitecture, architecture) {
				continue
			}
			candidates = append(candidates, packageCandidate{path: filepath.Join(root, entry.Name()), version: version})
		}
		if len(candidates) == 0 {
			continue
		}
		sort.Slice(candidates, func(left, right int) bool {
			return compareVersions(candidates[left].version, candidates[right].version) > 0
		})
		return candidates[0].path
	}
	return ""
}

func splitPackageDirectoryName(name string) (version, architecture string, ok bool) {
	parts := strings.Split(name, "_")
	if len(parts) < 4 {
		return "", "", false
	}
	return parts[1], parts[2], parts[1] != "" && parts[2] != ""
}

func compareVersions(left, right string) int {
	leftParts := strings.Split(left, ".")
	rightParts := strings.Split(right, ".")
	length := len(leftParts)
	if len(rightParts) > length {
		length = len(rightParts)
	}
	for index := 0; index < length; index++ {
		leftValue := versionPart(leftParts, index)
		rightValue := versionPart(rightParts, index)
		if leftValue < rightValue {
			return -1
		}
		if leftValue > rightValue {
			return 1
		}
	}
	return 0
}

func versionPart(parts []string, index int) int64 {
	if index >= len(parts) {
		return 0
	}
	value, err := strconv.ParseInt(parts[index], 10, 64)
	if err != nil {
		return 0
	}
	return value
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

var unpackagedWingetMu sync.Mutex

func defaultWingetStagingRoot() string {
	programFiles := os.Getenv("ProgramFiles")
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}
	return filepath.Join(programFiles, "Anducore", "DMC Agent", "winget-unpackaged")
}

func wingetStagingFileNeeded(name string) bool {
	lower := strings.ToLower(name)
	if lower == "winget.exe" {
		return true
	}
	switch filepath.Ext(lower) {
	case ".dll", ".pri", ".winmd":
		return true
	case ".json":
		return strings.HasPrefix(lower, "microsoft.winget.")
	}
	return false
}

func unpackagedWingetValid(directory string) bool {
	return fileExists(filepath.Join(directory, "winget.exe")) &&
		fileExists(filepath.Join(directory, "WindowsPackageManager.dll")) &&
		fileExists(filepath.Join(directory, ".dmc-winget-staging-v1"))
}

func copyWingetStagingFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		_ = os.Remove(destination)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destination)
		return closeErr
	}
	return nil
}

func removeWingetStagingChild(root, name string) error {
	if name == "" || name == "." || name == `..` || filepath.Base(name) != name {
		return fmt.Errorf("nome inválido no cache do winget: %q", name)
	}
	return os.RemoveAll(filepath.Join(root, name))
}

func cleanupWingetStagingTemps(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.Contains(entry.Name(), ".tmp-") {
			_ = removeWingetStagingChild(root, entry.Name())
		}
	}
}

func cleanupWingetStaging(root, keep string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || name == keep {
			continue
		}
		if strings.HasPrefix(name, "Microsoft.DesktopAppInstaller_") || strings.Contains(name, ".tmp-") {
			_ = removeWingetStagingChild(root, name)
		}
	}
}

func stageUnpackagedWinget(installerDir string) string {
	staged, err := ensureUnpackagedWinget(installerDir, defaultWingetStagingRoot())
	if err != nil {
		return ""
	}
	return staged
}

// ensureUnpackagedWinget monta um launcher não empacotado copiando
// os binários já instalados e assinados pelo Windows. O diretório fica sob
// Program Files, que já restringe escrita a administradores/SYSTEM; o núcleo
// copiado ocupa cerca de 15 MiB por versão do pacote.
func ensureUnpackagedWinget(installerDir, stagingRoot string) (string, error) {
	packageDirName := filepath.Base(installerDir)
	if !strings.HasPrefix(packageDirName, "Microsoft.DesktopAppInstaller_") {
		return "", fmt.Errorf("diretório do Desktop App Installer inesperado: %q", packageDirName)
	}
	finalDir := filepath.Join(stagingRoot, packageDirName)
	if unpackagedWingetValid(finalDir) {
		return finalDir, nil
	}

	unpackagedWingetMu.Lock()
	defer unpackagedWingetMu.Unlock()
	if unpackagedWingetValid(finalDir) {
		return finalDir, nil
	}
	if err := os.MkdirAll(stagingRoot, 0o755); err != nil {
		return "", fmt.Errorf("criar raiz do cache winget: %w", err)
	}
	cleanupWingetStagingTemps(stagingRoot)

	temporaryDir, err := os.MkdirTemp(stagingRoot, packageDirName+".tmp-")
	if err != nil {
		return "", fmt.Errorf("criar cache temporário winget: %w", err)
	}
	defer os.RemoveAll(temporaryDir)

	entries, err := os.ReadDir(installerDir)
	if err != nil {
		return "", fmt.Errorf("ler pacote do winget: %w", err)
	}
	stagedFiles := 0
	for _, entry := range entries {
		if entry.IsDir() || !wingetStagingFileNeeded(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		source := filepath.Join(installerDir, entry.Name())
		destination := filepath.Join(temporaryDir, entry.Name())
		if err := copyWingetStagingFile(source, destination); err != nil {
			return "", fmt.Errorf("preparar %s do winget: %w", entry.Name(), err)
		}
		stagedFiles++
	}
	if stagedFiles == 0 || !fileExists(filepath.Join(temporaryDir, "winget.exe")) || !fileExists(filepath.Join(temporaryDir, "WindowsPackageManager.dll")) {
		return "", fmt.Errorf("arquivos essenciais do winget não encontrados no pacote")
	}
	if err := os.WriteFile(filepath.Join(temporaryDir, ".dmc-winget-staging-v1"), []byte(packageDirName+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("gravar marcador do cache winget: %w", err)
	}

	if _, err := os.Stat(finalDir); err == nil {
		if unpackagedWingetValid(finalDir) {
			return finalDir, nil
		}
		if err := removeWingetStagingChild(stagingRoot, packageDirName); err != nil {
			return "", fmt.Errorf("remover cache winget inválido: %w", err)
		}
	}
	if err := os.Rename(temporaryDir, finalDir); err != nil {
		return "", fmt.Errorf("ativar cache winget: %w", err)
	}
	cleanupWingetStaging(stagingRoot, packageDirName)
	return finalDir, nil
}

func appendPathEntries(environment []string, additions []string) []string {
	result := append([]string(nil), environment...)
	pathIndex := -1
	for index, item := range result {
		name, _, found := strings.Cut(item, "=")
		if found && strings.EqualFold(name, "PATH") {
			pathIndex = index
			break
		}
	}
	if pathIndex == -1 {
		return append(result, "PATH="+strings.Join(additions, string(os.PathListSeparator)))
	}

	name, value, _ := strings.Cut(result[pathIndex], "=")
	result[pathIndex] = name + "=" + mergePathValue(value, additions)
	return result
}

func mergePathValue(current string, additions []string) string {
	separator := string(os.PathListSeparator)
	seen := map[string]bool{}
	for _, entry := range strings.Split(current, separator) {
		if entry != "" {
			seen[normalizePath(entry)] = true
		}
	}
	result := current
	for _, addition := range additions {
		key := normalizePath(addition)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		if result != "" && !strings.HasSuffix(result, separator) {
			result += separator
		}
		result += addition
	}
	return result
}

func prependPathEntries(environment []string, additions []string) []string {
	result := append([]string(nil), environment...)
	pathIndex := -1
	for index, item := range result {
		name, _, found := strings.Cut(item, "=")
		if found && strings.EqualFold(name, "PATH") {
			pathIndex = index
			break
		}
	}
	if pathIndex == -1 {
		return append(result, "PATH="+strings.Join(additions, string(os.PathListSeparator)))
	}

	name, value, _ := strings.Cut(result[pathIndex], "=")
	separator := string(os.PathListSeparator)
	seen := map[string]bool{}
	prefix := make([]string, 0, len(additions))
	for _, addition := range additions {
		key := normalizePath(addition)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		prefix = append(prefix, addition)
	}
	for _, entry := range strings.Split(value, separator) {
		key := normalizePath(entry)
		if key != "" {
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		prefix = append(prefix, entry)
	}
	result[pathIndex] = name + "=" + strings.Join(prefix, separator)
	return result
}

func normalizePath(path string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(path), `\`))
}
