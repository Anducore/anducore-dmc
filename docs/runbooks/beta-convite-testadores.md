# Runbook — Fluxo de convite e operação do beta fechado

Este runbook descreve o procedimento ponta a ponta para convidar testadores ao beta fechado do Anducore DMC, sem venda de assinaturas: os testadores usam a franquia gratuita e, quando necessário, chaves promocionais de capacidade geradas pelo painel interno.

## 1. Pré-requisitos

- Portal de produção saudável em `https://portal.anducore.com` (`GET /api/v1/health` → `{"status":"ok"}`) com a versão corrente publicada.
- Artefatos da versão alvo publicados no catálogo (`#/conta/downloads` acessível a contas autenticadas) e `contract_version` presente nos seis artefatos.
- Acesso ao painel interno `#/admin` com usuário `operator` (emissão de chaves, notas, revogações) e `viewer` (acompanhamento).
- Caixa `support@anducore.com` monitorada — o formulário de suporte entrega por e-mail e não há sistema de chamados nesta fase.
- Canal direto com os testadores (e-mail da conta de cada convidado anotado para contato proativo).

## 2. Modelo de capacidade no beta

| Situação | Capacidade |
|---|---|
| Todo convidado | Franquia gratuita de 5 dispositivos na instalação designada |
| Testadores que precisam de mais | Chave promocional resgatada na conta (individual, pacotes ou Ilimitado) |

O beta não exige checkout Paddle: vendas em produção continuam desligadas até a validação externa da conta live. Se um testador tentar comprar, o fluxo sandbox não se aplica ao portal de produção — oriente-o a pedir uma chave promocional.

## 3. Convite de um testador

### 3.1 Preparar a chave promocional (opcional)

No painel interno `#/admin`, seção **Chaves promocionais**:

1. `Gerar chaves` — informe produto, unidades por chave, `redeem_by` (prazo para resgate), `grant_days` (duração da concessão — sugestão para o beta: 90 dias), rótulo identificando o ciclo/testador e o motivo;
2. Confirme com o código TOTP (step-up obrigatório);
3. Copie a chave gerada e entregue ao convidado pelo canal combinado. A chave é de uso único por resgate.

Para convidados dentro da franquia gratuita, pule esta etapa.

### 3.2 Jornada do convidado

1. **Criar a conta** em `https://portal.anducore.com` → cadastro → confirmar o e-mail pelo link recebido;
2. **Gerar código de ativação** em `#/conta` → Códigos de ativação → novo código;
3. **Baixar o instalador do servidor** em `#/conta` → Downloads (MSI Windows ou DEB Linux, conforme a plataforma do servidor);
4. **Instalar o servidor** — o MSI exibe o EULA `beta-1` integral na tela de aceite (nos DEBs o documento fica em `/usr/share/doc/dmc-server/`); instalar aceitando significa aceitar a versão contratual vigente;
5. **Ativar** o servidor com o código gerado no passo 2 — a instalação recebe a franquia gratuita de 5 dispositivos;
6. **Resgatar a chave promocional** (se recebeu uma) em `#/conta` → Assinaturas → resgatar chave, escolhendo a instalação — a capacidade entra no próximo token de licença;
7. **Instalar agentes** nos dispositivos gerenciados (MSI Windows com propriedades de enrollment ou DEB Linux com `/etc/dmc/dmc-agent.json`);
8. **Usar e reportar** — Bug Reports e Feature Requests pelo formulário em `#/suporte`, que chega como e-mail em `support@anducore.com` com o tipo no assunto e a conta vinculada quando autenticado.

### 3.3 Registro operacional do convite

Para cada convidado, anote no painel interno (**Notas de suporte** da conta, `#/admin` → pesquisar conta): data do convite, chave emitida (prefixo), capacidade concedida e canal de contato. Isso cria o histórico auditado por conta sem planilha paralela.

## 4. Acompanhamento durante o beta

| Rotina | Onde | Frequência sugerida |
|---|---|---|
| Métricas agregadas (contas, instalações, concessões, MRR) | `#/admin` → visão geral | Diária na primeira semana |
| Sinais de abuso (past_due, rajadas, revogações, volume incomum) | `#/admin` → sinais de abuso | Diária |
| Fila de webhooks Paddle não processados | `#/admin` → webhooks | Diária — reprocessar com step-up quando houver falha |
| Caixa `support@anducore.com` (Bug Reports / Feature Requests) | E-mail | A cada report; responder pelo canal de contato do testador |
| Notas de suporte por conta | `#/admin` → detalhe da conta | Após cada contato relevante |
| Saúde da VPS/monitor `portal-monitor` | Alertas automáticos | Reativo |

## 5. Encerramento ou suspensão de um testador

- **Revogar chave promocional**: `#/admin` → Chaves promocionais → revogar (step-up) — a concessão para de valer na próxima renovação de token;
- **Revogar instalação**: `#/admin` → instalação → `REVOGAR` + motivo + TOTP — encerra as licenças ativas daquela instalação;
- **Conta que pede exclusão**: o próprio testador executa em `#/conta/dados` — o fluxo anonimiza imediatamente e retém registros fiscais/operacionais por 1 ano;
- Documente o motivo na nota de suporte da conta antes da ação.

## 6. Limitações conscientes do beta

- Sem venda real: o checkout de produção permanece inativo até a verificação da conta Paddle live;
- Sem NF-e: a operação é pessoa física (CPF); o Paddle, quando ativo, emite fatura/recibo próprio;
- O formulário de suporte não recebe anexos — peça logs/capturas por e-mail após a triagem;
- A tradução do EULA acompanha a revisão jurídica — a versão vigente é pt-BR;
- KMS/HSM e backups em object storage seguem adiados para a porta 1.0.0 com controles compensatórios documentados.

## 7. Checklist de abertura do beta

1. Versão alvo publicada no portal (artefatos + portal-api/portal-web) e health `ok`;
2. Rodada do monitor sem falhas e backup recente verificado;
3. Ao menos uma chave promocional de teste resgatada ponta a ponta numa conta de laboratório;
4. Formulário de suporte testado de ponta a ponta (envio real chegando na caixa);
5. Lista de convidados definida com e-mail e capacidade pretendida por testador;
6. Primeiro convidado acompanhado de perto na jornada completa (conta → instalação → ativação → primeiro agente) antes de convidar os demais.
