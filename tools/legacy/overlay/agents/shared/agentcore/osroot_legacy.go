package agentcore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// fileRoot substitui os.Root (introduzido no Go 1.24) no build legado Go 1.20.
// Mantém o contrato de contenção: nenhuma operação pode escapar do diretório
// base por ".." ou por links simbólicos. Diferença honesta em relação ao
// os.Root real: a checagem é resolução-antes-do-acesso (TOCTOU), enquanto o
// original restringe por descritor; em NTFS sem privilégio de criar symlinks o
// risco prático é baixo.
type fileRoot struct {
	base string
}

func openFSRoot(path string) (*fileRoot, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return nil, err
	}
	return &fileRoot{base: abs}, nil
}

var errRootEscape = errors.New("caminho fora da raiz permitida")

func withinBase(base, resolved string) bool {
	if strings.EqualFold(resolved, base) {
		return true
	}
	prefix := base + string(os.PathSeparator)
	return len(resolved) > len(prefix) && strings.EqualFold(resolved[:len(prefix)], prefix)
}

// resolve segue todos os componentes (inclusive o último) e exige que o alvo
// resolvido permaneça dentro da raiz. Para alvos inexistentes, resolve o
// diretório pai — o suficiente para impedir escape por symlink no caminho.
func (r *fileRoot) resolve(name string) (string, error) {
	if filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return "", errRootEscape
	}
	joined := filepath.Join(r.base, name)
	resolved, err := filepath.EvalSymlinks(joined)
	if err != nil {
		if os.IsNotExist(err) {
			return r.resolveNoFollow(name)
		}
		return "", err
	}
	if !withinBase(r.base, resolved) {
		return "", errRootEscape
	}
	return joined, nil
}

// resolveNoFollow não segue o último componente: Remove e Lstat operam no
// próprio link, assim como no os.Root real.
func (r *fileRoot) resolveNoFollow(name string) (string, error) {
	if filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return "", errRootEscape
	}
	joined := filepath.Join(r.base, name)
	parentResolved, err := filepath.EvalSymlinks(filepath.Dir(joined))
	if err != nil {
		return "", err
	}
	if !withinBase(r.base, parentResolved) {
		return "", errRootEscape
	}
	return joined, nil
}

func (r *fileRoot) Open(name string) (*os.File, error) {
	path, err := r.resolve(name)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (r *fileRoot) Stat(name string) (os.FileInfo, error) {
	path, err := r.resolve(name)
	if err != nil {
		return nil, err
	}
	return os.Stat(path)
}

func (r *fileRoot) Lstat(name string) (os.FileInfo, error) {
	path, err := r.resolveNoFollow(name)
	if err != nil {
		return nil, err
	}
	return os.Lstat(path)
}

func (r *fileRoot) Remove(name string) error {
	path, err := r.resolveNoFollow(name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

func (r *fileRoot) Close() error { return nil }

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
