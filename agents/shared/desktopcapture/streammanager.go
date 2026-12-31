package desktopcapture

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

// DesktopStreamSink recebe frames e estados do streaming para encaminhamento
// ao servidor. Implementações devem tratar backpressure (o streamer já aplica
// descarte de frames obsoletos antes de chamar o sink, mas o sink não deve
// bloquear indefinidamente).
type DesktopStreamSink interface {
	EmitStreamFrame(frame *agentv1.DesktopStreamFrame)
	EmitVideoFrame(frame *agentv1.DesktopVideoFrame)
	EmitStreamState(state *agentv1.DesktopStreamState)
	EmitAudioChunk(chunk *agentv1.DesktopAudioChunk)
}

// desktopStreamProcess abstrai o processo helper de streaming em qualquer
// plataforma: pipes de controle/frames, encerramento e espera.
type desktopStreamProcess struct {
	Stdin  io.WriteCloser
	Stdout io.Reader
	Stderr io.Reader
	Kill   func() error
	Wait   func() error
}

type desktopStreamSession struct {
	id        string
	mechanism string
	codec     string
	monitor   string
	spawnedAt time.Time
	process   *desktopStreamProcess
	control   *streamControlWriter
	cancel    context.CancelFunc
	done      chan struct{}
	stopping  chan struct{}
	stopOnce  sync.Once
	// controls gerencia os helpers auxiliares da sessão (bloqueio de input
	// local, cortina de privacidade, áudio opt-in) — sempre encerrados com a
	// sessão; sink é guardado para a bomba de áudio.
	controls *sessionControls
	sink     DesktopStreamSink
}

// maxConcurrentDesktopStreams limita as sessões de streaming simultâneas do
// agente. Múltiplas sessões existem para operadores acompanhando sessões
// gráficas DISTINTAS do mesmo dispositivo (hosts multi-sessão/RDS, monitores
// separados) — cada uma custa um helper de captura inteiro no dispositivo.
// Múltiplos observadores da MESMA tela não custam sessão aqui: o servidor
// replica o fluxo para os visualizadores de uma única captura.
const maxConcurrentDesktopStreams = 4

// DesktopStreamer gerencia as sessões de streaming ativas do agente,
// indexadas pelo stream_id do protocolo.
type DesktopStreamer struct {
	mu       sync.Mutex
	sessions map[string]*desktopStreamSession
}

func NewDesktopStreamer() *DesktopStreamer {
	return &DesktopStreamer{}
}

// Pontos de injeção dos spawns de helper para testes do ciclo de vida do
// streamer — em produção valem as implementações reais de plataforma.
var (
	spawnDesktopStreamHelperFn     = spawnDesktopStreamHelper
	spawnDesktopStreamH264HelperFn = spawnDesktopStreamH264Helper
)

// StartStream seleciona a sessão gráfica, dispara o helper da plataforma e
// inicia o encaminhamento de frames. Erros de disponibilidade (sem sessão,
// mecanismo inaplicável, falha de spawn) retornam imediatamente; falhas
// posteriores do helper chegam de forma assíncrona pelo sink como state
// failed. O estado started é emitido quando o primeiro frame chega — prova
// real de que o pipeline de captura está produzindo.
func (s *DesktopStreamer) StartStream(ctx context.Context, request *agentv1.DesktopStreamStart, sink DesktopStreamSink) error {
	if request == nil || request.StreamId == "" {
		return fmt.Errorf("pedido de streaming inválido")
	}
	s.mu.Lock()
	if s.sessions == nil {
		s.sessions = map[string]*desktopStreamSession{}
	}
	if len(s.sessions) >= maxConcurrentDesktopStreams {
		s.mu.Unlock()
		return fmt.Errorf("limite de sessões de streaming simultâneas atingido neste agente")
	}
	if _, exists := s.sessions[request.StreamId]; exists {
		s.mu.Unlock()
		return fmt.Errorf("já existe uma sessão de streaming com este identificador neste agente")
	}
	s.sessions[request.StreamId] = nil
	s.mu.Unlock()

	params := normalizeStreamParams(streamParams{
		FPS:       int(request.TargetFps),
		Quality:   int(request.JpegQuality),
		MaxWidth:  int(request.MaxWidth),
		MaxHeight: int(request.MaxHeight),
	})
	params.BitrateKbps = int(request.BitrateKbps)
	if params.BitrateKbps <= 0 {
		params.BitrateKbps = 1500
	}
	params.Monitor = request.MonitorSelection
	params.Session = request.SessionSelection

	codec := request.Codec
	var process *desktopStreamProcess
	var mechanism string
	var err error
	spawnStart := time.Now()
	if codec == "h264" {
		// Codec H.264: pipeline exclusivamente Windows nesta etapa (Media
		// Foundation, ADR 0004). Outras plataformas recusam explicitamente.
		process, err = spawnDesktopStreamH264HelperFn(ctx, params)
		mechanism = "windows_mf_h264_helper"
	} else {
		codec = "jpeg-tiles"
		process, mechanism, err = spawnDesktopStreamHelperFn(ctx, params, request.Method)
	}
	if err != nil {
		return err
	}
	// O spawn mede a criação do processo na sessão do usuário (seleção de
	// sessão WTS, duplicação de token, CreateProcessAsUser) — etapa que
	// pode travar por segundos em campo e antes só aparecia como timeout
	// mudo no servidor.
	logStreamLine(request.StreamId, fmt.Sprintf("helper %s criado em %dms", mechanism, time.Since(spawnStart).Milliseconds()))

	sessionCtx, cancel := context.WithCancel(context.Background())
	session := &desktopStreamSession{
		id: request.StreamId, mechanism: mechanism, codec: codec, monitor: params.Monitor,
		spawnedAt: time.Now(), process: process,
		control: &streamControlWriter{writer: process.Stdin}, cancel: cancel, done: make(chan struct{}),
		stopping: make(chan struct{}),
		controls: &sessionControls{sessionSel: params.Session}, sink: sink,
	}
	s.mu.Lock()
	if _, exists := s.sessions[session.id]; !exists {
		// O placeholder do stream_id foi removido por um stop durante o
		// spawn do helper — a sessão nasce abortada.
		s.mu.Unlock()
		cancel()
		_ = process.Kill()
		return fmt.Errorf("sessão de streaming cancelada durante a inicialização")
	}
	s.sessions[session.id] = session
	s.mu.Unlock()

	go s.runSession(sessionCtx, session, sink)
	return nil
}

func (s *DesktopStreamer) UpdateStream(request *agentv1.DesktopStreamUpdate) {
	if request == nil {
		return
	}
	s.mu.Lock()
	active := s.sessions[request.StreamId]
	s.mu.Unlock()
	if active == nil {
		return
	}
	update := streamParams{
		FPS: int(request.TargetFps), Quality: int(request.JpegQuality),
		MaxWidth: int(request.MaxWidth), MaxHeight: int(request.MaxHeight),
		BitrateKbps: int(request.BitrateKbps), Keyframe: request.ForceKeyframe,
	}
	// Troca de monitor ao vivo: o campo optional evita reenviar a seleção em
	// updates de qualidade; o helper Rust recria o backend e força keyframe.
	if request.MonitorSelection != nil {
		update.Monitor = request.GetMonitorSelection()
	}
	_ = active.control.send(update)

	// Controles avançados de sessão (0.9.1): cada campo optional dispara o
	// helper correspondente na sessão gráfica alvo — fora do canal do helper
	// de vídeo porque o efeito é da sessão, não do pipeline de frames.
	if request.InputBlocked != nil {
		active.controls.applyInputBlock(request.GetInputBlocked(), int(request.GetInputBlockTimeoutSeconds()))
	}
	if request.PrivacyCurtain != nil {
		active.controls.applyCurtain(request.GetPrivacyCurtain())
	}
	if request.AudioEnabled != nil {
		active.controls.applyAudio(request.GetAudioEnabled(), active.id, active.sink)
	}
}

// SendInputEvent encaminha um evento de input remoto ao helper da sessão
// ativa. Eventos para sessão inexistente ou de outro stream são descartados
// silenciosamente — reordenação na borda de encerramento é benigna.
func (s *DesktopStreamer) SendInputEvent(event *agentv1.DesktopInputEvent) {
	if event == nil {
		return
	}
	// ctrl_alt_del não segue para o helper da sessão: a API SendSAS só é
	// honrada quando o chamador é um processo de serviço (evidência de campo
	// consistente — processo SYSTEM filho do serviço na sessão interativa tem
	// a chamada ignorada silenciosamente). Este processo é o serviço do
	// agente, então a sequência é acionada aqui mesmo.
	if event.Type == "ctrl_alt_del" {
		go invokeServiceSAS()
		return
	}
	s.mu.Lock()
	active := s.sessions[event.StreamId]
	s.mu.Unlock()
	if active == nil {
		return
	}
	_ = active.control.sendInput(event)
}

// StopStream encerra a sessão indicada — ou todas quando streamID é vazio.
// O encerramento final (state ended) continua sendo emitido pela goroutine
// de cada sessão, preservando estatísticas.
func (s *DesktopStreamer) StopStream(streamID, reason string) {
	s.mu.Lock()
	targets := make([]*desktopStreamSession, 0, len(s.sessions))
	for id, session := range s.sessions {
		if session == nil {
			// Placeholder de spawn em andamento: remove a reserva para o
			// StartStream abortar ao concluir a criação do helper.
			delete(s.sessions, id)
			continue
		}
		if streamID == "" || session.id == streamID {
			targets = append(targets, session)
		}
	}
	s.mu.Unlock()
	for _, active := range targets {
		active.stopOnce.Do(func() { close(active.stopping) })
		// stop explícito via controle; EOF subsequente reforça. Kill é a
		// contingência aplicada pela goroutine de sessão se o helper não sair.
		_ = active.control.send(streamParams{Stop: true})
		active.cancel()
	}
}

// StopAll encerra todas as sessões ativas, usado no encerramento do agente.
func (s *DesktopStreamer) StopAll() {
	s.StopStream("", "agent_shutdown")
}

func (s *DesktopStreamer) runSession(ctx context.Context, session *desktopStreamSession, sink DesktopStreamSink) {
	defer close(session.done)
	// Nenhum efeito local sobrevive à sessão: bloqueio de input, cortina e
	// áudio morrem junto, em qualquer caminho de saída.
	defer session.controls.closeAll()
	defer func() {
		s.mu.Lock()
		delete(s.sessions, session.id)
		s.mu.Unlock()
	}()

	// Drena stderr linha a linha para que o helper nunca bloqueie por pipe
	// cheio. Cada linha é repassada ao log do agente (stderr do processo —
	// o serviço Windows o redireciona para dmc-agent.log), e os últimos 4KB
	// alimentam o diagnóstico de falha enviado ao servidor. Antes, o stderr
	// do helper só aparecia quando a sessão já tinha falhado — marcos de
	// inicialização e erros transitórios ficavam invisíveis em campo.
	stderrDone := make(chan string, 1)
	go func() {
		buffer := make([]byte, 0, 2048)
		scanner := bufio.NewScanner(session.process.Stderr)
		scanner.Buffer(make([]byte, 0, 8192), 256*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if len(buffer)+len(line)+1 <= 4096 {
				if len(buffer) > 0 {
					buffer = append(buffer, '\n')
				}
				buffer = append(buffer, line...)
			}
			logStreamLine(session.id, "helper: "+line)
		}
		stderrDone <- string(buffer)
	}()

	var framesSent, bytesSent uint64
	started := false
	streamErr := error(nil)
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- session.process.Wait()
	}()

	// killTimer garante que o helper não sobreviva ao cancelamento: após a
	// graça do stop gracioso, o processo é terminado à força.
	killTimer := time.NewTimer(8 * time.Hour)
	killTimer.Stop()
	go func() {
		select {
		case <-ctx.Done():
			time.AfterFunc(1500*time.Millisecond, func() { _ = session.process.Kill() })
		case <-session.done:
		}
	}()
	_ = killTimer

	// Cursor em canal separado, amostrado a ~30Hz enquanto a sessão vive:
	// independe da taxa de quadros e restaura a visibilidade do cursor no
	// backend DXGI, que não o inclui na imagem capturada.
	go runCursorPoller(ctx, session.id, session.monitor, sink)

	if session.codec == "h264" {
		s.readH264Loop(ctx, session, sink, &framesSent, &bytesSent, &started, &streamErr)
	} else {
		s.readTilesLoop(ctx, session, sink, &framesSent, &bytesSent, &started, &streamErr)
	}

	// Encerra o helper se ainda estiver vivo e aguarda a saída com graça curta.
	_ = session.process.Stdin.Close()
	select {
	case <-waitDone:
	case <-time.After(2 * time.Second):
		_ = session.process.Kill()
		<-waitDone
	}
	stderrText := <-stderrDone

	state := "ended"
	errorMessage := ""
	if streamErr != nil {
		state = "failed"
		errorMessage = compactCaptureError(streamErr, 200)
	} else if !started && stderrText != "" {
		state = "failed"
		errorMessage = compactCaptureError(fmt.Errorf("%s", stderrText), 200)
	}
	sink.EmitStreamState(&agentv1.DesktopStreamState{
		StreamId: session.id, State: state, Error: errorMessage, Mechanism: session.mechanism,
		FramesSent: framesSent, BytesSent: bytesSent, TimestampMs: time.Now().UnixMilli(),
		AudioState: session.controls.lastAudioState(),
	})
	logStreamLine(session.id, fmt.Sprintf("sessão encerrada state=%s frames=%d erro=%q", state, framesSent, errorMessage))
}

// logStreamLine grava uma linha de diagnóstico de streaming no stderr do
// agente — destino que o serviço Windows redireciona para dmc-agent.log e
// o modo console exibe direto. Os marcos de tempo do lado do agente e o
// stderr repassado do helper ficam lado a lado no mesmo arquivo, o que
// permite reconstruir onde o tempo foi gasto numa inicialização lenta.
func logStreamLine(streamID, message string) {
	fmt.Fprintf(os.Stderr, "%s stream %s: %s\n", time.Now().Format("2006-01-02T15:04:05.000-07:00"), streamID, message)
}

// readTilesLoop consome o pipeline de tiles JPEG do stdout do helper.
func (s *DesktopStreamer) readTilesLoop(ctx context.Context, session *desktopStreamSession, sink DesktopStreamSink, framesSent, bytesSent *uint64, started *bool, streamErr *error) {
	for {
		meta, tiles, err := readStreamFrame(session.process.Stdout)
		if err != nil {
			if ctx.Err() == nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				*streamErr = fmt.Errorf("ler frames do helper de streaming: %v", err)
			} else if ctx.Err() == nil && !*started {
				*streamErr = fmt.Errorf("helper de streaming encerrou antes de produzir frames")
			}
			return
		}
		if !*started {
			*started = true
			logStreamLine(session.id, fmt.Sprintf("primeiro quadro em %dms", time.Since(session.spawnedAt).Milliseconds()))
			sink.EmitStreamState(&agentv1.DesktopStreamState{
				StreamId: session.id, State: "started", Mechanism: session.mechanism,
				TimestampMs: time.Now().UnixMilli(), Monitors: streamMonitorInfos(),
			})
		}
		frame := &agentv1.DesktopStreamFrame{
			StreamId: session.id, Sequence: meta.Sequence,
			Width: uint32(meta.Width), Height: uint32(meta.Height), Keyframe: meta.Keyframe,
			CaptureDurationMs: meta.CaptureMS, EncodeDurationMs: meta.EncodeMS,
			TimestampMs: time.Now().UnixMilli(),
		}
		for index, tile := range meta.Tiles {
			frame.Tiles = append(frame.Tiles, &agentv1.DesktopStreamTile{
				X: uint32(tile.X), Y: uint32(tile.Y), Width: uint32(tile.Width), Height: uint32(tile.Height),
				Jpeg: tiles[index],
			})
			*bytesSent += uint64(tile.Length)
		}
		*framesSent++
		sink.EmitStreamFrame(frame)
	}
}

// readH264Loop consome o pipeline H.264 do helper nativo: cada registro é um
// access unit Annex-B pronto para repacotização RTP no servidor. O sink aplica
// a mesma disciplina de frescor do pipeline de tiles na fila do canal.
func (s *DesktopStreamer) readH264Loop(ctx context.Context, session *desktopStreamSession, sink DesktopStreamSink, framesSent, bytesSent *uint64, started *bool, streamErr *error) {
	for {
		meta, payload, err := readStreamVideoFrame(session.process.Stdout)
		if err != nil {
			if ctx.Err() == nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				*streamErr = fmt.Errorf("ler quadros de vídeo do helper h264: %v", err)
			} else if ctx.Err() == nil && !*started {
				*streamErr = fmt.Errorf("helper h264 encerrou antes de produzir quadros")
			}
			return
		}
		if !*started {
			*started = true
			logStreamLine(session.id, fmt.Sprintf("primeiro quadro em %dms", time.Since(session.spawnedAt).Milliseconds()))
			sink.EmitStreamState(&agentv1.DesktopStreamState{
				StreamId: session.id, State: "started", Mechanism: session.mechanism,
				TimestampMs: time.Now().UnixMilli(), Monitors: streamMonitorInfos(),
			})
		}
		*bytesSent += uint64(len(payload))
		*framesSent++
		// O instante de captura produzido pelo helper (relógio monotônico
		// próprio, em ms) preserva o pacing real mesmo quando o encoder
		// entrega quadros em rajadas: deltas sobre esse valor refletem o tempo
		// de captura, não o de transporte. Helpers antigos sem o campo caem no
		// fallback de relógio local.
		var captureTS int64
		if meta.CaptureTS > 0 {
			captureTS = int64(meta.CaptureTS)
		} else {
			captureTS = time.Now().UnixMilli()
		}
		sink.EmitVideoFrame(&agentv1.DesktopVideoFrame{
			StreamId: session.id, Sequence: meta.Sequence,
			Width: uint32(meta.Width), Height: uint32(meta.Height), Keyframe: meta.Keyframe,
			Annexb:            payload,
			CaptureDurationMs: meta.CaptureMS, EncodeDurationMs: meta.EncodeMS,
			TimestampMs: captureTS,
		})
		// Descarte na fila do canal corrompe a cadeia de referência do
		// bitstream: o sink sinaliza e o encoder força keyframe imediato,
		// limitando a recuperação a um intervalo de quadro.
		if recovery, ok := sink.(interface{ ConsumeKeyframeRecoveryRequest() bool }); ok && recovery.ConsumeKeyframeRecoveryRequest() {
			_ = session.control.send(streamParams{Keyframe: true})
		}
	}
}
