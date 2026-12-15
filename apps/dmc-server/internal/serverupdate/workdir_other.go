//go:build !linux

package serverupdate

func UpdateWorkDir(fallback string) string {
	return fallback
}
