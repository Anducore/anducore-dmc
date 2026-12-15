//go:build windows

package agentcore

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func finalizeTemporaryFile(tempPath, targetPath string, collisionStrategy string) (string, error) {
	from, err := windows.UTF16PtrFromString(tempPath)
	if err != nil {
		return "", err
	}
	move := func(candidate string) error {
		to, err := windows.UTF16PtrFromString(candidate)
		if err != nil {
			return err
		}
		flags := uint32(windows.MOVEFILE_WRITE_THROUGH)
		if collisionStrategy == "overwrite" {
			flags |= windows.MOVEFILE_REPLACE_EXISTING
		}
		return windows.MoveFileEx(from, to, flags)
	}
	if collisionStrategy == "overwrite" {
		return targetPath, move(targetPath)
	}
	maxCandidates := 1
	if collisionStrategy == "rename" {
		maxCandidates = 1000
	}
	for index := 0; index < maxCandidates; index++ {
		candidate := collisionCandidatePath(targetPath, index)
		if collisionStrategy == "rename" {
			if _, statErr := os.Lstat(candidate); statErr == nil {
				continue
			}
		}
		err := move(candidate)
		if err == nil {
			return candidate, nil
		}
		exists := errors.Is(err, windows.ERROR_FILE_EXISTS) || errors.Is(err, windows.ERROR_ALREADY_EXISTS)
		if collisionStrategy != "rename" || !exists {
			return "", err
		}
	}
	return "", windows.ERROR_FILE_EXISTS
}
