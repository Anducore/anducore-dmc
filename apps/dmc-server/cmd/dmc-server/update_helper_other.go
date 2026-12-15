//go:build !linux

package main

import (
	"fmt"
	"os"
)

func runMaybeServerUpdateHelper(_, requestPath string) (bool, int) {
	if requestPath == "" {
		return false, 0
	}
	fmt.Fprintln(os.Stderr, "helper de atualização do servidor não é suportado nesta plataforma")
	return true, 2
}
