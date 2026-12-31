//go:build windows

package logs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const windowsLogQueryTimeout = 20 * time.Second

type PlatformQuerier struct{}

func NewPlatformQuerier() *PlatformQuerier {
	return &PlatformQuerier{}
}

type windowsPowerShellQuery struct {
	LogNames       []string `json:"log_names"`
	SinceMS        int64    `json:"since_ms"`
	UntilMS        int64    `json:"until_ms"`
	Levels         []int    `json:"levels"`
	SourceContains string   `json:"source_contains"`
	TextContains   string   `json:"text_contains"`
	MaxEntries     int      `json:"max_entries"`
	ScanBudget     int      `json:"scan_budget"`
}

type windowsPowerShellEntry struct {
	Channel     string `json:"channel"`
	Source      string `json:"source"`
	EventID     int    `json:"event_id"`
	Level       int    `json:"level"`
	TimestampMS int64  `json:"timestamp_ms"`
	Computer    string `json:"computer"`
	Message     string `json:"message"`
	Category    string `json:"category"`
	RecordID    int64  `json:"record_id"`
	ProcessID   int64  `json:"process_id"`
}

type windowsPowerShellOutput struct {
	Entries        []windowsPowerShellEntry `json:"entries"`
	Errors         []string                 `json:"errors"`
	ScannedEntries uint64                   `json:"scanned_entries"`
	BudgetChannels []string                 `json:"budget_channels"`
}

const windowsEventQueryScript = `$ErrorActionPreference = 'Continue'
[System.Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
$payloadJson = [System.Text.Encoding]::UTF8.GetString([System.Convert]::FromBase64String('__PAYLOAD__'))
$query = $payloadJson | ConvertFrom-Json
$entries = New-Object System.Collections.Generic.List[object]
$errors = New-Object System.Collections.Generic.List[string]
$budgetChannels = New-Object System.Collections.Generic.List[string]
$scannedTotal = [uint64]0
$maxEntries = [Math]::Min([Math]::Max([int]$query.max_entries, 1), 200)
$scanBudget = [Math]::Min([Math]::Max([int]$query.scan_budget, 1), 5000)
foreach ($logName in @($query.log_names)) {
  $logNameText = [string]$logName
  $remainingBudget = $scanBudget - [int]$scannedTotal
  if ($remainingBudget -le 0) {
    $budgetChannels.Add($logNameText) | Out-Null
    continue
  }
  try {
    $filter = @{ LogName = $logNameText }
    if ([int64]$query.since_ms -gt 0) {
      $filter['StartTime'] = [DateTimeOffset]::FromUnixTimeMilliseconds([int64]$query.since_ms).LocalDateTime
    }
    if ([int64]$query.until_ms -gt 0) {
      $filter['EndTime'] = [DateTimeOffset]::FromUnixTimeMilliseconds([int64]$query.until_ms).LocalDateTime
    }
    $levels = @($query.levels | ForEach-Object { [int]$_ })
    if ($levels.Count -gt 0) {
      $filter['Level'] = $levels
    }
    $eventErrors = @()
    $channelScanned = 0
    $channelMatches = 0
    Get-WinEvent -FilterHashtable $filter -MaxEvents $remainingBudget -ErrorAction SilentlyContinue -ErrorVariable eventErrors | ForEach-Object {
      $channelScanned++
      $scannedTotal++
      $event = $_
      $source = [string]$event.ProviderName
      $message = [string]$event.Message
      if ($null -eq $message) { $message = '' }
      $matches = $true
      $wantedSource = [string]$query.source_contains
      if ($wantedSource -ne '' -and $source.IndexOf($wantedSource, [System.StringComparison]::OrdinalIgnoreCase) -lt 0) {
        $matches = $false
      }
      $wantedText = [string]$query.text_contains
      if ($wantedText -ne '' -and $message.IndexOf($wantedText, [System.StringComparison]::OrdinalIgnoreCase) -lt 0) {
        $matches = $false
      }
      if ($matches -and $channelMatches -lt $maxEntries) {
        $channelMatches++
        if ($message.Length -gt 2048) {
          $message = $message.Substring(0, 2048)
        }
        $timestampMS = [int64]0
        if ($event.TimeCreated) {
          $timestampMS = ([System.DateTimeOffset]$event.TimeCreated.ToUniversalTime()).ToUnixTimeMilliseconds()
        }
        $category = ''
        try { $category = [string]$event.TaskDisplayName } catch { }
        $recordID = [int64]0
        if ($event.RecordId) { $recordID = [int64]$event.RecordId }
        $processID = [int64]0
        if ($event.ProcessId) { $processID = [int64]$event.ProcessId }
        $entries.Add([pscustomobject]@{
          channel = $logNameText
          source = $source
          event_id = [int]$event.Id
          level = [int]$event.Level
          timestamp_ms = $timestampMS
          computer = [string]$event.MachineName
          message = $message
          category = $category
          record_id = $recordID
          process_id = $processID
        }) | Out-Null
      }
    }
    foreach ($eventError in $eventErrors) {
      $eventErrorId = [string]$eventError.FullyQualifiedErrorId
      if (-not $eventErrorId.StartsWith('NoMatchingEventsFound')) {
        $errors.Add(($logNameText + ': ' + $eventError.Exception.Message)) | Out-Null
      }
    }
    if ($channelScanned -ge $remainingBudget) {
      $budgetChannels.Add($logNameText) | Out-Null
    }
  } catch {
    $errors.Add(($logNameText + ': ' + $_.Exception.Message)) | Out-Null
  }
}
$limitedEntries = @($entries | Sort-Object -Property timestamp_ms -Descending | Select-Object -First $maxEntries)
$output = [pscustomobject]@{
  entries = $limitedEntries
  errors = $errors
  scanned_entries = $scannedTotal
  budget_channels = $budgetChannels
}
[System.Console]::Out.Write((ConvertTo-Json -InputObject $output -Compress -Depth 4))
`

func normalizeWindowsLogChannels(channels []string) []string {
	if len(channels) == 0 {
		return []string{"Application", "System"}
	}
	result := make([]string, 0, len(channels))
	seen := map[string]bool{}
	for _, channel := range channels {
		channel = cleanLogString(channel, 160)
		if channel == "" || seen[strings.ToLower(channel)] {
			continue
		}
		seen[strings.ToLower(channel)] = true
		result = append(result, channel)
		if len(result) >= 8 {
			break
		}
	}
	if len(result) == 0 {
		return []string{"Application", "System"}
	}
	return result
}

func windowsEventQueryPayload(filter logQueryFilter, channels []string) (string, error) {
	payload, err := json.Marshal(windowsPowerShellQuery{
		LogNames:       channels,
		SinceMS:        filter.sinceMS,
		UntilMS:        filter.untilMS,
		Levels:         windowsLevelsForSeverities(filter.severities),
		SourceContains: filter.sourceContains,
		TextContains:   filter.textContains,
		MaxEntries:     filter.maxEntries,
		ScanBudget:     filter.scanBudget,
	})
	if err != nil {
		return "", err
	}
	return strings.Replace(windowsEventQueryScript, "__PAYLOAD__", base64.StdEncoding.EncodeToString(payload), 1), nil
}

func parseWindowsPowerShellLogOutput(data []byte) (windowsPowerShellOutput, error) {
	var output windowsPowerShellOutput
	if err := json.Unmarshal(data, &output); err != nil {
		return output, err
	}
	return output, nil
}

func cleanWindowsWarnings(warnings []string) []string {
	result := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		warning = cleanLogString(warning, 240)
		if warning != "" {
			result = append(result, warning)
		}
	}
	return result
}

func commandErrorMessage(stderr []byte, err error) string {
	message := strings.TrimSpace(string(stderr))
	if message == "" {
		message = err.Error()
	}
	return cleanLogString(message, 300)
}

func (q *PlatformQuerier) QueryLogs(ctx context.Context, request *agentv1.LogQueryRequest) *agentv1.LogQueryResult {
	filter := normalizeLogQueryFilter(request)
	channels := normalizeWindowsLogChannels(request.GetChannels())
	script, err := windowsEventQueryPayload(filter, channels)
	if err != nil {
		return failedLogQueryResult("preparar consulta de eventos: " + err.Error())
	}
	queryCtx, cancel := context.WithTimeout(ctx, windowsLogQueryTimeout)
	defer cancel()
	command := exec.CommandContext(queryCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	var stderr strings.Builder
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		if queryCtx.Err() != nil {
			return failedLogQueryResult("a consulta de eventos excedeu o tempo limite do agente")
		}
		return failedLogQueryResult("consultar Event Viewer: " + commandErrorMessage([]byte(stderr.String()), err))
	}
	parsed, err := parseWindowsPowerShellLogOutput(output)
	if err != nil {
		return failedLogQueryResult("interpretar resposta do Event Viewer: " + err.Error())
	}

	entries := make([]*agentv1.LogEntry, 0, len(parsed.Entries))
	for _, item := range parsed.Entries {
		entry := &agentv1.LogEntry{
			Channel:     cleanLogString(item.Channel, 160),
			Source:      cleanLogString(item.Source, 240),
			Severity:    normalizeWindowsEventLevel(item.Level),
			TimestampMs: item.TimestampMS,
			Message:     truncateLogMessage(item.Message),
			EventId:     fmt.Sprintf("%d", item.EventID),
			Category:    cleanLogString(item.Category, 160),
			Computer:    cleanLogString(item.Computer, 160),
			RecordId:    fmt.Sprintf("%d", item.RecordID),
			ProcessId:   fmt.Sprintf("%d", item.ProcessID),
		}
		if logEntryMatches(filter, entry) {
			entries = append(entries, entry)
		}
	}
	warnings := cleanWindowsWarnings(parsed.Errors)
	scanBudgetReached := len(parsed.BudgetChannels) > 0
	if scanBudgetReached {
		warnings = append(warnings, fmt.Sprintf("limite de varredura atingido em: %s", strings.Join(parsed.BudgetChannels, ", ")))
	}
	return finishLogEntries(entries, filter, parsed.ScannedEntries, scanBudgetReached, warnings)
}
