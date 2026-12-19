//go:build !windows && !linux

package desktopcapture

import (
	"fmt"
	"os"
)

func RunDesktopCaptureHelper(args []string) int {
	_ = args
	_, _ = fmt.Fprintln(os.Stderr, "captura de desktop não suportada nesta plataforma")
	return 1
}
