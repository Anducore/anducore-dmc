//go:build windows

package inventory

import (
	"sort"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func windowsServiceState(state svc.State) string {
	switch state {
	case svc.Running:
		return "running"
	case svc.Stopped:
		return "stopped"
	case svc.Paused:
		return "paused"
	case svc.StartPending, svc.ContinuePending:
		return "starting"
	case svc.StopPending, svc.PausePending:
		return "stopping"
	default:
		return "unknown"
	}
}

func windowsStartType(startType uint32) string {
	switch startType {
	case windows.SERVICE_AUTO_START:
		return "automatic"
	case windows.SERVICE_BOOT_START, windows.SERVICE_SYSTEM_START:
		return "system"
	case windows.SERVICE_DEMAND_START:
		return "manual"
	case windows.SERVICE_DISABLED:
		return "disabled"
	default:
		return "unknown"
	}
}

const maxServiceEntries = 300

// collectWindowsServices enumera serviços do Gerenciador de Controle de
// Serviços com estado atual e tipo de inicialização, limitado às primeiras
// entradas ordenadas por nome para preservar o tamanho do inventário.
func collectWindowsServices() []*agentv1.ServiceInventory {
	manager, err := mgr.Connect()
	if err != nil {
		return nil
	}
	defer manager.Disconnect()

	names, err := manager.ListServices()
	if err != nil {
		return nil
	}
	sort.Strings(names)
	if len(names) > maxServiceEntries {
		names = names[:maxServiceEntries]
	}

	services := make([]*agentv1.ServiceInventory, 0, len(names))
	for _, name := range names {
		service, err := manager.OpenService(name)
		if err != nil {
			continue
		}
		status, statusErr := service.Query()
		config, configErr := service.Config()
		displayName := config.DisplayName
		service.Close()
		if statusErr != nil {
			continue
		}
		if displayName == "" {
			displayName = name
		}
		startType := "unknown"
		if configErr == nil {
			startType = windowsStartType(config.StartType)
		}
		services = append(services, &agentv1.ServiceInventory{
			Name:        name,
			DisplayName: displayName,
			State:       windowsServiceState(status.State),
			StartType:   startType,
		})
	}
	return services
}
