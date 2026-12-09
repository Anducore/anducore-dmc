//go:build windows

package terminal

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type terminalTestReporter struct {
	mu      sync.Mutex
	states  chan terminalTestState
	outputs chan []byte
}

type terminalTestState struct {
	state    string
	message  string
	exitCode int32
}

func newTerminalTestReporter() *terminalTestReporter {
	return &terminalTestReporter{states: make(chan terminalTestState, 8), outputs: make(chan []byte, 64)}
}

func (r *terminalTestReporter) Output(_ string, data []byte, _ uint64) error {
	r.outputs <- append([]byte(nil), data...)
	return nil
}

func (r *terminalTestReporter) State(_, state, message string, exitCode int32) error {
	r.states <- terminalTestState{state: state, message: message, exitCode: exitCode}
	return nil
}

func TestConPTYTerminalInputOutputAndClose(t *testing.T) {
	reporter := newTerminalTestReporter()
	manager := NewManager()
	manager.Open(context.Background(), &agentv1.TerminalOpenRequest{
		SessionId: "term_test", Shell: "cmd", Cols: 100, Rows: 30,
	}, reporter)

	select {
	case state := <-reporter.states:
		if state.state != "open" {
			t.Fatalf("estado inicial inesperado: %#v", state)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("terminal não abriu")
	}

	manager.Input("term_test", []byte("echo DMC_CONPTY_TEST\r"))
	seen := strings.Builder{}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(seen.String(), "DMC_CONPTY_TEST") {
		select {
		case output := <-reporter.outputs:
			seen.Write(output)
		case <-time.After(200 * time.Millisecond):
		}
	}
	if !strings.Contains(seen.String(), "DMC_CONPTY_TEST") {
		t.Fatalf("saída não contém marcador; acumulado=%q", seen.String())
	}

	manager.Resize("term_test", 132, 43)
	manager.Close("term_test", "test_complete")
	select {
	case state := <-reporter.states:
		if state.state != "closed" && state.state != "exited" {
			t.Fatalf("estado final inesperado: %#v", state)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("terminal não reportou encerramento")
	}
}
