//go:build windows

package desktopcapture

import (
	sharedplatform "github.com/superard/anducore-dmc/agents/shared/platform"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

// streamMonitorInfos enumera a topologia viva de monitores no início da
// sessão para que o console ofereça seleção individual mesmo quando o
// inventário cacheado do dispositivo está desatualizado.
func streamMonitorInfos() []*agentv1.DesktopMonitorInfo {
	topology := sharedplatform.EnumerateDisplays()
	monitors := make([]*agentv1.DesktopMonitorInfo, 0, len(topology))
	for _, display := range topology {
		monitors = append(monitors, &agentv1.DesktopMonitorInfo{
			DeviceName: display.DeviceName,
			Name:       display.Name,
			X:          display.X,
			Y:          display.Y,
			Width:      display.Width,
			Height:     display.Height,
			Primary:    display.Primary,
		})
	}
	return monitors
}
