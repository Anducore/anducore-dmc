//go:build !windows

package serverupdate

import "os"

func SecurePrivateDirectory(path string) error {
	return os.Chmod(path, 0o700)
}
