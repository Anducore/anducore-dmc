# ADR 0005 — Injeção de input e captura como SYSTEM na sessão interativa

**Data:** 2026-12-21
**Status:** aceito

## Contexto

O desenho original do desktop remoto (0.6.0–0.6.5) spawnava os helpers de captura com o token do próprio usuário da sessão interativa, "nunca como SYSTEM", como decisão deliberada de minimização de privilégio. A validação de campo da 0.6.5 (operador em LAPTOP-077 controlando NEON pela internet) expôs duas limitações estruturais desse desenho:

1. **UIPI (User Interface Privilege Isolation):** input injetado por processo de integridade média não atravessa para processos elevados. Na prática, o operador não conseguia interagir com o Gerenciador de Tarefas (elevado por padrão para administradores) nem com qualquer aplicativo rodando como administrador — enquanto o bloco de notas respondia normalmente.
2. **Secure desktop:** o prompt do UAC e a tela de logon rodam em desktops separados e protegidos, inacessíveis a processos de usuário — nem sequer a captura de tela os alcança, impedindo logon remoto desassistido e confirmação de elevação.

Todo software de acesso remoto profissional (TeamViewer, AnyDesk, MeshCentral, DW Service) enfrenta as mesmas barreiras e as resolve da mesma forma. O estudo do código-fonte aberto do agente DW Service confirmou a técnica exata: o serviço (SYSTEM, sessão 0) duplica o próprio token, aplica `SetTokenInformation(TokenSessionId)` para retargetá-lo à sessão interativa e spawna o processo de captura/controle com `CreateProcessAsUser` — o processo nasce SYSTEM **dentro** da sessão do usuário. O thread de captura/injeção acompanha o desktop de input a cada ciclo (`OpenInputDesktop`/`SetThreadDesktop`), migrando para o secure desktop quando o UAC aparece — o que só SYSTEM tem permissão de fazer. Ctrl+Alt+Del é invocado via `WM_HOTKEY` na janela de classe `SAS window` do desktop Winlogon, nunca injetado por scancode (o Windows bloqueia injeção de SAS por design).

## Decisão

Os helpers de streaming de desktop (jpeg-tiles e h264) passam a ser spawnados preferencialmente **como SYSTEM dentro da sessão interativa**, pela técnica de token duplicado com retarget de sessão, com fallback para o token do usuário quando o retarget não for possível. A captura e a injeção acompanham o desktop de input a cada ciclo, e Ctrl+Alt+Del é exposto como comando explícito do operador via SAS window.

## Consequências

- O operador autorizado passa a controlar processos elevados, responder a prompts de UAC, operar a tela de logon e enviar Ctrl+Alt+Del — paridade funcional com os RMMs de referência.
- Não há ampliação teórica de poder: o agente já executa como SYSTEM e já aceita comandos de terminal arbitrários pelo canal autenticado com RBAC e auditoria. A mudança faz o controle remoto cumprir o que a autorização do operador já implica, em vez de criar nova capacidade.
- O risco de abuso local (usuário da sessão interagir com o processo SYSTEM do helper) é mitigado pelo ciclo de vida curto do helper (existe apenas durante sessões de streaming autorizadas e auditadas) e pela ausência de superfície de IPC exposta — os pipes são privados do processo.
- O mecanismo foi validado empiricamente antes do empacotamento: harness executado como SYSTEM comprovou processo filho nascendo como SYSTEM na sessão 1 interativa, e a falha de `SetTokenInformation` sem privilégio confirmou o requisito — este desenho não é reproduzível por processos de usuário.
- No pipeline h264 (helper Rust), o acompanhamento de desktop seguro depende de porte no código Rust e fica para a trilha seguinte; o spawn SYSTEM já beneficia o alcance de processos elevados. No pipeline jpeg-tiles (helper Go) a implementação está completa nesta release.
