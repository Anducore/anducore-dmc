//go:build !windows

package main

import "github.com/anducore/anducore-dmc/agents/shared/agentcore"

func currentSystemInfo() agentcore.SystemInfo {
	return fallbackSystemInfo()
}
