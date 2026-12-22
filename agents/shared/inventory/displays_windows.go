//go:build windows

package inventory

import (
	sharedplatform "github.com/superard/anducore-dmc/agents/shared/platform"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

// collectWindowsDisplays enumera telas ativas pelas APIs GDI, que refletem os
// monitores físicos mesmo em contexto de serviço. Além do nome/resolução já
// inventariados, a topologia carrega posição no desktop virtual e DPI/escala —
// dados usados pelo desktop remoto para seleção segura de monitores.
func collectWindowsDisplays() []*agentv1.DisplayInventory {
	topology := sharedplatform.EnumerateDisplays()
	displays := make([]*agentv1.DisplayInventory, 0, len(topology))
	for _, display := range topology {
		displays = append(displays, &agentv1.DisplayInventory{
			Name:                  display.Name,
			ResolutionWidth:       display.Width,
			ResolutionHeight:      display.Height,
			RefreshRateMillihertz: display.RefreshRateMillihertz,
			Primary:               display.Primary,
			State:                 "connected",
			DeviceName:            display.DeviceName,
			PositionX:             display.X,
			PositionY:             display.Y,
			DpiX:                  display.DPIX,
			DpiY:                  display.DPIY,
			ScalePercent:          display.ScalePercent,
		})
	}
	return displays
}
