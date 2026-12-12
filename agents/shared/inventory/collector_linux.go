//go:build linux

package inventory

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/unix"
)

type linuxCPUTimes struct {
	idle  uint64
	total uint64
}

type linuxNetworkCounters struct {
	at time.Time
	rx uint64
	tx uint64
}

type linuxCollector struct {
	mu          sync.Mutex
	lastCPU     linuxCPUTimes
	hasCPU      bool
	lastNetwork linuxNetworkCounters
	hasNetwork  bool
}

func NewCollector() Collector {
	collector := &linuxCollector{}
	if sample, err := readLinuxCPUTimes(); err == nil {
		collector.lastCPU = sample
		collector.hasCPU = true
	}
	if sample, err := readLinuxNetworkCounters(time.Now()); err == nil {
		collector.lastNetwork = sample
		collector.hasNetwork = true
	}
	return collector
}

func clampLinuxPercent(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

func linuxPercent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return clampLinuxPercent(float64(used) * 100 / float64(total))
}

func parseLinuxMemInfo(data string) (total, available uint64, err error) {
	availablePresent := false
	scanner := bufio.NewScanner(strings.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		value, parseErr := strconv.ParseUint(fields[1], 10, 64)
		if parseErr != nil {
			continue
		}
		value *= 1024
		switch strings.TrimSuffix(fields[0], ":") {
		case "MemTotal":
			total = value
		case "MemAvailable":
			available = value
			availablePresent = true
		}
	}
	if total == 0 {
		return 0, 0, fmt.Errorf("MemTotal não encontrado")
	}
	if !availablePresent {
		available = total
	}
	return total, available, nil
}

func readLinuxMemInfo() (uint64, uint64, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0, err
	}
	return parseLinuxMemInfo(string(data))
}

func parseLinuxCPUTimes(data string) (linuxCPUTimes, error) {
	scanner := bufio.NewScanner(strings.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 8 || fields[0] != "cpu" {
			continue
		}
		values := make([]uint64, 0, len(fields)-1)
		for _, field := range fields[1:] {
			value, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				return linuxCPUTimes{}, err
			}
			values = append(values, value)
		}
		var total uint64
		for _, value := range values {
			total += value
		}
		idle := values[3]
		if len(values) > 4 {
			idle += values[4]
		}
		return linuxCPUTimes{idle: idle, total: total}, nil
	}
	return linuxCPUTimes{}, fmt.Errorf("linha agregada de CPU não encontrada")
}

func readLinuxCPUTimes() (linuxCPUTimes, error) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return linuxCPUTimes{}, err
	}
	return parseLinuxCPUTimes(string(data))
}

func linuxCPUUsage(previous, current linuxCPUTimes) float64 {
	totalDelta := current.total - previous.total
	idleDelta := current.idle - previous.idle
	if totalDelta == 0 || idleDelta > totalDelta {
		return 0
	}
	return clampLinuxPercent(float64(totalDelta-idleDelta) * 100 / float64(totalDelta))
}

func parseLinuxNetworkCounters(data string, at time.Time) linuxNetworkCounters {
	sample := linuxNetworkCounters{at: at}
	scanner := bufio.NewScanner(strings.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		name, valuesText, found := strings.Cut(line, ":")
		if !found || strings.TrimSpace(name) == "lo" {
			continue
		}
		fields := strings.Fields(valuesText)
		if len(fields) < 16 {
			continue
		}
		rx, rxErr := strconv.ParseUint(fields[0], 10, 64)
		tx, txErr := strconv.ParseUint(fields[8], 10, 64)
		if rxErr == nil {
			sample.rx += rx
		}
		if txErr == nil {
			sample.tx += tx
		}
	}
	return sample
}

func readLinuxNetworkCounters(at time.Time) (linuxNetworkCounters, error) {
	data, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return linuxNetworkCounters{}, err
	}
	return parseLinuxNetworkCounters(string(data), at), nil
}

func linuxNetworkRates(previous, current linuxNetworkCounters) (uint64, uint64) {
	elapsed := current.at.Sub(previous.at).Seconds()
	if elapsed <= 0 {
		return 0, 0
	}
	var rxRate, txRate float64
	if current.rx >= previous.rx {
		rxRate = float64(current.rx-previous.rx) / elapsed
	}
	if current.tx >= previous.tx {
		txRate = float64(current.tx-previous.tx) / elapsed
	}
	return uint64(rxRate), uint64(txRate)
}

type linuxDiskInfo struct {
	name       string
	mountPoint string
	fileSystem string
	totalBytes uint64
	freeBytes  uint64
}

func unescapeMountField(value string) string {
	value = strings.ReplaceAll(value, `\040`, " ")
	value = strings.ReplaceAll(value, `\011`, "\t")
	value = strings.ReplaceAll(value, `\012`, "\n")
	value = strings.ReplaceAll(value, `\134`, `\`)
	return value
}

func supportedLinuxDisk(source, mountPoint, fileSystem string) bool {
	if strings.HasPrefix(source, "/dev/loop") || strings.HasPrefix(mountPoint, "/snap") {
		return false
	}
	if fileSystem == "zfs" {
		return true
	}
	if !strings.HasPrefix(source, "/dev/") {
		return false
	}
	switch fileSystem {
	case "ext2", "ext3", "ext4", "xfs", "btrfs", "f2fs", "jfs", "reiserfs", "exfat", "vfat", "ntfs", "ntfs3", "overlay":
		return true
	default:
		return false
	}
}

func parseLinuxMounts(data string) [][3]string {
	mounts := make([][3]string, 0)
	scanner := bufio.NewScanner(strings.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		source := unescapeMountField(fields[0])
		mountPoint := unescapeMountField(fields[1])
		fileSystem := fields[2]
		if supportedLinuxDisk(source, mountPoint, fileSystem) {
			mounts = append(mounts, [3]string{source, mountPoint, fileSystem})
		}
	}
	return mounts
}

func readLinuxDisks() ([]linuxDiskInfo, error) {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return nil, err
	}
	mounts := parseLinuxMounts(string(data))
	disks := make([]linuxDiskInfo, 0, len(mounts))
	seen := map[string]bool{}
	for _, mount := range mounts {
		source, mountPoint, fileSystem := mount[0], mount[1], mount[2]
		key := source + "\x00" + mountPoint
		if seen[key] {
			continue
		}
		seen[key] = true
		var stat unix.Statfs_t
		if err := unix.Statfs(mountPoint, &stat); err != nil {
			continue
		}
		blockSize := uint64(stat.Bsize)
		if blockSize == 0 {
			continue
		}
		disks = append(disks, linuxDiskInfo{
			name: source, mountPoint: mountPoint, fileSystem: fileSystem,
			totalBytes: uint64(stat.Blocks) * blockSize, freeBytes: uint64(stat.Bavail) * blockSize,
		})
	}
	return disks, nil
}

func readLinuxUptimeSeconds() uint64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	seconds, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || seconds < 0 {
		return 0
	}
	return uint64(seconds)
}

func linuxCPUModel() string {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		key, value, found := strings.Cut(scanner.Text(), ":")
		if !found {
			continue
		}
		normalized := strings.ToLower(strings.TrimSpace(key))
		if normalized == "model name" || normalized == "model" || normalized == "hardware" {
			return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
		}
	}
	return ""
}

func linuxNetworkInterfaces() []*agentv1.NetworkInterfaceInventory {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	result := make([]*agentv1.NetworkInterfaceInventory, 0, len(interfaces))
	for _, item := range interfaces {
		addresses := make([]string, 0)
		if interfaceAddresses, err := item.Addrs(); err == nil {
			addresses = make([]string, 0, len(interfaceAddresses))
			for _, address := range interfaceAddresses {
				addresses = append(addresses, address.String())
			}
		}
		result = append(result, &agentv1.NetworkInterfaceInventory{
			Name: item.Name, MacAddress: item.HardwareAddr.String(), Mtu: uint32(item.MTU), IsUp: item.Flags&net.FlagUp != 0, Addresses: addresses,
		})
	}
	return result
}

func (c *linuxCollector) CollectInventory(context.Context) (*agentv1.InventoryReport, error) {
	memoryTotal, _, err := readLinuxMemInfo()
	if err != nil {
		return nil, fmt.Errorf("consultar memória: %w", err)
	}
	disks, err := readLinuxDisks()
	if err != nil {
		return nil, fmt.Errorf("consultar discos: %w", err)
	}
	inventoryDisks := make([]*agentv1.DiskInventory, 0, len(disks))
	for _, disk := range disks {
		inventoryDisks = append(inventoryDisks, &agentv1.DiskInventory{
			Name: disk.name, MountPoint: disk.mountPoint, FileSystem: disk.fileSystem, TotalBytes: disk.totalBytes, FreeBytes: disk.freeBytes,
		})
	}
	return &agentv1.InventoryReport{
		TimestampMs: time.Now().UnixMilli(), Architecture: runtime.GOARCH, CpuModel: linuxCPUModel(), CpuLogicalCores: uint32(runtime.NumCPU()),
		MemoryTotalBytes: memoryTotal, UptimeSeconds: readLinuxUptimeSeconds(), Disks: inventoryDisks, NetworkInterfaces: linuxNetworkInterfaces(),
	}, nil
}

func (c *linuxCollector) CollectMetrics(context.Context) (*agentv1.MetricsReport, error) {
	memoryTotal, memoryAvailable, err := readLinuxMemInfo()
	if err != nil {
		return nil, fmt.Errorf("consultar memória: %w", err)
	}
	disks, err := readLinuxDisks()
	if err != nil {
		return nil, fmt.Errorf("consultar discos: %w", err)
	}
	now := time.Now()
	var cpuUsage float64
	var rxRate, txRate uint64
	c.mu.Lock()
	if currentCPU, err := readLinuxCPUTimes(); err == nil {
		if c.hasCPU {
			cpuUsage = linuxCPUUsage(c.lastCPU, currentCPU)
		}
		c.lastCPU = currentCPU
		c.hasCPU = true
	}
	if currentNetwork, err := readLinuxNetworkCounters(now); err == nil {
		if c.hasNetwork {
			rxRate, txRate = linuxNetworkRates(c.lastNetwork, currentNetwork)
		}
		c.lastNetwork = currentNetwork
		c.hasNetwork = true
	}
	c.mu.Unlock()

	memoryUsed := uint64(0)
	if memoryTotal >= memoryAvailable {
		memoryUsed = memoryTotal - memoryAvailable
	}
	metricDisks := make([]*agentv1.DiskUsageMetrics, 0, len(disks))
	for _, disk := range disks {
		used := uint64(0)
		if disk.totalBytes >= disk.freeBytes {
			used = disk.totalBytes - disk.freeBytes
		}
		metricDisks = append(metricDisks, &agentv1.DiskUsageMetrics{
			MountPoint: disk.mountPoint, TotalBytes: disk.totalBytes, FreeBytes: disk.freeBytes, UsedPercent: linuxPercent(used, disk.totalBytes),
		})
	}
	return &agentv1.MetricsReport{
		TimestampMs: now.UnixMilli(), CpuUsagePercent: cpuUsage, MemoryTotalBytes: memoryTotal, MemoryUsedBytes: memoryUsed,
		MemoryUsedPercent: linuxPercent(memoryUsed, memoryTotal), Disks: metricDisks,
		NetworkRxBytesPerSec: rxRate, NetworkTxBytesPerSec: txRate,
	}, nil
}
