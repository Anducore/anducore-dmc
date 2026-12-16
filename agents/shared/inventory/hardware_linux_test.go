//go:build linux

package inventory

import "testing"

func TestParseLinuxCPUInfoInventory(t *testing.T) {
	data := `processor	: 0
vendor_id	: GenuineIntel
cpu family	: 6
model		: 189
model name	: Intel(R) Core(TM) Ultra 7 268V
stepping	: 2
cpu MHz		: 2200.000
cache size	: 24576 KB
physical id	: 0
core id		: 0
flags		: fpu vme de pse tsc msr pae mce cx8 avx2 vmx

processor	: 1
vendor_id	: GenuineIntel
cpu family	: 6
model		: 189
model name	: Intel(R) Core(TM) Ultra 7 268V
stepping	: 2
cpu MHz		: 2200.000
cache size	: 24576 KB
physical id	: 0
core id		: 1
flags		: fpu vme de pse tsc msr pae mce cx8 avx2 vmx
`
	components := parseLinuxCPUInfoInventory(data)
	if len(components) != 1 {
		t.Fatalf("esperava um socket/agrupamento, obteve %d", len(components))
	}
	cpu := components[0]
	if cpu.Name != "Intel(R) Core(TM) Ultra 7 268V" || cpu.Manufacturer != "GenuineIntel" {
		t.Fatalf("cpu incorreta: %#v", cpu)
	}
	if cpu.Properties["physical_cores"] != "2" || cpu.Properties["logical_cores"] != "2" || cpu.Properties["architecture"] != "" {
		t.Fatalf("propriedades de cpu incorretas: %#v", cpu.Properties)
	}
	if cpu.Properties["features"] == "" {
		t.Fatalf("features não resumidas: %#v", cpu.Properties)
	}
}

func TestParseLinuxDMIDecodeMemory(t *testing.T) {
	output := `# dmidecode 3.5
Getting SMBIOS data from sysfs.
SMBIOS 3.6.0 present.

Handle 0x0010, DMI type 17, 92 bytes
Memory Device
	Array Handle: 0x000F
	Error Information Handle: Not Provided
	Total Width: 64 bits
	Data Width: 64 bits
	Size: 16 GB
	Form Factor: SODIMM
	Set: None
	Locator: Controller0-ChannelA-DIMM0
	Bank Locator: BANK 0
	Type: DDR5
	Type Detail: Synchronous
	Speed: 6400 MT/s
	Manufacturer: Samsung
	Serial Number: 1234ABCD
	Asset Tag: Not Specified
	Part Number: M425R2GA3BB0-CW
	Rank: 1
	Configured Memory Speed: 6400 MT/s

Handle 0x0011, DMI type 17, 92 bytes
Memory Device
	Size: No Module Installed
`
	modules := parseLinuxDMIDecodeMemory(output)
	if len(modules) != 1 {
		t.Fatalf("esperava um módulo, obteve %d", len(modules))
	}
	module := modules[0]
	if module.Manufacturer != "Samsung" || module.Model != "M425R2GA3BB0-CW" || module.SerialNumber != "1234ABCD" {
		t.Fatalf("módulo incorreto: %#v", module)
	}
	if module.Properties["size"] != "16 GB" || module.Properties["capacity_bytes"] != "17179869184" || module.Properties["type"] != "DDR5" || module.Properties["speed"] != "6400 MT/s" {
		t.Fatalf("propriedades do módulo incorretas: %#v", module.Properties)
	}
}

func TestParseLinuxLSUSB(t *testing.T) {
	parsed := parseLinuxLSUSB("Bus 001 Device 002: ID 046d:c548 Logitech, Inc. Logi Bolt Receiver\nBus 001 Device 001: ID 1d6b:0002 Linux Foundation 2.0 root hub\n")
	if parsed["046d:c548"] != "Logitech, Inc. Logi Bolt Receiver" {
		t.Fatalf("nome USB incorreto: %#v", parsed)
	}
}

func TestSplitLinuxLSPCIMachineLine(t *testing.T) {
	fields := splitLinuxLSPCIMachineLine(`0000:00:02.0 "VGA compatible controller" "Intel Corporation" "Alder Lake-P GT2" -r02 -p00 "Intel Corporation" "Device 1234"`)
	if len(fields) < 4 || fields[0] != "0000:00:02.0" || fields[1] != "VGA compatible controller" || fields[2] != "Intel Corporation" || fields[3] != "Alder Lake-P GT2" {
		t.Fatalf("campos incorretos: %#v", fields)
	}
}

func TestLinuxPCICategory(t *testing.T) {
	if category, ok := linuxPCICategory("0x030000", "VGA compatible controller"); !ok || category != "gpu" {
		t.Fatalf("gpu não classificada: %q %v", category, ok)
	}
	if category, ok := linuxPCICategory("0x120000", "Processing accelerators"); !ok || category != "npu" {
		t.Fatalf("acelerador não classificado: %q %v", category, ok)
	}
}

func TestLinuxPCISlotFromDevicePath(t *testing.T) {
	pciPath := "/sys/devices/pci0000:00/0000:00:1c.0/0000:03:00.0"
	if slot := linuxPCISlotFromDevicePath(pciPath); slot != "0000:03:00.0" {
		t.Fatalf("slot PCI final incorreto: %q", slot)
	}
	usbPath := "/sys/devices/pci0000:00/0000:00:14.0/usb1/1-2/1-2:1.0"
	if slot := linuxPCISlotFromDevicePath(usbPath); slot != "" {
		t.Fatalf("dispositivo USB não deveria herdar slot da controladora PCI: %q", slot)
	}
}
