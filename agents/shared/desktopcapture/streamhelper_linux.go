//go:build linux

package desktopcapture

import (
	"context"
	"fmt"
	"image"
	"os"
	"strings"
	"unicode"

	"github.com/BurntSushi/xgb"
	"github.com/BurntSushi/xgb/bigreq"
	"github.com/BurntSushi/xgb/randr"
	"github.com/BurntSushi/xgb/xproto"
)

// RunDesktopStreamHelper executa dentro da sessão gráfica do usuário com as
// credenciais dela, nunca como root, e produz frames JPEG diffados em stdout
// até receber stop/EOF em stdin. Subcomando:
// x11 <fps> <quality> <maxw> <maxh> [monitor-b64] — captura contínua nativa
// da tela raiz X11, opcionalmente restrita à região de um monitor RandR.
// O modo degradado por portal XDG foi removido na 0.4.1: a API Screenshot do
// portal é de uso ocasional e a captura contínua derrubava o
// xdg-desktop-portal-gnome com segfault em requisições pendentes (bug upstream
// Ubuntu #2125128). Streaming em Wayland aguarda a implementação PipeWire.
func RunDesktopStreamHelper(args []string) int {
	if len(args) != 5 && len(args) != 6 {
		_, _ = fmt.Fprintln(os.Stderr, "uso interno: desktop-stream-helper x11 <fps> <quality> <max-width> <max-height> [monitor-b64]")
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
	// O encerramento por morte do processo pai é detectado pelo próprio leitor
	// de controle do runStreamLoop: EOF ou erro de decodificação no stdin fecha
	// o canal de controle e encerra o loop. Um vigia de EOF separado foi
	// descartado por disputar os mesmos bytes do stdin com o decodificador JSON,
	// corrompendo as mensagens de controle ao vivo.

	var capture streamCaptureFunc
	switch mode {
	case "x11":
		session, err := connectX11Stream(params.Monitor)
		if err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err.Error())
			return 1
		}
		defer session.close()
		defer clearX11StreamInputGeometry()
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
// custo de autenticação/setup por captura. region delimita a subárea da
// janela raiz autorizada para captura/input conforme a seleção de monitor.
type x11StreamSession struct {
	conn          *xgb.Conn
	screen        xproto.ScreenInfo
	width         int
	height        int
	bitsPerPixel  int
	bytesPerPixel int
	rowBytes      int
	scanlinePad   int
	lsbFirst      bool
	monitor       string
}

// x11Region é um retângulo em pixels da janela raiz — a região capturada e
// a área autorizada de input publicada para o injetor XTEST.
type x11Region struct {
	x, y, width, height int
}

func connectX11Stream(monitor string) (*x11StreamSession, error) {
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
	// Gerçek drawable boyutu GetGeometry'den okunur — ScreenInfo'daki
	// WidthInPixels/HeightInPixels XWayland gibi kompoze edilmiş köklerde
	// (WSLg) eski kalabilir ve GetImage BadMatch üretir.
	geom, geomErr := xproto.GetGeometry(conn, xproto.Drawable(screen.Root)).Reply()
	width, height := int(screen.WidthInPixels), int(screen.HeightInPixels)
	if geomErr == nil && geom.Width > 0 && geom.Height > 0 {
		width, height = int(geom.Width), int(geom.Height)
	}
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
		rowBytes: rowBits / 8, scanlinePad: scanlinePad, lsbFirst: setup.ImageByteOrder != 1,
		monitor: monitor,
	}, nil
}

func (s *x11StreamSession) close() {
	s.conn.Close()
}

// resolveRegion resolve a seleção de monitor para o retângulo raiz a
// capturar. "all"/vazio cobre a raiz inteira; "primary" usa a saída
// primária do RandR (caindo para a raiz inteira quando não há primária
// configurada); nomes de saída (eDP-1, HDMI-1, XWAYLAND0...) resolvem pelo
// CRTC associado. A resolução se repete a cada captura: mudança de
// topologia atualiza a geometria e saída que desaparece falha explicitamente
// em vez de continuar capturando/injetando por região abandonada.
func (s *x11StreamSession) resolveRegion() (x11Region, error) {
	if s.monitor == "" || strings.EqualFold(s.monitor, "all") {
		return x11Region{0, 0, s.width, s.height}, nil
	}
	region, err := s.resolveRandRRegion()
	if err != nil {
		return x11Region{}, err
	}
	return region, nil
}

func (s *x11StreamSession) resolveRandRRegion() (x11Region, error) {
	if err := randr.Init(s.conn); err != nil {
		return x11Region{}, fmt.Errorf("extensão RandR indisponível na sessão X11: %w", err)
	}
	resources, err := randr.GetScreenResourcesCurrent(s.conn, s.screen.Root).Reply()
	if err != nil {
		return x11Region{}, fmt.Errorf("enumerar recursos RandR: %w", err)
	}
	primaryID := randr.Output(0)
	if strings.EqualFold(s.monitor, "primary") {
		if reply, err := randr.GetOutputPrimary(s.conn, s.screen.Root).Reply(); err == nil {
			primaryID = reply.Output
		}
	}
	type outputEntry struct {
		name string
		crtc randr.Crtc
	}
	outputs := make([]outputEntry, 0, len(resources.Outputs))
	for _, outputID := range resources.Outputs {
		info, err := randr.GetOutputInfo(s.conn, outputID, resources.ConfigTimestamp).Reply()
		if err != nil || info.Connection != randr.ConnectionConnected || info.Crtc == 0 {
			continue
		}
		name := string(info.Name)
		if strings.EqualFold(s.monitor, "primary") && outputID == primaryID {
			return s.crtcRegion(info.Crtc, resources.ConfigTimestamp)
		}
		if !strings.EqualFold(s.monitor, "primary") && strings.EqualFold(name, s.monitor) {
			return s.crtcRegion(info.Crtc, resources.ConfigTimestamp)
		}
		outputs = append(outputs, outputEntry{name: name, crtc: info.Crtc})
	}
	// Segundo passe com comparação normalizada: o inventário reporta o nome
	// do conector DRM, que em alguns drivers difere do nome RandR só por
	// pontuação — vmwgfx expõe conector "Virtual-1" e saída RandR "Virtual1".
	if !strings.EqualFold(s.monitor, "primary") {
		for _, entry := range outputs {
			if normalizeOutputName(entry.name) == normalizeOutputName(s.monitor) {
				return s.crtcRegion(entry.crtc, resources.ConfigTimestamp)
			}
		}
	}
	// Sem primária configurada ou nome não encontrado entre as saídas ativas:
	// para "primary" a raiz inteira é o recuo correto; para nome explícito a
	// falha é declarada ao operador em vez de capturar a região errada.
	if strings.EqualFold(s.monitor, "primary") {
		return x11Region{0, 0, s.width, s.height}, nil
	}
	available := make([]string, 0, len(outputs))
	for _, entry := range outputs {
		available = append(available, entry.name)
	}
	return x11Region{}, fmt.Errorf("o monitor %s não existe como saída RandR ativa nesta sessão (disponíveis: %s)", s.monitor, strings.Join(available, ", "))
}

// normalizeOutputName remove pontuação e caixa para a comparação tolerante
// entre nome de conector DRM (inventário) e nome de saída RandR, divergentes
// em drivers como o vmwgfx.
func normalizeOutputName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func (s *x11StreamSession) crtcRegion(crtc randr.Crtc, configTimestamp xproto.Timestamp) (x11Region, error) {
	info, err := randr.GetCrtcInfo(s.conn, crtc, configTimestamp).Reply()
	if err != nil {
		return x11Region{}, fmt.Errorf("ler geometria do CRTC: %w", err)
	}
	if info.Width == 0 || info.Height == 0 {
		return x11Region{}, fmt.Errorf("o CRTC do monitor selecionado não expõe dimensões válidas")
	}
	x := int(info.X)
	y := int(info.Y)
	width := int(info.Width)
	height := int(info.Height)
	// Recorta pela raiz atual: a região nunca excede a imagem real.
	if x < 0 {
		width += x
		x = 0
	}
	if y < 0 {
		height += y
		y = 0
	}
	if x+width > s.width {
		width = s.width - x
	}
	if y+height > s.height {
		height = s.height - y
	}
	if width <= 0 || height <= 0 {
		return x11Region{}, fmt.Errorf("o monitor selecionado não intersecta a área da tela raiz")
	}
	return x11Region{x, y, width, height}, nil
}

func (s *x11StreamSession) capture(ctx context.Context) (image.Image, error) {
	region, err := s.resolveRegion()
	if err != nil {
		clearX11StreamInputGeometry()
		return nil, err
	}
	reply, err := xproto.GetImage(s.conn, xproto.ImageFormatZPixmap, xproto.Drawable(s.screen.Root), int16(region.x), int16(region.y), uint16(region.width), uint16(region.height), 0xffffffff).Reply()
	if err != nil {
		clearX11StreamInputGeometry()
		return nil, fmt.Errorf("ler imagem da tela raiz: %w", err)
	}
	rowBytes := ((region.width*s.bitsPerPixel + s.scanlinePad - 1) / s.scanlinePad) * (s.scanlinePad / 8)
	if len(reply.Data) < rowBytes*region.height {
		clearX11StreamInputGeometry()
		return nil, fmt.Errorf("resposta de captura X11 truncada")
	}
	// Publica a geometria real usada neste quadro para o injetor de input —
	// imagem e coordenadas de clique referenciam a mesma região.
	publishX11StreamInputGeometry(int32(region.x), int32(region.y), int32(region.width), int32(region.height), int32(s.width), int32(s.height))
	img := image.NewNRGBA(image.Rect(0, 0, region.width, region.height))
	for y := 0; y < region.height; y++ {
		row := reply.Data[y*rowBytes : y*rowBytes+region.width*s.bytesPerPixel]
		out := img.Pix[y*img.Stride:]
		for x := 0; x < region.width; x++ {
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
