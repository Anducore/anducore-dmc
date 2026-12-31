package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/pion/ice/v4"
	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/updatemeta"

	storegen "github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

// minimumDesktopControlAgentVersion é a versão mínima do agente capaz de
// injetar input remoto — agentes anteriores descartam o envelope por
// desconhecê-lo, e a recusa explícita aqui evita a ilusão de controle.
const minimumDesktopControlAgentVersion = "0.6.0"

// minimumTilesDesktopControlAgentVersion é a versão mínima do agente cujo
// helper jpeg-tiles injeta input — a injeção no pipeline de compatibilidade
// chega depois da do backend H.264.
const minimumTilesDesktopControlAgentVersion = "0.6.5"

// Gateway WebRTC da perna servidor↔navegador (ADR 0004). O agente produz o
// bitstream H.264 e o envia pelo canal WSS autenticado; este gateway repacotiza
// os NAL units em RTP e os entrega ao navegador por WebRTC — decode por
// hardware, jitter buffer e adaptação a perda nativos do browser. O agente não
// fala WebRTC: zero requisito novo de rede/firewall na perna do dispositivo.

type rtcGateway struct {
	api    *webrtc.API
	udpMux ice.UDPMux
}

// close encerra o multiplexador UDP do gateway. Em produção o gateway vive
// pelo processo inteiro; o fechamento existe para testes, que criam várias
// instâncias de servidor na mesma máquina.
func (g *rtcGateway) close() {
	if g.udpMux != nil {
		_ = g.udpMux.Close()
	}
}

func newRTCGateway(udpPort int) (*rtcGateway, error) {
	mediaEngine := &webrtc.MediaEngine{}
	// Registra H.264 nos perfis constrained baseline e high para maximizar a
	// correspondência com as ofertas dos navegadores. O bitstream real é
	// produzido pelo encoder Media Foundation do dispositivo; browsers
	// modernos decodificam o perfil efetivo independentemente do anunciado.
	for _, fmtp := range []string{
		"level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
		"level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=640c1f",
	} {
		if err := mediaEngine.RegisterCodec(webrtc.RTPCodecParameters{
			RTPCodecCapability: webrtc.RTPCodecCapability{
				MimeType:     webrtc.MimeTypeH264,
				ClockRate:    90000,
				SDPFmtpLine:  fmtp,
				RTCPFeedback: []webrtc.RTCPFeedback{{Type: "nack"}, {Type: "nack", Parameter: "pli"}, {Type: "goog-remb"}},
			},
			PayloadType: 0,
		}, webrtc.RTPCodecTypeVideo); err != nil {
			return nil, fmt.Errorf("registrar codec H.264: %w", err)
		}
	}
	interceptorRegistry := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(mediaEngine, interceptorRegistry); err != nil {
		return nil, fmt.Errorf("registrar interceptors padrão: %w", err)
	}
	settingEngine := webrtc.SettingEngine{}
	udpMux, err := ice.NewMultiUDPMuxFromPort(udpPort)
	if err != nil {
		return nil, fmt.Errorf("abrir porto UDP %d do gateway WebRTC: %w", udpPort, err)
	}
	settingEngine.SetICEUDPMux(udpMux)
	// ICE-lite: o gateway atua somente como answeredor, coerente com a
	// topologia self-hosted em que a perna servidor↔navegador presume
	// alcançabilidade direta (LAN/VPN). Sem STUN/TURN nesta etapa.
	settingEngine.SetLite(true)
	api := webrtc.NewAPI(
		webrtc.WithMediaEngine(mediaEngine),
		webrtc.WithSettingEngine(settingEngine),
		webrtc.WithInterceptorRegistry(interceptorRegistry),
	)
	return &rtcGateway{api: api, udpMux: udpMux}, nil
}

// Mensagens de sinalização trocadas no WebSocket do visualizador RTC.
type rtcSignalMessage struct {
	Type        string          `json:"type"`
	SDP         string          `json:"sdp,omitempty"`
	Candidate   json.RawMessage `json:"candidate,omitempty"`
	Error       string          `json:"error,omitempty"`
	FPS         int             `json:"fps,omitempty"`
	BitrateKbps int             `json:"bitrate_kbps,omitempty"`
	MeasuredFPS float64         `json:"measured_fps,omitempty"`
	DecodeMS    float64         `json:"decode_ms,omitempty"`
	// Controle remoto: set_control carrega Enabled; control devolve o estado
	// efetivo ao operador; input carrega um evento de input a injetar.
	// monitor carrega a troca de monitor em sessão viva (0.8.10+).
	// control_handoff carrega Accept na resposta de cessão (modo exclusive).
	Enabled          bool           `json:"enabled,omitempty"`
	Accept           bool           `json:"accept,omitempty"`
	Input            *rtcInputEvent `json:"input,omitempty"`
	MonitorSelection string         `json:"monitor_selection,omitempty"`
	TimeoutSeconds   int            `json:"timeout_seconds,omitempty"`
	UntilMs          int64          `json:"until_ms,omitempty"`
}

// rtcInputEvent é o evento de input remoto vindo do navegador, espelhando
// DesktopInputEvent do canal do agente. Coordenadas normalizadas em [0,1]
// relativas à imagem de vídeo entregue.
type rtcInputEvent struct {
	Kind        string  `json:"kind"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Button      uint32  `json:"button"`
	Pressed     bool    `json:"pressed"`
	WheelDelta  int32   `json:"wheel_delta"`
	ScanCode    uint32  `json:"scan_code"`
	ExtendedKey bool    `json:"extended_key"`
}

// rtcViewer encapsula o PeerConnection de um visualizador e a track RTP.
type rtcViewer struct {
	id             string
	pc             *webrtc.PeerConnection
	track          *webrtc.TrackLocalStaticSample
	conn           *websocket.Conn
	connected      chan struct{}
	closed         chan struct{}
	closeOnce      sync.Once
	writeMu        sync.Mutex
	mu             sync.Mutex
	wroteKeyframe  bool
	userID         string
	userName       string
	controlEnabled bool
}

// writeSignal serializa escritas de sinalização no WebSocket — gorilla exige
// um único escritor concorrente. Estados da sessão e candidatos ICE chegam de
// goroutines distintas.
func (v *rtcViewer) writeSignal(message rtcSignalMessage) {
	v.writeMu.Lock()
	defer v.writeMu.Unlock()
	_ = v.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = v.conn.WriteJSON(message)
}

// notifyState espelha os eventos de estado da sessão no canal de sinalização,
// mesmo vocabulário do visualizador de tiles.
func (v *rtcViewer) notifyState(state, message, mechanism string, monitors []*agentv1.DesktopMonitorInfo) {
	payload := map[string]any{"type": "state", "state": state}
	if message != "" {
		payload["error"] = message
	}
	if mechanism != "" {
		payload["mechanism"] = mechanism
	}
	if len(monitors) > 0 {
		payload["monitors"] = monitors
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	v.writeMu.Lock()
	defer v.writeMu.Unlock()
	_ = v.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_ = v.conn.WriteMessage(websocket.TextMessage, data)
}

// sendJSON entrega uma mensagem JSON arbitrária no canal de sinalização —
// usada pelos tipos novos da arbitragem multi-visualizador que não existem
// como campos do rtcSignalMessage.
func (v *rtcViewer) sendJSON(payload map[string]any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	v.writeMu.Lock()
	defer v.writeMu.Unlock()
	_ = v.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_ = v.conn.WriteMessage(websocket.TextMessage, data)
}

func (s *Server) handleDesktopStreamRTC(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	session := s.desktopStreams.get(chi.URLParam(r, "streamId"))
	if session == nil || session.deviceID != deviceID {
		writeError(w, http.StatusNotFound, "stream_not_found", "sessão de visualização remota não encontrada")
		return
	}
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if status, code, message := s.validateDeviceRemoteAccess(r.Context(), current.User, device, remoteAccessPermissionDesktop); code != "" {
		writeError(w, status, code, message)
		return
	}
	if s.rtc == nil {
		writeError(w, http.StatusConflict, "rtc_unavailable", "o gateway WebRTC não está habilitado neste servidor (webrtc_udp_port)")
		return
	}
	if session.codec != "h264" {
		writeError(w, http.StatusConflict, "codec_mismatch", "esta sessão não usa codec h264; anexe pelo WebSocket de tiles")
		return
	}
	// Multi-visualizador: cada conexão RTC cria seu próprio PeerConnection e
	// recebe o fluxo replicado — o limite protege o relé.
	s.desktopStreams.mu.Lock()
	if session.viewerCountLocked() >= maxDesktopViewersPerSession {
		s.desktopStreams.mu.Unlock()
		writeError(w, http.StatusTooManyRequests, "viewer_limit_reached", "esta sessão já atingiu o limite de visualizadores")
		return
	}
	s.desktopStreams.mu.Unlock()

	upgrader := websocket.Upgrader{
		ReadBufferSize:  8192,
		WriteBufferSize: 8192,
		CheckOrigin: func(request *http.Request) bool {
			return terminalOriginAllowed(request, s.cfg.PublicURL)
		},
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(256 * 1024)
	s.runRTCViewer(r.Context(), conn, session, device, current.User)
}

func (s *Server) runRTCViewer(ctx context.Context, conn *websocket.Conn, session *desktopStreamSession, device storegen.Device, user storegen.User) {
	deviceID := device.ID
	defer conn.Close()
	// Todas as escritas no canal passam pelo writeSignal do viewer após sua
	// criação; antes disso ainda não há goroutines concorrentes de escrita.
	var viewerRef *rtcViewer
	fail := func(err error) {
		if v := viewerRef; v != nil {
			v.writeSignal(rtcSignalMessage{Type: "error", Error: err.Error()})
			return
		}
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = conn.WriteJSON(rtcSignalMessage{Type: "error", Error: err.Error()})
	}

	pc, err := s.rtc.api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		fail(fmt.Errorf("criar peer connection: %w", err))
		return
	}
	track, err := webrtc.NewTrackLocalStaticSample(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264, ClockRate: 90000},
		"video", "dmc-desktop-"+session.id,
	)
	if err != nil {
		fail(fmt.Errorf("criar track de vídeo: %w", err))
		_ = pc.Close()
		return
	}
	rtpSender, err := pc.AddTrack(track)
	if err != nil {
		fail(fmt.Errorf("anexar track: %w", err))
		_ = pc.Close()
		return
	}

	viewerID, idErr := auth.NewID("viewer")
	if idErr != nil {
		fail(idErr)
		_ = pc.Close()
		return
	}
	viewer := &rtcViewer{
		id: viewerID, pc: pc, track: track, conn: conn, connected: make(chan struct{}), closed: make(chan struct{}),
		userID: user.ID, userName: remoteAccessRequesterName(user),
	}
	viewerRef = viewer

	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateConnected {
			close(viewer.connected)
			// Visualizador recém-conectado precisa de um IDR para iniciar o
			// decode — o bitstream H.264 não permite entrada no meio do GOP.
			s.requestDesktopStreamKeyframe(session, deviceID)
		}
		if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed {
			viewer.closeOnce.Do(func() { close(viewer.closed) })
		}
	})
	// Drena RTCP e reage a PLI com pedido de keyframe ao agente.
	go func() {
		buffer := make([]byte, 1500)
		for {
			n, _, err := rtpSender.Read(buffer)
			if err != nil {
				return
			}
			packets, err := rtcp.Unmarshal(buffer[:n])
			if err != nil {
				continue
			}
			for _, packet := range packets {
				if _, isPLI := packet.(*rtcp.PictureLossIndication); isPLI {
					s.requestDesktopStreamKeyframe(session, deviceID)
				}
			}
		}
	}()

	pc.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate == nil {
			return
		}
		if payload, err := json.Marshal(candidate.ToJSON()); err == nil {
			viewer.writeSignal(rtcSignalMessage{Type: "ice", Candidate: payload})
		}
	})

	s.desktopStreams.mu.Lock()
	if session.viewerCountLocked() >= maxDesktopViewersPerSession {
		s.desktopStreams.mu.Unlock()
		_ = pc.Close()
		return
	}
	session.h264Viewers[viewer.id] = viewer
	session.noViewerSince = time.Time{}
	alreadyStarted := session.state == "started"
	s.desktopStreams.mu.Unlock()

	// Visualizador que conecta depois do started precisa do estado imediato,
	// mesmo desenho do pipeline de tiles.
	if alreadyStarted {
		viewer.notifyState("started", "", session.mechanism, session.monitors)
	}
	s.broadcastViewerRoster(session)

	defer func() {
		s.desktopStreams.mu.Lock()
		if session.h264Viewers[viewer.id] == viewer {
			delete(session.h264Viewers, viewer.id)
		}
		sessionEmpty := !session.hasViewersLocked()
		if sessionEmpty {
			session.noViewerSince = time.Now()
		}
		effects := s.controlEffectsAfterViewerLeftLocked(session, viewer.userID)
		effects.sessionEmpty = sessionEmpty
		s.desktopStreams.mu.Unlock()
		_ = pc.Close()
		s.deliverControlEffects(session, effects)
		// A saída do último visualizador encerra a sessão, mesmo desenho do
		// pipeline de tiles: captura sem observador não deve continuar.
		if sessionEmpty && (session.state == "starting" || session.state == "started") {
			_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamStop{
				DesktopStreamStop: &agentv1.DesktopStreamStop{StreamId: session.id, Reason: "viewer_disconnect"},
			}})
			s.finishDesktopStream(session.id, "ended", "visualizador desconectado", nil)
		}
	}()

	// Loop de sinalização: a primeira mensagem relevante é a oferta SDP.
	for {
		var message rtcSignalMessage
		if err := conn.ReadJSON(&message); err != nil {
			return
		}
		switch message.Type {
		case "offer":
			if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: message.SDP}); err != nil {
				fail(fmt.Errorf("aplicar oferta: %w", err))
				return
			}
			answer, err := pc.CreateAnswer(nil)
			if err != nil {
				fail(fmt.Errorf("criar resposta: %w", err))
				return
			}
			if err := pc.SetLocalDescription(answer); err != nil {
				fail(fmt.Errorf("aplicar resposta local: %w", err))
				return
			}
			viewer.writeSignal(rtcSignalMessage{Type: "answer", SDP: pc.LocalDescription().SDP})
		case "ice":
			if len(message.Candidate) == 0 {
				continue
			}
			var init webrtc.ICECandidateInit
			if err := json.Unmarshal(message.Candidate, &init); err != nil {
				continue
			}
			// Candidatos atrasados após o fechamento são normais; ignora erros.
			_ = pc.AddICECandidate(init)
		case "stats":
			s.adaptDesktopStream(session, message.MeasuredFPS, message.DecodeMS)
		case "set_params":
			fps := message.FPS
			bitrate := message.BitrateKbps
			if fps < 0 || fps > desktopStreamMaxFPS || bitrate < 0 || bitrate > 20000 {
				continue
			}
			if fps > 0 || bitrate > 0 {
				s.desktopStreams.mu.Lock()
				if fps > 0 {
					session.fps = fps
					session.ceilingFPS = fps
				}
				if bitrate > 0 {
					session.bitrateKbps = bitrate
					session.initialBitrateKbps = bitrate
				}
				session.adaptGoodWindows = 0
				s.desktopStreams.mu.Unlock()
			}
			_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
				DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: session.id, TargetFps: uint32(fps), BitrateKbps: uint32(bitrate)},
			}})
		case "set_control":
			// Habilitação consciente de injeção de input: exige a permissão
			// específica desktop_control, separada da permissão de visualizar,
			// e cada transição é auditada conforme a especificação.
			if status, code, message := s.validateDeviceRemoteAccess(ctx, user, device, remoteAccessPermissionDesktopControl); code != "" {
				_ = status
				viewer.writeSignal(rtcSignalMessage{Type: "error", Error: message})
				continue
			}
			if message.Enabled {
				if !device.AgentVersion.Valid || device.AgentVersion.String == "" {
					viewer.writeSignal(rtcSignalMessage{Type: "error", Error: "controle remoto exige agente na versão " + minimumDesktopControlAgentVersion + " ou superior"})
					continue
				}
				comparison, cmpErr := updatemeta.CompareVersions(device.AgentVersion.String, minimumDesktopControlAgentVersion)
				if cmpErr != nil || comparison < 0 {
					viewer.writeSignal(rtcSignalMessage{Type: "error", Error: "controle remoto exige agente na versão " + minimumDesktopControlAgentVersion + " ou superior"})
					continue
				}
			}
			// Arbitragem por visualizador: no modo shared este flag habilita
			// só a própria conexão; no exclusive pode conceder o controle,
			// liberá-lo ou gerar um pedido de cessão ao controlador atual.
			effects := s.applySetControl(session, viewer.id, user.ID, viewer.userName, message.Enabled)
			s.deliverControlEffects(session, effects)
		case "control_handoff":
			effects := s.applyControlHandoff(session, viewer.id, message.Accept)
			s.deliverControlEffects(session, effects)
		case "monitor":
			// Troca de monitor em sessão viva: mesmo gate da variante de tiles —
			// a seleção é validada contra o vocabulário e o agente precisa da
			// 0.8.10, quando o helper aprendeu a reconstruir o backend em voo.
			sel := strings.TrimSpace(message.MonitorSelection)
			if !desktopStreamMonitorSelectionValid(sel) {
				viewer.writeSignal(rtcSignalMessage{Type: "error", Error: "seleção de monitor inválida"})
				continue
			}
			comparison, cmpErr := updatemeta.CompareVersions(device.AgentVersion.String, minimumDesktopLiveMonitorAgentVersion)
			if !device.AgentVersion.Valid || cmpErr != nil || comparison < 0 {
				viewer.writeSignal(rtcSignalMessage{Type: "error", Error: "troca de monitor ao vivo exige agente na versão " + minimumDesktopLiveMonitorAgentVersion + " ou superior"})
				continue
			}
			s.desktopStreams.mu.Lock()
			previous := session.monitorSelection
			session.monitorSelection = sel
			s.desktopStreams.mu.Unlock()
			if previous != sel {
				s.audit(context.Background(), sql.NullString{String: user.ID, Valid: true}, "device.desktop_stream_monitor_changed", "device", deviceID, map[string]any{
					"stream_id": session.id, "monitor_selection": sel, "previous": previous,
				}, "")
				monitorSel := sel
				_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
					DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: session.id, MonitorSelection: &monitorSel},
				}})
			}
			s.broadcastSessionJSON(session, map[string]any{"type": "monitor", "error": sel})
		case "set_input_block":
			untilMs, problem := s.setDesktopStreamInputBlock(ctx, user, session, device, message.Enabled, message.TimeoutSeconds)
			if problem != "" {
				viewer.writeSignal(rtcSignalMessage{Type: "error", Error: problem})
				continue
			}
			s.broadcastSessionJSON(session, map[string]any{"type": "input_block", "enabled": message.Enabled, "until_ms": untilMs})
		case "set_privacy_curtain":
			if problem := s.setDesktopStreamPrivacyCurtain(ctx, user, session, device, message.Enabled); problem != "" {
				viewer.writeSignal(rtcSignalMessage{Type: "error", Error: problem})
				continue
			}
			s.broadcastSessionJSON(session, map[string]any{"type": "privacy_curtain", "enabled": message.Enabled})
		case "set_audio":
			if problem := s.setDesktopStreamAudio(ctx, user, session, device, message.Enabled); problem != "" {
				viewer.writeSignal(rtcSignalMessage{Type: "error", Error: problem})
				continue
			}
			s.broadcastSessionJSON(session, map[string]any{"type": "audio", "enabled": message.Enabled})
		case "input":
			if message.Input == nil {
				continue
			}
			// Gate por visualizador: shared exige o flag da própria conexão;
			// exclusive exige ser o controlador corrente da sessão.
			if !s.viewerMayInput(session, viewer.id) {
				continue
			}
			s.desktopStreams.mu.Lock()
			session.inputSequence++
			sequence := session.inputSequence
			s.desktopStreams.mu.Unlock()
			event := message.Input
			_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopInputEvent{
				DesktopInputEvent: &agentv1.DesktopInputEvent{
					StreamId: session.id, Type: event.Kind, X: event.X, Y: event.Y,
					Button: event.Button, Pressed: event.Pressed, WheelDelta: event.WheelDelta,
					ScanCode: event.ScanCode, ExtendedKey: event.ExtendedKey, Sequence: sequence,
				},
			}})
		}
	}
}

// relayDesktopVideoFrame repacotiza um quadro H.264 recebido do agente na
// track RTP do visualizador. O payloader H.264 do pion aceita o formato
// Annex-B e produz a fragmentação STAP-A/FU-A conforme a MTU.
func (s *Server) relayDesktopVideoFrame(deviceID string, frame *agentv1.DesktopVideoFrame) {
	if frame == nil || len(frame.GetAnnexb()) == 0 {
		return
	}
	manager := s.desktopStreams
	manager.mu.Lock()
	session := manager.sessions[frame.StreamId]
	if session == nil || session.deviceID != deviceID || (session.state != "starting" && session.state != "started") {
		manager.mu.Unlock()
		return
	}
	session.framesReceived++
	session.width = frame.GetWidth()
	session.height = frame.GetHeight()
	session.lastFrameAt = time.Now()
	session.lastSequence = frame.GetSequence()
	session.bytesReceived += uint64(len(frame.GetAnnexb()))
	viewers := make([]*rtcViewer, 0, len(session.h264Viewers))
	for _, viewer := range session.h264Viewers {
		viewers = append(viewers, viewer)
	}
	lastSampleAt := session.lastVideoSampleAt
	session.lastVideoSampleAt = time.Now()
	prevCaptureTsMs := session.lastVideoCaptureTsMs
	if frame.GetTimestampMs() > 0 {
		session.lastVideoCaptureTsMs = frame.GetTimestampMs()
	}
	manager.mu.Unlock()

	if len(viewers) == 0 {
		return
	}

	// Pacing por tempo de captura: o encoder do agente é assíncrono e entrega
	// quadros em rajadas, então medir o espaçamento pela chegada ao relay
	// produziria timestamps RTP incorretos — quadros renderizados em sequência
	// comprimida seguida de congelamento, percebidos como saltos temporais.
	// TimestampMs carrega o relógio monotônico de captura do helper; deltas
	// sobre ele preservam o ritmo real de produção. O fallback por chegada
	// cobre agentes antigos sem o campo.
	duration := time.Second / 30
	if captureTsMs := frame.GetTimestampMs(); captureTsMs > 0 && prevCaptureTsMs > 0 {
		if deltaMs := captureTsMs - prevCaptureTsMs; deltaMs > 0 && deltaMs < 2000 {
			duration = time.Duration(deltaMs) * time.Millisecond
		}
	} else if !lastSampleAt.IsZero() {
		if delta := time.Since(lastSampleAt); delta > 0 && delta < 2*time.Second {
			duration = delta
		}
	}

	relayed := 0
	for _, viewer := range viewers {
		// Só escreve quando o peer está conectado; antes disso os frames
		// seriam descartados na negociação DTLS de qualquer forma.
		select {
		case <-viewer.connected:
		default:
			continue
		}
		// Bitstream H.264 não permite entrada no meio do GOP: cada
		// visualizador só começa a escrever na track a partir do primeiro
		// keyframe visto por ELE — quem entra no meio do GOP espera o
		// próximo IDR (pedido ao agente na conexão do peer).
		viewer.mu.Lock()
		if frame.GetKeyframe() {
			viewer.wroteKeyframe = true
		}
		started := viewer.wroteKeyframe
		viewer.mu.Unlock()
		if !started {
			continue
		}
		if err := viewer.track.WriteSample(media.Sample{Data: frame.GetAnnexb(), Duration: duration}); err != nil {
			continue
		}
		relayed++
	}
	if relayed == 0 {
		return
	}
	manager.mu.Lock()
	if current := manager.sessions[frame.StreamId]; current != nil {
		current.framesRelayed += uint64(relayed)
	}
	manager.mu.Unlock()
}

func (s *Server) requestDesktopStreamKeyframe(session *desktopStreamSession, deviceID string) {
	_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
		DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: session.id, ForceKeyframe: true},
	}})
}

// relayDesktopCursorUpdate encaminha posição/forma do cursor ao visualizador
// pelo próprio WebSocket de sinalização RTC: mensagens minúsculas em alta
// taxa, sobrepostas ao vídeo no navegador. O descarte antes da conexão é
// natural — posição de cursor é estado instantâneo, não histórico.
func (s *Server) relayDesktopCursorUpdate(deviceID string, update *agentv1.DesktopCursorUpdate) {
	if update == nil {
		return
	}
	manager := s.desktopStreams
	manager.mu.Lock()
	session := manager.sessions[update.StreamId]
	if session == nil || session.deviceID != deviceID {
		manager.mu.Unlock()
		return
	}
	tilesViewers := make([]*desktopStreamViewer, 0, len(session.viewers))
	for _, viewer := range session.viewers {
		tilesViewers = append(tilesViewers, viewer)
	}
	rtcViewers := make([]*rtcViewer, 0, len(session.h264Viewers))
	for _, viewer := range session.h264Viewers {
		rtcViewers = append(rtcViewers, viewer)
	}
	manager.mu.Unlock()
	if len(tilesViewers) > 0 {
		// Modo compatibilidade: o cursor trafega pela fila tipada do canal de
		// tiles como mensagem de texto. Descarte quando congestionada é
		// correto — posição de cursor é estado instantâneo, não histórico.
		payload := map[string]any{
			"type": "cursor", "x": update.GetX(), "y": update.GetY(),
			"visible": update.GetVisible(), "shape": update.GetShape(),
		}
		if update.GetDesktopWidth() > 0 {
			payload["desktopWidth"] = update.GetDesktopWidth()
			payload["desktopHeight"] = update.GetDesktopHeight()
		}
		if update.GetShapeId() != "" {
			payload["shapeId"] = update.GetShapeId()
			payload["shapeWidth"] = update.GetShapeWidth()
			payload["shapeHeight"] = update.GetShapeHeight()
			payload["hotspotX"] = update.GetHotspotX()
			payload["hotspotY"] = update.GetHotspotY()
			if len(update.GetShapeRgba()) > 0 {
				payload["shapeRgba"] = update.GetShapeRgba()
			}
		}
		if data, err := json.Marshal(payload); err == nil {
			for _, tilesViewer := range tilesViewers {
				select {
				case tilesViewer.outbound <- desktopStreamOutboundMessage{data: data, text: true}:
				default:
				}
			}
		}
	}
	payload := map[string]any{
		"type": "cursor", "x": update.GetX(), "y": update.GetY(),
		"visible": update.GetVisible(), "shape": update.GetShape(),
	}
	if update.GetDesktopWidth() > 0 {
		payload["desktopWidth"] = update.GetDesktopWidth()
		payload["desktopHeight"] = update.GetDesktopHeight()
	}
	if update.GetShapeId() != "" {
		payload["shapeId"] = update.GetShapeId()
		payload["shapeWidth"] = update.GetShapeWidth()
		payload["shapeHeight"] = update.GetShapeHeight()
		payload["hotspotX"] = update.GetHotspotX()
		payload["hotspotY"] = update.GetHotspotY()
		if len(update.GetShapeRgba()) > 0 {
			// []byte serializa como base64 em JSON — o visualizador decodifica
			// e rasteriza uma única vez por shape_id, mantendo cache local.
			payload["shapeRgba"] = update.GetShapeRgba()
		}
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	for _, viewer := range rtcViewers {
		select {
		case <-viewer.connected:
		default:
			continue
		}
		viewer.writeMu.Lock()
		_ = viewer.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_ = viewer.conn.WriteMessage(websocket.TextMessage, data)
		viewer.writeMu.Unlock()
	}
}
