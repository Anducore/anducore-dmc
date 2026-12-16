//go:build linux

package inventory

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const maxDesktopFileBytes = 128 * 1024

type linuxUserHome struct {
	username string
	home     string
}

type linuxStartupLocation struct {
	path  string
	scope string
	user  string
}

type linuxStartupReference struct {
	item      *agentv1.StartupProgram
	path      string
	enabled   bool
	canToggle bool
}

func parseLinuxPasswdHomes(content string) []linuxUserHome {
	homes := make([]linuxUserHome, 0, 16)
	seen := make(map[string]bool)
	for _, line := range strings.Split(content, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ":")
		if len(fields) < 6 {
			continue
		}
		username := fields[0]
		home := fields[5]
		if username == "" || home == "" || home == "/nonexistent" || home == "/dev/null" || seen[home] {
			continue
		}
		if username != "root" && !strings.HasPrefix(home, "/home/") {
			continue
		}
		seen[home] = true
		homes = append(homes, linuxUserHome{username: username, home: home})
	}
	return homes
}

func linuxStartupLocations() []linuxStartupLocation {
	locations := []linuxStartupLocation{{path: "/etc/xdg/autostart", scope: "system"}}
	if content, err := os.ReadFile("/etc/passwd"); err == nil {
		for _, userHome := range parseLinuxPasswdHomes(string(content)) {
			locations = append(locations, linuxStartupLocation{
				path: filepath.Join(userHome.home, ".config", "autostart"), scope: "user", user: userHome.username,
			})
		}
	}
	return locations
}

func readLinuxDesktopFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	limited := io.LimitReader(file, maxDesktopFileBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", err
	}
	if len(data) > maxDesktopFileBytes {
		return "", errors.New("arquivo .desktop excede o limite de segurança")
	}
	return string(data), nil
}

func scanLinuxStartupLocation(location linuxStartupLocation) ([]linuxStartupReference, error) {
	entries, err := os.ReadDir(location.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	references := make([]linuxStartupReference, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".desktop") {
			continue
		}
		path := filepath.Join(location.path, entry.Name())
		fileInfo, err := os.Lstat(path)
		if err != nil {
			continue
		}
		isSymlink := fileInfo.Mode()&os.ModeSymlink != 0
		if !fileInfo.Mode().IsRegular() && !isSymlink {
			continue
		}
		if isSymlink {
			targetInfo, statErr := os.Stat(path)
			if statErr != nil || !targetInfo.Mode().IsRegular() {
				continue
			}
		}
		content, err := readLinuxDesktopFile(path)
		if err != nil {
			continue
		}
		parsed := parseDesktopAutostart(content)
		name := parsed.Name
		if name == "" {
			name = strings.TrimSuffix(entry.Name(), ".desktop")
		}
		enabled := !parsed.Hidden
		if parsed.GNOMEAutostartSet && !parsed.GNOMEAutostartBool {
			enabled = false
		}
		canToggle := !isSymlink
		id := startupProgramID("xdg_autostart", location.scope, location.user, path)
		item := &agentv1.StartupProgram{
			Id: id, Name: name, Command: parsed.Exec, Scope: location.scope, Mechanism: "xdg_autostart",
			Location: location.path, User: location.user, Enabled: enabled, CanToggle: canToggle,
		}
		references = append(references, linuxStartupReference{item: item, path: path, enabled: enabled, canToggle: canToggle})
		if len(references) >= maxStartupProgramEntries {
			break
		}
	}
	return references, nil
}

func scanLinuxStartupPrograms() ([]linuxStartupReference, []string, bool) {
	missingSources := []string{"systemd_user_units", "desktop_session_scripts"}
	hadErrors := false
	references := make([]linuxStartupReference, 0, 64)
	for _, location := range linuxStartupLocations() {
		locationReferences, err := scanLinuxStartupLocation(location)
		references = append(references, locationReferences...)
		if err != nil {
			hadErrors = true
		}
	}
	sort.Slice(references, func(i, j int) bool {
		if references[i].item.Scope != references[j].item.Scope {
			return references[i].item.Scope < references[j].item.Scope
		}
		return strings.ToLower(references[i].item.Name) < strings.ToLower(references[j].item.Name)
	})
	return references, missingSources, hadErrors
}

func collectLinuxStartupPrograms() *agentv1.StartupProgramInventory {
	references, missingSources, hadErrors := scanLinuxStartupPrograms()
	items := make([]*agentv1.StartupProgram, 0, len(references))
	for _, reference := range references {
		items = append(items, reference.item)
	}
	return finishStartupProgramInventory(items, missingSources, hadErrors)
}

func findLinuxStartupProgram(programID string) (linuxStartupReference, error) {
	references, _, _ := scanLinuxStartupPrograms()
	for _, reference := range references {
		if reference.item.Id == programID {
			return reference, nil
		}
	}
	return linuxStartupReference{}, errors.New("programa de inicialização não encontrado ou inventário desatualizado")
}

func writeLinuxDesktopFileAtomic(path, content string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("a entrada não é um arquivo regular")
	}
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, "."+filepath.Base(path)+".tmp-")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.WriteString(content); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temporaryPath, info.Mode().Perm()); err != nil {
		return err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		if err := os.Chown(temporaryPath, int(stat.Uid), int(stat.Gid)); err != nil {
			return fmt.Errorf("preservar proprietário do arquivo: %w", err)
		}
	}
	return os.Rename(temporaryPath, path)
}

func setLinuxDesktopAutostartEnabled(reference linuxStartupReference, enabled bool) error {
	content, err := readLinuxDesktopFile(reference.path)
	if err != nil {
		return err
	}
	updated := upsertDesktopEntryKey(content, "Hidden", map[bool]string{true: "false", false: "true"}[enabled])
	parsed := parseDesktopAutostart(content)
	if parsed.GNOMEAutostartSet {
		updated = upsertDesktopEntryKey(updated, "X-GNOME-Autostart-enabled", map[bool]string{true: "true", false: "false"}[enabled])
	}
	if updated == content {
		return nil
	}
	return writeLinuxDesktopFileAtomic(reference.path, updated)
}

// ApplyStartupProgramOperation altera entradas XDG autostart usando a chave
// padrão Hidden. A alteração é reversível e preserva proprietário/permissões do
// arquivo por escrita atômica no mesmo diretório.
func (c *linuxCollector) ApplyStartupProgramOperation(ctx context.Context, request *agentv1.StartupProgramOperationRequest) *agentv1.StartupProgramOperationResult {
	result := &agentv1.StartupProgramOperationResult{RequestId: request.GetRequestId(), State: "failed", TimestampMs: time.Now().UnixMilli()}
	operation := strings.ToLower(strings.TrimSpace(request.GetOperation()))
	if operation != "enable" && operation != "disable" {
		result.Error = "operação deve ser enable ou disable"
		return result
	}
	select {
	case <-ctx.Done():
		result.Error = "operação cancelada"
		return result
	default:
	}
	reference, err := findLinuxStartupProgram(request.GetProgramId())
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if !reference.canToggle {
		result.State = "unsupported"
		result.Error = "entradas por symlink ou mecanismos não regulares não são alteradas por segurança"
		result.Program = reference.item
		return result
	}
	wantEnabled := operation == "enable"
	if reference.enabled != wantEnabled {
		if err := setLinuxDesktopAutostartEnabled(reference, wantEnabled); err != nil {
			result.Error = err.Error()
			return result
		}
	}
	if updated, err := findLinuxStartupProgram(request.GetProgramId()); err == nil {
		result.Program = updated.item
	} else {
		result.Program = reference.item
		result.Program.Enabled = wantEnabled
	}
	result.State = "ok"
	return result
}
