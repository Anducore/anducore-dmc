package inventory

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const maxStartupProgramEntries = 256

// startupProgramID gera um identificador opaco e estável sem expor no próprio ID
// caminhos, usuários ou mecanismos específicos da plataforma.
func startupProgramID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func finishStartupProgramInventory(items []*agentv1.StartupProgram, missingSources []string, hadErrors bool) *agentv1.StartupProgramInventory {
	state := "ok"
	if hadErrors || len(missingSources) > 0 {
		state = "partial"
	}
	if len(items) == 0 && hadErrors {
		state = "unavailable"
	}
	if len(items) > maxStartupProgramEntries {
		items = items[:maxStartupProgramEntries]
		missingSources = appendMissingStartupSource(missingSources, "entry_limit")
		state = "partial"
	}
	return &agentv1.StartupProgramInventory{
		CollectedAtMs:   time.Now().UnixMilli(),
		CollectionState: state,
		MissingSources:  missingSources,
		Items:           items,
	}
}

func appendMissingStartupSource(sources []string, source string) []string {
	for _, existing := range sources {
		if existing == source {
			return sources
		}
	}
	return append(sources, source)
}

type desktopEntryValues struct {
	Name               string
	Exec               string
	Hidden             bool
	GNOMEAutostartSet  bool
	GNOMEAutostartBool bool
}

func parseDesktopAutostart(content string) desktopEntryValues {
	values := desktopEntryValues{}
	inDesktopEntry := false
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inDesktopEntry = line == "[Desktop Entry]"
			continue
		}
		if !inDesktopEntry {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Name":
			values.Name = strings.TrimSpace(value)
		case "Exec":
			values.Exec = strings.TrimSpace(value)
		case "Hidden":
			values.Hidden = strings.EqualFold(strings.TrimSpace(value), "true")
		case "X-GNOME-Autostart-enabled":
			values.GNOMEAutostartSet = true
			values.GNOMEAutostartBool = strings.EqualFold(strings.TrimSpace(value), "true")
		}
	}
	return values
}

// upsertDesktopEntryKey substitui ou adiciona uma chave dentro de [Desktop Entry]
// preservando as demais linhas do arquivo. A saída usa quebras LF, formato nativo
// dos arquivos .desktop em Linux.
func upsertDesktopEntryKey(content, wantedKey, wantedValue string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	result := make([]string, 0, len(lines)+3)
	inDesktopEntry := false
	seenSection := false
	replaced := false
	inserted := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			if inDesktopEntry && !replaced && !inserted {
				result = append(result, wantedKey+"="+wantedValue)
				inserted = true
			}
			inDesktopEntry = trimmed == "[Desktop Entry]"
			seenSection = seenSection || inDesktopEntry
			result = append(result, line)
			continue
		}
		if inDesktopEntry {
			key, _, found := strings.Cut(line, "=")
			if found && strings.TrimSpace(key) == wantedKey {
				if !replaced {
					result = append(result, wantedKey+"="+wantedValue)
					replaced = true
				}
				continue
			}
		}
		result = append(result, line)
	}
	if !seenSection {
		if len(result) > 0 && strings.TrimSpace(result[len(result)-1]) != "" {
			result = append(result, "")
		}
		result = append(result, "[Desktop Entry]", wantedKey+"="+wantedValue)
	} else if inDesktopEntry && !replaced && !inserted {
		index := len(result)
		if index > 0 && result[index-1] == "" {
			index--
		}
		result = append(result[:index], append([]string{wantedKey + "=" + wantedValue}, result[index:]...)...)
	}
	return strings.Join(result, "\n")
}
