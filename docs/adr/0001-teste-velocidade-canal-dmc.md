# ADR 0001 — Teste de velocidade pelo canal autenticado agente–servidor

Data: 2026-12-15
Status: aceito

## Contexto

O Monitor de recursos precisa de um diagnóstico sob demanda para indicar se o caminho operacional entre um dispositivo e o servidor DMC comporta terminal, transferências de arquivos e a futura experiência de desktop remoto. A medição precisa ser explicitamente autorizada, limitada em tempo e volume, cancelável, auditada e não pode depender de internet externa nem enviar dados do dispositivo a terceiros.

O canal WebSocket/Protobuf já existente é compartilhado por telemetria, terminal, comandos e transferências. Ao mesmo tempo, esse compartilhamento significa que um teste de throughput pode concorrer temporariamente com operações reais se não tiver limites e confirmação rigorosos.

## Alternativas consideradas

1. **Serviço público de teste de internet:** mede principalmente o caminho até um provedor externo, não o caminho até o servidor DMC self-hosted; introduz dependência operacional, endpoints variáveis e preocupações de privacidade/telemetria.
2. **Download/upload HTTP em conexão separada:** mede um caminho HTTP paralelo, mas não necessariamente o canal WebSocket usado pelas operações; duplicaria autenticação/correlação, controle de cancelamento e tratamento de proxies.
3. **Transferência de arquivo real como benchmark:** mistura throughput de rede com leitura/escrita de disco, permissões de filesystem e risco de persistir conteúdo desnecessário.
4. **Segundo WebSocket dedicado ao teste:** poderia isolar algumas operações, mas mediria uma condição diferente da canalização operacional real e aumentaria complexidade de firewall, autenticação, concorrência e ciclo de vida nesta etapa.

## Decisão

Implementar o teste no canal WebSocket/Protobuf autenticado já existente, com mensagens `SpeedTest*` versionadas e chunks sintéticos aleatórios de 128 KiB. O servidor medeia início, direção, cancelamento, timeout, concorrência e histórico curto em memória; o agente somente conta bytes de download e transmite dados sintéticos de upload. Download é medido pelo agente receptor; upload é medido preferencialmente pelo servidor receptor, usando o relatório do agente como fallback.

O recurso é restrito a administradores, exige confirmação na interface, permite 3–15 segundos e 1–128 MiB por direção, executa no máximo um teste por dispositivo e quatro no servidor, aplica prazos/limite de mensagem no transporte, falha testes em desconexão e registra pedido, cancelamento e término em auditoria. Resultados não são persistidos em banco nem enviados ao portal comercial.

## Consequências

Positivas:

- mede o caminho e a pilha operacional realmente usados pelo DMC, sem depender de internet externa;
- reutiliza autenticação mutua, correlação, compatibilidade de versão e infraestrutura WebSocket já validadas;
- não lê nem persiste arquivos ou dados do usuário;
- limites explícitos e concorrência reduzida tornam o impacto operacional compreensível e reversível.

Negativas e mitigações:

- o resultado não representa necessariamente a capacidade total da interface nem da internet, o que é explicitado na interface, OpenAPI e documentação;
- o teste pode concorrer com terminal/transferências durante poucos segundos; confirmação, limites, exclusividade por dispositivo, pequeno limite global e cancelamento mitigam esse impacto;
- o cancelamento é cooperativo e dados já em trânsito podem chegar antes da interrupção, comportamento aceito e documentado;
- resultados são operacionais e voláteis; relatórios históricos persistentes ou agendamento exigiriam decisão separada de retenção/privacidade.
