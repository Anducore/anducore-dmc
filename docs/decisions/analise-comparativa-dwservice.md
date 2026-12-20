# Análise comparativa — DWService vs DMC (desktop remoto)

Data: 2026-12-20. Base: código-fonte aberto do dwagent (lib_screencapture) + medições ao vivo no OMEN (Windows 11, i7-13700HX, 24 núcleos, 1080p) com estímulo idêntico nos dois sistemas (animação contínua testufo.com em primeiro plano).

## 1. Arquitetura do DWService (fonte + observação)

| Aspecto | DWService | DMC 0.5.0 |
|---|---|---|
| Captura | DXGI Desktop Duplication (padrão Win10+); GDI só fallback. Dirty-rects e move-rects da GPU | GDI full-screen ~70ms/quadro — gargalo que limita a 5fps |
| Codec | JPEG (TurboJPEG SIMD) sobre retângulos sujos, sem pipeline de vídeo | H.264 hardware (Media Foundation) via WebRTC |
| Controle de fluxo | Fechado por frame: browser confirma cada frame com timestamp + fila de decode; agente só produz o próximo quando o cliente consumiu | Adaptação de bitrate, sem handshake por frame |
| Cursor | Canal separado a 50 Hz, independente dos frames | Composto no frame de vídeo |
| Latência de exibição | Quase zero (decodifica JPEG e desenha no canvas imediatamente) | Jitter buffer WebRTC + pipeline de decode |
| Pacing de CPU | Captura mede o próprio custo a cada 0,5s e ajusta intervalo (15–800ms) para ficar sob ~30% de CPU | Sem orçamento explícito |
| Qualidade adaptativa | JPEG desce um degrau se >40% do tempo esperando cliente; sobe se ≥8fps sustentado | Perfis fixos de bitrate |

## 2. Medições ao vivo (mesma máquina, mesmo estímulo)

### DWService — animação contínua na tela
- **Banda de saída: ~0,75–2,5 MiB/s sustentados** (amostragem direta a 5Hz: 150–500 KiB a cada 200ms)
- **Rajada inicial de sessão: ~10 MiB em 1s** (frames JPEG full-screen iniciais)
- **CPU do dwagent: picos de 2,7–4% da máquina (~65–97% de um núcleo)** durante encoding ativo
- Tela estática: ~0,1 KiB/s — produção estritamente orientada a demanda
- CPU ocioso: ~0%

### DMC 0.5.0 — animação contínua na tela
- **Banda de saída: ~37–56 KiB/s** (leitura do console, H.264 hardware, qualidade Econômica)
- **Taxa de quadros: 5fps** (limite da captura GDI)
- **CPU agente+helper: ~0,3% da máquina em média (~7% de um núcleo)** — encoding em hardware
- CPU ocioso: ~0%
- Observação metodológica: aba do console em segundo plano pode estrangular o consumo do stream no navegador (Chromium throttle), o que o mecanismo de adaptação interpreta como congestionamento — investigar como problema separado.

### Leitura comparativa
1. **DMC é 20–40× mais eficiente em banda em movimento contínuo** — a vantagem decisiva do H.264 hardware sobre JPEG por dirty-rects.
2. **A fluidez superior do DWService vem de três mecanismos independentes de codec**: captura DXGI barata em alta taxa, controle de fluxo por frame que nunca acumula lag, e cursor a 50Hz. Nenhum deles exige JPEG.
3. O preço da fluidez JPEG deles é a banda: em WAN/4G o DWService degrada drasticamente (a adaptação de qualidade/fps deles é a resposta a isso); o DMC mantém usabilidade em links ruins.

## 3. O que adotar no DMC (por prioridade)

Conforme a diretriz registrada: **ocioso = consumo mínimo; em atividade = pode consumir para entregar qualidade**. Hoje ambos os agentes já satisfazem o ocioso (~0%).

1. **DXGI Desktop Duplication** (já no roadmap — confirmado como prioridade crítica de desktop remoto): elimina o gargalo de 70ms/quadro, viabiliza 30–60fps de captura com CPU baixa e entrega dirty-rects/move-rects de graça. É o desbloqueio de todo o resto.
2. **Controle de fluxo fechado por frame**: cliente confirma consumo de cada frame (timestamp + profundidade de fila); produção adapta-se ao consumo real — nunca acumula lag em congestionamento, degrada para menos fps em vez de atraso crescente. É o mecanismo de UX mais importante do DWService e independe de codec.
3. **Cursor em canal separado a alta taxa (~50Hz)**: sensação de responsividade enorme por custo irrisório, mesmo quando os frames estão em taxa baixa.
4. **Jitter buffer mínimo no player WebRTC**: desktop remoto é interação, não playback — renderizar imediatamente ao decodificar, sem acumular buffer; avaliar impacto em redes com jitter real.
5. **Dirty-rects para economia de CPU**: com DXGI, pular encoding de regiões inalteradas; tela estática deve tender a zero de banda e CPU (histerese clara ocioso/ativo).
6. **Pacing por orçamento de CPU na captura**: medir o próprio custo e ajustar intervalo dinamicamente — implementa a diretriz de consumo em atividade sem afogar máquinas fracas.
7. **Não adotar JPEG como codec principal**: manter H.264 hardware — a eficiência de 20–40× em banda é decisiva para o cenário self-hosted/WAN do DMC. A fluidez deve vir dos mecanismos acima, não da troca de codec.

## 4. Investigações derivadas

- Verificar se o consumo do stream em abas de navegador em segundo plano é estrangulado pelo Chromium e como o mecanismo de adaptação reage (evitar falso congestionamento e pausar retomando limpo).
- Medir latência fim-a-fim (input→foton) quando houver controle de mouse/teclado, contra o DWService como referência.
