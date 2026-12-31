package httpapi

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type fakeDesktopStreamHandler struct {
	mu       sync.Mutex
	started  chan *agentv1.DesktopStreamStart
	updated  chan *agentv1.DesktopStreamUpdate
	input    chan *agentv1.DesktopInputEvent
	stopped  chan string
	reporter agentcore.DesktopStreamReporter
	streamID string
}

func newFakeDesktopStreamHandler() *fakeDesktopStreamHandler {
	return &fakeDesktopStreamHandler{
		started: make(chan *agentv1.DesktopStreamStart, 1),
		updated: make(chan *agentv1.DesktopStreamUpdate, 4),
		input:   make(chan *agentv1.DesktopInputEvent, 8),
		stopped: make(chan string, 1),
	}
}

func (h *fakeDesktopStreamHandler) StartStream(_ context.Context, request *agentv1.DesktopStreamStart, reporter agentcore.DesktopStreamReporter) error {
	h.mu.Lock()
	h.reporter = reporter
	h.streamID = request.StreamId
	h.mu.Unlock()
	h.started <- request
	return nil
}

func (h *fakeDesktopStreamHandler) UpdateStream(request *agentv1.DesktopStreamUpdate) {
	h.updated <- request
}

func (h *fakeDesktopStreamHandler) SendInputEvent(event *agentv1.DesktopInputEvent) {
	h.input <- event
}

func (h *fakeDesktopStreamHandler) StopStream(streamID, _ string) {
	h.stopped <- streamID
	// O agente real confirma o encerramento com estado terminal — reproduzir
	// esse comportamento exercita o caminho completo de finalização.
	h.mu.Lock()
	reporter := h.reporter
	h.mu.Unlock()
	if reporter != nil {
		reporter.EmitStreamState(&agentv1.DesktopStreamState{
			StreamId: streamID, State: "ended", TimestampMs: time.Now().UnixMilli(),
		})
	}
}

func (h *fakeDesktopStreamHandler) emitStarted() {
	h.mu.Lock()
	reporter, streamID := h.reporter, h.streamID
	h.mu.Unlock()
	reporter.EmitStreamState(&agentv1.DesktopStreamState{
		StreamId: streamID, State: "started", Mechanism: "fake_stream",
		TimestampMs: time.Now().UnixMilli(),
	})
}

func (h *fakeDesktopStreamHandler) emitFrame(seq uint64, tilePayload []byte) {
	h.mu.Lock()
	reporter, streamID := h.reporter, h.streamID
	h.mu.Unlock()
	reporter.EmitStreamFrame(&agentv1.DesktopStreamFrame{
		StreamId: streamID, Sequence: seq, Width: 320, Height: 200, Keyframe: seq == 1,
		Tiles:             []*agentv1.DesktopStreamTile{{X: 0, Y: 0, Width: 320, Height: 200, Jpeg: tilePayload}},
		CaptureDurationMs: 5, EncodeDurationMs: 3, TimestampMs: time.Now().UnixMilli(),
	})
}

func TestDesktopStreamPipelineRelayAndStop(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopStreamMonitorAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	streamHandler := newFakeDesktopStreamHandler()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopStreamMonitorAgentVersion, agentcore.OperationHandlers{DesktopStream: streamHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70,"monitor_selection":"all"}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar stream status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)["stream"].(map[string]any)
	streamID := created["id"].(string)

	var start *agentv1.DesktopStreamStart
	select {
	case start = <-streamHandler.started:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu início de stream")
	}
	if start.TargetFps != 5 || start.JpegQuality != 70 || start.ConsentMode != remoteAccessConsentNotify || start.RequestedBy == "" || start.MonitorSelection != "all" {
		t.Fatalf("parâmetros entregues ao agente inesperados: %#v", start)
	}
	if created["monitor_selection"] != "all" {
		t.Fatalf("snapshot inicial sem seleção de monitor: %#v", created)
	}

	// Navegador conecta ao WebSocket do servidor.
	wsURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/devices/" + deviceID + "/desktop-streams/" + streamID + "/ws"
	header := http.Header{}
	header.Add("Cookie", cookie.Name+"="+cookie.Value)
	socket, wsResponse, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		status := 0
		if wsResponse != nil {
			status = wsResponse.StatusCode
		}
		t.Fatalf("websocket do navegador falhou status=%d err=%v", status, err)
	}
	defer socket.Close()

	// Com o visualizador conectado a sessão está protegida: segundo stream no
	// mesmo dispositivo deve ser recusado por concorrência.
	conflict := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70}`), cookie, true)
	if conflict.Code != http.StatusTooManyRequests {
		t.Fatalf("segundo stream deveria ser recusado por concorrência, status=%d body=%s", conflict.Code, conflict.Body.String())
	}

	streamHandler.emitStarted()

	// O cliente reporta estado inicial e ajuste de parâmetros pelo canal.
	if err := socket.WriteJSON(map[string]any{"type": "set_params", "fps": 8, "quality": 80}); err != nil {
		t.Fatal(err)
	}
	select {
	case update := <-streamHandler.updated:
		if update.TargetFps != 8 || update.JpegQuality != 80 {
			t.Fatalf("atualização de parâmetros inesperada: %#v", update)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu atualização de parâmetros")
	}

	// Frame emitido pelo agente deve chegar ao navegador como mensagem binária
	// no formato [u32 jsonlen][json][payload].
	streamHandler.emitFrame(1, []byte{0xFF, 0xD8, 0xFF, 0xD9})
	deadline := time.Now().Add(2 * time.Second)
	gotFrame := false
	for time.Now().Before(deadline) && !gotFrame {
		_ = socket.SetReadDeadline(time.Now().Add(2 * time.Second))
		messageType, payload, err := socket.ReadMessage()
		if err != nil {
			t.Fatalf("leitura do websocket falhou: %v", err)
		}
		if messageType != websocket.BinaryMessage {
			continue
		}
		if len(payload) < 4 {
			t.Fatal("frame binário curto demais")
		}
		metaLength := binary.BigEndian.Uint32(payload[:4])
		if int(metaLength) > len(payload)-4 {
			t.Fatal("metadados de frame estouram o envelope")
		}
		var meta map[string]any
		if err := json.Unmarshal(payload[4:4+metaLength], &meta); err != nil {
			t.Fatalf("metadados do frame inválidos: %v", err)
		}
		if meta["width"] != float64(320) || meta["height"] != float64(200) || meta["keyframe"] != true {
			t.Fatalf("metadados do frame inesperados: %#v", meta)
		}
		tiles, ok := meta["tiles"].([]any)
		if !ok || len(tiles) != 1 {
			t.Fatalf("tiles do frame inesperados: %#v", meta)
		}
		tile := tiles[0].(map[string]any)
		tileLength := int(tile["len"].(float64))
		tileBytes := payload[4+int(metaLength) : 4+int(metaLength)+tileLength]
		if len(tileBytes) != 4 || tileBytes[0] != 0xFF || tileBytes[3] != 0xD9 {
			t.Fatalf("payload do tile inesperado: %x", tileBytes)
		}
		gotFrame = true
	}
	if !gotFrame {
		t.Fatal("nenhum frame binário chegou ao navegador")
	}

	// O estado REST deve refletir a sessão iniciada.
	stateResponse := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-streams/"+streamID, nil, cookie, false)
	if stateResponse.Code != http.StatusOK {
		t.Fatalf("consultar stream status=%d", stateResponse.Code)
	}
	stream := decodeResponse(t, stateResponse)["stream"].(map[string]any)
	if stream["state"] != "started" || stream["mechanism"] != "fake_stream" || stream["monitor_selection"] != "all" {
		t.Fatalf("estado do stream inesperado: %#v", stream)
	}
	if stream["frames_relayed"].(float64) == 0 {
		t.Fatalf("contadores de relay zerados: %#v", stream)
	}

	// DELETE encerra a sessão e o agente recebe a parada.
	deleteResponse := performJSONRequest(t, handler, http.MethodDelete, "/api/v1/devices/"+deviceID+"/desktop-streams/"+streamID, nil, cookie, true)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("encerrar stream status=%d body=%s", deleteResponse.Code, deleteResponse.Body.String())
	}
	select {
	case stoppedID := <-streamHandler.stopped:
		if stoppedID != streamID {
			t.Fatalf("parada entregue ao agente com id inesperado: %s", stoppedID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu parada de stream")
	}

	finished := waitDesktopStreamState(t, handler, cookie, deviceID, streamID, "ended")
	if finished["end_reason"] == "" {
		t.Fatalf("stream finalizado sem razão: %#v", finished)
	}

	cancel()
	select {
	case <-agentDone:
	case <-time.After(2 * time.Second):
		t.Fatal("agente de teste não encerrou")
	}
}

func TestDesktopStreamMonitorSelectionValidation(t *testing.T) {
	valid := []string{"", "primary", "PRIMARY", "all", `\\.\DISPLAY1`, `\\.\DISPLAY12`, "eDP-1", "HDMI-1", "DP-2", "XWAYLAND0", "display1"}
	for _, selection := range valid {
		if !desktopStreamMonitorSelectionValid(selection) {
			t.Fatalf("seleção válida recusada: %q", selection)
		}
	}
	invalid := []string{`\\.\DISPLAY`, `\\.\DISPLAYx`, `\\.\DISPLAY1x`, `\\.\DISPLAY1` + string(rune(0)), "mon itor", "mon/itor", "mon\\itor", strings.Repeat("9", 129)}
	for _, selection := range invalid {
		if desktopStreamMonitorSelectionValid(selection) {
			t.Fatalf("seleção inválida aceita: %q", selection)
		}
	}
}

func waitDesktopStreamState(t *testing.T, handler http.Handler, cookie *http.Cookie, deviceID, streamID, wanted string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		response := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-streams/"+streamID, nil, cookie, false)
		if response.Code == http.StatusOK {
			stream := decodeResponse(t, response)["stream"].(map[string]any)
			if stream["state"] == wanted {
				return stream
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("stream não chegou ao estado %s", wanted)
	return nil
}

func TestDesktopStreamRejectsOldAgent(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, "0.2.31")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.2.31", agentcore.OperationHandlers{})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)
	defer func() {
		cancel()
		select {
		case <-agentDone:
		case <-time.After(2 * time.Second):
		}
	}()

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70}`), cookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("agente antigo deveria ser recusado, status=%d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "desktop_stream_unsupported") {
		t.Fatalf("código de erro inesperado: %s", response.Body.String())
	}
}

func TestDesktopStreamRejectsInvalidParams(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopStreamAgentVersion)

	for _, body := range []string{`{"fps":99,"quality":70}`, `{"fps":5,"quality":5}`} {
		response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(body), cookie, true)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("parâmetros %s deveriam ser recusados, status=%d body=%s", body, response.Code, response.Body.String())
		}
	}
}

func TestDesktopStreamViewerWithoutDeviceAccessRejected(t *testing.T) {
	handler, db := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopStreamAgentVersion)

	// Usuário visualizador sem permissão de acesso remoto não pode criar stream.
	viewerCookie := createVerifiedCopiedUserSession(t, handler, db, "viewerstream", "viewer")
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70}`), viewerCookie, true)
	if response.Code == http.StatusAccepted || response.Code == http.StatusOK {
		t.Fatalf("usuário sem permissão não deveria iniciar stream, status=%d", response.Code)
	}
}

func TestDesktopStreamRejectsPortalXDGMethod(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopStreamAgentVersion)

	// portal-xdg deixou de ser método de streaming na 0.4.1: a captura contínua
	// pela API Screenshot do portal derrubava o xdg-desktop-portal-gnome.
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70,"method":"portal-xdg"}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("método portal-xdg deveria ser recusado no streaming, status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDesktopStreamListCollection(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopStreamAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	streamHandler := newFakeDesktopStreamHandler()
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopStreamAgentVersion, agentcore.OperationHandlers{DesktopStream: streamHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar stream status=%d body=%s", response.Code, response.Body.String())
	}
	streamID := decodeResponse(t, response)["stream"].(map[string]any)["id"].(string)

	list := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-streams", nil, cookie, false)
	if list.Code != http.StatusOK {
		t.Fatalf("listagem status=%d body=%s", list.Code, list.Body.String())
	}
	streams := decodeResponse(t, list)["streams"].([]any)
	if len(streams) != 1 || streams[0].(map[string]any)["id"].(string) != streamID {
		t.Fatalf("listagem deveria conter a sessão criada: %#v", streams)
	}
}

func TestDesktopStreamAdaptationBidirectional(t *testing.T) {
	server, _ := newTestServer(t)
	handler := server.Handler()
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopStreamAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	streamHandler := newFakeDesktopStreamHandler()
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopStreamAgentVersion, agentcore.OperationHandlers{DesktopStream: streamHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar stream status=%d body=%s", response.Code, response.Body.String())
	}
	streamID := decodeResponse(t, response)["stream"].(map[string]any)["id"].(string)
	select {
	case <-streamHandler.started:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu início de stream")
	}

	wsURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/devices/" + deviceID + "/desktop-streams/" + streamID + "/ws"
	header := http.Header{}
	header.Add("Cookie", cookie.Name+"="+cookie.Value)
	socket, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("websocket do navegador falhou: %v", err)
	}
	defer socket.Close()
	streamHandler.emitStarted()
	time.Sleep(200 * time.Millisecond)

	sendStats := func(fps float64) {
		t.Helper()
		if err := socket.WriteJSON(map[string]any{"type": "stats", "measured_fps": fps, "decode_ms": 0}); err != nil {
			t.Fatal(err)
		}
	}
	expectUpdate := func(wantFPS uint32, label string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case update := <-streamHandler.updated:
				if update.TargetFps == wantFPS {
					return
				}
				t.Fatalf("%s: atualização inesperada fps=%d quality=%d (queria fps=%d)", label, update.TargetFps, update.JpegQuality, wantFPS)
			case <-time.After(200 * time.Millisecond):
			}
		}
		t.Fatalf("%s: agente não recebeu atualização esperada fps=%d", label, wantFPS)
	}
	expectNoUpdate := func(label string) {
		t.Helper()
		select {
		case update := <-streamHandler.updated:
			t.Fatalf("%s: atualização não deveria ter sido emitida: %#v", label, update)
		case <-time.After(500 * time.Millisecond):
		}
	}

	// No pipeline jpeg-tiles o fps medido baixo NÃO é mais sinal de congestão:
	// a produção por diferença é dirigida pela atividade da tela e telas
	// paradas produzem pouco por desenho. Janelas com fps baixo sem descarte
	// no relé não podem degradar — a espiral de morte observada em campo.
	sendStats(0.4)
	expectNoUpdate("fps baixo sem congestão não degrada (janela 1)")
	sendStats(0.4)
	expectNoUpdate("fps baixo sem congestão não degrada (janela 2)")
	sendStats(0.4)
	expectNoUpdate("fps baixo sem congestão não degrada (janela 3)")

	// Congestão real: frames produzidos que não couberam na fila do
	// visualizador porque o downlink não escoou — o descarte no relé é o
	// sinal correto. Semeia os contadores diretamente: em loopback o
	// transporte agente→servidor suaviza a chegada e a fila nunca enche em
	// tempo determinístico (validado na escrita deste teste); o que se
	// exercita aqui é a decisão de adaptação sobre o sinal de descarte.
	seedRelayCounters := func(relayed, dropped uint64) {
		t.Helper()
		server.desktopStreams.mu.Lock()
		if current := server.desktopStreams.sessions[streamID]; current != nil {
			current.framesRelayed = relayed
			current.framesDropped = dropped
		}
		server.desktopStreams.mu.Unlock()
	}
	seedRelayCounters(8, 4)
	sendStats(1.0)
	expectUpdate(4, "congestão real degrada 5→4")

	// Recuperação: drena o socket e para a inundação — janelas limpas sem
	// descarte restauram em direção ao teto do operador.
	drainDone := make(chan struct{})
	go func() {
		defer close(drainDone)
		for {
			if _, _, err := socket.ReadMessage(); err != nil {
				return
			}
		}
	}()
	defer func() {
		_ = socket.Close()
		<-drainDone
	}()

	sendStats(1.0)
	expectNoUpdate("primeira janela limpa não restaura — histerese")
	sendStats(1.0)
	expectUpdate(5, "segunda janela limpa restaura 4→5 (teto)")
}

// Sessão sem visualizador conectado é por definição abandonada: uma nova
// criação no mesmo dispositivo vence o conflito, a órfã é encerrada e o agente
// recebe o stop — sem isso sessões cujo operador sumiu viravam zumbis eternos.
func TestDesktopStreamViewerlessSessionIsSuperseded(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopStreamAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	streamHandler := newFakeDesktopStreamHandler()
	cancel, agentDone := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopStreamAgentVersion, agentcore.OperationHandlers{DesktopStream: streamHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar stream status=%d body=%s", response.Code, response.Body.String())
	}
	first := decodeResponse(t, response)["stream"].(map[string]any)
	firstID := first["id"].(string)
	select {
	case <-streamHandler.started:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu início de stream")
	}

	// Segundo POST sem que nenhum visualizador tenha conectado na primeira:
	// deve ser aceito e deslocar a sessão órfã.
	second := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70}`), cookie, true)
	if second.Code != http.StatusAccepted {
		t.Fatalf("segundo stream deveria substituir a órfã, status=%d body=%s", second.Code, second.Body.String())
	}
	secondStream := decodeResponse(t, second)["stream"].(map[string]any)
	if secondStream["id"].(string) == firstID {
		t.Fatal("a nova sessão deve ter identidade própria")
	}

	// O agente deve receber o stop da sessão órfã.
	deadline := time.Now().Add(2 * time.Second)
	gotStop := false
	for time.Now().Before(deadline) && !gotStop {
		select {
		case stoppedID := <-streamHandler.stopped:
			if stoppedID == firstID {
				gotStop = true
			}
		case <-time.After(200 * time.Millisecond):
		}
	}
	if !gotStop {
		t.Fatal("agente não recebeu stop da sessão órfã deslocada")
	}

	// A sessão órfã deve constar encerrada.
	get := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-streams/"+firstID, nil, cookie, false)
	if get.Code == http.StatusOK {
		state := decodeResponse(t, get)["stream"].(map[string]any)["state"]
		if state != "ended" && state != "failed" {
			t.Fatalf("sessão órfã deveria estar encerrada, estado=%v", state)
		}
	}

	_ = agentDone
}

func dialDesktopStreamViewer(t *testing.T, httpServerURL, deviceID, streamID string, cookie *http.Cookie) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(httpServerURL, "http") + "/api/v1/devices/" + deviceID + "/desktop-streams/" + streamID + "/ws"
	header := http.Header{}
	header.Add("Cookie", cookie.Name+"="+cookie.Value)
	socket, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("websocket do visualizador falhou: %v", err)
	}
	return socket
}

// readViewerJSON lê mensagens de texto do canal do visualizador até chegar
// ao tipo esperado, saltando frames binários e outros controles.
func readViewerJSON(t *testing.T, socket *websocket.Conn, wantType string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		_ = socket.SetReadDeadline(time.Now().Add(4 * time.Second))
		messageType, payload, err := socket.ReadMessage()
		if err != nil {
			t.Fatalf("leitura do websocket falhou: %v", err)
		}
		if messageType != websocket.TextMessage {
			continue
		}
		var message map[string]any
		if err := json.Unmarshal(payload, &message); err != nil {
			continue
		}
		if message["type"] == wantType {
			return message
		}
	}
	t.Fatalf("mensagem %s não chegou ao visualizador", wantType)
	return nil
}

// readViewerRoster espera um roster com o número de observadores esperado —
// cada anexar/desanexar redistribui o roster, então pode ser preciso pular
// versões intermediárias.
func readViewerRoster(t *testing.T, socket *websocket.Conn, wantCount int) map[string]any {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		_ = socket.SetReadDeadline(time.Now().Add(4 * time.Second))
		messageType, payload, err := socket.ReadMessage()
		if err != nil {
			t.Fatalf("leitura do websocket falhou: %v", err)
		}
		if messageType != websocket.TextMessage {
			continue
		}
		var message map[string]any
		if err := json.Unmarshal(payload, &message); err != nil || message["type"] != "viewers" {
			continue
		}
		if viewers, ok := message["viewers"].([]any); ok && len(viewers) == wantCount {
			return message
		}
	}
	t.Fatalf("roster com %d observadores não chegou", wantCount)
	return nil
}

// grantRemoteAccess concede uma permissão de acesso remoto ao papel
// operator no dispositivo — o desenho esperado para o segundo técnico.
func grantRemoteAccess(t *testing.T, handler http.Handler, adminCookie *http.Cookie, deviceID, permission string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"role": "operator", "permission": permission})
	response := performJSONRequest(t, handler, http.MethodPut, "/api/v1/devices/"+deviceID+"/remote-access-grants", body, adminCookie, true)
	if response.Code != http.StatusCreated {
		t.Fatalf("concessão %s status=%d body=%s", permission, response.Code, response.Body.String())
	}
}

// Multi-visualizador: dois operadores observam a mesma sessão, o relé
// replica os frames para ambos e a saída de um não derruba a sessão —
// só a saída do último encerra a captura no agente.
func TestDesktopStreamMultiViewerFanoutAndLeave(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumDesktopMultiStreamAgentVersion)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "tecnico2", "operator")
	grantRemoteAccess(t, handler, adminCookie, deviceID, "desktop")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	streamHandler := newFakeDesktopStreamHandler()
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopMultiStreamAgentVersion, agentcore.OperationHandlers{DesktopStream: streamHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, adminCookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70,"monitor_selection":"all"}`), adminCookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar stream status=%d body=%s", response.Code, response.Body.String())
	}
	streamID := decodeResponse(t, response)["stream"].(map[string]any)["id"].(string)

	socketA := dialDesktopStreamViewer(t, httpServer.URL, deviceID, streamID, adminCookie)
	defer socketA.Close()
	socketB := dialDesktopStreamViewer(t, httpServer.URL, deviceID, streamID, operatorCookie)
	defer socketB.Close()

	// Os dois recebem o roster com ambos os observadores.
	rosterA := readViewerRoster(t, socketA, 2)
	rosterB := readViewerRoster(t, socketB, 2)
	if len(rosterA["viewers"].([]any)) != 2 || len(rosterB["viewers"].([]any)) != 2 {
		t.Fatalf("rosters inesperados: %#v / %#v", rosterA, rosterB)
	}
	selfA, selfB := false, false
	for _, entry := range rosterA["viewers"].([]any) {
		item := entry.(map[string]any)
		if item["self"] == true {
			selfA = true
		}
	}
	for _, entry := range rosterB["viewers"].([]any) {
		item := entry.(map[string]any)
		if item["self"] == true {
			selfB = true
		}
	}
	if !selfA || !selfB {
		t.Fatalf("rosters sem marcação self: %#v / %#v", rosterA, rosterB)
	}

	// Segundo POST com o MESMO alvo não cria captura nova: devolve a sessão
	// existente para o operador entrar como observador.
	dupe := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70,"monitor_selection":"all"}`), operatorCookie, true)
	if dupe.Code != http.StatusConflict {
		t.Fatalf("mesmo alvo deveria recusar com sessão existente, status=%d body=%s", dupe.Code, dupe.Body.String())
	}
	dupeBody := decodeResponse(t, dupe)
	if dupeBody["error"].(map[string]any)["code"] != "desktop_stream_exists" {
		t.Fatalf("código de dedupe inesperado: %#v", dupeBody)
	}
	if dupeBody["stream"].(map[string]any)["id"] != streamID {
		t.Fatalf("dedupe deveria apontar a sessão existente: %#v", dupeBody["stream"])
	}

	streamHandler.emitStarted()
	streamHandler.emitFrame(1, []byte{0xFF, 0xD8, 0xFF, 0xD9})
	for index, socket := range []*websocket.Conn{socketA, socketB} {
		_ = socket.SetReadDeadline(time.Now().Add(3 * time.Second))
		gotFrame := false
		for !gotFrame {
			messageType, payload, err := socket.ReadMessage()
			if err != nil {
				t.Fatalf("visualizador %d não recebeu frame: %v", index, err)
			}
			if messageType == websocket.BinaryMessage && len(payload) > 8 {
				gotFrame = true
			}
		}
	}

	// Saída do segundo visualizador: a sessão continua para o primeiro.
	_ = socketB.Close()
	time.Sleep(300 * time.Millisecond)
	get := performJSONRequest(t, handler, http.MethodGet, "/api/v1/devices/"+deviceID+"/desktop-streams/"+streamID, nil, adminCookie, false)
	stream := decodeResponse(t, get)["stream"].(map[string]any)
	if stream["state"] != "started" || stream["viewers_count"].(float64) != 1 {
		t.Fatalf("sessão deveria seguir com um visualizador: %#v", stream)
	}
	select {
	case stopped := <-streamHandler.stopped:
		t.Fatalf("sessão não deveria ter recebido stop com um visualizador restante: %s", stopped)
	case <-time.After(300 * time.Millisecond):
	}

	// Saída do último: a captura é encerrada no agente.
	_ = socketA.Close()
	select {
	case stopped := <-streamHandler.stopped:
		if stopped != streamID {
			t.Fatalf("stop entregue com stream id inesperado: %s", stopped)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu stop após a saída do último visualizador")
	}
}

// Multi-sessão: com agente 0.9.2 dois alvos distintos geram duas capturas
// simultâneas no mesmo dispositivo.
func TestDesktopStreamMultiSessionPerDevice(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, cookie, minimumDesktopMultiStreamAgentVersion)

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	streamHandler := newFakeDesktopStreamHandler()
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopMultiStreamAgentVersion, agentcore.OperationHandlers{DesktopStream: streamHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	first := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70,"monitor_selection":"primary"}`), cookie, true)
	if first.Code != http.StatusAccepted {
		t.Fatalf("primeiro stream status=%d body=%s", first.Code, first.Body.String())
	}
	firstID := decodeResponse(t, first)["stream"].(map[string]any)["id"].(string)
	select {
	case <-streamHandler.started:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu o primeiro start")
	}

	// A primeira sessão precisa de visualizador — sem ele seria órfã e a
	// nova criação a deslocaria em vez de coexistir.
	socket := dialDesktopStreamViewer(t, httpServer.URL, deviceID, firstID, cookie)
	defer socket.Close()

	// Alvo diferente: o agente multi-stream aceita a segunda captura.
	second := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70,"monitor_selection":"eDP-2"}`), cookie, true)
	if second.Code != http.StatusAccepted {
		t.Fatalf("segunda sessão com alvo distinto deveria ser aceita, status=%d body=%s", second.Code, second.Body.String())
	}
	secondID := decodeResponse(t, second)["stream"].(map[string]any)["id"].(string)
	if secondID == firstID {
		t.Fatal("a segunda sessão precisa de identidade própria")
	}
	select {
	case start := <-streamHandler.started:
		if start.StreamId != secondID {
			t.Fatalf("segundo start entregue com id inesperado: %s", start.StreamId)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu o segundo start")
	}
}

// Arbitragem exclusive: um controlador por vez. O segundo operador que
// habilita o controle gera um pedido de cessão; aceito pelo controlador,
// o posto migra e só o novo controlador injeta input.
func TestDesktopStreamExclusiveControlHandoff(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDevice(t, handler, adminCookie, minimumDesktopMultiStreamAgentVersion)
	operatorCookie := createVerifiedCopiedUserSession(t, handler, db, "tecnico2", "operator")
	grantRemoteAccess(t, handler, adminCookie, deviceID, "desktop")
	grantRemoteAccess(t, handler, adminCookie, deviceID, "desktop_control")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	streamHandler := newFakeDesktopStreamHandler()
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, minimumDesktopMultiStreamAgentVersion, agentcore.OperationHandlers{DesktopStream: streamHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, adminCookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":5,"quality":70,"monitor_selection":"all","control_mode":"exclusive"}`), adminCookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar stream status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)["stream"].(map[string]any)
	if created["control_mode"] != "exclusive" {
		t.Fatalf("snapshot sem o modo de controle: %#v", created)
	}
	streamID := created["id"].(string)

	socketA := dialDesktopStreamViewer(t, httpServer.URL, deviceID, streamID, adminCookie)
	defer socketA.Close()
	socketB := dialDesktopStreamViewer(t, httpServer.URL, deviceID, streamID, operatorCookie)
	defer socketB.Close()

	sendInput := func(socket *websocket.Conn) {
		t.Helper()
		if err := socket.WriteJSON(map[string]any{"type": "input", "input": map[string]any{"kind": "mouse_move", "x": 0.5, "y": 0.5}}); err != nil {
			t.Fatal(err)
		}
	}
	expectInput := func(want bool, label string) {
		t.Helper()
		select {
		case <-streamHandler.input:
			if !want {
				t.Fatalf("%s: input não deveria ter sido entregue ao agente", label)
			}
		case <-time.After(500 * time.Millisecond):
			if want {
				t.Fatalf("%s: input não chegou ao agente", label)
			}
		}
	}

	// O criador (controlador designado) habilita o controle — confirmado.
	if err := socketA.WriteJSON(map[string]any{"type": "set_control", "enabled": true}); err != nil {
		t.Fatal(err)
	}
	control := readViewerJSON(t, socketA, "control")
	if control["enabled"] != true {
		t.Fatalf("controlador não confirmou controle: %#v", control)
	}
	sendInput(socketA)
	expectInput(true, "controlador injeta")

	// O segundo operador pede controle: recebe pending; o controlador
	// recebe o pedido de cessão. Input do requerente segue bloqueado.
	if err := socketB.WriteJSON(map[string]any{"type": "set_control", "enabled": true}); err != nil {
		t.Fatal(err)
	}
	pending := readViewerJSON(t, socketB, "control_pending")
	if pending["controller_name"] == nil || pending["controller_name"] == "" {
		t.Fatalf("pending sem nome do controlador: %#v", pending)
	}
	request := readViewerJSON(t, socketA, "control_request")
	if request["requester_name"] != "tecnico2" {
		t.Fatalf("pedido de cessão sem nome do requerente: %#v", request)
	}
	sendInput(socketB)
	expectInput(false, "requerente pendente não injeta")

	// O controlador aceita a cessão: requerente assume, ex-controlador volta
	// a observar.
	if err := socketA.WriteJSON(map[string]any{"type": "control_handoff", "accept": true}); err != nil {
		t.Fatal(err)
	}
	granted := readViewerJSON(t, socketB, "control")
	if granted["enabled"] != true {
		t.Fatalf("cessão aceita não habilitou o requerente: %#v", granted)
	}
	released := readViewerJSON(t, socketA, "control")
	if released["enabled"] != false {
		t.Fatalf("ex-controlador deveria perder o controle: %#v", released)
	}
	sendInput(socketB)
	expectInput(true, "novo controlador injeta")
	sendInput(socketA)
	expectInput(false, "ex-controlador não injeta")
}
