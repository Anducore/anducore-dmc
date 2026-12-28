//go:build !windows && !linux

package desktopcapture

// Injeção de input remoto existe somente em Windows e X11/Linux nesta etapa
// — demais plataformas descartam os eventos e o servidor nunca oferece o
// controle para elas como defesa em profundidade.
func injectStreamInput(_ *streamInputEvent) {}
