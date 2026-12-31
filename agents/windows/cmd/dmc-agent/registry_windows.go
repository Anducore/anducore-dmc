//go:build windows

package main

import (
	"github.com/anducore/anducore-dmc/agents/shared/agentcore"
	"golang.org/x/sys/windows/registry"
)

const agentRegistryKey = `SOFTWARE\Anducore\DMC\Agent`

func applyRegistryEnrollment(cfg *agentcore.Config) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, agentRegistryKey, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	if cfg.ServerURL == "" {
		if value, _, err := key.GetStringValue("ServerUrl"); err == nil {
			cfg.ServerURL = value
		}
	}
	if cfg.EnrollmentCode == "" {
		if value, _, err := key.GetStringValue("EnrollmentCode"); err == nil {
			cfg.EnrollmentCode = value
		}
	}
	if value, _, err := key.GetIntegerValue("AllowInsecureHTTP"); err == nil && value == 1 {
		cfg.AllowInsecureHTTP = true
	}
}

func clearRegistryEnrollment() {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, agentRegistryKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	_ = key.DeleteValue("EnrollmentCode")
}

// clearRegistryBootstrap remove a chave inteira de bootstrap do agente,
// incluindo ServerUrl e demais valores gravados pelo instalador. Usada na
// remoção de estado local quando o servidor revoga o dispositivo.
func clearRegistryBootstrap() {
	_ = registry.DeleteKey(registry.LOCAL_MACHINE, agentRegistryKey)
}
