//go:build linux

package desktopcapture

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

// streamMonitorInfos enumera monitores conectados pelos conectores DRM em
// sysfs — a mesma fonte do inventário — para que o console ofereça seleção
// individual mesmo quando o inventário cacheado está desatualizado. Posição
// e flag primária não são expostas por sysfs e ficam zeradas; a resolução
// RandR da seleção continua sendo feita pelo helper na sessão X11.
func streamMonitorInfos() []*agentv1.DesktopMonitorInfo {
	entries, err := os.ReadDir("/sys/class/drm")
	if err != nil {
		return nil
	}
	monitors := make([]*agentv1.DesktopMonitorInfo, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !strings.Contains(name, "-") {
			continue
		}
		base := filepath.Join("/sys/class/drm", name)
		content, err := os.ReadFile(filepath.Join(base, "status"))
		if err != nil || strings.TrimSpace(string(content)) != "connected" {
			continue
		}
		var width, height uint32
		if modesContent, err := os.ReadFile(filepath.Join(base, "modes")); err == nil {
			first, _, _ := strings.Cut(string(modesContent), "\n")
			width, height = parseStreamMonitorMode(strings.TrimSpace(strings.TrimSuffix(first, "i")))
		}
		connector := name
		if parts := strings.SplitN(name, "-", 2); len(parts) == 2 {
			connector = parts[1]
		}
		monitors = append(monitors, &agentv1.DesktopMonitorInfo{
			DeviceName: connector,
			Name:       connector,
			Width:      width,
			Height:     height,
		})
	}
	return monitors
}

func parseStreamMonitorMode(line string) (uint32, uint32) {
	wText, hText, found := strings.Cut(line, "x")
	if !found {
		return 0, 0
	}
	width, errW := strconv.ParseUint(wText, 10, 32)
	height, errH := strconv.ParseUint(hText, 10, 32)
	if errW != nil || errH != nil || width == 0 || height == 0 {
		return 0, 0
	}
	return uint32(width), uint32(height)
}
