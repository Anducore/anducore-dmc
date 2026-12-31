package httpapi

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/anducore/anducore-dmc/packages/updatemeta"

	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
)

// Controles avançados de sessão remota (roadmap R2): bloqueio temporário de
// input local, cortina opaca de privacidade e áudio do sistema remoto opt-in.
// Os três viajam como campos optional do DesktopStreamUpdate — agentes
// anteriores à 0.9.1 desconhecem o recurso e são recusados explicitamente.

// minimumDesktopSessionControlsAgentVersion é a versão mínima do agente que
// implementa input_blocked, privacy_curtain e audio_enabled.
const minimumDesktopSessionControlsAgentVersion = "0.9.1"

const (
	desktopInputBlockMinTimeoutSeconds = 15
	desktopInputBlockMaxTimeoutSeconds = 600
	desktopInputBlockDefaultSeconds    = 300
	// Folga sobre o teto pedido: o failsafe do servidor só age se o agente
	// não liberar sozinho dentro do timeout efetivo.
	desktopInputBlockFailsafeGrace = 20 * time.Second
)

// desktopSessionControlCapable verifica versão mínima e aplicação de
// plataforma para os controles de sessão (bloqueio de input e cortina):
// Windows em qualquer codec; Linux somente no mecanismo X11 nativo — sessões
// Wayland não produzem helper e o portal não oferece os recursos locais.
// O áudio usa checagem própria (independe do mecanismo de captura).
func desktopSessionControlCapable(session *desktopStreamSession, device storegen.Device) string {
	comparison, err := updatemeta.CompareVersions(device.AgentVersion.String, minimumDesktopSessionControlsAgentVersion)
	if !device.AgentVersion.Valid || err != nil || comparison < 0 {
		return "este recurso exige agente na versão " + minimumDesktopSessionControlsAgentVersion + " ou superior"
	}
	if strings.EqualFold(device.OsType.String, "linux") && session.mechanism != "linux_x11_stream_helper" {
		return "este recurso local exige sessão gráfica X11 no dispositivo"
	}
	return ""
}

// setDesktopStreamInputBlock aplica o bloqueio temporário de input físico
// local. Retorna o instante efetivo de liberação (ms unix) ou mensagem de
// erro para o operador. O failsafe de timeout vive no helper (BlockInput ou
// grab expiram com o processo e com o deadline interno) e é reforçado pelo
// watchdog do servidor.
func (s *Server) setDesktopStreamInputBlock(ctx context.Context, user storegen.User, session *desktopStreamSession, device storegen.Device, enabled bool, timeoutSeconds int) (int64, string) {
	if status, code, message := s.validateDeviceRemoteAccess(ctx, user, device, remoteAccessPermissionDesktopControl); code != "" {
		_ = status
		return 0, message
	}
	if enabled {
		if problem := desktopSessionControlCapable(session, device); problem != "" {
			return 0, problem
		}
	}
	if timeoutSeconds < desktopInputBlockMinTimeoutSeconds {
		timeoutSeconds = desktopInputBlockDefaultSeconds
	}
	if timeoutSeconds > desktopInputBlockMaxTimeoutSeconds {
		timeoutSeconds = desktopInputBlockMaxTimeoutSeconds
	}
	untilMs := int64(0)
	s.desktopStreams.mu.Lock()
	session.inputBlocked = enabled
	if enabled {
		session.inputBlockUntil = time.Now().Add(time.Duration(timeoutSeconds) * time.Second)
		untilMs = session.inputBlockUntil.UnixMilli()
	} else {
		session.inputBlockUntil = time.Time{}
	}
	s.desktopStreams.mu.Unlock()

	action := "device.desktop_stream_input_unblocked"
	if enabled {
		action = "device.desktop_stream_input_blocked"
	}
	s.audit(context.Background(), sql.NullString{String: user.ID, Valid: true}, action, "device", device.ID, map[string]any{
		"stream_id": session.id, "timeout_seconds": timeoutSeconds,
	}, "")
	blocked := enabled
	_ = s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
		DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{
			StreamId: session.id, InputBlocked: &blocked, InputBlockTimeoutSeconds: uint32(timeoutSeconds),
		},
	}})
	return untilMs, ""
}

// setDesktopStreamPrivacyCurtain ergue ou baixa a cortina opaca de tela
// inteira na sessão visualizada — proteção contra observação casual durante
// manipulação sensível, não contra administrador local (escopo §14).
func (s *Server) setDesktopStreamPrivacyCurtain(ctx context.Context, user storegen.User, session *desktopStreamSession, device storegen.Device, enabled bool) string {
	if status, code, message := s.validateDeviceRemoteAccess(ctx, user, device, remoteAccessPermissionDesktopControl); code != "" {
		_ = status
		return message
	}
	if enabled {
		if problem := desktopSessionControlCapable(session, device); problem != "" {
			return problem
		}
	}
	s.desktopStreams.mu.Lock()
	session.privacyCurtain = enabled
	s.desktopStreams.mu.Unlock()
	action := "device.desktop_stream_privacy_curtain_off"
	if enabled {
		action = "device.desktop_stream_privacy_curtain_on"
	}
	s.audit(context.Background(), sql.NullString{String: user.ID, Valid: true}, action, "device", device.ID, map[string]any{
		"stream_id": session.id,
	}, "")
	curtain := enabled
	_ = s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
		DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: session.id, PrivacyCurtain: &curtain},
	}})
	return ""
}

// setDesktopStreamAudio liga ou desliga a captura opt-in do som reproduzido
// pelo dispositivo (saída do sistema — nunca microfone). A permissão é a de
// visualização: o áudio é parte do conteúdo da área de trabalho; a opção é
// sempre explícita e auditada.
func (s *Server) setDesktopStreamAudio(ctx context.Context, user storegen.User, session *desktopStreamSession, device storegen.Device, enabled bool) string {
	if status, code, message := s.validateDeviceRemoteAccess(ctx, user, device, remoteAccessPermissionDesktop); code != "" {
		_ = status
		return message
	}
	if enabled {
		comparison, err := updatemeta.CompareVersions(device.AgentVersion.String, minimumDesktopSessionControlsAgentVersion)
		if !device.AgentVersion.Valid || err != nil || comparison < 0 {
			return "áudio remoto exige agente na versão " + minimumDesktopSessionControlsAgentVersion + " ou superior"
		}
	}
	s.desktopStreams.mu.Lock()
	session.audioEnabled = enabled
	s.desktopStreams.mu.Unlock()
	action := "device.desktop_stream_audio_disabled"
	if enabled {
		action = "device.desktop_stream_audio_enabled"
	}
	s.audit(context.Background(), sql.NullString{String: user.ID, Valid: true}, action, "device", device.ID, map[string]any{
		"stream_id": session.id,
	}, "")
	audio := enabled
	_ = s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_DesktopStreamUpdate{
		DesktopStreamUpdate: &agentv1.DesktopStreamUpdate{StreamId: session.id, AudioEnabled: &audio},
	}})
	return ""
}

// relayDesktopAudioChunk encaminha um bloco PCM do agente aos visualizadores
// conectados. O envelope binário segue o desenho dos frames de tiles:
// [u32 jsonlen][json{type:"audio",seq,sample_rate,channels}][pcm]. No canal
// RTC a mesma mensagem binária viaja no WebSocket de sinalização — a
// distinção de conteúdo é pelo tipo binário, não pelo texto.
func (s *Server) relayDesktopAudioChunk(deviceID string, chunk *agentv1.DesktopAudioChunk) {
	if chunk == nil || len(chunk.GetPcmS16Le()) == 0 || chunk.GetSampleRate() == 0 {
		return
	}
	manager := s.desktopStreams
	manager.mu.Lock()
	session := manager.sessions[chunk.StreamId]
	if session == nil || session.deviceID != deviceID || (session.state != "starting" && session.state != "started") || !session.audioEnabled {
		manager.mu.Unlock()
		return
	}
	viewers := make([]*desktopStreamViewer, 0, len(session.viewers))
	for _, viewer := range session.viewers {
		viewers = append(viewers, viewer)
	}
	rtcViewers := make([]*rtcViewer, 0, len(session.h264Viewers))
	for _, viewer := range session.h264Viewers {
		rtcViewers = append(rtcViewers, viewer)
	}
	manager.mu.Unlock()

	metaJSON, err := json.Marshal(map[string]any{
		"type": "audio", "seq": chunk.GetSequence(),
		"sample_rate": chunk.GetSampleRate(), "channels": chunk.GetChannels(),
	})
	if err != nil {
		return
	}
	payload := make([]byte, 4+len(metaJSON)+len(chunk.GetPcmS16Le()))
	binary.BigEndian.PutUint32(payload[:4], uint32(len(metaJSON)))
	copy(payload[4:], metaJSON)
	copy(payload[4+len(metaJSON):], chunk.GetPcmS16Le())

	for _, viewer := range viewers {
		select {
		case viewer.outbound <- desktopStreamOutboundMessage{data: payload}:
		default:
			// Áudio descarta o mais antigo da fila como o vídeo — atraso
			// acumulado é pior que buraco curto.
			select {
			case <-viewer.outbound:
			default:
			}
			select {
			case viewer.outbound <- desktopStreamOutboundMessage{data: payload}:
			default:
			}
		}
	}
	for _, viewer := range rtcViewers {
		select {
		case <-viewer.connected:
		default:
			continue
		}
		viewer.writeMu.Lock()
		_ = viewer.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = viewer.conn.WriteMessage(websocket.BinaryMessage, payload)
		viewer.writeMu.Unlock()
	}
}
