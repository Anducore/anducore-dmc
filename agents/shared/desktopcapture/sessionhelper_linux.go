//go:build linux

package desktopcapture

// Helper de controles de sessão no Linux/X11: processo que vive na sessão
// gráfica do usuário e aplica bloqueio temporário de input físico (xinput
// float/reattach dos dispositivos escravos) e cortina opaca de privacidade
// (janela override-redirect cobrindo a raiz). Failsafes do bloqueio:
// deadline interno, EOF do stdin, morte do processo — reforçados por um
// script de recuperação executado por um dormidor destacado, que devolve os
// dispositivos ao master mesmo se o helper for morto à força.

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/xgb"
	"github.com/BurntSushi/xgb/xproto"
)

// detachSysProcAttr roda o dormidor de recuperação em sessão própria para
// sobreviver à morte violenta do helper.
func detachSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

// RunDesktopSessionHelper despacha os modos do subcomando
// desktop-session-helper: "block <timeout_seconds>" e "curtain".
func RunDesktopSessionHelper(args []string) int {
	if len(args) == 0 {
		return 2
	}
	switch args[0] {
	case "block":
		timeout := 300
		if len(args) > 1 {
			if parsed, err := strconv.Atoi(args[1]); err == nil && parsed > 0 {
				timeout = parsed
			}
		}
		return runSessionInputBlockX11(timeout)
	case "curtain":
		return runSessionCurtainX11()
	default:
		return 2
	}
}

// slaveDevice descreve um dispositivo físico escravo e seu master, lido do
// "xinput list" — o número entre parênteses é o id do master para reattach.
type slaveDevice struct {
	ID       int
	MasterID int
}

// enumerateSlaveDevices interpreta `xinput list`: linhas de escravos têm o
// formato "↳ nome id=N [slave pointer (M)]". Escravos já flutuantes não
// aparecem sob um master e são ignorados.
func enumerateSlaveDevices(output string) []slaveDevice {
	devices := []slaveDevice{}
	for _, line := range strings.Split(output, "\n") {
		idIndex := strings.Index(line, "id=")
		marker := strings.Index(line, "[slave")
		if idIndex < 0 || marker < 0 {
			continue
		}
		id, err := strconv.Atoi(strings.Fields(line[idIndex+3:])[0])
		if err != nil {
			continue
		}
		open := strings.Index(line, "(")
		close := strings.Index(line, ")")
		if open < 0 || close < 0 || close <= open+1 {
			continue
		}
		master, err := strconv.Atoi(line[open+1 : close])
		if err != nil {
			continue
		}
		devices = append(devices, slaveDevice{ID: id, MasterID: master})
	}
	return devices
}

// runSessionInputBlockX11 desacopla os dispositivos físicos do master pelo
// timeout pedido e devolve-os ao sair. O script de recuperação + dormidor
// destacado cobrem a morte violenta do helper.
func runSessionInputBlockX11(timeoutSeconds int) int {
	xinputPath, err := exec.LookPath("xinput")
	if err != nil {
		fmt.Fprintln(os.Stderr, "block: xinput não encontrado")
		return 3
	}
	listing, err := exec.Command(xinputPath, "list").Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "block: xinput list falhou: %v\n", err)
		return 3
	}
	devices := enumerateSlaveDevices(string(listing))
	if len(devices) == 0 {
		fmt.Fprintln(os.Stderr, "block: nenhum dispositivo físico escravo encontrado")
		return 3
	}
	for _, device := range devices {
		if out, err := exec.Command(xinputPath, "float", strconv.Itoa(device.ID)).CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "block: xinput float %d falhou: %v (%s)\n", device.ID, err, strings.TrimSpace(string(out)))
		}
	}

	// Script de recuperação: executado por um dormidor destacado um pouco
	// depois do deadline — reattach incondicional mesmo se este processo for
	// morto. O próprio script se autodestrói; na saída normal o helper
	// reattacha e remove o arquivo antes do prazo, tornando o dormidor no-op.
	recoveryPath := filepath.Join(os.TempDir(), fmt.Sprintf("dmc-input-recovery-%d.sh", os.Getpid()))
	var script strings.Builder
	script.WriteString("#!/bin/sh\n")
	for _, device := range devices {
		fmt.Fprintf(&script, "%s reattach %d %d 2>/dev/null\n", xinputPath, device.ID, device.MasterID)
	}
	script.WriteString("rm -f \"$0\"\n")
	if err := os.WriteFile(recoveryPath, []byte(script.String()), 0o700); err == nil {
		watchdog := exec.Command("sh", "-c",
			fmt.Sprintf("sleep %d; [ -f %s ] && sh %s", timeoutSeconds+20, recoveryPath, recoveryPath))
		watchdog.SysProcAttr = detachSysProcAttr()
		_ = watchdog.Start()
	}

	reattach := func() {
		for _, device := range devices {
			_ = exec.Command(xinputPath, "reattach", strconv.Itoa(device.ID), strconv.Itoa(device.MasterID)).Run()
		}
		_ = os.Remove(recoveryPath)
	}
	defer reattach()

	deadline := time.After(time.Duration(timeoutSeconds) * time.Second)
	scanner := bufio.NewScanner(os.Stdin)
	control := make(chan sessionHelperControlMessage, 4)
	go func() {
		defer close(control)
		for scanner.Scan() {
			var message sessionHelperControlMessage
			if decodeSessionHelperLine(scanner.Bytes(), &message) {
				control <- message
			}
		}
	}()
	for {
		select {
		case <-deadline:
			return 0
		case message, open := <-control:
			if !open || message.Stop {
				return 0
			}
			if message.TimeoutSeconds > 0 {
				deadline = time.After(time.Duration(message.TimeoutSeconds) * time.Second)
			}
		}
	}
}

// runSessionCurtainX11 ergue uma janela override-redirect cobrindo a janela
// raiz inteira (todos os monitores do screen X). stdin EOF ou {"stop":true}
// derrubam; a morte do processo destrói a janela.
func runSessionCurtainX11() int {
	conn, err := xgb.NewConn()
	if err != nil {
		fmt.Fprintf(os.Stderr, "curtain: conectar no servidor X: %v\n", err)
		return 3
	}
	defer conn.Close()
	setup := xproto.Setup(conn)
	if setup == nil || len(setup.Roots) == 0 {
		fmt.Fprintln(os.Stderr, "curtain: servidor X sem telas")
		return 3
	}
	screen := setup.Roots[0]
	geom, err := xproto.GetGeometry(conn, xproto.Drawable(screen.Root)).Reply()
	if err != nil || geom.Width == 0 || geom.Height == 0 {
		fmt.Fprintln(os.Stderr, "curtain: geometria da raiz indisponível")
		return 3
	}

	window, err := xproto.NewWindowId(conn)
	if err != nil {
		return 3
	}
	// override_redirect=1 + evento Exposure para repintar sobre janelas que
	// insistam em subir acima; back_pixel preto — sem conteúdo capturado: a
	// captura X11 lê a raiz composta, onde a cortina cobre tudo. Para não
	// tapar o feed do operador a cortina deveria ser excluída — o protocolo
	// X11 não oferece SetWindowDisplayAffinity; a degradação honesta aqui é
	// mostrar a cortina também ao operador remoto (documentado no roadmap).
	_ = xproto.CreateWindowChecked(conn, screen.RootDepth, window, screen.Root,
		0, 0, geom.Width, geom.Height, 0,
		xproto.WindowClassInputOutput, screen.RootVisual,
		xproto.CwBackPixel|xproto.CwOverrideRedirect|xproto.CwEventMask,
		[]uint32{0x000000, 1, xproto.EventMaskExposure}).Check()
	_ = xproto.MapWindowChecked(conn, window).Check()

	// Texto central com a fonte fixa do servidor X — se a fonte faltar a
	// cortina segue opaca sem texto.
	gc, _ := xproto.NewGcontextId(conn)
	font, _ := xproto.NewFontId(conn)
	haveText := false
	if gc != 0 && font != 0 {
		if err := xproto.OpenFontChecked(conn, font, uint16(len("fixed")), "fixed").Check(); err == nil {
			if err := xproto.CreateGCChecked(conn, gc, xproto.Drawable(window),
				xproto.GcForeground|xproto.GcFont|xproto.GcGraphicsExposures,
				[]uint32{0xE8E8E8, uint32(font), 0}).Check(); err == nil {
				haveText = true
			}
		}
	}
	paintText := func() {
		if !haveText {
			return
		}
		label := "Sessão remota em andamento"
		x := int(geom.Width)/2 - len(label)*3
		y := int(geom.Height) / 2
		_ = xproto.ImageText8(conn, byte(len(label)), xproto.Drawable(window), gc, int16(x), int16(y), label).Check()
	}
	paintText()

	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			var message sessionHelperControlMessage
			if decodeSessionHelperLine(scanner.Bytes(), &message) && message.Stop {
				os.Exit(0)
			}
		}
		os.Exit(0) // EOF: serviço foi embora
	}()

	for {
		event, err := conn.WaitForEvent()
		if err != nil || event == nil {
			return 0
		}
		if _, ok := event.(xproto.ExposeEvent); ok {
			paintText()
		}
	}
}
