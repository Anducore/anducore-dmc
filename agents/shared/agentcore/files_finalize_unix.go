//go:build !windows

package agentcore

import "os"

func finalizeTemporaryFile(tempPath, targetPath string, collisionStrategy string) (string, error) {
	if collisionStrategy == "overwrite" {
		return targetPath, os.Rename(tempPath, targetPath)
	}
	maxCandidates := 1
	if collisionStrategy == "rename" {
		maxCandidates = 1000
	}
	for index := 0; index < maxCandidates; index++ {
		candidate := collisionCandidatePath(targetPath, index)
		if err := os.Link(tempPath, candidate); err != nil {
			if collisionStrategy == "rename" && os.IsExist(err) {
				continue
			}
			return "", err
		}
		return candidate, os.Remove(tempPath)
	}
	return "", os.ErrExist
}
