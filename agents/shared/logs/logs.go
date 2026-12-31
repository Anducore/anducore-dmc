package logs

import (
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const (
	maxLogQueryEntries      = 200
	maxLogScanBudget        = 5000
	defaultLogScanBudget    = 1000
	maxLogMessageCharacters = 2048
)

type logQueryFilter struct {
	sinceMS        int64
	untilMS        int64
	severities     map[string]bool
	sourceContains string
	textContains   string
	maxEntries     int
	scanBudget     int
}

func normalizeLogQueryFilter(request *agentv1.LogQueryRequest) logQueryFilter {
	filter := logQueryFilter{
		sinceMS:        request.GetSinceMs(),
		untilMS:        request.GetUntilMs(),
		severities:     map[string]bool{},
		sourceContains: strings.ToLower(strings.TrimSpace(request.GetSourceContains())),
		textContains:   strings.ToLower(strings.TrimSpace(request.GetTextContains())),
		maxEntries:     int(request.GetMaxEntries()),
		scanBudget:     int(request.GetScanBudget()),
	}
	if filter.maxEntries <= 0 {
		filter.maxEntries = 100
	}
	if filter.maxEntries > maxLogQueryEntries {
		filter.maxEntries = maxLogQueryEntries
	}
	if filter.scanBudget <= 0 {
		filter.scanBudget = defaultLogScanBudget
	}
	if filter.scanBudget > maxLogScanBudget {
		filter.scanBudget = maxLogScanBudget
	}
	if filter.scanBudget < filter.maxEntries {
		filter.scanBudget = filter.maxEntries
	}
	for _, severity := range request.GetSeverities() {
		normalized := normalizeLogSeverity(severity)
		if normalized != "" {
			filter.severities[normalized] = true
		}
	}
	return filter
}

func normalizeLogSeverity(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "critical", "crit", "emergency", "emerg", "alert":
		return "critical"
	case "error", "err":
		return "error"
	case "warning", "warn":
		return "warning"
	case "information", "informational", "info", "notice":
		return "information"
	case "verbose", "debug":
		return "verbose"
	default:
		return ""
	}
}

func normalizeWindowsEventLevel(level int) string {
	switch level {
	case 1:
		return "critical"
	case 2:
		return "error"
	case 3:
		return "warning"
	case 4:
		return "information"
	case 5:
		return "verbose"
	default:
		return "information"
	}
}

func windowsLevelsForSeverities(severities map[string]bool) []int {
	levels := make([]int, 0, len(severities))
	seen := map[int]bool{}
	for severity := range severities {
		var level int
		switch severity {
		case "critical":
			level = 1
		case "error":
			level = 2
		case "warning":
			level = 3
		case "information":
			level = 4
		case "verbose":
			level = 5
		}
		if level != 0 && !seen[level] {
			seen[level] = true
			levels = append(levels, level)
		}
	}
	if severities["information"] && !seen[0] {
		levels = append(levels, 0)
	}
	sort.Ints(levels)
	return levels
}

func normalizeLinuxJournalPriority(priority string) string {
	switch strings.TrimSpace(priority) {
	case "0", "1", "2":
		return "critical"
	case "3":
		return "error"
	case "4":
		return "warning"
	case "5", "6":
		return "information"
	case "7":
		return "verbose"
	default:
		return "information"
	}
}

func sanitizeLogText(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))
	for _, character := range value {
		if character == '\n' || character == '\r' || character == '\t' {
			builder.WriteRune(character)
			continue
		}
		if unicode.IsControl(character) || unicode.Is(unicode.Cf, character) {
			continue
		}
		builder.WriteRune(character)
	}
	return builder.String()
}

func truncateLogMessage(message string) string {
	message = sanitizeLogText(message)
	if utf8.RuneCountInString(message) <= maxLogMessageCharacters {
		return message
	}
	runes := []rune(message)
	return string(runes[:maxLogMessageCharacters]) + "…"
}

func cleanLogString(value string, maxCharacters int) string {
	value = strings.TrimSpace(sanitizeLogText(value))
	if maxCharacters <= 0 || utf8.RuneCountInString(value) <= maxCharacters {
		return value
	}
	return string([]rune(value)[:maxCharacters])
}

func logEntryMatches(filter logQueryFilter, entry *agentv1.LogEntry) bool {
	if entry == nil {
		return false
	}
	if filter.sinceMS > 0 && entry.TimestampMs < filter.sinceMS {
		return false
	}
	if filter.untilMS > 0 && entry.TimestampMs > filter.untilMS {
		return false
	}
	if len(filter.severities) > 0 && !filter.severities[normalizeLogSeverity(entry.Severity)] {
		return false
	}
	if filter.sourceContains != "" && !strings.Contains(strings.ToLower(entry.Source), filter.sourceContains) {
		return false
	}
	if filter.textContains != "" && !strings.Contains(strings.ToLower(entry.Message), filter.textContains) {
		return false
	}
	return true
}

func finishLogEntries(entries []*agentv1.LogEntry, filter logQueryFilter, scanned uint64, scanBudgetReached bool, warnings []string) *agentv1.LogQueryResult {
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].TimestampMs > entries[j].TimestampMs
	})
	truncated := scanBudgetReached
	if len(entries) > filter.maxEntries {
		entries = entries[:filter.maxEntries]
		truncated = true
	}
	return &agentv1.LogQueryResult{
		State:          "ok",
		Entries:        entries,
		Truncated:      truncated,
		ScannedEntries: scanned,
		Warnings:       warnings,
		TimestampMs:    time.Now().UnixMilli(),
	}
}

func failedLogQueryResult(message string) *agentv1.LogQueryResult {
	return &agentv1.LogQueryResult{State: "failed", Error: message, TimestampMs: time.Now().UnixMilli()}
}
