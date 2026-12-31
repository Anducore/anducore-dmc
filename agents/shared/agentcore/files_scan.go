package agentcore

import (
	"container/heap"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

const (
	defaultFileScanDepth     = 3
	maximumFileScanDepth     = 5
	defaultFileScanEntries   = 100000
	maximumFileScanEntries   = 250000
	defaultFileScanChildren  = 24
	maximumFileScanChildren  = 48
	maximumFileScanViewNodes = 2000
	maximumFileScanViewBytes = 1536 * 1024
	fileScanProgressEntries  = 32
	fileScanPaceEntries      = 128
)

var errFileScanCancelled = errors.New("varredura de uso de disco cancelada pelo administrador")

type fileScanLimits struct {
	depth     int
	entries   uint64
	children  int
	viewNodes int
}

type fileScanContext struct {
	request        *agentv1.FileScanRequest
	state          *cancellableOperationState
	limits         fileScanLimits
	entriesScanned uint64
	bytesScanned   uint64
	errorCount     uint64
	truncated      bool
	stop           bool
	lastProgress   time.Time
	emitProgress   func(*agentv1.FileScanProgress)
}

func normalizeFileScanLimits(request *agentv1.FileScanRequest) fileScanLimits {
	depth := int(request.GetMaxDepth())
	if depth <= 0 {
		depth = defaultFileScanDepth
	}
	if depth > maximumFileScanDepth {
		depth = maximumFileScanDepth
	}
	entries := uint64(request.GetMaxEntries())
	if entries == 0 {
		entries = defaultFileScanEntries
	}
	if entries > maximumFileScanEntries {
		entries = maximumFileScanEntries
	}
	children := int(request.GetMaxChildren())
	if children <= 0 {
		children = defaultFileScanChildren
	}
	if children > maximumFileScanChildren {
		children = maximumFileScanChildren
	}
	if children < 4 {
		children = 4
	}
	return fileScanLimits{depth: depth, entries: entries, children: children, viewNodes: maximumFileScanViewNodes}
}

func scanUint64Add(left, right uint64) uint64 {
	if right > ^uint64(0)-left {
		return ^uint64(0)
	}
	return left + right
}

func (ctx *fileScanContext) cancelled() bool {
	return fileOperationIsCancelled(ctx.state)
}

func (ctx *fileScanContext) progress(currentPath string, force bool) {
	if ctx.emitProgress == nil {
		return
	}
	now := time.Now()
	if !force && !ctx.lastProgress.IsZero() && now.Sub(ctx.lastProgress) < 200*time.Millisecond {
		return
	}
	ctx.lastProgress = now
	ctx.emitProgress(&agentv1.FileScanProgress{
		RequestId: ctx.request.GetRequestId(), Path: ctx.request.GetPath(), CurrentPath: currentPath,
		EntriesScanned: ctx.entriesScanned, BytesScanned: ctx.bytesScanned, ErrorCount: ctx.errorCount,
		TimestampMs: now.UnixMilli(),
	})
}

func (ctx *fileScanContext) pace() {
	if ctx.entriesScanned%fileScanPaceEntries == 0 {
		time.Sleep(2 * time.Millisecond)
	}
}

func (ctx *fileScanContext) recordError(node *agentv1.FileScanNode) {
	ctx.errorCount++
	node.ErrorCount++
}

func aggregateScanChild(node, child *agentv1.FileScanNode) {
	node.SizeBytes = scanUint64Add(node.SizeBytes, child.SizeBytes)
	node.FileCount = scanUint64Add(node.FileCount, child.FileCount)
	node.DirCount = scanUint64Add(node.DirCount, child.DirCount)
	node.ErrorCount = scanUint64Add(node.ErrorCount, child.ErrorCount)
}

func aggregateScanChildAsOther(node, child *agentv1.FileScanNode) {
	node.OtherSizeBytes = scanUint64Add(node.OtherSizeBytes, child.SizeBytes)
	node.OtherFileCount = scanUint64Add(node.OtherFileCount, child.FileCount)
	node.OtherDirCount = scanUint64Add(node.OtherDirCount, child.DirCount)
	node.OtherErrorCount = scanUint64Add(node.OtherErrorCount, child.ErrorCount)
	node.ChildrenTruncated = true
}

func sortScanChildren(children []*agentv1.FileScanNode) {
	sort.Slice(children, func(i, j int) bool {
		if children[i].SizeBytes != children[j].SizeBytes {
			return children[i].SizeBytes > children[j].SizeBytes
		}
		return children[i].Name < children[j].Name
	})
}

// collectVisibleScanChild mantém somente os maiores filhos já conhecidos. O
// filho rejeitado é retornado para ser agregado em other_* imediatamente,
// evitando reter uma árvore inteira em memória em pastas com muitas entradas.
func collectVisibleScanChild(children []*agentv1.FileScanNode, child *agentv1.FileScanNode, capacity int) ([]*agentv1.FileScanNode, *agentv1.FileScanNode) {
	if len(children) < capacity {
		return append(children, child), nil
	}
	smallest := 0
	for index := range children {
		if children[index].SizeBytes < children[smallest].SizeBytes ||
			(children[index].SizeBytes == children[smallest].SizeBytes && children[index].Name > children[smallest].Name) {
			smallest = index
		}
	}
	if child.SizeBytes < children[smallest].SizeBytes ||
		(child.SizeBytes == children[smallest].SizeBytes && child.Name > children[smallest].Name) {
		return children, child
	}
	rejected := children[smallest]
	children[smallest] = child
	return children, rejected
}

func finalizeScanChildren(node *agentv1.FileScanNode, depth int, ctx *fileScanContext) {
	if len(node.Children) == 0 {
		if ctx.stop {
			node.ChildrenTruncated = true
		}
		return
	}
	sortScanChildren(node.Children)
	keep := len(node.Children)
	if depth >= ctx.limits.depth {
		keep = 0
	} else if keep > ctx.limits.children {
		keep = ctx.limits.children
	}
	for _, omitted := range node.Children[keep:] {
		aggregateScanChildAsOther(node, omitted)
	}
	node.Children = node.Children[:keep]
	if ctx.stop {
		node.ChildrenTruncated = true
	}
}

func scanFileNode(path, name string, size uint64) *agentv1.FileScanNode {
	return &agentv1.FileScanNode{
		Path: path, Name: name, IsDir: false, SizeBytes: size, FileCount: 1,
	}
}

func scanDirectoryNode(root *os.Root, relativePath, displayPath, name string, depth int, ctx *fileScanContext) *agentv1.FileScanNode {
	node := &agentv1.FileScanNode{Path: displayPath, Name: name, IsDir: true, DirCount: 1}
	visibleChildren := make([]*agentv1.FileScanNode, 0, ctx.limits.children)
	if ctx.cancelled() || ctx.stop {
		return node
	}
	directory, err := root.Open(relativePath)
	if err != nil {
		ctx.recordError(node)
		return node
	}
	names, readErr := directory.Readdirnames(-1)
	closeErr := directory.Close()
	if readErr != nil {
		ctx.recordError(node)
	}
	if closeErr != nil {
		ctx.recordError(node)
	}
	sort.Strings(names)

	for _, childName := range names {
		if ctx.cancelled() || ctx.stop {
			break
		}
		if ctx.entriesScanned >= ctx.limits.entries {
			ctx.truncated = true
			ctx.stop = true
			break
		}
		childRelative := filepath.Join(relativePath, childName)
		childDisplay := filepath.Join(displayPath, childName)
		info, err := root.Lstat(childRelative)
		ctx.entriesScanned++
		if ctx.entriesScanned%fileScanProgressEntries == 0 {
			ctx.progress(childDisplay, false)
		}
		ctx.pace()
		if err != nil {
			ctx.recordError(node)
			continue
		}
		var child *agentv1.FileScanNode
		if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			child = scanDirectoryNode(root, childRelative, childDisplay, childName, depth+1, ctx)
		} else {
			size := uint64(0)
			if info.Size() > 0 {
				size = uint64(info.Size())
			}
			ctx.bytesScanned = scanUint64Add(ctx.bytesScanned, size)
			child = scanFileNode(childDisplay, childName, size)
		}
		aggregateScanChild(node, child)
		var rejected *agentv1.FileScanNode
		visibleChildren, rejected = collectVisibleScanChild(visibleChildren, child, ctx.limits.children)
		if rejected != nil {
			aggregateScanChildAsOther(node, rejected)
		}
	}
	node.Children = visibleChildren
	finalizeScanChildren(node, depth, ctx)
	return node
}

func countScanViewNodes(node *agentv1.FileScanNode) int {
	if node == nil {
		return 0
	}
	count := 1
	for _, child := range node.Children {
		count += countScanViewNodes(child)
	}
	return count
}

func estimateScanNodeSelfSize(node *agentv1.FileScanNode) int {
	// O protobuf adiciona tags, varints e campos agregados. O preenchimento fixo
	// evita depender do tamanho exato da serialização e cobre os campos other_*.
	return 160 + len(node.Path) + len(node.Name)
}

func estimateScanTreeSize(node *agentv1.FileScanNode) int {
	if node == nil {
		return 0
	}
	size := estimateScanNodeSelfSize(node)
	for _, child := range node.Children {
		size += estimateScanTreeSize(child)
	}
	return size
}

type scanLeafItem struct {
	node   *agentv1.FileScanNode
	parent *agentv1.FileScanNode
	size   uint64
	index  int
}

type scanLeafHeap []scanLeafItem

func (items scanLeafHeap) Len() int { return len(items) }
func (items scanLeafHeap) Less(i, j int) bool {
	if items[i].size != items[j].size {
		return items[i].size < items[j].size
	}
	return items[i].node.Path < items[j].node.Path
}
func (items scanLeafHeap) Swap(i, j int) {
	items[i], items[j] = items[j], items[i]
	items[i].index = i
	items[j].index = j
}
func (items *scanLeafHeap) Push(value any) {
	item := value.(scanLeafItem)
	item.index = len(*items)
	*items = append(*items, item)
}
func (items *scanLeafHeap) Pop() any {
	old := *items
	last := len(old) - 1
	item := old[last]
	*items = old[:last]
	return item
}

func pushScanLeaves(items *scanLeafHeap, node, parent *agentv1.FileScanNode) {
	for _, child := range node.Children {
		if len(child.Children) == 0 {
			heap.Push(items, scanLeafItem{node: child, parent: node, size: child.SizeBytes})
			continue
		}
		pushScanLeaves(items, child, node)
	}
}

func removeScanChild(parent, target *agentv1.FileScanNode) bool {
	for index, child := range parent.Children {
		if child == target {
			copy(parent.Children[index:], parent.Children[index+1:])
			parent.Children[len(parent.Children)-1] = nil
			parent.Children = parent.Children[:len(parent.Children)-1]
			return true
		}
	}
	return false
}

// enforceScanViewBudget remove primeiro os menores nós folha, agregando seus
// totais no pai, até que a resposta caiba no orçamento de visualização. A raiz
// nunca é removida; assim os totais dela permanecem corretos mesmo quando o
// recorte visual é reduzido.
func enforceScanViewBudget(root *agentv1.FileScanNode, budget int) {
	if root == nil || budget < 1 {
		return
	}
	count := countScanViewNodes(root)
	estimatedBytes := estimateScanTreeSize(root)
	if count <= budget && estimatedBytes <= maximumFileScanViewBytes {
		return
	}
	items := &scanLeafHeap{}
	heap.Init(items)
	pushScanLeaves(items, root, nil)
	removed := map[*agentv1.FileScanNode]bool{}
	for (count > budget || estimatedBytes > maximumFileScanViewBytes) && items.Len() > 0 {
		item := heap.Pop(items).(scanLeafItem)
		if removed[item.node] || item.parent == nil {
			continue
		}
		if !removeScanChild(item.parent, item.node) {
			continue
		}
		removed[item.node] = true
		aggregateScanChildAsOther(item.parent, item.node)
		count--
		estimatedBytes -= estimateScanNodeSelfSize(item.node)
		if item.parent != root && len(item.parent.Children) == 0 && !removed[item.parent] {
			if parent := findScanNodeParent(root, item.parent, nil); parent != nil {
				heap.Push(items, scanLeafItem{node: item.parent, parent: parent, size: item.parent.SizeBytes})
			}
		}
	}
}

func findScanNodeParent(node, target, parent *agentv1.FileScanNode) *agentv1.FileScanNode {
	if node == target {
		return parent
	}
	for _, child := range node.Children {
		if found := findScanNodeParent(child, target, node); found != nil {
			return found
		}
	}
	return nil
}

// ScanDisk executa uma varredura sequencial de metadados de uso de disco. Ela
// nunca lê conteúdo de arquivos e não segue symlinks; erros de permissão são
// agregados para que o operador entenda que os totais podem estar subestimados.
func (m *FileManager) ScanDisk(request *agentv1.FileScanRequest, emitProgress func(*agentv1.FileScanProgress)) *agentv1.FileScanResult {
	result := &agentv1.FileScanResult{RequestId: request.GetRequestId(), State: "failed"}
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
		result.Error = "a varredura de uso de disco exige um diretório"
		return result
	}
	state, err := m.registerCancellableOperation(request.GetRequestId())
	if err != nil {
		result.Error = err.Error()
		return result
	}
	defer m.unregisterCancellableOperation(request.GetRequestId())

	root, err := os.OpenRoot(path)
	if err != nil {
		result.Error = fileError("não foi possível abrir a raiz da varredura", err)
		return result
	}
	ctx := &fileScanContext{
		request: request, state: state, limits: normalizeFileScanLimits(request),
		entriesScanned: 1, emitProgress: emitProgress,
	}
	ctx.progress(path, true)
	name := filepath.Base(path)
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = path
	}
	scanned := scanDirectoryNode(root, ".", path, name, 0, ctx)
	closeErr := root.Close()
	if closeErr != nil && !ctx.cancelled() {
		ctx.errorCount++
		scanned.ErrorCount++
	}
	ctx.progress(path, true)
	if ctx.cancelled() {
		result.State = "cancelled"
		result.Error = errFileScanCancelled.Error()
		result.EntriesScanned = ctx.entriesScanned
		result.ErrorCount = ctx.errorCount
		result.Truncated = true
		return result
	}

	enforceScanViewBudget(scanned, ctx.limits.viewNodes)
	result.State = "ok"
	result.TotalSizeBytes = scanned.SizeBytes
	result.TotalFiles = scanned.FileCount
	result.TotalDirs = scanned.DirCount
	result.EntriesScanned = ctx.entriesScanned
	result.ErrorCount = ctx.errorCount
	result.Truncated = ctx.truncated
	result.Root = scanned
	return result
}
