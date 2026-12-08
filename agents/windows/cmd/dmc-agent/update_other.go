//go:build !windows

package main

import "github.com/superard/anducore-dmc/agents/shared/agentcore"

func newPlatformUpdateHandler(agentcore.Config) agentcore.UpdateHandler {
	return nil
}
