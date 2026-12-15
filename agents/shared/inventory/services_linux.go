//go:build linux

package inventory

import (
	"os/exec"
	"strings"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const maxLinuxServiceEntries = 300

// parseSystemctlServices interpreta a saída de
// `systemctl list-units --type=service --all --no-legend --plain`.
// Formato: UNIT LOAD ACTIVE SUB DESCRIPTION...
func parseSystemctlServices(output string) []*agentv1.ServiceInventory {
	services := make([]*agentv1.ServiceInventory, 0, 64)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		unit := strings.TrimSuffix(fields[0], ".service")
		active := fields[2]
		sub := fields[3]
		description := unit
		if len(fields) > 4 {
			description = strings.Join(fields[4:], " ")
		}
		services = append(services, &agentv1.ServiceInventory{
			Name:        unit,
			DisplayName: description,
			State:       linuxServiceState(active, sub),
			StartType:   "unknown",
		})
		if len(services) >= maxLinuxServiceEntries {
			break
		}
	}
	return services
}

func linuxServiceState(active, sub string) string {
	if active == "active" && sub == "running" {
		return "running"
	}
	if active == "active" {
		return sub
	}
	switch sub {
	case "failed":
		return "failed"
	case "dead":
		return "stopped"
	case "exited":
		return "exited"
	case "running":
		return "running"
	}
	if active == "inactive" {
		return "stopped"
	}
	return "unknown"
}

// collectLinuxServices enumera serviços systemd quando o systemctl está
// disponível. Sistemas sem systemd retornam lista vazia, e a interface informa
// a indisponibilidade em vez de simular dados.
func collectLinuxServices() []*agentv1.ServiceInventory {
	path, err := exec.LookPath("systemctl")
	if err != nil {
		return nil
	}
	output, err := exec.Command(path, "list-units", "--type=service", "--all", "--no-legend", "--plain", "--no-pager").Output()
	if err != nil {
		return nil
	}
	return parseSystemctlServices(string(output))
}
