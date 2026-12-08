//go:build windows

package inventory

import (
	"context"
	"fmt"
	"net"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	kernel32DLL              = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalMemoryStatusEx = kernel32DLL.NewProc("GlobalMemoryStatusEx")
	procGetSystemTimes       = kernel32DLL.NewProc("GetSystemTimes")
	procGetTickCount64       = kernel32DLL.NewProc("GetTickCount64")
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

type windowsFileTime struct {
	LowDateTime  uint32
	HighDateTime uint32
}

func (value windowsFileTime) uint64() uint64 {
	return uint64(value.HighDateTime)<<32 | uint64(value.LowDateTime)
}

type cpuTimesSample struct {
	idle   uint64
	kernel uint64
	user   uint64
}

type networkCountersSample struct {
	at time.Time
	rx uint64
	tx uint64
}

type windowsCollector struct {
	mu          sync.Mutex
	lastCPU     cpuTimesSample
	hasCPU      bool
	lastNetwork networkCountersSample
	hasNetwork  bool
}

func NewCollector() Collector {
	collector := &windowsCollector{}
	if sample, err := readCPUTimes(); err == nil {
		collector.lastCPU = sample
		collector.hasCPU = true
	}
	if sample, err := readNetworkCounters(time.Now()); err == nil {
		collector.lastNetwork = sample
		collector.hasNetwork = true
	}
	return collector
}

func getTickCount64() uint64 {
	result, _, _ := procGetTickCount64.Call()
	return uint64(result)
}

func readMemoryStatus() (memoryStatusEx, error) {
	var status memoryStatusEx
	status.Length = uint32(unsafe.Sizeof(status))
	result, _, callErr := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return status, callErr
		}
		return status, syscall.EINVAL
	}
	return status, nil
}

func readCPUTimes() (cpuTimesSample, error) {
	var idle, kernel, user windowsFileTime
	result, _, callErr := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return cpuTimesSample{}, callErr
		}
		return cpuTimesSample{}, syscall.EINVAL
	}
	return cpuTimesSample{idle: idle.uint64(), kernel: kernel.uint64(), user: user.uint64()}, nil
}

func calculateCPUUsage(previous, current cpuTimesSample) float64 {
	kernelDelta := current.kernel - previous.kernel
	userDelta := current.user - previous.user
	idleDelta := current.idle - previous.idle
	totalDelta := kernelDelta + userDelta
	if totalDelta == 0 || idleDelta > totalDelta {
		return 0
	}
	return clampPercent(float64(totalDelta-idleDelta) * 100 / float64(totalDelta))
}

func readNetworkCounters(at time.Time) (networkCountersSample, error) {
	var table *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormal, &table); err != nil {
		return networkCountersSample{}, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	sample := networkCountersSample{at: at}
	if table.NumEntries == 0 {
		return sample, nil
	}
	rows := unsafe.Slice(&table.Table[0], int(table.NumEntries))
	for _, row := range rows {
		if row.Type == 24 {
			continue
		}
		sample.rx += row.InOctets
		sample.tx += row.OutOctets
	}
	return sample, nil
}

func networkRates(previous, current networkCountersSample) (uint64, uint64) {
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

func clampPercent(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return clampPercent(float64(used) * 100 / float64(total))
}

type diskInfo struct {
	name       string
	mountPoint string
	fileSystem string
	totalBytes uint64
	freeBytes  uint64
}

func logicalDriveRoots() ([]string, error) {
	buffer := make([]uint16, 256)
	count, err := windows.GetLogicalDriveStrings(uint32(len(buffer)), &buffer[0])
	if err != nil {
		return nil, err
	}
	roots := make([]string, 0, 8)
	for start := 0; start < int(count); {
		end := start
		for end < int(count) && buffer[end] != 0 {
			end++
		}
		if end == start {
			break
		}
		roots = append(roots, windows.UTF16ToString(buffer[start:end]))
		start = end + 1
	}
	return roots, nil
}

func collectFixedDisks() ([]diskInfo, error) {
	roots, err := logicalDriveRoots()
	if err != nil {
		return nil, err
	}
	disks := make([]diskInfo, 0, len(roots))
	for _, root := range roots {
		rootPointer, err := windows.UTF16PtrFromString(root)
		if err != nil || windows.GetDriveType(rootPointer) != windows.DRIVE_FIXED {
			continue
		}
		volumeNameBuffer := make([]uint16, 261)
		fileSystemBuffer := make([]uint16, 261)
		var serialNumber, maximumComponentLength, fileSystemFlags uint32
		volumeName := ""
		fileSystem := ""
		if err := windows.GetVolumeInformation(rootPointer, &volumeNameBuffer[0], uint32(len(volumeNameBuffer)), &serialNumber, &maximumComponentLength, &fileSystemFlags, &fileSystemBuffer[0], uint32(len(fileSystemBuffer))); err == nil {
			volumeName = windows.UTF16ToString(volumeNameBuffer)
			fileSystem = windows.UTF16ToString(fileSystemBuffer)
		}
		var freeBytesAvailable, totalBytes, totalFreeBytes uint64
		if err := windows.GetDiskFreeSpaceEx(rootPointer, &freeBytesAvailable, &totalBytes, &totalFreeBytes); err != nil {
			continue
		}
		if volumeName == "" {
			volumeName = strings.TrimSuffix(root, `\`)
		}
		disks = append(disks, diskInfo{
			name: volumeName, mountPoint: root, fileSystem: fileSystem, totalBytes: totalBytes, freeBytes: freeBytesAvailable,
		})
	}
	return disks, nil
}

func windowsCPUModel() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, err := key.GetStringValue("ProcessorNameString")
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(value), " ")
}

func inventoryNetworkInterfaces() []*agentv1.NetworkInterfaceInventory {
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

func (c *windowsCollector) CollectInventory(context.Context) (*agentv1.InventoryReport, error) {
	memory, err := readMemoryStatus()
	if err != nil {
		return nil, fmt.Errorf("consultar memória: %w", err)
	}
	disks, err := collectFixedDisks()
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
		TimestampMs: time.Now().UnixMilli(), Architecture: runtime.GOARCH, CpuModel: windowsCPUModel(), CpuLogicalCores: uint32(runtime.NumCPU()),
		MemoryTotalBytes: memory.TotalPhys, UptimeSeconds: getTickCount64() / 1000,
		Disks: inventoryDisks, NetworkInterfaces: inventoryNetworkInterfaces(),
	}, nil
}

func (c *windowsCollector) CollectMetrics(context.Context) (*agentv1.MetricsReport, error) {
	memory, err := readMemoryStatus()
	if err != nil {
		return nil, fmt.Errorf("consultar memória: %w", err)
	}
	disks, err := collectFixedDisks()
	if err != nil {
		return nil, fmt.Errorf("consultar discos: %w", err)
	}
	now := time.Now()
	var cpuUsage float64
	var rxRate, txRate uint64
	c.mu.Lock()
	if currentCPU, err := readCPUTimes(); err == nil {
		if c.hasCPU {
			cpuUsage = calculateCPUUsage(c.lastCPU, currentCPU)
		}
		c.lastCPU = currentCPU
		c.hasCPU = true
	}
	if currentNetwork, err := readNetworkCounters(now); err == nil {
		if c.hasNetwork {
			rxRate, txRate = networkRates(c.lastNetwork, currentNetwork)
		}
		c.lastNetwork = currentNetwork
		c.hasNetwork = true
	}
	c.mu.Unlock()

	memoryUsed := uint64(0)
	if memory.TotalPhys >= memory.AvailPhys {
		memoryUsed = memory.TotalPhys - memory.AvailPhys
	}
	metricDisks := make([]*agentv1.DiskUsageMetrics, 0, len(disks))
	for _, disk := range disks {
		used := uint64(0)
		if disk.totalBytes >= disk.freeBytes {
			used = disk.totalBytes - disk.freeBytes
		}
		metricDisks = append(metricDisks, &agentv1.DiskUsageMetrics{
			MountPoint: disk.mountPoint, TotalBytes: disk.totalBytes, FreeBytes: disk.freeBytes, UsedPercent: percent(used, disk.totalBytes),
		})
	}
	return &agentv1.MetricsReport{
		TimestampMs: now.UnixMilli(), CpuUsagePercent: cpuUsage, MemoryTotalBytes: memory.TotalPhys, MemoryUsedBytes: memoryUsed,
		MemoryUsedPercent: percent(memoryUsed, memory.TotalPhys), Disks: metricDisks,
		NetworkRxBytesPerSec: rxRate, NetworkTxBytesPerSec: txRate,
	}, nil
}
