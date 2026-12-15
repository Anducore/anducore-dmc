//go:build !linux

package serverupdate

func ConsumeLinuxUpdateResultFailure(_, _ string) (string, bool) {
	return "", false
}
