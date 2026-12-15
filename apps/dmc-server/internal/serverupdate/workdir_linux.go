//go:build linux

package serverupdate

func UpdateWorkDir(_ string) string {
	return linuxUpdateStateDir
}
