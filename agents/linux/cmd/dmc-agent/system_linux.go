//go:build linux

package main

import (
	"bufio"
	"os"
	"strings"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
)

func parseOSRelease(data string) string {
	values := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(data))
	for scanner.Scan() {
		key, value, found := strings.Cut(scanner.Text(), "=")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"`)
		values[key] = value
	}
	if pretty := values["PRETTY_NAME"]; pretty != "" {
		return pretty
	}
	name := values["NAME"]
	version := values["VERSION"]
	return strings.TrimSpace(strings.TrimSpace(name + " " + version))
}

func currentSystemInfo() agentcore.SystemInfo {
	info := fallbackSystemInfo()
	hostname, err := os.Hostname()
	if err == nil {
		info.Hostname = hostname
	}
	info.OSType = "linux"
	data, err := os.ReadFile("/etc/os-release")
	if err == nil {
		if version := parseOSRelease(string(data)); version != "" {
			info.OSVersion = version
		}
	}
	if info.OSVersion == "" || info.OSVersion == "linux" {
		info.OSVersion = "Linux"
	}
	return info
}
