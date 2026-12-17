//go:build !windows

package main

import (
	"os"
	"runtime"
)

// serviceRestartSupported indica se o processo executa sob systemd no Linux,
// cuja unidade do servidor usa Restart=always: basta o processo encerrar
// para ser religado pelo gerenciador de serviços.
func serviceRestartSupported() bool {
	return runtime.GOOS == "linux" && os.Getenv("INVOCATION_ID") != ""
}

// prepareServiceRestart não exige ação externa no Linux: o systemd religa o
// serviço automaticamente quando o processo termina.
func prepareServiceRestart() error {
	return nil
}
