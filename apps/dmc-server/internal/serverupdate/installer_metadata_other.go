//go:build !linux

package serverupdate

import "github.com/superard/anducore-dmc/packages/updatemeta"

func WriteInstallerMetadata(_ string, _ updatemeta.Manifest) error {
	return nil
}
