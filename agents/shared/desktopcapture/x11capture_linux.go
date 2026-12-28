//go:build linux

package desktopcapture

import (
	"fmt"
	"image"
	"image/png"
	"io"

	"github.com/BurntSushi/xgb"
	"github.com/BurntSushi/xgb/bigreq"
	"github.com/BurntSushi/xgb/xproto"
)

// captureX11Native conecta no servidor X da sessão usando somente o protocolo
// X11 e captura a janela raiz inteira, que normalmente abrange todos os
// monitores em sessões X11. Não depende de nenhuma ferramenta externa; a
// autenticação usa o cookie Xauthority do próprio usuário da sessão. Formatos
// de pixel fora de depth 24 em 24/32 bpp são recusados explicitamente em vez
// de produzir imagem incorreta.
func captureX11Native(writer io.Writer) error {
	conn, err := xgb.NewConn()
	if err != nil {
		return fmt.Errorf("conectar no servidor X da sessão: %w", err)
	}
	defer conn.Close()
	if err := bigreq.Init(conn); err == nil {
		_, _ = bigreq.Enable(conn).Reply()
	}
	setup := xproto.Setup(conn)
	if setup == nil || len(setup.Roots) == 0 {
		return fmt.Errorf("servidor X não expõe telas utilizáveis")
	}
	screen := setup.Roots[0]
	// Gerçek drawable boyutu GetGeometry'den okunur — ScreenInfo'daki
	// WidthInPixels/HeightInPixels XWayland gibi kompoze edilmiş köklerde
	// (WSLg) eski kalabilir ve GetImage BadMatch üretir.
	geom, geomErr := xproto.GetGeometry(conn, xproto.Drawable(screen.Root)).Reply()
	width, height := int(screen.WidthInPixels), int(screen.HeightInPixels)
	if geomErr == nil && geom.Width > 0 && geom.Height > 0 {
		width, height = int(geom.Width), int(geom.Height)
	}
	if width <= 0 || height <= 0 {
		return fmt.Errorf("dimensões inválidas da tela raiz")
	}
	if width > maxSourceWidth || height > maxSourceHeight || int64(width)*int64(height) > maxSourcePixels {
		return fmt.Errorf("dimensões da tela raiz %dx%d excedem o limite seguro", width, height)
	}
	depth := screen.RootDepth
	if depth != 24 {
		return fmt.Errorf("profundidade de cor %d da tela raiz não é suportada pela captura nativa", depth)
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
		return fmt.Errorf("formato de pixel de %d bits por pixel não é suportado pela captura nativa", bitsPerPixel)
	}
	if scanlinePad <= 0 {
		scanlinePad = 32
	}
	reply, err := xproto.GetImage(conn, xproto.ImageFormatZPixmap, xproto.Drawable(screen.Root), 0, 0, uint16(width), uint16(height), 0xffffffff).Reply()
	if err != nil {
		return fmt.Errorf("ler imagem da tela raiz: %w", err)
	}
	rowBits := width * bitsPerPixel
	rowBits = ((rowBits + scanlinePad - 1) / scanlinePad) * scanlinePad
	rowBytes := rowBits / 8
	if rowBytes <= 0 || len(reply.Data) < rowBytes*height {
		return fmt.Errorf("resposta de captura X11 truncada ou inválida")
	}
	lsbFirst := setup.ImageByteOrder != 1
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	bytesPerPixel := bitsPerPixel / 8
	for y := 0; y < height; y++ {
		row := reply.Data[y*rowBytes : y*rowBytes+width*bytesPerPixel]
		out := img.Pix[y*img.Stride:]
		for x := 0; x < width; x++ {
			px := row[x*bytesPerPixel:]
			var r, g, b byte
			switch {
			case bitsPerPixel == 32 && lsbFirst:
				b, g, r = px[0], px[1], px[2]
			case bitsPerPixel == 32 && !lsbFirst:
				r, g, b = px[1], px[2], px[3]
			case bitsPerPixel == 24 && lsbFirst:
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
	if err := png.Encode(writer, img); err != nil {
		return fmt.Errorf("codificar captura X11 em PNG: %w", err)
	}
	return nil
}
