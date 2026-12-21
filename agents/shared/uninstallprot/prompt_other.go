//go:build !windows && !linux

package uninstallprot

import "errors"

func promptUninstallPassword(state State) (bool, error) {
	return false, errors.New("proteção de desinstalação ativa e esta plataforma não possui prompt interativo; use a variável de ambiente DMC_UNINSTALL_PASSWORD")
}
