package inventory

import (
	"strings"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const maxHardwareComponents = 512

func cleanHardwareValue(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

func hardwareProperties() map[string]string {
	return make(map[string]string, 8)
}

func setHardwareProperty(properties map[string]string, key, value string) {
	value = cleanHardwareValue(value)
	if value == "" || strings.EqualFold(value, "unknown") || strings.EqualFold(value, "none") || strings.EqualFold(value, "not specified") {
		return
	}
	properties[key] = value
}

func newHardwareComponent(category, name, manufacturer, model, serial, location, status, connection string, properties map[string]string) *agentv1.HardwareComponent {
	if properties == nil {
		properties = hardwareProperties()
	}
	return &agentv1.HardwareComponent{
		Category:     cleanHardwareValue(category),
		Name:         cleanHardwareValue(name),
		Manufacturer: cleanHardwareValue(manufacturer),
		Model:        cleanHardwareValue(model),
		SerialNumber: cleanHardwareValue(serial),
		Location:     cleanHardwareValue(location),
		Status:       cleanHardwareValue(status),
		Connection:   cleanHardwareValue(connection),
		Properties:   properties,
	}
}

func hardwareIdentity(component *agentv1.HardwareComponent) string {
	if component == nil {
		return ""
	}
	if id := cleanHardwareValue(component.Properties["device_id"]); id != "" {
		return "id:" + strings.ToUpper(id)
	}
	if id := cleanHardwareValue(component.Properties["sysfs_path"]); id != "" {
		return "sysfs:" + strings.ToLower(id)
	}
	parts := []string{component.Category, component.Name, component.Manufacturer, component.Model, component.SerialNumber, component.Location}
	return "component:" + strings.ToUpper(strings.Join(parts, "\x00"))
}

func mergeHardwareComponent(target, source *agentv1.HardwareComponent) {
	if target == nil || source == nil {
		return
	}
	if target.Category == "" {
		target.Category = source.Category
	}
	if target.Name == "" {
		target.Name = source.Name
	}
	if target.Manufacturer == "" {
		target.Manufacturer = source.Manufacturer
	}
	if target.Model == "" {
		target.Model = source.Model
	}
	if target.SerialNumber == "" {
		target.SerialNumber = source.SerialNumber
	}
	if target.Location == "" {
		target.Location = source.Location
	}
	if target.Status == "" {
		target.Status = source.Status
	}
	if target.Connection == "" {
		target.Connection = source.Connection
	}
	if len(source.Properties) > 0 {
		if target.Properties == nil {
			target.Properties = make(map[string]string, len(source.Properties))
		}
		for key, value := range source.Properties {
			if _, exists := target.Properties[key]; !exists {
				target.Properties[key] = value
			}
		}
	}
}

func normalizeHardwareComponents(components []*agentv1.HardwareComponent) ([]*agentv1.HardwareComponent, bool) {
	seen := make(map[string]int, len(components))
	result := make([]*agentv1.HardwareComponent, 0, len(components))
	for _, component := range components {
		if component == nil || component.Name == "" && component.Model == "" {
			continue
		}
		if component.Name == "" {
			component.Name = component.Model
		}
		if component.Category == "" {
			component.Category = "other_hardware"
		}
		key := hardwareIdentity(component)
		if key != "" {
			if existingIndex, exists := seen[key]; exists {
				mergeHardwareComponent(result[existingIndex], component)
				continue
			}
		}
		seen[key] = len(result)
		result = append(result, component)
	}
	truncated := false
	if len(result) > maxHardwareComponents {
		result = result[:maxHardwareComponents]
		truncated = true
	}
	return result, truncated
}

func finishHardwareInventory(components []*agentv1.HardwareComponent, missing []string, collectedAtMs int64) *agentv1.HardwareInventory {
	normalized, truncated := normalizeHardwareComponents(components)
	missingSet := make(map[string]bool, len(missing)+1)
	compactMissing := make([]string, 0, len(missing)+1)
	for _, source := range missing {
		source = cleanHardwareValue(source)
		if source == "" || missingSet[source] {
			continue
		}
		missingSet[source] = true
		compactMissing = append(compactMissing, source)
	}
	if truncated && !missingSet["hardware_component_limit"] {
		compactMissing = append(compactMissing, "hardware_component_limit")
	}
	state := "ok"
	if len(normalized) == 0 {
		state = "unavailable"
	} else if len(compactMissing) > 0 {
		state = "partial"
	}
	return &agentv1.HardwareInventory{
		CollectedAtMs:   collectedAtMs,
		CollectionState: state,
		MissingSources:  compactMissing,
		Components:      normalized,
	}
}

func firstNonEmptyHardware(values ...string) string {
	for _, value := range values {
		if cleanHardwareValue(value) != "" {
			return cleanHardwareValue(value)
		}
	}
	return ""
}

func mergeMissingHardware(base []string, values ...string) []string {
	for _, value := range values {
		if cleanHardwareValue(value) != "" {
			base = append(base, value)
		}
	}
	return base
}
