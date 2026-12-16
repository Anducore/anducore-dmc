//go:build windows

package logs

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func TestWindowsEventQueryPayloadUsesBase64JSON(t *testing.T) {
	filter := normalizeLogQueryFilter(testLogQueryRequest())
	script, err := windowsEventQueryPayload(filter, []string{"Application", "Security"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(script, "texto sensível") {
		t.Fatal("filtro textual apareceu em claro no script")
	}
	start := strings.Index(script, "FromBase64String('")
	end := strings.Index(script[start+len("FromBase64String('"):], "')")
	if start < 0 || end < 0 {
		t.Fatal("payload base64 não encontrado")
	}
	encoded := script[start+len("FromBase64String('") : start+len("FromBase64String('")+end]
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	var payload windowsPowerShellQuery
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.TextContains != "texto sensível" || payload.SourceContains != "fonte" || payload.MaxEntries != 25 {
		t.Fatalf("payload incorreto: %#v", payload)
	}
	if len(payload.LogNames) != 2 || payload.LogNames[1] != "Security" {
		t.Fatalf("canais incorretos: %#v", payload.LogNames)
	}
	if !strings.Contains(script, "$remainingBudget = $scanBudget - [int]$scannedTotal") || !strings.Contains(script, "-MaxEvents $remainingBudget") {
		t.Fatal("script não aplica o orçamento global de varredura entre canais")
	}
}

func testLogQueryRequest() *agentv1.LogQueryRequest {
	return &agentv1.LogQueryRequest{
		SinceMs: 1000, UntilMs: 2000, Severities: []string{"critical", "error", "warning", "information", "verbose"},
		SourceContains: "fonte", TextContains: "texto sensível", MaxEntries: 25, ScanBudget: 100,
	}
}

func TestWindowsLevelsForAllSeverities(t *testing.T) {
	levels := windowsLevelsForSeverities(map[string]bool{"critical": true, "error": true, "warning": true, "information": true, "verbose": true})
	if len(levels) != 6 {
		t.Fatalf("níveis incorretos: %#v", levels)
	}
	for index, expected := range []int{0, 1, 2, 3, 4, 5} {
		if levels[index] != expected {
			t.Fatalf("nível %d incorreto: %#v", index, levels)
		}
	}
}

func TestNormalizeWindowsEventLevelZeroIsInformation(t *testing.T) {
	if got := normalizeWindowsEventLevel(0); got != "information" {
		t.Fatalf("nível 0 mapeado como %q", got)
	}
	if got := normalizeWindowsEventLevel(4); got != "information" {
		t.Fatalf("nível 4 mapeado como %q", got)
	}
}
