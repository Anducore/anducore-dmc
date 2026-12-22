//go:build !windows

package desktopcapture

// Injeção de input remoto existe somente em Windows nesta etapa — o console
// só oferece o controle para dispositivos Windows e o servidor recusa o
// resto como defesa em profundidade.
func injectStreamInput(_ *streamInputEvent) {}
