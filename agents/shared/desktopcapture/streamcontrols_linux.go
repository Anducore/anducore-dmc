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
	"time"
)

// Spawn dos helpers de controles de sessão no Linux — somente sessões X11
// (o servidor já filtra pelo mecanismo de streaming). Bloqueio de input e
// cortina rodam no próprio binário (desktop-session-helper) como o usuário
// da sessão; o áudio vem de parec/pacat capturando o monitor do sink —
// saída do sistema, nunca microfone.
//
// O bloqueio desacopla os dispositivos físicos escravos do master
// (xinput float/reattach): input sintético XTest — o que o agente injeta —
// continua fluindo pelo master, então o operador segue controlando.

func linuxSessionCommand(ctx context.Context, argv ...string) (*exec.Cmd, error) {
	session, err := findLinuxGraphicalSession(ctx)
	if err != nil {
		return nil, err
	}
	if session.Type != "x11" {
		return nil, fmt.Errorf("os controles de sessão local exigem sessão gráfica X11 (sessão atual: %s)", session.Type)
	}
	account, err := user.Lookup(session.Username)
	if err != nil {
		return nil, fmt.Errorf("localizar conta da sessão gráfica: %w", err)
	}
	uid, gid, err := linuxCaptureUserIDs(account)
	if err != nil {
		return nil, fmt.Errorf("identificar credenciais da sessão gráfica: %w", err)
	}
	environment, err := linuxCaptureSessionEnvironment(session, account)
	if err != nil {
		return nil, err
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("localizar o próprio executável do agente: %w", err)
	}
	args := append([]string{executable}, argv...)
	command := exec.CommandContext(ctx, args[0], args[1:]...)
	command.Env = environment
	command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid}}
	return command, nil
}

// spawnLinuxSessionHelper dispara um subcomando do próprio binário na sessão
// gráfica com pipes stdin/stdout/stderr.
func spawnLinuxSessionHelper(ctx context.Context, argv ...string) (*desktopStreamProcess, error) {
	command, err := linuxSessionCommand(ctx, argv...)
	if err != nil {
		return nil, err
	}
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("iniciar helper de sessão na sessão do usuário: %w", err)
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
	}, nil
}

func spawnInputBlockHelper(sessionSel string, timeoutSeconds int) (*desktopStreamProcess, error) {
	_ = sessionSel // seleção WTS não se aplica ao Linux — a sessão gráfica é única
	if timeoutSeconds <= 0 {
		timeoutSeconds = 300
	}
	if _, err := exec.LookPath("xinput"); err != nil {
		return nil, fmt.Errorf("o bloqueio de input exige a ferramenta xinput instalada no dispositivo")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return spawnLinuxSessionHelper(ctx, "desktop-session-helper", "block", strconv.Itoa(timeoutSeconds))
}

func spawnCurtainHelper(sessionSel string) (*desktopStreamProcess, error) {
	_ = sessionSel
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return spawnLinuxSessionHelper(ctx, "desktop-session-helper", "curtain")
}

// spawnAudioHelper procura um capturador de monitor do sink: parec
// (pulseaudio-utils / pipewire-pulse) ou pacat como apelido do mesmo
// protocolo. @DEFAULT_MONITOR@ pede explicitamente a saída — nunca o
// microfone — no formato do contrato (s16le mono 24 kHz).
func spawnAudioHelper(sessionSel string) (*desktopStreamProcess, error) {
	_ = sessionSel
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	recorder := ""
	for _, name := range []string{"parec", "pacat"} {
		if path, err := exec.LookPath(name); err == nil {
			recorder = path
			break
		}
	}
	if recorder == "" {
		return nil, fmt.Errorf("áudio remoto exige parec/pacat (pulseaudio-utils ou pipewire-pulse) no dispositivo")
	}
	session, err := findLinuxGraphicalSession(ctx)
	if err != nil {
		return nil, err
	}
	account, err := user.Lookup(session.Username)
	if err != nil {
		return nil, fmt.Errorf("localizar conta da sessão gráfica: %w", err)
	}
	uid, gid, err := linuxCaptureUserIDs(account)
	if err != nil {
		return nil, fmt.Errorf("identificar credenciais da sessão gráfica: %w", err)
	}
	environment, err := linuxCaptureSessionEnvironment(session, account)
	if err != nil {
		return nil, err
	}
	command := exec.CommandContext(ctx, recorder,
		"--device=@DEFAULT_MONITOR@", "--format=s16le", "--rate=24000", "--channels=1", "--latency-msec=120")
	command.Env = environment
	command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid}}
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("iniciar captura de áudio na sessão do usuário: %w", err)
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
	}, nil
}
