//go:build !windows && !linux

package logs

import (
	"context"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type PlatformQuerier struct{}

func NewPlatformQuerier() *PlatformQuerier {
	return &PlatformQuerier{}
}

func (q *PlatformQuerier) QueryLogs(_ context.Context, _ *agentv1.LogQueryRequest) *agentv1.LogQueryResult {
	result := failedLogQueryResult("consulta remota de logs não é suportada nesta plataforma")
	result.State = "unsupported"
	return result
}
