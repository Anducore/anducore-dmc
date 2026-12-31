package inventory

import (
	"testing"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func TestNormalizeHardwareComponentsMergesStrongDuplicate(t *testing.T) {
	first := newHardwareComponent("network_adapter", "eno1", "", "", "", "", "up", "pci", map[string]string{
		"device_id": "pci:0000:00:1f.6", "mac_address": "00:11:22:33:44:55",
	})
	duplicate := newHardwareComponent("network_adapter", "Intel Ethernet Controller", "Intel", "I219-LM", "", "", "", "pci", map[string]string{
		"device_id": "pci:0000:00:1f.6", "driver": "e1000e",
	})
	components, truncated := normalizeHardwareComponents([]*agentv1.HardwareComponent{first, duplicate})
	if truncated || len(components) != 1 {
		t.Fatalf("deduplicação incorreta: len=%d truncated=%v", len(components), truncated)
	}
	merged := components[0]
	if merged.Name != "eno1" || merged.Manufacturer != "Intel" || merged.Model != "I219-LM" {
		t.Fatalf("mesclagem de campos incorreta: %#v", merged)
	}
	if merged.Properties["mac_address"] != "00:11:22:33:44:55" || merged.Properties["driver"] != "e1000e" {
		t.Fatalf("mesclagem de propriedades incorreta: %#v", merged.Properties)
	}
}
