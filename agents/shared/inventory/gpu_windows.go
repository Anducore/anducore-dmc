//go:build windows

package inventory

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	pdhFmtDouble = 0x00000200
	pdhMoreData  = 0x800007D2
	pdhNoData    = 0x800007D5
)

var (
	pdhDLL                   = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQuery         = pdhDLL.NewProc("PdhOpenQueryW")
	procPdhAddCounter        = pdhDLL.NewProc("PdhAddCounterW")
	procPdhCollectQueryData  = pdhDLL.NewProc("PdhCollectQueryData")
	procPdhCloseQuery        = pdhDLL.NewProc("PdhCloseQuery")
	procPdhGetFormattedArray = pdhDLL.NewProc("PdhGetFormattedCounterArrayW")
)

type pdhFmtCounterValueItem struct {
	Name    *uint16
	CStatus uint32
	_       uint32
	Double  float64
}

func pdhOpenQuery() (uintptr, error) {
	var query uintptr
	result, _, _ := procPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&query)))
	if result != 0 {
		return 0, fmt.Errorf("PdhOpenQueryW falhou: 0x%x", result)
	}
	return query, nil
}

func pdhAddCounter(query uintptr, path string) (uintptr, error) {
	pathPointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var counter uintptr
	result, _, _ := procPdhAddCounter.Call(query, uintptr(unsafe.Pointer(pathPointer)), 0, uintptr(unsafe.Pointer(&counter)))
	if result != 0 {
		return 0, fmt.Errorf("PdhAddCounterW falhou: 0x%x", result)
	}
	return counter, nil
}

func pdhCollect(query uintptr) error {
	result, _, _ := procPdhCollectQueryData.Call(query)
	if result != 0 {
		return fmt.Errorf("PdhCollectQueryData falhou: 0x%x", result)
	}
	return nil
}

func pdhCloseQuerySafe(query uintptr) {
	if query != 0 {
		procPdhCloseQuery.Call(query)
	}
}

// pdhFormattedDoubleValues retorna valores double de um contador com instâncias
// curinga. Depende de pelo menos duas coletas para contadores calculados.
func pdhFormattedDoubleValues(counter uintptr) (map[string]float64, error) {
	var size, count uint32
	result, _, _ := procPdhGetFormattedArray.Call(counter, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if result != uintptr(pdhMoreData) || size == 0 {
		if result == uintptr(pdhNoData) {
			return map[string]float64{}, nil
		}
		return nil, fmt.Errorf("PdhGetFormattedCounterArrayW falhou: 0x%x", result)
	}
	buffer := make([]byte, size)
	result, _, _ = procPdhGetFormattedArray.Call(counter, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buffer[0])))
	if result != 0 {
		return nil, fmt.Errorf("PdhGetFormattedCounterArrayW falhou: 0x%x", result)
	}
	values := map[string]float64{}
	itemSize := int(unsafe.Sizeof(pdhFmtCounterValueItem{}))
	for index := 0; index < int(count); index++ {
		offset := index * itemSize
		if offset+itemSize > len(buffer) {
			break
		}
		item := (*pdhFmtCounterValueItem)(unsafe.Pointer(&buffer[offset]))
		name := windows.UTF16PtrToString(item.Name)
		values[name] = item.Double
	}
	return values, nil
}

var gpuPhysPattern = regexp.MustCompile(`phys_(\d+)`)

func physIndexFromInstance(instance string) (int, bool) {
	match := gpuPhysPattern.FindStringSubmatch(instance)
	if len(match) != 2 {
		return 0, false
	}
	value, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, false
	}
	return value, true
}

type windowsGpuAdapter struct {
	name        string
	vendor      string
	memoryTotal uint64
}

func vendorFromHardwareID(hardwareID string) string {
	lower := strings.ToLower(hardwareID)
	switch {
	case strings.Contains(lower, "ven_10de"):
		return "NVIDIA"
	case strings.Contains(lower, "ven_1002"), strings.Contains(lower, "ven_1022"):
		return "AMD"
	case strings.Contains(lower, "ven_8086"):
		return "Intel"
	case strings.Contains(lower, "ven_5143"):
		return "Qualcomm"
	default:
		return ""
	}
}

func vendorDisplayName(provider, hardwareID string) string {
	if vendor := vendorFromHardwareID(hardwareID); vendor != "" {
		return vendor
	}
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "intel corporation", "intel":
		return "Intel"
	case "nvidia":
		return "NVIDIA"
	case "advanced micro devices, inc.", "amd", "ati technologies inc.", "ati":
		return "AMD"
	}
	return strings.TrimSpace(provider)
}

// enumerateDisplayAdapters lê a classe de dispositivos de vídeo do registro.
func enumerateDisplayAdapters() []windowsGpuAdapter {
	const displayClassPath = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	adapters := make([]windowsGpuAdapter, 0, 2)
	classKey, err := registry.OpenKey(registry.LOCAL_MACHINE, displayClassPath, registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return adapters
	}
	defer classKey.Close()
	subKeys, err := classKey.ReadSubKeyNames(-1)
	if err != nil {
		return adapters
	}
	sort.Strings(subKeys)
	for _, subKey := range subKeys {
		if len(subKey) != 4 {
			continue
		}
		if _, err := strconv.Atoi(subKey); err != nil {
			continue
		}
		entryKey, err := registry.OpenKey(classKey, subKey, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		description, _, descErr := entryKey.GetStringValue("DriverDesc")
		matchingID, _, _ := entryKey.GetStringValue("MatchingDeviceId")
		provider, _, _ := entryKey.GetStringValue("ProviderName")
		var memoryTotal uint64
		if memoryValue, _, err := entryKey.GetIntegerValue("HardwareInformation.qwMemorySize"); err == nil {
			memoryTotal = memoryValue
		}
		entryKey.Close()
		if descErr != nil || strings.TrimSpace(description) == "" {
			continue
		}
		adapters = append(adapters, windowsGpuAdapter{
			name:        strings.Join(strings.Fields(description), " "),
			vendor:      vendorDisplayName(provider, matchingID),
			memoryTotal: memoryTotal,
		})
	}
	return adapters
}

func nvidiaSmiPath() string {
	if path, err := exec.LookPath("nvidia-smi.exe"); err == nil {
		return path
	}
	for _, candidate := range []string{
		`C:\Windows\System32\nvidia-smi.exe`,
		`C:\Program Files\NVIDIA Corporation\NVSMI\nvidia-smi.exe`,
	} {
		if fileExists(candidate) {
			return candidate
		}
	}
	return ""
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

type nvidiaSmiSample struct {
	name             string
	utilization      float64
	hasUtilization   bool
	memoryTotalBytes uint64
	memoryUsedBytes  uint64
	hasMemory        bool
}

func parseUintLenient(value string) (uint64, bool) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(value, ",", ""))
	parsed, err := strconv.ParseUint(cleaned, 10, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

func queryNvidiaSmi() []nvidiaSmiSample {
	path := nvidiaSmiPath()
	if path == "" {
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
			sample.utilization = clampPercent(utilization)
			sample.hasUtilization = true
		}
		if total, ok := parseUintLenient(strings.TrimSpace(fields[2])); ok {
			sample.memoryTotalBytes = total * 1024 * 1024
		}
		if used, ok := parseUintLenient(strings.TrimSpace(fields[3])); ok {
			sample.memoryUsedBytes = used * 1024 * 1024
		}
		sample.hasMemory = sample.memoryTotalBytes > 0
		samples = append(samples, sample)
	}
	return samples
}

type windowsGpuCollector struct {
	mu               sync.Mutex
	query            uintptr
	engineCounter    uintptr
	dedicatedCounter uintptr
	ready            bool
	failed           bool
	primed           bool
	staticAdapters   []windowsGpuAdapter
	staticAdaptersAt int64
	npus             []windowsGpuAdapter
	npusScanned      bool
}

func newWindowsGpuCollector() *windowsGpuCollector {
	return &windowsGpuCollector{}
}

func (c *windowsGpuCollector) ensureQuery() bool {
	if c.ready {
		return true
	}
	if c.failed {
		return false
	}
	query, err := pdhOpenQuery()
	if err != nil {
		c.failed = true
		return false
	}
	engineCounter, engineErr := pdhAddCounter(query, `\GPU Engine(*)\Utilization Percentage`)
	if engineErr != nil {
		pdhCloseQuerySafe(query)
		c.failed = true
		return false
	}
	dedicatedCounter, _ := pdhAddCounter(query, `\GPU Adapter Memory(*)\Dedicated Usage`)
	c.query = query
	c.engineCounter = engineCounter
	c.dedicatedCounter = dedicatedCounter
	c.ready = true
	return true
}

func (c *windowsGpuCollector) adapters() []windowsGpuAdapter {
	now := time.Now().Unix()
	if len(c.staticAdapters) == 0 || now-c.staticAdaptersAt > 3600 {
		if adapters := enumerateDisplayAdapters(); len(adapters) > 0 {
			c.staticAdapters = adapters
			c.staticAdaptersAt = now
		}
	}
	return c.staticAdapters
}

var npuNamePattern = regexp.MustCompile(`(?i)(^|[^a-z])npu([^a-z]|$)|ai boost|neural process|(^|[^a-z])vpu([^a-z]|$)`)

func npuLikeName(name string) bool {
	return npuNamePattern.MatchString(name)
}

// enumerateNpuDevices procura aceleradores de IA na classe ComputeAccelerator
// e na classe de dispositivos de sistema. É uma detecção de melhor esforço sem
// métricas de utilização, já que o Windows não expõe contadores uniformes.
func enumerateNpuDevices() []windowsGpuAdapter {
	devices := make([]windowsGpuAdapter, 0, 1)
	for _, classGuid := range []string{
		`{f01a9d53-3ff6-48d2-9f97-c8a7004be10c}`,
		`{4d36e97d-e325-11ce-bfc1-08002be10318}`,
	} {
		devices = append(devices, enumerateNpuDevicesInClass(`SYSTEM\CurrentControlSet\Control\Class\`+classGuid)...)
	}
	return devices
}

func enumerateNpuDevicesInClass(systemClassPath string) []windowsGpuAdapter {
	devices := make([]windowsGpuAdapter, 0, 1)
	classKey, err := registry.OpenKey(registry.LOCAL_MACHINE, systemClassPath, registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return devices
	}
	defer classKey.Close()
	subKeys, err := classKey.ReadSubKeyNames(-1)
	if err != nil {
		return devices
	}
	for _, subKey := range subKeys {
		if len(subKey) != 4 {
			continue
		}
		entryKey, err := registry.OpenKey(classKey, subKey, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		description, _, descErr := entryKey.GetStringValue("DriverDesc")
		provider, _, _ := entryKey.GetStringValue("ProviderName")
		matchingID, _, _ := entryKey.GetStringValue("MatchingDeviceId")
		entryKey.Close()
		if descErr != nil || !npuLikeName(description) {
			continue
		}
		devices = append(devices, windowsGpuAdapter{
			name:   strings.Join(strings.Fields(description), " "),
			vendor: vendorDisplayName(provider, matchingID),
		})
	}
	return devices
}

// sample coleta o retrato de GPUs. A utilização vem dos contadores PDH do WDDM
// agrupados por índice de adaptador físico e é uma aproximação da soma dos
// motores; a correspondência com os nomes do registro é posicional de melhor
// esforço. Quando o nvidia-smi está presente, seus dados precisos por GPU têm
// precedência para os adaptadores NVIDIA.
func (c *windowsGpuCollector) sample() []*agentv1.GpuMetrics {
	c.mu.Lock()
	defer c.mu.Unlock()

	adapters := c.adapters()
	if !c.npusScanned {
		c.npus = enumerateNpuDevices()
		c.npusScanned = true
	}
	nvidia := queryNvidiaSmi()

	utilizationByPhys := map[int]float64{}
	memoryUsedByPhys := map[int]uint64{}
	memoryPresentByPhys := map[int]bool{}
	pdhUtilizationAvailable := false
	if c.ensureQuery() {
		if err := pdhCollect(c.query); err == nil {
			if c.primed {
				if values, err := pdhFormattedDoubleValues(c.engineCounter); err == nil && len(values) > 0 {
					pdhUtilizationAvailable = true
					for instance, value := range values {
						phys, ok := physIndexFromInstance(instance)
						if !ok {
							continue
						}
						utilizationByPhys[phys] += value
					}
				}
				if c.dedicatedCounter != 0 {
					if values, err := pdhFormattedDoubleValues(c.dedicatedCounter); err == nil {
						for instance, value := range values {
							phys, ok := physIndexFromInstance(instance)
							if !ok {
								continue
							}
							memoryPresentByPhys[phys] = true
							if value <= 0 {
								continue
							}
							current := uint64(value)
							if current > memoryUsedByPhys[phys] {
								memoryUsedByPhys[phys] = current
							}
						}
					}
				}
			}
			c.primed = true
		}
	}

	result := make([]*agentv1.GpuMetrics, 0, len(adapters)+len(c.npus))
	physIndexes := make([]int, 0, len(utilizationByPhys))
	for phys := range utilizationByPhys {
		physIndexes = append(physIndexes, phys)
	}
	sort.Ints(physIndexes)
	physToAdapter := map[int]int{}
	for position, phys := range physIndexes {
		if position < len(adapters) {
			physToAdapter[phys] = position
		}
	}

	nvidiaIndex := 0
	for index, adapter := range adapters {
		entry := &agentv1.GpuMetrics{
			Name:       adapter.name,
			Vendor:     adapter.vendor,
			DeviceType: "gpu",
		}
		isNvidia := strings.EqualFold(adapter.vendor, "NVIDIA")
		if isNvidia && nvidiaIndex < len(nvidia) {
			gpuSample := nvidia[nvidiaIndex]
			nvidiaIndex++
			if gpuSample.name != "" {
				entry.Name = gpuSample.name
			}
			if gpuSample.hasUtilization {
				entry.UtilizationPercent = gpuSample.utilization
				entry.UtilizationSupported = true
			}
			if gpuSample.hasMemory {
				entry.MemoryTotalBytes = gpuSample.memoryTotalBytes
				entry.MemoryUsedBytes = gpuSample.memoryUsedBytes
				entry.MemorySupported = true
			}
		} else {
			phys := -1
			for candidate, adapterIndex := range physToAdapter {
				if adapterIndex == index {
					phys = candidate
					break
				}
			}
			if phys >= 0 && pdhUtilizationAvailable {
				entry.UtilizationPercent = clampPercent(utilizationByPhys[phys])
				entry.UtilizationSupported = true
			}
			if phys >= 0 && memoryPresentByPhys[phys] {
				entry.MemoryUsedBytes = memoryUsedByPhys[phys]
				entry.MemorySupported = true
				if adapter.memoryTotal > 0 {
					entry.MemoryTotalBytes = adapter.memoryTotal
				}
			}
		}
		result = append(result, entry)
	}
	for _, npu := range c.npus {
		result = append(result, &agentv1.GpuMetrics{
			Name:       npu.name,
			Vendor:     npu.vendor,
			DeviceType: "npu",
		})
	}
	return result
}
