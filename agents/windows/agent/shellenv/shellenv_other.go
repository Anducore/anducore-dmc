//go:build !windows

package shellenv

// WithDesktopAppInstallerPath é um stub fora do Windows para manter o pacote compilável.
func WithDesktopAppInstallerPath(environment []string) []string {
	return environment
}
