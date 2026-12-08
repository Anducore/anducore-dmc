//go:build !windows

package main

import "github.com/superard/anducore-dmc/agents/shared/agentcore"

func currentSystemInfo() agentcore.SystemInfo {
	return fallbackSystemInfo()
}
