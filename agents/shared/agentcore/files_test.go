package agentcore

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"github.com/superard/anducore-dmc/packages/protocol/resumehash"
)

func TestFileManagerListOperationAndTransfer(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sourcePath := filepath.Join(root, "origem.bin")
	payload := make([]byte, 700000)
	for index := range payload {
		payload[index] = byte(index % 251)
	}
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	manager := NewFileManager()
	list := manager.List(&agentv1.FileListRequest{RequestId: "file_test", Path: root})
	if list.State != "ok" {
		t.Fatalf("listagem falhou: %s", list.Error)
	}
	if len(list.Entries) != 1 || list.Entries[0].Name != "origem.bin" {
		t.Fatalf("entradas inesperadas: %#v", list.Entries)
	}

	transferID := "xfer_test"
	var offset uint64
	chunks := make([]*agentv1.FileReadChunk, 0)
	for {
		chunk := manager.Read(&agentv1.FileReadRequest{TransferId: transferID, Path: sourcePath, Offset: offset, MaxBytes: 256 * 1024})
		if chunk.State != "ok" {
			t.Fatalf("leitura falhou em %d: %s", offset, chunk.Error)
		}
		if chunk.Offset != offset {
			t.Fatalf("offset incorreto: got=%d want=%d", chunk.Offset, offset)
		}
		chunks = append(chunks, chunk)
		offset += uint64(len(chunk.Data))
		if chunk.EndOfFile {
			break
		}
	}
	if offset != uint64(len(payload)) {
		t.Fatalf("bytes lidos incorretos: got=%d want=%d", offset, len(payload))
	}
	expectedHash := sha256.Sum256(payload)
	finalChunk := chunks[len(chunks)-1]
	if finalChunk.Sha256 != hex.EncodeToString(expectedHash[:]) {
		t.Fatalf("hash de leitura incorreto")
	}

	targetPath := filepath.Join(root, "destino.bin")
	writeOffset := uint64(0)
	for index, chunk := range chunks {
		ack := manager.Write(&agentv1.FileWriteChunk{
			TransferId: transferID, Path: targetPath, Offset: writeOffset, Data: chunk.Data,
			Final: index == len(chunks)-1, SizeBytes: uint64(len(payload)), Sha256: finalChunk.Sha256,
		})
		if ack.State != "ok" {
			t.Fatalf("escrita falhou no chunk %d: %s", index, ack.Error)
		}
		writeOffset += uint64(len(chunk.Data))
	}
	written, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != string(payload) {
		t.Fatalf("conteúdo gravado diverge")
	}
	if _, err := os.Stat(targetPath + ".dmctransfer-" + transferID + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("arquivo temporário não foi removido: %v", err)
	}
}

func TestFileManagerResumableTransferValidatesAndContinues(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sourcePath := filepath.Join(root, "retomada-origem.bin")
	targetPath := filepath.Join(root, "retomada-destino.bin")
	payload := make([]byte, 600000)
	for index := range payload {
		payload[index] = byte((index*13 + 5) % 251)
	}
	if err := os.WriteFile(sourcePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	chunkSize := resumehash.ChunkBytes
	first := payload[:chunkSize]
	second := payload[chunkSize : 2*chunkSize]
	final := payload[2*chunkSize:]
	resumeHash, err := resumehash.AdvanceHex("", 0, first)
	if err != nil {
		t.Fatal(err)
	}
	fullHash := sha256.Sum256(payload)
	fullHashHex := hex.EncodeToString(fullHash[:])
	transferID := "xfer_resume"
	manager := NewFileManager()

	ack := manager.Write(&agentv1.FileWriteChunk{
		TransferId: transferID, Path: targetPath, Offset: 0, Data: first, SizeBytes: uint64(len(payload)), Resumable: true,
	})
	if ack.State != "ok" {
		t.Fatalf("escrita inicial da retomada falhou: %s", ack.Error)
	}
	manager.Abort(&agentv1.FileTransferAbort{TransferId: transferID, Reason: "interrupção recuperável", PreserveTemporary: true, Path: targetPath})
	tempPath := targetPath + ".dmctransfer-" + transferID + ".tmp"
	if info, err := os.Stat(tempPath); err != nil || info.Size() != int64(len(first)) {
		t.Fatalf("temporário preservado incorreto: info=%v err=%v", info, err)
	}

	chunk := manager.Read(&agentv1.FileReadRequest{
		TransferId: transferID, Path: sourcePath, Offset: uint64(chunkSize), MaxBytes: uint32(chunkSize), ResumeHash: resumeHash,
	})
	if chunk.State != "ok" || chunk.Offset != uint64(chunkSize) || len(chunk.Data) != len(second) {
		t.Fatalf("leitura retomada inválida: state=%s offset=%d bytes=%d erro=%s", chunk.State, chunk.Offset, len(chunk.Data), chunk.Error)
	}
	ack = manager.Write(&agentv1.FileWriteChunk{
		TransferId: transferID, Path: targetPath, Offset: uint64(chunkSize), Data: chunk.Data,
		SizeBytes: uint64(len(payload)), Resumable: true, ResumeHash: resumeHash,
	})
	if ack.State != "ok" {
		t.Fatalf("escrita retomada falhou: state=%s erro=%s", ack.State, ack.Error)
	}
	resumeHash, err = resumehash.AdvanceHex(resumeHash, uint64(chunkSize), second)
	if err != nil {
		t.Fatal(err)
	}

	offset := uint64(2 * chunkSize)
	chunk = manager.Read(&agentv1.FileReadRequest{
		TransferId: transferID, Path: sourcePath, Offset: offset, MaxBytes: uint32(chunkSize), ResumeHash: resumeHash,
	})
	if chunk.State != "ok" || !chunk.EndOfFile || len(chunk.Data) != len(final) || chunk.Sha256 != fullHashHex {
		t.Fatalf("chunk final retomado inválido: state=%s eof=%t bytes=%d erro=%s", chunk.State, chunk.EndOfFile, len(chunk.Data), chunk.Error)
	}
	ack = manager.Write(&agentv1.FileWriteChunk{
		TransferId: transferID, Path: targetPath, Offset: offset, Data: chunk.Data, Final: true,
		SizeBytes: uint64(len(payload)), Sha256: chunk.Sha256, Resumable: true, ResumeHash: resumeHash,
	})
	if ack.State != "ok" {
		t.Fatalf("finalização retomada falhou: %s", ack.Error)
	}
	written, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != string(payload) {
		t.Fatal("arquivo final retomado diverge da origem")
	}
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("temporário deveria ter sido finalizado/removido: %v", err)
	}
}

func TestFileManagerResumeRejectsCorruptTemporaryAndCleanupUsesPath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	targetPath := filepath.Join(root, "retomada-corrompida.bin")
	payload := make([]byte, resumehash.ChunkBytes+10)
	for index := range payload {
		payload[index] = byte(index % 239)
	}
	first := payload[:resumehash.ChunkBytes]
	resumeHash, err := resumehash.AdvanceHex("", 0, first)
	if err != nil {
		t.Fatal(err)
	}
	transferID := "xfer_resume_bad"
	manager := NewFileManager()
	ack := manager.Write(&agentv1.FileWriteChunk{
		TransferId: transferID, Path: targetPath, Offset: 0, Data: first, SizeBytes: uint64(len(payload)), Resumable: true,
	})
	if ack.State != "ok" {
		t.Fatalf("escrita inicial falhou: %s", ack.Error)
	}
	manager.Close()
	tempPath := targetPath + ".dmctransfer-" + transferID + ".tmp"
	if _, err := os.Stat(tempPath); err != nil {
		t.Fatalf("temporário retomável deveria sobreviver ao fechamento da conexão: %v", err)
	}
	file, err := os.OpenFile(tempPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteAt([]byte{first[0] ^ 0xff}, 0); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()

	ack = manager.Write(&agentv1.FileWriteChunk{
		TransferId: transferID, Path: targetPath, Offset: uint64(len(first)), Data: payload[len(first):],
		SizeBytes: uint64(len(payload)), Resumable: true, ResumeHash: resumeHash,
	})
	if ack.State != "resume_invalid" {
		t.Fatalf("temporário corrompido deveria ser rejeitado: %#v", ack)
	}
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("temporário corrompido não foi removido: %v", err)
	}

	ack = manager.Write(&agentv1.FileWriteChunk{
		TransferId: transferID, Path: targetPath, Offset: 0, Data: first, SizeBytes: uint64(len(payload)), Resumable: true,
	})
	if ack.State != "ok" {
		t.Fatalf("reinício após retomada inválida falhou: %s", ack.Error)
	}
	manager.Close()
	if _, err := os.Stat(tempPath); err != nil {
		t.Fatalf("temporário deveria existir antes da limpeza terminal: %v", err)
	}
	manager.Abort(&agentv1.FileTransferAbort{TransferId: transferID, Reason: "limpeza terminal", Path: targetPath})
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("limpeza terminal por caminho não removeu temporário: %v", err)
	}
}

func TestFileManagerZeroLengthTransfer(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sourcePath := filepath.Join(root, "vazio.bin")
	targetPath := filepath.Join(root, "vazio-copia.bin")
	if err := os.WriteFile(sourcePath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewFileManager()
	chunk := manager.Read(&agentv1.FileReadRequest{TransferId: "xfer_zero", Path: sourcePath, Offset: 0, MaxBytes: 1024})
	if chunk.State != "ok" || !chunk.EndOfFile || len(chunk.Data) != 0 || chunk.SizeBytes != 0 || chunk.Sha256 == "" {
		t.Fatalf("chunk vazio inválido: %#v erro=%s", chunk, chunk.Error)
	}
	ack := manager.Write(&agentv1.FileWriteChunk{TransferId: "xfer_zero", Path: targetPath, Offset: 0, Final: true, SizeBytes: 0, Sha256: chunk.Sha256})
	if ack.State != "ok" {
		t.Fatalf("escrita vazia falhou: %s", ack.Error)
	}
	info, err := os.Stat(targetPath)
	if err != nil || info.Size() != 0 {
		t.Fatalf("arquivo vazio não foi criado corretamente: info=%v err=%v", info, err)
	}
}

func TestFileManagerRejectsOverwriteAndNonEmptyDirectoryDelete(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	existing := filepath.Join(root, "existente.txt")
	if err := os.WriteFile(existing, []byte("antigo"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewFileManager()
	ack := manager.Write(&agentv1.FileWriteChunk{TransferId: "xfer_exists", Path: existing, Offset: 0, Data: []byte("novo"), Final: true, SizeBytes: 4, Sha256: "invalido"})
	if ack.State != "failed" {
		t.Fatalf("escrita sem overwrite deveria falhar: %#v", ack)
	}
	content, _ := os.ReadFile(existing)
	if string(content) != "antigo" {
		t.Fatalf("arquivo existente foi alterado indevidamente")
	}

	directory := filepath.Join(root, "pasta")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "item"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	result := manager.Operation(&agentv1.FileOperationRequest{RequestId: "file_delete", Operation: "delete", Path: directory})
	if result.State != "failed" {
		t.Fatalf("exclusão de diretório não vazio deveria falhar")
	}
}

func TestFileManagerRecursiveDeleteRemovesDirectoryTree(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	directory := filepath.Join(root, "arvore")
	nested := filepath.Join(directory, "subpasta", "profunda")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "item.txt"), []byte("conteudo"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewFileManager()
	result := manager.Operation(&agentv1.FileOperationRequest{RequestId: "file_delete_recursive", Operation: "delete", Path: directory, Recursive: true})
	if result.State != "ok" {
		t.Fatalf("exclusão recursiva falhou: %#v", result)
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Fatalf("árvore de diretório não foi removida: %v", err)
	}
}

func TestFilesystemRootPathDetection(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		for _, path := range []string{`C:\`, `C:/`} {
			if !isFilesystemRootPath(path) {
				t.Fatalf("raiz Windows não detectada: %s", path)
			}
		}
		if isFilesystemRootPath(`C:\Users`) {
			t.Fatal("diretório Windows comum foi tratado como raiz")
		}
		return
	}
	if !isFilesystemRootPath("/") {
		t.Fatal("raiz Unix não detectada")
	}
	if isFilesystemRootPath("/tmp") {
		t.Fatal("diretório Unix comum foi tratado como raiz")
	}
}

func TestFileManagerRecursiveDeleteRejectsFileAndFilesystemRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	filePath := filepath.Join(root, "arquivo.txt")
	if err := os.WriteFile(filePath, []byte("conteudo"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewFileManager()
	result := manager.Operation(&agentv1.FileOperationRequest{RequestId: "file_recursive_invalid", Operation: "delete", Path: filePath, Recursive: true})
	if result.State != "failed" {
		t.Fatalf("exclusão recursiva de arquivo deveria falhar: %#v", result)
	}
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("arquivo não deveria ter sido removido: %v", err)
	}
	if err := validateRecursiveDeleteTarget(string(filepath.Separator)); err == nil {
		t.Fatal("raiz do filesystem deveria ser rejeitada")
	}
}

func TestFileManagerAbortRemovesIncompleteTarget(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	targetPath := filepath.Join(root, "parcial.bin")
	manager := NewFileManager()
	ack := manager.Write(&agentv1.FileWriteChunk{TransferId: "xfer_abort", Path: targetPath, Offset: 0, Data: []byte("parte"), SizeBytes: 10})
	if ack.State != "ok" {
		t.Fatalf("escrita parcial falhou: %s", ack.Error)
	}
	tempPath := targetPath + ".dmctransfer-xfer_abort.tmp"
	if _, err := os.Stat(tempPath); err != nil {
		t.Fatalf("arquivo temporário deveria existir antes do aborto: %v", err)
	}
	manager.Abort(&agentv1.FileTransferAbort{TransferId: "xfer_abort", Reason: "teste"})
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("arquivo temporário não foi removido no aborto: %v", err)
	}
	if _, err := os.Stat(targetPath); !os.IsNotExist(err) {
		t.Fatalf("destino final não deveria existir: %v", err)
	}
}

func TestFileManagerRejectsHashMismatchWithoutFinalTarget(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	targetPath := filepath.Join(root, "hash.bin")
	manager := NewFileManager()
	payload := []byte("conteudo")
	ack := manager.Write(&agentv1.FileWriteChunk{
		TransferId: "xfer_bad_hash", Path: targetPath, Offset: 0, Data: payload, Final: true,
		SizeBytes: uint64(len(payload)), Sha256: hex.EncodeToString(make([]byte, sha256.Size)),
	})
	if ack.State != "failed" {
		t.Fatalf("hash inválido deveria falhar: %#v", ack)
	}
	if _, err := os.Stat(targetPath); !os.IsNotExist(err) {
		t.Fatalf("destino final não deveria existir após hash inválido: %v", err)
	}
	if _, err := os.Stat(targetPath + ".dmctransfer-xfer_bad_hash.tmp"); !os.IsNotExist(err) {
		t.Fatalf("arquivo temporário não foi removido após hash inválido: %v", err)
	}
}

func TestFileManagerOverwriteReplacesExistingTarget(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	targetPath := filepath.Join(root, "substituido.txt")
	if err := os.WriteFile(targetPath, []byte("antigo"), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := []byte("novo conteudo")
	hash := sha256.Sum256(payload)
	manager := NewFileManager()
	ack := manager.Write(&agentv1.FileWriteChunk{
		TransferId: "xfer_overwrite", Path: targetPath, Offset: 0, Data: payload, Final: true,
		SizeBytes: uint64(len(payload)), Sha256: hex.EncodeToString(hash[:]), Overwrite: true,
	})
	if ack.State != "ok" {
		t.Fatalf("substituição autorizada falhou: %s", ack.Error)
	}
	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != string(payload) {
		t.Fatalf("conteúdo substituído incorreto: %q", string(content))
	}
	if _, err := os.Stat(targetPath + ".dmctransfer-xfer_overwrite.tmp"); !os.IsNotExist(err) {
		t.Fatalf("arquivo temporário não foi removido: %v", err)
	}
}

func TestFileManagerRecursiveDeleteCancellationBeforeStart(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	directory := filepath.Join(root, "cancelada")
	if err := os.MkdirAll(filepath.Join(directory, "subpasta"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "subpasta", "item.txt"), []byte("conteudo"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewFileManager()
	manager.CancelOperation("file_delete_cancelled")
	result := manager.Operation(&agentv1.FileOperationRequest{RequestId: "file_delete_cancelled", Operation: "delete", Path: directory, Recursive: true})
	if result.State != "cancelled" {
		t.Fatalf("exclusão pré-cancelada deveria retornar cancelled: %#v", result)
	}
	if _, err := os.Stat(filepath.Join(directory, "subpasta", "item.txt")); err != nil {
		t.Fatalf("conteúdo não deveria ter sido removido após cancelamento prévio: %v", err)
	}
}

func TestFileManagerRecursiveDeleteEmitsProgress(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	directory := filepath.Join(root, "progresso")
	if err := os.MkdirAll(filepath.Join(directory, "subpasta"), 0o755); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 4; index++ {
		if err := os.WriteFile(filepath.Join(directory, "subpasta", string(rune('a'+index))+".txt"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	manager := NewFileManager()
	events := make([]*agentv1.FileOperationProgress, 0)
	result := manager.OperationWithProgress(&agentv1.FileOperationRequest{RequestId: "file_delete_progress", Operation: "delete", Path: directory, Recursive: true}, func(progress *agentv1.FileOperationProgress) {
		events = append(events, progress)
	})
	if result.State != "ok" {
		t.Fatalf("exclusão recursiva falhou: %#v", result)
	}
	if len(events) == 0 {
		t.Fatal("nenhum evento de progresso foi emitido")
	}
	last := events[len(events)-1]
	if last.EntriesProcessed != last.EntriesDiscovered || last.EntriesProcessed != 6 {
		t.Fatalf("progresso final incorreto: processed=%d discovered=%d eventos=%d", last.EntriesProcessed, last.EntriesDiscovered, len(events))
	}
}

func TestFileManagerRenameCollisionKeepsBothFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	targetPath := filepath.Join(root, "relatorio.txt")
	if err := os.WriteFile(targetPath, []byte("antigo"), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := []byte("novo")
	hash := sha256.Sum256(payload)
	manager := NewFileManager()
	ack := manager.Write(&agentv1.FileWriteChunk{
		TransferId: "xfer_rename_collision", Path: targetPath, Offset: 0, Data: payload, Final: true,
		SizeBytes: uint64(len(payload)), Sha256: hex.EncodeToString(hash[:]), CollisionStrategy: "rename",
	})
	if ack.State != "ok" {
		t.Fatalf("escrita com renomeação de colisão falhou: %s", ack.Error)
	}
	expected := filepath.Join(root, "relatorio (1).txt")
	if ack.Path != expected {
		t.Fatalf("caminho final renomeado inesperado: %q esperado %q", ack.Path, expected)
	}
	original, err := os.ReadFile(targetPath)
	if err != nil || string(original) != "antigo" {
		t.Fatalf("arquivo original não foi preservado: %q err=%v", string(original), err)
	}
	renamed, err := os.ReadFile(expected)
	if err != nil || string(renamed) != string(payload) {
		t.Fatalf("arquivo renomeado incorreto: %q err=%v", string(renamed), err)
	}
}

func TestFileManagerPreservesFileMetadata(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	targetPath := filepath.Join(root, "metadados.bin")
	payload := []byte("conteudo")
	hash := sha256.Sum256(payload)
	modifiedAt := time.Date(2024, 3, 5, 12, 30, 45, 123000000, time.UTC)
	manager := NewFileManager()
	ack := manager.Write(&agentv1.FileWriteChunk{
		TransferId: "xfer_metadata", Path: targetPath, Offset: 0, Data: payload, Final: true,
		SizeBytes: uint64(len(payload)), Sha256: hex.EncodeToString(hash[:]),
		ModifiedAtMs: modifiedAt.UnixMilli(), ModeBits: 0o640,
	})
	if ack.State != "ok" {
		t.Fatalf("escrita com metadados falhou: %s", ack.Error)
	}
	info, err := os.Stat(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.ModTime().UnixMilli() != modifiedAt.UnixMilli() {
		t.Fatalf("data de modificação não preservada: got=%d want=%d", info.ModTime().UnixMilli(), modifiedAt.UnixMilli())
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o640 {
		t.Fatalf("permissões não preservadas: got=%o want=640", info.Mode().Perm())
	}
}

func TestFileManagerReadReportsFileMetadata(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sourcePath := filepath.Join(root, "origem.bin")
	if err := os.WriteFile(sourcePath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	modifiedAt := time.Date(2023, 11, 20, 8, 0, 0, 0, time.UTC)
	if err := os.Chtimes(sourcePath, modifiedAt, modifiedAt); err != nil {
		t.Fatal(err)
	}
	manager := NewFileManager()
	chunk := manager.Read(&agentv1.FileReadRequest{TransferId: "xfer_read_metadata", Path: sourcePath, Offset: 0, MaxBytes: 16})
	if chunk.State != "ok" {
		t.Fatalf("leitura falhou: %s", chunk.Error)
	}
	if chunk.ModifiedAtMs != modifiedAt.UnixMilli() {
		t.Fatalf("data de modificação não reportada: got=%d want=%d", chunk.ModifiedAtMs, modifiedAt.UnixMilli())
	}
	if runtime.GOOS != "windows" && chunk.ModeBits != 0o600 {
		t.Fatalf("bits de permissão não reportados: got=%o want=600", chunk.ModeBits)
	}
}

func TestFileManagerRenameCollisionWithDirectory(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	targetPath := filepath.Join(root, "item")
	if err := os.Mkdir(targetPath, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("arquivo")
	hash := sha256.Sum256(payload)
	manager := NewFileManager()
	ack := manager.Write(&agentv1.FileWriteChunk{
		TransferId: "xfer_rename_directory", Path: targetPath, Offset: 0, Data: payload, Final: true,
		SizeBytes: uint64(len(payload)), Sha256: hex.EncodeToString(hash[:]), CollisionStrategy: "rename",
	})
	if ack.State != "ok" {
		t.Fatalf("renomeação quando destino é diretório falhou: %s", ack.Error)
	}
	expected := filepath.Join(root, "item (1)")
	if ack.Path != expected {
		t.Fatalf("caminho final divergente: got=%q want=%q", ack.Path, expected)
	}
	content, err := os.ReadFile(expected)
	if err != nil || string(content) != string(payload) {
		t.Fatalf("arquivo alternativo não foi criado corretamente: err=%v", err)
	}
}
