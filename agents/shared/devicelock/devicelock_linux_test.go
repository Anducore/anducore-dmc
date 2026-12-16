//go:build linux

package devicelock

import (
	"context"
	"strings"
	"testing"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func fakeLinuxLockController(t *testing.T, handler func(args []string) (string, string, error)) (*Controller, *[][]string) {
	t.Helper()
	calls := make([][]string, 0)
	return &Controller{
		lookPath: func(file string) (string, error) { return "/usr/bin/loginctl", nil },
		run: func(_ context.Context, name string, args ...string) (string, string, error) {
			if name != "/usr/bin/loginctl" {
				t.Fatalf("binário incorreto: %s", name)
			}
			copied := append([]string(nil), args...)
			calls = append(calls, copied)
			return handler(copied)
		},
	}, &calls
}

func TestLinuxLockUsesLoginctlForCapableSessions(t *testing.T) {
	controller, calls := fakeLinuxLockController(t, func(args []string) (string, string, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.Contains(joined, "list-sessions"):
			return "  3 1000 andre seat0 tty1\n  4 1001 maria seat0 tty2\n", "", nil
		case strings.Contains(joined, "show-session 3"):
			return "Id=3\nCanLock=yes\n", "", nil
		case strings.Contains(joined, "show-session 4"):
			return "Id=4\nCanLock=no\n", "", nil
		case joined == "lock-sessions":
			return "", "", nil
		default:
			t.Fatalf("comando inesperado: %s", joined)
			return "", "", nil
		}
	})
	result := controller.ApplyDeviceLock(context.Background(), &agentv1.DeviceLockRequest{RequestId: "req", Action: "lock"})
	if result.GetState() != "ok" || result.GetTargetedSessions() != 1 || result.GetAffectedSessions() != 1 {
		t.Fatalf("resultado inesperado: %#v", result)
	}
	last := (*calls)[len(*calls)-1]
	if len(last) != 1 || last[0] != "lock-sessions" {
		t.Fatalf("comando final incorreto: %#v", last)
	}
}

func TestLinuxUnlockUsesUnlockSessions(t *testing.T) {
	controller, calls := fakeLinuxLockController(t, func(args []string) (string, string, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.Contains(joined, "list-sessions"):
			return "  3 1000 andre seat0 tty1\n", "", nil
		case strings.Contains(joined, "show-session 3"):
			return "Id=3\nCanLock=yes\n", "", nil
		case joined == "unlock-sessions":
			return "", "", nil
		default:
			t.Fatalf("comando inesperado: %s", joined)
			return "", "", nil
		}
	})
	result := controller.ApplyDeviceLock(context.Background(), &agentv1.DeviceLockRequest{RequestId: "req", Action: "unlock"})
	if result.GetState() != "ok" {
		t.Fatalf("resultado inesperado: %#v", result)
	}
	last := (*calls)[len(*calls)-1]
	if len(last) != 1 || last[0] != "unlock-sessions" {
		t.Fatalf("comando final incorreto: %#v", last)
	}
}

func TestLinuxWithoutLockCapableSessionIsUnsupported(t *testing.T) {
	controller, _ := fakeLinuxLockController(t, func(args []string) (string, string, error) {
		joined := strings.Join(args, " ")
		if strings.Contains(joined, "list-sessions") {
			return "  3 1000 andre seat0 tty1\n", "", nil
		}
		return "Id=3\nCanLock=no\n", "", nil
	})
	result := controller.ApplyDeviceLock(context.Background(), &agentv1.DeviceLockRequest{RequestId: "req", Action: "lock"})
	if result.GetState() != "unsupported" || result.GetTargetedSessions() != 1 {
		t.Fatalf("resultado inesperado: %#v", result)
	}
}
