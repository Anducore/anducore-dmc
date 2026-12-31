package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"google.golang.org/protobuf/proto"
)

var agentUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(*http.Request) bool { return true },
}

type agentSession struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

type agentHub struct {
	mu       sync.RWMutex
	sessions map[string]*agentSession
}

func newAgentHub() *agentHub {
	return &agentHub{sessions: map[string]*agentSession{}}
}

func (h *agentHub) register(deviceID string, conn *websocket.Conn) *agentSession {
	session := &agentSession{conn: conn}
	h.mu.Lock()
	previous := h.sessions[deviceID]
	h.sessions[deviceID] = session
	h.mu.Unlock()
	if previous != nil {
		_ = previous.conn.Close()
	}
	return session
}

func (h *agentHub) unregister(deviceID string, session *agentSession) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sessions[deviceID] == session {
		delete(h.sessions, deviceID)
	}
}

func (h *agentHub) close(deviceID string) {
	h.mu.RLock()
	session := h.sessions[deviceID]
	h.mu.RUnlock()
	if session != nil {
		_ = session.conn.Close()
	}
}

func (h *agentHub) closeAll() {
	h.mu.Lock()
	sessions := make([]*agentSession, 0, len(h.sessions))
	for deviceID, session := range h.sessions {
		sessions = append(sessions, session)
		delete(h.sessions, deviceID)
	}
	h.mu.Unlock()
	for _, session := range sessions {
		_ = session.conn.Close()
	}
}

func (h *agentHub) connected(deviceID string) bool {
	h.mu.RLock()
	_, connected := h.sessions[deviceID]
	h.mu.RUnlock()
	return connected
}

func (h *agentHub) send(deviceID string, envelope *agentv1.ServerEnvelope) error {
	h.mu.RLock()
	session := h.sessions[deviceID]
	h.mu.RUnlock()
	if session == nil {
		return errors.New("agente não está conectado")
	}
	return session.write(envelope)
}

func (s *agentSession) write(envelope *agentv1.ServerEnvelope) error {
	data, err := proto.Marshal(envelope)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	err = s.conn.WriteMessage(websocket.BinaryMessage, data)
	for index := range data {
		data[index] = 0
	}
	return err
}

func agentAuthPayload(deviceID string, nonce []byte) []byte {
	payload := []byte("dmc-agent-auth-v1\n" + deviceID + "\n")
	return append(payload, nonce...)
}

func writeAgentEnvelope(conn *websocket.Conn, envelope *agentv1.ServerEnvelope) error {
	data, err := proto.Marshal(envelope)
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, data)
}

func writeAuthFailure(conn *websocket.Conn, code, message string) {
	_ = writeAgentEnvelope(conn, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_AuthResult{
		AuthResult: &agentv1.AuthResult{Accepted: false, Code: code, Message: message},
	}})
}

func readClientEnvelope(conn *websocket.Conn) (*agentv1.ClientEnvelope, error) {
	messageType, data, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	if messageType != websocket.BinaryMessage {
		return nil, errors.New("mensagem websocket deve ser protobuf binário")
	}
	var envelope agentv1.ClientEnvelope
	if err := proto.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	return &envelope, nil
}

func (s *Server) ReconcileDevicePresence(ctx context.Context) {
	now := time.Now().UnixMilli()
	updated, err := s.queries.MarkOnlineDevicesOffline(ctx, now)
	if err != nil {
		s.logger.Error("reconciliar presença de dispositivos na inicialização", "error", err)
		return
	}
	if updated > 0 {
		s.logger.Info("dispositivos online reconciliados como offline na inicialização", "count", updated)
	}
}

func (s *Server) CloseAgentSessions(timeout time.Duration) bool {
	s.agents.closeAll()
	done := make(chan struct{})
	go func() {
		s.agentSessionsWg.Wait()
		close(done)
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		s.logger.Warn("encerramento de sessões de agentes excedeu o tempo limite", "timeout", timeout)
		return false
	}
}

func (s *Server) handleAgentConnect(w http.ResponseWriter, r *http.Request) {
	s.agentSessionsWg.Add(1)
	defer s.agentSessionsWg.Done()

	conn, err := agentUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	conn.SetReadLimit(4 * 1024 * 1024)
	helloEnvelope, err := readClientEnvelope(conn)
	if err != nil {
		writeAuthFailure(conn, "invalid_hello", "falha ao ler identificação inicial do agente")
		return
	}
	hello := helloEnvelope.GetHello()
	if hello == nil || hello.DeviceId == "" {
		writeAuthFailure(conn, "invalid_hello", "identificação inicial do agente inválida")
		return
	}

	device, err := s.queries.GetDeviceByID(r.Context(), hello.DeviceId)
	if errors.Is(err, sql.ErrNoRows) {
		writeAuthFailure(conn, "device_not_found", "dispositivo não encontrado")
		return
	}
	if err != nil {
		s.logger.Error("consultar dispositivo no websocket", "error", err)
		writeAuthFailure(conn, "internal_error", "erro interno")
		return
	}
	if device.Status == "disabled" || !device.PublicKey.Valid {
		writeAuthFailure(conn, "device_disabled", "dispositivo desativado ou sem credencial")
		return
	}

	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		writeAuthFailure(conn, "internal_error", "erro interno")
		return
	}
	if err := writeAgentEnvelope(conn, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_AuthChallenge{
		AuthChallenge: &agentv1.AuthChallenge{Nonce: nonce, TimestampMs: time.Now().UnixMilli()},
	}}); err != nil {
		return
	}

	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	authEnvelope, err := readClientEnvelope(conn)
	if err != nil {
		writeAuthFailure(conn, "invalid_auth", "falha ao ler resposta de autenticação")
		return
	}
	authResponse := authEnvelope.GetAuthResponse()
	if authResponse == nil {
		writeAuthFailure(conn, "invalid_auth", "resposta de autenticação ausente")
		return
	}
	publicKeyBytes, err := base64.RawURLEncoding.DecodeString(device.PublicKey.String)
	if err != nil || len(publicKeyBytes) != ed25519.PublicKeySize || !ed25519.Verify(ed25519.PublicKey(publicKeyBytes), agentAuthPayload(device.ID, nonce), authResponse.Signature) {
		writeAuthFailure(conn, "invalid_signature", "assinatura do agente inválida")
		return
	}

	if err := s.queries.UpdateDeviceAgentInfo(r.Context(), storegen.UpdateDeviceAgentInfoParams{
		ID: device.ID, Hostname: nullString(hello.Hostname), OsType: nullString(strings.ToLower(hello.OsType)),
		OsVersion: nullString(hello.OsVersion), OsArch: nullString(normalizeAgentArch(hello.OsType, hello.OsArch)), AgentVersion: nullString(hello.AgentVersion), UpdatedAt: time.Now().UnixMilli(),
	}); err != nil {
		s.logger.Warn("atualizar inventário inicial do agente", "device_id", device.ID, "error", err)
	}

	if err := writeAgentEnvelope(conn, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_AuthResult{
		AuthResult: &agentv1.AuthResult{Accepted: true, Code: "ok", Message: "agente autenticado", DeviceStatus: device.Status},
	}}); err != nil {
		return
	}

	session := s.agents.register(device.ID, conn)
	defer s.agents.unregister(device.ID, session)
	defer s.closeTerminalsForDevice(device.ID, "agent_disconnected")
	defer s.failCommandExecutionsForDevice(device.ID, "agente desconectado durante a execução")
	defer s.failFileOperationsForDevice(device.ID, "agente desconectado durante a operação de arquivos")
	defer s.failDiskScansForDevice(device.ID, "agente desconectado durante a análise de uso de disco")
	defer s.failSpeedTestsForDevice(device.ID, "agente desconectado durante o teste de velocidade")
	defer s.failStartupProgramOperationsForDevice(device.ID, "agente desconectado durante a operação de inicialização")
	defer s.failLogQueriesForDevice(device.ID, "agente desconectado durante a consulta de logs")
	defer s.failDeviceLocksForDevice(device.ID, "agente desconectado durante a operação de bloqueio/desbloqueio")
	defer s.failDesktopCapturesForDevice(device.ID, "agente desconectado durante a captura de desktop")
	defer s.failDesktopCaptureToolInstallsForDevice(device.ID, "agente desconectado durante a instalação da ferramenta de captura")
	defer s.failDesktopStreamsForDevice(device.ID, "agente desconectado durante a visualização remota")
	defer s.remoteUninstallOps.failForDevice(device.ID, "agente desconectado durante a desinstalação remota")
	s.sendAutomaticAgentUpdateIfNeeded(r.Context(), device, hello)
	s.pushUninstallProtection(r.Context(), device.ID)

	s.logger.Info("agente conectado", "device_id", device.ID, "status", device.Status)
	connectedAsOnline := false
	defer func() {
		if connectedAsOnline {
			now := time.Now().UnixMilli()
			_, _ = s.queries.MarkDeviceOffline(context.Background(), storegen.MarkDeviceOfflineParams{ID: device.ID, UpdatedAt: now})
		}
		s.logger.Info("agente desconectado", "device_id", device.ID)
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(75 * time.Second))
		envelope, err := readClientEnvelope(conn)
		if err != nil {
			return
		}
		if inventoryReport := envelope.GetInventoryReport(); inventoryReport != nil {
			s.storeAgentInventory(context.Background(), device.ID, inventoryReport)
			continue
		}
		if metricsReport := envelope.GetMetricsReport(); metricsReport != nil {
			s.storeAgentMetrics(context.Background(), device.ID, metricsReport)
			continue
		}
		if userSessionsReport := envelope.GetUserSessionsReport(); userSessionsReport != nil {
			s.storeAgentUserSessions(context.Background(), device.ID, userSessionsReport)
			continue
		}
		if terminalOutput := envelope.GetTerminalOutput(); terminalOutput != nil {
			s.forwardTerminalOutput(terminalOutput)
			continue
		}
		if terminalState := envelope.GetTerminalState(); terminalState != nil {
			s.forwardTerminalState(terminalState)
			continue
		}
		if commandResult := envelope.GetExecuteCommandResult(); commandResult != nil {
			s.completeCommandExecution(commandResult)
			continue
		}
		if fileListResult := envelope.GetFileListResult(); fileListResult != nil {
			s.remoteOps.completeFileListResult(device.ID, fileListResult)
			continue
		}
		if fileOperationProgress := envelope.GetFileOperationProgress(); fileOperationProgress != nil {
			s.recordFileOperationProgress(device.ID, fileOperationProgress)
			continue
		}
		if fileScanProgress := envelope.GetFileScanProgress(); fileScanProgress != nil {
			s.recordDiskScanProgress(device.ID, fileScanProgress)
			continue
		}
		if fileScanResult := envelope.GetFileScanResult(); fileScanResult != nil {
			s.completeDiskScanResult(device.ID, fileScanResult)
			continue
		}
		if speedTestReady := envelope.GetSpeedTestReady(); speedTestReady != nil {
			s.handleSpeedTestReady(device.ID, speedTestReady)
			continue
		}
		if speedTestUploadChunk := envelope.GetSpeedTestUploadChunk(); speedTestUploadChunk != nil {
			s.recordSpeedTestUploadChunk(device.ID, speedTestUploadChunk)
			continue
		}
		if speedTestResult := envelope.GetSpeedTestResult(); speedTestResult != nil {
			s.completeSpeedTestResult(device.ID, speedTestResult)
			continue
		}
		if startupProgramResult := envelope.GetStartupProgramOperationResult(); startupProgramResult != nil {
			s.completeStartupProgramOperation(device.ID, startupProgramResult)
			continue
		}
		if logQueryResult := envelope.GetLogQueryResult(); logQueryResult != nil {
			s.completeLogQuery(device.ID, logQueryResult)
			continue
		}
		if deviceLockResult := envelope.GetDeviceLockResult(); deviceLockResult != nil {
			s.completeDeviceLock(device.ID, deviceLockResult)
			continue
		}
		if remoteUninstallResult := envelope.GetRemoteUninstallResult(); remoteUninstallResult != nil {
			s.completeRemoteUninstall(remoteUninstallResult)
			continue
		}
		if desktopCaptureResult := envelope.GetDesktopCaptureResult(); desktopCaptureResult != nil {
			s.completeDesktopCapture(device.ID, desktopCaptureResult)
			continue
		}
		if capabilitiesReport := envelope.GetDesktopCaptureCapabilitiesReport(); capabilitiesReport != nil {
			s.desktopCapabilitiesProbes.deliver(capabilitiesReport)
			continue
		}
		if toolInstallResult := envelope.GetDesktopCaptureToolInstallResult(); toolInstallResult != nil {
			s.completeDesktopCaptureToolInstall(device.ID, toolInstallResult)
			continue
		}
		if streamFrame := envelope.GetDesktopStreamFrame(); streamFrame != nil {
			s.relayDesktopStreamFrame(device.ID, streamFrame)
			continue
		}
		if streamState := envelope.GetDesktopStreamState(); streamState != nil {
			s.completeDesktopStreamState(device.ID, streamState)
			continue
		}
		if videoFrame := envelope.GetDesktopVideoFrame(); videoFrame != nil {
			s.relayDesktopVideoFrame(device.ID, videoFrame)
			continue
		}
		if audioChunk := envelope.GetDesktopAudioChunk(); audioChunk != nil {
			s.relayDesktopAudioChunk(device.ID, audioChunk)
			continue
		}
		if cursorUpdate := envelope.GetDesktopCursorUpdate(); cursorUpdate != nil {
			s.relayDesktopCursorUpdate(device.ID, cursorUpdate)
			continue
		}
		if fileOperationResult := envelope.GetFileOperationResult(); fileOperationResult != nil {
			s.remoteOps.completeFileOperationResult(device.ID, fileOperationResult)
			continue
		}
		if fileReadChunk := envelope.GetFileReadChunk(); fileReadChunk != nil {
			s.remoteOps.routeFileReadChunk(device.ID, fileReadChunk)
			continue
		}
		if fileWriteAck := envelope.GetFileWriteAck(); fileWriteAck != nil {
			s.remoteOps.routeFileWriteAck(device.ID, fileWriteAck)
			continue
		}
		if updateStatus := envelope.GetUpdateAgentStatus(); updateStatus != nil {
			s.audit(context.Background(), sql.NullString{}, "device.agent_update_status", "device", device.ID, map[string]any{
				"state": updateStatus.State, "message": updateStatus.Message, "version": updateStatus.Version,
			}, "")
			continue
		}
		heartbeat := envelope.GetHeartbeat()
		if heartbeat == nil {
			continue
		}
		now := time.Now().UnixMilli()
		currentDevice, err := s.queries.GetDeviceByID(context.Background(), device.ID)
		if err != nil {
			return
		}
		device = currentDevice
		if device.Status == "pending" {
			_ = s.queries.UpdateDeviceHeartbeat(context.Background(), storegen.UpdateDeviceHeartbeatParams{
				ID: device.ID, LastSeenAt: nullInt64(now, true), UpdatedAt: now,
			})
			continue
		}
		updated, err := s.queries.MarkDeviceOnline(context.Background(), storegen.MarkDeviceOnlineParams{
			ID: device.ID, LastSeenAt: nullInt64(now, true), UpdatedAt: now,
		})
		if err == nil && updated == 1 {
			connectedAsOnline = true
			s.cleanupTerminalFileTransfersForDevice(device.ID)
			s.triggerFileTransferQueue()
			s.triggerFileCopyJobs()
		}
	}
}
