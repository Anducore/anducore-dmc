# Runbook — disaster recovery e migração de VPS do portal

Este runbook consolida em sequência única o procedimento completo de **reconstruir o portal comercial do zero em uma VPS nova** — seja por desastre (perda inesperada da VPS atual) seja por migração planejada para outro provedor. Ele amarra em ordem as peças que estão detalhadas em `docs/runbooks/portal-api-desenvolvimento.md` (seções 6.11.x) e automatiza o máximo possível via Ansible em `infra/portal/ansible/`.

**Estado de validação:** os componentes individuais são validados — playbook de provisionamento convergente/idempotente na VPS real (2026-12-13), restauração de banco testada com contagens idênticas (2026-12-13), backup externo por e-mail verificado com SHA-256 (2026-12-13). A automação de segredos/artefatos do `playbook.yml` e o `restore.yml` foram implementados em 2026-12-18 e **ainda não foram exercitados em máquina real** — a primeira execução de ensaio bare-metal deve validá-los e este runbook deve ser corrigido com o que for aprendido.

## 1. Pré-requisitos de custódia (verificar ANTES de precisar)

Sem estes itens, a reconstrução é impossível ou degradada. Todos ficam fora da VPS, na estação do operador (`C:\Users\andre\.anducore\`) e idealmente também em cofre de senhas/cópia offline:

1. **Chave privada Ed25519 de assinatura de licenças** (`portal-license-signing-private-key`) — sem ela, novas licenças não podem ser assinadas com a identidade atual e as instalações dos clientes deixam de validar ao fim da tolerância offline de 30 dias.
2. **Chave privada age dos backups** (`portal-backup-age-private-key`) — sem ela, TODOS os backups são irrecuperáveis.
3. **Backups recentes acessíveis** — cópia diária cifrada por e-mail na caixa `support@anducore.com` (fase beta); verifique periodicamente que as mensagens chegam e o anexo baixa íntegro. Um backup local adicional em mídia externa é recomendado antes de migrações planejadas.
4. **Senhas/credenciais operacionais** — SMTP key do relay transacional Brevo (regenerável no painel Brevo em Settings → SMTP & API, então a perda não é crítica), chave de API e webhook secret Paddle, senha do PostgreSQL (gerável novamente, ver seção 3.3), acesso SSH à VPS nova.
5. **Checkout atualizado deste repositório** na estação de controle, incluindo `dist/portal-artifacts/` com o catálogo atual de instaladores.
6. **Chave privada SSH de acesso operacional à VPS** — o acesso de produção é o usuário `ubuntu` (sudo NOPASSWD) com autenticação exclusiva por chave; root é bloqueado pelo hardening (`PermitRootLogin no`) por design, para qualquer método. Toda chave de controle gerada deve ser custodiada na estação/cofre **como parte da operação que a cria**: em 2026-12-20 a chave `anducore-ansible-control` gerada na sessão efêmera da migração não existia mais em lugar nenhum e o acesso foi restabelecido pelo rescue system da Contabo (incidente completo em `docs/decisions/problemas-e-solucoes.md`). A chave operacional vigente é `chave-deploy-portal`, custodiada em `~/.ssh/chave-deploy-portal` na estação de trabalho. **Caminho determinístico de recuperação de acesso:** painel Contabo → VPS → More → Rescue System — boot de Linux live por rede com senha definida no ato, independente de qualquer componente do guest; montar `/dev/sda1`, reparar `/home/ubuntu/.ssh/authorized_keys` no disco real e reiniciar (o reboot simples encerra o rescue e retorna ao sistema normal).

Opcionalmente, centralize os segredos em `infra/portal/ansible/group_vars/all/vault.yml` cifrado com Ansible Vault (modelo em `vault.yml.example`) — assim o próprio vault cifrado passa a ser a fonte central restaurável, em vez de arquivos avulsos.

## 2. Visão geral do procedimento

1. Contratar/criar a VPS nova (Ubuntu 24.04, x86 ou ARM64, mínimo recomendado 2 vCPU/4 GB RAM/50 GB) e liberar TCP 80/443 na camada de rede do provedor.
2. Provisionar acesso SSH inicial com sudo (chave pública).
3. Executar o `playbook.yml` — converge a máquina inteira: Docker, firewall, diretórios, compose, systemd, segredos (vault) e artefatos.
4. Ajustar o `.env` para o domínio de ensaio ou produção.
5. Restaurar o banco com `restore.yml` a partir do backup mais recente.
6. Validar ponta a ponta (checklist da seção 6).
7. Somente na migração definitiva: cutover de DNS e validação externa final.
8. Manter a VPS antiga de standby por alguns dias antes de desligar (rollback trivial).

**Janela e impacto:** a tolerância offline de licenciamento é de 30 dias e os tokens técnicos têm validade de 7 dias com renovação automática. Uma indisponibilidade do portal de horas ou até poucos dias **não afeta os servidores DMC dos clientes em operação** — afeta apenas ativações novas, compras e o acesso à área do cliente. Não há pressa de minutos; há pressa de dias.

## 3. Provisionamento da VPS nova

### 3.1 Requisitos ao provedor

- Ubuntu 24.04 limpo; arquitetura indiferente (as imagens Docker são compiladas nativamente; o primeiro build em x86 novo leva alguns minutos a mais);
- IPv4 dedicado incluso (obrigatório para ACME/Let's Encrypt, webhooks Paddle e renovação de licenças dos clientes);
- 80/443 liberados na camada de firewall do provedor (painel/security group);
- reinstall de OS self-service (valioso durante ensaios);
- acesso SSH com usuário sudo sem senha, ou configure-o antes do Ansible.

### 3.2 Inventário e primeira convergência

Na estação de controle (Linux/macOS/WSL com ansible-core ≥ 2.16 e coleção `ansible.posix`):

```bash
cd infra/portal/ansible
cp inventory.example.ini inventory.ini   # ajuste ansible_host, ansible_user e a chave
```

Se usar o vault centralizado (recomendado):

```bash
cp group_vars/all/vault.yml.example group_vars/all/vault.yml
$EDITOR group_vars/all/vault.yml          # preencha os valores reais
ansible-vault encrypt group_vars/all/vault.yml
```

Ative as funcionalidades de reconstrução por variáveis de linha de comando:

```bash
ansible-playbook playbook.yml --ask-vault-pass \
  -e portal_write_secrets=true \
  -e portal_sync_artifacts=true
```

O que acontece nessa execução:

- pacotes base, repositório oficial Docker, Docker + Compose, grupo docker;
- regras iptables (template validado por `iptables-restore --test`);
- estrutura `/opt/anducore-portal` e `/opt/anducore-dmc`;
- sincronização do repositório a partir do nó de controle;
- instalação de compose/Caddyfile/unidade systemd;
- **sincronização dos artefatos** de `dist/portal-artifacts/` com `--chown=root:10001` e verificação automática de presença/tamanho/SHA-256 contra o manifesto ativo (`files/verify_artifacts.py`) — a execução falha se qualquer arquivo estiver ausente ou corrompido;
- **gravação dos segredos** a partir do vault em `/opt/anducore-portal/secrets/` com `root:10001`/0640 (somente variáveis definidas no vault; sem exposição em logs);
- `.env` inicial criado por template **somente se inexistente**;
- build nativo das imagens e subida da stack com espera do health interno.

Se não usar vault para os segredos, restaure-os manualmente em `/opt/anducore-portal/secrets/` conforme o inventário da seção 6.11.1 do runbook principal **antes** de rodar o playbook — ele falha com orientação clara se os obrigatórios estiverem ausentes.

### 3.3 O `.env` e a senha do PostgreSQL

O `.env` criado na primeira execução usa `portal_postgres_password` (defina no vault; nunca em `vars.yml`). **A senha NÃO precisa ser a mesma da VPS anterior**: `pg_dump` não carrega senhas de roles — a senha efetiva é a definida no primeiro boot do container PostgreSQL da máquina nova, e o portal-api usa a mesma do `.env`.

Para o **ensaio**, ajuste em `vars.yml` antes da primeira convergência (ou no `.env` depois de gerado):

- `portal_site_address`: domínio temporário (ex.: `portal-teste.anducore.com`, com DNS apontado para a VPS nova) — o Caddy emite certificado próprio automaticamente;
- `portal_public_url` (usada também como issuer): `https://portal-teste.anducore.com`;
- `portal_canonical_host`: `portal-teste.anducore.com` e `portal_redirect_hosts: redirect-disabled.invalid` quando não houver redirecionamentos.

Se preferir ensaiar sem criar DNS temporário, é possível manter `PORTAL_SITE_ADDRESS=:80` e cookies não seguros somente em rede controlada — mas prefira o subdomínio HTTPS, que exercita o caminho real de produção inclusive ACME. Depois de qualquer edição manual do `.env`, recrie os serviços com `sudo docker compose up -d` em `/opt/anducore-portal`.

## 4. Restauração do banco

Com a stack no ar (banco vazio recém-inicializado), obtenha o backup mais recente:

- **migração planejada:** force um backup fresco na VPS de origem (`sudo docker exec anducore-portal-backup /usr/local/bin/backup.sh`) minutos antes e copie o arquivo `/opt/anducore-portal/backups/hourly/portal-<ts>.pgdump.age` para a estação de controle, ou use a cópia diária recebida por e-mail;
- **desastre:** use o anexo diário mais recente da caixa `support@anducore.com` (perda máxima de 24 h de dados comerciais — contas, ativações e compras posteriores ao backup precisarão de conciliação manual; os servidores DMC ativados não são afetados).

Execute a partir do nó de controle:

```bash
# 1) validação em banco de teste — não interrompe nada
ansible-playbook restore.yml \
  -e portal_backup_file=/caminho/portal-<ts>.pgdump.age \
  -e portal_age_private_key_file=/caminho/portal-backup-age-private-key \
  -e portal_restore_test_mode=true

# 2) restauração real (recria o banco 'portal' do zero)
ansible-playbook restore.yml \
  -e portal_backup_file=/caminho/portal-<ts>.pgdump.age \
  -e portal_age_private_key_file=/caminho/portal-backup-age-private-key \
  -e portal_restore_confirm=RESTAURAR
```

O playbook copia backup e chave para dentro do container `portal-backup` somente durante a execução, para o `portal-api` (modo produção), executa o `restore.sh` versionado, reporta contagens exatas das tabelas centrais (accounts, installations, licenses, activation_codes, sessions, audit_events), religa o serviço, aguarda o health e **remove a chave privada e os temporários do container e do host mesmo em caso de falha**. No modo teste, compare as contagens com a produção e descarte o banco de teste conforme a instrução exibida ao final.

No Windows, o caminho da chave age visto do WSL é tipicamente `/mnt/c/Users/andre/.anducore/portal-backup-age-private-key`.

## 5. Artefatos de download

Com `portal_sync_artifacts=true` a reposição já ocorreu na convergência. Se preferir ou precisar refazer manualmente, siga o fluxo operacional do runbook principal (cópia com `root:10001`/0640, validação do manifesto antes do rename atômico). Confira sempre o resultado do verificador — qualquer divergência de SHA-256 invalida o catálogo para os clientes e precisa ser resolvida antes do cutover.

## 6. Checklist de validação ponta a ponta

Execute na ordem, anotando qualquer falha para correção do procedimento:

1. **Health:** `https://<dominio>/api/v1/health` externo responde `{"status":"ok",...}` com a versão esperada; TLS válido emitido pelo Let's Encrypt.
2. **Site:** homepage pública carrega; redirecionamentos `anducore.com`/`www` (quando aplicável) funcionam.
3. **Conta real:** login de uma conta migrada; visão geral, instalações e licenças exibem os dados restaurados; MFA funciona (segredos TOTP estão no banco).
4. **E-mail:** solicitar reenvio de confirmação ou recuperação em conta de teste descartável — a mensagem deve chegar via relay transacional configurado (Brevo na fase beta; confira `PORTAL_SMTP_HOST` no `.env`).
5. **Downloads:** catálogo autenticado lista os artefatos; download real de um item completa e o SHA-256 confere.
6. **Machine-to-machine:** com credencial de uma instalação de teste, `/server-updates/latest` responde a versão correta e o download inicia com `X-Checksum-Sha256`.
7. **Ativação de ponta a ponta:** um servidor DMC de laboratório consegue ativar/renovar licença contra o portal reconstruído — esta é a validação definitiva de que a chave de assinatura migrada está correta.
8. **Painel interno:** login `#/admin` do operador funciona (o MFA já configurado está no banco restaurado).
9. **Backups:** forçar `backup.sh` manual na máquina nova, verificar `last-backup.json` com `success` e a chegada da cópia por e-mail — prova de que a chave pública age está correta e o ciclo de proteção foi restabelecido na nova máquina.
10. **Monitoramento:** rodada manual do `portal-monitor` com verificações `ok`; após a gravação intencional dos segredos, renove a baseline de integridade com `sudo docker exec anducore-portal-monitor rm /monitor-status/secrets.baseline` (ela é recriada automaticamente na próxima rodada).

## 7. Cutover definitivo (somente migração final)

1. Reduza o TTL do DNS de `portal.anducore.com` (e dos hosts de redirect) com antecedência, se o provedor de DNS permitir.
2. Congele alterações comerciais relevantes por alguns minutos, force backup final na VPS antiga e restaure-o na nova (seção 4) — é a única janela com risco de perda de dados (contas/compras criadas entre o backup anterior e o cutover).
3. Ajuste o `.env` da VPS nova para os domínios de produção (`portal.anducore.com` como canônico, redirects, `PORTAL_PUBLIC_URL`/issuer HTTPS) e recrie os serviços.
4. Troque o DNS: `portal.anducore.com`, `anducore.com` e `www.anducore.com` passam a apontar para o IP novo.
5. Valide de um ponto externo real (não da própria VPS): emissão do certificado, health, login, renovação machine-to-machine. O desafio ACME exige que 80/443 estejam alcançáveis publicamente.
6. **Nada muda no Paddle**: os webhooks apontam para `https://portal.anducore.com/...` por domínio — o cutover de DNS preserva a configuração sem retoques no painel Paddle.
7. Reexecute o checklist da seção 6 completo no domínio de produção.
8. Mantenha a VPS antiga ligada (ou pelo menos preservada) por alguns dias. Rollback: reverter o DNS e o ambiente antigo volta a operar — mas dados criados na máquina nova nesse ínterim precisam ser conciliados; decida rápido.
9. Encerrado o standby, desligue/libere a VPS antiga e registre a migração no `CHANGELOG.md` e em `docs/project/marcos-alcancados.md`.

## 8. Falhas conhecidas e armadilhas

Itens marcados com ✅ foram observados e corrigidos no primeiro ensaio real (VPS Contabo x86, dezembro/2026 — ver seção 9).

- **ACME/Let's Encrypt não emite:** quase sempre é 80/443 não alcançáveis externamente (camada de rede do provedor ou iptables) ou DNS ainda não propagado. Acesso pela mesma rede local pode funcionar por NAT loopback mesmo quando a Internet não entra — teste de fora.
- **iptables de imagem customizada do provedor:** algumas imagens Ubuntu de cloud trazem `/etc/iptables/rules.v4` com `REJECT` final; o template do playbook já considera o cenário Oracle — revise `templates/rules.v4.j2` ao mudar de provedor e valide com teste externo.
- **Primeiro build lento:** a compilação nativa das quatro imagens em VPS de 2 vCPU pode levar dezenas de minutos; é normal e ocorre uma única vez por máquina.
- **Baseline de integridade dos segredos:** o monitor alerta divergência após a gravação intencional — é esperado; renove a baseline como indicado no item 10 do checklist.
- **Paddle em sandbox vs produção:** confira `PORTAL_PADDLE_ENVIRONMENT` e os preços no `.env`/vault da máquina nova — não misture credenciais de ambientes.
- **Nunca deixe a chave privada age no servidor:** o `restore.yml` remove automaticamente; se fizer qualquer passo manual, aplique a mesma regra.
- ✅ **`ansible.cfg` ignorado em `/mnt/c` (WSL):** o Ansible se recusa a ler configuração em diretório world-writable — sem ela, `become` não se aplica e o playbook falha no `apt`. Solução: copie `ansible.cfg` para `~/ansible.cfg` no home nativo do WSL, ajuste o caminho do `inventory` para absoluto e exporte `ANSIBLE_CONFIG=~/ansible.cfg` em todas as execuções.
- ✅ **rsync ≥ 3.4 quebra `--rsync-path=sudo rsync`:** o sender novo divide os argumentos de forma incompatível e o `sudo` remoto recebe `--server` como opção própria ("unrecognized option"). O playbook instala `/usr/local/bin/rsync-sudo` no destino e usa esse wrapper — não reverta para a forma inline.
- ✅ **`vars_files` com precedência maior que `host_vars`:** versões antigas do playbook carregavam `group_vars/all/vars.yml` via `vars_files`, o que tornava impossível sobrescrever qualquer default por host (segredos e artefatos ficavam desativados silenciosamente). Nunca reintroduza `vars_files` para group_vars — o inventário já os carrega com a precedência correta.
- ✅ **`netfilter-persistent` não aceita `reload` no Ubuntu 24.04:** o handler original com `state: reloaded` falhava ("Job type reload is not applicable") — e nunca se notou na Oracle porque o firewall de lá foi aplicado manualmente antes do Ansible existir. Corrigido para `restarted` + `flush_handlers` imediato. Lição central do ensaio: convergência validada na máquina já existente não prova reprodução em máquina nova.
- ✅ **`netfilter-persistent save` é operação destrutiva de configuração:** sobrescreve `/etc/iptables/rules.v4` com o estado vivo (majoritariamente regras do Docker). Nunca execute como "diagnóstico" — o template do Ansible é autoritativo e seria destruído.
- ✅ **Price IDs e client token Paddle eram estado oculto de produção:** existiam apenas no `.env` manual da VPS Oracle; sem eles o portal-api entra em loop de restart ("configuração Paddle incompleta"). Agora estão em `group_vars/all/vars.yml` (não são segredos — são visíveis no navegador no checkout).
- ✅ **Custódia de artefatos estava incompleta na estação:** a cópia local tinha 6 de 24 itens publicados. A sincronização de custódia produção→estação foi executada no ensaio; repita-a sempre que publicar versão nova (ou aceite que versões antigas indisponíveis na estação não serão repostas em DR — o `delete:false` preserva o que já estiver no destino).
- **`.env` com `force:false`:** se uma convergência gerar o `.env` com valores errados (ex.: variáveis de host ignoradas), corrija a causa e **remova o arquivo manualmente** antes de reexecutar — o playbook não sobrescreve por design.
- **Reinstalação de OS na Contabo não troca o IPv4** (observado no ensaio, apesar do aviso do painel); o sshd reinstalado volta a aceitar senha root — o bootstrap precisa ser refeito após cada reinstall.
- **Efeito colateral benigno do ensaio:** a VPS de teste também executa backups horários e os envia por e-mail como a produção — esperado; ao desativar o ensaio, os e-mails cessam.
- ✅ **Reiniciar `netfilter-persistent` com Docker ativo derruba as cadeias dinâmicas do Docker:** o `iptables-restore` do template substitui a tabela filter inteira e apaga as chains `DOCKER*` que o daemon criou — containers passam a falhar ao iniciar com "No chain/target/match by that name". No boot normal não há problema (netfilter sobe antes do Docker), mas em reload manual/convergência o reparo é `sudo systemctl restart docker` e subir o compose novamente. Observado no cutover de 2026-12-19.
- **Cache DNS do `systemd-resolved` após cutover:** a VPS nova pode continuar resolvendo o domínio de produção para o IP da VPS antiga mesmo depois de resolvedores públicos já apontarem o endereço novo; nesse caso as verificações externas/TLS do `portal-monitor` falham embora o serviço esteja íntegro. Compare `resolvectl query <domínio>` com `dig +short @8.8.8.8 <domínio> A` e execute `sudo resolvectl flush-caches` antes de suspeitar de aplicação, certificado ou firewall. Observado na primeira publicação pós-cutover (0.2.29, 2026-12-19).

## 10. Cutover definitivo executado (2026-12-19)

A migração final Oracle Cloud → Contabo foi concluída nesta data, após o ensaio validado da seção 9:

1. Backup fresco forçado na Oracle (`portal-20261219T184011Z.pgdump.age`) e restaurado na Contabo minutos depois com `restore.yml`; contagens verificadas **idênticas** à produção ao vivo (accounts=7, installations=6, licenses=28, activation_codes=10, audit_events=238).
2. `host_vars/vps-contabo` ajustado para os domínios de produção e convergência final `failed=0` — `.env` regenerado com `portal.anducore.com`/`anducore.com`/`www.anducore.com`.
3. DNS na HostGator apontado para `VPS-PORTAL`; o registro `portal` propagou para resolvedores públicos em minutos e o Caddy emitiu os certificados Let's Encrypt de produção automaticamente.
4. Portal de produção validado no ar na Contabo: health 200 com a versão correta, certificado válido `CN=portal.anducore.com`, chave pública de licenciamento byte-idêntica.
5. **VPS Oracle em standby:** o serviço `anducore-portal` foi parado (mas não desligado nem destruído) para eliminar escrita split-brain por clientes com DNS em cache — rollback, se necessário, é religar o serviço e reverter o DNS. Manter assim por alguns dias antes da liberação definitiva; dados criados na Contabo nesse ínterim precisariam ser conciliados em caso de rollback tardio.
6. Baseline de integridade dos segredos do monitor renovada na máquina nova conforme o passo 10 do checklist.
7. Pendências de encerramento: remover o registro DNS `portal-teste.anducore.com` quando o ambiente de ensaio for desmontado, liberar a VPS Oracle após o standby e registrar o marco em `docs/project/marcos-alcancados.md`.

## 9. Evidência do primeiro ensaio real (Contabo, dezembro/2026)

Reconstrução completa validada em VPS Contabo Cloud VPS 4 (x86_64, 4 vCPU, 8 GB, Ubuntu 24.04), partindo de reinstalação limpa do sistema operacional:

1. Convergência final `ok=28 changed=4 failed=0`; todas as imagens compiladas nativamente para x86 sem nenhum ajuste de Dockerfile.
2. HTTPS público em `https://portal-teste.anducore.com` com certificado Let's Encrypt emitido automaticamente na primeira subida do Caddy.
3. Restauração em modo teste e em modo produção executadas com backup real criptografado: contagens fiéis ao snapshot (accounts=7, installations=6, licenses=27, activation_codes=10, audit_events=228 — diferenças para a produção ao vivo correspondem a atividade posterior ao backup).
4. **Identidade criptográfica preservada:** a chave pública de licenciamento servida pela VPS reconstruída é byte-idêntica à da produção — licenças assinadas antes ou depois da migração são intercambiáveis.
5. Downloads respondem 401 sem autenticação; health público `{"status":"ok","version":"0.2.3"}`; firewall ativo idêntico ao de produção (sem cadeias específicas da Oracle graças ao template multi-provedor).
6. Ciclo de backup restabelecido na máquina nova: primeiro backup horário executado automaticamente minutos após a convergência.

7. **Validações interativas confirmadas no mesmo dia**: login do painel interno `#/admin` com MFA do operador (banco restaurado), entrega real de e-mail transacional via Titan e — a validação definitiva de licenciamento — **ativação ponta a ponta de um servidor DMC de laboratório contra o portal reconstruído**: conta descartável criada pela API pública, código de ativação emitido pela área do cliente, servidor DMC 0.2.28 efêmero (processo portátil, sem instalação) apontado para o portal de ensaio completou `POST /license/activate` com estado `valid` e renovação machine-to-machine com incremento de `license_version` — prova de que a cadeia inteira (conta → código → prova de posse Ed25519 → emissão de token → verificação pela chave embutida → renovação) opera na máquina reconstruída. O ambiente do servidor de teste foi removido sem deixar nada instalado; a conta de teste `labteste-dr@anducore.com` e sua instalação permanecem no banco do ambiente de ensaio como registro e não existirão na produção após o cutover (que restaura backup fresco da Oracle).

Itens do checklist da seção 6 dependem de interação do operador e devem ser reconfirmados no domínio de produção após o cutover.
