//go:build !windows && !linux

package desktopcapture

import (
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func streamMonitorInfos() []*agentv1.DesktopMonitorInfo {
	return nil
}
