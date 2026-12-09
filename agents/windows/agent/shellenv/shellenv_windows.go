//go:build windows

package shellenv

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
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
func WithDesktopAppInstallerPath(environment []string) []string {
	programFiles := os.Getenv("ProgramFiles")
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}
	additions := desktopAppInstallerRuntimeDirs(filepath.Join(programFiles, "WindowsApps"), packageArchitectures(runtime.GOARCH))
	if len(additions) == 0 {
		return environment
	}
	return appendPathEntries(environment, additions)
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

func normalizePath(path string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(path), `\`))
}
