package agentcore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

func writeScanTestFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFileManagerScanDiskAggregatesTree(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeScanTestFile(t, filepath.Join(root, "grande.bin"), 100)
	writeScanTestFile(t, filepath.Join(root, "pequeno.bin"), 10)
	writeScanTestFile(t, filepath.Join(root, "pasta", "filho.bin"), 30)
	writeScanTestFile(t, filepath.Join(root, "pasta", "interna", "neto.bin"), 20)

	manager := NewFileManager()
	events := 0
	result := manager.ScanDisk(&agentv1.FileScanRequest{
		RequestId: "scan-test", Path: root, MaxDepth: 2, MaxEntries: 1000, MaxChildren: 10,
	}, func(*agentv1.FileScanProgress) { events++ })
	if result.State != "ok" {
		t.Fatalf("varredura falhou: %#v", result)
	}
	if result.TotalSizeBytes != 160 || result.TotalFiles != 4 || result.TotalDirs != 3 {
		t.Fatalf("totais incorretos: %#v", result)
	}
	if result.Root == nil || len(result.Root.Children) == 0 {
		t.Fatalf("árvore de resultado ausente: %#v", result.Root)
	}
	if result.Truncated || result.ErrorCount != 0 {
		t.Fatalf("varredura não deveria estar truncada nem conter erros: %#v", result)
	}
	if events == 0 {
		t.Fatal("nenhum progresso emitido")
	}
	var folder *agentv1.FileScanNode
	for _, child := range result.Root.Children {
		if child.Name == "pasta" {
			folder = child
		}
	}
	if folder == nil || folder.SizeBytes != 50 || folder.FileCount != 2 {
		t.Fatalf("agregação da pasta incorreta: %#v", folder)
	}
}

func TestFileManagerScanDiskHonorsEntryLimitAndCancellation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for index := 0; index < 8; index++ {
		writeScanTestFile(t, filepath.Join(root, string(rune('a'+index))+".bin"), 5)
	}
	manager := NewFileManager()
	limited := manager.ScanDisk(&agentv1.FileScanRequest{RequestId: "scan-limit", Path: root, MaxEntries: 3}, nil)
	if limited.State != "ok" || !limited.Truncated {
		t.Fatalf("limite de entradas não foi aplicado: %#v", limited)
	}
	if limited.EntriesScanned != 3 {
		t.Fatalf("contagem de entradas no limite incorreta: %#v", limited)
	}

	manager.CancelOperation("scan-cancelled")
	cancelled := manager.ScanDisk(&agentv1.FileScanRequest{RequestId: "scan-cancelled", Path: root}, nil)
	if cancelled.State != "cancelled" {
		t.Fatalf("cancelamento pendente não foi honrado: %#v", cancelled)
	}
}

func TestFileScanViewBudgetAggregatesSmallestLeaves(t *testing.T) {
	t.Parallel()
	root := &agentv1.FileScanNode{Name: "raiz", IsDir: true, SizeBytes: 100}
	large := &agentv1.FileScanNode{Name: "grande", SizeBytes: 90, FileCount: 1}
	small := &agentv1.FileScanNode{Name: "pequeno", SizeBytes: 10, FileCount: 1}
	root.Children = []*agentv1.FileScanNode{large, small}
	enforceScanViewBudget(root, 2)
	if len(root.Children) != 1 || root.Children[0] != large {
		t.Fatalf("nó incorreto preservado no orçamento: %#v", root.Children)
	}
	if root.OtherSizeBytes != 10 || root.OtherFileCount != 1 || !root.ChildrenTruncated {
		t.Fatalf("agregação other_* incorreta: %#v", root)
	}
	if root.SizeBytes != 100 {
		t.Fatalf("total da raiz não pode mudar: %#v", root)
	}
}

func TestFileScanViewBudgetHonorsByteBudget(t *testing.T) {
	t.Parallel()
	root := &agentv1.FileScanNode{Name: "raiz", Path: "/raiz", IsDir: true, SizeBytes: 100}
	large := &agentv1.FileScanNode{Name: strings.Repeat("a", 800000), Path: "/raiz/grande", SizeBytes: 90, FileCount: 1}
	small := &agentv1.FileScanNode{Name: strings.Repeat("a", 800000), Path: "/raiz/pequeno", SizeBytes: 10, FileCount: 1}
	root.Children = []*agentv1.FileScanNode{large, small}
	enforceScanViewBudget(root, 100)
	if estimateScanTreeSize(root) > maximumFileScanViewBytes {
		t.Fatalf("orçamento de bytes da visualização não foi aplicado: %d", estimateScanTreeSize(root))
	}
	if len(root.Children) != 1 || root.Children[0] != large || root.OtherSizeBytes != 10 {
		t.Fatalf("agregação do orçamento de bytes incorreta: %#v", root)
	}
}
