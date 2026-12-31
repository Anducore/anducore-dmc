//go:build linux

package inventory

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type linuxProcessTimes struct {
	utime uint64
	stime uint64
}

// linuxProcessCollector mantém os tempos de CPU por PID entre amostras para
// calcular o uso percentual no intervalo de coleta.
type linuxProcessCollector struct {
	mu        sync.Mutex
	last      map[uint32]linuxProcessTimes
	lastAt    time.Time
	clkTck    float64
	pageBytes uint64
}

func newLinuxProcessCollector() *linuxProcessCollector {
	return &linuxProcessCollector{last: map[uint32]linuxProcessTimes{}, clkTck: 100, pageBytes: 4096}
}

// parseLinuxProcStat extrai nome, utime e stime de /proc/<pid>/stat. O nome
// entre parênteses pode conter espaços, então os campos após o último ")" são
// usados: state é o primeiro, utime o campo 14 e stime o 15 da linha original.
func parseLinuxProcStat(data string) (name string, utime, stime uint64, ok bool) {
	open := strings.Index(data, "(")
	close := strings.LastIndex(data, ")")
	if open < 0 || close <= open {
		return "", 0, 0, false
	}
	name = data[open+1 : close]
	fields := strings.Fields(data[close+1:])
	// fields[0] = state (campo 3); utime é campo 14 → índice 11; stime índice 12.
	if len(fields) < 13 {
		return "", 0, 0, false
	}
	utime, errU := strconv.ParseUint(fields[11], 10, 64)
	stime, errS := strconv.ParseUint(fields[12], 10, 64)
	if errU != nil || errS != nil {
		return "", 0, 0, false
	}
	return name, utime, stime, true
}

// parseLinuxProcStatus extrai VmRSS em bytes e o UID real de /proc/<pid>/status.
func parseLinuxProcStatus(data string) (rssBytes uint64) {
	for _, line := range strings.Split(data, "\n") {
		key, value, found := strings.Cut(line, ":")
		if !found || strings.TrimSpace(key) != "VmRSS" {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) >= 1 {
			if kb, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
				rssBytes = kb * 1024
			}
		}
		return rssBytes
	}
	return 0
}

const maxLinuxTopProcesses = 20

// sample coleta o retrato dos processos com maior consumo lendo /proc. O uso
// de CPU soma todos os núcleos no intervalo desde a amostra anterior e pode
// passar de 100%; a primeira amostra reporta zero por depender de duas leituras.
func (c *linuxProcessCollector) sample() []*agentv1.ProcessMetrics {
	c.mu.Lock()
	defer c.mu.Unlock()

	entriesDir, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	now := time.Now()
	elapsed := now.Sub(c.lastAt).Seconds()
	current := map[uint32]linuxProcessTimes{}
	result := make([]*agentv1.ProcessMetrics, 0, 64)

	for _, entry := range entriesDir {
		pid64, err := strconv.ParseUint(entry.Name(), 10, 32)
		if err != nil {
			continue
		}
		pid := uint32(pid64)
		statData, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if err != nil {
			continue
		}
		name, utime, stime, ok := parseLinuxProcStat(string(statData))
		if !ok || name == "" {
			continue
		}
		current[pid] = linuxProcessTimes{utime: utime, stime: stime}
		var cpuPercent float64
		if previous, exists := c.last[pid]; exists && elapsed > 0 {
			deltaTicks := float64((utime - previous.utime) + (stime - previous.stime))
			cpuPercent = deltaTicks / c.clkTck / elapsed * 100
			if cpuPercent < 0 {
				cpuPercent = 0
			}
		}
		var memoryBytes uint64
		if statusData, err := os.ReadFile("/proc/" + entry.Name() + "/status"); err == nil {
			memoryBytes = parseLinuxProcStatus(string(statusData))
		}
		result = append(result, &agentv1.ProcessMetrics{
			Pid:         pid,
			Name:        name,
			CpuPercent:  cpuPercent,
			MemoryBytes: memoryBytes,
		})
	}

	c.last = current
	c.lastAt = now
	return selectTopProcessesLinux(result)
}

func selectTopProcessesLinux(entries []*agentv1.ProcessMetrics) []*agentv1.ProcessMetrics {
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
		if len(selected) >= maxLinuxTopProcesses/2 {
			break
		}
		selected[process.Pid] = process
	}
	for _, process := range byMemory {
		if len(selected) >= maxLinuxTopProcesses {
			break
		}
		if _, exists := selected[process.Pid]; !exists {
			selected[process.Pid] = process
		}
	}
	result := make([]*agentv1.ProcessMetrics, 0, len(selected))
	for _, process := range selected {
		result = append(result, process)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CpuPercent > result[j].CpuPercent })
	return result
}

func parseProcStatLine(data string) (name string, utime, stime, rssPages uint64, ok bool) {
	open := strings.Index(data, "(")
	close := strings.LastIndex(data, ")")
	if open < 0 || close <= open {
		return "", 0, 0, 0, false
	}
	name = data[open+1 : close]
	fields := strings.Fields(data[close+1:])
	// fields[0] é state (campo 3); rss é campo 24 → índice 21.
	if len(fields) < 22 {
		return "", 0, 0, 0, false
	}
	var errU, errS, errR error
	utime, errU = strconv.ParseUint(fields[11], 10, 64)
	stime, errS = strconv.ParseUint(fields[12], 10, 64)
	rssPages, errR = strconv.ParseUint(fields[21], 10, 64)
	if errU != nil || errS != nil || errR != nil {
		return "", 0, 0, 0, false
	}
	return name, utime, stime, rssPages, true
}
