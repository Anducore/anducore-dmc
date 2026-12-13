// Package serverupdate concentra as operações locais de autoatualização do servidor.
package serverupdate

import (
	"runtime"
)

func Supported() bool {
	return runtime.GOOS == "windows" && runtime.GOARCH == "amd64"
}

func PortalPlatform() (string, string) {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		return "windows", "x64"
	}
	return runtime.GOOS, runtime.GOARCH
}
