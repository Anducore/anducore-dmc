//go:build !windows

package desktopcapture

import (
	"context"
	"fmt"
)

// spawnDesktopStreamH264Helper existe somente em Windows nesta etapa (Media
// Foundation, ADR 0004). A recusa explícita preserva a honestidade de
// plataforma: o console cai para jpeg-tiles quando o agente rejeita o codec.
func spawnDesktopStreamH264Helper(_ context.Context, _ streamParams) (*desktopStreamProcess, error) {
	return nil, fmt.Errorf("o codec h264 de streaming está disponível somente em agentes Windows nesta etapa")
}
