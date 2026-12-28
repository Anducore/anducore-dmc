//go:build linux

package desktopcapture

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"syscall"
)

// spawnDesktopStreamHelper localiza a sessão gráfica, escolhe o modo de
// captura conforme o tipo da sessão e o método solicitado, e dispara o
// próprio binário do agente como helper contínuo com as credenciais e o
// ambiente do usuário da sessão — nunca como root.
func spawnDesktopStreamHelper(ctx context.Context, params streamParams, method string) (*desktopStreamProcess, string, error) {
	session, err := findLinuxGraphicalSession(ctx)
	if err != nil {
		return nil, "", err
	}
	if session.LockedHint {
		return nil, "", fmt.Errorf("a sessão gráfica está bloqueada; o streaming só pode iniciar após o desbloqueio local")
	}

	mode := ""
	mechanism := ""
	switch session.Type {
	case "x11":
		mode = "x11"
		mechanism = "linux_x11_stream_helper"
	case "wayland":
		// Streaming contínuo em Wayland não está disponível nesta etapa: a
		// captura degradada pela API Screenshot do portal XDG foi removida na
		// 0.4.1 porque o uso contínuo derrubava o xdg-desktop-portal-gnome
		// com segfault (bug upstream Ubuntu #2125128). A captura estática por
		// portal permanece disponível. O streaming Wayland aguarda a
		// implementação PipeWire/RemoteDesktop prevista no roadmap.
		return nil, "", fmt.Errorf("streaming contínuo em sessões Wayland não está disponível nesta etapa; a captura estática de tela permanece disponível")
	default:
		return nil, "", fmt.Errorf("sessão gráfica do tipo %s não é suportada pelo streaming", session.Type)
	}
	if method != "" && method != "auto" {
		switch method {
		case "native-x11":
			if session.Type != "x11" {
				return nil, "", fmt.Errorf("o método native-x11 não é aplicável à sessão %s deste dispositivo", session.Type)
			}
			mode = "x11"
			mechanism = "linux_x11_stream_helper"
		default:
			return nil, "", fmt.Errorf("o método de streaming %s não é suportado nesta etapa", method)
		}
	}

	account, err := user.Lookup(session.Username)
	if err != nil {
		return nil, "", fmt.Errorf("localizar conta da sessão gráfica: %w", err)
	}
	uid, gid, err := linuxCaptureUserIDs(account)
	if err != nil {
		return nil, "", fmt.Errorf("identificar credenciais da sessão gráfica: %w", err)
	}
	environment, err := linuxCaptureSessionEnvironment(session, account)
	if err != nil {
		return nil, "", err
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, "", fmt.Errorf("localizar o próprio executável do agente: %w", err)
	}
	if stat, err := os.Stat(executable); err != nil || stat.IsDir() {
		return nil, "", fmt.Errorf("executável do agente não encontrado para o streaming")
	}

	command := exec.Command(executable, "desktop-stream-helper", mode,
		strconv.Itoa(params.FPS), strconv.Itoa(params.Quality), strconv.Itoa(params.MaxWidth), strconv.Itoa(params.MaxHeight), encodeStreamMonitorArg(params.Monitor))
	command.Env = environment
	command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid}}

	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, "", fmt.Errorf("preparar controle do helper de streaming: %w", err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, "", fmt.Errorf("preparar leitura de frames do helper: %w", err)
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		return nil, "", fmt.Errorf("preparar diagnóstico do helper: %w", err)
	}
	if err := command.Start(); err != nil {
		return nil, "", fmt.Errorf("iniciar helper de streaming na sessão do usuário: %w", err)
	}
	return &desktopStreamProcess{
		Stdin: stdin, Stdout: stdout, Stderr: stderr,
		Kill: func() error {
			if command.Process == nil {
				return nil
			}
			return command.Process.Kill()
		},
		Wait: func() error { return command.Wait() },
	}, mechanism, nil
}
