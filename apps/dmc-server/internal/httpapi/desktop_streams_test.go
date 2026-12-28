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
