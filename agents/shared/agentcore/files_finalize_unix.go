//go:build !windows

package agentcore

import "os"

func finalizeTemporaryFile(tempPath, targetPath string, overwrite bool) error {
	if overwrite {
		return os.Rename(tempPath, targetPath)
	}
	if err := os.Link(tempPath, targetPath); err != nil {
		return err
	}
	return os.Remove(tempPath)
}
