// Package serverupdate concentra as operações locais de autoatualização do servidor.
package serverupdate

import (
	"runtime"
)

func Supported() bool {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		return true
	}
	return runtime.GOOS == "linux" && (runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64")
}

func PortalPlatform() (string, string) {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		return "windows", "x64"
	}
	return runtime.GOOS, runtime.GOARCH
}
