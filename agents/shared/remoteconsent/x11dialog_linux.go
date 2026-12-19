//go:build linux

package remoteconsent

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/xgb"
	"github.com/BurntSushi/xgb/xproto"
)

// Dialogo de consentimento local implementado diretamente sobre o protocolo
// X11, sem nenhuma dependencia de ferramentas externas (zenity/kdialog) ou
// bibliotecas graficas no dispositivo. Funciona em sessoes X11 e tambem em
// sessoes Wayland atraves do Xwayland, presente por padrao nas distribuicoes
// com ambiente grafico. O texto usa fontes core X11 em Latin-1, que cobre os
// acentos do portugues; caracteres fora de Latin-1 viram '?'.

const (
	x11DialogWindowWidth  = 600
	x11DialogMargin       = 24
	x11DialogButtonHeight = 36
	x11DialogButtonWidth  = 130
	x11DialogLineHeight   = 18
	x11DialogMaxChars     = 64
)

func latin1Bytes(text string) string {
	runes := []rune(text)
	out := make([]byte, 0, len(runes))
	for _, r := range runes {
		if r < 256 {
			out = append(out, byte(r))
		} else {
			out = append(out, '?')
		}
	}
	return string(out)
}

func wrapDialogText(text string, maxChars int) []string {
	lines := make([]string, 0, 16)
	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		current := words[0]
		for _, word := range words[1:] {
			if len([]rune(current))+1+len([]rune(word)) > maxChars {
				lines = append(lines, current)
				current = word
			} else {
				current += " " + word
			}
		}
		lines = append(lines, current)
	}
	return lines
}

func xauthorityCandidates() []string {
	candidates := make([]string, 0, 8)
	seen := map[string]bool{}
	add := func(path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		if stat, err := os.Stat(path); err == nil && !stat.IsDir() {
			candidates = append(candidates, path)
		}
	}
	add(os.Getenv("XAUTHORITY"))
	home, _ := os.UserHomeDir()
	add(filepath.Join(home, ".Xauthority"))
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		if account, err := user.Current(); err == nil {
			if uid, err := strconv.Atoi(account.Uid); err == nil {
				runtimeDir = filepath.Join("/run/user", strconv.Itoa(uid))
			}
		}
	}
	if runtimeDir != "" {
		if matches, err := filepath.Glob(filepath.Join(runtimeDir, ".mutter-Xwaylandauth.*")); err == nil {
			for _, match := range matches {
				add(match)
			}
		}
		add(filepath.Join(runtimeDir, "gdm", "Xauthority"))
		add(filepath.Join(runtimeDir, ".Xauthority"))
	}
	return candidates
}

func xdisplayCandidates() []string {
	displays := make([]string, 0, 5)
	seen := map[string]bool{}
	add := func(display string) {
		display = strings.TrimSpace(display)
		if display == "" || seen[display] {
			return
		}
		seen[display] = true
		displays = append(displays, display)
	}
	add(os.Getenv("DISPLAY"))
	if entries, err := os.ReadDir("/tmp/.X11-unix"); err == nil {
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, "X") {
				if number, err := strconv.Atoi(strings.TrimPrefix(name, "X")); err == nil && number >= 0 && number < 16 {
					add(":" + strconv.Itoa(number))
				}
			}
		}
	}
	for _, fallback := range []string{":0", ":1"} {
		add(fallback)
	}
	return displays
}

// connectSessionX tenta combinacoes de display e cookie Xauthority ate
// conseguir uma conexao autenticada. Necessario porque sessoes Wayland usam
// um cookie Xauthority especifico do Xwayland que nem sempre esta no caminho
// tradicional ~/.Xauthority.
func connectSessionX() (*xgb.Conn, error) {
	original := os.Getenv("XAUTHORITY")
	defer os.Setenv("XAUTHORITY", original) //nolint:errcheck
	attempts := 0
	candidates := append(xauthorityCandidates(), "")
	for _, display := range xdisplayCandidates() {
		for _, authority := range candidates {
			if attempts > 24 {
				return nil, fmt.Errorf("limite de tentativas de conexao X11 excedido")
			}
			attempts++
			os.Setenv("XAUTHORITY", authority) //nolint:errcheck
			conn, err := xgb.NewConnDisplay(display)
			if err == nil {
				return conn, nil
			}
		}
	}
	return nil, fmt.Errorf("nao foi possivel conectar ao servidor X da sessao grafica")
}

type x11Button struct {
	rect  xproto.Rectangle
	label string
	id    int
}

type x11Dialog struct {
	conn       *xgb.Conn
	window     xproto.Window
	gc         xproto.Gcontext
	font       xproto.Font
	fontAscent uint16
	width      int
	height     int
	textLines  []string
	buttons    []x11Button
	consent    bool
}

func internAtom(conn *xgb.Conn, name string) (xproto.Atom, error) {
	reply, err := xproto.InternAtom(conn, true, uint16(len(name)), name).Reply()
	if err != nil {
		return 0, err
	}
	return reply.Atom, nil
}

func openDialogFont(conn *xgb.Conn) (xproto.Font, uint16, error) {
	for _, name := range []string{"9x15", "fixed"} {
		font, err := xproto.NewFontId(conn)
		if err != nil {
			continue
		}
		if err := xproto.OpenFontChecked(conn, font, uint16(len(name)), name).Check(); err != nil {
			continue
		}
		ascent := uint16(11)
		if info, err := xproto.QueryFont(conn, xproto.Fontable(font)).Reply(); err == nil && info != nil {
			if info.FontAscent > 0 {
				ascent = uint16(info.FontAscent)
			}
		}
		return font, ascent, nil
	}
	return 0, 0, fmt.Errorf("nenhuma fonte core X11 utilizavel no servidor X")
}

func newX11Dialog(conn *xgb.Conn, text string, consent bool) (*x11Dialog, error) {
	setup := xproto.Setup(conn)
	if setup == nil || len(setup.Roots) == 0 {
		return nil, fmt.Errorf("servidor X nao expoe telas utilizaveis")
	}
	screen := setup.Roots[0]
	font, fontAscent, err := openDialogFont(conn)
	if err != nil {
		return nil, err
	}
	lines := wrapDialogText(text, x11DialogMaxChars)
	maxLines := 16
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = trimRunes(lines[maxLines-1], x11DialogMaxChars-1) + "…"
	}
	textHeight := len(lines)*x11DialogLineHeight + 40
	height := 96 + textHeight + x11DialogButtonHeight + 56
	width := x11DialogWindowWidth
	window, err := xproto.NewWindowId(conn)
	if err != nil {
		return nil, err
	}
	posX := int16((int(screen.WidthInPixels) - width) / 2)
	posY := int16((int(screen.HeightInPixels) - height) / 3)
	if posX < 0 {
		posX = 0
	}
	if posY < 0 {
		posY = 0
	}
	eventMask := uint32(xproto.EventMaskExposure | xproto.EventMaskButtonPress | xproto.EventMaskKeyPress | xproto.EventMaskStructureNotify)
	if err := xproto.CreateWindowChecked(conn, screen.RootDepth, window, screen.Root,
		posX, posY, uint16(width), uint16(height), 1,
		xproto.WindowClassInputOutput, screen.RootVisual,
		xproto.CwBackPixel|xproto.CwEventMask,
		[]uint32{screen.WhitePixel, eventMask}).Check(); err != nil {
		return nil, fmt.Errorf("criar janela do dialogo: %w", err)
	}
	gc, err := xproto.NewGcontextId(conn)
	if err != nil {
		return nil, err
	}
	if err := xproto.CreateGCChecked(conn, gc, xproto.Drawable(window),
		xproto.GcForeground|xproto.GcBackground|xproto.GcFont,
		[]uint32{screen.BlackPixel, screen.WhitePixel, uint32(font)}).Check(); err != nil {
		return nil, fmt.Errorf("criar contexto grafico do dialogo: %w", err)
	}

	dialog := &x11Dialog{
		conn: conn, window: window, gc: gc, font: font, fontAscent: fontAscent,
		width: width, height: height, textLines: lines, consent: consent,
	}

	title := "Anducore DMC — acesso remoto"
	if consent {
		title = "Anducore DMC — autorizar acesso remoto?"
	}
	xproto.ChangeProperty(conn, xproto.PropModeReplace, window, xproto.AtomWmName, xproto.AtomString, 8, uint32(len(title)), []byte(title))
	if wmName, err := internAtom(conn, "_NET_WM_NAME"); err == nil {
		if utf8, err := internAtom(conn, "UTF8_STRING"); err == nil {
			xproto.ChangeProperty(conn, xproto.PropModeReplace, window, wmName, utf8, 8, uint32(len(title)), []byte(title))
		}
	}
	if netState, err := internAtom(conn, "_NET_WM_STATE"); err == nil {
		if above, err := internAtom(conn, "_NET_WM_STATE_ABOVE"); err == nil {
			xproto.ChangeProperty(conn, xproto.PropModeReplace, window, netState, xproto.AtomAtom, 32, 1, []byte{byte(above), byte(above >> 8), byte(above >> 16), byte(above >> 24)})
		}
	}

	// Botoes ancorados na parte inferior.
	buttonY := int16(height - x11DialogButtonHeight - 16)
	if consent {
		approveX := int16(width/2 - x11DialogButtonWidth - 12)
		denyX := int16(width/2 + 12)
		dialog.buttons = []x11Button{
			{rect: xproto.Rectangle{X: approveX, Y: buttonY, Width: x11DialogButtonWidth, Height: x11DialogButtonHeight}, label: "Permitir", id: 1},
			{rect: xproto.Rectangle{X: denyX, Y: buttonY, Width: x11DialogButtonWidth, Height: x11DialogButtonHeight}, label: "Negar", id: 2},
		}
	} else {
		okX := int16((width - x11DialogButtonWidth) / 2)
		dialog.buttons = []x11Button{
			{rect: xproto.Rectangle{X: okX, Y: buttonY, Width: x11DialogButtonWidth, Height: x11DialogButtonHeight}, label: "OK", id: 2},
		}
	}
	return dialog, nil
}

func (d *x11Dialog) drawTextLine(x, y int16, text string) {
	xproto.ImageText8(d.conn, byte(len([]byte(latin1Bytes(text)))), xproto.Drawable(d.window), d.gc, x, y, latin1Bytes(text))
}

func (d *x11Dialog) drawButton(button x11Button) {
	border := xproto.Rectangle{X: button.rect.X, Y: button.rect.Y, Width: button.rect.Width, Height: button.rect.Height}
	xproto.PolyRectangle(d.conn, xproto.Drawable(d.window), d.gc, []xproto.Rectangle{border})
	// Texto centralizado por aproximacao de largura fixa 9px por caractere.
	labelWidth := len([]rune(button.label)) * 9
	textX := button.rect.X + int16((int(button.rect.Width)-labelWidth)/2)
	if textX < button.rect.X+4 {
		textX = button.rect.X + 4
	}
	textY := button.rect.Y + int16((x11DialogButtonHeight+int(d.fontAscent))/2) - 2
	d.drawTextLine(textX, textY, button.label)
}

func (d *x11Dialog) redraw(remainingSeconds int) {
	xproto.ClearArea(d.conn, false, d.window, 0, 0, uint16(d.width), uint16(d.height))
	y := int16(x11DialogMargin + int(d.fontAscent) + 6)
	for _, line := range d.textLines {
		d.drawTextLine(x11DialogMargin, y, line)
		y += x11DialogLineHeight
	}
	if d.consent && remainingSeconds >= 0 {
		countdown := fmt.Sprintf("Negado automaticamente em %d s sem resposta", remainingSeconds)
		d.drawTextLine(x11DialogMargin, int16(d.height-x11DialogButtonHeight-34), countdown)
	}
	for _, button := range d.buttons {
		d.drawButton(button)
	}
}

func (d *x11Dialog) buttonAt(x, y int16) (int, bool) {
	for _, button := range d.buttons {
		r := button.rect
		if x >= r.X && x < r.X+int16(r.Width) && y >= r.Y && y < r.Y+int16(r.Height) {
			return button.id, true
		}
	}
	return 0, false
}

// showX11ConsentDialog apresenta o dialogo e aguarda resposta ate o tempo
// limite. Retorna approved=true somente com clique explicito em Permitir.
// O segundo retorno indica falha de conexao/recursos do servidor X, usada
// pelo chamador para acionar o caminho legado zenity/kdialog.
func showX11ConsentDialog(text string, timeoutSeconds uint32) (approved bool, displayFailed bool) {
	conn, err := connectSessionX()
	if err != nil {
		return false, true
	}
	defer conn.Close()
	dialog, err := newX11Dialog(conn, text, true)
	if err != nil {
		return false, true
	}
	if err := xproto.MapWindowChecked(conn, dialog.window).Check(); err != nil {
		return false, true
	}
	return runX11DialogLoop(dialog, timeoutSeconds), false
}

// showX11IndicationDialog apresenta aviso passivo com botao OK, que permanece
// ate o usuario fechar ou o processo ser encerrado pelo agente ao final da
// operacao remota.
func showX11IndicationDialog(text string) bool {
	conn, err := connectSessionX()
	if err != nil {
		return false
	}
	defer conn.Close()
	dialog, err := newX11Dialog(conn, text, false)
	if err != nil {
		return false
	}
	if err := xproto.MapWindowChecked(conn, dialog.window).Check(); err != nil {
		return false
	}
	runX11DialogLoop(dialog, 0)
	return true
}

func runX11DialogLoop(dialog *x11Dialog, timeoutSeconds uint32) bool {
	conn := dialog.conn
	deadline := time.Now().Add(24 * time.Hour)
	if timeoutSeconds > 0 {
		deadline = time.Now().Add(time.Duration(timeoutSeconds) * time.Second)
	}

	// WaitForEvent bloqueia indefinidamente, entao eventos chegam por canal;
	// o laço principal faz select entre eventos, contagem regressiva e expiracao.
	type eventResult struct {
		event xgb.Event
		err   xgb.Error
	}
	events := make(chan eventResult, 8)
	go func() {
		for {
			event, xerr := conn.WaitForEvent()
			events <- eventResult{event: event, err: xerr}
			if xerr != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	wmDelete := xproto.Atom(0)
	if protocols, err := internAtom(conn, "WM_PROTOCOLS"); err == nil {
		if deleteWindow, err := internAtom(conn, "WM_DELETE_WINDOW"); err == nil {
			wmDelete = deleteWindow
			xproto.ChangeProperty(conn, xproto.PropModeReplace, dialog.window, protocols, xproto.AtomAtom, 32, 1, []byte{byte(deleteWindow), byte(deleteWindow >> 8), byte(deleteWindow >> 16), byte(deleteWindow >> 24)})
		}
	}

	remaining := -1
	if timeoutSeconds > 0 {
		remaining = int(timeoutSeconds)
	}
	dialog.redraw(remaining)
	for {
		if timeoutSeconds > 0 && time.Now().After(deadline) {
			return false
		}
		select {
		case <-ticker.C:
			if timeoutSeconds > 0 {
				if time.Now().After(deadline) {
					return false
				}
				value := int(time.Until(deadline).Seconds())
				if value != remaining {
					remaining = value
					dialog.redraw(remaining)
				}
			}
		case result := <-events:
			if result.err != nil {
				return false
			}
			if result.event == nil {
				continue
			}
			switch ev := result.event.(type) {
			case xproto.ExposeEvent:
				dialog.redraw(remaining)
			case xproto.ButtonPressEvent:
				if id, ok := dialog.buttonAt(ev.EventX, ev.EventY); ok {
					return dialog.consent && id == 1
				}
			case xproto.KeyPressEvent:
				// Escape (9) nega/fecha; Return (36) aprova no modo consentimento.
				if ev.Detail == 9 {
					return false
				}
				if ev.Detail == 36 && dialog.consent {
					return true
				}
			case xproto.ClientMessageEvent:
				if wmDelete != 0 && ev.Format == 32 && ev.Data.Data32[0] == uint32(wmDelete) {
					return false
				}
			case xproto.DestroyNotifyEvent:
				return false
			}
		}
	}
}
