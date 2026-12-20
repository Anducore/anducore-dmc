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
