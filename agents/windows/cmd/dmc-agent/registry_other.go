//go:build !windows

package main

import "github.com/superard/anducore-dmc/agents/shared/agentcore"

func applyRegistryEnrollment(_ *agentcore.Config) {}

func clearRegistryEnrollment() {}

func clearRegistryBootstrap() {}
