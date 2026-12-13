//go:build !windows

package serverupdate

import "errors"

func StartInstaller(_, _ string) error {
	return errors.New("autoatualização do servidor ainda não é suportada nesta plataforma")
}
