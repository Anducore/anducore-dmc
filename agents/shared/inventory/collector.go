package inventory

import (
	"context"
	"errors"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

var ErrUnsupportedPlatform = errors.New("coleta de inventário e métricas não suportada nesta plataforma")

type Collector interface {
	CollectInventory(ctx context.Context) (*agentv1.InventoryReport, error)
	CollectMetrics(ctx context.Context) (*agentv1.MetricsReport, error)
	CollectUserSessions(ctx context.Context) (*agentv1.UserSessionsReport, error)
}
