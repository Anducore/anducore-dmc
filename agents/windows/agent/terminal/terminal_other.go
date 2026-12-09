//go:build !windows

package terminal

import (
	"context"

	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

// Manager é um stub para manter o pacote compilável fora do Windows.
type Manager struct{}

func NewManager() *Manager { return &Manager{} }

func (m *Manager) Open(_ context.Context, request *agentv1.TerminalOpenRequest, reporter agentcore.TerminalReporter) {
	if request != nil {
		_ = reporter.State(request.SessionId, "unsupported", "terminal remoto disponível apenas no agente Windows", -1)
	}
}

func (m *Manager) Input(string, []byte)          {}
func (m *Manager) Resize(string, uint32, uint32) {}
func (m *Manager) Close(string, string)          {}
