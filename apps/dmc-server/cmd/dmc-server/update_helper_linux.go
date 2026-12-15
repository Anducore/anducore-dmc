//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/config"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/serverupdate"
)

func runMaybeServerUpdateHelper(configPath, requestPath string) (bool, int) {
	if requestPath == "" {
		return false, 0
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "o helper de atualização do servidor precisa executar como root pelo systemd")
		return true, 2
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuração inválida para helper de atualização: %v\n", err)
		return true, 1
	}
	if cfg.UpdatePublicKey == "" {
		cfg.UpdatePublicKey = updatePublicKey
	}
	if err := serverupdate.RunLinuxUpdateHelper(requestPath, cfg.UpdatePublicKey, version, os.Stdout); err != nil {
		if errors.Is(err, serverupdate.ErrNoLinuxUpdateRequest) {
			return true, 0
		}
		fmt.Fprintf(os.Stderr, "helper de atualização do servidor falhou: %v\n", err)
		return true, 1
	}
	return true, 0
}
