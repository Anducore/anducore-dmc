//go:build !windows && !linux

package inventory

import (
	"context"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type unsupportedCollector struct{}

func NewCollector() Collector {
	return unsupportedCollector{}
}

func (unsupportedCollector) CollectInventory(context.Context) (*agentv1.InventoryReport, error) {
	return nil, ErrUnsupportedPlatform
}

func (unsupportedCollector) CollectMetrics(context.Context) (*agentv1.MetricsReport, error) {
	return nil, ErrUnsupportedPlatform
}

func (unsupportedCollector) CollectUserSessions(context.Context) (*agentv1.UserSessionsReport, error) {
	return nil, ErrUnsupportedPlatform
}
