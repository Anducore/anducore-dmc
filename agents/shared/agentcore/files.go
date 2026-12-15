package agentcore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/protocol/resumehash"
)

const (
	maxFilePathBytes       = 4096
	maxFileListEntries     = 5000
	defaultFileChunkBytes  = 256 * 1024
	maximumFileChunkBytes  = 512 * 1024
	temporaryWriteFileMode = 0o600
)

var transferIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

type fileReadState struct {
	file         *os.File
	path         string
	nextOffset   uint64
	size         uint64
	hash         hash.Hash
	modifiedAtMs int64
	modeBits     uint32
}

type fileWriteState struct {
	file              *os.File
	targetPath        string
	tempPath          string
	nextOffset        uint64
	size              uint64
	written           uint64
	hash              hash.Hash
	resumable         bool
	modifiedAtMs      int64
	modeBits          uint32
	collisionStrategy string
}

type cancellableOperationState struct {
	cancel     chan struct{}
	cancelOnce sync.Once
}

// FileManager implementa operações de arquivo independentes de plataforma. O
// servidor continua responsável pela autorização; este módulo aplica limites de
// tamanho, escrita temporária atômica e verificação criptográfica de conteúdo.
type FileManager struct {
	mu                    sync.Mutex
	readers               map[string]*fileReadState
	writers               map[string]*fileWriteState
	cancellableOperations map[string]*cancellableOperationState
	cancelledOperations   map[string]bool
}

func NewFileManager() *FileManager {
	return &FileManager{
		readers:               map[string]*fileReadState{},
		writers:               map[string]*fileWriteState{},
		cancellableOperations: map[string]*cancellableOperationState{},
		cancelledOperations:   map[string]bool{},
	}
}

func cleanFilePath(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", errors.New("caminho vazio")
	}
	if len(trimmed) > maxFilePathBytes {
		return "", fmt.Errorf("caminho excede o limite de %d bytes", maxFilePathBytes)
	}
	return filepath.Clean(trimmed), nil
}

func validTransferID(transferID string) bool {
	return transferIDPattern.MatchString(transferID)
}

func fileError(message string, err error) string {
	if err == nil {
		return message
	}
	return fmt.Sprintf("%s: %v", message, err)
}

// List lista um diretório sem seguir uma política recursiva. Entradas são
// ordenadas com diretórios primeiro e depois nome, facilitando navegação previsível.
func (m *FileManager) List(request *agentv1.FileListRequest) *agentv1.FileListResult {
	result := &agentv1.FileListResult{RequestId: request.GetRequestId(), State: "failed"}
	path, err := cleanFilePath(request.GetPath())
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Path = path
	info, err := os.Stat(path)
	if err != nil {
		result.Error = fileError("não foi possível acessar o caminho", err)
		return result
	}
	if !info.IsDir() {
		result.Error = "o caminho informado não é um diretório"
		return result
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		result.Error = fileError("não foi possível listar o diretório", err)
		return result
	}
	sort.Slice(entries, func(i, j int) bool {
		iDir := entries[i].IsDir()
		jDir := entries[j].IsDir()
		if iDir != jDir {
			return iDir
		}
		return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
	})
	if len(entries) > maxFileListEntries {
		result.Truncated = true
		entries = entries[:maxFileListEntries]
	}
	result.Entries = make([]*agentv1.FileEntry, 0, len(entries))
	for _, entry := range entries {
		entryInfo, infoErr := entry.Info()
		fileEntry := &agentv1.FileEntry{
			Name:      entry.Name(),
			Path:      filepath.Join(path, entry.Name()),
			IsDir:     entry.IsDir(),
			IsSymlink: entry.Type()&os.ModeSymlink != 0,
		}
		if infoErr == nil {
			fileEntry.SizeBytes = uint64(max(entryInfo.Size(), 0))
			fileEntry.ModifiedAtMs = entryInfo.ModTime().UnixMilli()
			fileEntry.Mode = entryInfo.Mode().String()
			fileEntry.ModeBits = uint32(entryInfo.Mode().Perm())
			if entryInfo.Mode()&os.ModeSymlink != 0 {
				fileEntry.IsSymlink = true
			}
		}
		result.Entries = append(result.Entries, fileEntry)
	}
	parent := filepath.Dir(path)
	if parent != path {
		result.ParentPath = parent
	}
	result.State = "ok"
	return result
}

func isFilesystemRootPath(path string) bool {
	cleaned := filepath.Clean(path)
	if cleaned == string(filepath.Separator) {
		return true
	}
	volume := filepath.VolumeName(cleaned)
	if volume == "" {
		return false
	}
	remainder := strings.TrimPrefix(cleaned, volume)
	return remainder == "" || remainder == string(filepath.Separator)
}

func statRecursiveDeleteTarget(path string) (os.FileInfo, error) {
	if isFilesystemRootPath(path) {
		return nil, errors.New("exclusão recursiva da raiz do filesystem não é permitida")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, errors.New(fileError("não foi possível acessar o caminho", err))
	}
	if !info.IsDir() {
		return nil, errors.New("exclusão recursiva é válida apenas para diretórios")
	}
	return info, nil
}

func validateRecursiveDeleteTarget(path string) error {
	_, err := statRecursiveDeleteTarget(path)
	return err
}

var errRecursiveDeleteCancelled = errors.New("exclusão recursiva cancelada pelo administrador")

func (m *FileManager) registerCancellableOperation(requestID string) (*cancellableOperationState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.cancellableOperations[requestID]; exists {
		return nil, errors.New("já existe uma operação de arquivos cancelável com este identificador")
	}
	state := &cancellableOperationState{cancel: make(chan struct{})}
	m.cancellableOperations[requestID] = state
	if m.cancelledOperations[requestID] {
		delete(m.cancelledOperations, requestID)
		state.cancelOnce.Do(func() { close(state.cancel) })
	}
	return state, nil
}

func (m *FileManager) unregisterCancellableOperation(requestID string) {
	m.mu.Lock()
	delete(m.cancellableOperations, requestID)
	delete(m.cancelledOperations, requestID)
	m.mu.Unlock()
}

// CancelOperation solicita cancelamento cooperativo de uma operação recursiva
// ativa. Se a operação ainda não tiver sido registrada no agente, o cancelamento
// fica pendente e impede seu início efetivo.
func (m *FileManager) CancelOperation(requestID string) {
	if strings.TrimSpace(requestID) == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if state := m.cancellableOperations[requestID]; state != nil {
		state.cancelOnce.Do(func() { close(state.cancel) })
		return
	}
	m.cancelledOperations[requestID] = true
}

func fileOperationIsCancelled(state *cancellableOperationState) bool {
	select {
	case <-state.cancel:
		return true
	default:
		return false
	}
}

type recursiveDeleteProgress struct {
	processed  uint64
	discovered uint64
	emit       func(currentPath string, processed uint64, discovered uint64)
}

func (progress *recursiveDeleteProgress) addDiscovered(count int) {
	progress.discovered += uint64(count)
	if progress.emit != nil {
		progress.emit("", progress.processed, progress.discovered)
	}
}

func (progress *recursiveDeleteProgress) addProcessed(currentPath string) {
	progress.processed++
	if progress.emit != nil {
		progress.emit(currentPath, progress.processed, progress.discovered)
	}
}

func deleteRecursiveRootEntry(root *os.Root, relativePath string, state *cancellableOperationState, progress *recursiveDeleteProgress) error {
	if fileOperationIsCancelled(state) {
		return errRecursiveDeleteCancelled
	}
	info, err := root.Lstat(relativePath)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		removeErr := root.Remove(relativePath)
		progress.addProcessed(relativePath)
		return removeErr
	}

	directory, err := root.Open(relativePath)
	if err != nil {
		return err
	}
	names, readErr := directory.Readdirnames(-1)
	closeErr := directory.Close()
	if readErr != nil {
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}
	progress.addDiscovered(len(names))

	var firstErr error
	for _, name := range names {
		if fileOperationIsCancelled(state) {
			return errRecursiveDeleteCancelled
		}
		childErr := deleteRecursiveRootEntry(root, filepath.Join(relativePath, name), state, progress)
		if errors.Is(childErr, errRecursiveDeleteCancelled) {
			return childErr
		}
		if childErr != nil && firstErr == nil {
			firstErr = childErr
		}
	}
	if fileOperationIsCancelled(state) {
		return errRecursiveDeleteCancelled
	}
	if relativePath == "." {
		return firstErr
	}
	removeErr := root.Remove(relativePath)
	progress.addProcessed(relativePath)
	if firstErr != nil {
		return firstErr
	}
	return removeErr
}

func (m *FileManager) recursiveDelete(path string, requestID string, emitProgress func(*agentv1.FileOperationProgress)) error {
	targetInfo, err := statRecursiveDeleteTarget(path)
	if err != nil {
		return err
	}
	state, err := m.registerCancellableOperation(requestID)
	if err != nil {
		return err
	}
	defer m.unregisterCancellableOperation(requestID)

	var lastProgress time.Time
	progress := &recursiveDeleteProgress{discovered: 1}
	progress.emit = func(currentPath string, processed uint64, discovered uint64) {
		if emitProgress == nil {
			return
		}
		now := time.Now()
		if !lastProgress.IsZero() && now.Sub(lastProgress) < 200*time.Millisecond && processed != discovered {
			return
		}
		lastProgress = now
		displayPath := path
		if currentPath != "" && currentPath != "." {
			displayPath = filepath.Join(path, currentPath)
		}
		emitProgress(&agentv1.FileOperationProgress{
			RequestId:         requestID,
			Path:              path,
			CurrentPath:       displayPath,
			EntriesProcessed:  processed,
			EntriesDiscovered: discovered,
			TimestampMs:       now.UnixMilli(),
		})
	}
	progress.emit("", 0, 1)

	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	rootInfo, rootErr := root.Stat(".")
	if rootErr != nil {
		_ = root.Close()
		return rootErr
	}
	if !os.SameFile(targetInfo, rootInfo) {
		_ = root.Close()
		return errors.New("o diretório da exclusão recursiva mudou durante a validação")
	}

	deleteErr := deleteRecursiveRootEntry(root, ".", state, progress)
	closeErr := root.Close()
	if deleteErr != nil {
		return deleteErr
	}
	if closeErr != nil {
		return closeErr
	}
	if fileOperationIsCancelled(state) {
		return errRecursiveDeleteCancelled
	}

	parentRoot, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	removeErr := parentRoot.Remove(filepath.Base(path))
	closeErr = parentRoot.Close()
	progress.addProcessed("")
	if removeErr != nil {
		return removeErr
	}
	return closeErr
}

// Operation executa mkdir, rename ou delete. delete simples falha para
// diretórios não vazios; delete recursivo exige flag explícita do servidor e é
// limitado a diretórios fora da raiz do filesystem. A varredura confinada por
// os.Root não segue links simbólicos para fora da árvore e verifica cancelamento
// cooperativamente entre entradas.
func (m *FileManager) Operation(request *agentv1.FileOperationRequest) *agentv1.FileOperationResult {
	return m.OperationWithProgress(request, nil)
}

func (m *FileManager) OperationWithProgress(request *agentv1.FileOperationRequest, emitProgress func(*agentv1.FileOperationProgress)) *agentv1.FileOperationResult {
	result := &agentv1.FileOperationResult{RequestId: request.GetRequestId(), State: "failed"}
	path, err := cleanFilePath(request.GetPath())
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Path = path
	switch strings.ToLower(strings.TrimSpace(request.GetOperation())) {
	case "mkdir":
		err = os.MkdirAll(path, 0o755)
	case "rename":
		var newPath string
		newPath, err = cleanFilePath(request.GetNewPath())
		if err == nil {
			err = os.Rename(path, newPath)
		}
	case "delete":
		if request.GetRecursive() {
			err = m.recursiveDelete(path, request.GetRequestId(), emitProgress)
		} else {
			err = os.Remove(path)
		}
	default:
		err = fmt.Errorf("operação de arquivo não suportada: %s", request.GetOperation())
	}
	if err != nil {
		if errors.Is(err, errRecursiveDeleteCancelled) {
			result.State = "cancelled"
			result.Error = err.Error()
		} else {
			result.Error = fileError("operação de arquivo falhou", err)
		}
		return result
	}
	result.State = "ok"
	return result
}

func (m *FileManager) closeReaderLocked(transferID string) {
	if state := m.readers[transferID]; state != nil {
		_ = state.file.Close()
		delete(m.readers, transferID)
	}
}

func (m *FileManager) closeWriterLocked(transferID string, removeTemporary bool) {
	if state := m.writers[transferID]; state != nil {
		_ = state.file.Close()
		if removeTemporary {
			_ = os.Remove(state.tempPath)
		}
		delete(m.writers, transferID)
	}
}

func hashFilePrefixForResume(file *os.File, offset uint64) (string, hash.Hash, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", nil, fmt.Errorf("não foi possível posicionar o arquivo para validar a retomada: %w", err)
	}
	return resumehash.HashPrefix(file, offset)
}

// Read lê um chunk sequencial de arquivo regular. O controle de fluxo é feito
// pelo servidor, que envia uma nova solicitação somente após confirmar a escrita
// do chunk anterior no destino.
func (m *FileManager) Read(request *agentv1.FileReadRequest) *agentv1.FileReadChunk {
	result := &agentv1.FileReadChunk{TransferId: request.GetTransferId(), State: "failed", Offset: request.GetOffset()}
	if !validTransferID(request.GetTransferId()) {
		result.Error = "identificador de transferência inválido"
		return result
	}
	path, err := cleanFilePath(request.GetPath())
	if err != nil {
		result.Error = err.Error()
		return result
	}
	chunkSize := int(request.GetMaxBytes())
	if chunkSize <= 0 {
		chunkSize = defaultFileChunkBytes
	}
	if chunkSize > maximumFileChunkBytes {
		chunkSize = maximumFileChunkBytes
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	state := m.readers[request.GetTransferId()]
	if state == nil {
		info, err := os.Stat(path)
		if err != nil {
			result.Error = fileError("não foi possível acessar o arquivo de origem", err)
			return result
		}
		if !info.Mode().IsRegular() {
			result.Error = "a origem não é um arquivo regular; somente arquivos regulares podem ser transferidos"
			return result
		}
		if info.Size() < 0 {
			result.Error = "tamanho de arquivo inválido"
			return result
		}
		file, err := os.Open(path)
		if err != nil {
			result.Error = fileError("não foi possível abrir o arquivo de origem", err)
			return result
		}
		contentHash := sha256.New()
		nextOffset := uint64(0)
		if request.GetOffset() > 0 {
			resumeInvalid := func(message string) *agentv1.FileReadChunk {
				_ = file.Close()
				result.State = "resume_invalid"
				result.Error = message
				return result
			}
			if request.GetResumeHash() == "" {
				return resumeInvalid("a retomada da leitura não informou o hash do prefixo")
			}
			if uint64(info.Size()) < request.GetOffset() {
				return resumeInvalid("o arquivo de origem ficou menor que o offset de retomada")
			}
			computedHash, prefixContentHash, err := hashFilePrefixForResume(file, request.GetOffset())
			if err != nil {
				return resumeInvalid(err.Error())
			}
			if !strings.EqualFold(computedHash, request.GetResumeHash()) {
				return resumeInvalid("o prefixo do arquivo de origem não confere com a transferência interrompida")
			}
			contentHash = prefixContentHash
			nextOffset = request.GetOffset()
		}
		state = &fileReadState{
			file: file, path: path, nextOffset: nextOffset, size: uint64(info.Size()), hash: contentHash,
			modifiedAtMs: info.ModTime().UnixMilli(), modeBits: uint32(info.Mode().Perm()),
		}
		m.readers[request.GetTransferId()] = state
	}
	if state.path != path {
		result.Error = "a transferência já está associada a outro arquivo"
		m.closeReaderLocked(request.GetTransferId())
		return result
	}
	if state.nextOffset != request.GetOffset() {
		result.Error = fmt.Sprintf("offset fora de sequência: esperado %d, recebido %d", state.nextOffset, request.GetOffset())
		m.closeReaderLocked(request.GetTransferId())
		return result
	}
	result.ModifiedAtMs = state.modifiedAtMs
	result.ModeBits = state.modeBits
	if state.nextOffset >= state.size {
		result.EndOfFile = true
		result.SizeBytes = state.size
		result.Sha256 = hex.EncodeToString(state.hash.Sum(nil))
		result.State = "ok"
		m.closeReaderLocked(request.GetTransferId())
		return result
	}

	remaining := state.size - state.nextOffset
	if uint64(chunkSize) > remaining {
		chunkSize = int(remaining)
	}
	buffer := make([]byte, chunkSize)
	read, err := io.ReadFull(state.file, buffer)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		if errors.Is(err, io.EOF) {
			result.Error = "o arquivo de origem ficou menor durante a transferência"
		} else {
			result.Error = fileError("falha ao ler o arquivo de origem", err)
		}
		m.closeReaderLocked(request.GetTransferId())
		return result
	}
	if read > 0 {
		_, _ = state.hash.Write(buffer[:read])
	}
	result.Data = buffer[:read]
	result.Offset = state.nextOffset
	state.nextOffset += uint64(read)
	result.SizeBytes = state.size
	if state.nextOffset >= state.size {
		result.EndOfFile = true
		result.Sha256 = hex.EncodeToString(state.hash.Sum(nil))
		m.closeReaderLocked(request.GetTransferId())
	}
	result.State = "ok"
	return result
}

func temporaryWritePath(targetPath, transferID string) string {
	return targetPath + ".dmctransfer-" + transferID + ".tmp"
}

func normalizeFileCollisionStrategy(strategy string, overwrite bool) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(strategy))
	if normalized == "" {
		if overwrite {
			return "overwrite", nil
		}
		return "fail", nil
	}
	switch normalized {
	case "fail", "overwrite", "rename":
		return normalized, nil
	default:
		return "", fmt.Errorf("estratégia de colisão não suportada: %s", strategy)
	}
}

func collisionCandidatePath(targetPath string, index int) string {
	if index == 0 {
		return targetPath
	}
	directory := filepath.Dir(targetPath)
	name := filepath.Base(targetPath)
	extension := filepath.Ext(name)
	stem := strings.TrimSuffix(name, extension)
	if stem == "" {
		stem = name
		extension = ""
	}
	return filepath.Join(directory, fmt.Sprintf("%s (%d)%s", stem, index, extension))
}

func applyFileTransferMetadata(path string, modifiedAtMs int64, modeBits uint32) error {
	if modifiedAtMs > 0 {
		modifiedAt := time.UnixMilli(modifiedAtMs)
		if err := os.Chtimes(path, modifiedAt, modifiedAt); err != nil {
			return errors.New(fileError("não foi possível preservar a data de modificação", err))
		}
	}
	if modeBits > 0 {
		if err := os.Chmod(path, os.FileMode(modeBits&0o777).Perm()); err != nil {
			return errors.New(fileError("não foi possível preservar as permissões do arquivo", err))
		}
	}
	return nil
}

// Write grava um chunk sequencial em arquivo temporário e só move para o destino
// após validar tamanho e SHA-256 do conteúdo completo.
func (m *FileManager) Write(request *agentv1.FileWriteChunk) *agentv1.FileWriteAck {
	result := &agentv1.FileWriteAck{TransferId: request.GetTransferId(), State: "failed", Offset: request.GetOffset(), Final: request.GetFinal()}
	if !validTransferID(request.GetTransferId()) {
		result.Error = "identificador de transferência inválido"
		return result
	}
	path, err := cleanFilePath(request.GetPath())
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Path = path

	m.mu.Lock()
	defer m.mu.Unlock()
	state := m.writers[request.GetTransferId()]
	collisionStrategy, strategyErr := normalizeFileCollisionStrategy(request.GetCollisionStrategy(), request.GetOverwrite())
	if strategyErr != nil {
		result.Error = strategyErr.Error()
		return result
	}
	if state == nil {
		if info, err := os.Stat(path); err == nil {
			if collisionStrategy == "fail" {
				if info.IsDir() {
					result.Error = "o destino já existe e é um diretório"
				} else {
					result.Error = "o arquivo de destino já existe"
				}
				return result
			}
			if collisionStrategy == "overwrite" && info.IsDir() {
				result.Error = "o destino já existe e é um diretório"
				return result
			}
		} else if !os.IsNotExist(err) {
			result.Error = fileError("não foi possível verificar o destino", err)
			return result
		}
		parent := filepath.Dir(path)
		if parentInfo, err := os.Stat(parent); err != nil || !parentInfo.IsDir() {
			if err != nil {
				result.Error = fileError("o diretório de destino não existe", err)
			} else {
				result.Error = "o caminho de destino não possui diretório pai válido"
			}
			return result
		}
		tempPath := temporaryWritePath(path, request.GetTransferId())
		var file *os.File
		resumeInvalid := func(message string) *agentv1.FileWriteAck {
			if file != nil {
				_ = file.Close()
			}
			_ = os.Remove(tempPath)
			result.State = "resume_invalid"
			result.Error = message
			return result
		}
		contentHash := sha256.New()
		writtenBytes := uint64(0)
		if request.GetOffset() == 0 {
			if request.GetResumable() {
				_ = os.Remove(tempPath)
			}
			var err error
			file, err = os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, temporaryWriteFileMode)
			if err != nil {
				result.Error = fileError("não foi possível criar o arquivo temporário de transferência", err)
				return result
			}
		} else {
			if !request.GetResumable() || request.GetResumeHash() == "" {
				return resumeInvalid("a primeira escrita em offset maior que zero não é uma retomada válida")
			}
			var err error
			file, err = os.OpenFile(tempPath, os.O_RDWR, 0)
			if err != nil {
				return resumeInvalid(fileError("não foi possível abrir o temporário para retomada", err))
			}
			tempInfo, err := file.Stat()
			if err != nil {
				return resumeInvalid(fileError("não foi possível inspecionar o temporário para retomada", err))
			}
			if uint64(tempInfo.Size()) < request.GetOffset() {
				return resumeInvalid("o temporário é menor que o offset de retomada")
			}
			computedHash, prefixContentHash, err := hashFilePrefixForResume(file, request.GetOffset())
			if err != nil {
				return resumeInvalid(err.Error())
			}
			if !strings.EqualFold(computedHash, request.GetResumeHash()) {
				return resumeInvalid("o prefixo do arquivo temporário não confere com a transferência interrompida")
			}
			if uint64(tempInfo.Size()) > request.GetOffset() {
				if err := file.Truncate(int64(request.GetOffset())); err != nil {
					return resumeInvalid(fileError("não foi possível truncar dados não confirmados do temporário", err))
				}
			}
			if _, err := file.Seek(int64(request.GetOffset()), io.SeekStart); err != nil {
				return resumeInvalid(fileError("não foi possível posicionar o temporário para retomada", err))
			}
			contentHash = prefixContentHash
			writtenBytes = request.GetOffset()
		}
		state = &fileWriteState{
			file: file, targetPath: path, tempPath: tempPath, nextOffset: writtenBytes, size: request.GetSizeBytes(), written: writtenBytes,
			hash: contentHash, resumable: request.GetResumable(),
			modifiedAtMs: request.GetModifiedAtMs(), modeBits: request.GetModeBits(), collisionStrategy: collisionStrategy,
		}
		m.writers[request.GetTransferId()] = state
	}
	if state.targetPath != path {
		result.Error = "a transferência já está associada a outro arquivo de destino"
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	if state.nextOffset != request.GetOffset() {
		result.Error = fmt.Sprintf("offset fora de sequência: esperado %d, recebido %d", state.nextOffset, request.GetOffset())
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	if state.size != request.GetSizeBytes() {
		result.Error = "o tamanho declarado mudou durante a transferência"
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	if state.modifiedAtMs != request.GetModifiedAtMs() || state.modeBits != request.GetModeBits() {
		result.Error = "os metadados declarados mudaram durante a transferência"
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	if state.collisionStrategy != collisionStrategy {
		result.Error = "a estratégia de colisão mudou durante a transferência"
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	if state.written+uint64(len(request.GetData())) > state.size {
		result.Error = "os dados excedem o tamanho declarado do arquivo"
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	if len(request.GetData()) > 0 {
		written, err := state.file.Write(request.GetData())
		if err != nil {
			result.Error = fileError("falha ao gravar arquivo temporário", err)
			m.closeWriterLocked(request.GetTransferId(), true)
			return result
		}
		if written != len(request.GetData()) {
			result.Error = "gravação incompleta do arquivo temporário"
			m.closeWriterLocked(request.GetTransferId(), true)
			return result
		}
		_, _ = state.hash.Write(request.GetData())
		state.written += uint64(written)
		state.nextOffset += uint64(written)
	}
	if !request.GetFinal() {
		result.State = "ok"
		return result
	}
	if state.written != state.size {
		result.Error = fmt.Sprintf("transferência finalizada com %d de %d bytes", state.written, state.size)
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	actualHash := hex.EncodeToString(state.hash.Sum(nil))
	if !strings.EqualFold(actualHash, request.GetSha256()) {
		result.Error = "SHA-256 do arquivo gravado não confere com a origem"
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	if err := state.file.Sync(); err != nil {
		result.Error = fileError("falha ao sincronizar arquivo temporário", err)
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	if err := state.file.Close(); err != nil {
		result.Error = fileError("falha ao fechar arquivo temporário", err)
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	if err := applyFileTransferMetadata(state.tempPath, state.modifiedAtMs, state.modeBits); err != nil {
		result.Error = err.Error()
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	finalPath, err := finalizeTemporaryFile(state.tempPath, state.targetPath, state.collisionStrategy)
	if err != nil {
		result.Error = fileError("não foi possível concluir o arquivo de destino", err)
		m.closeWriterLocked(request.GetTransferId(), true)
		return result
	}
	delete(m.writers, request.GetTransferId())
	result.State = "ok"
	result.SizeBytes = state.written
	result.Sha256 = actualHash
	result.Path = finalPath
	return result
}

// Abort descarta estado temporário de leitura/escrita associado à transferência.
func (m *FileManager) Abort(request *agentv1.FileTransferAbort) {
	if !validTransferID(request.GetTransferId()) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeReaderLocked(request.GetTransferId())
	removeTemporary := !request.GetPreserveTemporary()
	if state := m.writers[request.GetTransferId()]; state != nil && !state.resumable {
		removeTemporary = true
	}
	m.closeWriterLocked(request.GetTransferId(), removeTemporary)
	if removeTemporary && request.GetPath() != "" {
		if path, err := cleanFilePath(request.GetPath()); err == nil {
			_ = os.Remove(temporaryWritePath(path, request.GetTransferId()))
		}
	}
}

// Close descarta todas as transferências ao encerrar o processo ou a conexão.
func (m *FileManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for transferID := range m.readers {
		m.closeReaderLocked(transferID)
	}
	for transferID := range m.writers {
		removeTemporary := true
		if state := m.writers[transferID]; state != nil && state.resumable {
			removeTemporary = false
		}
		m.closeWriterLocked(transferID, removeTemporary)
	}
}
