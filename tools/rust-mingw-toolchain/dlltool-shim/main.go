// Shim de dlltool para o pipeline rust windows-gnu nesta máquina de build:
// repassa a invocação verbatim para `zig dlltool` (implementação LLVM), que
// gera import libraries no formato GNU/COFF correto. Motivo: os binários
// mingw do binutils (dlltool) sofrem crash de memória nesta máquina, e a
// conversão por lld-link produz formato MSVC incompatível com o modo GNU do
// rust-lld (o nome da DLL é derivado do arquivo, quebrando as referências).
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	home, _ := os.UserHomeDir()
	zig := filepath.Join(home, `zigtool\zig-x86_64-windows-0.17.1\zig.exe`)
	args := append([]string{"dlltool"}, os.Args[1:]...)
	cmd := exec.Command(zig, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "dlltool-shim: zig dlltool falhou: %v\n", err)
		os.Exit(1)
	}
}
