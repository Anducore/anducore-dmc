# ADR 0006 — Geometria e seleção multi-monitor do desktop remoto Windows

Data: 2026-12-22
Status: aceito

## Contexto

O desktop remoto Windows já entrega streaming e input, mas os dois pipelines atuais tratam a tela de forma implícita e inconsistente: o backend H.264/DXGI captura historicamente a saída primária, enquanto o backend GDI/jpeg-tiles captura a área virtual completa. Nenhum dos dois expõe ao operador qual monitor está sendo visto ou controlado.

No Windows, monitores são posicionados em um desktop virtual único. O monitor primário começa em `(0,0)`, mas monitores à esquerda ou acima dele têm coordenadas negativas; resoluções e escalas de DPI podem ser diferentes por monitor. Se a captura e a injeção de input não compartilharem exatamente a mesma geometria, um clique pode cair no monitor errado, em outra janela ou em uma área que o operador não está vendo. Em um produto de administração remota, isso é um risco de segurança operacional, não apenas um defeito visual.

Também é necessário manter compatibilidade com agentes antigos. Agentes anteriores não conhecem campos novos do protocolo e não devem passar a aceitar seleção de monitor sem validação.

## Alternativas consideradas

1. **Capturar sempre o desktop virtual completo:** simples no GDI, mas ineficiente, difícil de ler em topologias grandes e não oferece isolamento visual de um monitor. Além disso, o DXGI Desktop Duplication não captura arbitrariamente a área virtual inteira; seria necessário compor várias saídas, inclusive em adaptadores diferentes.
2. **Capturar sempre apenas o monitor primário:** reduz complexidade e risco, mas não atende uma necessidade central de suporte em estações multi-monitor.
3. **Enviar coordenadas absolutas do desktop virtual a partir do console:** expõe detalhes desnecessários ao cliente e facilita erro de implementação, pois a origem e a escala do vídeo continuariam implícitas.
4. **Confiar apenas no recorte visual do navegador:** insuficiente; a proteção contra input fora da área autorizada precisa existir no agente, independentemente do comportamento do console.
5. **Compositor DXGI multi-output imediato:** seria a solução mais eficiente para “todos os monitores”, mas exige composição de texturas entre saídas/adaptadores, tratamento de rotação, recriação parcial e sincronização de dimensões. É complexo demais para a fatia inicial de correção estrutural.

## Decisão

Adotar um modelo explícito de seleção e geometria de captura:

1. **Identidade de monitor:** no Windows, o identificador operacional inicial é o nome de dispositivo GDI/DXGI, por exemplo `\\.\DISPLAY1`. Ele é opaco para o console e válido para a topologia corrente; não é uma identidade física permanente do monitor. Se a topologia mudar, a seleção precisa ser revalidada e a sessão pode falhar de forma explícita.
2. **Seleção de captura:** `primary` seleciona o monitor primário; `all` seleciona o desktop virtual completo; qualquer outro valor não vazio é tratado como identificador de monitor e precisa existir na enumeração atual do agente. Valor vazio é interpretado pelo agente novo como `primary`, estabelecendo comportamento determinístico daqui em diante.
3. **Representação no inventário:** cada display passa a carregar, quando disponíveis, nome amigável, nome de dispositivo, posição `(x,y)` no desktop virtual, largura/altura em pixels, frequência, flag de primário, estado e DPI/escala. Esses dados orientam o console, mas a validação final é sempre feita no agente no início da sessão.
4. **Captura por monitor no pipeline H.264:** o backend DXGI captura uma saída individual correspondente à seleção. Para `all`, a implementação inicial usa captura GDI da área virtual completa dentro do mesmo helper H.264. Essa opção é menos eficiente que um compositor DXGI multi-output, mas é correta, isolada e compatível com monitores em adaptadores diferentes. Um compositor DXGI multi-output pode substituí-la futuramente sem alterar o contrato.
5. **Captura no pipeline jpeg-tiles:** o helper GDI passa a recortar a região selecionada em vez de assumir sempre o desktop virtual inteiro. `all` permanece equivalente ao comportamento histórico.
6. **Coordenadas de input:** o console continua enviando frações `[0,1]` relativas ao conteúdo de vídeo entregue. O agente converte essas frações para pixels da região capturada, soma a origem virtual da região e só então converte para o espaço absoluto de `SendInput`. DPI/escala não é aplicado como fator adicional nessa conversão quando captura e input operam em pixels reais do desktop; DPI é informação de topologia e diagnóstico. O canal de cursor segue a mesma invariante: o poller usa posição física (`GetPhysicalCursorPos`) em thread com awareness por monitor, porque coordenadas virtualizadas quebrariam a comparação com a região capturada em estações com escala acima de 100%.
7. **Rejeição no agente:** frações fora de `[0,1]` são rejeitadas, nunca saturadas para a borda. O agente só injeta mouse quando existir geometria válida publicada pelo pipeline de captura. Nenhum evento de mouse pode ser traduzido por uma geometria implícita diferente da imagem entregue.
8. **Mudança de topologia:** rotação, desconexão, mudança de resolução ou reposicionamento de monitor não são reinterpretados silenciosamente. O backend deve recriar a captura e republicar a geometria; se a seleção deixar de existir, a sessão falha de forma explícita. Input permanece bloqueado enquanto não houver geometria válida.
9. **Compatibilidade:** campos novos são aditivos no protobuf. O console somente oferece seleção explícita quando o agente declarar suporte pela versão/capacidade compatível. Agentes antigos continuam com comportamento legado e não recebem uma promessa falsa de seleção.

## Consequências

Positivas:

- captura e input passam a compartilhar uma geometria explícita;
- monitores com origem negativa, resoluções diferentes e escalas distintas têm representação operacional clara;
- seleção individual reduz exposição visual de áreas não necessárias ao suporte;
- input fora da imagem entregue é rejeitado no agente;
- o contrato admite substituir o modo `all` por compositor DXGI multi-output no futuro sem quebrar servidor nem console.

Negativas e mitigações:

- o modo H.264 `all` inicialmente depende de GDI, com desempenho inferior ao DXGI; isso deve ser registrado na documentação e pode ser otimizado depois sem mudança de protocolo;
- `\\.\DISPLAYn` não identifica permanentemente o monitor físico; a validação por sessão e a falha explícita em mudança de topologia evitam interpretação errada;
- o inventário pode estar alguns minutos desatualizado; o console o usa apenas para apresentação, enquanto o agente enumera novamente no início da captura;
- monitores rotacionados exigem validação cuidadosa; qualquer caso não representado corretamente deve falhar ou recair para captura segura, nunca mapear input por suposição.
