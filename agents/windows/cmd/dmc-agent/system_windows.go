//go:build windows

package main

import (
	"fmt"
	"os"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	"golang.org/x/sys/windows/registry"
)

func currentSystemInfo() agentcore.SystemInfo {
	info := fallbackSystemInfo()
	hostname, err := os.Hostname()
	if err == nil {
		info.Hostname = hostname
	}
	info.OSType = "windows"
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return info
	}
	defer key.Close()
	product, _, _ := key.GetStringValue("ProductName")
	display, _, _ := key.GetStringValue("DisplayVersion")
	build, _, _ := key.GetStringValue("CurrentBuild")
	info.OSVersion = product
	if display != "" {
		info.OSVersion = fmt.Sprintf("%s %s", product, display)
	}
	if build != "" {
		info.OSVersion = fmt.Sprintf("%s (build %s)", info.OSVersion, build)
	}
	return info
}
