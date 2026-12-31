package logs

import (
	"strings"
	"testing"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func TestNormalizeLogQueryFilterAppliesLimits(t *testing.T) {
	filter := normalizeLogQueryFilter(&agentv1.LogQueryRequest{
		MaxEntries: 500,
		ScanBudget: 9000,
		Severities: []string{"err", "warning", "notice", "debug"},
	})
	if filter.maxEntries != maxLogQueryEntries {
		t.Fatalf("maxEntries=%d", filter.maxEntries)
	}
	if filter.scanBudget != maxLogScanBudget {
		t.Fatalf("scanBudget=%d", filter.scanBudget)
	}
	for _, severity := range []string{"error", "warning", "information", "verbose"} {
		if !filter.severities[severity] {
			t.Fatalf("severidade %s ausente: %#v", severity, filter.severities)
		}
	}
}

func TestLogTextSanitizationRemovesControlCharacters(t *testing.T) {
	input := "inicio\x1b[31m\x00 texto\u202e oculto\nlinha\tvalida\x7f"
	got := truncateLogMessage(input)
	if strings.Contains(got, "\x1b") || strings.Contains(got, "\x00") || strings.Contains(got, "\u202e") || strings.Contains(got, "\x7f") {
		t.Fatalf("caracteres de controle preservados: %q", got)
	}
	if !strings.Contains(got, "\nlinha\tvalida") {
		t.Fatalf("quebra/tabulação legítima removida: %q", got)
	}
}

func TestFinishLogEntriesSortsAndTruncates(t *testing.T) {
	entries := []*agentv1.LogEntry{
		{TimestampMs: 100, Message: "antigo"},
		{TimestampMs: 300, Message: "novo"},
		{TimestampMs: 200, Message: "meio"},
	}
	result := finishLogEntries(entries, logQueryFilter{maxEntries: 2, scanBudget: 10}, 10, false, nil)
	if !result.Truncated || len(result.Entries) != 2 {
		t.Fatalf("truncamento incorreto: %#v", result)
	}
	if result.Entries[0].Message != "novo" || result.Entries[1].Message != "meio" {
		t.Fatalf("ordenação incorreta: %#v", result.Entries)
	}
}

func TestLogEntryMatchesFilters(t *testing.T) {
	filter := normalizeLogQueryFilter(&agentv1.LogQueryRequest{
		SinceMs: 100, UntilMs: 200, Severities: []string{"error"}, SourceContains: "svc", TextContains: "falha",
	})
	entry := &agentv1.LogEntry{TimestampMs: 150, Severity: "error", Source: "SvcHost", Message: "Falha de teste"}
	if !logEntryMatches(filter, entry) {
		t.Fatal("entrada válida não correspondeu")
	}
	entry.TimestampMs = 99
	if logEntryMatches(filter, entry) {
		t.Fatal("filtro temporal não aplicado")
	}
}
