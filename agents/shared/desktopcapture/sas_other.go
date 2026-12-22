//go:build !windows

package desktopcapture

// invokeServiceSAS é específica de Windows (secure attention sequence);
// demais plataformas não têm o conceito equivalente neste caminho.
func invokeServiceSAS() {}
