package httpapi

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/anducore/anducore-dmc/apps/dmc-server/internal/auth"
	storegen "github.com/anducore/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type browserFileTransfer struct {
	id        string
	deviceID  string
	direction string
	readCh    chan *agentv1.FileReadChunk
	writeCh   chan *agentv1.FileWriteAck
	cancel    context.CancelCauseFunc
}

func (ops *remoteOperations) registerBrowserFileTransfer(transfer *browserFileTransfer) error {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	total, deviceCounts := ops.fileTransferCountsLocked()
	if total >= maxFileTransfersTotal || deviceCounts[transfer.deviceID] >= maxFileTransfersPerDevice {
		return errors.New("limite de transferências simultâneas atingido para este dispositivo")
	}
	if ops.browserFiles[transfer.id] != nil {
		return errors.New("transferência com navegador já está registrada")
	}
	ops.browserFiles[transfer.id] = transfer
	return nil
}

func (ops *remoteOperations) removeBrowserFileTransfer(transferID string) {
	ops.mu.Lock()
	defer ops.mu.Unlock()
	delete(ops.browserFiles, transferID)
}

func (ops *remoteOperations) cancelBrowserFileTransfersForDevice(deviceID string, cause error) {
	ops.mu.Lock()
	transfers := make([]*browserFileTransfer, 0)
	for _, transfer := range ops.browserFiles {
		if transfer.deviceID == deviceID {
			transfers = append(transfers, transfer)
		}
	}
	ops.mu.Unlock()
	for _, transfer := range transfers {
		transfer.cancel(cause)
	}
}

func (s *Server) newBrowserFileTransfer(ctx context.Context, device storegen.Device, direction string) (*browserFileTransfer, context.Context, error) {
	transferID, err := auth.NewID("browser")
	if err != nil {
		return nil, nil, err
	}
	transferCtx, cancel := context.WithCancelCause(ctx)
	transfer := &browserFileTransfer{
		id: transferID, deviceID: device.ID, direction: direction,
		readCh: make(chan *agentv1.FileReadChunk, 1), writeCh: make(chan *agentv1.FileWriteAck, 1), cancel: cancel,
	}
	if err := s.remoteOps.registerBrowserFileTransfer(transfer); err != nil {
		cancel(err)
		return nil, nil, err
	}
	return transfer, transferCtx, nil
}

func (s *Server) sendBrowserFileTransferAbort(deviceID, transferID, reason string) {
	_ = s.agents.send(deviceID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileTransferAbort{
		FileTransferAbort: &agentv1.FileTransferAbort{TransferId: transferID, Reason: reason},
	}})
}

func refreshBrowserTransferDeadlines(w http.ResponseWriter) {
	controller := http.NewResponseController(w)
	deadline := time.Now().Add(2 * fileTransferStepTimeout)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
}

func browserTransferErrorStatus(err error) (int, string) {
	if errors.Is(err, context.Canceled) {
		return 499, "browser_transfer_cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err) || strings.Contains(err.Error(), "tempo limite") {
		return http.StatusGatewayTimeout, "browser_transfer_timeout"
	}
	return http.StatusBadGateway, "browser_transfer_failed"
}

func downloadFileName(remotePath string) string {
	name := path.Base(strings.ReplaceAll(remotePath, `\`, "/"))
	if name == "." || name == "/" || name == "" {
		return "arquivo-remoto.bin"
	}
	return name
}

func contentDispositionAttachment(filename string) string {
	quoted := strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '\\' || r == '"' {
			return '_'
		}
		return r
	}, filename)
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, quoted, url.PathEscape(filename))
}

func (s *Server) auditBrowserFileTransfer(ctx context.Context, userID, ip, action string, device storegen.Device, transferID, direction, remotePath string, sizeBytes, transferredBytes uint64, state, errorMessage, sha256Hex string) {
	s.audit(ctx, sql.NullString{String: userID, Valid: true}, action, "device", device.ID, map[string]any{
		"browser_transfer_id": transferID, "direction": direction, "path": remotePath, "state": state,
		"size_bytes": sizeBytes, "transferred_bytes": transferredBytes, "sha256": sha256Hex, "error": errorMessage,
	}, ip)
}

func (s *Server) handleDownloadDeviceFile(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	remotePath := strings.TrimSpace(r.URL.Query().Get("path"))
	if !validRequestedFilePath(remotePath) {
		writeError(w, http.StatusBadRequest, "invalid_path", "informe um caminho válido de até 4096 bytes")
		return
	}
	device, status, code, message := s.getValidatedFileDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	if status, code, message := s.validateDeviceFileAccessWithUser(r.Context(), current.User, device, remotePath, "read"); code != "" {
		writeError(w, status, code, message)
		return
	}
	transfer, transferCtx, err := s.newBrowserFileTransfer(r.Context(), device, "download")
	if err != nil {
		writeError(w, http.StatusTooManyRequests, "transfer_limit", err.Error())
		return
	}
	defer func() {
		s.remoteOps.removeBrowserFileTransfer(transfer.id)
		transfer.cancel(context.Canceled)
	}()

	ip := requestIP(r)
	s.auditBrowserFileTransfer(r.Context(), current.User.ID, ip, "device.browser_file_download_requested", device, transfer.id, "download", remotePath, 0, 0, "started", "", "")

	headersSent := false
	completed := false
	var offset uint64
	var declaredSize uint64
	var finalSHA256 string
	var pendingData []byte
	hash := sha256.New()
	fail := func(err error) {
		if completed {
			return
		}
		state := "failed"
		if errors.Is(err, context.Canceled) {
			state = "cancelled"
		}
		s.sendBrowserFileTransferAbort(device.ID, transfer.id, err.Error())
		s.auditBrowserFileTransfer(context.Background(), current.User.ID, ip, "device.browser_file_download_finished", device, transfer.id, "download", remotePath, declaredSize, offset, state, err.Error(), "")
		if !headersSent {
			refreshBrowserTransferDeadlines(w)
			status, code := browserTransferErrorStatus(err)
			writeError(w, status, code, err.Error())
		}
	}

	for {
		refreshBrowserTransferDeadlines(w)
		readRequest := &agentv1.FileReadRequest{TransferId: transfer.id, Path: remotePath, Offset: offset, MaxBytes: fileTransferChunkBytes}
		if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileRead{FileRead: readRequest}}); err != nil {
			fail(errors.New("não foi possível solicitar leitura ao agente conectado"))
			return
		}
		chunk, err := transferWait(transferCtx, transfer.readCh, fileTransferStepTimeout)
		if err != nil {
			fail(err)
			return
		}
		if chunk.State != "ok" {
			fail(fmt.Errorf("agente: %s", chunk.Error))
			return
		}
		if chunk.Offset != offset {
			fail(fmt.Errorf("agente retornou offset %d, esperado %d", chunk.Offset, offset))
			return
		}
		if len(chunk.Data) > fileTransferChunkBytes {
			fail(errors.New("agente retornou chunk maior que o permitido"))
			return
		}
		if len(chunk.Data) == 0 && !chunk.EndOfFile {
			fail(errors.New("agente retornou chunk vazio antes do fim do arquivo"))
			return
		}
		if offset == 0 {
			declaredSize = chunk.SizeBytes
		} else if chunk.SizeBytes != declaredSize {
			fail(errors.New("tamanho declarado pelo agente mudou durante a transferência"))
			return
		}
		if chunk.EndOfFile && chunk.Sha256 == "" {
			fail(errors.New("agente não informou o SHA-256 final"))
			return
		}
		if !headersSent {
			filename := downloadFileName(remotePath)
			header := w.Header()
			header.Set("Content-Type", "application/octet-stream")
			header.Set("Content-Disposition", contentDispositionAttachment(filename))
			header.Set("Content-Length", strconv.FormatUint(declaredSize, 10))
			header.Set("X-Content-Type-Options", "nosniff")
			w.WriteHeader(http.StatusOK)
			headersSent = true
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}
		_, _ = hash.Write(chunk.Data)
		if len(pendingData) > 0 {
			if _, err := w.Write(pendingData); err != nil {
				fail(err)
				return
			}
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}
		pendingData = append(pendingData[:0], chunk.Data...)
		offset += uint64(len(chunk.Data))
		if chunk.EndOfFile {
			if offset != declaredSize {
				fail(fmt.Errorf("download finalizado com %d de %d bytes", offset, declaredSize))
				return
			}
			if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), chunk.Sha256) {
				fail(errors.New("SHA-256 calculado durante o download não confere com o agente"))
				return
			}
			if len(pendingData) > 0 {
				if _, err := w.Write(pendingData); err != nil {
					fail(err)
					return
				}
				if flusher, ok := w.(http.Flusher); ok {
					flusher.Flush()
				}
			}
			completed = true
			finalSHA256 = chunk.Sha256
			s.auditBrowserFileTransfer(context.Background(), current.User.ID, ip, "device.browser_file_download_finished", device, transfer.id, "download", remotePath, declaredSize, offset, "completed", "", finalSHA256)
			return
		}
	}
}

func parseBrowserUploadSize(raw string) (uint64, error) {
	size, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, errors.New("informe size_bytes como inteiro não negativo")
	}
	return size, nil
}

func (s *Server) handleUploadDeviceFile(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	current, _ := currentAuth(r)
	remotePath := strings.TrimSpace(r.URL.Query().Get("path"))
	if !validRequestedFilePath(remotePath) {
		writeError(w, http.StatusBadRequest, "invalid_path", "informe um caminho válido de até 4096 bytes")
		return
	}
	overwrite := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("overwrite")), "true")
	collisionStrategy, err := normalizeFileCollisionStrategy(r.URL.Query().Get("collision_strategy"), overwrite)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_collision_strategy", err.Error())
		return
	}
	var modifiedAtMs int64
	if rawModifiedAt := strings.TrimSpace(r.URL.Query().Get("modified_at_ms")); rawModifiedAt != "" {
		modifiedAtMs, err = strconv.ParseInt(rawModifiedAt, 10, 64)
		if err != nil || modifiedAtMs < 0 {
			writeError(w, http.StatusBadRequest, "invalid_modified_at", "informe modified_at_ms como inteiro não negativo")
			return
		}
	}
	declaredSize, err := parseBrowserUploadSize(r.URL.Query().Get("size_bytes"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_size", err.Error())
		return
	}
	if r.ContentLength >= 0 && uint64(r.ContentLength) != declaredSize {
		writeError(w, http.StatusBadRequest, "invalid_size", "Content-Length não confere com size_bytes")
		return
	}
	device, status, code, message := s.getValidatedFileDevice(r.Context(), deviceID)
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	if status, code, message := validateFileCollisionStrategyForTarget(device, collisionStrategy); code != "" {
		writeError(w, status, code, message)
		return
	}
	if strings.TrimSpace(r.URL.Query().Get("collision_strategy")) != "" {
		overwrite = collisionStrategy == "overwrite"
	}
	if status, code, message := s.validateDeviceFileAccessWithUser(r.Context(), current.User, device, remotePath, "write"); code != "" {
		writeError(w, status, code, message)
		return
	}
	transfer, transferCtx, err := s.newBrowserFileTransfer(r.Context(), device, "upload")
	if err != nil {
		writeError(w, http.StatusTooManyRequests, "transfer_limit", err.Error())
		return
	}
	defer func() {
		s.remoteOps.removeBrowserFileTransfer(transfer.id)
		transfer.cancel(context.Canceled)
	}()

	ip := requestIP(r)
	s.auditBrowserFileTransfer(r.Context(), current.User.ID, ip, "device.browser_file_upload_requested", device, transfer.id, "upload", remotePath, declaredSize, 0, "started", "", "")

	completed := false
	var offset uint64
	hash := sha256.New()
	fail := func(err error) {
		if completed {
			return
		}
		state := "failed"
		if errors.Is(err, context.Canceled) {
			state = "cancelled"
		}
		s.sendBrowserFileTransferAbort(device.ID, transfer.id, err.Error())
		s.auditBrowserFileTransfer(context.Background(), current.User.ID, ip, "device.browser_file_upload_finished", device, transfer.id, "upload", remotePath, declaredSize, offset, state, err.Error(), "")
		refreshBrowserTransferDeadlines(w)
		status, code := browserTransferErrorStatus(err)
		writeError(w, status, code, err.Error())
	}

	buffer := make([]byte, fileTransferChunkBytes)
	for {
		refreshBrowserTransferDeadlines(w)
		read, readErr := io.ReadFull(r.Body, buffer)
		if read > 0 {
			_, _ = hash.Write(buffer[:read])
		}
		final := errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF)
		if readErr != nil && !final {
			fail(fmt.Errorf("falha ao ler o conteúdo enviado pelo navegador: %w", readErr))
			return
		}
		if offset+uint64(read) > declaredSize {
			fail(errors.New("conteúdo enviado excede size_bytes declarado"))
			return
		}
		if final && offset+uint64(read) != declaredSize {
			fail(fmt.Errorf("conteúdo finalizado com %d de %d bytes declarados", offset+uint64(read), declaredSize))
			return
		}
		sha256Hex := ""
		if final {
			sha256Hex = hex.EncodeToString(hash.Sum(nil))
		}
		data := append([]byte(nil), buffer[:read]...)
		writeRequest := &agentv1.FileWriteChunk{
			TransferId: transfer.id, Path: remotePath, Offset: offset, Data: data, Final: final,
			SizeBytes: declaredSize, Sha256: sha256Hex, Overwrite: overwrite,
			ModifiedAtMs: modifiedAtMs, CollisionStrategy: collisionStrategy,
		}
		if err := s.agents.send(device.ID, &agentv1.ServerEnvelope{Payload: &agentv1.ServerEnvelope_FileWrite{FileWrite: writeRequest}}); err != nil {
			fail(errors.New("não foi possível enviar escrita ao agente conectado"))
			return
		}
		ack, err := transferWait(transferCtx, transfer.writeCh, fileTransferStepTimeout)
		if err != nil {
			fail(err)
			return
		}
		if ack.State != "ok" {
			fail(fmt.Errorf("agente: %s", ack.Error))
			return
		}
		if ack.Offset != offset || ack.Final != final {
			fail(fmt.Errorf("agente confirmou offset/final inesperado: offset %d, final %t", ack.Offset, ack.Final))
			return
		}
		offset += uint64(read)
		if final {
			if !strings.EqualFold(ack.Sha256, sha256Hex) {
				fail(errors.New("SHA-256 confirmado pelo agente não confere com o conteúdo enviado"))
				return
			}
			completed = true
			s.auditBrowserFileTransfer(context.Background(), current.User.ID, ip, "device.browser_file_upload_finished", device, transfer.id, "upload", remotePath, declaredSize, offset, "completed", "", sha256Hex)
			refreshBrowserTransferDeadlines(w)
			finalPath := ack.Path
			if strings.TrimSpace(finalPath) == "" {
				finalPath = remotePath
			}
			writeJSON(w, http.StatusCreated, map[string]any{"state": "ok", "path": finalPath, "size_bytes": declaredSize, "sha256": sha256Hex})
			return
		}
	}
}
