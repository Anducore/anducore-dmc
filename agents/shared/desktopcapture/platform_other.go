//go:build !windows && !linux

package desktopcapture

import (
	"context"
	"fmt"
)

func capturePlatformDesktop(ctx context.Context, request normalizedCaptureRequest) (platformCapture, error) {
	return platformCapture{}, fmt.Errorf("%w nesta plataforma", errPlatformUnsupported)
}
