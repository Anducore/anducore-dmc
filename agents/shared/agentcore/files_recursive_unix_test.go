//go:build !windows

package agentcore

import (
	"os"
	"path/filepath"
	"testing"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func TestFileManagerRecursiveDeleteDoesNotFollowSymlinkOutsideRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	outside := filepath.Join(root, "fora")
	directory := filepath.Join(root, "arvore")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outside, "protegido.txt")
	if err := os.WriteFile(outsideFile, []byte("protegido"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(directory, "link")); err != nil {
		t.Skipf("symlink indisponível neste ambiente: %v", err)
	}
	manager := NewFileManager()
	result := manager.Operation(&agentv1.FileOperationRequest{RequestId: "file_delete_symlink", Operation: "delete", Path: directory, Recursive: true})
	if result.State != "ok" {
		t.Fatalf("exclusão recursiva falhou: %#v", result)
	}
	content, err := os.ReadFile(outsideFile)
	if err != nil || string(content) != "protegido" {
		t.Fatalf("arquivo fora da raiz foi afetado: content=%q err=%v", content, err)
	}
}
