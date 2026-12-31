//go:build windows

package inventory

import (
	"testing"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func TestParseWindowsHardwareJSONSingleRow(t *testing.T) {
	data := []byte(`{"computerSystemProducts":{"Name":"Workstation","Vendor":"Vendor"},"queryErrors":{"x":"ignored"}}`)
	// O formato esperado é array; esta amostra valida principalmente a tolerância
	// a um objeto único, que versões do PowerShell podem emitir em algumas chaves.
	parsed, err := parseWindowsHardwareJSON(data)
	if err != nil {
		t.Fatalf("parse falhou: %v", err)
	}
	if len(parsed.rows["computerSystemProducts"]) != 1 {
		t.Fatalf("linhas de sistema incorretas: %#v", parsed.rows["computerSystemProducts"])
	}
}

func TestBuildWindowsHardwareInventory(t *testing.T) {
	data := windowsHardwareData{
		queryErrors: []string{`root\cimv2/Win32_Tpm`},
		rows: map[string][]windowsHardwareRow{
			"computerSystemProducts": {{"Name": "Surface Pro", "Vendor": "Microsoft", "IdentifyingNumber": "123", "UUID": "uuid"}},
			"processors":             {{"Name": "CPU Teste", "Manufacturer": "Intel", "Architecture": float64(9), "NumberOfCores": float64(8), "NumberOfLogicalProcessors": float64(16)}},
			"physicalMemory":         {{"Manufacturer": "Samsung", "PartNumber": "ABC", "Capacity": float64(8589934592), "SMBIOSMemoryType": float64(34), "FormFactor": float64(12), "BankLabel": "BANK 0", "DeviceLocator": "DIMM0"}},
			"pnpEntities": {
				{"Name": "CPU Teste", "PNPClass": "Processor", "DeviceID": `ACPI\CPU\0`, "Status": "OK"},
				{"Name": "Software Component", "PNPClass": "SoftwareComponent", "DeviceID": `SWD\DEV\1`, "Status": "OK"},
				{"Name": "USB Mouse", "PNPClass": "Mouse", "DeviceID": `HID\VID_1\1`, "Status": "OK", "Manufacturer": "Logitech"},
				{"Name": "Integrated Camera", "PNPClass": "Camera", "DeviceID": `DISPLAY\CAM\1`, "Status": "OK"},
				{"Name": "Orientation Sensor", "PNPClass": "Sensor", "DeviceID": `HID\SENSOR\1`, "Status": "OK"},
			},
		},
	}
	report := buildWindowsHardwareInventory(data, 123)
	if report.CollectionState != "partial" {
		t.Fatalf("estado=%q, esperado partial", report.CollectionState)
	}
	counts := map[string]int{}
	var memory *agentv1.HardwareComponent
	for _, component := range report.Components {
		counts[component.Category]++
		if component.Category == "memory_module" {
			memory = component
		}
	}
	if counts["cpu"] != 1 {
		t.Fatalf("CPU duplicada ou ausente: counts=%v components=%#v", counts, report.Components)
	}
	if counts["software_component"] != 0 {
		t.Fatalf("componente de software não deveria entrar no inventário: %#v", report.Components)
	}
	if counts["input_device"] != 1 {
		t.Fatalf("mouse USB ausente: counts=%v", counts)
	}
	if counts["camera"] != 1 {
		t.Fatalf("câmera ausente: counts=%v", counts)
	}
	if counts["sensor"] != 1 {
		t.Fatalf("sensor ausente: counts=%v", counts)
	}
	if memory == nil || memory.Properties["memory_type"] != "DDR5" || memory.Properties["form_factor"] != "SO-DIMM" || memory.Properties["capacity_bytes"] != "8589934592" {
		t.Fatalf("memória incorreta: %#v", memory)
	}
}
