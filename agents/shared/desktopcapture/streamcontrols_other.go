//go:build !windows && !linux

package desktopcapture

import "fmt"

// Stubs de controles de sessão para plataformas ainda não cobertas — as
// chamadas recusam explicitamente e o efeito nunca se aplica.

func spawnInputBlockHelper(_ string, _ int) (*desktopStreamProcess, error) {
	return nil, fmt.Errorf("bloqueio de input local não está disponível nesta plataforma")
}

func spawnCurtainHelper(_ string) (*desktopStreamProcess, error) {
	return nil, fmt.Errorf("cortina de privacidade não está disponível nesta plataforma")
}

func spawnAudioHelper(_ string) (*desktopStreamProcess, error) {
	return nil, fmt.Errorf("áudio remoto não está disponível nesta plataforma")
}
