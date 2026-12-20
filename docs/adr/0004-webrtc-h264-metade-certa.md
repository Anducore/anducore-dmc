# ADR 0004 — Streaming H.264 com WebRTC somente na perna servidor↔navegador

## Status

Aceito — 2026-12-20

## Contexto

A primeira fatia do desktop remoto (ADR 0003, MJPEG/tiles sobre o canal WSS) validou em campo a fundação — sessões, consentimento, relay, governança — mas confirmou o teto previsto do formato: ~5 fps efetivos e ~300 KB/frame a 1080p (~10+ Mbps em tela ativa), adequado a LAN e insuficiente como experiência definitiva. A especificação técnica sempre apontou WebRTC/H.264 como arquitetura-alvo. O usuário decidiu em 2026-12-20 atacar performance antes do controle de input, invertendo a recomendação inicial de sequenciamento, e aprovou a arquitetura de transporte após discussão documentada neste ADR.

As perguntas arquiteturais centrais eram: (1) onde o WebRTC deve existir no caminho agente→servidor→navegador; (2) como produzir H.264 sem violar licenças (x264 é GPL) nem adicionar dependências pesadas; (3) qual o escopo da primeira entrega.

## Opções consideradas para o transporte

1. **WebRTC ponta a ponta** — agente e navegador ambos falando WebRTC (pion no agente), servidor como SFU com duas pernas ICE/DTLS. Em mesma LAN, ICE estabeleceria mídia direta navegador↔dispositivo automaticamente.
2. **WebRTC somente na perna servidor↔navegador** — o agente produz bitstream H.264 e o envia pelo canal WSS/Protobuf já autenticado; o servidor repacotiza em RTP e serve WebRTC ao navegador.
3. Híbrido com ICE do agente ativável por configuração desde o primeiro desenho.

## Decisão

**Alternativa 2: WebRTC somente na perna servidor↔navegador**, com o contrato de bitstream agnóstico de transporte para preservar evolução futura. Razões:

- Em ambas as arquiteturas o servidor permanece no caminho da mídia (navegador e agente atrás de NATs distintos; o servidor é o único ponto mutuamente alcançável). A única diferença real é o transporte da perna agente→servidor.
- Agentes operam em redes corporativas onde egresso UDP é frequentemente bloqueado; TCP 443 é a saída universal. Com WebRTC no agente, grande parte dos dispositivos cairia em TURN-sobre-TCP de qualquer forma — TCP do mesmo jeito, com toda a complexidade de ICE/TURN em cima.
- TURN obrigatório seria ônus operacional permanente de toda instalação self-hosted. A opção escolhida não adiciona nenhum requisito novo de rede/firewall na perna do agente.
- O bitstream H.264 é 10–30× menor que o MJPEG (~300–800 Kbps típico), tornando o head-of-line blocking de TCP um risco pequeno no link agente→servidor, usualmente bem provisionado. A indústria valida TCP para uso administrativo: RDP é TCP por padrão e MeshCentral opera sobre websocket até hoje.
- O ganho do caminho direto em mesma LAN é marginal no deployment típico (servidor self-hosted na mesma rede — 1–3 ms de diferença) e incerto onde mais valeria (firewall de host, client isolation em Wi-Fi corporativo).
- O WebRTC na perna do navegador entrega o valor real: decode H.264 por hardware nativo, jitter buffer maduro, adaptação a perda — com o servidor sendo ponto de rede controlável (um porto UDP documentado, fallback ICE-TCP).
- Contrato agnóstico preserva a evolução para perna um WebRTC ou direta ICE se benchmarks de campo futuros apontarem gargalo no TCP — upgrade incremental, não reescrita.

## Decisões de codec e plataforma

- **Windows: Media Foundation H.264** — encoder por hardware presente no próprio Windows; a licença de patentes é coberta pela Microsoft como parte do sistema operacional. Nenhum codec é distribuído com o produto. Produtos da indústria comprovam 16–27 ms de latência a 50+ fps com captura GPU + encode hardware.
- **Linux X11/Wayland: fora do escopo desta fatia.** As opções (OpenH264 baixado da Cisco no install no modelo Firefox, VAAPI dependente de GPU/driver) serão decididas com a experiência do Windows em campo. Wayland continua dependendo de PipeWire para captura, como registrado no ADR 0003.
- **Escopo: Windows apenas**, validado no OMEN do laboratório, com benchmark comparativo MJPEG×H.264 obrigatório (requisito da especificação) antes de expandir.

## Decisão de implementação do helper

Primeira saída do Go puro no produto, já prevista na especificação: helper nativo Windows em **Rust** com `windows-rs` (bindings oficiais Microsoft), compilado para `x86_64-pc-windows-gnu` com linker self-contained — não exige MSVC nem mingw externos no build. Rust foi escolhido sobre C++ por memory-safety e tooling moderno, e sobre cgo por não quebrar a compilação cruzada dos demais binários. O helper é executável separado controlado pelo agente Go via stdin/stdout (mesmo desenho dos helpers de captura existentes), o que isola a complexidade COM/DirectX e permite iterar o agente independentemente.

## Consequências

Positivas:

- caminho de mídia de alta performance sem nenhum requisito novo de rede para agentes;
- zero distribuição de codec no Windows — sem exposição a patentes nem a downloads externos em tempo de instalação;
- pipeline validável em camadas: bitstream sintético exercita servidor+navegador antes do encoder existir;
- sinalização WebRTC reusa o canal administrativo autenticado existente.

Negativas e mitigações:

- primeira perna em TCP: em links com perda severa a latência cresce em solavancos em vez de degradar imagem — mitigado pelo bitstream pequeno e pela evolução preservada;
- toolchain Rust entra no processo de build — mitigado por target gnu self-contained e por o helper ser binário separado que não afeta o build Go existente;
- complexidade COM/Media Foundation concentrada no helper — mitigada por isolamento e por referências open-source abundantes;
- MJPEG/tiles permanece como fallback universal e como caminho Linux até a fatia seguinte — nada é removido.

## Referências

- ADR 0003 — primeira fatia MJPEG e fundamentos do sequenciamento.
- Especificação técnica, seção 13 — desktop remoto, arquitetura-alvo WebRTC/H.264.
- NuviraHub engineering notes (2026) — latências reais de Desktop Duplication + MF hardware encode em produção.
- OpenH264 Binary License/FAQ — condições de cobertura de patentes Cisco (modelo de download no install).

## Toolchain de build do helper Rust (validada em 2025-12-20)

A compilação `x86_64-pc-windows-gnu` em Windows exigiu uma cadeia não trivial,
registrada aqui porque cada peça foi conquistada a pulso:

1. **rustup** com target `x86_64-pc-windows-gnu` e componente `llvm-tools`.
2. **dlltool quebrado**: os binários mingw do binutils MSYS2 (2.46 e 2.47)
   sofrem segfault nesta máquina em qualquer operação real — incompatibilidade
   de baixo nível com Windows 11 atual. A saída foi `zig dlltool` (zig 0.17.1,
   implementação LLVM), invocado por um shim `dlltool.exe` escrito em Go que
   repassa os argumentos verbatim (`~/dlltool-shim/`).
3. **lld-link não substitui dlltool**: import libraries geradas em formato
   MSVC fazem o rust-lld em modo GNU derivar o nome da DLL do nome do arquivo
   (`ole32.dll_imports.dll`), quebrando o binário final.
4. **Linker**: rust-lld direto falha pela ausência de CRT coerente
   (componente rust-mingw foi descontinuado no Rust 1.100); misturar crt2.o do
   rustc com libs MSYS2 produzia STATUS_STACK_OVERFLOW no startup. A solução
   foi `zig cc -target x86_64-windows-gnu` como driver gcc completo (CRT,
   compiler-rt e unwind internos consistentes), através do wrapper
   `~/gccwrap/x86_64-w64-mingw32-gcc.exe`, que:
   - injeta `-L` das import libraries GNU extraídas dos pacotes MSYS2
     `mingw-w64-x86_64-crt-git` e `winpthreads` (arquivos `.a` em
     `~/mingw-crt/mingw64/lib`) e do `libgcc` extraído do pacote gcc;
   - filtra `-lmingwex`/`-lmingw32`/`-lmsvcrt` (objetos de CRT que conflitam
     com o runtime interno do zig);
   - remove `-Bstatic`/`-Bdynamic` (no modo dynamic o zig procura DLLs e
     ignora import libraries `.a`).
5. Comando de build efetivo:

   ```
   PATH="~/gccwrap:~/dlltool-shim:~/.cargo/bin:$PATH"    RUSTFLAGS="-C linker=x86_64-w64-mingw32-gcc -C link-self-contained=no"    CARGO_TARGET_DIR=~/rust-target/stream-h264    cargo build --release --target x86_64-pc-windows-gnu
   ```

6. O binário resultante (~450KB) não tem dependências além de DLLs de sistema.

Reavaliação honesta da decisão gnu-vs-msvc: a premissa "gnu é self-contained"
não se confirmou no Rust atual — a cadeia acima é mais frágil que instalar o
MSVC Build Tools. Se a manutenção pesar, migrar para MSVC quando houver
toolchain disponível é revisão legítima deste ADR.


## Resultados de campo (2026-12-20, fechamento da 0.5.0)

A decisão foi validada ponta a ponta em campo, em duas máquinas heterogêneas:

- **SURFACE11** (validação local): cadeia completa operando no navegador —
  helper Media Foundation → bitstream WSS autenticado → relay RTP →
  RTCPeerConnection → `<video>` com decode por hardware, 1620×1080 a ~50 KiB/s.
- **OMEN** (hardware NVIDIA, pela LAN): desktop real fluindo com vídeo do
  YouTube em movimento — 1920×1080 a 5fps plenos e ~30 KiB/s sustentados sob
  conteúdo ativo contínuo, contra ~10+ Mbps do MJPEG no mesmo hardware na
  0.4.x: **redução de ~30× de banda em cenário real**, confirmando a premissa
  central do ADR de que codec era a alavanca dominante.

Observações registradas:

1. A captura GDI (~70ms/quadro em BitBlt) é o teto de taxa do pipeline
   (~5-15fps), não o transporte nem o encode (2-3ms/quadro na Media
   Foundation). DXGI Desktop Duplication permanece no roadmap como evolução
   posterior às funcionalidades principais do desktop remoto — decisão
   deliberada de escopo, não bloqueio técnico.
2. O transporte da primeira perna (WSS/TCP autenticado) se mostrou suficiente
   para os bitrates de H.264 — a latência adicional de TCP não se manifestou
   como problema visível nas validações em LAN. A avaliação de WebRTC
   agente→servidor permanece desnecessária até evidência de campo contrária.
3. O isolamento por helper com credenciais de sessão funcionou como projetado;
   a única correção exigida foi o fallback de spawn direto quando o agente já
   executa na sessão interativa (modo foreground de diagnóstico).
