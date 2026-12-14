//go:build windows

package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	"golang.org/x/sys/windows/registry"
)

func normalizeWindowsProductName(product, build string) string {
	product = strings.Join(strings.Fields(product), " ")
	buildNumber, err := strconv.Atoi(strings.TrimSpace(build))
	if err == nil && buildNumber >= 22000 {
		product = strings.Replace(product, "Windows 10", "Windows 11", 1)
	}
	return product
}

func windowsOSVersion(product, display, build string) string {
	product = normalizeWindowsProductName(product, build)
	if display != "" {
		product = fmt.Sprintf("%s %s", product, display)
	}
	if build != "" {
		product = fmt.Sprintf("%s (build %s)", product, build)
	}
	return product
}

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
	info.OSVersion = windowsOSVersion(product, display, build)
	return info
}
