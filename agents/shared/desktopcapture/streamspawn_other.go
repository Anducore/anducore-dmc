//go:build !windows && !linux

package desktopcapture

import (
	"context"
	"fmt"
)

func spawnDesktopStreamHelper(ctx context.Context, params streamParams, method string) (*desktopStreamProcess, string, error) {
	return nil, "", fmt.Errorf("streaming de desktop não é suportado nesta plataforma")
}
