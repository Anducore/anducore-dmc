package desktopcapture

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

// Núcleo de streaming de desktop por tiles JPEG, compartilhado entre todas as
// plataformas. O desenho é deliberadamente independente de transporte: o mesmo
// código de captura/diff/encode serve à fatia MJPEG mediada pelo servidor e à
// futura migração WebRTC (ADR 0003).
//
// Protocolo binário do helper em stdout:
//   [uint32 big-endian com o tamanho do JSON de metadados][JSON][payloads JPEG]
// O JSON descreve dimensões, sequência, keyframe e os tiles alterados; os
// payloads JPEG vêm concatenados na mesma ordem dos tiles. Controle em stdin
// por linhas JSON: {"fps":5,"quality":70} ajusta parâmetros, {"stop":true}
// encerra. EOF em stdin também encerra — o processo pai nunca deixa helper
// órfão porque a morte do pai fecha o pipe.

const (
	streamTileSize          = 64
	streamDefaultFPS        = 5
	streamMaximumFPS        = 15
	streamMinimumFPS        = 1
	streamKeyframeInterval  = 150
	streamHeartbeatInterval = time.Second
	streamMaxMetaBytes      = 256 * 1024
	streamMaxPayloadBytes   = 3 * 1024 * 1024
	streamMaxControlBytes   = 4096
)

type streamParams struct {
	FPS         int  `json:"fps"`
	Quality     int  `json:"quality"`
	MaxWidth    int  `json:"max_width"`
	MaxHeight   int  `json:"max_height"`
	BitrateKbps int  `json:"bitrate_kbps,omitempty"`
	Keyframe    bool `json:"keyframe,omitempty"`
	Stop        bool `json:"stop,omitempty"`
	// Monitor seleciona a região autorizada de captura/input no Windows:
	// vazio/primary, all ou o DeviceName da topologia corrente. Pode mudar em
	// sessão viva a partir da 0.8.10 — o helper recria o backend de captura
	// com a nova região sem reiniciar o stream.
	Monitor string `json:"monitor,omitempty"`
	// Session seleciona a sessão interativa de Windows a capturar: vazio usa
	// a escolha automática; senão é o ID de sessão WTS alvo. Somente consumido
	// no spawn — nunca viaja no canal de controle do helper (json:"-").
	Session string `json:"-"`
	// Input carrega um evento de input remoto a injetar na sessão gráfica —
	// produzido pelo streamer do agente quando o operador controla a sessão.
	Input *streamInputEvent `json:"input,omitempty"`
}

// streamInputEvent é o evento de input remoto no protocolo de controle do
// helper, espelhando DesktopInputEvent do canal agente-servidor. Coordenadas
// normalizadas em [0,1] relativas à imagem entregue.
type streamInputEvent struct {
	Type        string  `json:"type"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Button      uint32  `json:"button"`
	Pressed     bool    `json:"pressed"`
	WheelDelta  int32   `json:"wheel_delta"`
	ScanCode    uint32  `json:"scan_code"`
	ExtendedKey bool    `json:"extended_key"`
}

func normalizeStreamParams(params streamParams) streamParams {
	if params.FPS <= 0 {
		params.FPS = streamDefaultFPS
	}
	if params.FPS > streamMaximumFPS {
		params.FPS = streamMaximumFPS
	}
	if params.FPS < streamMinimumFPS {
		params.FPS = streamMinimumFPS
	}
	if params.Quality <= 0 {
		params.Quality = defaultJPEGQuality
	}
	if params.Quality < minimumJPEGQuality {
		params.Quality = minimumJPEGQuality
	}
	if params.Quality > maximumJPEGQuality {
		params.Quality = maximumJPEGQuality
	}
	if params.MaxWidth <= 0 {
		params.MaxWidth = defaultMaxWidth
	}
	if params.MaxWidth > maximumMaxWidth {
		params.MaxWidth = maximumMaxWidth
	}
	if params.MaxHeight <= 0 {
		params.MaxHeight = defaultMaxHeight
	}
	if params.MaxHeight > maximumMaxHeight {
		params.MaxHeight = maximumMaxHeight
	}
	return params
}

type streamTileMeta struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"w"`
	Height int `json:"h"`
	Length int `json:"len"`
}

type streamFrameMeta struct {
	Sequence  uint64           `json:"seq"`
	Width     int              `json:"width"`
	Height    int              `json:"height"`
	Keyframe  bool             `json:"keyframe,omitempty"`
	Tiles     []streamTileMeta `json:"tiles"`
	CaptureMS uint64           `json:"capture_ms"`
	EncodeMS  uint64           `json:"encode_ms"`
}

// writeStreamFrame serializa o frame no protocolo do helper. Os payloads JPEG
// são lidos de tileData na mesma ordem de meta.Tiles e os comprimentos devem
// corresponder a Length.
func writeStreamFrame(writer io.Writer, meta streamFrameMeta, tileData [][]byte) error {
	payloadBytes := 0
	for index, tile := range meta.Tiles {
		if index >= len(tileData) {
			return fmt.Errorf("payload de tile ausente")
		}
		if len(tileData[index]) != tile.Length {
			return fmt.Errorf("comprimento do payload do tile não corresponde aos metadados")
		}
		payloadBytes += tile.Length
	}
	if payloadBytes > streamMaxPayloadBytes {
		return fmt.Errorf("payload do frame excede o limite seguro")
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	if len(metaJSON) > streamMaxMetaBytes {
		return fmt.Errorf("metadados do frame excedem o limite seguro")
	}
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(metaJSON)))
	if _, err := writer.Write(length[:]); err != nil {
		return err
	}
	if _, err := writer.Write(metaJSON); err != nil {
		return err
	}
	for _, data := range tileData {
		if _, err := writer.Write(data); err != nil {
			return err
		}
	}
	return nil
}

// readStreamFrame lê um frame do protocolo do helper, já separando os payloads
// JPEG dos tiles. reader normalmente é o stdout do processo helper.
func readStreamFrame(reader io.Reader) (streamFrameMeta, [][]byte, error) {
	var length [4]byte
	if _, err := io.ReadFull(reader, length[:]); err != nil {
		return streamFrameMeta{}, nil, err
	}
	metaLength := int(binary.BigEndian.Uint32(length[:]))
	if metaLength <= 0 || metaLength > streamMaxMetaBytes {
		return streamFrameMeta{}, nil, fmt.Errorf("metadados do frame com tamanho inválido")
	}
	metaJSON := make([]byte, metaLength)
	if _, err := io.ReadFull(reader, metaJSON); err != nil {
		return streamFrameMeta{}, nil, fmt.Errorf("ler metadados do frame: %w", err)
	}
	var meta streamFrameMeta
	if err := json.Unmarshal(metaJSON, &meta); err != nil {
		return streamFrameMeta{}, nil, fmt.Errorf("decodificar metadados do frame: %w", err)
	}
	if meta.Width <= 0 || meta.Height <= 0 || meta.Width > maximumMaxWidth || meta.Height > maximumMaxHeight {
		return streamFrameMeta{}, nil, fmt.Errorf("dimensões do frame inválidas")
	}
	if len(meta.Tiles) > 8192 {
		return streamFrameMeta{}, nil, fmt.Errorf("quantidade de tiles do frame excede o limite seguro")
	}
	payloadBytes := 0
	for _, tile := range meta.Tiles {
		if tile.Length <= 0 || tile.Width <= 0 || tile.Height <= 0 ||
			tile.X < 0 || tile.Y < 0 || tile.X+tile.Width > meta.Width || tile.Y+tile.Height > meta.Height {
			return streamFrameMeta{}, nil, fmt.Errorf("tile do frame inválido")
		}
		payloadBytes += tile.Length
	}
	if payloadBytes > streamMaxPayloadBytes {
		return streamFrameMeta{}, nil, fmt.Errorf("payload do frame excede o limite seguro")
	}
	tileData := make([][]byte, len(meta.Tiles))
	for index, tile := range meta.Tiles {
		data := make([]byte, tile.Length)
		if _, err := io.ReadFull(reader, data); err != nil {
			return streamFrameMeta{}, nil, fmt.Errorf("ler payload do tile: %w", err)
		}
		if !jpegData(data) {
			return streamFrameMeta{}, nil, fmt.Errorf("payload de tile não é JPEG válido")
		}
		tileData[index] = data
	}
	return meta, tileData, nil
}

// streamDiffer compara frames consecutivos já na resolução entregue e produz
// a lista de tiles alterados. O estado anterior é substituído a cada frame;
// mudança de dimensões força keyframe.
type streamDiffer struct {
	previous    *image.NRGBA
	framesSince int
	forceKey    bool
	tileSize    int
	totalTiles  int
}

func newStreamDiffer() *streamDiffer {
	return &streamDiffer{forceKey: true, tileSize: streamTileSize}
}

func (d *streamDiffer) invalidate() {
	d.forceKey = true
}

// diff compara current com o frame anterior e retorna a lista de tiles
// alterados e se o frame deve ser keyframe. Um frame é promovido a keyframe
// quando é o primeiro, quando as dimensões mudam, quando o intervalo de
// keyframes é atingido ou quando a invalidação foi solicitada (mudança de
// parâmetros). Em keyframes, todos os tiles são devolvidos.
func (d *streamDiffer) diff(current *image.NRGBA) (tiles [][4]int, keyframe bool) {
	width := current.Rect.Dx()
	height := current.Rect.Dy()
	tilesX := (width + d.tileSize - 1) / d.tileSize
	tilesY := (height + d.tileSize - 1) / d.tileSize
	d.totalTiles = tilesX * tilesY

	keyframe = d.forceKey || d.previous == nil ||
		d.previous.Rect.Dx() != width || d.previous.Rect.Dy() != height ||
		d.framesSince >= streamKeyframeInterval
	if keyframe {
		tiles = make([][4]int, 0, d.totalTiles)
		for ty := 0; ty < tilesY; ty++ {
			for tx := 0; tx < tilesX; tx++ {
				x0 := tx * d.tileSize
				y0 := ty * d.tileSize
				tiles = append(tiles, [4]int{x0, y0, minInt(d.tileSize, width-x0), minInt(d.tileSize, height-y0)})
			}
		}
	} else {
		tiles = make([][4]int, 0, 32)
		for ty := 0; ty < tilesY; ty++ {
			for tx := 0; tx < tilesX; tx++ {
				x0 := tx * d.tileSize
				y0 := ty * d.tileSize
				w := minInt(d.tileSize, width-x0)
				h := minInt(d.tileSize, height-y0)
				if !streamTilesEqual(d.previous, current, x0, y0, w, h) {
					tiles = append(tiles, [4]int{x0, y0, w, h})
				}
			}
		}
	}

	// Copia o frame atual como referência da próxima comparação. A cópia é
	// necessária porque os produtores de captura reutilizam buffers.
	d.previous = cloneNRGBA(current)
	if keyframe {
		d.framesSince = 0
	} else {
		d.framesSince++
	}
	d.forceKey = false
	return tiles, keyframe
}

func streamTilesEqual(previous, current *image.NRGBA, x, y, w, h int) bool {
	for row := y; row < y+h; row++ {
		prevOffset := previous.PixOffset(x, row)
		curOffset := current.PixOffset(x, row)
		if !bytes.Equal(previous.Pix[prevOffset:prevOffset+w*4], current.Pix[curOffset:curOffset+w*4]) {
			return false
		}
	}
	return true
}

func cloneNRGBA(source *image.NRGBA) *image.NRGBA {
	clone := image.NewNRGBA(source.Rect)
	copy(clone.Pix, source.Pix)
	return clone
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// encodeStreamTiles codifica cada tile alterado em JPEG. A imagem precisa estar
// em NRGBA na resolução entregue. Tiles são independentes por construção e o
// encoder JPEG do Go é CPU-bound puro — sem SIMD, um frame cheio de alterações
// em 1080p domina o orçamento do frame quando serializado (gargalo observado
// na investigação de campo da 0.6.6, contraste com o libjpeg-turbo do agente
// DW Service). A codificação é paralelizada por tile entre os núcleos
// disponíveis, preservando a ordem determinística dos resultados.
func encodeStreamTiles(source *image.NRGBA, tiles [][4]int, quality int) ([]streamTileMeta, [][]byte, error) {
	metas := make([]streamTileMeta, len(tiles))
	payloads := make([][]byte, len(tiles))
	if len(tiles) == 0 {
		return metas, payloads, nil
	}
	encodeOne := func(index int) error {
		tile := tiles[index]
		region := image.Rect(tile[0], tile[1], tile[0]+tile[2], tile[1]+tile[3])
		sub := source.SubImage(region)
		var buffer bytes.Buffer
		if err := jpeg.Encode(&buffer, sub, &jpeg.Options{Quality: quality}); err != nil {
			return fmt.Errorf("codificar tile JPEG: %w", err)
		}
		metas[index] = streamTileMeta{X: tile[0], Y: tile[1], Width: tile[2], Height: tile[3], Length: buffer.Len()}
		payloads[index] = buffer.Bytes()
		return nil
	}
	workers := runtime.NumCPU()
	if workers > len(tiles) {
		workers = len(tiles)
	}
	if workers > 8 {
		workers = 8
	}
	if workers <= 1 {
		for index := range tiles {
			if err := encodeOne(index); err != nil {
				return nil, nil, err
			}
		}
		return metas, payloads, nil
	}
	jobs := make(chan int, len(tiles))
	for index := range tiles {
		jobs <- index
	}
	close(jobs)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			for index := range jobs {
				if errs[slot] != nil {
					continue
				}
				errs[slot] = encodeOne(index)
			}
		}(worker)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, nil, err
		}
	}
	return metas, payloads, nil
}

// scaleStreamSource reduz a captura para caber nos limites de entrega,
// preservando proporção. Se já couber, retorna a própria imagem convertida
// para NRGBA quando necessário.
func scaleStreamSource(source image.Image, maxWidth, maxHeight int) *image.NRGBA {
	bounds := source.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	targetW, targetH := width, height
	if width > maxWidth || height > maxHeight {
		scaleW := float64(maxWidth) / float64(width)
		scaleH := float64(maxHeight) / float64(height)
		scale := scaleW
		if scaleH < scaleW {
			scale = scaleH
		}
		targetW = int(float64(width)*scale + 0.5)
		targetH = int(float64(height)*scale + 0.5)
		if targetW < 1 {
			targetW = 1
		}
		if targetH < 1 {
			targetH = 1
		}
	}
	if targetW == width && targetH == height {
		if nrgba, ok := source.(*image.NRGBA); ok && nrgba.Rect.Min.X == 0 && nrgba.Rect.Min.Y == 0 {
			return nrgba
		}
		converted := image.NewNRGBA(image.Rect(0, 0, width, height))
		draw.Draw(converted, converted.Rect, source, bounds.Min, draw.Src)
		return converted
	}
	scaled := image.NewNRGBA(image.Rect(0, 0, targetW, targetH))
	draw.ApproxBiLinear.Scale(scaled, scaled.Rect, source, bounds, draw.Over, nil)
	return scaled
}

// encodeStreamMonitorArg transporta a seleção de monitor em um argumento de
// linha de comando sem espaços, aspas ou barras interpretáveis. O quinto
// argumento do helper é interno ao mesmo binário/versionamento do agente, mas
// a codificação também elimina qualquer risco de reparseamento do CreateProcess.
func encodeStreamMonitorArg(selection string) string {
	if selection == "" {
		selection = "primary"
	}
	return base64.RawURLEncoding.EncodeToString([]byte(selection))
}

func decodeStreamMonitorArg(encoded string) (string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(decoded) == 0 || len(decoded) > 128 {
		return "", fmt.Errorf("seleção interna de monitor inválida")
	}
	return string(decoded), nil
}

func parseStreamHelperParams(args []string) (streamParams, error) {
	if len(args) != 4 && len(args) != 5 {
		return streamParams{}, fmt.Errorf("parâmetros internos de streaming inválidos")
	}
	var fps, quality, maxWidth, maxHeight int
	if _, err := fmt.Sscanf(args[0], "%d", &fps); err != nil {
		return streamParams{}, fmt.Errorf("fps inválido")
	}
	if _, err := fmt.Sscanf(args[1], "%d", &quality); err != nil {
		return streamParams{}, fmt.Errorf("qualidade inválida")
	}
	if _, err := fmt.Sscanf(args[2], "%d", &maxWidth); err != nil {
		return streamParams{}, fmt.Errorf("largura máxima inválida")
	}
	if _, err := fmt.Sscanf(args[3], "%d", &maxHeight); err != nil {
		return streamParams{}, fmt.Errorf("altura máxima inválida")
	}
	params := normalizeStreamParams(streamParams{FPS: fps, Quality: quality, MaxWidth: maxWidth, MaxHeight: maxHeight})
	if len(args) == 5 {
		monitor, err := decodeStreamMonitorArg(args[4])
		if err != nil {
			return streamParams{}, err
		}
		params.Monitor = monitor
	}
	return params, nil
}

// jpegData verifica o magic number JPEG. Compartilhado entre captura e streaming.
func jpegData(data []byte) bool {
	return len(data) >= 2 && bytes.Equal(data[:2], []byte{0xff, 0xd8})
}

// streamCaptureFunc produz um frame da área de trabalho na resolução de
// origem. Implementações de plataforma mantêm suas conexões abertas entre
// chamadas (X11, GDI).
type streamCaptureFunc func(ctx context.Context) (image.Image, error)

// runStreamLoop é o coração do helper de streaming: captura em intervalos
// conforme fps, reduz para a resolução de entrega, diffa em tiles, codifica
// JPEG e escreve frames em output. Escuta control para ajustes e parada.
// Retorna quando stop é solicitado, stdin fecha, o contexto cancela ou a
// escrita/captura falha de forma irrecuperável. Falhas transitórias de
// captura são toleradas com retentativa no próximo tick.
func runStreamLoop(ctx context.Context, capture streamCaptureFunc, output io.Writer, control io.Reader, initial streamParams) error {
	params := normalizeStreamParams(initial)

	controlLines := make(chan streamParams, 8)
	controlCtx, stopControl := context.WithCancel(ctx)
	defer stopControl()
	go func() {
		defer close(controlLines)
		// O canal de controle é um pipe privado entre o agente e seu processo
		// filho — não é fronteira de segurança e não existe escrita externa.
		// Até a 0.7.0 um LimitReader de 64KB VITALÍCIO protegia o canal — cota
		// pensada para ajustes ocasionais de parâmetros, mas o input remoto
		// (0.6.5+) despeja eventos de mouse contínuos de ~160 bytes: segundos
		// de movimento esgotavam a cota, o decoder morria em EOF permanente e
		// a sessão inteira terminava — controle e vídeo. Removido na 0.7.1
		// após a investigação de campo expor o desenho incorreto.
		decoder := json.NewDecoder(control)
		for {
			var update streamParams
			if err := decoder.Decode(&update); err != nil {
				return
			}
			select {
			case controlLines <- update:
			case <-controlCtx.Done():
				return
			}
		}
	}()

	differ := newStreamDiffer()
	var sequence uint64
	var lastEmit time.Time

	// drainControl aplica todas as mensagens de controle pendentes. Retorna
	// false quando o encerramento foi solicitado ou o stdin fechou.
	drainControl := func() bool {
		for {
			select {
			case update, open := <-controlLines:
				if !open {
					return false
				}
				if update.Stop {
					return false
				}
				if update.Input != nil {
					injectStreamInput(update.Input)
				}
				resized := false
				if update.FPS > 0 {
					fps := update.FPS
					if fps > streamMaximumFPS {
						fps = streamMaximumFPS
					}
					params.FPS = fps
				}
				if update.Quality > 0 {
					quality := update.Quality
					if quality < minimumJPEGQuality {
						quality = minimumJPEGQuality
					}
					if quality > maximumJPEGQuality {
						quality = maximumJPEGQuality
					}
					if quality != params.Quality {
						params.Quality = quality
						resized = true
					}
				}
				if update.MaxWidth > 0 && update.MaxWidth != params.MaxWidth {
					params.MaxWidth = update.MaxWidth
					resized = true
				}
				if update.MaxHeight > 0 && update.MaxHeight != params.MaxHeight {
					params.MaxHeight = update.MaxHeight
					resized = true
				}
				// Pedido explícito de keyframe — o servidor o emite quando
				// descarta frames no relé: o descarte dessincroniza o estado
				// de tiles do visualizador (pipeline por diferença) e somente
				// um frame completo repara. O campo existia de ponta a ponta
				// mas o consumo aqui nunca tinha sido ligado — buracos de
				// imagem persistiam até o keyframe periódico, que sob fps
				// degradado pela congestão da transição de desktop seguro
				// podia demorar mais de um minuto.
				if update.Keyframe {
					resized = true
				}
				if resized {
					differ.invalidate()
				}
			default:
				return true
			}
		}
	}

	consecutiveCaptureFailures := 0
	for {
		if !drainControl() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		tickStart := time.Now()
		source, err := capture(ctx)
		if err != nil {
			// Falha de captura pode ser transitória (troca de sessão ou bloqueio
			// momentâneo). Falhas contínuas encerram o helper para que o serviço
			// reporte erro explícito em vez de manter uma sessão morta.
			consecutiveCaptureFailures++
			// 60 tentativas a 500ms ≈ 30s de tolerância. Transições de
			// desktop seguro (UAC, Ctrl+Alt+Del, logon/bloqueio) no Windows
			// produzem janelas de captura impossível bem maiores que os 5s
			// do limite anterior — a sessão morria exatamente no cenário que
			// a captura multi-desktop foi construída para atender, e o
			// visualizador ficava com a tela preta definitiva.
			if consecutiveCaptureFailures >= 60 {
				return fmt.Errorf("captura falhando continuamente: %w", err)
			}
			select {
			case <-time.After(500 * time.Millisecond):
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		}
		consecutiveCaptureFailures = 0
		captureMS := uint64(time.Since(tickStart).Milliseconds())

		encodeStart := time.Now()
		scaled := scaleStreamSource(source, params.MaxWidth, params.MaxHeight)
		tiles, keyframe := differ.diff(scaled)

		// Frames sem nenhuma mudança não trafegam; um heartbeat vazio por
		// segundo mantém a medição de fluxo viva no servidor e no navegador.
		if len(tiles) == 0 && time.Since(lastEmit) < streamHeartbeatInterval {
			sleepStreamTick(tickStart, params.FPS)
			continue
		}

		metas, payloads, err := encodeStreamTiles(scaled, tiles, params.Quality)
		if err != nil {
			return err
		}
		encodeMS := uint64(time.Since(encodeStart).Milliseconds())
		sequence++
		meta := streamFrameMeta{
			Sequence: sequence, Width: scaled.Rect.Dx(), Height: scaled.Rect.Dy(),
			Keyframe: keyframe, Tiles: metas, CaptureMS: captureMS, EncodeMS: encodeMS,
		}
		if meta.Tiles == nil {
			meta.Tiles = []streamTileMeta{}
		}
		if err := writeStreamFrame(output, meta, payloads); err != nil {
			return fmt.Errorf("escrever frame do streaming: %w", err)
		}
		lastEmit = time.Now()
		sleepStreamTick(tickStart, params.FPS)
	}
}

func sleepStreamTick(tickStart time.Time, fps int) {
	interval := time.Second / time.Duration(fps)
	elapsed := time.Since(tickStart)
	if elapsed < interval {
		time.Sleep(interval - elapsed)
	}
}

// streamControlWriter serializa escritas de controle no stdin do helper.
type streamControlWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *streamControlWriter) send(update streamParams) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	data, err := json.Marshal(update)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = w.writer.Write(data)
	return err
}

// sendInput serializa um evento de input remoto no protocolo de controle do
// helper — as chaves espelham o desserializador serde do helper Rust. Ambos
// os pipelines injetam desde 0.6.5/0.6.6: o backend h264 no helper Rust e o
// jpeg-tiles no injetor Go nativo (input_windows.go).
func (w *streamControlWriter) sendInput(event *agentv1.DesktopInputEvent) error {
	if event == nil {
		return nil
	}
	payload := map[string]any{
		"input": map[string]any{
			"type":         event.Type,
			"x":            event.X,
			"y":            event.Y,
			"button":       event.Button,
			"pressed":      event.Pressed,
			"wheel_delta":  event.WheelDelta,
			"scan_code":    event.ScanCode,
			"extended_key": event.ExtendedKey,
		},
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = w.writer.Write(data)
	return err
}

// compactCaptureError reduz mensagens operacionais a uma linha com limite de
// comprimento, segura para auditoria e telemetria de falha.
func compactCaptureError(err error, limit int) string {
	if err == nil {
		return "erro desconhecido"
	}
	message := strings.Join(strings.Fields(err.Error()), " ")
	if len([]rune(message)) > limit {
		runes := []rune(message)
		message = string(runes[:limit-1]) + "…"
	}
	return message
}

// Metadados de um quadro H.264 do helper nativo, mesmo envelope binário do
// pipeline de tiles: [u32 BE jsonlen][json][payload Annex-B].
type streamVideoMeta struct {
	Sequence  uint64 `json:"seq"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Keyframe  bool   `json:"keyframe,omitempty"`
	CaptureMS uint64 `json:"capture_ms"`
	EncodeMS  uint64 `json:"encode_ms"`
	// CaptureTS é o instante de captura do quadro no relógio monotônico do
	// helper (ms desde o início do processo). Serve exclusivamente para
	// medir deltas de tempo de captura entre quadros, independentemente das
	// rajadas introduzidas pela saída assíncrona do encoder e pelo transporte.
	CaptureTS uint64 `json:"ts,omitempty"`
}

// readStreamVideoFrame decodifica um quadro H.264 do stdout do helper nativo.
func readStreamVideoFrame(reader io.Reader) (streamVideoMeta, []byte, error) {
	var meta streamVideoMeta
	length := make([]byte, 4)
	if _, err := io.ReadFull(reader, length); err != nil {
		return meta, nil, err
	}
	metaLength := int(binary.BigEndian.Uint32(length[:]))
	if metaLength <= 0 || metaLength > 4096 {
		return meta, nil, fmt.Errorf("metadados de quadro de vídeo com tamanho inválido: %d", metaLength)
	}
	header := make([]byte, metaLength+4)
	copy(header, length)
	if _, err := io.ReadFull(reader, header[4:]); err != nil {
		return meta, nil, err
	}
	metaJSON := header[4:]
	if err := json.Unmarshal(metaJSON, &meta); err != nil {
		return meta, nil, fmt.Errorf("metadados de vídeo inválidos: %v", err)
	}
	// O payload Annex-B segue até o próximo cabeçalho: o helper escreve um
	// quadro por registro, sem comprimento explícito — então o comprimento
	// precisa estar nos metadados. O helper Rust registra o tamanho exato em
	// "len" para permitir o enquadramento.
	var lenField struct {
		Length int `json:"len"`
	}
	if err := json.Unmarshal(metaJSON, &lenField); err != nil || lenField.Length <= 0 || lenField.Length > 16*1024*1024 {
		return meta, nil, fmt.Errorf("comprimento de payload de vídeo inválido: %d", lenField.Length)
	}
	payload := make([]byte, lenField.Length)
	if _, err := io.ReadFull(reader, payload); err != nil {
		return meta, nil, err
	}
	return meta, payload, nil
}
