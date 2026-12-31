package agentcore

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/superard/anducore-dmc/agents/shared/uninstallprot"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"google.golang.org/protobuf/proto"
)

func authPayload(deviceID string, nonce []byte) []byte {
	payload := []byte("dmc-agent-auth-v1\n" + deviceID + "\n")
	return append(payload, nonce...)
}

func websocketURL(serverURL string) (string, error) {
	parsed, err := url.Parse(serverURL)
	if err != nil {
		return "", err
	}
	switch parsed.Scheme {
	case "http":
		parsed.Scheme = "ws"
	case "https":
		parsed.Scheme = "wss"
	default:
		return "", fmt.Errorf("esquema de servidor não suportado: %s", parsed.Scheme)
	}
	parsed.Path = strings.TrimSuffix(parsed.Path, "/") + "/api/v1/agents/connect"
	return parsed.String(), nil
}

type clientEnvelopeWriter struct {
	mu   sync.Mutex
	conn *websocket.Conn
}

func (w *clientEnvelopeWriter) write(envelope *agentv1.ClientEnvelope) error {
	data, err := proto.Marshal(envelope)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	return w.conn.WriteMessage(websocket.BinaryMessage, data)
}

// desktopStreamChannelReporter encaminha frames/estados do streaming pelo
// canal do agente com descarte de frames obsoletos: quando a rede não drena na
// velocidade de produção, frames antigos são descartados em favor dos mais
// recentes — comportamento correto para vídeo em tempo real. Estados nunca
// são descartados porque carregam início, falha e estatísticas finais.
type desktopStreamChannelReporter struct {
	writer     *clientEnvelopeWriter
	queue      chan *agentv1.ClientEnvelope
	done       chan struct{}
	indication LocalIndication
	// H.264 não tolera perda parcial de GOP: qualquer quadro descartado
	// corrompe a cadeia de referência do decoder até o próximo keyframe.
	// videoRecovery sinaliza que houve perda e somente um keyframe pode
	// retomar o encaminhamento; keyframeRecoveryRequest registra o pedido de
	// keyframe imediato ao encoder, consumido pelo loop de leitura do helper.
	videoRecovery           atomic.Bool
	keyframeRecoveryRequest atomic.Bool
}

func newDesktopStreamChannelReporter(ctx context.Context, writer *clientEnvelopeWriter, indication LocalIndication) *desktopStreamChannelReporter {
	reporter := &desktopStreamChannelReporter{
		writer: writer, indication: indication,
		queue: make(chan *agentv1.ClientEnvelope, 6), done: make(chan struct{}),
	}
	go func() {
		defer close(reporter.done)
		for {
			select {
			case envelope := <-reporter.queue:
				if err := reporter.writer.write(envelope); err != nil {
					return
				}
				if envelope.GetDesktopStreamState() != nil {
					// Estado terminal ou inicial fecha o ciclo de vida do
					// reporter; frames atrasados após ele seriam inválidos.
					if state := envelope.GetDesktopStreamState().GetState(); state != "started" {
						return
					}
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	return reporter
}

func (r *desktopStreamChannelReporter) EmitStreamFrame(frame *agentv1.DesktopStreamFrame) {
	envelope := &agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopStreamFrame{DesktopStreamFrame: frame}}
	select {
	case r.queue <- envelope:
	default:
		// Fila cheia: descarta o frame mais antigo para preservar o mais
		// recente. Estados são raros e o descarte é aceitável em relação a
		// frames; a implementação mantém simplicidade favorecendo frescor.
		select {
		case <-r.queue:
		default:
		}
		select {
		case r.queue <- envelope:
		default:
		}
	}
}

func (r *desktopStreamChannelReporter) EmitVideoFrame(frame *agentv1.DesktopVideoFrame) {
	// Em recuperação pós-perda, quadros não-keyframe são indecodificáveis:
	// encaminhá-los só gastaria banda produzindo lixo visual até o keyframe.
	if r.videoRecovery.Load() {
		if !frame.GetKeyframe() {
			return
		}
		r.videoRecovery.Store(false)
	}
	envelope := &agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopVideoFrame{DesktopVideoFrame: frame}}
	select {
	case r.queue <- envelope:
	default:
		// Fila cheia: frescor continua valendo, mas o descarte de H.264 só é
		// seguro em GOP inteiro. Drena os quadros obsoletos (preservando
		// estados, que nunca se perdem) e entra em recuperação: descarta
		// tudo até o próximo keyframe e pede keyframe imediato ao encoder,
		// limitando a janela de tela congelada a um intervalo de quadro em
		// vez do GOP completo.
		var kept []*agentv1.ClientEnvelope
	drain:
		for {
			select {
			case pending := <-r.queue:
				if pending.GetDesktopStreamState() != nil {
					kept = append(kept, pending)
				}
			default:
				break drain
			}
		}
		for _, pending := range kept {
			select {
			case r.queue <- pending:
			default:
			}
		}
		if frame.GetKeyframe() {
			select {
			case r.queue <- envelope:
			default:
			}
			return
		}
		r.videoRecovery.Store(true)
		r.keyframeRecoveryRequest.Store(true)
	}
}

// ConsumeKeyframeRecoveryRequest relê e limpa o pedido de keyframe imediato
// gerado por descarte na fila. O loop de leitura do helper o converte em
// mensagem de controle ao encoder, encurtando a recuperação do bitstream.
func (r *desktopStreamChannelReporter) ConsumeKeyframeRecoveryRequest() bool {
	return r.keyframeRecoveryRequest.CompareAndSwap(true, false)
}

// EmitAudioChunk encaminha blocos PCM da captura opt-in de áudio do sistema.
// Disciplina igual à dos frames: em fila cheia, descarta o mais antigo —
// atraso acumulado de áudio é pior que buraco curto.
func (r *desktopStreamChannelReporter) EmitAudioChunk(chunk *agentv1.DesktopAudioChunk) {
	envelope := &agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopAudioChunk{DesktopAudioChunk: chunk}}
	select {
	case r.queue <- envelope:
	default:
		select {
		case <-r.queue:
		default:
		}
		select {
		case r.queue <- envelope:
		default:
		}
	}
}

func (r *desktopStreamChannelReporter) EmitStreamState(state *agentv1.DesktopStreamState) {
	if r.indication != nil && state.GetState() != "started" {
		r.indication.Close()
		r.indication = nil
	}
	envelope := &agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopStreamState{DesktopStreamState: state}}
	select {
	case r.queue <- envelope:
	default:
		// Estados nunca se perdem: em fila cheia, libera espaço descartando o
		// item mais antigo (frames obsoletos) antes de enfileirar.
		select {
		case <-r.queue:
		default:
		}
		r.queue <- envelope
	}
}

type terminalChannelReporter struct {
	writer *clientEnvelopeWriter
}

func (r terminalChannelReporter) Output(sessionID string, data []byte, sequence uint64) error {
	return r.writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_TerminalOutput{
		TerminalOutput: &agentv1.TerminalOutput{SessionId: sessionID, Data: data, Sequence: sequence},
	}})
}

func (r terminalChannelReporter) State(sessionID, state, message string, exitCode int32) error {
	return r.writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_TerminalState{
		TerminalState: &agentv1.TerminalState{
			SessionId: sessionID, State: state, Message: message, ExitCode: exitCode, TimestampMs: time.Now().UnixMilli(),
		},
	}})
}

func zeroBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

func readServerEnvelope(conn *websocket.Conn) (*agentv1.ServerEnvelope, error) {
	messageType, data, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	// Mensagens de abertura de terminal podem transportar credenciais de uso
	// único. O protobuf copia campos bytes durante Unmarshal; o buffer bruto do
	// WebSocket é apagado imediatamente para reduzir cópias residuais.
	defer zeroBytes(data)
	if messageType != websocket.BinaryMessage {
		return nil, fmt.Errorf("mensagem websocket inesperada: %d", messageType)
	}
	var envelope agentv1.ServerEnvelope
	if err := proto.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	return &envelope, nil
}

// UpdateReporter publica o andamento de uma atualização no canal do agente.
type UpdateReporter func(state, message string) error

// UpdateHandler processa um comando de atualização. Implementações devem ser assíncronas
// quando a instalação encerrar o próprio processo do agente.
type UpdateHandler func(ctx context.Context, command *agentv1.UpdateAgentCommand, report UpdateReporter)

// TerminalReporter publica saída e mudanças de estado de um terminal interativo.
type TerminalReporter interface {
	Output(sessionID string, data []byte, sequence uint64) error
	State(sessionID, state, message string, exitCode int32) error
}

// TerminalHandler implementa o terminal da plataforma. Open deve retornar
// rapidamente e manter a sessão em goroutines próprias quando necessário.
type TerminalHandler interface {
	Open(ctx context.Context, request *agentv1.TerminalOpenRequest, reporter TerminalReporter)
	Input(sessionID string, data []byte)
	Resize(sessionID string, cols, rows uint32)
	Close(sessionID, reason string)
}

// ExecuteCommandReporter publica o resultado correlacionado de um comando.
type ExecuteCommandReporter func(result *agentv1.ExecuteCommandResult) error

// ExecuteCommandHandler executa um comando não interativo da plataforma.
type ExecuteCommandHandler func(ctx context.Context, request *agentv1.ExecuteCommandRequest, report ExecuteCommandReporter)

// StartupProgramHandler aplica operações reversíveis em programas de inicialização.
type StartupProgramHandler interface {
	ApplyStartupProgramOperation(ctx context.Context, request *agentv1.StartupProgramOperationRequest) *agentv1.StartupProgramOperationResult
}

// LogQueryHandler consulta logs/eventos do sistema operacional sob demanda.
type LogQueryHandler interface {
	QueryLogs(ctx context.Context, request *agentv1.LogQueryRequest) *agentv1.LogQueryResult
}

// DeviceLockHandler aplica ações básicas e reversíveis de bloqueio/desbloqueio
// de tela usando somente mecanismos legítimos da plataforma.
type DeviceLockHandler interface {
	ApplyDeviceLock(ctx context.Context, request *agentv1.DeviceLockRequest) *agentv1.DeviceLockResult
}

// DesktopCaptureHandler captura uma imagem estática e sob demanda da sessão
// gráfica interativa. A implementação deve falhar explicitamente quando a tela
// estiver bloqueada, segura, headless ou indisponível; nunca deve simular.
type DesktopCaptureHandler interface {
	CaptureDesktop(ctx context.Context, request *agentv1.DesktopCaptureRequest) *agentv1.DesktopCaptureResult
	ProbeCaptureCapabilities(ctx context.Context, requestID string) *agentv1.DesktopCaptureCapabilitiesReport
	InstallCaptureTool(ctx context.Context, request *agentv1.DesktopCaptureToolInstallRequest) *agentv1.DesktopCaptureToolInstallResult
}

// DesktopStreamReporter recebe frames e estados do streaming de desktop para
// encaminhamento ao servidor. A implementação do canal aplica descarte de
// frames obsoletos sob backpressure, preservando os mais recentes.
type DesktopStreamReporter interface {
	EmitStreamFrame(frame *agentv1.DesktopStreamFrame)
	EmitVideoFrame(frame *agentv1.DesktopVideoFrame)
	EmitStreamState(state *agentv1.DesktopStreamState)
	EmitAudioChunk(chunk *agentv1.DesktopAudioChunk)
}

// DesktopStreamHandler controla sessões de streaming de visualização remota.
// StartStream retorna erro imediato somente para indisponibilidades de
// ambiente; falhas posteriores do pipeline chegam pelo reporter como state
// failed. O limite de uma sessão por agente é aplicado pela implementação.
type DesktopStreamHandler interface {
	StartStream(ctx context.Context, request *agentv1.DesktopStreamStart, reporter DesktopStreamReporter) error
	UpdateStream(request *agentv1.DesktopStreamUpdate)
	SendInputEvent(event *agentv1.DesktopInputEvent)
	StopStream(streamID, reason string)
}

// LocalConsentRequest descreve uma operação sensível que pode precisar de
// indicação ou autorização de um usuário interativo local antes de executar.
type LocalConsentRequest struct {
	Operation      string
	Detail         string
	RequestedBy    string
	Mode           string
	TimeoutSeconds uint32
}

// LocalConsentResult informa se a operação foi autorizada. Em modo notify a
// operação não depende da entrega da notificação; em modo consent Approved
// precisa ser true somente após resposta afirmativa explícita do usuário local.
type LocalConsentResult struct {
	Approved bool
	Detail   string
	Error    string
}

// LocalConsentHandler implementa indicação/consentimento na sessão interativa
// local da plataforma. Implementações devem falhar fechadas em modo consent.
type LocalConsentHandler interface {
	Evaluate(ctx context.Context, request LocalConsentRequest) LocalConsentResult
}

// LocalIndication representa um aviso persistente na sessão local. Close é
// idempotente e encerra o aviso em melhor esforço quando a sessão termina.
type LocalIndication interface {
	Close()
}

// LocalIndicationStarter é opcional para plataformas capazes de manter uma
// indicação visível durante uma sessão interativa remota.
type LocalIndicationStarter interface {
	StartIndication(ctx context.Context, request LocalConsentRequest) (LocalIndication, error)
}

// ControlAwareIndication é uma indicação local que reflete ao vivo a mudança
// de modo da sessão remota — visualização versus controle — sem reiniciar o
// aviso. Implementações atualizam a apresentação do indicador persistente;
// plataformas sem indicação persistente simplesmente não implementam.
type ControlAwareIndication interface {
	LocalIndication
	SetControlEnabled(enabled bool)
}

type closeOnceIndication struct {
	once  sync.Once
	close func()
}

func (i *closeOnceIndication) Close() {
	i.once.Do(i.close)
}

type terminalStateIndicationReporter struct {
	delegate   TerminalReporter
	indication LocalIndication
}

func (r terminalStateIndicationReporter) Output(sessionID string, data []byte, sequence uint64) error {
	return r.delegate.Output(sessionID, data, sequence)
}

func (r terminalStateIndicationReporter) State(sessionID, state, message string, exitCode int32) error {
	err := r.delegate.State(sessionID, state, message, exitCode)
	switch state {
	case "exited", "failed", "closed", "unsupported":
		r.indication.Close()
	}
	return err
}

type terminalIndicationHandler struct {
	delegate   TerminalHandler
	indication LocalIndication
}

func (h terminalIndicationHandler) Open(ctx context.Context, request *agentv1.TerminalOpenRequest, reporter TerminalReporter) {
	h.delegate.Open(ctx, request, reporter)
}

func (h terminalIndicationHandler) Input(sessionID string, data []byte) {
	h.delegate.Input(sessionID, data)
}

func (h terminalIndicationHandler) Resize(sessionID string, cols, rows uint32) {
	h.delegate.Resize(sessionID, cols, rows)
}

func (h terminalIndicationHandler) Close(sessionID, reason string) {
	h.indication.Close()
	h.delegate.Close(sessionID, reason)
}

// OperationHandlers reúne capacidades operacionais dependentes de plataforma.
type OperationHandlers struct {
	Terminal        TerminalHandler
	ExecuteCommand  ExecuteCommandHandler
	Files           *FileManager
	StartupPrograms StartupProgramHandler
	Logs            LogQueryHandler
	DeviceLock      DeviceLockHandler
	DesktopCapture  DesktopCaptureHandler
	DesktopStream   DesktopStreamHandler
	LocalConsent    LocalConsentHandler
}

func evaluateLocalConsent(ctx context.Context, handler LocalConsentHandler, operation, detail, mode, requestedBy string, timeoutSeconds uint32) error {
	normalizedMode := strings.ToLower(strings.TrimSpace(mode))
	if normalizedMode == "" || normalizedMode == "disabled" {
		return nil
	}
	if normalizedMode != "notify" && normalizedMode != "consent" {
		return fmt.Errorf("política local de consentimento desconhecida")
	}
	if handler == nil {
		if normalizedMode == "notify" {
			return nil
		}
		return fmt.Errorf("este agente não suporta consentimento local interativo")
	}
	if timeoutSeconds < 15 {
		timeoutSeconds = 15
	}
	if timeoutSeconds > 120 {
		timeoutSeconds = 120
	}
	request := LocalConsentRequest{
		Operation: operation, Detail: detail, RequestedBy: requestedBy, Mode: normalizedMode, TimeoutSeconds: timeoutSeconds,
	}
	if normalizedMode == "notify" {
		_ = handler.Evaluate(ctx, request)
		return nil
	}
	consentCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSeconds+5)*time.Second)
	defer cancel()
	result := handler.Evaluate(consentCtx, request)
	if result.Approved {
		return nil
	}
	message := strings.TrimSpace(result.Error)
	if message == "" {
		message = strings.TrimSpace(result.Detail)
	}
	if message == "" {
		message = "o usuário local não autorizou a operação dentro do tempo limite"
	}
	return fmt.Errorf("consentimento local não concedido: %s", message)
}

func startTerminalLocalIndication(ctx context.Context, handler LocalConsentHandler, mode, detail, requestedBy string, timeoutSeconds uint32) LocalIndication {
	normalizedMode := strings.ToLower(strings.TrimSpace(mode))
	if normalizedMode == "" || normalizedMode == "disabled" {
		return nil
	}
	starter, ok := handler.(LocalIndicationStarter)
	if !ok || starter == nil {
		return nil
	}
	indication, err := starter.StartIndication(ctx, LocalConsentRequest{
		Operation: "terminal interativo ativo", Detail: detail, RequestedBy: requestedBy, Mode: "active", TimeoutSeconds: timeoutSeconds,
	})
	if err != nil || indication == nil {
		return nil
	}
	return &closeOnceIndication{close: indication.Close}
}

func ConnectAndServe(ctx context.Context, cfg Config, info SystemInfo, agentVersion string) error {
	return ConnectAndServeWithUpdateHandler(ctx, cfg, info, agentVersion, nil)
}

type TelemetryCollector interface {
	CollectInventory(ctx context.Context) (*agentv1.InventoryReport, error)
	CollectMetrics(ctx context.Context) (*agentv1.MetricsReport, error)
	CollectUserSessions(ctx context.Context) (*agentv1.UserSessionsReport, error)
}

func ConnectAndServeWithUpdateHandler(ctx context.Context, cfg Config, info SystemInfo, agentVersion string, updateHandler UpdateHandler) error {
	return ConnectAndServeWithTelemetry(ctx, cfg, info, agentVersion, updateHandler, nil)
}

func ConnectAndServeWithTelemetry(ctx context.Context, cfg Config, info SystemInfo, agentVersion string, updateHandler UpdateHandler, telemetryCollector TelemetryCollector) error {
	return ConnectAndServeWithOperations(ctx, cfg, info, agentVersion, updateHandler, telemetryCollector, OperationHandlers{})
}

func ConnectAndServeWithOperations(ctx context.Context, cfg Config, info SystemInfo, agentVersion string, updateHandler UpdateHandler, telemetryCollector TelemetryCollector, operations OperationHandlers) error {
	privateKeyBytes, err := base64.RawURLEncoding.DecodeString(cfg.PrivateKey)
	if err != nil || len(privateKeyBytes) != ed25519.PrivateKeySize {
		return fmt.Errorf("chave privada do agente inválida")
	}
	endpoint, err := websocketURL(cfg.ServerURL)
	if err != nil {
		return err
	}
	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
		Proxy:            http.ProxyFromEnvironment,
	}
	connectionCtx, cancelConnection := context.WithCancel(ctx)
	// Streams de desktop não sobrevivem à queda do canal: sem servidor não há
	// destino para os frames e a captura deixaria de ser autorizada. O stop
	// também faz o helper encerrar por EOF/cancelamento.
	defer func() {
		if operations.DesktopStream != nil {
			operations.DesktopStream.StopStream("", "agent_disconnect")
		}
	}()
	defer cancelConnection()
	conn, _, err := dialer.DialContext(connectionCtx, endpoint, nil)
	if err != nil {
		return fmt.Errorf("conectar ao servidor: %w", err)
	}
	defer conn.Close()
	conn.SetReadLimit(4 * 1024 * 1024)
	go func() {
		<-connectionCtx.Done()
		_ = conn.Close()
	}()
	writer := &clientEnvelopeWriter{conn: conn}
	terminalReporter := terminalChannelReporter{writer: writer}
	speedTests := newSpeedTestManager(writer)
	defer speedTests.close()
	if operations.Files != nil {
		defer operations.Files.Close()
	}

	if err := writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_Hello{
		Hello: &agentv1.AgentHello{
			DeviceId: cfg.DeviceID, AgentVersion: agentVersion, Hostname: info.Hostname, OsType: info.OSType, OsVersion: info.OSVersion, OsArch: info.OSArch,
		},
	}}); err != nil {
		return err
	}

	challengeEnvelope, err := readServerEnvelope(conn)
	if err != nil {
		return fmt.Errorf("ler desafio de autenticação: %w", err)
	}
	challenge := challengeEnvelope.GetAuthChallenge()
	if challenge == nil || len(challenge.Nonce) == 0 {
		if failure := challengeEnvelope.GetAuthResult(); failure != nil {
			if failure.Code == "device_not_found" {
				return ErrDeviceRemoved
			}
			return fmt.Errorf("autenticação recusada: %s", failure.Message)
		}
		return fmt.Errorf("desafio de autenticação ausente")
	}
	signature := ed25519.Sign(ed25519.PrivateKey(privateKeyBytes), authPayload(cfg.DeviceID, challenge.Nonce))
	if err := writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_AuthResponse{
		AuthResponse: &agentv1.AuthResponse{Signature: signature},
	}}); err != nil {
		return err
	}

	resultEnvelope, err := readServerEnvelope(conn)
	if err != nil {
		return fmt.Errorf("ler resultado de autenticação: %w", err)
	}
	result := resultEnvelope.GetAuthResult()
	if result == nil {
		return fmt.Errorf("resultado de autenticação ausente")
	}
	if !result.Accepted {
		if result.Code == "device_not_found" {
			return ErrDeviceRemoved
		}
		return fmt.Errorf("autenticação recusada: %s", result.Message)
	}
	telemetryEnabled := atomic.Bool{}
	telemetryEnabled.Store(result.DeviceStatus != "pending" && result.DeviceStatus != "disabled")
	telemetryNow := make(chan struct{}, 1)

	// Indicação persistente da sessão de streaming ativa, quando a plataforma
	// suporta atualização ao vivo — o handler de DesktopStreamUpdate alterna
	// visualização↔controle nela.
	var streamIndicationMu sync.Mutex
	var streamIndication ControlAwareIndication

	readErrors := make(chan error, 1)
	go func() {
		for {
			envelope, err := readServerEnvelope(conn)
			if err != nil {
				readErrors <- err
				return
			}
			if notice := envelope.GetNotice(); notice != nil {
				if notice.Code == "device_approved" {
					telemetryEnabled.Store(true)
					select {
					case telemetryNow <- struct{}{}:
					default:
					}
				}
				if notice.Code == "device_removed" {
					readErrors <- ErrDeviceRemoved
					return
				}
				continue
			}
			if open := envelope.GetTerminalOpen(); open != nil {
				if operations.Terminal == nil {
					_ = terminalReporter.State(open.SessionId, "unsupported", "este agente não suporta terminal remoto", -1)
					continue
				}
				go func(request *agentv1.TerminalOpenRequest) {
					detail := "shell " + request.GetShell()
					if request.GetUsername() != "" {
						detail += " no contexto do usuário " + request.GetUsername()
					} else {
						detail += " no contexto do serviço do agente"
					}
					if err := evaluateLocalConsent(connectionCtx, operations.LocalConsent, "terminal interativo", detail, request.GetConsentMode(), request.GetRequestedBy(), request.GetConsentTimeoutSeconds()); err != nil {
						_ = terminalReporter.State(request.SessionId, "failed", err.Error(), -1)
						return
					}
					terminalHandler := operations.Terminal
					var reporter TerminalReporter = terminalReporter
					if indication := startTerminalLocalIndication(connectionCtx, operations.LocalConsent, request.GetConsentMode(), detail, request.GetRequestedBy(), request.GetConsentTimeoutSeconds()); indication != nil {
						reporter = terminalStateIndicationReporter{delegate: reporter, indication: indication}
						terminalHandler = terminalIndicationHandler{delegate: terminalHandler, indication: indication}
					}
					terminalHandler.Open(connectionCtx, request, reporter)
				}(open)
				continue
			}
			if input := envelope.GetTerminalInput(); input != nil {
				if operations.Terminal != nil {
					operations.Terminal.Input(input.SessionId, input.Data)
				}
				continue
			}
			if resize := envelope.GetTerminalResize(); resize != nil {
				if operations.Terminal != nil {
					operations.Terminal.Resize(resize.SessionId, resize.Cols, resize.Rows)
				}
				continue
			}
			if closeRequest := envelope.GetTerminalClose(); closeRequest != nil {
				if operations.Terminal != nil {
					operations.Terminal.Close(closeRequest.SessionId, closeRequest.Reason)
				}
				continue
			}
			if executeRequest := envelope.GetExecuteCommand(); executeRequest != nil {
				reporter := func(result *agentv1.ExecuteCommandResult) error {
					result.CommandId = executeRequest.CommandId
					if result.TimestampMs == 0 {
						result.TimestampMs = time.Now().UnixMilli()
					}
					return writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_ExecuteCommandResult{
						ExecuteCommandResult: result,
					}})
				}
				if operations.ExecuteCommand == nil {
					_ = reporter(&agentv1.ExecuteCommandResult{State: "unsupported", Error: "este agente não suporta execução remota de comandos", ExitCode: -1})
					continue
				}
				go func(request *agentv1.ExecuteCommandRequest) {
					detail := "execução não interativa pelo shell " + request.GetShell()
					if err := evaluateLocalConsent(connectionCtx, operations.LocalConsent, "comando remoto", detail, request.GetConsentMode(), request.GetRequestedBy(), request.GetConsentTimeoutSeconds()); err != nil {
						_ = reporter(&agentv1.ExecuteCommandResult{State: "failed", Error: err.Error(), ExitCode: -1})
						return
					}
					operations.ExecuteCommand(connectionCtx, request, reporter)
				}(executeRequest)
				continue
			}
			if listRequest := envelope.GetFileList(); listRequest != nil {
				if operations.Files == nil {
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileListResult{
						FileListResult: &agentv1.FileListResult{RequestId: listRequest.RequestId, State: "unsupported", Error: "este agente não suporta exploração de arquivos"},
					}})
					continue
				}
				go func(request *agentv1.FileListRequest) {
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileListResult{
						FileListResult: operations.Files.List(request),
					}})
				}(listRequest)
				continue
			}
			if operationRequest := envelope.GetFileOperation(); operationRequest != nil {
				if operations.Files == nil {
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileOperationResult{
						FileOperationResult: &agentv1.FileOperationResult{RequestId: operationRequest.RequestId, State: "unsupported", Error: "este agente não suporta operações de arquivos"},
					}})
					continue
				}
				go func(request *agentv1.FileOperationRequest) {
					if request.GetOperation() == "delete" && request.GetRecursive() {
						watchDone := make(chan struct{})
						defer close(watchDone)
						go func() {
							select {
							case <-connectionCtx.Done():
								operations.Files.CancelOperation(request.RequestId)
							case <-watchDone:
							}
						}()
					}
					result := operations.Files.OperationWithProgress(request, func(progress *agentv1.FileOperationProgress) {
						_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileOperationProgress{
							FileOperationProgress: progress,
						}})
					})
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileOperationResult{
						FileOperationResult: result,
					}})
				}(operationRequest)
				continue
			}
			if cancelRequest := envelope.GetFileOperationCancel(); cancelRequest != nil {
				if operations.Files != nil {
					operations.Files.CancelOperation(cancelRequest.RequestId)
				}
				continue
			}
			if scanRequest := envelope.GetFileScan(); scanRequest != nil {
				if operations.Files == nil {
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileScanResult{
						FileScanResult: &agentv1.FileScanResult{RequestId: scanRequest.RequestId, State: "unsupported", Error: "este agente não suporta análise de uso de disco"},
					}})
					continue
				}
				go func(request *agentv1.FileScanRequest) {
					watchDone := make(chan struct{})
					defer close(watchDone)
					go func() {
						select {
						case <-connectionCtx.Done():
							operations.Files.CancelOperation(request.RequestId)
						case <-watchDone:
						}
					}()
					result := operations.Files.ScanDisk(request, func(progress *agentv1.FileScanProgress) {
						_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileScanProgress{
							FileScanProgress: progress,
						}})
					})
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileScanResult{
						FileScanResult: result,
					}})
				}(scanRequest)
				continue
			}
			if speedTestStart := envelope.GetSpeedTestStart(); speedTestStart != nil {
				speedTests.start(speedTestStart)
				continue
			}
			if speedTestDownloadChunk := envelope.GetSpeedTestDownloadChunk(); speedTestDownloadChunk != nil {
				speedTests.downloadChunk(speedTestDownloadChunk)
				continue
			}
			if speedTestStartUpload := envelope.GetSpeedTestStartUpload(); speedTestStartUpload != nil {
				speedTests.startUpload(connectionCtx, speedTestStartUpload)
				continue
			}
			if speedTestCancel := envelope.GetSpeedTestCancel(); speedTestCancel != nil {
				speedTests.cancel(speedTestCancel)
				continue
			}
			if startupRequest := envelope.GetStartupProgramOperation(); startupRequest != nil {
				reporter := func(result *agentv1.StartupProgramOperationResult) error {
					result.RequestId = startupRequest.RequestId
					if result.TimestampMs == 0 {
						result.TimestampMs = time.Now().UnixMilli()
					}
					return writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_StartupProgramOperationResult{
						StartupProgramOperationResult: result,
					}})
				}
				if operations.StartupPrograms == nil {
					_ = reporter(&agentv1.StartupProgramOperationResult{State: "unsupported", Error: "este agente não suporta gerenciamento de programas de inicialização"})
					continue
				}
				go func(request *agentv1.StartupProgramOperationRequest) {
					_ = reporter(operations.StartupPrograms.ApplyStartupProgramOperation(connectionCtx, request))
				}(startupRequest)
				continue
			}
			if logRequest := envelope.GetLogQuery(); logRequest != nil {
				reporter := func(result *agentv1.LogQueryResult) error {
					result.RequestId = logRequest.RequestId
					if result.TimestampMs == 0 {
						result.TimestampMs = time.Now().UnixMilli()
					}
					return writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_LogQueryResult{
						LogQueryResult: result,
					}})
				}
				if operations.Logs == nil {
					_ = reporter(&agentv1.LogQueryResult{State: "unsupported", Error: "este agente não suporta consulta remota de logs"})
					continue
				}
				go func(request *agentv1.LogQueryRequest) {
					_ = reporter(operations.Logs.QueryLogs(connectionCtx, request))
				}(logRequest)
				continue
			}
			if protectionConfig := envelope.GetUninstallProtectionConfig(); protectionConfig != nil {
				if err := uninstallprot.ApplyConfig(protectionConfig); err != nil {
					fmt.Fprintf(os.Stderr, "dmc-agent: falha ao persistir proteção de desinstalação: %v\n", err)
				}
				continue
			}
			if uninstallCommand := envelope.GetRemoteUninstall(); uninstallCommand != nil {
				result := &agentv1.RemoteUninstallResult{OperationId: uninstallCommand.OperationId}
				if err := uninstallprot.PerformRemoteUninstall(); err != nil {
					result.State = "failed"
					result.Error = err.Error()
				} else {
					result.State = "started"
				}
				_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_RemoteUninstallResult{
					RemoteUninstallResult: result,
				}})
				continue
			}
			if deviceLockRequest := envelope.GetDeviceLock(); deviceLockRequest != nil {
				reporter := func(result *agentv1.DeviceLockResult) error {
					result.RequestId = deviceLockRequest.RequestId
					if result.Action == "" {
						result.Action = deviceLockRequest.Action
					}
					if result.TimestampMs == 0 {
						result.TimestampMs = time.Now().UnixMilli()
					}
					return writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DeviceLockResult{
						DeviceLockResult: result,
					}})
				}
				if operations.DeviceLock == nil {
					_ = reporter(&agentv1.DeviceLockResult{State: "unsupported", Error: "este agente não suporta bloqueio remoto de sessão"})
					continue
				}
				go func(request *agentv1.DeviceLockRequest) {
					_ = reporter(operations.DeviceLock.ApplyDeviceLock(connectionCtx, request))
				}(deviceLockRequest)
				continue
			}
			if captureRequest := envelope.GetDesktopCapture(); captureRequest != nil {
				reporter := func(result *agentv1.DesktopCaptureResult) error {
					result.CaptureId = captureRequest.CaptureId
					if result.TimestampMs == 0 {
						result.TimestampMs = time.Now().UnixMilli()
					}
					return writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopCaptureResult{
						DesktopCaptureResult: result,
					}})
				}
				if operations.DesktopCapture == nil {
					_ = reporter(&agentv1.DesktopCaptureResult{State: "unsupported", Error: "este agente não suporta captura de desktop"})
					continue
				}
				go func(request *agentv1.DesktopCaptureRequest) {
					detail := "Um administrador solicitou uma captura única da área de trabalho deste dispositivo."
					if err := evaluateLocalConsent(connectionCtx, operations.LocalConsent, "captura de tela remota", detail, request.ConsentMode, request.RequestedBy, request.ConsentTimeoutSeconds); err != nil {
						_ = reporter(&agentv1.DesktopCaptureResult{State: "failed", Error: err.Error()})
						return
					}
					_ = reporter(operations.DesktopCapture.CaptureDesktop(connectionCtx, request))
				}(captureRequest)
				continue
			}
			if streamStart := envelope.GetDesktopStreamStart(); streamStart != nil {
				if operations.DesktopStream == nil {
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopStreamState{
						DesktopStreamState: &agentv1.DesktopStreamState{StreamId: streamStart.StreamId, State: "failed", Error: "este agente não suporta streaming de desktop", TimestampMs: time.Now().UnixMilli()},
					}})
					continue
				}
				go func(request *agentv1.DesktopStreamStart) {
					receivedAt := time.Now()
					detail := "Um administrador solicitou uma sessão contínua de visualização remota da área de trabalho deste dispositivo."
					if err := evaluateLocalConsent(connectionCtx, operations.LocalConsent, "visualização remota da área de trabalho", detail, request.ConsentMode, request.RequestedBy, request.ConsentTimeoutSeconds); err != nil {
						_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopStreamState{
							DesktopStreamState: &agentv1.DesktopStreamState{StreamId: request.StreamId, State: "failed", Error: err.Error(), TimestampMs: time.Now().UnixMilli()},
						}})
						return
					}
					// Indicação persistente durante a sessão quando a
					// plataforma suporta — mesmo desenho do terminal. O modo
					// disabled suprime a sinalização: é a escolha explícita do
					// administrador para acesso verdadeiramente unattended
					// (servidores não supervisionados, terminais de
					// monitoração), protegida no servidor pela permissão
					// unattended e por exigência de versão do agente.
					var indication LocalIndication
					mode := strings.ToLower(strings.TrimSpace(request.ConsentMode))
					if mode != "" && mode != "disabled" {
						if starter, ok := operations.LocalConsent.(LocalIndicationStarter); ok {
							if started, err := starter.StartIndication(connectionCtx, LocalConsentRequest{
								Operation: "visualização remota da área de trabalho", Detail: detail,
								RequestedBy: request.RequestedBy, Mode: request.ConsentMode, TimeoutSeconds: request.ConsentTimeoutSeconds,
							}); err == nil {
								indication = started
							}
						}
					}
					reporter := newDesktopStreamChannelReporter(connectionCtx, writer, indication)
					// Registra a indicação da sessão para que updates de
					// controle (DesktopStreamUpdate.control_enabled) possam
					// alternar o aviso local visualização↔controle, e limpa
					// a referência quando a sessão encerra.
					if ca, ok := indication.(ControlAwareIndication); ok && ca != nil {
						streamIndicationMu.Lock()
						streamIndication = ca
						streamIndicationMu.Unlock()
						defer func() {
							streamIndicationMu.Lock()
							streamIndication = nil
							streamIndicationMu.Unlock()
						}()
					}
					// Mede o trecho anterior ao spawn do helper (consentimento +
					// indicação local): o restante do caminho é medido dentro
					// do streamer e no stderr do próprio helper.
					fmt.Fprintf(os.Stderr, "%s stream %s: consentimento e indicação em %dms\n",
						time.Now().Format("2006-01-02T15:04:05.000-07:00"), request.StreamId, time.Since(receivedAt).Milliseconds())
					if err := operations.DesktopStream.StartStream(connectionCtx, request, reporter); err != nil {
						if indication != nil {
							indication.Close()
						}
						_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopStreamState{
							DesktopStreamState: &agentv1.DesktopStreamState{StreamId: request.StreamId, State: "failed", Error: err.Error(), TimestampMs: time.Now().UnixMilli()},
						}})
					}
				}(streamStart)
				continue
			}
			if streamStop := envelope.GetDesktopStreamStop(); streamStop != nil {
				if operations.DesktopStream != nil {
					operations.DesktopStream.StopStream(streamStop.StreamId, streamStop.Reason)
				}
				continue
			}
			if streamUpdate := envelope.GetDesktopStreamUpdate(); streamUpdate != nil {
				// Transição de controle vinda do servidor: a indicação local
				// persistente alterna entre visualização e controle.
				if streamUpdate.ControlEnabled != nil {
					streamIndicationMu.Lock()
					indication := streamIndication
					streamIndicationMu.Unlock()
					if indication != nil {
						indication.SetControlEnabled(streamUpdate.GetControlEnabled())
					}
				}
				if operations.DesktopStream != nil {
					operations.DesktopStream.UpdateStream(streamUpdate)
				}
				continue
			}
			if inputEvent := envelope.GetDesktopInputEvent(); inputEvent != nil {
				if operations.DesktopStream != nil {
					operations.DesktopStream.SendInputEvent(inputEvent)
				}
				continue
			}
			if capabilitiesRequest := envelope.GetDesktopCaptureCapabilities(); capabilitiesRequest != nil {
				if operations.DesktopCapture == nil {
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopCaptureCapabilitiesReport{
						DesktopCaptureCapabilitiesReport: &agentv1.DesktopCaptureCapabilitiesReport{RequestId: capabilitiesRequest.RequestId, State: "unsupported", Error: "este agente não suporta captura de desktop"},
					}})
					continue
				}
				go func(request *agentv1.DesktopCaptureCapabilitiesRequest) {
					report := operations.DesktopCapture.ProbeCaptureCapabilities(connectionCtx, request.RequestId)
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopCaptureCapabilitiesReport{
						DesktopCaptureCapabilitiesReport: report,
					}})
				}(capabilitiesRequest)
				continue
			}
			if installRequest := envelope.GetDesktopCaptureToolInstall(); installRequest != nil {
				reporter := func(result *agentv1.DesktopCaptureToolInstallResult) error {
					if result.TimestampMs == 0 {
						result.TimestampMs = time.Now().UnixMilli()
					}
					return writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopCaptureToolInstallResult{
						DesktopCaptureToolInstallResult: result,
					}})
				}
				if operations.DesktopCapture == nil {
					_ = reporter(&agentv1.DesktopCaptureToolInstallResult{InstallId: installRequest.InstallId, State: "unsupported", Error: "este agente não suporta captura de desktop"})
					continue
				}
				go func(request *agentv1.DesktopCaptureToolInstallRequest) {
					_ = reporter(operations.DesktopCapture.InstallCaptureTool(connectionCtx, request))
				}(installRequest)
				continue
			}
			if readRequest := envelope.GetFileRead(); readRequest != nil {
				if operations.Files == nil {
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileReadChunk{
						FileReadChunk: &agentv1.FileReadChunk{TransferId: readRequest.TransferId, State: "unsupported", Error: "este agente não suporta transferência de arquivos", Offset: readRequest.Offset},
					}})
					continue
				}
				go func(request *agentv1.FileReadRequest) {
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileReadChunk{
						FileReadChunk: operations.Files.Read(request),
					}})
				}(readRequest)
				continue
			}
			if writeRequest := envelope.GetFileWrite(); writeRequest != nil {
				if operations.Files == nil {
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileWriteAck{
						FileWriteAck: &agentv1.FileWriteAck{TransferId: writeRequest.TransferId, State: "unsupported", Error: "este agente não suporta transferência de arquivos", Offset: writeRequest.Offset, Final: writeRequest.Final},
					}})
					continue
				}
				go func(request *agentv1.FileWriteChunk) {
					_ = writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_FileWriteAck{
						FileWriteAck: operations.Files.Write(request),
					}})
				}(writeRequest)
				continue
			}
			if abortRequest := envelope.GetFileTransferAbort(); abortRequest != nil {
				if operations.Files != nil {
					operations.Files.Abort(abortRequest)
				}
				continue
			}
			command := envelope.GetUpdateAgent()
			if command == nil {
				continue
			}
			reporter := func(state, message string) error {
				return writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_UpdateAgentStatus{
					UpdateAgentStatus: &agentv1.UpdateAgentStatus{
						State: state, Message: message, Version: command.Version, TimestampMs: time.Now().UnixMilli(),
					},
				}})
			}
			if updateHandler == nil {
				_ = reporter("unsupported", "este agente não suporta atualização remota")
				continue
			}
			go updateHandler(connectionCtx, command, reporter)
		}
	}()

	sendTelemetry := func(includeInventory bool) error {
		if telemetryCollector == nil || !telemetryEnabled.Load() {
			return nil
		}
		if includeInventory {
			report, err := telemetryCollector.CollectInventory(connectionCtx)
			if err == nil && report != nil {
				if err := writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_InventoryReport{InventoryReport: report}}); err != nil {
					return err
				}
			}
		}
		report, err := telemetryCollector.CollectMetrics(connectionCtx)
		if err == nil && report != nil {
			if err := writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_MetricsReport{MetricsReport: report}}); err != nil {
				return err
			}
		}
		sessionsReport, err := telemetryCollector.CollectUserSessions(connectionCtx)
		if err != nil || sessionsReport == nil {
			return nil
		}
		return writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_UserSessionsReport{UserSessionsReport: sessionsReport}})
	}
	if err := sendTelemetry(true); err != nil {
		return err
	}

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	inventoryTicker := time.NewTicker(15 * time.Minute)
	defer inventoryTicker.Stop()
	metricsTicker := time.NewTicker(time.Minute)
	defer metricsTicker.Stop()
	sendHeartbeat := func() error {
		return writer.write(&agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_Heartbeat{
			Heartbeat: &agentv1.Heartbeat{TimestampMs: time.Now().UnixMilli()},
		}})
	}
	if err := sendHeartbeat(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-readErrors:
			if ctx.Err() != nil {
				return nil
			}
			if errors.Is(err, ErrDeviceRemoved) {
				return err
			}
			return fmt.Errorf("conexão com servidor encerrada: %w", err)
		case <-telemetryNow:
			if err := sendTelemetry(true); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return fmt.Errorf("enviar telemetria: %w", err)
			}
		case <-inventoryTicker.C:
			if err := sendTelemetry(true); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return fmt.Errorf("enviar inventário: %w", err)
			}
		case <-metricsTicker.C:
			if err := sendTelemetry(false); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return fmt.Errorf("enviar métricas: %w", err)
			}
		case <-ticker.C:
			if err := sendHeartbeat(); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return fmt.Errorf("enviar heartbeat: %w", err)
			}
		}
	}
}

// EmitCursorUpdate encaminha atualizações de cursor pelo mesmo canal de
// streaming. As mensagens são minúsculas e renovadas a ~30Hz, então o descarte
// silencioso sob fila cheia é a disciplina correta — nenhum estado depende de
// uma amostra individual de posição.
func (r *desktopStreamChannelReporter) EmitCursorUpdate(update *agentv1.DesktopCursorUpdate) {
	envelope := &agentv1.ClientEnvelope{Payload: &agentv1.ClientEnvelope_DesktopCursorUpdate{DesktopCursorUpdate: update}}
	select {
	case r.queue <- envelope:
	default:
	}
}
