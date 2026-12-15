//go:build windows

package inventory

import (
	"context"
	"testing"
	"time"
)

func TestCalculateCPUUsage(t *testing.T) {
	previous := cpuTimesSample{idle: 100, kernel: 200, user: 100}
	current := cpuTimesSample{idle: 150, kernel: 275, user: 125}
	usage := calculateCPUUsage(previous, current)
	if usage != 50 {
		t.Fatalf("uso de CPU=%v, esperado 50", usage)
	}
	if got := calculateCPUUsage(current, current); got != 0 {
		t.Fatalf("uso sem delta=%v, esperado 0", got)
	}
}

func TestWindowsSessionHelpers(t *testing.T) {
	if got := windowsLogonFiletimeToUnixMilli(116444736000000000); got != 0 {
		t.Fatalf("epoch FILETIME convertido=%d, esperado 0", got)
	}
	if got := windowsLogonFiletimeToUnixMilli(116444736000010000); got != 1 {
		t.Fatalf("1ms FILETIME convertido=%d, esperado 1", got)
	}
	if windowsSessionState(wtsConnectStateActive) != "active" || windowsSessionState(wtsConnectStateDisconnected) != "disconnected" {
		t.Fatal("mapeamento de estados WTS incorreto")
	}
}

func TestWindowsCollector(t *testing.T) {
	collector := NewCollector()
	inventory, err := collector.CollectInventory(context.Background())
	if err != nil {
		t.Fatalf("coletar inventário: %v", err)
	}
	if inventory.CpuLogicalCores == 0 || inventory.MemoryTotalBytes == 0 {
		t.Fatalf("inventário incompleto: %#v", inventory)
	}
	if len(inventory.Disks) == 0 {
		t.Fatal("nenhum disco fixo coletado")
	}
	if len(inventory.NetworkInterfaces) == 0 {
		t.Fatal("nenhuma interface de rede coletada")
	}

	first, err := collector.CollectMetrics(context.Background())
	if err != nil {
		t.Fatalf("coletar métricas iniciais: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	second, err := collector.CollectMetrics(context.Background())
	if err != nil {
		t.Fatalf("coletar segunda métrica: %v", err)
	}
	for name, report := range map[string]interface{ GetCpuUsagePercent() float64 }{"first": first, "second": second} {
		if report.GetCpuUsagePercent() < 0 || report.GetCpuUsagePercent() > 100 {
			t.Fatalf("uso de CPU %s fora da faixa: %v", name, report.GetCpuUsagePercent())
		}
	}
	if second.MemoryTotalBytes == 0 || second.MemoryUsedBytes == 0 || len(second.Disks) == 0 {
		t.Fatalf("métricas incompletas: %#v", second)
	}

	sessions, err := collector.CollectUserSessions(context.Background())
	if err != nil {
		t.Fatalf("coletar sessões de usuário: %v", err)
	}
	if sessions.TimestampMs == 0 || sessions.CollectionState == "" || !sessions.SupportsDisconnectedSessions {
		t.Fatalf("relatório de sessões incompleto: %#v", sessions)
	}
	for _, session := range sessions.Sessions {
		if session.Username == "" || session.SessionId == "" || session.State == "" {
			t.Fatalf("sessão retornada com campos obrigatórios vazios: %#v", session)
		}
	}
}
