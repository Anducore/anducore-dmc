//go:build linux

package desktopcapture

import (
	"math"
	"sync"

	"github.com/BurntSushi/xgb"
	"github.com/BurntSushi/xgb/xproto"
	"github.com/BurntSushi/xgb/xtest"
)

// Injeção de input remoto na sessão gráfica X11 via extensão XTEST — o
// mecanismo legítimo de injeção em servidores X, mesmo papel do SendInput no
// Windows. A implementação roda dentro do processo helper, que já executa
// com as credenciais e o ambiente (DISPLAY/XAUTHORITY) do usuário da sessão,
// portanto nenhum privilégio adicional é exercido. Em sessões Wayland o
// helper de streaming nunca é criado, então este caminho é inerentemente
// X11; sem DISPLAY a inicialização falha e os eventos são descartados.
//
// Coordenadas chegam normalizadas em [0,1] da imagem entregue e são
// convertidas para pixels da janela raiz usando a geometria publicada pela
// própria captura — imagem e input referenciam sempre a mesma região, e
// eventos fora dela são descartados, nunca aproximados para a borda.
//
// Botões do mouse seguem a semântica lógica do operador: o mapa de botões do
// servidor X é consultado e, se o usuário remoto inverteu primário/secundário
// (mão esquerda), a injeção compensa invertendo o botão físico — mesmo
// compromisso do SM_SWAPBUTTON no Windows.
//
// Teclado usa scan codes PS/2 set 1 (posição física da tecla) traduzidos
// para keycodes X pelo mapeamento padrão do driver evdev: para os códigos
// não estendidos o keycode evdev coincide com o set 1, e para os códigos E0
// (setas, modificadores direitos, navegação) existe a tabela abaixo. O
// keycode X é evdev+8 sob o driver evdev/padrão dos servidores atuais.

// Tipos de evento do protocolo X11 usados pela XTEST FakeInput.
const (
	xtestEventKeyPress      = 2
	xtestEventKeyRelease    = 3
	xtestEventButtonPress   = 4
	xtestEventButtonRelease = 5
	xtestEventMotion        = 6
)

// x11InputGeometry é a única geometria autorizada para traduzir input: a
// região da janela raiz efetivamente capturada no quadro entregue, publicada
// pela captura a cada frame. Sem geometria válida, input é descartado.
type x11InputGeometry struct {
	valid   bool
	originX int32
	originY int32
	width   int32
	height  int32
	rootW   int32
	rootH   int32
}

var (
	x11GeometryMu sync.RWMutex
	x11Geometry   x11InputGeometry
)

// publishX11StreamInputGeometry registra a região raiz capturada — chamado
// pela sessão de captura X11 a cada quadro produzido.
func publishX11StreamInputGeometry(originX, originY, width, height, rootW, rootH int32) {
	x11GeometryMu.Lock()
	x11Geometry = x11InputGeometry{
		valid:   width > 0 && height > 0 && rootW > 0 && rootH > 0,
		originX: originX, originY: originY, width: width, height: height,
		rootW: rootW, rootH: rootH,
	}
	x11GeometryMu.Unlock()
}

// clearX11StreamInputGeometry invalida a geometria autorizada, usado quando a
// captura falha de forma que impede afirmar que imagem e input compartilham a
// mesma topologia — input permanece bloqueado até nova publicação.
func clearX11StreamInputGeometry() {
	x11GeometryMu.Lock()
	x11Geometry = x11InputGeometry{}
	x11GeometryMu.Unlock()
}

func currentX11InputGeometry() x11InputGeometry {
	x11GeometryMu.RLock()
	defer x11GeometryMu.RUnlock()
	return x11Geometry
}

// x11InputInjector mantém uma conexão X dedicada à injeção, criada sob
// demanda e serializada por mutex: xgb serializa requests por conexão, mas
// a ordem move→botão só é garantida dentro da mesma conexão.
type x11InputInjector struct {
	conn       *xgb.Conn
	root       xproto.Window
	pointerMap []byte
	wheelRem   float64
	hwheelRem  float64
	failed     bool
}

var (
	x11InputMu   sync.Mutex
	x11Injector  *x11InputInjector
	x11InitTried bool
)

// ensureX11Injector conecta no servidor X da sessão na primeira injeção. A
// falha é permanente para o processo — o helper roda dentro da sessão com
// DISPLAY/XAUTHORITY do usuário; se a conexão não abre, não há canal válido
// e os eventos são descartados em vez de tentar caminhos indiretos.
func ensureX11Injector() *x11InputInjector {
	if x11InitTried {
		return x11Injector
	}
	x11InitTried = true
	conn, err := xgb.NewConn()
	if err != nil {
		x11Injector = &x11InputInjector{failed: true}
		return x11Injector
	}
	if err := xtest.Init(conn); err != nil {
		conn.Close()
		x11Injector = &x11InputInjector{failed: true}
		return x11Injector
	}
	setup := xproto.Setup(conn)
	if setup == nil || len(setup.Roots) == 0 {
		conn.Close()
		x11Injector = &x11InputInjector{failed: true}
		return x11Injector
	}
	injector := &x11InputInjector{conn: conn, root: setup.Roots[0].Root}
	if reply, err := xproto.GetPointerMapping(conn).Reply(); err == nil && len(reply.Map) >= 3 {
		injector.pointerMap = reply.Map
	}
	x11Injector = injector
	return x11Injector
}

// x11RootPoint converte fração da imagem entregue em coordenada inteira da
// janela raiz. Frações fora de [0,1], geometria inválida ou destino fora da
// raiz atual são descartados — nunca saturados para a borda, para impedir
// que um evento de área desautorizada vire clique real em outra região.
func x11RootPoint(fx, fy float64, geo x11InputGeometry) (int16, int16, bool) {
	if math.IsNaN(fx) || math.IsNaN(fy) || math.IsInf(fx, 0) || math.IsInf(fy, 0) || fx < 0 || fx > 1 || fy < 0 || fy > 1 {
		return 0, 0, false
	}
	if !geo.valid || geo.width <= 0 || geo.height <= 0 {
		return 0, 0, false
	}
	dx := float64(geo.originX) + fx*float64(geo.width-1)
	dy := float64(geo.originY) + fy*float64(geo.height-1)
	ix := int64(math.Round(dx))
	iy := int64(math.Round(dy))
	if ix < 0 || iy < 0 || ix >= int64(geo.rootW) || iy >= int64(geo.rootH) || ix > math.MaxInt16 || iy > math.MaxInt16 {
		return 0, 0, false
	}
	return int16(ix), int16(iy), true
}

// x11PhysicalButton traduz o botão lógico X (1=esquerdo, 2=meio, 3=direito)
// para o botão físico a injetar, aplicando o mapa de botões do servidor:
// quando o usuário remoto inverte primário/secundário, o mapa associa o
// físico 3 ao lógico 1, então injetar o físico 3 produz o clique primário.
func (inj *x11InputInjector) x11PhysicalButton(logical byte) byte {
	if logical >= 1 && int(logical) <= len(inj.pointerMap) {
		for index, mapped := range inj.pointerMap {
			if mapped == logical {
				return byte(index + 1)
			}
		}
	}
	return logical
}

// set1ToEvdev estendido: códigos PS/2 set 1 com prefixo E0 → keycode evdev.
// Os códigos não estendidos (1–88) coincidem com o evdev por desenho.
var x11ExtendedScanCodes = map[uint32]uint32{
	29: 97,  // ControlRight → KEY_RIGHTCTRL
	56: 100, // AltRight → KEY_RIGHTALT
	28: 96,  // NumpadEnter → KEY_KPENTER
	53: 98,  // NumpadDivide → KEY_KPSLASH
	72: 103, // ArrowUp → KEY_UP
	80: 108, // ArrowDown → KEY_DOWN
	75: 105, // ArrowLeft → KEY_LEFT
	77: 106, // ArrowRight → KEY_RIGHT
	71: 102, // Home → KEY_HOME
	79: 107, // End → KEY_END
	73: 104, // PageUp → KEY_PAGEUP
	81: 109, // PageDown → KEY_PAGEDOWN
	82: 110, // Insert → KEY_INSERT
	83: 111, // Delete → KEY_DELETE
	91: 125, // MetaLeft → KEY_LEFTMETA
	92: 126, // MetaRight → KEY_RIGHTMETA
	93: 127, // ContextMenu → KEY_COMPOSE
}

// x11Keycode traduz scan code PS/2 set 1 para keycode X (evdev + 8 sob o
// mapeamento padrão). Retorna 0 quando o código não é injetável.
func x11Keycode(scanCode uint32, extended bool) byte {
	if scanCode == 0 || scanCode > 0xFF {
		return 0
	}
	evdev := scanCode
	if extended {
		mapped, ok := x11ExtendedScanCodes[scanCode]
		if !ok {
			return 0
		}
		evdev = mapped
	}
	keycode := evdev + 8
	if keycode > 0xFF {
		return 0
	}
	return byte(keycode)
}

func (inj *x11InputInjector) fakeInput(eventType, detail byte, rootX, rootY int16) {
	xtest.FakeInput(inj.conn, eventType, detail, 0, inj.root, rootX, rootY, 0)
}

func (inj *x11InputInjector) moveTo(rootX, rootY int16) {
	inj.fakeInput(xtestEventMotion, 0, rootX, rootY)
}

func (inj *x11InputInjector) button(detail byte, pressed bool) {
	eventType := byte(xtestEventButtonRelease)
	if pressed {
		eventType = xtestEventButtonPress
	}
	inj.fakeInput(eventType, detail, 0, 0)
}

func (inj *x11InputInjector) click(detail byte) {
	inj.button(detail, true)
	inj.button(detail, false)
}

// injectStreamInput executa o evento na sessão gráfica X11. Erros não
// propagam — input remoto é melhor esforço por natureza; sem conexão X ou
// sem geometria válida os eventos são descartados silenciosamente, mesmo
// critério do SendInput em transições transitórias no Windows.
func injectStreamInput(event *streamInputEvent) {
	if event == nil {
		return
	}
	x11InputMu.Lock()
	defer x11InputMu.Unlock()
	inj := ensureX11Injector()
	if inj == nil || inj.failed {
		return
	}
	geo := currentX11InputGeometry()
	switch event.Type {
	case "mouse_move":
		if rx, ry, ok := x11RootPoint(event.X, event.Y, geo); ok {
			inj.moveTo(rx, ry)
		}
	case "mouse_button":
		rx, ry, ok := x11RootPoint(event.X, event.Y, geo)
		if !ok {
			return
		}
		// Botão lógico do operador → botão lógico X: 0=esquerdo, 1=meio,
		// 2=direito, 3/4=botões laterais. O mapa do servidor compensa a
		// inversão de mão esquerda do usuário remoto.
		var logical byte
		switch event.Button {
		case 0:
			logical = 1
		case 1:
			logical = 2
		case 2:
			logical = 3
		case 3:
			logical = 8
		case 4:
			logical = 9
		default:
			return
		}
		// Move e pressiona na mesma sequência: a posição exata do clique
		// viaja junto ao evento, imune a perda/ordenação de mouse_move.
		inj.moveTo(rx, ry)
		inj.button(inj.x11PhysicalButton(logical), event.Pressed)
	case "mouse_wheel", "mouse_hwheel":
		rx, ry, ok := x11RootPoint(event.X, event.Y, geo)
		if !ok {
			return
		}
		// Rolagem X11 é clique de botão: 4/5 vertical, 6/7 horizontal. O
		// delta chega em unidades de 120 por dente (mesma convenção do
		// Windows); o resto acumula para deltas finos não se perderem.
		rem := &inj.wheelRem
		up, down := byte(4), byte(5)
		if event.Type == "mouse_hwheel" {
			rem = &inj.hwheelRem
			up, down = 7, 6
		}
		*rem += float64(event.WheelDelta) / 120.0
		clicks := int(math.Trunc(*rem))
		*rem -= float64(clicks)
		button := up
		if clicks < 0 {
			button = down
			clicks = -clicks
		}
		if clicks > 0 {
			inj.moveTo(rx, ry)
			for index := 0; index < clicks; index++ {
				inj.click(button)
			}
		}
	case "key":
		keycode := x11Keycode(event.ScanCode, event.ExtendedKey)
		if keycode == 0 {
			return
		}
		eventType := byte(xtestEventKeyRelease)
		if event.Pressed {
			eventType = xtestEventKeyPress
		}
		inj.fakeInput(eventType, keycode, 0, 0)
	}
}
