# ADR 0008 — Transição para código aberto sob AGPL-3.0

Data: 2026-12-30
Status: aceito

## Contexto

O DMC foi concebido como software proprietário e fechado, com ativação online obrigatória no portal comercial, franquia gratuita de 5 dispositivos e assinaturas pagas via Paddle. No fechamento do beta fechado — sem clientes pagantes e com no máximo 5 instalações ativas — o modelo foi reavaliado:

- um agente de gerenciamento remoto executando como SYSTEM/root é a maior objeção de confiança do segmento; código fechado de fornecedor desconhecido praticamente inviabiliza adoção orgânica;
- os concorrentes diretos do nicho self-hosted (MeshCentral, TacticalRMM, RustDesk) são todos open source e gratuitos;
- a obrigação de telefonar para casa a cada 24h e o portal comercial inteiro eram custo operacional contínuo (VPS, Paddle, Postmark, Ansible, DR) sem receita correspondente.

O histórico do repositório também expunha valores operacionais sensíveis (IPs de VPS e de laboratório, caminhos de chaves SSH, token sandbox do Paddle) e o diretório `infra/` descrevia a topologia completa da VPS de produção — incompatíveis com a abertura pública do histórico.

## Alternativas consideradas

1. **Manter proprietário**: preserva o trabalho do portal e do licenciamento, mas mantém a barreira de confiança e o custo operacional sem receita.
2. **Source-available (BSL/FSL)**: código auditável sem fork comercial livre; resolve confiança, mas perde o rótulo OSI-open e parte do público.
3. **MIT/Apache-2.0**: maximiza adoção, mas permite clone hospedado fechado e enfraquece dual-licensing futuro.
4. **AGPL-3.0**: OSI-approved, protege contra uso como serviço por fork fechado e preserva a opção de licença comercial dual para quem não quiser cumprir copyleft — enquanto para o caso de uso self-hosted interno é efetivamente grátis e ilimitado.

## Decisão

1. **Licença AGPL-3.0** para todo o repositório, com DCO (`Signed-off-by`) como termo de contribuição e política de marca separando código (livre) da marca Anducore (reservada).
2. **Licenciamento comercial vira opt-in desligado por padrão**: a configuração `licensing.enabled=false` desativa ativação, renovação e o portão de aprovação por capacidade; o código permanece intacto para eventual serviço futuro.
3. **Portal comercial descomissionado**: verificação de atualizações do servidor migra para um manifesto estático assinado publicado no GitHub Pages (`update_manifest_url`), com artefatos em GitHub Releases; a credencial de instalação deixa de ser exigida. O código do portal permanece público sob AGPL, mas não implantado.
4. **Sanitização do histórico**: `infra/` movido para repositório privado separado e removido de todo o histórico via `git filter-repo`, junto com a substituição dos literais sensíveis, antes da abertura pública.
5. **Fluxo de transição das instalações ativas**: a versão de transição é publicada nos dois canais (portal legado e GitHub); ao atualizar, o servidor passa a consultar apenas o manifesto estático; o portal é desligado quando os logs mostrarem zero consultas.
6. **Domínio `anducore.com` preservado**: torna-se site institucional com catálogo de produtos Anducore; `portal.anducore.com` é aposentado junto com a VPS.

## Consequências

Positivas:

- elimina a objeção de confiança de um agente fechado com privilégios máximos;
- elimina o custo e a superfície operacional do portal (VPS, billing, e-mails, DR);
- instalações passam a funcionar sem qualquer dependência externa além do manifesto de updates opcional;
- cada instalação OSS verifica atualizações com a mesma assinatura Ed25519 e verificação de integridade de antes — o transporte deixa de precisar ser confiável.

Negativas e aceites:

- reescrita do histórico invalida clones e forks existentes (não havia público externo);
- instalações que não atualizarem antes do desligamento do portal perdem renovação de licença — mitigado pelo volume baixo (≤5) e contato direto;
- receita direta por licença deixa de existir; monetização futura depende de serviços/suporte ou licença comercial dual (preservada pelo copyright concentrado);
- contribuições externas sob DCO não transferem copyright — revenda de licenças comerciais cobriria apenas código próprio.
