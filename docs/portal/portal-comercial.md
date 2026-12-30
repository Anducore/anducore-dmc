# PORTAL COMERCIAL E SERVIÇO DE LICENCIAMENTO
**Versão 0.6 — Baseline técnica/comercial para revisão e aprovação**

> **Status: documento histórico (era proprietária).** O portal comercial foi descomissionado como serviço pelo ADR `docs/adr/0008-transicao-para-codigo-aberto-agpl.md` (2026-12-30): atualizações migraram para GitHub Releases + manifesto estático em GitHub Pages, suporte para Issues/Discussions, e `anducore.com` tornou-se site institucional. O código `apps/portal-api`/`apps/portal-web` permanece no repositório sob AGPL-3.0 como referência e eventual base de serviço futuro. O conteúdo abaixo descreve o sistema como ele existiu; nada aqui é requisito do modelo vigente.

Este documento define o site comercial oficial em **www.anducore.com**, a conta do cliente, aquisição de licenças, integração com pagamentos e os serviços de ativação/licenciamento usados pelos servidores self-hosted do DMC.

Na implementação operacional atual, `https://portal.anducore.com` é o host canônico da aplicação e dos links emitidos pelo sistema; `anducore.com` e `www.anducore.com` apontam para a mesma infraestrutura e redirecionam permanentemente para o host canônico.

---

## 1. Objetivo

O portal comercial do **Anducore DMC**, hospedado em **www.anducore.com**, será o ponto central para:

- cadastro e autenticação de clientes;
- ativação de instalações self-hosted;
- concessão da licença gratuita;
- compra e gerenciamento de licenças adicionais;
- gerenciamento de assinaturas;
- pagamentos, cobranças e faturas;
- migração e revogação de servidores;
- suporte comercial básico.

O portal não deverá acessar nem armazenar dados operacionais dos dispositivos administrados pelos clientes.

**Nomenclatura:** o nome comercial completo exibido no portal será **Anducore DMC**. A marca **Anducore** ficará restrita ao nome comercial completo do produto e à identidade do site **www.anducore.com**. Áreas técnicas, telas operacionais, documentação interna e identificadores do produto devem usar **DMC** ou **Device Management Center**.

O portal também terá sessões destinadas a reportar atualizações de versão do software com as alterações implementadas, uma sessão para que os usuários possam se informar sobre as novidades e melhorias. Todas as novas versões devem ser adicionadas ao conteúdo da página pública de evolução do produto (`#/evolucao`), inclusive versões menores e correções relevantes.
O portal também terá uma área de contato para que os usuários possam entrar em contato com a equipe de suporte.
O portal também deve ter uma página com a política de segurança dos dados, incluindo menções a LGPD e outros regulamentos aplicáveis.
O portal deve ter uma página com os termos de uso e condições de serviço.
A página inicial do portal deve conter informações sobre o Anducore DMC, seus benefícios e como funciona.

### 1.1 Estrutura pública e área do cliente

A estrutura de navegação do portal deve separar claramente vitrine comercial, autenticação e operações autenticadas. Na implementação em hash routing, a estrutura de referência é:

- páginas públicas: `#/` para homepage, `#/seguranca` para segurança/LGPD, `#/evolucao` para evolução do produto, `#/suporte` para suporte e envio de Bug Report/Feature Request, `#/contrato` para o EULA/termos vigentes e histórico contratual, `#/sobre` para apresentação institucional, `#/ajuda` para instruções e manuais, e `#/planos` para planos/preços;
- autenticação: `#/entrar`, `#/criar-conta`, `#/solicitar-recuperacao`, `#/recuperar-senha` e `#/confirmar-email`;
- área autenticada: `#/conta` para visão geral, `#/conta/codigos` para códigos de ativação, `#/conta/instalacoes` para instalações e `#/conta/downloads` para artefatos do produto;
- compatibilidade temporária: `#/codigos` e `#/instalacoes` podem ser canonicalizados para as rotas equivalentes sob `#/conta`.

A vitrine pública deve usar identidade visual comercial clara, com ciano e branco como base. A área autenticada pode manter um console operacional mais denso, mas deve oferecer seleção de aparência claro/escuro/sistema com preferência persistente. Novos recursos devem nascer já dentro dessa separação, evitando misturar conteúdo institucional, autenticação e operação da conta.

O portal deve ser multi-idioma. A detecção inicial usará as preferências expostas pelo navegador (`Accept-Language`/`navigator.language`), com inglês como fallback quando não houver tradução; essa é apenas uma aproximação do idioma do computador, pois o navegador não expõe confiavelmente o idioma do sistema operacional. Visitantes não autenticados devem poder trocar o idioma na interface pública, com preferência persistida localmente. Usuários autenticados devem ter seleção de idioma nas configurações da conta, e essa preferência deve prevalecer em qualquer navegador e orientar também e-mails transacionais quando houver tradução disponível.

**Estado de implementação:** o portal é bilíngue pt-BR/en de ponta a ponta para o cliente. O site público (vitrine, ajuda, planos, evolução e a página contratual) e a área autenticada `#/conta` usam o mesmo mecanismo do admin-web (`t()` + dicionário `translations-en.ts` indexado pela string pt-BR). O idioma inicial de visitantes vem de `localStorage` → `navigator.language`; na conta autenticada, a preferência persiste no servidor (`preferred_language`, `PUT /api/v1/accounts/me/language`) e prevalece em qualquer navegador — o carregamento da sessão sincroniza a interface e o seletor da barra lateral grava de volta na conta. Todos os e-mails transacionais são renderizados por templates bilíngues escolhidos pelo idioma da conta. `pt-BR` permanece o idioma juridicamente prevalente e o padrão; o painel interno `#/admin`, ferramenta da operação Anducore, segue em pt-BR. A confirmação textual de revogação/migração (`REVOGAR`/`MIGRAR`) é parte do protocolo de segurança do backend e permanece em português. As notas de versão da página `/evolucao` são conteúdo editorial bilíngue estruturado em `apps/portal-web/src/pages/changelog-data.ts` (pt+en por entrada, obrigatório por tipo) — novas versões entram já traduzidas na mesma edição. Pendente: a tradução do próprio EULA (acompanha a revisão jurídica da minuta).

As páginas públicas já possuem conteúdo editorial MVP em português, escrito para ser comercialmente apresentável sem inventar disponibilidade futura: capacidades implementadas são separadas de roadmap e limitações da fase de validação são explícitas. O catálogo comercial Beta implementado usa os preços internos definidos neste documento, mas a operação pública continua dependente da aprovação/configuração da conta Paddle e da revisão jurídica/contratual final. Novas versões devem preservar esse padrão de transparência.

O EULA da fase Beta deverá ter página pública própria com texto integral vigente, identificador de versão contratual, data de vigência e histórico imutável de versões anteriores. Os links exibidos por instaladores e pelo aviso de atualização do servidor devem apontar para a versão contratual exata associada àquele artefato, não apenas para uma página mutável de “termos atuais”. Quando houver tradução, o texto juridicamente prevalente deve ser identificado conforme orientação jurídica.

**Estado de implementação:** a cadeia completa de versionamento contratual está implementada. A fonte de verdade é `contracts/legal/` (índice + documentos estruturados imutáveis embutidos no portal-api), servida por `GET /api/v1/contracts/eula` e `GET /api/v1/contracts/eula/versions/{versão}` e exibida em `#/contrato`/`#/contrato/v/{versão}`. O manifesto de artefatos carrega `contract_version` por artefato (carimbado pela exportação a partir do `current` do índice, com recusa de versões em `draft`) e as respostas de catálogo/atualização expõem `contract_version` + `contract_url` imutável. O servidor DMC persiste a versão contratual aceita — inicialmente a embutida no instalador via `-X main.contractVersion` — e, quando a atualização disponível traz versão contratual nova, exige o aceite confirmado pelo console (aviso com link imutável, validado contra o portal configurado, auditado em `server.contract_version_accepted`) antes de aplicar. O MSI do servidor exibe o EULA integral renderizado do documento contratual na tela de aceite e os DEBs do servidor empacotam o documento em `/usr/share/doc/dmc-server/`. Minutas (`draft`) jamais entram em instaladores, catálogo ou avisos. A versão `beta-1` em pt-BR foi **publicada como `current` em 2026-12-23 por decisão do mantenedor**, antes da conclusão da revisão jurídica externa da seção 17.2: o próprio documento carrega o aviso "REVISÃO JURÍDICA PENDENTE" (exibido no portal, no MSI e nos avisos) e alterações são esperadas — a versão revisada será publicada como **nova versão contratual** que a substitui, nunca por edição desta, preservando a imutabilidade dos links contratuais.

A área `#/conta/downloads` deve distribuir artefatos somente para sessões autenticadas com MFA. A primeira implementação operacional usa um manifesto versionado e arquivos montados somente leitura no portal-api, com validação de tamanho e SHA-256 antes da disponibilização; upload pela interface, administração editorial de versões/canais e object storage gerenciado permanecem evoluções posteriores. O catálogo nunca deve expor caminhos internos de armazenamento, e o download deve exibir nome do arquivo, versão, canal, tamanho, hash e instruções de verificação. Artefatos do servidor Windows e Linux também devem carregar a assinatura Ed25519 de atualização quando publicados. A seleção machine-to-machine de autoatualização assistida atende servidores Windows x64 e Linux `amd64`/`arm64`, permitindo que instalações ativadas consultem a versão estável mais recente da própria plataforma e baixem o MSI/DEB por endpoints autenticados com a credencial da instalação. Quando o versionamento contratual for implementado, o catálogo/resposta de atualização deverá informar a versão do EULA e a URL imutável correspondente a cada artefato/canal, permitindo que o servidor apresente o aviso de aceite antes da atualização. A interface interativa de downloads continua exigindo sessão com MFA.

## 2. Perfis de usuários comerciais

### 2.1 Fase inicial

Inicialmente poderá existir um único responsável pela conta comercial.

### 2.2 Fases posteriores

> **Suspenso por decisão do mantenedor (2026-12-23):** papéis multiusuário na conta comercial não são necessários no momento — o portal existe exclusivamente para gerenciar licenças, e a operação atual é de responsável único por conta. O desenho abaixo permanece como referência arquitetural e será retomado somente quando a fila de desenvolvimento estiver concluída; **não é uma pendência acompanhada** nas verificações de itens pendentes.

A conta comercial poderá suportar equipe com papéis como:

| Papel | Capacidades |
|---|---|
| Account Owner | Controle total da conta, pagamentos, licenças e usuários |
| Billing Manager | Gerenciar assinaturas, pagamentos, faturas e dados de cobrança |
| License Manager | Gerenciar instalações, licenças e migrações, sem alterar pagamento |
| Technical Contact | Receber comunicações técnicas e operar instalações |
| Viewer | Consultar informações sem alterações |

A conta comercial é separada das contas locais dos servidores self-hosted.

## 3. Desenvolvimento por etapas

As etapas abaixo descrevem a evolução funcional do portal. A priorização executiva integrada com as releases do DMC, incluindo a trilha paralela do portal, está em `docs/project/roadmap-executivo.md`.

### Etapa 1 — Portal básico funcional

Objetivo: permitir venda e ativação mínima do DMC.

Escopo:

- Cadastro com e-mail e senha.
- Confirmação de e-mail.
- Login/logout.
- Recuperação de senha.
- MFA disponível desde a primeira versão e obrigatório para o Account Owner antes de operações sensíveis.
- Perfil básico do cliente.
- Concessão automática da franquia gratuita quando a primeira instalação elegível da conta for ativada, com reatribuição manual controlada em casos de suporte.
- Listagem de instalações ativadas.
- Fluxo de ativação de servidor.
- Compra de licenças/pacotes.
- Assinatura mensal e anual.
- Integração com processador de pagamento.
- Renovação automática.
- Cancelamento de renovação.
- Consulta de próximos vencimentos.
- Emissão de recibos/faturas básicas pelo processador de pagamentos/merchant of record.
- Notificações essenciais por e-mail.
- Suporte a migração/revogação de instalação.
- Internacionalização estrutural desde cedo, com inglês como fallback, detecção inicial pelas preferências do navegador e seleção manual persistente.
- Monitoramento operacional de capacidade da infraestrutura do portal, com alertas proativos antes de saturação de recursos.
- Painel administrativo interno mínimo para a equipe Anducore consultar contas, instalações, licenças e revogar licenças/instalações com MFA e auditoria antes da abertura pública ampla.
- Publicação versionada do EULA da fase Beta e dos termos aplicáveis, com link imutável por versão contratual para uso em instaladores e avisos de atualização.
- Formulário simples de Bug Report / Feature Request ligado ao suporte, por ser canal essencial de feedback durante o beta.

### Etapa 2 — Operação comercial completa

Objetivo: tornar o portal adequado para operação comercial recorrente.

Escopo:

- Usuários e papéis na conta comercial — **suspenso por decisão do mantenedor (2026-12-23)**; ver nota na seção 2.2, não é pendência acompanhada.
- Alteração de quantidade/pacotes.
- Upgrade e downgrade.
- Cobrança proporcional/proration.
- Créditos e ajustes.
- Dados fiscais e endereço de cobrança.
- Faturas mais completas.
- Histórico detalhado de pagamentos.
- Retentativa inteligente de cobrança.
- Fluxo de inadimplência.
- Notificações de vencimento e falha de pagamento.
- Logs comerciais e auditoria da conta.
- Exportação de dados da conta.
- Exclusão/encerramento de conta conforme regras legais.
- Ampliação do painel administrativo interno com métricas comerciais, sinais de abuso, pesquisa avançada, notas de suporte e ações corretivas adicionais.
- Consolidação das traduções do portal público, área autenticada e e-mails transacionais nos idiomas iniciais do produto.
- Geração interna de chaves promocionais de licenciamento e resgate pelo cliente em sua conta comercial.
- Disparo manual auditado de backup completo do portal pelo painel administrativo interno, além dos backups agendados.

**Estado de implementação (2026-12-23):** a operação comercial recorrente está implementada no escopo aprovado pelo mantenedor, com duas exceções deliberadas de escopo — **papéis multiusuário na conta comercial** não teremos por ora e **dados fiscais/endereço de cobrança não são armazenados pelo portal** (privacidade: ficam no Paddle, que também cuida de créditos/ajustes, retentativa inteligente e emissão fiscal). Entregues nesta etapa:

- **Alteração de assinatura** (`POST /api/v1/billing/subscriptions/{id}/change`, step-up TOTP): upgrades e aumentos de quantidade aplicados imediatamente no Paddle com `prorated_immediately`; downgrades e reduções são agendados localmente (campos `pending_*`) e aplicados pelo job de manutenção ~2h antes do fim do período pago com `do_not_bill` — o Paddle não agenda mudanças de itens. Cancelamento da mudança agendada por `POST .../change/cancel`. Alterações a menos de 30 minutos da próxima cobrança são recusadas.
- **Histórico e faturas**: `GET /api/v1/billing/payments` lista cobranças concluídas consultadas ao vivo no Paddle (sem espelho local); `GET /api/v1/billing/payments/{txn}/invoice` devolve a URL PDF da fatura fiscal emitida pelo provedor.
- **Inadimplência**: a retentativa nativa do Paddle segue ativa; o portal acompanha `past_due_since` e o job periódico envia lembretes bilíngues em cadência 1ª falha → +3d → +7d, com e-mail de aviso final e auditoria.
- **Exportação e encerramento da conta**: `GET /api/v1/accounts/me/export` gera ZIP de JSONs (conta, instalações, pedidos, assinaturas, concessões, códigos, auditoria); `POST /api/v1/accounts/me/deletion` exige e-mail de confirmação + TOTP, cancela renovações no provedor, revoga sessões e anonimiza imediatamente (e-mail tombstone) com retenção de dados fiscais/operacionais por 1 ano até o purge.
- **Painel interno ampliado**: `GET /admin/metrics` (agregados + MRR estimado), `GET /admin/abuse-signals` (triagem heurística), `GET/POST /admin/accounts/{id}/notes` (notas de suporte), `GET /admin/webhooks` + `POST /admin/webhooks/{id}/reprocess` (fila e reprocessamento idempotente com step-up).
- Antecipados na trilha R1 anterior: i18n consolidada, chaves promocionais e backup manual (seções 5.4 e 13.4).

Itens de Etapa 2 que permanecem fora do escopo atual: métodos de pagamento regionais e automações antifraude além da triagem — reaparecem na Etapa 3 quando aplicável. Múltiplas moedas já foram resolvidas por configuração do provedor (ver Etapa 3 abaixo). Usuários/papéis na conta comercial estão **suspensos por decisão do mantenedor** (seção 2.2): não são pendência e só retornam à fila após a conclusão do restante do roadmap.

### Etapa 3 — Expansão comercial

Objetivo: atender mercados maiores e operações avançadas.

**Estado de implementação (2026-12-23):**

- **Múltiplas moedas: concluído no lado do provedor, sem código no portal.** As 33 moedas suportadas pelo Paddle foram habilitadas como conversões ativas no dashboard (sandbox, 2026-12-23) — o checkout detecta a moeda local do comprador e converte o preço-base USD automaticamente, com consolidação do saldo em USD. Overrides de preço por país (ex.: valor redondo em BRL) são configuração opcional futura nos price entities, sem impacto de código. A mesma configuração deve ser replicada no ambiente live na migração para produção.
- **Métodos de pagamento regionais: parcialmente configurado (2026-12-23).** O Paddle decide em runtime quais métodos exibir a cada cliente cruzando país, moeda da transação e dispositivo — sem código de roteamento no portal. Ativos no sandbox: **PayPal, Apple Pay, Google Pay e Bancontact** (além de cartões e transferência bancária em invoices). **Pix permanece deliberadamente desligado** por decisão do mantenedor: o Pix Automático recorrente cobra por mandato agendado (pré-débito ~3d, até 7d por renovação, com teto) e não aceita cobranças mid-cycle — o que conflitaria com a regra de upgrade imediato com proration. Métodos asiáticos de nicho (UPI, BLIK, WeChat Pay etc.) desligados até haver demanda; iDEAL/Wero não suporta assinaturas.
- **Dados fiscais/notas fiscais: decisão fechada com gatilho de revisão.** O portal não armazena dados fiscais (privacidade); o Paddle, como Merchant of Record, coleta endereço/identificadores fiscais e emite a fatura. O mantenedor opera hoje como pessoa física (apenas CPF) e só constituirá CNPJ quando o produto estiver maduro para comercialização a empresas — até lá, NF-e brasileira não é emitida e clientes recebem a fatura/recibo do Paddle. Revisar na porta de 1.0.0 ("revisão jurídica e contábil", seção 17.2): se houver demanda B2B brasileira por NF-e, avaliar emissão manual via contador ou integração com serviço de notas (FocusNFE, NFE.io, eNotas) — único cenário que reintroduziria dados fiscais próprios no portal.

Escopo:

- ~~Múltiplas moedas~~ — concluído por configuração do Paddle (ver nota acima).
- Métodos de pagamento regionais.
- Impostos automáticos por jurisdição — parcialmente coberto pelo Paddle (Merchant of Record); revisão contábil na porta 1.0.0.
- Notas fiscais conforme requisitos locais — decisão fechada com gatilho de revisão (ver nota acima): sem NF-e enquanto a operação for pessoa física.
- Cupons e descontos promocionais.
- Programas para revendas/parceiros.
- Contas corporativas com múltiplas instalações.
- Fluxo de aprovação interno para mudanças de licença.
- Contratos enterprise/offline licensing.
- Relatórios comerciais.
- Integração com CRM/helpdesk.

## 4. Cadastro, autenticação e segurança da conta

### 4.1 Requisitos básicos

- E-mail único por conta.
- Confirmação de e-mail.
- Senha armazenada com Argon2id.
- Proteção contra brute force.
- Bloqueio progressivo/rate limiting.
- MFA por TOTP inicialmente.
- Navegador confiável opcional no login: o usuário pode marcar o dispositivo para não informar o TOTP por 30 dias (cookie `portal_trusted_browser` HttpOnly, persistido como hash em `trusted_browsers`); a confiança só é criada quando o TOTP é efetivamente validado no login, é revogada no reset de senha, no encerramento da conta e por `POST /api/v1/accounts/me/trusted-browsers/revoke` na área do cliente — a opção é apresentada com aviso de que só deve ser usada em dispositivo pessoal e de acesso exclusivo.
- WebAuthn/passkeys em fase posterior.
- Sessões seguras e revogáveis.
- Registro de eventos importantes.

### 4.2 Recuperação de conta

A recuperação de senha deve:

- usar token assinado/aleatório de uso único;
- ter expiração curta;
- invalidar sessões antigas quando apropriado;
- exigir reconfiguração/verificação de MFA em casos sensíveis.

Deve haver processo de recuperação de MFA com verificação adicional ou intervenção de suporte.

### 4.3 Segurança do portal

- HTTPS obrigatório.
- Proteção contra XSS, CSRF, clickjacking e injection.
- Cookies `Secure`, `HttpOnly`, `SameSite`.
- Headers de segurança.
- Rate limiting.
- Logs de segurança.
- Monitoramento de anomalias.
- Segregação de dados de pagamento usando processador especializado.

## 5. Produtos e planos

### 5.1 Produtos iniciais

- Franquia gratuita de 5 dispositivos por conta comercial.
- Licença individual adicional.
- Pacote 10.
- Pacote 50.
- Pacote 100.
- Plano Ilimitado (USD 350/mês ou USD 3.360/ano), por instalação e em quantidade fixa 1.

O plano Ilimitado emite a capacidade sentinela de 1.000.000 de dispositivos no token de licença. Antes da compra, o portal avisa que a ativação substitui as demais assinaturas da mesma instalação; na ativação, elas são agendadas automaticamente para cancelamento ao fim do período já pago, sem reembolso proporcional, com notificação por e-mail. Assinaturas de outras instalações não são afetadas — cada instalação tem licenciamento independente na mesma conta.

### 5.2 Capacidade total

A capacidade total é calculada conforme `docs/licensing/licenciamento.md`:

```text
franquia_gratuita_atribuida (0 ou 5)
+ licenças individuais ativas
+ pacotes ativos
```

### 5.3 Combinações e franquia gratuita

O sistema deve permitir combinações de licenças individuais e pacotes.

Regras definidas:

- qualquer cliente poderá adquirir qualquer pacote, sem requisito mínimo de dispositivos;
- cada conta comercial terá apenas uma franquia gratuita de cinco dispositivos;
- essa franquia poderá ser atribuída a uma única instalação por vez;
- instalações sem a franquia gratuita dependerão exclusivamente de licenças pagas;
- a capacidade efetiva de cada instalação será emitida no token de licença, evitando cálculo divergente no servidor self-hosted;
- regras de compatibilidade, limites máximos e elegibilidade devem ser configuráveis e versionadas, pois a política Beta pode mudar antes do lançamento final.

### 5.4 Concessões promocionais por chave

O portal deverá implementar concessões promocionais de licenciamento geradas exclusivamente pela administração interna, conforme o modelo definido em `docs/licensing/licenciamento.md`. O painel interno permitirá escolher tipo de capacidade — licença individual, Pacote 10, Pacote 50, Pacote 100 ou Ilimitado — quantidade concedida, validade para resgate, período de validade após resgate e, quando necessário, gerar lote controlado de chaves.

O cliente resgatará a chave em sua **conta comercial autenticada**, escolhendo a instalação elegível quando houver mais de uma. Essa decisão é preferível ao resgate direto no servidor DMC porque mantém no portal o vínculo com o titular, a auditoria, controles antifraude, suporte e a composição centralizada da capacidade. O servidor self-hosted não precisa conhecer a chave; ele receberá a capacidade somente pelo próximo token de licença emitido/renovado.

Requisitos operacionais:

- uso único por padrão, expiração de resgate e revogação antes do uso;
- step-up/MFA e motivo para criação ou revogação interna;
- auditoria de criação, visualização, entrega manual externa, tentativa inválida, resgate, expiração e revogação;
- proteção contra enumeração e rate limiting no endpoint de resgate;
- exibição ao cliente do benefício, validade, instalação escolhida e data de expiração da capacidade;
- composição explícita no token de licença, sem exigir que o servidor local interprete regras promocionais;
- notificação por e-mail ao titular quando uma concessão for resgatada, revogada ou estiver próxima da expiração, quando aplicável.

A implementação inicial não precisa criar campanhas automatizadas nem integração com CRM; basta o fluxo operacional seguro para suporte/promoções manuais.

**Estado de implementação (2026-12-23):** fluxo operacional completo. O painel interno gera lotes por `POST /api/v1/admin/promo-keys` (produto `device`, `pack10`, `pack50`, `pack100` ou `unlimited`; `unit_quantity`, `redeem_by`, `grant_days`, `max_uses`, `label`, `reason` auditados), lista e revoga (`POST /admin/promo-keys/{id}/revoke`, com step-up TOTP no painel). O cliente resgata em `#/conta/assinaturas` via `POST /api/v1/promo-keys/redeem` escolhendo a instalação ativa; a concessão (`promotional_grants`, migração 000006) compõe a capacidade no próximo token de licença até `expires_at` — concessão de produto `unlimited` torna a instalação ilimitada durante a vigência. Proteções: código com entropia alta de uso único (ou `max_uses` controlado), limite de resgates por conta/hora com teto global, tentativas inválidas auditadas, e-mail de confirmação bilíngue e `GET /api/v1/promo-grants` exibindo benefício, instalação, datas e estado. Campanhas automatizadas e integração com CRM seguem fora de escopo, como previsto.

## 6. Pagamentos e assinaturas

### 6.1 Processador de pagamento

O processador selecionado para a primeira versão é **Paddle**, operando como merchant of record sempre que aplicável ao modelo contratado.

Motivos da escolha:

- foco em software/SaaS;
- assinaturas mensais/anuais;
- checkout hospedado e métodos de pagamento localizados;
- webhooks de cobrança;
- gestão de impostos de venda/VAT em muitos países;
- redução do escopo PCI DSS no portal;
- prevenção a fraude e gestão de chargebacks;
- suporte a proration e alterações de assinatura;
- possibilidade de vender internacionalmente sem construir inicialmente uma operação fiscal própria em cada jurisdição.

O portal não armazenará dados completos de cartão. A integração usará checkout/hosted fields e webhooks assinados do Paddle. O catálogo interno será mantido em USD, com exibição/cobrança localizada conforme recursos do Paddle e política comercial.

Se a conta Paddle não for aprovada ou houver impedimento contratual, **Stripe** será a alternativa técnica de contingência. Essa contingência não altera o modelo do produto, mas pode exigir revisão fiscal e de impostos.

### 6.2 Estados da assinatura

Estados mínimos:

- ativa;
- pendente;
- pagamento falhou;
- em tolerância;
- cancelada ao fim do ciclo;
- cancelada;
- expirada;
- suspensa.

### 6.3 Webhooks

O portal deve processar eventos como:

- pagamento confirmado;
- pagamento falhou;
- assinatura criada;
- assinatura renovada;
- assinatura cancelada;
- chargeback;
- reembolso;
- mudança de método de pagamento.

Webhooks devem ser verificados por assinatura, processados idempotentemente e registrados para auditoria/reprocessamento.

### 6.4 Falha de pagamento

Fluxo definido:

1. Registrar falha.
2. Notificar cliente.
3. Realizar retentativas conforme processador/política.
4. Manter tolerância inicial conforme política comercial.
5. Reduzir capacidade comercial somente após vencimento da tolerância.
6. Preservar dados e permitir regularização.

### 6.5 Implementação inicial de cobrança

A primeira implementação de billing do portal segue este modelo:

- o catálogo interno fica no backend e representa licença individual, Pacote 10, Pacote 50 e Pacote 100 nos ciclos mensal/anual, sempre em centavos de USD;
- a área autenticada `#/conta/assinaturas` exibe capacidade gratuita/paga por instalação, pedidos recentes, assinaturas, período vigente e estado de contribuição para capacidade;
- a compra exige sessão com MFA e e-mail confirmado, escolha explícita de instalação ativa, produto, ciclo e quantidade;
- o portal cria a transação no Paddle pela API server-side, nunca no navegador, usando o price ID correspondente, quantidade inicial e `custom_data` com identificadores internos;
- como uma transação Paddle não pode ser finalizada como `billed` antes de ter cliente/endereço completos, o overlay pode permitir ajuste de quantidade antes do pagamento; eventos de transação reconciliam o pedido com a quantidade cobrada e a capacidade é calculada somente a partir dos itens reais da assinatura criada pelo Paddle;
- a URL retornada aponta para a rota pública `/checkout` do portal, que carrega Paddle.js com token client-side público e abre o checkout da transação; API key e segredo de webhook nunca são expostos ao frontend;
- webhooks Paddle são verificados por `Paddle-Signature` HMAC-SHA256 sobre `ts:corpo-bruto`, com tolerância de cinco segundos e suporte a múltiplos `h1` durante rotação de segredo;
- eventos são persistidos em `billing_webhook_events` antes do processamento e eventos repetidos já processados são descartados idempotentemente;
- `subscription.created/activated/updated/resumed/trialing/past_due/paused/canceled` atualizam a assinatura local, usando a quantidade real informada pelo Paddle e proteção contra aplicação fora de ordem por `occurred_at`;
- `transaction.paid/completed/payment_failed/past_due/canceled` atualizam o pedido inicial correspondente sem transformar novamente em falha um pedido inicial já concluído;
- a capacidade comercial soma assinaturas `active`/`trialing` e assinaturas `past_due` dentro de até sete dias de tolerância medidos conservadoramente a partir do início do período em cobrança;
- a capacidade efetiva é incorporada somente quando o portal emite um novo token de licença; o servidor self-hosted a recebe na renovação automática em até 24 horas ou em renovação manual;
- cancelamento pelo cliente exige novo TOTP, chama `POST /subscriptions/{id}/cancel` no Paddle com `effective_from=next_billing_period`, agenda o fim da renovação e preserva capacidade até o encerramento confirmado;
- o portal envia e-mails essenciais de assinatura ativada, falha de pagamento/tolerância, cancelamento solicitado e encerramento; recibos/faturas fiscais continuam sendo emitidos pelo Paddle;
- sem credenciais, segredo de webhook, token client-side ou os oito price IDs configurados, o catálogo permanece consultável, mas o checkout retorna indisponibilidade explícita em vez de simular cobrança.

Limitações conscientes que permanecem após a Etapa 2 comercial: alteração de método de pagamento pela área do cliente, processamento automático de reembolsos/chargebacks e fila persistente de e-mails seguem pendentes — upgrade/downgrade com proration, histórico de cobranças/faturas e reprocessamento operacional de webhooks já foram implementados. Revogar uma instalação não cancela automaticamente suas assinaturas; o titular deve cancelar a renovação em **Assinaturas** quando não quiser continuar a cobrança. Migrações que preservam a identidade criptográfica da instalação mantêm o vínculo porque reutilizam o mesmo registro, mas uma migração para identidade/instalação nova ainda não transfere assinaturas automaticamente — nesse caso excepcional, a capacidade deve ser cancelada/recontratada ou tratada pelo suporte até que a transferência assistida seja implementada. Essas limitações não impedem a compra inicial, renovação automática pelo Paddle, cancelamento ao fim do ciclo nem o fluxo de tolerância definido para a primeira versão.

## 7. Instalações self-hosted

### 7.1 Registro de instalação

Cada servidor ativado deve possuir:

- identificador único;
- nome/label definido pelo cliente;
- fingerprint/chave pública;
- versão do servidor;
- data de ativação;
- última renovação;
- estado da licença;
- capacidade contratada;
- capacidade utilizada informada em eventos de licenciamento;
- estado operacional de licenciamento.

### 7.2 Ativação

A ativação usará fluxo de código curto semelhante a device authorization, evitando copiar tokens longos e evitando que a senha do portal seja digitada diretamente no servidor self-hosted.

Fluxo definido:

1. Usuário instala o servidor.
2. Assistente inicial solicita ativação online.
3. Servidor contata o serviço de licenciamento e recebe um código curto, expiração e URL de verificação.
4. Usuário acessa a URL em qualquer navegador e autentica-se no portal.
5. Usuário informa/confirma o código exibido pelo servidor.
6. Portal exibe dados da instalação e solicita confirmação.
7. Servidor prova posse de sua chave privada por assinatura de desafio.
8. Portal associa licença à instalação.
9. Servidor recebe token de licença assinado.

O código curto deve:

- usar 8 caracteres em Base32 estilo Crockford, agrupados em formato legível 4+4, totalizando aproximadamente 40 bits de entropia;
- expirar em 10 minutos;
- ser de uso único;
- ser rate-limited;
- não conceder acesso antes da confirmação autenticada;
- exibir confirmação visual da instalação/conta.

Um fluxo alternativo com login interativo poderá ser oferecido futuramente, mas o código curto será o método primário da primeira versão.

### 7.3 Migração de servidor

O portal deve permitir fluxo de migração iniciado pelo servidor restaurado:

- exibir aviso claro de revogação da instalação anterior;
- exigir confirmação do usuário autorizado com MFA/step-up authentication;
- criar nova instância de ativação;
- revogar instância antiga;
- registrar motivo, data, usuário e endereço/IP de origem;
- notificar o titular da conta por e-mail;
- emitir novo token.

### 7.4 Revogação manual

O cliente deve poder revogar uma instalação em caso de:

- servidor perdido;
- comprometimento de segurança;
- migração manual;
- descomissionamento.

A revogação deve exigir confirmação e ser auditada.

## 8. API de licenciamento

O serviço de licenciamento deve expor APIs internas para os servidores self-hosted.

### 8.1 Operações conceituais

- iniciar ativação;
- concluir ativação;
- renovar licença;
- informar evento de dispositivo adicionado/removido/reinstalado;
- consultar estado da licença;
- iniciar migração;
- concluir migração;
- revogar instalação;
- sincronizar estado pendente.

### 8.2 Segurança da API

- TLS 1.3.
- Autenticação por credenciais de instalação.
- Tokens de curta duração.
- Assinatura de desafios.
- Idempotência.
- Proteção contra replay.
- Rate limiting.
- Logs de segurança.
- Revogação por instalação/conta.

### 8.3 Minimização de dados

A API não deve receber:

- nomes de usuários locais;
- comandos;
- conteúdo de arquivos;
- métricas detalhadas;
- telas;
- credenciais de agentes;
- caminhos internos desnecessários.

Somente identificadores e contadores necessários ao licenciamento devem ser transmitidos.

## 9. Proteção contra fraude e abuso

Medidas definidas:

- MFA na conta comercial;
- monitoramento de múltiplas instalações;
- alertas para padrões anormais;
- apenas uma franquia gratuita ativa por conta comercial;
- detecção de licença usada simultaneamente por múltiplas instâncias;
- registros de migrações e revogações;
- bloqueio manual em caso de abuso;
- integração com antifraude do processador de pagamento;
- análise de chargebacks;
- validação de consistência de eventos de licenciamento.

## 10. Privacidade e proteção de dados do portal

### 10.1 Dados comerciais esperados

- nome/razão social conforme tipo de cliente;
- e-mail;
- dados fiscais e endereço quando necessário;
- métodos de pagamento tokenizados pelo processador;
- histórico de compras;
- assinaturas;
- faturas/recibos;
- instalações ativadas;
- logs de acesso e segurança;
- comunicações de suporte.

### 10.2 Direitos do titular

O portal deve permitir ou suportar operacionalmente:

- acesso aos dados da conta;
- correção de dados;
- exportação;
- exclusão quando legalmente permitido;
- revogação de consentimentos opcionais;
- histórico de comunicações importantes.

Dados fiscais/contábeis podem precisar ser retidos por obrigação legal.

### 10.3 Retenção

A política de retenção deve definir prazos para:

- logs de autenticação;
- logs de licenciamento;
- dados de pagamento;
- faturas e obrigações fiscais;
- contas encerradas;
- registros de suporte.

### 10.4 Limite de dados operacionais dos dispositivos

Pelo funcionamento normal do produto, o portal comercial não recebe nem armazena telas, comandos, conteúdo de arquivos, credenciais, áreas de transferência, logs detalhados de dispositivos ou dados operacionais sensíveis dos parques administrados. Esses dados permanecem no servidor self-hosted do cliente. O portal recebe somente dados da conta comercial e identificadores, contadores, versões, estados, fingerprints e eventos técnicos mínimos necessários à ativação, renovação, segurança do licenciamento, distribuição de artefatos e continuidade do serviço.

Essa regra não impede que o cliente envie voluntariamente informações ou anexos em solicitações de suporte, Bug Reports ou integrações opcionais futuras. Nesses casos, o envio é uma decisão do titular/usuário, deve ser orientado por avisos de minimização/limpeza de segredos e passa a compor registros de suporte com retenção documentada. O formulário de suporte não deve exigir dados pessoais de contato além dos necessários à entrega da mensagem.

## 11. E-mails e notificações

O provedor selecionado para e-mail transacional da primeira versão pública é **Postmark**, por seu foco em entregabilidade de e-mails transacionais, API simples e separação de fluxos. Caso haja impedimento contratual ou operacional, outro provedor SMTP/API equivalente poderá ser configurado sem alterar o modelo funcional.

No ambiente operacional de desenvolvimento controlado em Oracle Cloud, a entrega foi validada temporariamente por SMTP autenticado da caixa Titan `support@anducore.com` em `smtp.titan.email:587` com STARTTLS. Essa configuração é suficiente para os testes atuais, mas não substitui a decisão de usar serviço transacional dedicado, monitoramento de entregabilidade, SPF/DKIM e gestão adequada de segredos antes da operação pública formal. O DNS do domínio deve manter um único registro SPF coerente com o provedor efetivamente usado.

### 11.1 E-mails essenciais

- confirmação de cadastro;
- recuperação de senha;
- alertas de segurança;
- compra confirmada;
- falha de pagamento;
- renovação próxima;
- assinatura cancelada/expirada;
- alteração de preços/condições quando aplicável;
- migração ou revogação de instalação;
- alertas de licença próxima do limite.

### 11.2 Boas práticas

- Templates versionados.
- Internacionalização.
- Registro de entrega/falha.
- Links seguros de ação.
- Evitar incluir dados sensíveis no corpo do e-mail.

### 11.3 Formulário Bug Report / Feature Request

A página pública/autenticada de suporte deverá oferecer um formulário simples para clientes reportarem problemas ou solicitarem recursos. A primeira implementação não precisa criar sistema de chamados; ela pode enviar o conteúdo para `support@anducore.com` pelo serviço transacional/SMTP já operacional, registrando apenas metadados mínimos de entrega/falha para operação e proteção contra abuso.

O usuário escolherá obrigatoriamente o tipo:

- `[Bug Report]` — defeito, comportamento inesperado, falha, regressão ou problema operacional;
- `[Feature Request]` — sugestão de novo recurso, melhoria ou alteração de comportamento.

O assunto do e-mail deve começar com o tipo escolhido, por exemplo `[Bug Report] Falha ao atualizar agente Windows`, seguido do resumo informado pelo usuário. O corpo deve ser estruturado para facilitar triagem, sem depender de formatação HTML complexa.

Instruções obrigatórias para Bug Report:

- resumo curto do problema;
- comportamento esperado e comportamento observado;
- passos numerados para reproduzir;
- frequência/reprodutibilidade;
- data/hora aproximada e fuso horário da ocorrência;
- versão do servidor DMC, versão do agente, plataforma/arquitetura e sistema operacional do dispositivo afetado;
- navegador e versão quando o problema envolver interface web ou desktop remoto;
- indicação se há proxy, VPN, firewall, ambiente Terminal Server, Wayland/X11, UAC, políticas corporativas ou outra particularidade relevante;
- capturas de tela ou vídeo curto quando ajudarem a demonstrar o problema;
- logs ou trechos de logs somente após remover senhas, códigos de ativação, tokens, chaves privadas, endereços internos sensíveis e dados pessoais desnecessários.

Instruções obrigatórias para Feature Request:

- problema ou necessidade que o recurso resolveria;
- comportamento desejado;
- quem se beneficia e em que fluxo de trabalho;
- alternativas/contornos utilizados atualmente;
- impacto/urgência percebidos e exemplos de uso real.

Campos de e-mail e telefone devem ser explicitamente opcionais, com texto informando que não são necessários para enviar o relatório e devem ser preenchidos somente se o usuário acreditar que contato direto pode ajudar na investigação. Quando o usuário estiver autenticado, o portal poderá associar a conta sem exigir telefone; visitantes não autenticados continuarão podendo enviar sem identificação adicional, sujeitos a proteção antispam.

Anexos devem ter tipos, quantidade e tamanho limitados, preferencialmente imagens, vídeos curtos e arquivos de texto/log compactados. O formulário deve alertar para não anexar backups completos, bancos de dados, chaves privadas, tokens de licença, códigos de ativação, dumps de memória ou logs contendo credenciais. Quando um arquivo grande for indispensável, o suporte deverá orientar um canal separado após a triagem inicial. Para reduzir abuso, o endpoint precisa de rate limiting, validação de conteúdo, proteção contra automação e rejeição segura de anexos executáveis ou fora da política.

**Estado de implementação:** o formulário foi implementado em 2026-12-23 como entrega direta por e-mail e, desde 2026-12-30, cada envio também cria um ticket persistido no sistema de chamados (seção 11.4). `POST /api/v1/support/requests` é público (sem CSRF de sessão) e também autenticado — com sessão válida, o ticket nasce vinculado à conta automaticamente. O corpo exige `type` (`bug`/`feature`/`beta-license`), `summary` (5–160) e `message` (20–16000); `contact_email` é explicitamente opcional e `locale` registra o idioma da interface. O assunto sai como `[Bug Report] #{número} {resumo}` para `support@anducore.com`, com corpo estruturado em texto simples; o remetente autenticado recebe confirmação por e-mail com o número e o link do chamado. Proteção contra abuso: honeypot `website` (preenchido ⇒ 202 silencioso sem ticket nem e-mail), limite de 5 envios/hora por IP (mais teto global), validação de conteúdo e log apenas de metadados de entrega/falha. No `#/suporte`, a escolha do tipo pré-preenche o modelo de triagem com as instruções obrigatórias de cada tipo e o formulário é bilíngue pt-BR/en.

### 11.4 Sistema de chamados de suporte (tickets)

Implementado em 2026-12-30 para acumular base de conhecimento desde o beta. Todo chamado é persistido no Postgres do portal (`support_tickets`, `support_ticket_messages`, `support_ticket_attachments`) com número público sequencial (`#1`, `#2`, …) e id interno `tkt_*`.

**Origem dos chamados:** todo envio de `POST /api/v1/support/requests` (público ou autenticado) cria um ticket; clientes autenticados também podem abrir diretamente por `POST /api/v1/support/tickets` na área `#/conta/suporte`. Chamados anônimos entram normalmente na fila interna e recebem resposta por e-mail de contato informado — o acompanhamento pelo portal exige conta.

**Workflow de status:** `open` → `in_progress` → `waiting_customer` / `waiting_support` → `resolved` → `closed`. Regras automáticas: resposta da equipe em ticket ativo move para `waiting_customer` e avisa o cliente por e-mail; resposta do cliente move para `waiting_support` (ou mantém `open` se ainda não triado); resposta do cliente em ticket `resolved` reabre para `waiting_support`. O job de manutenção encerra automaticamente tickets `resolved` sem retorno do cliente em 7 dias e tickets `waiting_customer` sem resposta em 14 dias (motivo `abandoned`). O cliente também pode encerrar o próprio chamado (`POST .../close`).

**Prioridade 1–5** definida pela equipe na triagem, seguindo a régua já usada pela Anducore: 1 = falha sem contorno que impede processo crítico; 2 = falha sem contorno que impede processo não crítico; 3 = falha sem contorno que não impede operação; 4 = falha com contorno; 5 = melhoria/crítica/sugestão. Padrão na abertura: `bug` → 3, `feature`/`beta-license` → 5.

**Notas internas:** mensagens marcadas `internal_only` são visíveis somente no painel `#/admin` e nunca entram na resposta da API do cliente nem são enviadas por e-mail — espaço para contexto técnico da equipe na base de conhecimento.

**Imagens:** o composer do cliente e do painel aceita colar captura de tela ou anexar imagem (PNG/JPEG/WebP/GIF, até 3 MB, máximo 4 por mensagem). O upload é autenticado (cookie de cliente ou de usuário interno), o arquivo fica como blob no Postgres — coberto pelo backup `pg_dump` — e só é vinculado ao ticket quando a mensagem é criada, com validação de autoria.

**Endpoints do cliente autenticado:** `GET/POST /api/v1/support/tickets`, `GET /api/v1/support/tickets/{id}`, `POST .../{id}/messages`, `POST .../{id}/close`, `POST /api/v1/support/attachments`, `GET /api/v1/support/attachments/{id}` (com checagem de titularidade). A API do cliente nunca expõe mensagens ou imagens `internal_only`.

**Painel interno `#/admin` → Suporte:** fila `GET /admin/support/tickets` com filtros por status, prioridade e busca; detalhe com a conversa completa incluindo notas internas; resposta ao cliente (`POST .../{id}/messages`), triagem (`PATCH .../{id}` com status/prioridade/responsável, incluindo "assumir") e estatísticas (`GET /admin/support/stats`: ativos por status e prioridade, abertos/encerrados em 30d, tempo médio de primeira resposta, chamado ativo mais antigo). Escrita exige papel `operator`; `viewer` apenas consulta.

**E-mails transacionais** (pt-BR/en): confirmação de abertura ao cliente autenticado com link `#/conta/suporte/{id}`; aviso ao contato de chamados anônimos; notificação a cada resposta da equipe; aviso de resolução/encerramento. E-mail continua sendo notificação — respostas são feitas no portal, sem inbound parsing nesta etapa.

**Privacidade:** na exclusão definitiva da conta (após o período de retenção de 1 ano), os tickets vinculados são anonimizados — `account_id` é desvinculado e o registro marcado como anonimizado, preservando a base de conhecimento sem dados pessoais.

## 12. Auditoria comercial

Registrar:

- login e eventos de autenticação;
- alterações de perfil;
- compras;
- mudanças de assinatura;
- cancelamentos;
- reembolsos;
- alterações de capacidade;
- ativações;
- migrações;
- revogações;
- alterações de usuários/papéis;
- ações administrativas internas.

## 13. Painel administrativo interno

A empresa desenvolvedora precisa de interface interna separada para operação e suporte. O painel mínimo está implementado na rota `#/admin` do portal-web, sem link público na vitrine nem na área do cliente. Ele usa autenticação, credenciais, sessões e cookie próprios (`portal_internal_session`), independentes da conta comercial do cliente; a sessão administrativa expira em oito horas e continua protegida pelo cabeçalho CSRF do portal.

### 13.1 Escopo implementado no painel mínimo

1. pesquisa operacional combinada de contas e instalações por e-mail, nome, IDs, fingerprint, URL pública ou versão informada do servidor, limitada inicialmente a 25 resultados por tipo;
2. visão detalhada da conta comercial com estado de e-mail/atividade, instalações vinculadas, capacidade efetiva, assinaturas, pedidos e eventos de auditoria relacionados;
3. visão detalhada da instalação com conta proprietária, fingerprint, URL pública, capacidade gratuita/comercial/total, histórico de licenças, assinaturas, pedidos e eventos de auditoria relacionados;
4. revogação auditada de instalação em caso de abuso, fraude, utilização ilegal ou segurança, com bloqueio imediato de renovações futuras e revogação do estado das licenças ativas no banco;
5. visualização da auditoria comercial relacionada, distinguindo ator de conta comercial de ator interno;
6. bloqueio de ações por usuários internos sem permissão.

Papéis internos implementados:

- `viewer`: consulta contas, instalações, licenças, billing e auditoria, sem ação destrutiva;
- `operator`: possui as permissões de `viewer` e pode revogar instalações.

O primeiro usuário interno é provisionado como `operator` por bootstrap controlado de configuração somente quando `internal_users` está vazio. Usuários adicionais são provisionados por comando operacional do binário `portal-api`, com papel explícito, senha inicial lida de arquivo e auditoria `admin.user.provisioned`. O mesmo binário desativa usuários em offboarding/comprometimento, revoga suas sessões internas e registra `admin.user.disabled`. Não há cadastro público nem autosserviço de usuários internos.

### 13.2 MFA, step-up e revogação interna

MFA TOTP é obrigatório para todo usuário interno. No primeiro acesso, o usuário configura o segredo antes de consultar dados operacionais; depois de habilitado, o login exige senha e código TOTP. Operações de leitura exigem sessão interna já verificada por MFA.

A revogação interna é ação destrutiva do ponto de vista operacional do cliente e fica restrita a `operator`. Ela exige:

- sessão interna verificada por MFA;
- novo código TOTP no momento da ação, como step-up authentication;
- confirmação textual exata `REVOGAR`;
- motivo obrigatório de 3 a 300 caracteres;
- registro `admin.installation.revoked` em auditoria com `actor_internal_user_id`, motivo, conta afetada, alvo e IP;
- notificação transacional ao cliente informando revogação administrativa e motivo.

A revogação é feita no nível da instalação porque os tokens de licença são JWS autocontidos com validade técnica de sete dias: revogar isoladamente uma linha de licença não invalidaria criptograficamente um token já entregue nem impediria a próxima renovação. Ao revogar a instalação, as licenças ativas são marcadas como revogadas no banco e futuras renovações são bloqueadas; tokens já emitidos expiram naturalmente em até sete dias. Negações por falta de papel ou step-up inválido também são auditadas.

### 13.3 Evoluções ainda fora do painel mínimo

Funcionalidades administrativas mais amplas foram entregues na Etapa 2 — métricas comerciais agregadas, sinais heurísticos de abuso, notas de suporte por conta e fila/reprocessamento de webhooks com step-up — e permanecem planejadas para etapas seguintes:

- reenviar e-mails ou instruções;
- aplicar ajustes comerciais com trilha de auditoria;
- relatórios gerenciais, pesquisa avançada/paginada e regras automáticas antifraude além da triagem de sinais;
- administração completa de usuários internos pela interface, recuperação/reset de MFA, rotação de senha, desativação self-service controlada e gestão de sessões;
- restrição adicional por rede/VPN ou lista de origem.

Até essa evolução, provisionamento de usuários internos adicionais e desativação/offboarding são operações controladas de infraestrutura/documentadas no runbook. Sempre que viável, o acesso administrativo deve ser adicionalmente restrito por rede/VPN ou lista de origem; essa restrição não substitui MFA, menor privilégio nem auditoria.

### 13.4 Operações internas planejadas de curto prazo

Além das evoluções amplas da Etapa 2, duas operações internas foram aprovadas como escopo prioritário da trilha paralela do portal:

1. **Backup completo manual sob demanda.** O painel deve permitir que um operador autorizado dispare imediatamente o mesmo backup completo/criptografado do PostgreSQL e artefatos necessários à recuperação operacional, sem aguardar a rotina horária/diária. A ação exige step-up/MFA, confirmação, trava contra execuções simultâneas, acompanhamento de estado/resultado, auditoria com motivo e integração com o monitoramento de falhas. O artefato manual deve seguir a mesma criptografia e retenção do backup automatizado; a interface poderá oferecer opção explícita de também disparar a cópia externa quando o canal suportar o tamanho, sem fingir envio quando o limite do e-mail for excedido.
2. **Geração de chaves promocionais.** O painel deve incorporar criação, consulta protegida, revogação e auditoria das chaves promocionais descritas na seção 5.4, mantendo o resgate na conta comercial do cliente.

Essas operações não dependem do desktop remoto. Como usam controles internos sensíveis, não devem ser expostas a contas comerciais comuns nem contornar a separação de credenciais do painel `#/admin`.

**Estado de implementação do backup manual (2026-12-23):** `POST /api/v1/admin/backup/run` e `GET /api/v1/admin/backup/status` no grupo de sessão interna com step-up. O disparo usa arquivo-gatilho `manual-trigger.json` criado atomicamente pelo portal-api no volume compartilhado `backup-status`; o agendador do contêiner de backup detecta e executa o mesmo `backup.sh` da rotina — `flock` serializa execuções concorrentes e `last-backup.json` registra `trigger: manual|scheduled`. O painel exibe estado e resultado com botão de disparo auditado. A cópia externa por e-mail respeita o mesmo limite de tamanho do canal — quando o artefato excede o limite, o e-mail é omitido com alerta, sem fingir envio.

## 14. Requisitos técnicos do portal

### 14.1 Arquitetura

O portal será implementado como aplicação separada do servidor self-hosted.

Stack definida:

- backend em Go;
- frontend em TypeScript/React/Vite, compartilhando padrões visuais do DMC;
- PostgreSQL como banco de dados comercial;
- Paddle para pagamentos/assinaturas;
- Postmark para e-mails transacionais;
- API REST/JSON documentada por OpenAPI;
- filas/jobs internos persistidos no banco na primeira versão;
- logs estruturados e auditoria imutável/append-only sempre que viável.

Componentes conceituais:

- frontend web;
- backend/API;
- serviço de licenciamento;
- banco de dados comercial;
- integração com processador de pagamento;
- serviço de e-mail;
- logs/auditoria;
- painel administrativo interno.

### 14.2 Hospedagem e disponibilidade

Na fase operacional atual, o portal e o serviço de licenciamento são hospedados em uma **VPS Oracle Cloud ARM64 controlada pela Anducore**. Essa decisão substitui a hipótese inicial de servidor físico doméstico para a operação exposta à Internet, porque a rede residencial do laboratório não garantia entrada pública confiável nas portas 80/443. A migração para AWS/cloud gerenciada ou outra arquitetura de maior disponibilidade será reavaliada quando o projeto atingir maturidade, volume comercial ou requisitos de disponibilidade que justifiquem o investimento.

Arquitetura inicial de referência na VPS:

- Ubuntu Server 24.04 LTS;
- backend Go e PostgreSQL 16+ em containers Docker controlados por Docker Compose;
- systemd apenas para inicialização automática da stack;
- frontend React compilado e servido como conteúdo estático;
- Caddy como reverse proxy, terminação TLS e renovação automática de certificados Let's Encrypt;
- imagens Docker construídas nativamente para ARM64 quando a instância usar essa arquitetura;
- firewall restrito, expondo publicamente somente as portas 80 e 443;
- acesso administrativo por SSH com autenticação por chave, preferencialmente protegido por VPN/WireGuard ou restrição de origem;
- provisionamento reproduzível com Ansible e Docker Compose;
- logs e métricas locais, com alertas externos simples;
- monitoramento proativo de capacidade, abrangendo pelo menos uso e tendência de armazenamento, memória, CPU/carga, espaço de backups, tamanho do banco, conexões do PostgreSQL, saúde dos containers e disponibilidade externa;
- alertas por e-mail para o responsável operacional em níveis de atenção e crítico, com folga suficiente para planejar expansão antes da saturação; métricas adicionais viáveis, como tráfego de rede, erros de aplicação, fila/e-mails, certificados e frescor de backup, devem ser incorporadas progressivamente;
- backups locais frequentes e cópia externa criptografada.

Referência mínima para beta fechado público:

- 4 threads de CPU;
- 8 GB de RAM;
- 100 GB de armazenamento SSD/NVMe disponíveis para aplicação, banco, logs e backups locais;
- IP público estável e entrada validada nas portas 80/443;
- conexão/rede do provedor com baixa perda e latência;
- proteção contra desligamento acidental e procedimento documentado de reconstrução da VM;
- acesso administrativo restrito e inventário dos segredos necessários à restauração.

A VPS Oracle atualmente usada para desenvolvimento operacional controlado é menor que essa referência e não deve ser tratada como dimensionamento final de beta público ou lançamento comercial.

Política inicial de backup e recuperação:

- backup do PostgreSQL pelo menos a cada hora;
- cópia externa criptografada diariamente, preferencialmente com restic ou ferramenta equivalente;
- retenção mínima de 30 dias;
- teste de restauração pelo menos mensal;
- RPO máximo de 24 horas durante a fase inicial em VPS única;
- RTO máximo de 72 horas durante a fase inicial em VPS única.
- capacidade de disparo manual completo sob demanda pelo painel interno, usando o mesmo formato criptografado e com auditoria, sem substituir a rotina automatizada.

A tolerância offline de licenciamento de até 30 dias reduz o impacto de indisponibilidade curta para servidores de clientes já ativados. Entretanto, indisponibilidade do portal ainda afetará novas ativações, compras, renovações e operações administrativas. A topologia em VPS única é aceita para desenvolvimento operacional, testes e beta inicial controlado, mas deverá ser reavaliada antes de um lançamento comercial amplo.

Arquitetura alvo futura em AWS/cloud, quando a migração for aprovada:

- containers em ECS/Fargate ou equivalente;
- PostgreSQL gerenciado em RDS ou equivalente;
- CloudFront/CDN para distribuição estática/edge;
- S3/object storage para artefatos, exports e backups;
- KMS para proteção de chaves;
- Secrets Manager ou equivalente para segredos operacionais;
- CloudWatch ou equivalente para logs, métricas e alarmes;
- WAF/proteção de borda conforme necessidade e orçamento.

Terraform será o padrão de infraestrutura como código quando uma arquitetura cloud gerenciada for implantada. Na fase atual em VPS única, o padrão desejado continua sendo Ansible para configuração do servidor e Docker Compose para orquestração local dos serviços; a automação Ansible ainda não foi implementada.

### 14.3 Segurança operacional

- Segredos nunca devem ser versionados em texto claro.
- Segredos de automação poderão ser versionados somente criptografados com Ansible Vault.
- Em runtime, segredos ficarão em arquivos fora do repositório, com permissão restrita a root/serviço responsável.
- Menor privilégio em infraestrutura e contas de serviço.
- Logs centralizados no servidor de produção, com retenção e exportação controlada.
- Backups criptografados.
- Testes de restauração.
- Escaneamento de vulnerabilidades.
- Gestão de dependências.
- Chave privada de licenciamento em **AWS KMS** com chave Ed25519 antes de beta pública ou produção formal, independentemente de a computação do portal estar em VPS ou servidor físico. Isso mantém a chave privada fora do host de execução.
- Se houver restrição absoluta ao uso de qualquer serviço cloud para chaves, será exigido HSM/token hardware ou dispositivo de assinatura físico separado para beta pública ou produção.
- Chave privada de licenciamento em arquivo de software é aceita no ambiente atual de desenvolvimento operacional controlado e em testes locais, mas continua proibida para beta pública ou produção formal.
- A chave privada nunca deve ser exportada ou copiada para repositório, artefato de build ou máquina de desenvolvedor.
- Assinaturas devem ser executadas por serviço dedicado com permissões mínimas e auditoria.
- Ações internas privilegiadas devem exigir MFA, permissões restritas e auditoria obrigatória.

## 15. Integrações futuras

Possíveis integrações:

- CRM;
- helpdesk;
- ferramentas contábeis/fiscais;
- e-mail marketing transacional separado de e-mails essenciais;
- analytics com consentimento;
- sistemas de parceiros/revendas;
- serviços corporativos de contratação.

## 16. Critérios de aceite da primeira versão

A primeira versão do portal deve permitir, no mínimo:

1. Cliente criar conta e confirmar e-mail.
2. Cliente fazer login com segurança.
3. Cliente ativar uma instalação self-hosted.
4. Instalação designada receber franquia gratuita válida.
5. Cliente comprar capacidade adicional.
6. Assinatura renovar automaticamente.
7. Servidor renovar licença periodicamente.
8. Cliente visualizar capacidade e instalações.
9. Cliente cancelar renovação.
10. Cliente migrar instalação com revogação do servidor anterior.
11. Portal registrar eventos essenciais de segurança e billing.
12. Falhas de pagamento seguirem fluxo definido.
13. Nenhum dado operacional sensível ser enviado ao portal.

### 16.1 Requisitos operacionais obrigatórios para abertura do beta

A abertura de um beta para testadores externos convidados exige, além dos critérios funcionais acima, que o endurecimento operacional mínimo do portal esteja concluído e validado:

1. **Proteção da chave de licenciamento:** assinatura de tokens por AWS KMS com chave Ed25519 ou HSM/token hardware equivalente; chave privada em arquivo de software não é aceita no ambiente beta. **Decisão do responsável em 2026-12-13:** durante a fase beta fechada, a exigência é formalmente adiada e a chave permanece em arquivo protegido com controles compensatórios documentados — ver seção 6.11.4 de `docs/runbooks/portal-api-desenvolvimento.md`. Nota técnica registrada: o AWS KMS não oferece suporte a Ed25519, portanto a migração ao fim do beta exigirá decisão entre HSM/token hardware com suporte nativo (ex.: YubiHSM 2), mudança do esquema de assinatura para curva NIST suportada por KMS cloud ou serviço equivalente. **A migração para solução robusta é obrigatória antes da versão oficial final em produção**, e este adiamento não pode ser estendido além do beta sem nova decisão documentada do responsável.
2. **Backups automatizados:** backup PostgreSQL pelo menos horário, cópia externa criptografada diária, retenção mínima de 30 dias, monitoramento de falhas e evidência de teste de restauração funcional antes do convite aos testadores. Decisão operacional de 2026-12-13: durante a fase beta, a cópia externa criptografada é feita por **e-mail** (anexo cifrado com age enviado à caixa externa do operador), por decisão de não investir em armazenamento dedicado nesta fase — aceito porque o backup já sai do servidor cifrado e o volume de dados é pequeno; o canal possui limite enforced de 15 MB que, ao ser superado, bloqueia o backup com alerta e exige a migração. Para produção formal, object storage dedicado com credenciais de escopo mínimo continua obrigatório.
3. **Monitoramento e alertas:** métricas/health checks de aplicação, PostgreSQL, disco, certificado/TLS, fila ou falhas de envio de e-mail, webhooks de billing e jobs de backup, com alerta operacional para o responsável. Implementado e validado em 2026-12-13 pelo serviço `portal-monitor` — ver seção 6.11.2 de `docs/runbooks/portal-api-desenvolvimento.md`. Na versão 0.1.44 a cobertura foi ampliada para CPU média da VPS, memória efetivamente usada, tamanho/conexões/crescimento do PostgreSQL e tendências persistentes de capacidade, com médias móveis antecipadas para CPU/memória e projeção linear de esgotamento de disco antes do limite crítico. Dashboards gráficos e métricas de maior granularidade permanecem evolução posterior, sem remover as verificações já implementadas.
4. **Provisionamento reproduzível:** configuração da VPS e dos serviços versionada e executável com Ansible/Docker Compose, segredos fora do repositório ou protegidos por Ansible Vault, permitindo reconstruir o ambiente sem passos manuais não documentados. Implementado e validado em 2026-12-13 por convergência real e idempotência na VPS de produção — ver seção 6.11.3 de `docs/runbooks/portal-api-desenvolvimento.md`.
5. **Higiene do ambiente:** endpoint laboratorial HTTP legado desativado ou restrito a rede isolada, host canônico HTTPS validado, inventário de segredos necessários à restauração e procedimento de recuperação documentado. Verificado em 2026-12-13: sem exposição ativa (VM desligada, DNS consolidado, portas externas sem resposta); a regra de port forwarding do roteador doméstico foi removida pelo operador e o fechamento foi confirmado externamente. Inventário de segredos e procedimento de restauração documentados na seção 6.11.1 do runbook.

Esses requisitos são bloqueadores para beta externo porque falha de chave, backup, monitoramento ou reconstrução afetaria diretamente licenciamento, compras e ativação de servidores de testadores. Uma vez validados, o beta poderá começar como beta fechado público/convidado, sem exigir ainda a arquitetura cloud gerenciada de maior disponibilidade prevista para lançamento comercial amplo.

## 17. Decisões fechadas e validações externas

### 17.1 Decisões fechadas para implementação inicial

1. Paddle como processador de pagamento principal.
2. Postmark como provedor inicial de e-mail transacional.
3. VPS Oracle Cloud ARM64 controlada pela Anducore como hospedagem inicial do portal e do serviço de licenciamento; servidor físico doméstico permanece apenas como laboratório/desenvolvimento legado.
4. Ativação de servidor por código curto estilo device authorization.
5. Uma franquia gratuita de cinco dispositivos por conta comercial, atribuída a uma única instalação por vez.
6. Catálogo interno em USD, com localização de cobrança conforme capacidade do Paddle — **implementada por configuração do provedor**: as 33 moedas do Paddle estão habilitadas como conversões ativas (sandbox, 2026-12-23) e o checkout localiza moeda/imposto automaticamente, consolidando o saldo em USD.
7. Upgrades imediatos com proration quando suportado; downgrades/cancelamentos no próximo ciclo.
8. Chave privada de licenciamento protegida em KMS/HSM, nunca em repositório ou máquina de desenvolvedor.
9. AWS/cloud gerenciada ou arquitetura equivalente de maior disponibilidade como destino futuro quando o projeto atingir maturidade, escala ou requisitos comerciais que justifiquem.

### 17.2 Validações externas antes da operação pública

1. Aprovação da conta Paddle e validação de taxas, payout e elegibilidade contratual.
2. Revisão jurídica e contábil de impostos, notas fiscais, reembolsos e obrigações por jurisdição.
3. Redação final e revisão jurídica do EULA da fase Beta, termos de uso, política de privacidade, política de reembolso e contrato de assinatura, incluindo publicação versionada e validação do aceite em instalação/atualização.
4. Revisão final de domínio, DNS, certificados, provedores contratados e proteção de segredos antes da abertura pública.
5. Evidência operacional dos bloqueadores de beta da seção 16.1: KMS/HSM, backups restauráveis, monitoramento/alertas e provisionamento reproduzível testados antes dos primeiros testadores externos.
6. Critérios, momento e orçamento para evolução da VPS inicial para AWS/cloud gerenciada ou arquitetura equivalente antes de um lançamento comercial amplo.
7. Definição de canais e SLA de suporte comercial.

---

**FIM DA ESPECIFICAÇÃO DO PORTAL COMERCIAL**
