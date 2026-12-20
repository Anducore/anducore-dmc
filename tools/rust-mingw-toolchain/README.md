# Toolchain Rust x86_64-pc-windows-gnu (build do helper H.264)

Documentação operacional da cadeia de build do `agents/windows/stream-h264`
em Windows, validada em 2025-12-20. O contexto completo e as razões de cada
peça estão no ADR 0004 — este documento é a receita reproduzível.

## Pré-requisitos (uma vez por máquina de build)

1. **rustup** com target `x86_64-pc-windows-gnu` e componente `llvm-tools`:
   ```
   rustup target add x86_64-pc-windows-gnu
   rustup component add llvm-tools
   ```
2. **zig 0.17.1** extraído em `%USERPROFILE%\zigtool\zig-x86_64-windows-0.17.1\`
   (de https://ziglang.org/download/). Não precisa estar no PATH.
3. **CRT mingw-w64 e libgcc** extraídos de pacotes MSYS2 — somente arquivos,
   nunca executar binários deles — em `%USERPROFILE%\mingw-crt\`:
   - `mingw-w64-x86_64-crt-git` e `mingw-w64-x86_64-winpthreads-git` →
     copiar o conteúdo de `mingw64/lib` para `mingw-crt\mingw64\lib`;
   - `mingw-w64-x86_64-gcc` → copiar somente
     `mingw64/lib/gcc/x86_64-w64-mingw32/<versao>/` (libgcc) para o mesmo
     layout. Baixar os `.pkg.tar.zst` do espelho MSYS2 e extrair como arquivo
     (7z/tar). O `dlltool`/`gcc` desses pacotes **não funciona** — crash de
     memória nesta versão de Windows; usar zig em vez disso.
4. **Shims compilados** (fontes neste diretório):
   ```
   cd tools/rust-mingw-toolchain/gccwrap
   go build -o %USERPROFILE%\gccwrap\x86_64-w64-mingw32-gcc.exe .
   cd ../dlltool-shim
   go build -o %USERPROFILE%\dlltool-shim\dlltool.exe .
   ```

## Build do helper

```
set PATH=%USERPROFILE%\gccwrap;%USERPROFILE%\dlltool-shim;%USERPROFILE%\.cargo\bin;%PATH%
set RUSTFLAGS=-C linker=x86_64-w64-mingw32-gcc -C link-self-contained=no
set CARGO_TARGET_DIR=%USERPROFILE%\rust-target\stream-h264
cd agents\windows\stream-h264
cargo build --release --target x86_64-pc-windows-gnu
```

Notas importantes:

- `CARGO_TARGET_DIR` fora de diretórios sincronizados (OneDrive causa os
  error 1006 em renomeações do cargo).
- O binário resultante (`dmc-stream-h264.exe`, ~450KB) depende apenas de
  DLLs de sistema do Windows — verificar com uma inspeção de imports.
- Se a manutenção desta cadeia pesar, o ADR 0004 registra a alternativa de
  migrar para o target MSVC quando houver Build Tools disponíveis.
