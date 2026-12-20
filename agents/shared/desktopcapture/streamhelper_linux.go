//go:build linux

package desktopcapture

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"

	"github.com/BurntSushi/xgb"
	"github.com/BurntSushi/xgb/bigreq"
	"github.com/BurntSushi/xgb/xproto"
	"github.com/godbus/dbus/v5"
)

// RunDesktopStreamHelper executa dentro da sessão gráfica do usuário com as
// credenciais dela, nunca como root, e produz frames JPEG diffados em stdout
// até receber stop/EOF em stdin. Subcomandos:
// x11 <fps> <quality> <maxw> <maxh> — captura contínua nativa da tela raiz X11.
// portal <fps> <quality> <maxw> <maxh> — captura contínua degradada pelo portal
// XDG (2-4 fps reais), único caminho legítimo em GNOME/Wayland.
func RunDesktopStreamHelper(args []string) int {
	if len(args) != 5 {
		_, _ = fmt.Fprintln(os.Stderr, "uso interno: desktop-stream-helper <x11|portal> <fps> <quality> <max-width> <max-height>")
		return 2
	}
	mode := args[0]
	params, err := parseStreamHelperParams(args[1:])
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err.Error())
		return 2
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		// Encerra o helper se o processo pai morrer: EOF no stdin cancela o
		// contexto mesmo sem mensagem stop explícita, evitando helpers órfãos.
		buffer := make([]byte, 1)
		for {
			_, err := os.Stdin.Read(buffer)
			if err != nil {
				cancel()
				return
			}
		}
	}()

	var capture streamCaptureFunc
	switch mode {
	case "x11":
		session, err := connectX11Stream()
		if err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err.Error())
			return 1
		}
		defer session.close()
		capture = session.capture
	case "portal":
		session, err := connectPortalStream()
		if err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err.Error())
			return 1
		}
		defer session.close()
		capture = session.capture
	default:
		_, _ = fmt.Fprintln(os.Stderr, "modo de helper de streaming desconhecido")
		return 2
	}

	if err := runStreamLoop(ctx, capture, os.Stdout, os.Stdin, params); err != nil && err != context.Canceled {
		_, _ = fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	return 0
}

// x11StreamSession mantém a conexão X aberta entre frames, eliminando o
// custo de autenticação/setup por captura.
type x11StreamSession struct {
	conn          *xgb.Conn
	screen        xproto.ScreenInfo
	width         int
	height        int
	bitsPerPixel  int
	bytesPerPixel int
	rowBytes      int
	lsbFirst      bool
}

func connectX11Stream() (*x11StreamSession, error) {
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, fmt.Errorf("conectar no servidor X da sessão: %w", err)
	}
	if err := bigreq.Init(conn); err == nil {
		_, _ = bigreq.Enable(conn).Reply()
	}
	setup := xproto.Setup(conn)
	if setup == nil || len(setup.Roots) == 0 {
		conn.Close()
		return nil, fmt.Errorf("servidor X não expõe telas utilizáveis")
	}
	screen := setup.Roots[0]
	width := int(screen.WidthInPixels)
	height := int(screen.HeightInPixels)
	if width <= 0 || height <= 0 {
		conn.Close()
		return nil, fmt.Errorf("dimensões inválidas da tela raiz")
	}
	if width > maxSourceWidth || height > maxSourceHeight || int64(width)*int64(height) > maxSourcePixels {
		conn.Close()
		return nil, fmt.Errorf("dimensões da tela raiz %dx%d excedem o limite seguro", width, height)
	}
	depth := screen.RootDepth
	if depth != 24 {
		conn.Close()
		return nil, fmt.Errorf("profundidade de cor %d da tela raiz não é suportada", depth)
	}
	bitsPerPixel := 0
	scanlinePad := 32
	for _, format := range setup.PixmapFormats {
		if format.Depth == depth {
			bitsPerPixel = int(format.BitsPerPixel)
			scanlinePad = int(format.ScanlinePad)
			break
		}
	}
	if bitsPerPixel != 32 && bitsPerPixel != 24 {
		conn.Close()
		return nil, fmt.Errorf("formato de pixel de %d bits por pixel não é suportado", bitsPerPixel)
	}
	if scanlinePad <= 0 {
		scanlinePad = 32
	}
	rowBits := width * bitsPerPixel
	rowBits = ((rowBits + scanlinePad - 1) / scanlinePad) * scanlinePad
	return &x11StreamSession{
		conn: conn, screen: screen, width: width, height: height,
		bitsPerPixel: bitsPerPixel, bytesPerPixel: bitsPerPixel / 8,
		rowBytes: rowBits / 8, lsbFirst: setup.ImageByteOrder != 1,
	}, nil
}

func (s *x11StreamSession) close() {
	s.conn.Close()
}

func (s *x11StreamSession) capture(ctx context.Context) (image.Image, error) {
	reply, err := xproto.GetImage(s.conn, xproto.ImageFormatZPixmap, xproto.Drawable(s.screen.Root), 0, 0, uint16(s.width), uint16(s.height), 0xffffffff).Reply()
	if err != nil {
		return nil, fmt.Errorf("ler imagem da tela raiz: %w", err)
	}
	if len(reply.Data) < s.rowBytes*s.height {
		return nil, fmt.Errorf("resposta de captura X11 truncada")
	}
	img := image.NewNRGBA(image.Rect(0, 0, s.width, s.height))
	for y := 0; y < s.height; y++ {
		row := reply.Data[y*s.rowBytes : y*s.rowBytes+s.width*s.bytesPerPixel]
		out := img.Pix[y*img.Stride:]
		for x := 0; x < s.width; x++ {
			px := row[x*s.bytesPerPixel:]
			var r, g, b byte
			switch {
			case s.bitsPerPixel == 32 && s.lsbFirst:
				b, g, r = px[0], px[1], px[2]
			case s.bitsPerPixel == 32 && !s.lsbFirst:
				r, g, b = px[1], px[2], px[3]
			case s.bitsPerPixel == 24 && s.lsbFirst:
				b, g, r = px[0], px[1], px[2]
			default:
				r, g, b = px[0], px[1], px[2]
			}
			out[x*4+0] = r
			out[x*4+1] = g
			out[x*4+2] = b
			out[x*4+3] = 0xff
		}
	}
	return img, nil
}

// portalStreamSession mantém a conexão D-Bus de sessão aberta entre capturas.
// Cada frame é uma chamada Screenshot não interativa ao portal — caminho
// degradado de 2-4 fps reais, único legítimo em GNOME/Wayland até a futura
// implementação PipeWire. A permissão é semeada uma única vez na abertura.
type portalStreamSession struct {
	conn *dbus.Conn
}

func connectPortalStream() (*portalStreamSession, error) {
	conn, err := portalSessionBus()
	if err != nil {
		return nil, err
	}
	if err := ensurePortalScreenshotPermission(conn); err != nil {
		// A captura ainda é tentada: alguns backends concedem permissão por
		// outros meios ou podem já tê-la persistida.
		_, _ = fmt.Fprintln(os.Stderr, "aviso: "+err.Error())
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface("org.freedesktop.portal.Request"),
		dbus.WithMatchMember("Response"),
	); err != nil {
		conn.Close()
		return nil, fmt.Errorf("registrar escuta de resposta do portal: %w", err)
	}
	return &portalStreamSession{conn: conn}, nil
}

func (s *portalStreamSession) close() {
	s.conn.Close()
}

func (s *portalStreamSession) capture(ctx context.Context) (image.Image, error) {
	var buffer bytes.Buffer
	if err := capturePortalXDGOnBus(s.conn, &buffer); err != nil {
		return nil, err
	}
	decoded, err := png.Decode(&buffer)
	if err != nil {
		return nil, fmt.Errorf("decodificar imagem do portal: %w", err)
	}
	return decoded, nil
}
