//go:build windows

package inventory

import (
	"sort"
	"sync"
	"time"
	"unsafe"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
)

var (
	procGetProcessTimes         = kernel32DLL.NewProc("GetProcessTimes")
	procK32GetProcessMemoryInfo = kernel32DLL.NewProc("K32GetProcessMemoryInfo")
)

type processMemoryCounters struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

type processTimesSample struct {
	kernel uint64
	user   uint64
}

// windowsProcessCollector mantém os tempos de CPU por PID entre amostras para
// calcular o uso percentual no intervalo de coleta.
type windowsProcessCollector struct {
	mu     sync.Mutex
	last   map[uint32]processTimesSample
	lastAt time.Time
}

func newWindowsProcessCollector() *windowsProcessCollector {
	return &windowsProcessCollector{last: map[uint32]processTimesSample{}}
}

func processTimes(handle windows.Handle) (processTimesSample, bool) {
	var creation, exit, kernel, user windowsFileTime
	result, _, _ := procGetProcessTimes.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&creation)),
		uintptr(unsafe.Pointer(&exit)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if result == 0 {
		return processTimesSample{}, false
	}
	return processTimesSample{kernel: kernel.uint64(), user: user.uint64()}, true
}

func processWorkingSet(handle windows.Handle) uint64 {
	counters := processMemoryCounters{Cb: uint32(unsafe.Sizeof(processMemoryCounters{}))}
	result, _, _ := procK32GetProcessMemoryInfo.Call(uintptr(handle), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Cb))
	if result == 0 {
		return 0
	}
	return uint64(counters.WorkingSetSize)
}

const maxTopProcesses = 20

// sample coleta o retrato dos processos com maior consumo. O uso de CPU é a
// soma de todos os núcleos no intervalo desde a amostra anterior e pode passar
// de 100% em sistemas multinúcleo; a primeira amostra reporta zero por depender
// de duas leituras.
func (c *windowsProcessCollector) sample() []*agentv1.ProcessMetrics {
	c.mu.Lock()
	defer c.mu.Unlock()

	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)

	now := time.Now()
	elapsed := now.Sub(c.lastAt).Seconds()
	type processEntry struct {
		metrics *agentv1.ProcessMetrics
		cpu     float64
	}
	entries := make([]*agentv1.ProcessMetrics, 0, 64)
	current := map[uint32]processTimesSample{}

	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	if err := windows.Process32First(snapshot, &entry); err != nil {
		return nil
	}
	for {
		pid := entry.ProcessID
		name := windows.UTF16ToString(entry.ExeFile[:])
		if pid != 0 && name != "" {
			var cpuPercent float64
			var memoryBytes uint64
			handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
			if err == nil {
				if times, ok := processTimes(handle); ok {
					current[pid] = times
					if previous, exists := c.last[pid]; exists && elapsed > 0 {
						deltaKernel := times.kernel - previous.kernel
						deltaUser := times.user - previous.user
						// Tempos em unidades de 100 ns somados de todos os núcleos.
						cpuPercent = float64(deltaKernel+deltaUser) / (elapsed * 1e7) * 100
						if cpuPercent < 0 {
							cpuPercent = 0
						}
					}
				}
				memoryBytes = processWorkingSet(handle)
				windows.CloseHandle(handle)
			}
			entries = append(entries, &agentv1.ProcessMetrics{
				Pid:         pid,
				Name:        name,
				CpuPercent:  cpuPercent,
				MemoryBytes: memoryBytes,
			})
		}
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			break
		}
	}

	c.last = current
	c.lastAt = now

	return selectTopProcesses(entries)
}

// selectTopProcesses escolhe os maiores consumidores de CPU e memória sem
// duplicar entradas, limitado a maxTopProcesses.
func selectTopProcesses(entries []*agentv1.ProcessMetrics) []*agentv1.ProcessMetrics {
	byCPU := make([]*agentv1.ProcessMetrics, len(entries))
	copy(byCPU, entries)
	sort.Slice(byCPU, func(i, j int) bool { return byCPU[i].CpuPercent > byCPU[j].CpuPercent })
	byMemory := make([]*agentv1.ProcessMetrics, len(entries))
	copy(byMemory, entries)
	sort.Slice(byMemory, func(i, j int) bool { return byMemory[i].MemoryBytes > byMemory[j].MemoryBytes })

	selected := map[uint32]*agentv1.ProcessMetrics{}
	for _, process := range byCPU {
		if process.CpuPercent <= 0 && len(selected) > 0 {
			break
		}
		if len(selected) >= maxTopProcesses/2 {
			break
		}
		selected[process.Pid] = process
	}
	for _, process := range byMemory {
		if len(selected) >= maxTopProcesses {
			break
		}
		if _, exists := selected[process.Pid]; !exists {
			selected[process.Pid] = process
		}
		if len(selected) >= maxTopProcesses {
			break
		}
	}
	result := make([]*agentv1.ProcessMetrics, 0, len(selected))
	for _, process := range selected {
		result = append(result, process)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CpuPercent > result[j].CpuPercent })
	return result
}
