package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"github.com/superard/anducore-dmc/agents/shared/agentcore"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func (h *fakeDesktopStreamHandler) emitVideoFrame(seq uint64, keyframe bool, payload []byte) {
	h.mu.Lock()
	reporter, streamID := h.reporter, h.streamID
	h.mu.Unlock()
	reporter.EmitVideoFrame(&agentv1.DesktopVideoFrame{
		StreamId: streamID, Sequence: seq, Width: 320, Height: 200, Keyframe: keyframe,
		Annexb:      payload,
		TimestampMs: time.Now().UnixMilli(),
	})
}

// Quadro H.264 Annex-B de teste: SPS+PPS+IDR mínimos no keyframe, slice
// não-IDR nos demais. O conteúdo não precisa ser decodificável para o teste de
// transporte — apenas NALs bem delimitados.
func testH264Keyframe() []byte {
	nal := [][]byte{
		{0x67, 0x42, 0x00, 0x1f, 0x95, 0xa8, 0x28, 0x0f, 0x00, 0x44, 0xfc, 0xb8, 0x08, 0x80}, // SPS
		{0x68, 0xce, 0x3c, 0x80},                                                             // PPS
		{0x65, 0x88, 0x84, 0x00, 0x33, 0xff, 0x11, 0x22},                                     // IDR
	}
	var out []byte
	for _, n := range nal {
		out = append(out, 0, 0, 0, 1)
		out = append(out, n...)
	}
	return out
}

func testH264Delta() []byte {
	return append([]byte{0, 0, 0, 1}, []byte{0x41, 0x9a, 0x22, 0x11}...) // non-IDR slice
}

func TestDesktopStreamH264RTCSignalingAndRelay(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, privateKey, publicKey := enrollRemoteOperationsDeviceForOS(t, handler, cookie, "0.5.0", "windows", "Windows 11")

	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	streamHandler := newFakeDesktopStreamHandler()
	cancel, _ := connectRemoteOperationsAgent(t, httpServer.URL, deviceID, privateKey, publicKey, "0.5.0", agentcore.OperationHandlers{DesktopStream: streamHandler})
	defer cancel()
	waitForDeviceOnline(t, handler, cookie, deviceID)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":15,"codec":"h264","bitrate_kbps":1500}`), cookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("criar stream h264 status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeResponse(t, response)["stream"].(map[string]any)
	streamID := created["id"].(string)
	if created["codec"] != "h264" {
		t.Fatalf("snapshot deveria carregar codec h264: %#v", created)
	}

	var start *agentv1.DesktopStreamStart
	select {
	case start = <-streamHandler.started:
	case <-time.After(2 * time.Second):
		t.Fatal("agente não recebeu início de stream")
	}
	if start.Codec != "h264" || start.BitrateKbps != 1500 || start.TargetFps != 15 {
		t.Fatalf("parâmetros h264 entregues ao agente inesperados: codec=%q bitrate=%d fps=%d", start.Codec, start.BitrateKbps, start.TargetFps)
	}
	streamHandler.emitStarted()

	// Cliente WebRTC real (pion) exercita a perna servidor↔navegador como o
	// browser faria: oferta, resposta, ICE trickle e handshake DTLS.
	clientPC, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("criar peer connection cliente: %v", err)
	}
	defer clientPC.Close()
	if _, err := clientPC.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}); err != nil {
		t.Fatalf("adicionar transceiver: %v", err)
	}

	wsURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/devices/" + deviceID + "/desktop-streams/" + streamID + "/rtc"
	header := http.Header{}
	header.Add("Cookie", cookie.Name+"="+cookie.Value)
	ws, wsResponse, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		status := 0
		if wsResponse != nil {
			status = wsResponse.StatusCode
		}
		t.Fatalf("conectar sinalização rtc status=%d err=%v", status, err)
	}
	defer ws.Close()

	signalingErrors := make(chan string, 4)
	type signalMessage struct {
		Type      string           `json:"type"`
		SDP       string           `json:"sdp"`
		Candidate *json.RawMessage `json:"candidate,omitempty"`
		Error     string           `json:"error"`
	}
	answerReceived := make(chan string, 1)
	go func() {
		for {
			var message signalMessage
			if err := ws.ReadJSON(&message); err != nil {
				return
			}
			switch message.Type {
			case "answer":
				answerReceived <- message.SDP
			case "ice":
				if message.Candidate != nil {
					var init webrtc.ICECandidateInit
					if err := json.Unmarshal(*message.Candidate, &init); err == nil {
						_ = clientPC.AddICECandidate(init)
					}
				}
			case "error":
				signalingErrors <- message.Error
			}
		}
	}()

	clientPC.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate == nil {
			return
		}
		payload, err := json.Marshal(candidate.ToJSON())
		if err != nil {
			return
		}
		raw := json.RawMessage(payload)
		_ = ws.WriteJSON(signalMessage{Type: "ice", Candidate: &raw})
	})

	offer, err := clientPC.CreateOffer(nil)
	if err != nil {
		t.Fatalf("criar oferta: %v", err)
	}
	if err := clientPC.SetLocalDescription(offer); err != nil {
		t.Fatalf("aplicar oferta local: %v", err)
	}
	if err := ws.WriteJSON(map[string]string{"type": "offer", "sdp": clientPC.LocalDescription().SDP}); err != nil {
		t.Fatalf("enviar oferta: %v", err)
	}

	var answerSDP string
	select {
	case answerSDP = <-answerReceived:
	case errText := <-signalingErrors:
		t.Fatalf("sinalização falhou: %s", errText)
	case <-time.After(5 * time.Second):
		t.Fatal("servidor não respondeu à oferta SDP")
	}
	if err := clientPC.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answerSDP}); err != nil {
		t.Fatalf("aplicar resposta no cliente: %v", err)
	}

	connected := make(chan struct{}, 1)
	clientPC.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateConnected {
			select {
			case connected <- struct{}{}:
			default:
			}
		}
	})
	select {
	case <-connected:
	case <-time.After(8 * time.Second):
		t.Fatal("handshake ICE/DTLS não completou")
	}

	// Recepção de mídia: o cliente pion recebe a track e lê os pacotes RTP.
	rtpReceived := make(chan struct{}, 1)
	clientPC.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		go func() {
			buffer := make([]byte, 1500)
			for {
				if _, _, err := track.Read(buffer); err != nil {
					return
				}
				select {
				case rtpReceived <- struct{}{}:
				default:
				}
			}
		}()
	})

	// Frame não-IDR antes do keyframe não deve ser repassado — bitstream
	// H.264 não permite entrada no meio do GOP.
	streamHandler.emitVideoFrame(1, false, testH264Delta())
	select {
	case <-rtpReceived:
		t.Fatal("frame não-IDR inicial não deveria ser repassado ao visualizador")
	case <-time.After(600 * time.Millisecond):
	}

	// O peer connection do servidor só começa a escrever após o keyframe.
	deadline := time.After(4 * time.Second)
	seq := uint64(2)
	for {
		select {
		case <-rtpReceived:
			return // sucesso: RTP fluiu servidor→cliente
		case <-deadline:
			t.Fatal("nenhum pacote RTP recebido após keyframe")
		default:
			streamHandler.emitVideoFrame(seq, true, testH264Keyframe())
			seq++
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func TestDesktopStreamH264RejectsLinuxAgent(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDeviceForOS(t, handler, cookie, "0.5.0", "linux", "Ubuntu 24.04")
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":15,"codec":"h264"}`), cookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("h264 em linux deveria ser recusado nesta etapa, status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDesktopStreamH264RejectsOldAgentVersion(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDeviceForOS(t, handler, cookie, "0.4.1", "windows", "Windows 11")
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":15,"codec":"h264"}`), cookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("h264 em agente antigo deveria ser recusado, status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDesktopStreamRejectsInvalidCodec(t *testing.T) {
	handler, _ := newTestHandler(t)
	cookie := createVerifiedAdminSession(t, handler)
	deviceID, _, _ := enrollRemoteOperationsDeviceForOS(t, handler, cookie, "0.5.0", "windows", "Windows 11")
	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/devices/"+deviceID+"/desktop-streams", []byte(`{"fps":15,"codec":"vp9"}`), cookie, true)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("codec inválido deveria retornar 400, status=%d body=%s", response.Code, response.Body.String())
	}
}
