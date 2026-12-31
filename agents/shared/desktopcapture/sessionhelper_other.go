//go:build !windows && !linux

package desktopcapture

// RunDesktopSessionHelper não se aplica fora de Windows/Linux — nunca é
// despachado nessas plataformas.
func RunDesktopSessionHelper(_ []string) int {
	return 2
}
