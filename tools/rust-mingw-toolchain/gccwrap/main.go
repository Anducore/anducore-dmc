// Wrapper gcc-driver para linking rust windows-gnu nesta máquina de build.
//
// zig cc atua como driver clang/mingw completo (CRT, compiler-rt e unwind
// embutidos e consistentes). As import libraries GNU extraídas do CRT
// mingw-w64 suprem as referências -l das DLLs de sistema que o zig não
// resolve por conta própria. Flags de runtime que o zig já provê
// internamente são filtradas para não quebrar a resolução.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// libs fornecidas pelo runtime do próprio zig cc (CRT mingw + compiler-rt +
// unwind): passá-las como -l faria o zig procurar arquivos inexistentes.
// libmingwex/libmingw32 contêm OBJETOS de runtime CRT (não são import libs
// puras) e conflitariam com o CRT que o zig cc já linka. As demais libs do
// conjunto são import libraries inócuas ou runtimes de unwind que o rustc
// exige e o -nodefaultlibs suprime no zig — resolvidas pelos -L abaixo.
var runtimeLibs = map[string]bool{
	"-lmingwex": true, "-lmingw32": true, "-lmsvcrt": true,
}

func main() {
	home, _ := os.UserHomeDir()
	zig := filepath.Join(home, `zigtool\zig-x86_64-windows-0.17.1\zig.exe`)
	mingwLib := filepath.Join(home, `mingw-crt\mingw64\lib`)

	gccLib := filepath.Join(home, `mingw-crt\mingw64\lib\gcc_64-w64-mingw32.2.0`)
	args := []string{"cc", "-target", "x86_64-windows-gnu", "-L", mingwLib, "-L", gccLib}
	for _, a := range os.Args[1:] {
		if runtimeLibs[a] {
			continue
		}
		// Os delimitadores -Bstatic/-Bdynamic do rustc fazem o zig procurar
		// DLLs dinâmicas no modo dynamic e ignorar as import libraries GNU
		// (.a). Sem eles a resolução padrão cobre ambos os formatos.
		if a == "-Wl,-Bstatic" || a == "-Wl,-Bdynamic" || a == "-Bstatic" || a == "-Bdynamic" {
			continue
		}
		// rustc usa -Bstatic/-Bdynamic para delimitar blocos; o zig entende
		// mas a alternância não é necessária com import libs — repassa mesmo
		// assim porque o driver aceita.
		args = append(args, a)
	}
	cmd := exec.Command(zig, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "gccwrap: %v\n", err)
		os.Exit(1)
	}
	_ = strings.TrimSpace("")
}
