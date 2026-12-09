//go:build !windows

package commands

import (
	"context"
	"time"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

// Execute é um stub para manter o pacote compilável fora do Windows.
func Execute(_ context.Context, request *agentv1.ExecuteCommandRequest, report agentcore.ExecuteCommandReporter) {
	_ = report(&agentv1.ExecuteCommandResult{
		CommandId: request.GetCommandId(), State: "unsupported", Error: "execução remota disponível apenas no agente Windows",
		ExitCode: -1, TimestampMs: time.Now().UnixMilli(),
	})
}
