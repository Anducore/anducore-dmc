# ADR 0003 — Desktop remoto com streaming MJPEG mediado pelo servidor antes do WebRTC/H.264

Data: 2026-12-20
Status: aceito

## Contexto

A especificação técnica (seção 13.2) seleciona WebRTC com H.264 como arquitetura principal do desktop remoto, com o servidor DMC atuando como endpoint de sinalização e gateway de mídia. Ao iniciar a implementação da fundação (release 0.4.x do roadmap), foram identificados os seguintes fatores:

1. **Codec H.264 em Go é um problema de licenciamento e de engenharia**: x264 é GPL (incompatível com produto proprietário), OpenH264 não possui binding Go maduro e a codificação por hardware exige APIs nativas distintas por plataforma (Media Foundation no Windows, VA-API no Linux) — a especificação já previa helpers nativos em Rust/C++ para isso, um investimento grande antes do primeiro pixel.
2. **WebRTC exige ICE/DTLS/SRTP no servidor e no agente** (pion/webrtc) além do gateway de mídia bidirecional, uma superfície de depuração complexa antes que o fluxo básico de sessão esteja validado.
3. **Na topologia real do produto, browser e agente estão normalmente atrás de NATs distintos** e toda a mídia atravessará o servidor como gateway — exatamente como um relay mediado já faria. A vantagem do WebRTC (UDP, controle de congestionamento) permanece relevante, mas não elimina o transito centralizado na primeira versão.
4. **90% do código de um desktop remoto é independente do transporte/codec**: captura por plataforma, diffing de quadros, gerenciamento de sessão, consentimento/indicação local, injeção de input, renderização no navegador, adaptação de qualidade, autorização e auditoria.
5. A experiência de campo de produtos consolidados na mesma faixa (MeshCentral) demonstra que streaming de frames JPEG com diffing por tiles sobre canal mediado é suficiente para trabalho administrativo real.

## Alternativas consideradas

1. **WebRTC/H.264 desde o início**, conforme a letra da especificação: primeira sessão visível demoraria ordens de grandeza mais, com codec nativo e gateway de mídia depurados antes de qualquer validação de fluxo, consentimento ou UX.
2. **MJPEG definitivo**, revendo a decisão WebRTC permanentemente: abandona latência menor, áudio integrado e adaptação de rede maduras do WebRTC sem evidência de campo de que são desnecessários.
3. **MJPEG mediado como primeira fatia, WebRTC/H.264 como evolução**: entrega valor em campo cedo, valida todo o pipeline de sessão com usuários reais e produz os benchmarks comparativos que a própria especificação exige antes de liberar o recurso como estável.

## Decisão

Adotar a alternativa 3, aprovada pelo usuário em 2026-12-20 junto às decisões complementares de priorização: plataformas Windows e Linux X11 com streaming fluido na primeira fatia, Wayland em modo degradado por capturas repetidas do portal XDG (2–4 fps) na mesma fatia, visualização antes de controle de input. A especificação técnica permanece com WebRTC/H.264 como arquitetura-alvo definitiva; esta ADR registra o sequenciamento, não a substituição do destino.

Consequências de desenho da primeira fatia:

- frames são diffados em tiles de 64 px no helper de captura (que executa na sessão do usuário, mesmo desenho da captura estática), codificados em JPEG e enviados pelo canal WSS/Protobuf já autenticado;
- o servidor retransmite os tiles ao navegador do operador por WebSocket binário com cookie de sessão, sem persistir nada, com descarte de frames sob backpressure e adaptação de qualidade/fps orientada pelas estatísticas do navegador;
- o navegador monta os tiles em canvas; quadros-chave periódicos garantem ressincronização;
- nenhuma imagem é gravada em disco ou banco em nenhum ponto do caminho, preservando o modelo de privacidade da captura estática;
- a migração WebRTC posterior substitui transporte e codec, reutilizando captura, sessão, consentimento, input, renderização e auditoria.

## Consequências

Positivas:

- desktop remoto utilizável em campo em uma fração do tempo, com validação real de consentimento, autorização, adaptação e UX antes do investimento WebRTC;
- benchmarks comparativos MJPEG × H.264 passam a ser medidos sobre tráfego real, atendendo ao requisito de validação da especificação com dados;
- nenhuma dependência nova de transporte: reutiliza o canal agente-servidor autenticado e o padrão de WebSocket do terminal;
- o desenho por tiles já reduz uma ordem de grandeza a banda em relação a frames completos.

Negativas e mitigações:

- banda e latência maiores que H.264 em links longos — mitigado por diffing de tiles, fps/qualidade adaptativos e pela natureza administrativa (não entretenimento) do uso;
- sem áudio nesta fatia — áudio permanece no escopo da arquitetura WebRTC final;
- CPU de codificação JPEG no dispositivo — mitigado por tiles (somente regiões alteradas são codificadas) e tetos de fps/resolução;
- o protocolo de streaming protobuf/websocket precisará conviver com o WebRTC no futuro — os contratos são versionados e os envelopes novos são aditivos.

Validação de campo obrigatória antes de considerar a fatia estável: sessões em Windows real, Linux X11 e Wayland degradado, com medição de fps efetivo, banda e latência percebida registradas nos marcos do projeto.

## Atualização 2026-12-20 — streaming Wayland por portal removido (0.4.1)

A validação de campo obrigatória prevista nesta ADR foi executada na mesma data e produziu uma reversão parcial da decisão: **o modo degradado Wayland por capturas repetidas do portal XDG foi removido do streaming contínuo**. Evidências:

- o streaming funcionou ponta a ponta (~1,5 fps reais — limite físico de ~550 ms por captura da API Screenshot, muito abaixo dos 2–4 fps estimados), mas o `xdg-desktop-portal-gnome` do Ubuntu 26.04 sofreu segfaults com core dump durante as sessões de teste;
- a causa é bug upstream conhecido (Ubuntu #2125128, correção em andamento no GNOME): o backend quebra no encerramento/cancelamento de requisições pendentes — situação estruturalmente inevitável no uso contínuo, porque toda parada de sessão no meio de uma captura, todo timeout e todo diálogo interativo não respondido deixam requisições pendentes quando o helper morre;
- derrubar um componente do desktop do usuário é inaceitável para o produto independentemente da frequência, e nenhuma higiene do lado cliente elimina o risco por completo.

Decisão revisada: a primeira fatia de streaming contínuo cobre **Windows (GDI) e Linux X11 (nativo)**. Em sessões Wayland o streaming é recusado com orientação clara até a implementação PipeWire/portal RemoteDesktop — que deixa de ser melhoria posterior e passa a ser o pré-requisito de streaming em Wayland. A captura estática ocasional por portal XDG permanece: é segura por ser ocasional, não cria o padrão de requisições pendentes e já estava validada desde a 0.2.30. O método `portal-xdg` deixa de ser aceito como método de streaming no servidor.

O restante desta ADR permanece vigente sem alterações: MJPEG/tiles como primeira fatia, visualização antes de input, WebRTC/H.264 como arquitetura-alvo.

