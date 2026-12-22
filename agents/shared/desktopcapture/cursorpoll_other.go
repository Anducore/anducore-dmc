//go:build !windows

package desktopcapture

import (
	"context"
)

// runCursorPoller fora de Windows é no-op nesta etapa: o canal de cursor
// cobre inicialmente o pipeline DXGI/H.264 de Windows, onde a duplicação não
// inclui o cursor na imagem. Linux/macOS entram quando seus backends de
// captura contínua forem implementados.
func runCursorPoller(ctx context.Context, streamID string, monitorSelection string, sink DesktopStreamSink) {
}
