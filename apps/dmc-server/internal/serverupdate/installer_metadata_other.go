//go:build !linux

package serverupdate

import "github.com/anducore/anducore-dmc/packages/updatemeta"

func WriteInstallerMetadata(_ string, _ updatemeta.Manifest) error {
	return nil
}
