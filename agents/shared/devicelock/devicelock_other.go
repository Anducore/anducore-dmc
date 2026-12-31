//go:build !windows && !linux

package devicelock

import (
	"context"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type Controller struct{}

func NewController() *Controller {
	return &Controller{}
}

func (c *Controller) ApplyDeviceLock(_ context.Context, request *agentv1.DeviceLockRequest) *agentv1.DeviceLockResult {
	return resultFor(request, "unsupported", "esta plataforma não oferece implementação legítima de bloqueio remoto neste agente", "", "", 0, 0)
}
