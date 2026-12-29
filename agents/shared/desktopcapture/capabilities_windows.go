//go:build windows

package desktopcapture

import (
	"context"
	"fmt"
)

func probePlatformCapabilities(ctx context.Context) (platformCapabilities, error) {
	_ = ctx
	sessions, err := enumerateWindowsCaptureSessions()
	if err != nil {
		return platformCapabilities{}, fmt.Errorf("não foi possível enumerar sessões interativas: %w", err)
	}
	// A mesma política de seleção da captura decide se existe sessão
	// capturável agora — console físico (inclusive pré-logon) ou sessão
	// interativa ativa/conectada. Hosts sem nenhuma (headless real)
	// reportam "none" para que o console oculte o recurso.
	if _, err := chooseWindowsCaptureSession(sessions, activeConsoleSessionID(), ""); err != nil {
		return platformCapabilities{SessionType: "none", AvailableMethods: []string{}}, nil
	}
	return platformCapabilities{
		SessionType:      "windows",
		AvailableMethods: []string{"windows-gdi"},
	}, nil
}

func installPlatformCaptureTool(ctx context.Context, tool string) (bool, string, error) {
	_ = ctx
	return false, "", fmt.Errorf("%w: a captura Windows não depende de ferramentas externas; %s não se aplica", errPlatformUnsupported, tool)
}
