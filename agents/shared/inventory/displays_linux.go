//go:build linux

package inventory

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

// collectLinuxDisplays enumera monitores conectados pelos conectores DRM em
// sysfs. A resolução é o modo preferido/primeiro exposto pelo kernel. O Linux
// não expõe a taxa de atualização em sysfs fora da sessão gráfica, então o
// campo fica zero e a interface informa a indisponibilidade.
func collectLinuxDisplays() []*agentv1.DisplayInventory {
	entries, err := os.ReadDir("/sys/class/drm")
	if err != nil {
		return nil
	}
	displays := make([]*agentv1.DisplayInventory, 0, 2)
	for _, entry := range entries {
		name := entry.Name()
		// Conectores têm o formato cardN-TIPO-N (ex.: card0-eDP-1).
		if !strings.Contains(name, "-") {
			continue
		}
		base := filepath.Join("/sys/class/drm", name)
		if readSysfsTrimmed(filepath.Join(base, "status")) != "connected" {
			continue
		}
		var width, height uint32
		modesContent := readSysfsTrimmed(filepath.Join(base, "modes"))
		if modesContent != "" {
			first := strings.Split(modesContent, "\n")[0]
			if w, h, ok := parseLinuxModeLine(first); ok {
				width = w
				height = h
			}
		}
		displayName := displayConnectorName(name)
		displays = append(displays, &agentv1.DisplayInventory{
			Name:             displayName,
			ResolutionWidth:  width,
			ResolutionHeight: height,
			State:            "connected",
			// O nome do conector DRM coincide com o nome da saída RandR nos
			// drivers atuais (modesetting/amdgpu/i915/nvidia), então serve de
			// identificador operacional para a seleção de monitor do streaming.
			DeviceName: displayName,
		})
	}
	return displays
}

// parseLinuxModeLine interpreta linhas como "1920x1080" ou "1920x1080i".
func parseLinuxModeLine(line string) (width, height uint32, ok bool) {
	line = strings.TrimSpace(strings.TrimSuffix(line, "i"))
	wText, hText, found := strings.Cut(line, "x")
	if !found {
		return 0, 0, false
	}
	w, errW := strconv.ParseUint(wText, 10, 32)
	h, errH := strconv.ParseUint(hText, 10, 32)
	if errW != nil || errH != nil || w == 0 || h == 0 {
		return 0, 0, false
	}
	return uint32(w), uint32(h), true
}

func displayConnectorName(connector string) string {
	// card0-eDP-1 → eDP-1 é mais legível que o nome completo do sysfs.
	parts := strings.SplitN(connector, "-", 2)
	if len(parts) == 2 {
		return parts[1]
	}
	return connector
}

// collectLinuxThermalZones lê temperaturas de hwmon em sysfs. Nem todo
// hardware expõe sensores acessíveis; a lista vazia é sinalizada na interface.
func collectLinuxThermalZones() []*agentv1.ThermalZoneMetrics {
	zones := make([]*agentv1.ThermalZoneMetrics, 0, 4)
	hwmons, err := os.ReadDir("/sys/class/hwmon")
	if err != nil {
		return zones
	}
	for _, hwmon := range hwmons {
		base := filepath.Join("/sys/class/hwmon", hwmon.Name())
		chipName := readSysfsTrimmed(filepath.Join(base, "name"))
		inputs, err := filepath.Glob(filepath.Join(base, "temp*_input"))
		if err != nil {
			continue
		}
		for _, input := range inputs {
			value, err := strconv.ParseInt(readSysfsTrimmed(input), 10, 64)
			if err != nil || value <= 0 {
				continue
			}
			labelFile := strings.TrimSuffix(input, "_input") + "_label"
			label := readSysfsTrimmed(labelFile)
			name := chipName
			if label != "" && chipName != "" {
				name = chipName + " " + label
			} else if label != "" {
				name = label
			}
			if name == "" {
				name = filepath.Base(input)
			}
			zones = append(zones, &agentv1.ThermalZoneMetrics{
				Name:                    name,
				TemperatureMillicelsius: value,
			})
		}
	}
	return zones
}

func hwmonZoneName(chipName, label string) string {
	chipName = cleanHardwareValue(chipName)
	label = cleanHardwareValue(label)
	switch {
	case chipName != "" && label != "":
		return chipName + ": " + label
	case label != "":
		return label
	default:
		return chipName
	}
}
