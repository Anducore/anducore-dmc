//go:build linux

package inventory

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

var linuxGpuVendorNames = map[string]string{
	"0x10de": "NVIDIA",
	"0x1002": "AMD",
	"0x1022": "AMD",
	"0x8086": "Intel",
	"0x5143": "Qualcomm",
}

type linuxGpuCollector struct {
	mu       sync.Mutex
	cached   []*agentv1.GpuMetrics
	cachedAt int64
}

func newLinuxGpuCollector() *linuxGpuCollector {
	return &linuxGpuCollector{}
}

func linuxDrmCards() []string {
	entries, err := os.ReadDir("/sys/class/drm")
	if err != nil {
		return nil
	}
	cards := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		// Ignora conectores (card0-HDMI-A-1) e render nodes; somente cardN.
		if !strings.HasPrefix(name, "card") || strings.Contains(name, "-") {
			continue
		}
		if len(name) <= len("card") {
			continue
		}
		if _, err := strconv.Atoi(name[len("card"):]); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join("/sys/class/drm", name, "device")); err != nil {
			continue
		}
		cards = append(cards, name)
	}
	return cards
}

func readSysfsUint(path string) (uint64, bool) {
	value, err := strconv.ParseUint(readSysfsTrimmed(path), 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

// sample coleta o retrato de GPUs do Linux. Adaptadores NVIDIA usam o
// nvidia-smi quando disponível; demais adaptadores usam os contadores de DRM
// em sysfs, que nem sempre existem dependendo do driver.
func (c *linuxGpuCollector) sample() []*agentv1.GpuMetrics {
	c.mu.Lock()
	defer c.mu.Unlock()

	nvidia := queryLinuxNvidiaSmi()
	nvidiaIndex := 0
	cards := linuxDrmCards()
	result := make([]*agentv1.GpuMetrics, 0, len(cards)+len(nvidia))
	covered := make([]bool, len(nvidia))

	for _, card := range cards {
		devicePath := filepath.Join("/sys/class/drm", card, "device")
		vendorID := readSysfsTrimmed(filepath.Join(devicePath, "vendor"))
		vendor := linuxGpuVendorNames[vendorID]
		entry := &agentv1.GpuMetrics{DeviceType: "gpu", Vendor: vendor}
		if vendor == "NVIDIA" && nvidiaIndex < len(nvidia) {
			sample := nvidia[nvidiaIndex]
			covered[nvidiaIndex] = true
			nvidiaIndex++
			entry.Name = sample.name
			if sample.hasUtilization {
				entry.UtilizationPercent = sample.utilization
				entry.UtilizationSupported = true
			}
			if sample.hasMemory {
				entry.MemoryTotalBytes = sample.memoryTotalBytes
				entry.MemoryUsedBytes = sample.memoryUsedBytes
				entry.MemorySupported = true
			}
		} else {
			name := readSysfsTrimmed(filepath.Join(devicePath, "product_name"))
			if name == "" {
				if vendor != "" {
					name = vendor + " GPU (" + card + ")"
				} else {
					name = "GPU " + card
				}
			}
			entry.Name = strings.Join(strings.Fields(name), " ")
			if busy, ok := readSysfsUint(filepath.Join(devicePath, "gpu_busy_percent")); ok {
				entry.UtilizationPercent = clampLinuxPercent(float64(busy))
				entry.UtilizationSupported = true
			}
			vramTotal, hasTotal := readSysfsUint(filepath.Join(devicePath, "mem_info_vram_total"))
			vramUsed, hasUsed := readSysfsUint(filepath.Join(devicePath, "mem_info_vram_used"))
			if hasTotal || hasUsed {
				entry.MemoryTotalBytes = vramTotal
				entry.MemoryUsedBytes = vramUsed
				entry.MemorySupported = true
			}
		}
		result = append(result, entry)
	}

	// Adaptadores NVIDIA sem nó DRM visível ainda aparecem pelo nvidia-smi.
	for index, sample := range nvidia {
		if index < len(covered) && covered[index] {
			continue
		}
		entry := &agentv1.GpuMetrics{
			Name:       sample.name,
			Vendor:     "NVIDIA",
			DeviceType: "gpu",
		}
		if sample.hasUtilization {
			entry.UtilizationPercent = sample.utilization
			entry.UtilizationSupported = true
		}
		if sample.hasMemory {
			entry.MemoryTotalBytes = sample.memoryTotalBytes
			entry.MemoryUsedBytes = sample.memoryUsedBytes
			entry.MemorySupported = true
		}
		result = append(result, entry)
	}
	return result
}

func queryLinuxNvidiaSmi() []nvidiaSmiSample {
	path, err := exec.LookPath("nvidia-smi")
	if err != nil {
		return nil
	}
	output, err := exec.Command(path, "--query-gpu=name,utilization.gpu,memory.total,memory.used", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil
	}
	return parseNvidiaSmiCSV(string(output))
}

func parseNvidiaSmiCSV(output string) []nvidiaSmiSample {
	samples := make([]nvidiaSmiSample, 0, 2)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, ",")
		if len(fields) < 4 {
			continue
		}
		sample := nvidiaSmiSample{name: strings.TrimSpace(fields[0])}
		if utilization, err := strconv.ParseFloat(strings.TrimSpace(fields[1]), 64); err == nil {
			sample.utilization = clampLinuxPercent(utilization)
			sample.hasUtilization = true
		}
		if total, ok := parseUintLenientLinux(strings.TrimSpace(fields[2])); ok {
			sample.memoryTotalBytes = total * 1024 * 1024
		}
		if used, ok := parseUintLenientLinux(strings.TrimSpace(fields[3])); ok {
			sample.memoryUsedBytes = used * 1024 * 1024
		}
		sample.hasMemory = sample.memoryTotalBytes > 0
		samples = append(samples, sample)
	}
	return samples
}

func parseUintLenientLinux(value string) (uint64, bool) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(value, ",", ""))
	parsed, err := strconv.ParseUint(cleaned, 10, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

type nvidiaSmiSample struct {
	name             string
	utilization      float64
	hasUtilization   bool
	memoryTotalBytes uint64
	memoryUsedBytes  uint64
	hasMemory        bool
}
