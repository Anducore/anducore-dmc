package httpapi

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/updatemeta"
)

// Streaming de visualização remota por tiles JPEG (ADR 0003). O servidor media
// o fluxo agente→navegador sem persistir nenhum pixel: frames vivem somente na
// memória transitória do relay e são descartados sob backpressure. Nada é
// gravado em banco ou disco, preservando o modelo de privacidade da captura
// estática. Nesta etapa: somente visualização (sem input), um visualizador por
// sessão, uma sessão por dispositivo e quatro sessões globais.

const (
	minimumDesktopStreamAgentVersion        = "0.4.0"
	minimumDesktopStreamH264AgentVersion    = "0.5.0"
	minimumDesktopStreamMonitorAgentVersion = "0.7.8"
	// Seleção explícita de sessão interativa (hosts multi-sessão/RDS): agentes
	// antigos ignoram o campo proto e abririam a sessão automática, então o
	// servidor recusa com 409 em vez de fingir que a escolha foi honrada.
	minimumDesktopStreamSessionAgentVersion = "0.8.9"
	// Agentes anteriores exibem a faixa persistente de sessão remota mesmo com
	// consent_mode=disabled; a supressão completa da indicação local exige a
	// versão que condiciona a faixa ao modo efetivo.
	minimumSilentDesktopStreamAgentVersion = "0.8.4"
	// Controle de mouse/teclado e seleção de monitor em Linux X11 exigem o
	// agente que implementa o mecanismo legítimo da plataforma (XTEST para
	// injeção e RandR para geometria de monitores).
	minimumLinuxDesktopControlAgentVersion       = "0.8.5"
	minimumLinuxDesktopStreamMonitorAgentVersion = "0.8.5"
	// Troca de monitor sem reiniciar a sessão existe no helper h264 desde a
	// 0.8.10 — agentes anteriores ignorariam o campo silenciosamente.
	minimumDesktopLiveMonitorAgentVersion = "0.8.10"

	maxRunningDesktopStreamsGlobal = 4
	desktopStreamStartTimeout      = 30 * time.Second
	desktopStreamFrameWatchdog     = 45 * time.Second
	desktopStreamOrphanTimeout     = 45 * time.Second
	desktopStreamViewerQueue       = 4
	desktopStreamMaxFPS            = 15
	desktopStreamMinQuality        = 45
	desktopStreamMaxQuality        = 90
)

type desktopStreamSession struct {
	id               string
	deviceID         string
	userID           string
	ip               string
	fps              int
	quality          int
	maxWidth         int
	maxHeight        int
	method           string
	consentMode      string
	bitrateKbps      int
	monitorSelection string
	sessionSelection string
	createdAt        time.Time
	startedAt        time.Time
	endedAt          time.Time

	// Tetos de restauração da adaptação automática: a seleção do operador é
	// o teto de fps e o bitrate inicial é o teto de bitrate. A degradação
	// nunca passa desses valores ao restaurar.
	ceilingFPS         int
	initialBitrateKbps int
	initialQuality     int
	adaptGoodWindows   int

	// Snapshots dos contadores do relé na última janela de adaptação — a
	// taxa de descarte na janela é o sinal de congestão real do pipeline
	// jpeg-tiles (a produção por diferença é dirigida pela atividade da tela,
	// então fps medido baixo não significa congestão).
	adaptLastRelayed uint64
	adaptLastDropped uint64

	state     string
	error     string
	mechanism string
	codec     string

	// monitors é a topologia viva reportada pelo agente no estado started —
	// permite ao console oferecer seleção individual mesmo com inventário
	// cacheado desatualizado.
	monitors []*agentv1.DesktopMonitorInfo

	// lastKeyframeRequestAt limita os pedidos de reparo de keyframe enviados
	// ao agente quando frames são descartados no relé — cada descarte
	// dessincroniza o pipeline por diferença do visualizador e somente um
	// keyframe repara, mas sob congestão os descartes são frequentes e o
	// próprio keyframe é o frame mais caro do pipeline.
	lastKeyframeRequestAt time.Time

	// controlEnabled marca a habilitação explícita de injeção de input pelo
	// operador — sessões iniciam sempre somente visualização e cada
	// transição é auditada, conforme a especificação de controle remoto.
	controlEnabled bool
	inputSequence  uint64

	// Estados dos controles avançados de sessão (0.9.1): bloqueio temporário
	// de input local com deadline failsafe, cortina de privacidade e áudio
	// opt-in. O deadline é o teto do bloqueio pedido pelo operador — o
	// watchdog libera o bloqueio se o agente não o fizer dentro da graça.
	inputBlocked    bool
	inputBlockUntil time.Time
	privacyCurtain  bool
	audioEnabled    bool

	lastVideoSampleAt    time.Time
	lastVideoCaptureTsMs int64
	h264Viewer           *rtcViewer

	framesReceived uint64
	framesRelayed  uint64
	framesDropped  uint64
	bytesReceived  uint64
	agentFrames    uint64
	agentBytes     uint64
	width          uint32
	height         uint32
	lastFrameAt    time.Time
	lastSequence   uint64

	viewer *desktopStreamViewer
	done   chan struct{}

	// noViewerSince marca desde quando a sessão está sem nenhum visualizador
	// conectado (zero quando há viewer). Sessão sem observador não tem
	// propósito nem autorização para continuar capturando — o watchdog a
	// colhe após desktopStreamOrphanTimeout, cobrindo visualizadores que
	// nunca conectaram ou cuja queda suja da conexão (proxy, rede) não foi
	// detectada pelo caminho normal de close.
	noViewerSince time.Time
}

// desktopStreamOutboundMessage distingue frames binários de mensagens de
// controle em texto (cursor, controle remoto) na fila do visualizador — o
// websocket precisa rotular o tipo correto ou o navegador lê JSON como frame.
type desktopStreamOutboundMessage struct {
	data []byte
	text bool
}

type desktopStreamViewer struct {
	conn      *websocket.Conn
	outbound  chan desktopStreamOutboundMessage
	closed    chan struct{}
	closeOnce sync.Once
}

type desktopStreamManager struct {
	mu       sync.Mutex
	sessions map[string]*desktopStreamSession
}

func newDesktopStreamManager() *desktopStreamManager {
	return &desktopStreamManager{sessions: map[string]*desktopStreamSession{}}
}

func agentSupportsDesktopStream(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumDesktopStreamAgentVersion)
	return err == nil && comparison >= 0
}

func agentSupportsDesktopStreamH264(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumDesktopStreamH264AgentVersion)
	return err == nil && comparison >= 0
}

func agentSupportsDesktopStreamMonitors(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumDesktopStreamMonitorAgentVersion)
	return err == nil && comparison >= 0
}

func agentSupportsDesktopStreamSessions(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumDesktopStreamSessionAgentVersion)
	return err == nil && comparison >= 0
}

// desktopStreamSessionSelectionValid aceita vazio (automático) ou um ID de
// sessão WTS numérico — o agente valida a existência/estado na enumeração.
func desktopStreamSessionSelectionValid(selection string) bool {
	if selection == "" {
		return true
	}
	if len(selection) > 10 {
		return false
	}
	for _, r := range selection {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func agentSupportsSilentDesktopStream(version string) bool {
	comparison, err := updatemeta.CompareVersions(version, minimumSilentDesktopStreamAgentVersion)
	return err == nil && comparison >= 0
}

func desktopStreamMonitorSelectionValid(selection string) bool {
	if selection == "" || strings.EqualFold(selection, "primary") || strings.EqualFold(selection, "all") {
		return true
	}
	if len(selection) > 128 {
		return false
	}
	upper := strings.ToUpper(selection)
	const prefix = `\\.\DISPLAY`
	if strings.HasPrefix(upper, prefix) {
		suffix := strings.TrimPrefix(upper, prefix)
		if suffix == "" {
			return false
		}
		for _, r := range suffix {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	// Identificadores de saída Linux/RandR (eDP-1, HDMI-1, DP-2, XWAYLAND0,
	// Virtual-1...): nome opaco curto, sem espaço nem separadores de caminho.
	// A prova de existência na topologia viva é responsabilidade do agente,
	// que falha a sessão explicitamente se a saída não existir.
	if len(selection) > 64 {
		return false
	}
	for _, r := range selection {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' && r != '.' {
			return false
		}
	}
	return true
}

func desktopStreamMethodAllowed(method string) bool {
	// portal-xdg não é método de streaming: a captura contínua pela API
	// Screenshot do portal foi removida na 0.4.1 por derrubar o
	// xdg-desktop-portal-gnome. O método continua válido para captura estática.
	switch method {
	case "auto", "native-x11", "windows-gdi":
		return true
	default:
		return false
	}
}

func (m *desktopStreamManager) get(id string) *desktopStreamSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

func (m *desktopStreamManager) activeForDevice(deviceID string) *desktopStreamSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, session := range m.sessions {
		if session.deviceID == deviceID && (session.state == "starting" || session.state == "started") {
			return session
		}
	}
	return nil
}

func (m *desktopStreamManager) register(session *desktopStreamSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := 0
	for _, existing := range m.sessions {
		if existing.state != "starting" && existing.state != "started" {
			continue
		}
		if existing.deviceID == session.deviceID {
			// Sessão sem nenhum visualizador conectado não bloqueia: por
			// definição está abandonada (o observador que a criou sumiu ou
			// nunca chegou) — a intenção mais recente do operador vence e a
			// órfã é encerrada explicitamente logo após o registro. Sessão
			// com visualizador ativo segue protegida pelo conflito.
			if existing.viewer == nil && existing.h264Viewer == nil {
				continue
			}
			return errors.New("já existe uma sessão de visualização remota ativa para este dispositivo")
		}
		active++
	}
	if active >= maxRunningDesktopStreamsGlobal {
		return errors.New("limite global de sessões de visualização remota atingido; tente novamente em instantes")
	}
	if session.noViewerSince.IsZero() {
		session.noViewerSince = time.Now()
	}
	m.sessions[session.id] = session
	return nil
}

type desktopStreamSnapshot struct {
	ID               string `json:"id"`
	DeviceID         string `json:"device_id"`
	State            string `json:"state"`
	Error            string `json:"error,omitempty"`
	Mechanism        string `json:"mechanism,omitempty"`
	Codec            string `json:"codec,omitempty"`
	MonitorSelection string `json:"monitor_selection,omitempty"`
	SessionSelection string `json:"session_selection,omitempty"`
	FPS              int    `json:"fps"`
	Quality          int    `json:"quality"`
	MaxWidth         int    `json:"max_width"`
	MaxHeight        int    `json:"max_height"`
	Method           string `json:"method"`
	Width            uint32 `json:"width,omitempty"`
	Height           uint32 `json:"height,omitempty"`
	FramesReceived   uint64 `json:"frames_received"`
	FramesRelayed    uint64 `json:"frames_relayed"`
	FramesDropped    uint64 `json:"frames_dropped"`
	BytesReceived    uint64 `json:"bytes_received"`
	AgentFrames      uint64 `json:"agent_frames,omitempty"`
	AgentBytes       uint64 `json:"agent_bytes,omitempty"`
	ViewerAttached   bool                            `json:"viewer_attached"`
	Monitors         []*agentv1.DesktopMonitorInfo   `json:"monitors,omitempty"`
	CreatedAt        int64                           `json:"created_at"`
	StartedAt        int64  `json:"started_at,omitempty"`
	EndedAt          int64  `json:"ended_at,omitempty"`
}

func (m *desktopStreamManager) snapshot(session *desktopStreamSession) desktopStreamSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return snapshotDesktopStreamLocked(session)
}

func snapshotDesktopStreamLocked(session *desktopStreamSession) desktopStreamSnapshot {
	manager := session
	snap := desktopStreamSnapshot{
		ID: manager.id, DeviceID: manager.deviceID, State: manager.state, Error: manager.error,
		Mechanism: manager.mechanism, FPS: manager.fps, Quality: manager.quality,
		Codec: manager.codec, MonitorSelection: manager.monitorSelection, SessionSelection: manager.sessionSelection,
		MaxWidth: manager.maxWidth, MaxHeight: manager.maxHeight, Method: manager.method,
		Width: manager.width, Height: manager.height,
		FramesReceived: manager.framesReceived, FramesRelayed: manager.framesRelayed,
		FramesDropped: manager.framesDropped, BytesReceived: manager.bytesReceived,
		AgentFrames: manager.agentFrames, AgentBytes: manager.agentBytes,
		ViewerAttached: manager.viewer != nil || manager.h264Viewer != nil, CreatedAt: manager.createdAt.UnixMilli(),
		Monitors: manager.monitors,
	}
	if !manager.startedAt.IsZero() {
		snap.StartedAt = manager.startedAt.UnixMilli()
	}
	if !manager.endedAt.IsZero() {
		snap.EndedAt = manager.endedAt.UnixMilli()
	}
	return snap
}

// finishDesktopStream transiciona a sessão para estado terminal exatamente uma
// vez, fecha o viewer e audita. states: ended, failed.
func (s *Server) finishDesktopStream(sessionID, state, message string, agentState *agentv1.DesktopStreamState) bool {
	manager := s.desktopStreams
	manager.mu.Lock()
	session := manager.sessions[sessionID]
	if session == nil || (session.state != "starting" && session.state != "started") {
		manager.mu.Unlock()
		return false
	}
	session.state = state
	session.error = message
	session.endedAt = time.Now()
	if agentState != nil {
		session.agentFrames = agentState.GetFramesSent()
		session.agentBytes = agentState.GetBytesSent()
		if agentState.GetMechanism() != "" {
			session.mechanism = agentState.GetMechanism()
		}
	}
	viewer := session.viewer
	rtcViewer := session.h264Viewer
	manager.mu.Unlock()

	if viewer != nil {
		viewer.notifyState(state, message, session.mechanism, session.monitors)
		viewer.close()
	}
	if rtcViewer != nil {
		rtcViewer.notifyState(state, message, session.mechanism, session.monitors)
	}
	s.logger.Info("sessão de visualização remota encerrada", "stream_id", sessionID, "device_id", session.deviceID, "state", state, "reason", message, "frames_received", session.framesReceived)
	s.auditDesktopStreamFinished(session)
	// Limpeza tardia: sessões terminadas são removidas do registro após a
	// retenção operacional curta, já que nada é persistido.
	time.AfterFunc(10*time.Minute, func() {
		manager.mu.Lock()
		if current := manager.sessions[sessionID]; current != nil && current.state != "starting" && current.state != "started" {
			delete(manager.sessions, sessionID)
		}
		manager.mu.Unlock()
	})
	return true
}

func (s *Server) auditDesktopStreamFinished(session *desktopStreamSession) {
	s.audit(context.Background(), sql.NullString{String: session.userID, Valid: true}, "device.desktop_stream_finished", "device", session.deviceID, map[string]any{
		"stream_id": session.id, "state": session.state, "error": session.error,
		"mechanism": session.mechanism, "frames_received": session.framesReceived,
		"frames_relayed": session.framesRelayed, "frames_dropped": session.framesDropped,
		"bytes_received": session.bytesReceived, "agent_frames": session.agentFrames,
		"agent_bytes": session.agentBytes, "fps": session.fps, "quality": session.quality,
		"consent_mode": session.consentMode, "monitor_selection": session.monitorSelection,
		"duration_ms": session.endedAt.Sub(session.createdAt).Milliseconds(),
	}, session.ip)
}

func (s *Server) failDesktopStreamsForDevice(deviceID, message string) {
	s.desktopStreams.mu.Lock()
	ids := make([]string, 0)
	for _, session := range s.desktopStreams.sessions {
		if session.deviceID == deviceID && (session.state == "starting" || session.state == "started") {
			ids = append(ids, session.id)
		}
	}
	s.desktopStreams.mu.Unlock()
	for _, id := range ids {
		s.finishDesktopStream(id, "failed", message, nil)
	}
}

// relayDesktopStreamFrame encaminha um frame do agente ao visualizador. Chamado
// pelo dispatcher do canal do agente; deve ser rápido e nunca bloquear.
func (s *Server) relayDesktopStreamFrame(deviceID string, frame *agentv1.DesktopStreamFrame) {
	if frame == nil {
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
	for _, tile := range frame.GetTiles() {
		session.bytesReceived += uint64(len(tile.GetJpeg()))
	}
	viewer := session.viewer
	manager.mu.Unlock()

	if viewer == nil {
		return
	}
	payload := encodeDesktopStreamViewerFrame(frame)
	select {
	case viewer.outbound <- desktopStreamOutboundMessage{data: payload}:
		manager.mu.Lock()
		if current := manager.sessions[frame.StreamId]; current != nil {
			current.framesRelayed++
		}
		manager.mu.Unlock()
	default:
		// Visualizador lento: descarta o mais antigo da fila para preservar o
		// frame mais recente, comportamento correto para vídeo em tempo real.
		select {
		case <-viewer.outbound:
		default:
		}
		select {
		case viewer.outbound <- desktopStreamOutboundMessage{data: payload}:
		default:
		}
		manager.mu.Lock()
		needKeyframe := false
		if current := manager.sessions[frame.StreamId]; current != nil {
			current.framesDropped++
			// Cada frame descartado dessincroniza o estado de tiles do
			// visualizador (pipeline por diferença): os frames seguintes
			// aplicam deltas sobre uma base que o cliente não possui, e a
			// imagem degradada em buracos persiste até o próximo keyframe —
			// o que sob fps degradado por congestão podia demorar mais de um
			// minuto (intervalo de 150 frames a 2-4fps). O servidor sabe
			// exatamente quando isso acontece, então pede o reparo ao agente
			// com limitação de taxa. No codec h264 o pipeline tem reparo
			// próprio no decoder e o descarte segue outra estratégia.
			if current.codec != "h264" && time.Since(current.lastKeyframeRequestAt) > 3*time.Second {
				current.lastKeyframeRequestAt = time.Now()
				needKeyframe = true
			}
		}
		manager.mu.Unlock()
		if needKeyframe {
			_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
				DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: frame.StreamId, ForceKeyframe: true},
			}})
		}
	}
}

// completeDesktopStreamState processa estados started/ended/failed do agente.
func (s *Server) completeDesktopStreamState(deviceID string, state *agentv1.DesktopStreamState) {
	if state == nil {
		return
	}
	manager := s.desktopStreams
	switch state.GetState() {
	case "started":
		manager.mu.Lock()
		session := manager.sessions[state.StreamId]
		if session != nil && session.deviceID == deviceID && session.state == "starting" {
			session.state = "started"
			session.startedAt = time.Now()
			session.mechanism = state.GetMechanism()
			session.monitors = state.GetMonitors()
			viewer := session.viewer
			rtcViewer := session.h264Viewer
			manager.mu.Unlock()
			if viewer != nil {
				viewer.notifyState("started", "", state.GetMechanism(), state.GetMonitors())
			}
			if rtcViewer != nil {
				rtcViewer.notifyState("started", "", state.GetMechanism(), state.GetMonitors())
			}
			return
		}
		manager.mu.Unlock()
	case "ended", "failed":
		s.finishDesktopStream(state.StreamId, state.GetState(), state.GetError(), state)
	}
}

// encodeDesktopStreamViewerFrame serializa o frame no protocolo binário do
// visualizador: [u32 jsonlen][json][payloads JPEG concatenados]. O JSON usa os
// mesmos nomes do protocolo interno para simplicidade de diagnóstico.
func encodeDesktopStreamViewerFrame(frame *agentv1.DesktopStreamFrame) []byte {
	type tileMeta struct {
		X      uint32 `json:"x"`
		Y      uint32 `json:"y"`
		Width  uint32 `json:"w"`
		Height uint32 `json:"h"`
		Length int    `json:"len"`
	}
	type frameMeta struct {
		Sequence  uint64     `json:"seq"`
		Width     uint32     `json:"width"`
		Height    uint32     `json:"height"`
		Keyframe  bool       `json:"keyframe,omitempty"`
		Tiles     []tileMeta `json:"tiles"`
		CaptureMS uint64     `json:"capture_ms"`
		EncodeMS  uint64     `json:"encode_ms"`
	}
	meta := frameMeta{
		Sequence: frame.GetSequence(), Width: frame.GetWidth(), Height: frame.GetHeight(),
		Keyframe: frame.GetKeyframe(), CaptureMS: frame.GetCaptureDurationMs(), EncodeMS: frame.GetEncodeDurationMs(),
		Tiles: make([]tileMeta, 0, len(frame.GetTiles())),
	}
	payloadBytes := 0
	for _, tile := range frame.GetTiles() {
		meta.Tiles = append(meta.Tiles, tileMeta{X: tile.GetX(), Y: tile.GetY(), Width: tile.GetWidth(), Height: tile.GetHeight(), Length: len(tile.GetJpeg())})
		payloadBytes += len(tile.GetJpeg())
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return nil
	}
	buffer := make([]byte, 4+len(metaJSON)+payloadBytes)
	binary.BigEndian.PutUint32(buffer[:4], uint32(len(metaJSON)))
	copy(buffer[4:], metaJSON)
	offset := 4 + len(metaJSON)
	for _, tile := range frame.GetTiles() {
		copy(buffer[offset:], tile.GetJpeg())
		offset += len(tile.GetJpeg())
	}
	return buffer
}

func (v *desktopStreamViewer) notifyState(state, message, mechanism string, monitors []*agentv1.DesktopMonitorInfo) {
	notification := map[string]any{"type": "state", "state": state}
	if message != "" {
		notification["error"] = message
	}
	if mechanism != "" {
		notification["mechanism"] = mechanism
	}
	if len(monitors) > 0 {
		notification["monitors"] = monitors
	}
	data, err := json.Marshal(notification)
	if err != nil {
		return
	}
	// Estados são controle, não mídia: escritos diretamente com prazo curto,
	// fora da fila de frames. Em fila congestionada o estado pode chegar antes
	// de frames antigos, o que é desejável — frescor sobre ordem estrita.
	_ = v.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_ = v.conn.WriteMessage(websocket.TextMessage, data)
}

// sendControlNotice envia mensagens JSON de controle (confirmação de control
// e erros de permissão/versão) pela fila tipada do visualizador — texto, não
// binário, para o navegador interpretar como controle e não como frame.
func (v *desktopStreamViewer) sendControlNotice(kind, message string, enabled bool) {
	payload := map[string]any{"type": kind}
	if message != "" {
		payload["error"] = message
	}
	if kind == "control" {
		payload["enabled"] = enabled
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	select {
	case v.outbound <- desktopStreamOutboundMessage{data: data, text: true}:
	default:
	}
}

func (v *desktopStreamViewer) close() {
	v.closeOnce.Do(func() {
		close(v.closed)
		_ = v.conn.Close()
	})
}

// handleCreateDesktopStream inicia uma sessão de visualização remota. Retorna
// 202 com a sessão em estado starting; o andamento chega pelo WebSocket do
// visualizador, mesmo desenho assíncrono das capturas.
func (s *Server) handleCreateDesktopStream(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	var body struct {
		FPS              int    `json:"fps"`
		Quality          int    `json:"quality"`
		MaxWidth         int    `json:"max_width"`
		MaxHeight        int    `json:"max_height"`
		Method           string `json:"method"`
		Codec            string `json:"codec"`
		BitrateKbps      int    `json:"bitrate_kbps"`
		MonitorSelection string `json:"monitor_selection"`
		SessionSelection string `json:"session_selection"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.FPS == 0 {
		body.FPS = 5
	}
	if body.FPS < 1 || body.FPS > desktopStreamMaxFPS {
		writeError(w, http.StatusBadRequest, "invalid_stream_options", "fps deve ficar entre 1 e 15")
		return
	}
	if body.Quality == 0 {
		body.Quality = 75
	}
	if body.Quality < desktopStreamMinQuality || body.Quality > desktopStreamMaxQuality {
		writeError(w, http.StatusBadRequest, "invalid_stream_options", "qualidade JPEG deve ficar entre 45 e 90")
		return
	}
	if body.MaxWidth == 0 {
		body.MaxWidth = 1920
	}
	if body.MaxHeight == 0 {
		body.MaxHeight = 1080
	}
	if body.MaxWidth < 320 || body.MaxWidth > 4096 || body.MaxHeight < 240 || body.MaxHeight > 4096 {
		writeError(w, http.StatusBadRequest, "invalid_stream_options", "dimensões máximas devem ficar entre 320x240 e 4096x4096")
		return
	}
	method := strings.ToLower(strings.TrimSpace(body.Method))
	if method == "" {
		method = "auto"
	}
	if !desktopStreamMethodAllowed(method) {
		writeError(w, http.StatusBadRequest, "invalid_stream_method", "método de streaming inválido; use auto ou um dos métodos anunciados pelas capacidades do dispositivo")
		return
	}
	codec := strings.ToLower(strings.TrimSpace(body.Codec))
	if codec == "" || codec == "auto" {
		codec = "jpeg-tiles"
	}
	if codec != "jpeg-tiles" && codec != "h264" {
		writeError(w, http.StatusBadRequest, "invalid_stream_codec", "codec de streaming inválido; use jpeg-tiles ou h264")
		return
	}
	if body.BitrateKbps < 0 || body.BitrateKbps > 20000 {
		writeError(w, http.StatusBadRequest, "invalid_stream_options", "bitrate deve ficar entre 0 (automático) e 20000 kbps")
		return
	}
	monitorSelection := strings.TrimSpace(body.MonitorSelection)
	if !desktopStreamMonitorSelectionValid(monitorSelection) {
		writeError(w, http.StatusBadRequest, "invalid_monitor_selection", "seleção de monitor inválida; use primary, all, um dispositivo Windows \\\\.\\DISPLAYn ou um nome de saída Linux (ex.: eDP-1, HDMI-1)")
		return
	}
	sessionSelection := strings.TrimSpace(body.SessionSelection)
	if !desktopStreamSessionSelectionValid(sessionSelection) {
		writeError(w, http.StatusBadRequest, "invalid_session_selection", "seleção de sessão inválida; use o ID numérico de uma sessão interativa listada nas sessões de usuário do dispositivo")
		return
	}

	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo para streaming de desktop", "device_id", deviceID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	if status, code, message := s.validateDeviceRemoteAccess(r.Context(), current.User, device, remoteAccessPermissionDesktop); code != "" {
		writeError(w, status, code, message)
		return
	}
	if device.Status == "pending" {
		writeError(w, http.StatusForbidden, "device_pending", "dispositivos pendentes não podem receber visualização remota")
		return
	}
	if device.Status != "online" {
		writeError(w, http.StatusConflict, "device_offline", "o dispositivo precisa estar online para iniciar a visualização remota")
		return
	}
	osType := strings.ToLower(device.OsType.String)
	if !device.OsType.Valid || (osType != "windows" && osType != "linux") {
		writeError(w, http.StatusConflict, "unsupported_platform", "visualização remota está disponível apenas para agentes Windows e Linux")
		return
	}
	if !device.AgentVersion.Valid || !agentSupportsDesktopStream(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "desktop_stream_unsupported", fmt.Sprintf("visualização remota exige agente na versão %s ou superior", minimumDesktopStreamAgentVersion))
		return
	}
	if codec == "h264" {
		if s.rtc == nil {
			writeError(w, http.StatusConflict, "rtc_unavailable", "o gateway WebRTC não está habilitado neste servidor; use o codec jpeg-tiles ou configure webrtc_udp_port")
			return
		}
		if osType != "windows" {
			writeError(w, http.StatusConflict, "h264_platform_unsupported", "o codec h264 está disponível somente em agentes Windows nesta etapa; use jpeg-tiles")
			return
		}
		if !agentSupportsDesktopStreamH264(device.AgentVersion.String) {
			writeError(w, http.StatusConflict, "h264_unsupported", fmt.Sprintf("streaming h264 exige agente na versão %s ou superior; use jpeg-tiles ou atualize o agente", minimumDesktopStreamH264AgentVersion))
			return
		}
	}
	if monitorSelection != "" {
		switch osType {
		case "windows":
			if !agentSupportsDesktopStreamMonitors(device.AgentVersion.String) {
				writeError(w, http.StatusConflict, "monitor_selection_unsupported", fmt.Sprintf("seleção de monitores exige agente na versão %s ou superior", minimumDesktopStreamMonitorAgentVersion))
				return
			}
		case "linux":
			comparison, cmpErr := updatemeta.CompareVersions(device.AgentVersion.String, minimumLinuxDesktopStreamMonitorAgentVersion)
			if !device.AgentVersion.Valid || cmpErr != nil || comparison < 0 {
				writeError(w, http.StatusConflict, "monitor_selection_unsupported", fmt.Sprintf("seleção de monitores em Linux exige agente na versão %s ou superior", minimumLinuxDesktopStreamMonitorAgentVersion))
				return
			}
		default:
			writeError(w, http.StatusConflict, "monitor_selection_unsupported", "seleção explícita de monitores está disponível somente em agentes Windows e Linux nesta etapa")
			return
		}
	}
	if sessionSelection != "" {
		if osType != "windows" {
			writeError(w, http.StatusConflict, "session_selection_unsupported", "seleção de sessão interativa está disponível somente em agentes Windows nesta etapa")
			return
		}
		if !agentSupportsDesktopStreamSessions(device.AgentVersion.String) {
			writeError(w, http.StatusConflict, "session_selection_unsupported", fmt.Sprintf("seleção de sessão exige agente na versão %s ou superior", minimumDesktopStreamSessionAgentVersion))
			return
		}
	}
	consentSettings := s.effectiveConsentSettings(r.Context(), device.ID)
	if consentSettings.RemoteAccessConsentMode != remoteAccessConsentDisabled && !agentSupportsRemoteAccessConsent(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "local_consent_unsupported", "indicação/consentimento local exige agente na versão 0.2.24 ou superior; atualize o agente ou desative a política")
		return
	}
	// Acesso sem nenhuma indicação local falha fechado em agentes antigos:
	// eles exibem a faixa persistente de sessão independentemente do modo, o
	// que quebraria a promessa do modo disabled.
	if consentSettings.RemoteAccessConsentMode == remoteAccessConsentDisabled && !agentSupportsSilentDesktopStream(device.AgentVersion.String) {
		writeError(w, http.StatusConflict, "silent_desktop_unsupported", fmt.Sprintf("acesso remoto sem indicação local exige agente na versão %s ou superior; atualize o agente ou configure um modo com notificação", minimumSilentDesktopStreamAgentVersion))
		return
	}
	// Política unattended explícita: com consentimento local desabilitado
	// nenhum usuário no dispositivo verá a solicitação — o operador precisa
	// da permissão unattended além da permissão de visualização.
	if status, code, message := s.validateUnattendedRemoteAccess(r.Context(), current.User, device, consentSettings.RemoteAccessConsentMode); code != "" {
		writeError(w, status, code, message)
		return
	}

	streamID, err := auth.NewID("deskstream")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
		return
	}
	session := &desktopStreamSession{
		id: streamID, deviceID: device.ID, userID: current.User.ID, ip: requestIP(r),
		fps: body.FPS, quality: body.Quality, maxWidth: body.MaxWidth, maxHeight: body.MaxHeight,
		method: method, consentMode: consentSettings.RemoteAccessConsentMode, codec: codec,
		bitrateKbps: body.BitrateKbps, monitorSelection: monitorSelection, sessionSelection: sessionSelection,
		ceilingFPS: body.FPS, initialBitrateKbps: body.BitrateKbps, initialQuality: body.Quality,
		state: "starting", createdAt: time.Now(), done: make(chan struct{}),
	}
	if err := s.desktopStreams.register(session); err != nil {
		writeError(w, http.StatusTooManyRequests, "too_many_desktop_streams", err.Error())
		return
	}
	request := &agentv1.DesktopStreamStart{
		StreamId: streamID, TargetFps: uint32(body.FPS), JpegQuality: uint32(body.Quality),
		MaxWidth: uint32(body.MaxWidth), MaxHeight: uint32(body.MaxHeight),
		ConsentMode: consentSettings.RemoteAccessConsentMode, ConsentTimeoutSeconds: consentSettings.RemoteAccessConsentTimeoutSeconds,
		RequestedBy: remoteAccessRequesterName(current.User), Method: method,
		Codec: codec, BitrateKbps: uint32(body.BitrateKbps), MonitorSelection: monitorSelection,
		SessionSelection: sessionSelection,
	}
	if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamStart{DesktopStreamStart: request}}); err != nil {
		s.finishDesktopStream(streamID, "failed", "não foi possível entregar o pedido ao agente conectado", nil)
		writeError(w, http.StatusBadGateway, "agent_unreachable", "não foi possível entregar o pedido ao agente conectado")
		return
	}
	s.audit(r.Context(), sql.NullString{String: current.User.ID, Valid: true}, "device.desktop_stream_started", "device", device.ID, map[string]any{
		"stream_id": streamID, "fps": body.FPS, "quality": body.Quality,
		"max_width": body.MaxWidth, "max_height": body.MaxHeight, "method": method,
		"consent_mode": consentSettings.RemoteAccessConsentMode, "monitor_selection": monitorSelection,
		"session_selection": sessionSelection,
		"unattended":        consentSettings.RemoteAccessConsentMode == remoteAccessConsentDisabled,
	}, requestIP(r))
	s.logger.Info("sessão de visualização remota criada", "stream_id", streamID, "device_id", device.ID, "codec", codec, "fps", body.FPS)
	go s.desktopStreamWatchdog(streamID)
	// Órfãs deslocadas pelo novo registro: qualquer outra sessão ativa do
	// mesmo dispositivo sem visualizador é encerrada e o agente recebe stop —
	// sem isto a captura da sessão substituída continuaria indefinidamente.
	for _, orphan := range s.desktopStreams.listForDevice(device.ID) {
		if orphan.id == streamID || (orphan.state != "starting" && orphan.state != "started") {
			continue
		}
		s.desktopStreams.mu.Lock()
		orphaned := orphan.viewer == nil && orphan.h264Viewer == nil
		s.desktopStreams.mu.Unlock()
		if !orphaned {
			continue
		}
		_ = s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamStop{
			DesktopStreamStop: &agentv1.DesktopStreamStop{StreamId: orphan.id, Reason: "superseded"},
		}})
		s.finishDesktopStream(orphan.id, "ended", "substituída por nova sessão do operador", nil)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"stream": s.desktopStreams.snapshot(session)})
}

func (m *desktopStreamManager) listForDevice(deviceID string) []*desktopStreamSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	sessions := make([]*desktopStreamSession, 0, 2)
	for _, session := range m.sessions {
		if session.deviceID == deviceID {
			sessions = append(sessions, session)
		}
	}
	return sessions
}

func (s *Server) handleListDesktopStreams(w http.ResponseWriter, r *http.Request) {
	current, _ := currentAuth(r)
	deviceID := chi.URLParam(r, "id")
	device, err := s.queries.GetDeviceByID(r.Context(), deviceID)
	if err != nil {
		writeError(w, http.StatusNotFound, "device_not_found", "dispositivo não encontrado")
		return
	}
	if status, code, message := s.validateDeviceRemoteAccess(r.Context(), current.User, device, remoteAccessPermissionDesktop); code != "" {
		writeError(w, status, code, message)
		return
	}
	snapshots := make([]desktopStreamSnapshot, 0, 2)
	for _, session := range s.desktopStreams.listForDevice(deviceID) {
		snapshots = append(snapshots, s.desktopStreams.snapshot(session))
	}
	writeJSON(w, http.StatusOK, map[string]any{"streams": snapshots})
}

func (s *Server) handleGetDesktopStream(w http.ResponseWriter, r *http.Request) {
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
	// O criador da sessão e administradores podem consultar; demais operadores
	// com permissão desktop no dispositivo também — mesma visibilidade das ações.
	if status, code, message := s.validateDeviceRemoteAccess(r.Context(), current.User, device, remoteAccessPermissionDesktop); code != "" {
		writeError(w, status, code, message)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stream": s.desktopStreams.snapshot(session)})
}

func (s *Server) handleStopDesktopStream(w http.ResponseWriter, r *http.Request) {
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
	if session.state == "starting" || session.state == "started" {
		_ = s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamStop{
			DesktopStreamStop: &agentv1.DesktopStreamStop{StreamId: session.id, Reason: "operator_stop"},
		}})
		// Se o agente não confirmar em cinco segundos, o watchdog encerra por
		// inatividade — o operador nunca fica preso em estado intermediário.
		time.AfterFunc(5*time.Second, func() {
			s.finishDesktopStream(session.id, "ended", "encerrada pelo operador", nil)
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"stream": s.desktopStreams.snapshot(session)})
}

// desktopStreamWatchdog falha sessões que nunca iniciam ou que param de
// produzir frames — heartbeats vazios são emitidos pelo agente uma vez por
// segundo mesmo com a tela parada, então ausência prolongada de frames indica
// pipeline quebrado, não tela estática.
func (s *Server) desktopStreamWatchdog(streamID string) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		session := s.desktopStreams.get(streamID)
		if session == nil || (session.state != "starting" && session.state != "started") {
			return
		}
		now := time.Now()
		if session.state == "starting" && now.Sub(session.createdAt) > desktopStreamStartTimeout {
			s.finishDesktopStream(streamID, "failed", "o agente não iniciou o streaming dentro do tempo limite", nil)
			_ = s.agents.send(session.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamStop{
				DesktopStreamStop: &agentv1.DesktopStreamStop{StreamId: streamID, Reason: "start_timeout"},
			}})
			return
		}
		s.desktopStreams.mu.Lock()
		orphanSince := time.Time{}
		if session.viewer == nil && session.h264Viewer == nil {
			orphanSince = session.noViewerSince
		}
		blockExpired := session.inputBlocked && !session.inputBlockUntil.IsZero() &&
			now.After(session.inputBlockUntil.Add(desktopInputBlockFailsafeGrace))
		s.desktopStreams.mu.Unlock()
		if blockExpired {
			// Failsafe de servidor: o helper aplica seu próprio deadline e
			// desbloqueia com a morte do processo, mas se nenhum dos dois
			// disparou (helper travado sem morrer), o servidor força a
			// liberação — input local nunca fica bloqueado para sempre.
			s.desktopStreams.mu.Lock()
			session.inputBlocked = false
			session.inputBlockUntil = time.Time{}
			s.desktopStreams.mu.Unlock()
			blocked := false
			_ = s.agents.send(session.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
				DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: streamID, InputBlocked: &blocked},
			}})
		}
		if !orphanSince.IsZero() && now.Sub(orphanSince) > desktopStreamOrphanTimeout {
			s.finishDesktopStream(streamID, "ended", "sessão encerrada por falta de visualizador conectado", nil)
			_ = s.agents.send(session.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamStop{
				DesktopStreamStop: &agentv1.DesktopStreamStop{StreamId: streamID, Reason: "orphan_timeout"},
			}})
			return
		}
		if session.state == "started" && !session.lastFrameAt.IsZero() && now.Sub(session.lastFrameAt) > desktopStreamFrameWatchdog {
			s.finishDesktopStream(streamID, "failed", "o fluxo de frames parou sem encerramento pelo agente", nil)
			_ = s.agents.send(session.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamStop{
				DesktopStreamStop: &agentv1.DesktopStreamStop{StreamId: streamID, Reason: "frame_watchdog"},
			}})
			return
		}
	}
}

// handleDesktopStreamWS é o canal do visualizador: frames binários saem para o
// navegador e mensagens de controle entram (estatísticas para adaptação e
// ajustes manuais de parâmetros). Autenticação por cookie de sessão com
// verificação de origem, mesmo desenho do terminal.
func (s *Server) handleDesktopStreamWS(w http.ResponseWriter, r *http.Request) {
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

	s.desktopStreams.mu.Lock()
	if session.viewer != nil {
		s.desktopStreams.mu.Unlock()
		writeError(w, http.StatusConflict, "viewer_already_attached", "esta sessão já possui um visualizador conectado")
		return
	}
	s.desktopStreams.mu.Unlock()

	upgrader := websocket.Upgrader{
		ReadBufferSize:  8192,
		WriteBufferSize: 64 * 1024,
		CheckOrigin: func(request *http.Request) bool {
			return terminalOriginAllowed(request, s.cfg.PublicURL)
		},
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(64 * 1024)
	// Keepalive de transporte: proxies corporativos que interceptam TLS
	// derrubam WebSockets que julgam ociosos — e o pipeline jpeg por diferença
	// tem períodos legítimos de pouco tráfego com a tela parada. O ping
	// periódico mantém a conexão viva através do proxy e o prazo de leitura
	// detecta visualizadores mortos em vez de deixá-los zumbis.
	_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	})

	viewer := &desktopStreamViewer{
		conn: conn, outbound: make(chan desktopStreamOutboundMessage, desktopStreamViewerQueue), closed: make(chan struct{}),
	}
	s.desktopStreams.mu.Lock()
	if session.viewer != nil {
		s.desktopStreams.mu.Unlock()
		_ = conn.Close()
		return
	}
	session.viewer = viewer
	session.noViewerSince = time.Time{}
	s.desktopStreams.mu.Unlock()

	// Escritor de frames: drena a fila binária e emite o ping de keepalive —
	// gorilla exige escritas serializadas, então o ping trafega por aqui.
	// Falha de escrita fecha a conexão: sem isso o leitor ficaria bloqueado
	// para sempre numa conexão morta e o visualizador viraria zumbi invisível.
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		pingTicker := time.NewTicker(25 * time.Second)
		defer pingTicker.Stop()
		fail := func() {
			_ = conn.Close()
		}
		for {
			select {
			case outbound := <-viewer.outbound:
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				kind := websocket.BinaryMessage
				if outbound.text {
					kind = websocket.TextMessage
				}
				if err := conn.WriteMessage(kind, outbound.data); err != nil {
					fail()
					return
				}
			case <-pingTicker.C:
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					fail()
					return
				}
			case <-viewer.closed:
				return
			}
		}
	}()

	// Notifica o estado atual imediatamente, para que um visualizador que
	// conecta depois do started não fique esperando.
	if session.state == "started" {
		viewer.notifyState("started", "", session.mechanism, session.monitors)
	}

	// Loop de leitura: estatísticas do navegador alimentam a adaptação de
	// qualidade e mensagens set_params aplicam ajustes manuais.
	defer func() {
		s.desktopStreams.mu.Lock()
		if session.viewer == viewer {
			session.viewer = nil
			if session.h264Viewer == nil {
				session.noViewerSince = time.Now()
			}
		}
		s.desktopStreams.mu.Unlock()
		viewer.close()
		<-writerDone
		// O encerramento do visualizador encerra a sessão: sem observador, a
		// captura contínua não tem propósito nem autorização para continuar.
		// O finish é imediato e não mais postergado: o agente encerra o stream
		// limpo e rápido após o stop, e o estado terminal dele chegava antes do
		// timer de 3s — consumindo a transição única com reason vazio e
		// mascarando a causa real nos logs de campo (observado na investigação
		// da 0.6.6). A atribuição do servidor é a que explica o encerramento.
		if session.state == "starting" || session.state == "started" {
			_ = s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamStop{
				DesktopStreamStop: &agentv1.DesktopStreamStop{StreamId: session.id, Reason: "viewer_disconnect"},
			}})
			s.finishDesktopStream(session.id, "ended", "visualizador desconectado", nil)
		}
	}()

	for {
		var message struct {
			Type        string         `json:"type"`
			FPS         int            `json:"fps,omitempty"`
			Quality     int            `json:"quality,omitempty"`
			MeasuredFPS float64        `json:"measured_fps,omitempty"`
			DecodeMS    float64        `json:"decode_ms,omitempty"`
			Dropped     uint64         `json:"dropped,omitempty"`
			Enabled     bool           `json:"enabled,omitempty"`
			Input       *rtcInputEvent `json:"input,omitempty"`
		MonitorSelection string   `json:"monitor_selection,omitempty"`
		TimeoutSeconds   int      `json:"timeout_seconds,omitempty"`
		}
		if err := conn.ReadJSON(&message); err != nil {
			return
		}
		switch message.Type {
		case "stats":
			s.adaptDesktopStream(session, message.MeasuredFPS, message.DecodeMS)
		case "keyframe":
			// Pedido de reparo do visualizador: ele próprio descarta frames
			// quando a decodificação não acompanha a produção (tempestade de
			// frames gigantes da transição de desktop seguro), e cada descarte
			// dessincroniza a corrente de diferenças — buracos permanentes até
			// o próximo keyframe. O servidor não enxerga esse descarte (é
			// client-side), então o reparo depende deste pedido explícito.
			// Foi a causa raiz da tela preta definitiva da 0.7.2/0.7.3: o
			// reparo implementado no relé cobria somente descartes do próprio
			// servidor. Limitação de taxa compartilhada com o caminho do relé.
			s.desktopStreams.mu.Lock()
			need := session.codec != "h264" && time.Since(session.lastKeyframeRequestAt) > 3*time.Second
			if need {
				session.lastKeyframeRequestAt = time.Now()
			}
			s.desktopStreams.mu.Unlock()
			if need {
				_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
					DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: session.id, ForceKeyframe: true},
				}})
			}
		case "set_control":
			// Mesma governança do canal RTC: permissão específica desktop_control,
			// versão mínima do agente, auditoria por transição. Sem isso o modo de
			// compatibilidade ficava sem controle algum — o canal jpeg simplesmente
			// não implementava o caminho de input.
			if status, code, msg := s.validateDeviceRemoteAccess(r.Context(), current.User, device, remoteAccessPermissionDesktopControl); code != "" {
				_ = status
				viewer.sendControlNotice("error", msg, false)
				continue
			}
			if message.Enabled {
				// No pipeline jpeg-tiles a injeção de input no helper chega na
				// 0.6.5 — antes disso o controle existia somente no backend
				// H.264 (0.6.0). Agentes mais antigos aceitariam a habilitação
				// sem efeito algum, o pior resultado para o operador. Em Linux
				// a injeção legítima (XTEST/X11) chega na 0.8.5; sessões
				// Wayland nem sequer produzem o helper de streaming.
				minimum := minimumDesktopControlAgentVersion
				if session.codec == "jpeg-tiles" {
					minimum = minimumTilesDesktopControlAgentVersion
				}
				if strings.EqualFold(device.OsType.String, "linux") {
					minimum = minimumLinuxDesktopControlAgentVersion
				}
				comparison, cmpErr := updatemeta.CompareVersions(device.AgentVersion.String, minimum)
				if !device.AgentVersion.Valid || cmpErr != nil || comparison < 0 {
					viewer.sendControlNotice("error", "controle remoto neste modo exige agente na versão "+minimum+" ou superior", false)
					continue
				}
			}
			s.desktopStreams.mu.Lock()
			previous := session.controlEnabled
			session.controlEnabled = message.Enabled
			s.desktopStreams.mu.Unlock()
			if previous != message.Enabled {
				action := "device.desktop_stream_control_disabled"
				if message.Enabled {
					action = "device.desktop_stream_control_enabled"
				}
				s.audit(context.Background(), sql.NullString{String: current.User.ID, Valid: true}, action, "device", deviceID, map[string]any{
					"stream_id": session.id,
				}, "")
				// Mesmo aviso ao agente do caminho RTC: a indicação local
				// distingue visualização de controle a partir da transição.
				enabled := message.Enabled
				_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
					DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: session.id, ControlEnabled: &enabled},
				}})
			}
			viewer.sendControlNotice("control", "", message.Enabled)
		case "input":
			if message.Input == nil {
				continue
			}
			s.desktopStreams.mu.Lock()
			enabled := session.controlEnabled
			s.desktopStreams.mu.Unlock()
			if !enabled {
				continue
			}
			session.inputSequence++
			event := message.Input
			_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopInputEvent{
				DesktopInputEvent: &agentv1.DesktopInputEvent{
					StreamId: session.id, Type: event.Kind, X: event.X, Y: event.Y,
					Button: event.Button, Pressed: event.Pressed, WheelDelta: event.WheelDelta,
					ScanCode: event.ScanCode, ExtendedKey: event.ExtendedKey, Sequence: session.inputSequence,
				},
			}})
		case "monitor":
			// Troca de monitor ao vivo: a seleção viaja ao helper pelo canal
			// de controle e o backend de captura é recriado sem encerrar a
			// sessão. Exige codec h264 (o pipeline jpeg-tiles não implementa
			// a troca em andamento) e agente com o campo novo.
			sel := strings.TrimSpace(message.MonitorSelection)
			if !desktopStreamMonitorSelectionValid(sel) {
				viewer.sendControlNotice("error", "seleção de monitor inválida", false)
				continue
			}
			if session.codec != "h264" {
				viewer.sendControlNotice("error", "troca de monitor ao vivo exige o codec h264 nesta etapa", false)
				continue
			}
			comparison, cmpErr := updatemeta.CompareVersions(device.AgentVersion.String, minimumDesktopLiveMonitorAgentVersion)
			if !device.AgentVersion.Valid || cmpErr != nil || comparison < 0 {
				viewer.sendControlNotice("error", "troca de monitor ao vivo exige agente na versão "+minimumDesktopLiveMonitorAgentVersion+" ou superior", false)
				continue
			}
			s.desktopStreams.mu.Lock()
			previous := session.monitorSelection
			session.monitorSelection = sel
			s.desktopStreams.mu.Unlock()
			if previous != sel {
				s.audit(context.Background(), sql.NullString{String: current.User.ID, Valid: true}, "device.desktop_stream_monitor_changed", "device", deviceID, map[string]any{
					"stream_id": session.id, "monitor_selection": sel, "previous": previous,
				}, "")
				monitorSel := sel
				_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
					DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: session.id, MonitorSelection: &monitorSel},
				}})
			}
			viewer.sendControlNotice("monitor", sel, true)
		case "set_input_block":
			untilMs, problem := s.setDesktopStreamInputBlock(r.Context(), current.User, session, device, message.Enabled, message.TimeoutSeconds)
			if problem != "" {
				viewer.sendControlNotice("error", problem, false)
				continue
			}
			payload := map[string]any{"type": "input_block", "enabled": message.Enabled}
			if untilMs > 0 {
				payload["until_ms"] = untilMs
			}
			if data, err := json.Marshal(payload); err == nil {
				select {
				case viewer.outbound <- desktopStreamOutboundMessage{data: data, text: true}:
				default:
				}
			}
		case "set_privacy_curtain":
			if problem := s.setDesktopStreamPrivacyCurtain(r.Context(), current.User, session, device, message.Enabled); problem != "" {
				viewer.sendControlNotice("error", problem, false)
				continue
			}
			payload := map[string]any{"type": "privacy_curtain", "enabled": message.Enabled}
			if data, err := json.Marshal(payload); err == nil {
				select {
				case viewer.outbound <- desktopStreamOutboundMessage{data: data, text: true}:
				default:
				}
			}
		case "set_audio":
			if problem := s.setDesktopStreamAudio(r.Context(), current.User, session, device, message.Enabled); problem != "" {
				viewer.sendControlNotice("error", problem, false)
				continue
			}
			payload := map[string]any{"type": "audio", "enabled": message.Enabled}
			if data, err := json.Marshal(payload); err == nil {
				select {
				case viewer.outbound <- desktopStreamOutboundMessage{data: data, text: true}:
				default:
				}
			}
		case "set_params":
			fps := message.FPS
			quality := message.Quality
			if fps < 0 || fps > desktopStreamMaxFPS || (quality != 0 && (quality < desktopStreamMinQuality || quality > desktopStreamMaxQuality)) {
				continue
			}
			if fps > 0 || quality > 0 {
				s.desktopStreams.mu.Lock()
				if fps > 0 {
					session.fps = fps
					session.ceilingFPS = fps
					session.adaptGoodWindows = 0
				}
				if quality > 0 {
					session.quality = quality
				}
				s.desktopStreams.mu.Unlock()
				_ = s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
					DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: session.id, TargetFps: uint32(fps), JpegQuality: uint32(quality)},
				}})
			}
		}
	}
}

// adaptDesktopStream implementa a adaptação de qualidade orientada pelas
// estatísticas do navegador: fps medido consistentemente abaixo de 60% do alvo
// reduz fps e depois qualidade; recuperação sustentada acima de 95% restaura
// em direção aos parâmetros originais. Limites rígidos evitam oscilação.
//
// O desenho é o controle de fluxo fechado inspirado na análise comparativa
// do DWService (docs/decisions/analise-comparativa-dwservice.md): a produção
// acompanha o consumo real do cliente nos dois sentidos — degrada imediatamente
// sob congestão e restaura automaticamente quando o consumo sustenta a taxa,
// nunca ultrapassando o teto escolhido pelo operador nem o bitrate inicial.
// A histerese é assimétrica: degrada na primeira janela ruim (lag percebido é
// pior que qualidade reduzida) e exige duas janelas boas consecutivas (~10s)
// para cada degrau de restauração.
func (s *Server) adaptDesktopStream(session *desktopStreamSession, measuredFPS, decodeMS float64) {
	if session.state != "started" || measuredFPS <= 0 {
		return
	}
	s.desktopStreams.mu.Lock()
	target := float64(session.fps)
	ratio := measuredFPS / target
	var newFPS, newQuality, newBitrate int

	// No pipeline jpeg-tiles a produção de frames é dirigida pela atividade
	// da tela: com a tela parada quase nenhum frame é produzido por desenho, e
	// o fps medido no navegador despenca sem que haja qualquer congestão —
	// tratar isso como falha de entrega causava a espiral observada em campo
	// (fps 15→2 e qualidade 75→45 em dois minutos de tela quieta, sem
	// recuperação). O sinal correto de congestão é o descarte no relé: frame
	// produzido que não coube na fila do visualizador porque o downlink não
	// escoou. A degradação jpeg só acontece com evidência de descarte; a
	// recuperação acontece na ausência sustentada de descarte — quando a tela
	// está parada recuperar não custa nada (fps alto não produz frames) e
	// quando a atividade volta a capacidade já está restaurada.
	jpegMode := session.codec != "h264"
	jpegCongested := false
	jpegWindowDropped := uint64(0)
	if jpegMode {
		relayedNow := session.framesRelayed
		droppedNow := session.framesDropped
		windowProduced := (relayedNow - session.adaptLastRelayed) + (droppedNow - session.adaptLastDropped)
		jpegWindowDropped = droppedNow - session.adaptLastDropped
		session.adaptLastRelayed = relayedNow
		session.adaptLastDropped = droppedNow
		// Produção mínima na janela para o descarte ser significativo — com
		// poucos frames a proporção é ruidosa demais.
		jpegCongested = windowProduced >= 8 && jpegWindowDropped*10 > windowProduced
	}

	if (jpegMode && jpegCongested) || (!jpegMode && ratio < 0.6) {
		session.adaptGoodWindows = 0
		if session.codec == "h264" {
			// No codec h264 a qualidade visual é função do bitrate: degrada
			// primeiro o bitrate até o piso, depois a taxa de quadros.
			currentBitrate := session.bitrateKbps
			if currentBitrate <= 0 {
				currentBitrate = 1500
			}
			if currentBitrate > 400 {
				newBitrate = currentBitrate * 3 / 4
			} else if session.fps > 2 {
				newFPS = session.fps - 1
			}
		} else {
			if session.fps > 2 {
				newFPS = session.fps - 1
			} else if session.quality > desktopStreamMinQuality {
				newQuality = session.quality - 10
			}
		}
	} else if (jpegMode && jpegWindowDropped == 0) || (!jpegMode && ratio >= 0.9) {
		session.adaptGoodWindows++
		if session.adaptGoodWindows >= 2 {
			if session.codec == "h264" {
				// Restaura primeiro o bitrate (qualidade visual por custo menor
				// que quadros adicionais), depois a taxa até o teto do operador.
				if session.initialBitrateKbps > 0 && session.bitrateKbps < session.initialBitrateKbps {
					restored := session.bitrateKbps * 4 / 3
					if restored > session.initialBitrateKbps {
						restored = session.initialBitrateKbps
					}
					if restored > session.bitrateKbps {
						newBitrate = restored
					}
				} else if session.ceilingFPS > 0 && session.fps < session.ceilingFPS {
					newFPS = session.fps + 2
					if newFPS > session.ceilingFPS {
						newFPS = session.ceilingFPS
					}
				}
			} else {
				// jpeg-tiles: restaura qualidade primeiro, depois fps — mesma
				// assimetria do h264 transposta ao custo dominante do codec.
				if session.initialQuality > 0 && session.quality < session.initialQuality {
					newQuality = session.quality + 10
					if newQuality > session.initialQuality {
						newQuality = session.initialQuality
					}
				} else if session.ceilingFPS > 0 && session.fps < session.ceilingFPS {
					newFPS = session.fps + 2
					if newFPS > session.ceilingFPS {
						newFPS = session.ceilingFPS
					}
				}
			}
			if newFPS > 0 || newQuality > 0 || newBitrate > 0 {
				session.adaptGoodWindows = 0
			}
		}
	} else {
		// Zona neutra (60%-90%): produção parcialmente acompanhada, sem ação —
		// e a prova de sustentação reinicia.
		session.adaptGoodWindows = 0
	}
	if newFPS == 0 && newQuality == 0 && newBitrate == 0 {
		s.desktopStreams.mu.Unlock()
		return
	}
	if newFPS > 0 {
		session.fps = newFPS
	}
	if newQuality > 0 {
		session.quality = newQuality
	}
	if newBitrate > 0 {
		session.bitrateKbps = newBitrate
	}
	fps := session.fps
	quality := session.quality
	bitrate := session.bitrateKbps
	s.desktopStreams.mu.Unlock()

	s.logger.Info("adaptando streaming de desktop", "stream_id", session.id, "fps", fps, "quality", quality, "bitrate_kbps", bitrate, "measured_fps", measuredFPS)
	_ = s.agents.send(session.deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
		DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: session.id, TargetFps: uint32(fps), JpegQuality: uint32(quality), BitrateKbps: uint32(bitrate)},
	}})
}
