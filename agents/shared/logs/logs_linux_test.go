//go:build linux

package logs

import (
	"strings"
	"testing"
)

func TestParseLinuxJournalLine(t *testing.T) {
	line := []byte(`{"PRIORITY":"3","__REALTIME_TIMESTAMP":"1797431059048399","SYSLOG_IDENTIFIER":"svc","_SYSTEMD_UNIT":"svc.service","_COMM":"svc","MESSAGE":"falha de teste","_HOSTNAME":"host","__CURSOR":"cursor","_PID":"42"}`)
	entry, aliases, err := parseLinuxJournalLine(line)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Severity != "error" || entry.TimestampMs != 1797431059048 || entry.Source != "svc" || entry.Category != "svc.service" {
		t.Fatalf("entrada incorreta: %#v", entry)
	}
	if entry.ProcessId != "42" || entry.RecordId != "cursor" || entry.Computer != "host" {
		t.Fatalf("metadados incorretos: %#v", entry)
	}
	if len(aliases) < 3 {
		t.Fatalf("aliases de fonte insuficientes: %#v", aliases)
	}
}

func TestParseLinuxJournalBinaryMessage(t *testing.T) {
	line := []byte(`{"PRIORITY":"6","__REALTIME_TIMESTAMP":"1000000","SYSLOG_IDENTIFIER":"svc","MESSAGE":[116,101,115,116,101]}`)
	entry, _, err := parseLinuxJournalLine(line)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Message != "teste" {
		t.Fatalf("mensagem binária não decodificada: %q", entry.Message)
	}
}

func TestLinuxJournalChannels(t *testing.T) {
	query, warnings := linuxJournalChannels([]string{"journal", "Application"})
	if !query || len(warnings) != 1 || !strings.Contains(warnings[0], "Application") {
		t.Fatalf("canais incorretos query=%v warnings=%#v", query, warnings)
	}
	query, _ = linuxJournalChannels([]string{"Application"})
	if query {
		t.Fatal("consulta ao journal não deveria ocorrer sem canal compatível")
	}
}
