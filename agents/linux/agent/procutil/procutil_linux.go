//go:build linux

package procutil

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

func processParentIDs() map[int]int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	parents := make(map[int]int, len(entries))
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		data, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if err != nil {
			continue
		}
		endCommand := strings.LastIndexByte(string(data), ')')
		if endCommand < 0 || endCommand+2 >= len(data) {
			continue
		}
		fields := strings.Fields(string(data[endCommand+2:]))
		if len(fields) < 2 {
			continue
		}
		ppid, err := strconv.Atoi(fields[1])
		if err == nil {
			parents[pid] = ppid
		}
	}
	return parents
}

func descendantPIDs(rootPID int, parents map[int]int) []int {
	children := map[int][]int{}
	for pid, ppid := range parents {
		children[ppid] = append(children[ppid], pid)
	}
	result := []int{rootPID}
	stack := append([]int(nil), children[rootPID]...)
	for len(stack) > 0 {
		pid := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		result = append(result, pid)
		stack = append(stack, children[pid]...)
	}
	return result
}

func TerminateTree(rootPID int) {
	if rootPID <= 0 {
		return
	}
	parents := processParentIDs()
	if len(parents) == 0 {
		_ = syscall.Kill(-rootPID, syscall.SIGKILL)
		_ = syscall.Kill(rootPID, syscall.SIGKILL)
		return
	}
	pids := descendantPIDs(rootPID, parents)
	for index := len(pids) - 1; index >= 0; index-- {
		_ = syscall.Kill(pids[index], syscall.SIGKILL)
	}
	_ = syscall.Kill(-rootPID, syscall.SIGKILL)
}
