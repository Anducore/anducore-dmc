//go:build windows

package desktopcapture

import (
	"context"
	"fmt"
)

func probePlatformCapabilities(ctx context.Context) (platformCapabilities, error) {
	_ = ctx
	return platformCapabilities{
		SessionType:      "windows",
		AvailableMethods: []string{"windows-gdi"},
	}, nil
}

func installPlatformCaptureTool(ctx context.Context, tool string) (bool, string, error) {
	_ = ctx
	return false, "", fmt.Errorf("%w: a captura Windows não depende de ferramentas externas; %s não se aplica", errPlatformUnsupported, tool)
}
