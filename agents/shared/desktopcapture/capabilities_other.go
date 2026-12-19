//go:build !windows && !linux

package desktopcapture

import (
	"context"
	"fmt"
)

func probePlatformCapabilities(ctx context.Context) (platformCapabilities, error) {
	_ = ctx
	return platformCapabilities{}, errPlatformUnsupported
}

func installPlatformCaptureTool(ctx context.Context, tool string) (bool, string, error) {
	_ = ctx
	_ = tool
	return false, "", fmt.Errorf("%w: instalação de ferramentas de captura indisponível nesta plataforma", errPlatformUnsupported)
}
