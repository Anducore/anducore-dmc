//go:build windows

package devicelock

import (
	"context"
	"errors"
	"testing"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func TestWindowsUnlockIsUnsupported(t *testing.T) {
	called := false
	controller := &Controller{enumerateSessions: func() ([]windowsInteractiveSession, error) {
		called = true
		return nil, nil
	}}
	result := controller.ApplyDeviceLock(context.Background(), &agentv1.DeviceLockRequest{RequestId: "req", Action: "unlock"})
	if result.GetState() != "unsupported" {
		t.Fatalf("estado inesperado: %#v", result)
	}
	if called {
		t.Fatal("unlock não deveria enumerar nem tocar sessões Windows")
	}
}

func TestWindowsLockTargetsOnlyActiveUserSessions(t *testing.T) {
	launched := make([]uint32, 0)
	controller := &Controller{
		enumerateSessions: func() ([]windowsInteractiveSession, error) {
			return []windowsInteractiveSession{
				{SessionID: 0, State: wtsConnectStateActive},
				{SessionID: 1, State: wtsConnectStateActive, User: "andre"},
				{SessionID: 2, State: wtsConnectStateDisconnected, User: "maria"},
				{SessionID: 3, State: wtsConnectStateConnected, User: "joao"},
			}, nil
		},
		launchLockProcess: func(sessionID uint32) error {
			launched = append(launched, sessionID)
			if sessionID == 3 {
				return errors.New("falha simulada")
			}
			return nil
		},
	}
	result := controller.ApplyDeviceLock(context.Background(), &agentv1.DeviceLockRequest{RequestId: "req", Action: "lock"})
	if len(launched) != 2 || launched[0] != 1 || launched[1] != 3 {
		t.Fatalf("sessões disparadas incorretas: %#v", launched)
	}
	if result.GetState() != "partial" || result.GetTargetedSessions() != 2 || result.GetAffectedSessions() != 1 {
		t.Fatalf("resultado inesperado: %#v", result)
	}
}

func TestWindowsLockWithoutInteractiveSessionIsIdempotent(t *testing.T) {
	controller := &Controller{
		enumerateSessions: func() ([]windowsInteractiveSession, error) {
			return []windowsInteractiveSession{{SessionID: 0, State: wtsConnectStateActive}}, nil
		},
		launchLockProcess: func(sessionID uint32) error {
			t.Fatalf("nenhum processo deveria ser iniciado para sessão %d", sessionID)
			return nil
		},
	}
	result := controller.ApplyDeviceLock(context.Background(), &agentv1.DeviceLockRequest{RequestId: "req", Action: "lock"})
	if result.GetState() != "ok" || result.GetAffectedSessions() != 0 {
		t.Fatalf("resultado inesperado: %#v", result)
	}
}
