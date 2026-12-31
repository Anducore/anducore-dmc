//go:build linux

package logs

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const linuxLogQueryTimeout = 20 * time.Second

type PlatformQuerier struct{}

func NewPlatformQuerier() *PlatformQuerier {
	return &PlatformQuerier{}
}

func linuxJournalChannels(channels []string) (bool, []string) {
	if len(channels) == 0 {
		return true, nil
	}
	queryJournal := false
	warnings := make([]string, 0)
	seenUnsupported := map[string]bool{}
	for _, channel := range channels {
		normalized := strings.ToLower(strings.TrimSpace(channel))
		switch normalized {
		case "", "journal", "journald", "system":
			queryJournal = true
		default:
			if !seenUnsupported[normalized] {
				seenUnsupported[normalized] = true
				warnings = append(warnings, fmt.Sprintf("fonte de log não suportada no Linux: %s", cleanLogString(channel, 80)))
			}
		}
	}
	return queryJournal, warnings
}

func journalJSONString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var values []any
	if err := json.Unmarshal(raw, &values); err != nil {
		return ""
	}
	bytes := make([]byte, 0, len(values))
	for _, value := range values {
		number, ok := value.(float64)
		if !ok || number < 0 || number > 255 {
			continue
		}
		bytes = append(bytes, byte(number))
	}
	return string(bytes)
}

func parseLinuxJournalLine(line []byte) (*agentv1.LogEntry, []string, error) {
	var record map[string]json.RawMessage
	aliases := make([]string, 0, 3)
	if err := json.Unmarshal(line, &record); err != nil {
		return nil, nil, err
	}
	priority := journalJSONString(record["PRIORITY"])
	timestampMicros, _ := strconv.ParseInt(strings.TrimSpace(journalJSONString(record["__REALTIME_TIMESTAMP"])), 10, 64)
	source := journalJSONString(record["SYSLOG_IDENTIFIER"])
	unit := journalJSONString(record["_SYSTEMD_UNIT"])
	command := journalJSONString(record["_COMM"])
	for _, alias := range []string{source, unit, command} {
		if alias != "" {
			aliases = append(aliases, alias)
		}
	}
	if source == "" {
		source = unit
	}
	if source == "" {
		source = command
	}
	category := unit
	if category == "" {
		category = command
	}
	return &agentv1.LogEntry{
		Channel:     "journal",
		Source:      cleanLogString(source, 240),
		Severity:    normalizeLinuxJournalPriority(priority),
		TimestampMs: timestampMicros / 1000,
		Message:     truncateLogMessage(journalJSONString(record["MESSAGE"])),
		EventId:     "",
		Category:    cleanLogString(category, 160),
		Computer:    cleanLogString(journalJSONString(record["_HOSTNAME"]), 160),
		RecordId:    cleanLogString(journalJSONString(record["__CURSOR"]), 240),
		ProcessId:   cleanLogString(journalJSONString(record["_PID"]), 40),
	}, aliases, nil
}

func journalctlTimeArgument(timestampMS int64) string {
	return time.UnixMilli(timestampMS).Local().Format("2006-01-02 15:04:05")
}

func limitedStderrMessage(stderr *strings.Builder) string {
	return cleanLogString(strings.TrimSpace(stderr.String()), 300)
}

func (q *PlatformQuerier) QueryLogs(ctx context.Context, request *agentv1.LogQueryRequest) *agentv1.LogQueryResult {
	filter := normalizeLogQueryFilter(request)
	queryJournal, warnings := linuxJournalChannels(request.GetChannels())
	if !queryJournal {
		return finishLogEntries(nil, filter, 0, false, warnings)
	}
	if _, err := exec.LookPath("journalctl"); err != nil {
		result := failedLogQueryResult("journalctl não está disponível neste sistema")
		result.State = "unsupported"
		return result
	}

	args := []string{"--output=json", "--no-pager", "--reverse", "--lines=" + strconv.Itoa(filter.scanBudget)}
	if filter.sinceMS > 0 {
		args = append(args, "--since", journalctlTimeArgument(filter.sinceMS))
	}
	if filter.untilMS > 0 {
		args = append(args, "--until", journalctlTimeArgument(filter.untilMS))
	}
	queryCtx, cancel := context.WithTimeout(ctx, linuxLogQueryTimeout)
	defer cancel()
	command := exec.CommandContext(queryCtx, "journalctl", args...)
	stdout, err := command.StdoutPipe()
	if err != nil {
		return failedLogQueryResult("abrir saída do journalctl: " + err.Error())
	}
	stderr := &strings.Builder{}
	command.Stderr = stderr
	if err := command.Start(); err != nil {
		return failedLogQueryResult("iniciar journalctl: " + err.Error())
	}

	entries := make([]*agentv1.LogEntry, 0, filter.maxEntries)
	scanned := uint64(0)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 512*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytesTrimSpace(line)) == 0 {
			continue
		}
		scanned++
		entry, sourceAliases, err := parseLinuxJournalLine(line)
		if err != nil {
			warnings = append(warnings, "uma entrada do journal foi ignorada por formato inválido")
			continue
		}
		entryFilter := filter
		if filter.sourceContains != "" {
			aliasMatched := false
			for _, alias := range sourceAliases {
				if strings.Contains(strings.ToLower(alias), filter.sourceContains) {
					aliasMatched = true
					break
				}
			}
			if aliasMatched {
				entryFilter.sourceContains = ""
			}
		}
		if logEntryMatches(filter, entry) || (entryFilter.sourceContains == "" && logEntryMatches(entryFilter, entry)) {
			entries = append(entries, entry)
		}
	}
	scannerErr := scanner.Err()
	waitErr := command.Wait()
	if queryCtx.Err() != nil {
		return failedLogQueryResult("a consulta de logs excedeu o tempo limite do agente")
	}
	if scannerErr != nil && len(entries) == 0 {
		return failedLogQueryResult("ler saída do journalctl: " + scannerErr.Error())
	}
	if scannerErr != nil {
		warnings = append(warnings, "parte da saída do journalctl não pôde ser lida")
	}
	if waitErr != nil {
		message := limitedStderrMessage(stderr)
		if message == "" {
			message = waitErr.Error()
		}
		if len(entries) == 0 {
			if errors.Is(waitErr, exec.ErrNotFound) {
				result := failedLogQueryResult("journalctl não está disponível neste sistema")
				result.State = "unsupported"
				return result
			}
			return failedLogQueryResult("consultar journald: " + message)
		}
		warnings = append(warnings, "journalctl terminou com aviso: "+message)
	}
	scanBudgetReached := scanned >= uint64(filter.scanBudget)
	return finishLogEntries(entries, filter, scanned, scanBudgetReached, warnings)
}

func bytesTrimSpace(value []byte) []byte {
	for len(value) > 0 && (value[0] == ' ' || value[0] == '\t' || value[0] == '\r' || value[0] == '\n') {
		value = value[1:]
	}
	for len(value) > 0 {
		last := value[len(value)-1]
		if last != ' ' && last != '\t' && last != '\r' && last != '\n' {
			break
		}
		value = value[:len(value)-1]
	}
	return value
}
