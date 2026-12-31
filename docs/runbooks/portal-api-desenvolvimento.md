# Runbook — desenvolvimento e implantação do portal

Este runbook descreve como executar, testar, implantar e evoluir o portal comercial mínimo e o serviço de licenciamento do Anducore DMC. Ele cobre o ambiente operacional atual em VPS Oracle Cloud e o modo laboratorial legado em VM doméstica.

## 1. Escopo implementado neste marco

O `apps/portal-api/` já possui:

- contas comerciais com senha Argon2id;
- sessões em cookie HttpOnly e proteção CSRF por cabeçalho;
- MFA TOTP obrigatório para operações autenticadas de licenciamento;
- confirmação de e-mail por token de uso único e recuperação de senha com invalidação das sessões antigas;
- criação e listagem de códigos de ativação de instalações, exigindo e-mail confirmado;
- listagem autenticada de instalações ativadas e da licença mais recente de cada uma;
- revogação manual de instalações e preparação de migração controlada, ambas exigindo e-mail confirmado, sessão verificada por MFA, novo código TOTP e confirmação textual;
- endpoint público de ativação de servidores DMC;
- identidade criptográfica Ed25519 da instalação e prova de posse na ativação;
- concessão transacional da franquia gratuita de cinco dispositivos a uma única instalação ativa por conta, com consumo de código, criação da instalação e primeira licença confirmados ou revertidos juntos;
- emissão de licenças como JWS/JWT compactos Ed25519/EdDSA com validade técnica de sete dias;
- credencial secreta de instalação para renovação;
- recuperação/idempotência da ativação da mesma instalação com rotação da credencial de renovação;
- renovação com incremento monotônico de `license_version`;
- catálogo comercial interno em USD para licença individual e pacotes 10/50/100, mensais ou anuais;
- checkout Paddle criado server-side com price ID/quantidade iniciais, reconciliação da quantidade real por webhooks e página pública `/checkout` usando Paddle.js;
- webhooks Paddle verificados por assinatura, persistidos e processados idempotentemente com proteção contra eventos fora de ordem;
- composição da capacidade por franquia gratuita e assinaturas elegíveis, refletida no `device_limit` dos próximos tokens de licença;
- visão autenticada de capacidade, pedidos e assinaturas, com cancelamento da renovação ao fim do ciclo após novo TOTP;
- tolerância comercial de sete dias para assinaturas `past_due` e notificações essenciais de billing por e-mail;
- publicação da chave pública de verificação;
- persistência PostgreSQL com migrações embutidas;
- catálogo autenticado de artefatos de produto com validação de manifesto, tamanho e SHA-256 antes da disponibilização;
- download autenticado de instaladores publicados operacionalmente, com auditoria da solicitação;
- auditoria comercial inicial, incluindo ator interno em ações administrativas;
- painel administrativo interno em `/api/v1/admin/*` com usuários/sessões próprios, papéis `viewer`/`operator`, MFA TOTP obrigatório, pesquisa/detalhe operacional e revogação interna com step-up;
- bootstrap controlado do primeiro usuário interno e comando operacional do próprio binário para provisionar usuários adicionais;
- contrato em `contracts/openapi/portal-api-v1.yaml`;
- artefatos mínimos de implantação Linux/Docker em `infra/portal/docker/`.

A interface web do portal (`apps/portal-web/`) foi reestruturada como vitrine comercial, área do cliente e painel administrativo interno. O site público possui homepage, segurança/LGPD, evolução do produto, suporte, sobre nós, central de ajuda e planos/preços em tema ciano/branco. A área autenticada mantém cadastro, login/logout, configuração/verificação de MFA TOTP, confirmação de e-mail, solicitação/confirmação de recuperação de senha, visão geral da conta, emissão e listagem de códigos de ativação, listagem de instalações/licenças, ações confirmadas de revogação/migração, downloads autenticados de artefatos publicados e a página **Assinaturas** para compra/cancelamento de capacidade adicional. Ela possui seleção de aparência claro/escuro/sistema. O painel interno `#/admin` usa autenticação separada e oferece pesquisa/detalhe de contas e instalações, billing/licenças/auditoria relacionados, revogação operacional por usuário `operator` com step-up TOTP, métricas comerciais agregadas, triagem de sinais de abuso, notas de suporte, fila e reprocessamento de webhooks, backup manual e chaves promocionais. Alteração de método de pagamento pela área do cliente, upload/administração de artefatos pela interface, abertura de chamados, alteração de e-mail, recuperação de MFA por suporte e gestão completa de usuários internos pela interface continuam fora deste marco.

Estrutura de rotas implementada:

- públicas: `#/`, `#/seguranca`, `#/evolucao`, `#/suporte`, `#/sobre`, `#/ajuda` e `#/planos`; adicionalmente `/checkout` é rota real da SPA usada como payment link do Paddle e lê `_ptxn` da query string;
- autenticação: `#/entrar`, `#/criar-conta`, `#/solicitar-recuperacao`, `#/recuperar-senha` e `#/confirmar-email`;
- conta autenticada: `#/conta`, `#/conta/codigos`, `#/conta/instalacoes`, `#/conta/downloads` e `#/conta/assinaturas`;
- administração interna: `#/admin`, sem link público e com cookie/sessão independentes da conta do cliente;
- compatibilidade: `#/codigos` e `#/instalacoes` são canonicalizados para as rotas equivalentes sob `#/conta`.

## 2. Pré-requisitos

- Go 1.27 ou superior;
- PostgreSQL 16 ou superior acessível localmente;
- Node.js 22 ou superior e npm para o portal-web;
- Windows PowerShell para usar `tools/dev.ps1`, quando aplicável.

Crie um banco e usuário de desenvolvimento conforme sua política local. O exemplo de configuração usa:

```text
postgres://portal:portal@127.0.0.1:5432/portal?sslmode=disable
```

Não use essa senha em ambiente real.

## 3. Chaves de licenciamento

Em `environment` igual a `development` ou `test`, se nenhuma chave for configurada, o portal gera um par Ed25519 temporário em memória a cada inicialização. Isso é útil apenas para desenvolvimento descartável; tokens emitidos antes do reinício deixam de ser verificáveis pela nova chave se a chave antiga não for preservada.

Para gerar um par estável de desenvolvimento:

```powershell
go run ./tools/signing/cmd/dmc-license-keygen -kid dev-key-1
```

Também é possível gravar os artefatos diretamente em arquivos novos, evitando exibir a chave privada no terminal:

```powershell
go run ./tools/signing/cmd/dmc-license-keygen -kid dev-key-1 -private-out tmp/license-private.key -public-out tmp/license-public.key
```

Os arquivos de saída não são sobrescritos por segurança; remova-os conscientemente antes de gerar outro par. Na saída padrão ou nos arquivos gerados:

- a chave privada em base64url deve ser configurada somente no portal, preferencialmente por gerenciador de segredos ou arquivo com permissão restrita;
- a chave pública em base64url deve ser configurada no servidor DMC para verificação dos tokens em desenvolvimento/laboratório.

Nunca commite chaves privadas reais no repositório. Nos builds operacionais Windows do servidor, a chave pública do portal de produção é embutida a partir de `tools/signing/license-portal-production-public-key.txt`; esse arquivo não é secreto, mas passa a ser uma âncora de confiança de release. Se a chave operacional for rotacionada, a distribuição da nova chave pública aos servidores precisa ser planejada antes da troca da chave privada de assinatura.

## 4. Configuração

Modelo em `apps/portal-api/configs/portal-api.example.json`:

- `http_address`: endereço de escuta HTTP;
- `database_url`: DSN PostgreSQL;
- `environment`: ambiente lógico;
- `public_url`: URL pública do portal;
- `log_level`: `debug`, `info`, `warn` ou `error`;
- `secure_cookies`: deve ser `true` atrás de HTTPS;
- `issuer`: emissor (`iss`) dos tokens;
- `license_key_id`: `kid` da chave ativa;
- `license_signing_private_key`: chave privada Ed25519 em base64url, somente para desenvolvimento controlado;
- `license_signing_private_key_file`: alternativa por arquivo protegido;
- `email_delivery`: `disabled`, `log`, `smtp` ou `postmark`;
- `email_from`: remetente dos e-mails transacionais;
- `postmark_server_token`: token do servidor Postmark, somente para desenvolvimento controlado;
- `postmark_server_token_file`: alternativa por arquivo protegido para o token do Postmark;
- `smtp_host`/`smtp_port`: servidor e porta SMTP;
- `smtp_username`: conta/usuário SMTP, quando autenticação for exigida;
- `smtp_password`: senha SMTP direta, somente para desenvolvimento controlado;
- `smtp_password_file`: alternativa por arquivo protegido para a senha SMTP;
- `smtp_tls_mode`: `starttls` — padrão —, `tls` ou `none` somente para relay local confiável;
- `artifacts_dir`: diretório contendo `manifest.json` e `files/` dos artefatos publicados para download;
- `paddle_environment`: `disabled`, `sandbox` ou `production`;
- `paddle_api_base_url`: override opcional da API Paddle, principalmente para testes;
- `paddle_client_token`: token client-side público usado pelo Paddle.js na página `/checkout`;
- `paddle_checkout_url`: override opcional da URL aprovada de checkout; por padrão, `public_url` + `/checkout`;
- `paddle_api_key`/`paddle_api_key_file`: API key secreta do Paddle;
- `paddle_webhook_secret`/`paddle_webhook_secret_file`: segredo do destino de notificação Paddle;
- `paddle_price_device_monthly`, `paddle_price_device_annual`, `paddle_price_pack10_monthly`, `paddle_price_pack10_annual`, `paddle_price_pack50_monthly`, `paddle_price_pack50_annual`, `paddle_price_pack100_monthly`, `paddle_price_pack100_annual`, `paddle_price_unlimited_monthly` e `paddle_price_unlimited_annual`: price IDs recorrentes correspondentes ao catálogo interno;
- `internal_admin_bootstrap_email`: e-mail do primeiro usuário interno, usado somente quando `internal_users` está vazio;
- `internal_admin_bootstrap_display_name`: nome exibido do usuário bootstrap; padrão operacional “Administração Anducore” quando vazio;
- `internal_admin_bootstrap_password`/`internal_admin_bootstrap_password_file`: senha inicial do bootstrap interno, preferencialmente por arquivo protegido; ambos são ignorados quando já existe qualquer usuário interno.

Overrides por ambiente:

- `PORTAL_CONFIG`
- `PORTAL_HTTP_ADDRESS`
- `PORTAL_DATABASE_URL`
- `PORTAL_ENVIRONMENT`
- `PORTAL_PUBLIC_URL`
- `PORTAL_LOG_LEVEL`
- `PORTAL_SECURE_COOKIES`
- `PORTAL_ISSUER`
- `PORTAL_LICENSE_KEY_ID`
- `PORTAL_LICENSE_SIGNING_PRIVATE_KEY`
- `PORTAL_LICENSE_SIGNING_PRIVATE_KEY_FILE`
- `PORTAL_EMAIL_DELIVERY`
- `PORTAL_EMAIL_FROM`
- `PORTAL_POSTMARK_SERVER_TOKEN`
- `PORTAL_POSTMARK_SERVER_TOKEN_FILE`
- `PORTAL_SMTP_HOST`
- `PORTAL_SMTP_PORT`
- `PORTAL_SMTP_USERNAME`
- `PORTAL_SMTP_PASSWORD`
- `PORTAL_SMTP_PASSWORD_FILE`
- `PORTAL_SMTP_TLS_MODE`
- `PORTAL_ARTIFACTS_DIR`
- `PORTAL_PADDLE_ENVIRONMENT`
- `PORTAL_PADDLE_API_BASE_URL`
- `PORTAL_PADDLE_CLIENT_TOKEN`
- `PORTAL_PADDLE_CHECKOUT_URL`
- `PORTAL_PADDLE_API_KEY`
- `PORTAL_PADDLE_API_KEY_FILE`
- `PORTAL_PADDLE_WEBHOOK_SECRET`
- `PORTAL_PADDLE_WEBHOOK_SECRET_FILE`
- `PORTAL_PADDLE_PRICE_DEVICE_MONTHLY`
- `PORTAL_PADDLE_PRICE_DEVICE_ANNUAL`
- `PORTAL_PADDLE_PRICE_PACK10_MONTHLY`
- `PORTAL_PADDLE_PRICE_PACK10_ANNUAL`
- `PORTAL_PADDLE_PRICE_PACK50_MONTHLY`
- `PORTAL_PADDLE_PRICE_PACK50_ANNUAL`
- `PORTAL_PADDLE_PRICE_PACK100_MONTHLY`
- `PORTAL_PADDLE_PRICE_PACK100_ANNUAL`
- `PORTAL_PADDLE_PRICE_UNLIMITED_MONTHLY`
- `PORTAL_PADDLE_PRICE_UNLIMITED_ANNUAL`
- `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_EMAIL`
- `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_DISPLAY_NAME`
- `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_PASSWORD`
- `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_PASSWORD_FILE`

## 5. Execução e testes

Executar testes do portal e do núcleo de licenciamento:

```powershell
go test ./apps/portal-api/... ./packages/licensing
```

Executar o serviço:

```powershell
go run ./apps/portal-api/cmd/portal-api -config apps/portal-api/configs/portal-api.example.json
```

As migrações PostgreSQL em `apps/portal-api/migrations/` são aplicadas automaticamente na inicialização e registradas em `schema_migrations`.

Para executar a interface web do portal em desenvolvimento:

```powershell
npm ci
npm run dev:portal
```

O Vite usa `http://127.0.0.1:5174` e encaminha `/api` para `http://127.0.0.1:8090`, mantendo cookie de sessão e proteção CSRF no mesmo caminho usado em produção. Para validar o build estático:

```powershell
npm run build:portal
npm run typecheck
```

### 5.1 Painel administrativo interno

A área interna fica em `#/admin` e não aceita sessão/credencial de cliente comercial. Ela usa o cookie `portal_internal_session`, sessões de oito horas, MFA TOTP obrigatório e dois papéis: `viewer` para consulta e `operator` para consulta mais revogação de instalações.

#### Bootstrap do primeiro usuário interno

O bootstrap é propositalmente limitado ao cenário em que `internal_users` está vazio. Configure e-mail e senha inicial somente para essa primeira subida; a senha deve ter de 12 a 128 caracteres e ficar em arquivo protegido, nunca em linha de comando ou histórico de shell:

```powershell
$env:PORTAL_INTERNAL_ADMIN_BOOTSTRAP_EMAIL="admin@anducore.com"
$env:PORTAL_INTERNAL_ADMIN_BOOTSTRAP_DISPLAY_NAME="Administração Anducore"
$env:PORTAL_INTERNAL_ADMIN_BOOTSTRAP_PASSWORD_FILE="C:\caminho\protegido\internal-admin-password"
go run ./apps/portal-api/cmd/portal-api -config apps/portal-api/configs/portal-api.example.json
```

No Docker Compose, os equivalentes são `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_EMAIL`, `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_DISPLAY_NAME`, `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_PASSWORD_HOST_FILE` no host e `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_PASSWORD_CONTAINER_FILE=/run/secrets/portal_internal_admin_bootstrap_password`. O `.env.example` documenta esses campos. Depois que o usuário for criado, valide a persistência do registro, o login inicial e o início da configuração de MFA; então remova o e-mail bootstrap e o caminho da senha da configuração, retorne os valores do `.env` para vazio/`/dev/null`, exclua o arquivo temporário da senha no host e recrie o serviço. Não é necessário manter o bootstrap até a conclusão do TOTP: ele não redefine senha nem cria outro usuário quando já existe registro em `internal_users`, e mantê-lo só aumenta a exposição do segredo. O operador deve abrir `#/admin`, entrar com a senha inicial e concluir imediatamente a configuração do TOTP; os endpoints operacionais continuam bloqueados até essa verificação.

#### Provisionar usuários internos adicionais

Use o modo operacional do próprio binário. Ele aplica/valida as migrações, cria o usuário com papel explícito, grava auditoria `admin.user.provisioned` e termina sem iniciar o servidor HTTP:

```powershell
go run ./apps/portal-api/cmd/portal-api `
  -config apps/portal-api/configs/portal-api.example.json `
  -create-internal-user `
  -internal-user-email "suporte@anducore.com" `
  -internal-user-display-name "Suporte Anducore" `
  -internal-user-role viewer `
  -internal-user-password-file "C:\caminho\protegido\senha-inicial"
```

Em produção Docker, não passe a senha como argumento. Um fluxo seguro é copiar o arquivo para o container pela entrada padrão, executar o comando e remover a cópia temporária:

```bash
docker compose exec -T portal-api sh -c 'umask 077; cat > /tmp/internal-user-password' < ./senha-inicial-protegida
docker compose exec portal-api /usr/local/bin/portal-api \
  -create-internal-user \
  -internal-user-email "suporte@anducore.com" \
  -internal-user-display-name "Suporte Anducore" \
  -internal-user-role viewer \
  -internal-user-password-file /tmp/internal-user-password
docker compose exec portal-api rm -f /tmp/internal-user-password
```

Execute os comandos no diretório `infra/portal/docker/` ou informe `-f`/`--env-file` equivalentes. O usuário criado precisa configurar TOTP no primeiro acesso antes de consultar dados. Use `viewer` como padrão de menor privilégio e reserve `operator` apenas a quem precisa executar revogações.

#### Desativar usuário interno e revogar sessões

Para offboarding ou comprometimento de credencial, o modo operacional também desativa o usuário, impede novos acessos, revoga todas as sessões internas dele e grava auditoria `admin.user.disabled`:

```powershell
go run ./apps/portal-api/cmd/portal-api `
  -config apps/portal-api/configs/portal-api.example.json `
  -disable-internal-user `
  -internal-user-email "suporte@anducore.com"
```

```bash
docker compose exec portal-api /usr/local/bin/portal-api \
  -disable-internal-user \
  -internal-user-email "suporte@anducore.com"
```

Não há reativação/reset de senha/reset de MFA pela interface neste marco; essas operações devem ser tratadas como procedimento controlado de infraestrutura até a gestão completa de usuários internos. Eventos de criação/desativação por CLI registram `provisioned_by`/`disabled_by` como `cli` porque o operador de infraestrutura ainda não possui identidade administrativa representada no próprio portal.

#### Revogação interna de instalação

Somente `operator` vê a ação de revogação habilitada. O fluxo exige confirmação `REVOGAR`, motivo obrigatório e um novo código TOTP, mesmo com a sessão já verificada. A instalação passa a `revoked`, licenças ativas são marcadas como revogadas e futuras renovações retornam bloqueio; o motivo fica em `admin.installation.revoked` com `actor_internal_user_id` e é enviado ao cliente por e-mail. Tokens JWS já emitidos não são retroativamente invalidáveis por serem autocontidos e expiram em até sete dias. Tentativas negadas por papel insuficiente ou TOTP inválido também geram auditoria.

## 6. Implantação mínima em VM Ubuntu/Docker

Os artefatos em `infra/portal/docker/` formam a implantação mínima de referência usada tanto na VPS operacional quanto em laboratórios controlados:

- `apps/portal-api/Dockerfile` — imagem multiestágio do `portal-api`, compilada em Go e executada como usuário não-root;
- `infra/portal/docker/docker-compose.yml` — PostgreSQL 16 persistente, `portal-api` e imagem Caddy/portal-web;
- `infra/portal/docker/Caddy.Dockerfile` — build multiestágio do portal-web React/Vite, copiado como arquivos estáticos para a imagem Caddy;
- `infra/portal/docker/Caddyfile` — reverse proxy de `/api/*` para o portal-api e hospedagem da SPA com fallback para `index.html`, cache imutável de assets e HTML sem cache; os endereços vêm de `PORTAL_SITE_ADDRESS`, usando `:80` em laboratório HTTP ou domínios públicos para HTTPS automático, com redirecionamento opcional de `PORTAL_REDIRECT_HOSTS` para `PORTAL_CANONICAL_HOST`;
- `infra/portal/docker/.env.example` — modelo de configuração operacional;
- `infra/portal/docker/anducore-portal.service` — unidade systemd para iniciar a stack com a VM.

Desde 2026-12-12, o ambiente operacional de referência é uma VPS ARM64 da Oracle Cloud (`VM.Standard.A1.Flex`, Ubuntu 24.04) acessível em `https://portal.anducore.com`. Nesse modo, `PORTAL_SITE_ADDRESS` é o domínio público, o Caddy emite/renova o certificado Let's Encrypt automaticamente, `PORTAL_PUBLIC_URL`/`PORTAL_ISSUER` usam `https://portal.anducore.com` e `PORTAL_SECURE_COOKIES=true`. Esse ambiente já é a operação controlada de referência, mas ainda não é o lançamento público formal: KMS/HSM e revisões de produção continuam pendentes. Backups automatizados, monitoramento e provisionamento reproduzível Ansible já estão implementados e validados (seções 6.11.1, 6.11.2 e 6.11.3), restando apenas o exercício de reconstrução bare-metal em VPS nova — procedimento consolidado em `docs/runbooks/portal-disaster-recovery.md`.

O modo doméstico em HTTP com `PORTAL_SITE_ADDRESS=:80` e cookies não seguros permanece documentado apenas como laboratório legado ou ambiente de desenvolvimento isolado. Para testes externos controlados, o laboratório chegou a usar TCP `8081` encaminhado pelo roteador para a porta interna `80` e `http://portal.anducore.com:8081` como URL pública temporária. Esse modo não criptografa senhas, MFA, sessões, códigos de ativação ou downloads; não deve ser reativado depois da migração para a VPS, salvo em rede isolada e com contas/dados estritamente descartáveis. Em 2026-12-13 a higiene do endpoint legado foi verificada: a VM de laboratório está desligada, o DNS `portal.anducore.com` resolve exclusivamente para a VPS Oracle e teste externo a partir da VPS confirmou que o IP residencial não responde nas portas 8081/80 — não há exposição ativa. **Pendência operacional do operador**: remover a regra de port forwarding TCP 8081 do roteador doméstico, pois ela reexporia o serviço se a VM for ligada ou se outro dispositivo receber o IP antigo via DHCP; se a VM precisar ser ligada para outro fim, desabilite antes o `anducore-portal.service` nela (`sudo systemctl disable --now anducore-portal`).

### 6.1 Layout recomendado na VM

Use dois diretórios separados:

```text
/opt/anducore-dmc       # checkout/cópia do repositório usado para build
/opt/anducore-portal    # configuração operacional, segredos e docker-compose.yml
```

O diretório operacional conterá:

```text
/opt/anducore-portal/docker-compose.yml
/opt/anducore-portal/Caddyfile
/opt/anducore-portal/.env
/opt/anducore-portal/secrets/license-signing-private-key
/opt/anducore-portal/secrets/license-signing-public-key
/opt/anducore-portal/artifacts/manifest.json
/opt/anducore-portal/artifacts/files/...
```

### 6.2 Preparar a VM Ubuntu 24.04

A VM precisa de acesso de saída à internet durante instalação/build e deve ser alcançável pelos servidores DMC do laboratório. Preferencialmente use rede bridge e IP fixo ou reserva DHCP.

Instale Docker Engine e o plugin Compose seguindo o repositório oficial:

```bash
sudo apt update
sudo apt install -y ca-certificates curl git openssl
sudo install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg | sudo gpg --dearmor -o /etc/apt/keyrings/docker.gpg
sudo chmod a+r /etc/apt/keyrings/docker.gpg
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu $(. /etc/os-release && echo "$VERSION_CODENAME") stable" | sudo tee /etc/apt/sources.list.d/docker.list > /dev/null
sudo apt update
sudo apt install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo systemctl enable --now docker
sudo docker run hello-world
```

Em Oracle Cloud, a liberação de rede possui duas camadas independentes:

1. na Security List da subnet ou no Network Security Group associado à VNIC, crie regras **ingress stateful** de origem `0.0.0.0/0`, protocolo TCP, **porta de origem em branco/All** e porta de destino `80` e `443`. Colocar `80`/`443` também no campo Source Port Range bloqueia quase todos os clientes, porque navegadores usam portas de origem aleatórias;
2. a imagem Ubuntu da Oracle pode trazer `/etc/iptables/rules.v4` com regras `INPUT`/`FORWARD` terminando em `REJECT`. Antes dessas regras finais, permita TCP `80`/`443` e o forwarding das interfaces Docker necessário à rede interna dos containers. Depois execute `sudo netfilter-persistent reload` e valide com teste externo e, se necessário, `tcpdump` na VM. Preserve um backup do arquivo original antes de alterá-lo.

Em VM doméstica, basta aplicar a política local apropriada e qualquer encaminhamento do roteador; não usar ufw/firewalld e iptables persistentes simultaneamente sem entender a precedência das regras.

Crie os diretórios e copie o repositório. Se o GitHub estiver configurado na VM, o repositório pode ser clonado diretamente; caso contrário, copie o checkout por `scp`/outro meio controlado:

```bash
sudo mkdir -p /opt/anducore-dmc /opt/anducore-portal/secrets
sudo chown -R "$USER:$USER" /opt/anducore-dmc
sudo chown -R root:root /opt/anducore-portal
sudo chmod 750 /opt/anducore-portal
sudo chmod 700 /opt/anducore-portal/secrets
# git clone git@github.com:anducore/anducore-dmc.git /opt/anducore-dmc
```

Copie os artefatos operacionais:

```bash
cd /opt/anducore-dmc
sudo cp infra/portal/docker/docker-compose.yml /opt/anducore-portal/
sudo cp infra/portal/docker/Caddyfile /opt/anducore-portal/
sudo cp infra/portal/docker/.env.example /opt/anducore-portal/.env
sudo chmod 600 /opt/anducore-portal/.env
```

### 6.3 Gerar senha e chave de licenciamento

Gere uma senha hexadecimal para o PostgreSQL e coloque-a em `PORTAL_POSTGRES_PASSWORD` no `.env`:

```bash
openssl rand -hex 32
```

Gere a chave Ed25519 estável sem exibir a chave privada no terminal:

```bash
sudo docker run --rm \
  -v /opt/anducore-dmc:/src \
  -v /opt/anducore-portal/secrets:/secrets \
  -w /src \
  golang:1.27-alpine \
  go run ./tools/signing/cmd/dmc-license-keygen \
    -kid lab-key-1 \
    -private-out /secrets/license-signing-private-key \
    -public-out /secrets/license-signing-public-key

sudo chown root:10001 /opt/anducore-portal/secrets/license-signing-private-key
sudo chmod 640 /opt/anducore-portal/secrets/license-signing-private-key
```

O arquivo não é sobrescrito em uma segunda execução. Para gerar outro par, remova os arquivos conscientemente e entenda que licenças emitidas pela chave anterior deixarão de ser verificáveis se ela não for preservada.

Em Compose fora de modo Swarm, o secret é montado como arquivo do host preservando dono/permissões. Por isso a imagem usa UID/GID fixo `10001` para o usuário `portal`: a chave privada fica `root:10001` com modo `640`, legível apenas pelo processo correto dentro do container e inacessível a usuários comuns do host, inclusive porque o diretório `secrets` permanece `700`.

Leia somente a chave pública para configurar servidores de laboratório ou para revisar a âncora pública usada em builds de servidores operacionais:

```bash
sudo cat /opt/anducore-portal/secrets/license-signing-public-key
```

### 6.4 Configurar o `.env`

Edite `/opt/anducore-portal/.env`. Para uma VM de laboratório interno com IP `192.168.0.50`, o mínimo a ajustar normalmente será:

```dotenv
PORTAL_REPO_ROOT=/opt/anducore-dmc
PORTAL_POSTGRES_PASSWORD=senha-hexadecimal-gerada
PORTAL_PUBLIC_URL=http://192.168.0.50
PORTAL_ISSUER=http://192.168.0.50
PORTAL_LICENSE_KEY_ID=lab-key-1
PORTAL_LICENSE_SIGNING_PRIVATE_KEY_HOST_FILE=/opt/anducore-portal/secrets/license-signing-private-key
PORTAL_SECURE_COOKIES=false
PORTAL_EMAIL_DELIVERY=log
PORTAL_EMAIL_FROM=Anducore DMC <no-reply@anducore.com>
PORTAL_POSTMARK_SERVER_TOKEN_HOST_FILE=/dev/null
PORTAL_ARTIFACTS_HOST_DIR=/opt/anducore-portal/artifacts
```

Como o Caddy publica o serviço na porta 80, a URL interna normalmente **não** deve conter `:8090`. O container do `portal-api` é publicado apenas em `127.0.0.1:8090` para depuração local; o acesso dos servidores DMC passa pelo Caddy.

Para o ambiente operacional atual em VPS com DNS público e HTTPS automático, use o domínio sem esquema em `PORTAL_SITE_ADDRESS` e URLs HTTPS consistentes:

```dotenv
PORTAL_SITE_ADDRESS="portal.anducore.com anducore.com www.anducore.com"
PORTAL_CANONICAL_HOST=portal.anducore.com
PORTAL_REDIRECT_HOSTS="anducore.com www.anducore.com"
PORTAL_PUBLIC_URL=https://portal.anducore.com
PORTAL_ISSUER=https://portal.anducore.com
PORTAL_SECURE_COOKIES=true
```

Com essa configuração, `portal.anducore.com` é o host canônico da aplicação; `anducore.com` e `www.anducore.com` recebem certificados próprios e respondem com redirecionamento permanente para o host canônico. Se não houver domínios secundários, mantenha `PORTAL_REDIRECT_HOSTS=redirect-disabled.invalid` e `PORTAL_CANONICAL_HOST=localhost`, como no `.env.example`.

Antes de ativar esse modo, valide a partir de um ponto externo que as portas 80/443 realmente alcançam o servidor; acesso pela mesma rede local pode funcionar por NAT loopback mesmo quando a Internet não consegue entrar, impedindo o desafio ACME/Let's Encrypt. Em Oracle Cloud, confirme também que as regras de entrada usam porta de origem `All`/em branco e porta de destino `80`/`443`.

O laboratório externo controlado chegou a usar encaminhamento TCP externo `8081` para TCP `80` da VM doméstica, com a porta externa somente na URL pública/issuer:

```dotenv
PORTAL_SITE_ADDRESS=:80
PORTAL_PUBLIC_URL=http://portal.anducore.com:8081
PORTAL_ISSUER=http://portal.anducore.com:8081
PORTAL_SECURE_COOKIES=false
```

Esse modo é apenas legado/desenvolvimento isolado. Como todo o tráfego é HTTP, restrinja qualquer uso eventual a contas/dados de teste e não o utilize como substituto da VPS HTTPS.

Em laboratório controlado, `PORTAL_EMAIL_DELIVERY=log` faz o portal escrever o conteúdo completo dos e-mails — inclusive links com tokens de confirmação/recuperação — nos logs do container; não use esse modo fora de ambiente controlado. Para operação real, use `smtp` com uma caixa/provedor autenticado no próprio domínio ou `postmark`/serviço transacional dedicado; tokens e senhas devem ficar em arquivos protegidos `root:10001` modo `640`, assim como a chave de licenciamento.

Se `internal_users` ainda estiver vazio nesta implantação, configure também o bootstrap do primeiro usuário interno somente para a subida inicial, conforme a seção 5.1: e-mail/nome no `.env`, senha em arquivo protegido e `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_PASSWORD_CONTAINER_FILE=/run/secrets/portal_internal_admin_bootstrap_password`. Após validar criação do usuário, login inicial e início da configuração de MFA, remova essa configuração temporária imediatamente e oriente o operador a concluir o TOTP no primeiro acesso.

### 6.5 Configurar entrega real de e-mails

O modo `smtp` permite entrega real de confirmação de e-mail e recuperação de senha com Brevo, Titan, Gmail, Outlook ou outro provedor SMTP compatível. **Na fase beta o provedor é o Brevo** (relay transacional dedicado, free tier de 300/dia), com domínio autenticado por CNAMEs DKIM e remetente `support@anducore.com` verificado no painel; para a operação pública final, continua recomendado um serviço transacional dedicado pago — por exemplo Postmark — com monitoramento de entregabilidade ampliado. A configuração Titan anterior fica documentada como alternativa válida.

Exemplo validado com Brevo (produção, beta fechado):

```dotenv
PORTAL_EMAIL_DELIVERY=smtp
PORTAL_EMAIL_FROM=Anducore DMC <support@anducore.com>
PORTAL_SMTP_HOST=smtp-relay.brevo.com
PORTAL_SMTP_PORT=587
PORTAL_SMTP_USERNAME=ca7d75001@smtp-brevo.com   # login exibido em Settings → SMTP & API
PORTAL_SMTP_TLS_MODE=starttls
PORTAL_SMTP_PASSWORD_HOST_FILE=/opt/anducore-portal/secrets/smtp-password  # contém a SMTP key xsmtpsib-...
```

A autenticação do domínio no Brevo exige quatro registros no DNS de `anducore.com`: TXT `@` com `brevo-code:...` (verificação de propriedade), CNAME `brevo1._domainkey` e CNAME `brevo2._domainkey` apontando para os hosts `b1`/`b2.anducore-com.dkim.brevo.com` (assinatura DKIM) e TXT `_dmarc` com a política DMARC (`v=DMARC1; p=none; rua=mailto:rua@dmarc.brevo.com` ou equivalente próprio). O remetente usado em `PORTAL_EMAIL_FROM` precisa estar verificado em *Senders, domains, IPs* — `support@anducore.com` já está.

Exemplo anterior validado com Titan: `PORTAL_SMTP_HOST=smtp.titan.email`, `PORTAL_SMTP_USERNAME=support@anducore.com` e senha da caixa no mesmo arquivo protegido.

O DNS do domínio precisa ter **um único** registro TXT SPF `v=spf1`. O Brevo autentica o remetente por DKIM/Return-Path próprios e **não exige** `include:` no SPF do domínio — o registro único existente `v=spf1 include:spf.titan.email ~all` (caixa Titan, que segue recebendo `support@`) permanece válido e coerente; se um provedor futuro exigir autorização SPF, funda o `include:` no mesmo registro em vez de criar um segundo TXT. Se o provedor exigir senha de aplicativo ou liberação de acesso SMTP, use esse mecanismo em vez da senha principal da caixa. No Gmail, por exemplo, normalmente é obrigatório usar senha de aplicativo com verificação em duas etapas. `smtp_tls_mode=none` deve ser usado somente com relay local confiável, nunca para atravessar a Internet sem TLS.

Não coloque a senha SMTP no `.env` nem a digite como argumento de comando, porque ela pode ficar em histórico, processos ou logs. Uma forma interativa de criar o arquivo protegido na VM é:

```bash
sudo install -m 640 -o root -g 10001 /dev/null /opt/anducore-portal/secrets/smtp-password
sudo bash -c 'read -rsp "Senha SMTP/aplicativo: " secret; printf %s "$secret" > /opt/anducore-portal/secrets/smtp-password; unset secret; echo "senha SMTP gravada"'
```

Depois recrie a stack e valide os logs iniciais:

```bash
cd /opt/anducore-portal
sudo docker compose --env-file .env -f docker-compose.yml up -d --no-build
sudo docker compose logs --tail 80 portal-api
```

Solicite uma recuperação de senha ou crie uma conta descartável e confirme a entrega na caixa de entrada/spam do destinatário. Falhas de autenticação normalmente indicam senha de aplicativo incorreta, usuário incompleto ou provedor exigindo configuração adicional. Rejeição `550`/`SPF Record ... is not proper` após autenticação bem-sucedida indica problema de autorização do remetente no DNS, não erro de senha; verifique se existe apenas um SPF e se ele inclui o provedor SMTP usado. O portal não registra a senha nem o corpo do e-mail quando usa `smtp`; use o modo `log` somente quando quiser inspecionar tokens em laboratório controlado.

### 6.6 Configurar Paddle e checkout

A integração permanece inoperante enquanto `PORTAL_PADDLE_ENVIRONMENT=disabled`. Nesse modo o catálogo e a página **Assinaturas** podem ser validados internamente, mas a criação de checkout retorna `billing_unavailable` de forma explícita. Para sandbox ou produção:

1. Crie no Paddle os produtos/preços recorrentes correspondentes ao catálogo interno: licença individual, Pacote 10, Pacote 50, Pacote 100 e Ilimitado, cada um com preço mensal e anual em USD. Os valores devem ser USD 1/9/40/75/350 por mês e USD 9,60/86,40/384/720/3.360 por ano, respectivamente. Configure também os limites de quantidade dos preços para não exceder o máximo interno de cada produto: 1000 unidades da licença individual, 100 do Pacote 10, 40 do Pacote 50, 20 do Pacote 100 e quantidade fixa 1 do Ilimitado.
2. Crie uma API key server-side com as permissões mínimas necessárias para criar transações e cancelar assinaturas. Nunca coloque essa chave no portal-web nem no Git.
3. Crie/copie o token client-side em **Paddle > My account > Settings > Authentication**. Ele é público por natureza e é usado apenas para inicializar o Paddle.js.
4. Configure e obtenha aprovação do domínio/payment link `https://portal.anducore.com/checkout` — ou outra URL informada em `PORTAL_PADDLE_CHECKOUT_URL`. A rota existe na SPA e usa o parâmetro `_ptxn` gerado pelo Paddle.
5. Crie o destino de notificação `https://portal.anducore.com/api/v1/billing/webhooks/paddle`, habilite os eventos de transações e assinaturas consumidos pelo portal e copie o segredo específico desse destino.
6. Grave API key e segredo do webhook em arquivos protegidos `root:10001` modo `640`, por exemplo `/opt/anducore-portal/secrets/paddle-api-key` e `/opt/anducore-portal/secrets/paddle-webhook-secret`.
7. Preencha `PORTAL_PADDLE_ENVIRONMENT=sandbox` ou `production`, `PORTAL_PADDLE_CLIENT_TOKEN`, os dez `PORTAL_PADDLE_PRICE_*` e os caminhos `PORTAL_PADDLE_API_KEY_HOST_FILE`/`PORTAL_PADDLE_WEBHOOK_SECRET_HOST_FILE` no `.env` operacional.

Exemplo sem segredos reais:

```dotenv
PORTAL_PADDLE_ENVIRONMENT=sandbox
PORTAL_PADDLE_CLIENT_TOKEN=token_client_side_publico
PORTAL_PADDLE_CHECKOUT_URL=https://portal.anducore.com/checkout
PORTAL_PADDLE_API_KEY_HOST_FILE=/opt/anducore-portal/secrets/paddle-api-key
PORTAL_PADDLE_WEBHOOK_SECRET_HOST_FILE=/opt/anducore-portal/secrets/paddle-webhook-secret
PORTAL_PADDLE_PRICE_DEVICE_MONTHLY=pri_...
PORTAL_PADDLE_PRICE_DEVICE_ANNUAL=pri_...
PORTAL_PADDLE_PRICE_PACK10_MONTHLY=pri_...
PORTAL_PADDLE_PRICE_PACK10_ANNUAL=pri_...
PORTAL_PADDLE_PRICE_PACK50_MONTHLY=pri_...
PORTAL_PADDLE_PRICE_PACK50_ANNUAL=pri_...
PORTAL_PADDLE_PRICE_PACK100_MONTHLY=pri_...
PORTAL_PADDLE_PRICE_PACK100_ANNUAL=pri_...
PORTAL_PADDLE_PRICE_UNLIMITED_MONTHLY=pri_...
PORTAL_PADDLE_PRICE_UNLIMITED_ANNUAL=pri_...
```

O checkout só é reportado como disponível quando a API key, o segredo do webhook, o token client-side e todos os price IDs estiverem configurados. Quando `PORTAL_PADDLE_ENVIRONMENT` é `sandbox` ou `production`, o portal-api falha na inicialização se algum desses itens estiver ausente, evitando operar parcialmente configurado. O token client-side pode circular no navegador; a API key e o segredo de webhook são montados como Docker secrets. A criação da transação usa `custom_data` interno, price ID e quantidade iniciais. Como uma transação não pode ser marcada como `billed` antes de possuir cliente/endereço completos, o overlay Paddle pode permitir ajuste de quantidade antes do pagamento; o portal reconcilia pedido e assinatura com a quantidade real informada pelos webhooks, nunca com a conclusão visual do navegador. A concessão de capacidade depende exclusivamente de webhooks assinados e processados com sucesso.

Em sandbox, o fluxo de validação é criar o checkout em **Assinaturas**, abrir o link, pagar com cartão de teste do Paddle, confirmar `transaction.completed`/`subscription.created` nos logs e na auditoria, ver a assinatura ativa no portal e usar **Baixar licença atualizada** no servidor DMC para observar o novo `device_limit`. Em produção, repita inicialmente com uma compra real controlada de baixo valor somente depois da aprovação contratual do Paddle e da revisão jurídica/fiscal.

### 6.7 Publicar artefatos de download

Os instaladores não são commitados no Git nem copiados para a imagem. Eles devem ser exportados para um diretório operacional montado somente leitura pelo `portal-api`. Na estação que gerou os MSIs Windows e os DEBs Linux de servidor/agentes, use:

```powershell
powershell -ExecutionPolicy Bypass -File tools/release/export-portal-artifacts.ps1 -Version <versão>
```

Sem `-OutputRoot`, o script gera `dist/portal-artifacts/` com:

```text
manifest.json
files/<artifact-id>.msi
files/<artifact-id>.deb
```

A exportação inclui servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64 da mesma versão. Os DEBs precisam já existir em `dist/linux/<versão>/`; o build completo por `tools/build-windows-installers.ps1` gera todos eles. Para detalhes de instalação, consulte `docs/runbooks/instalacao-servidor-linux.md` e `docs/runbooks/instalacao-linux-lab.md`.

O manifesto contém produto, versão, sistema operacional, arquitetura, canal, nome original, tamanho, SHA-256 e caminho relativo interno. Para os artefatos de servidor Windows e Linux, a exportação também exige os arquivos `<pacote>.update.json` gerados/validados pelo build e copia a assinatura Ed25519 `dmc.server.update/v1` para o campo `update_signature`; sem esse campo o portal disponibiliza o download manual autenticado, mas não oferece o artefato na seleção machine-to-machine de autoatualização. A seleção machine-to-machine atende Windows x64 e Linux `amd64`/`arm64`; o portal escolhe o artefato estável assinado mais novo da plataforma consultada e o download continua autenticado pela credencial da instalação.

Se o diretório ainda não estiver montado pela stack, instale o diretório completo como `/opt/anducore-portal/artifacts` com propriedade root e leitura pelo usuário do container. O processo do `portal-api` executa com UID/GID fixo `10001`; mantenha `/opt/anducore-portal/artifacts` e `artifacts/files` como `root:10001` modo `0750`, e manifestos/artefatos como `root:10001` modo `0640`. Para uma stack já montada, não substitua o diretório inteiro por `mv` sem reiniciar o container: o bind-mount existente continua apontando para o diretório/inode antigo mesmo que o caminho no host passe a indicar outro diretório. Como os nomes dos arquivos de artefato incluem produto, plataforma e versão, a publicação operacional preferencial é no lugar e quase sem indisponibilidade:

```bash
# no servidor, depois de conferir o SHA-256 do pacote transferido e extraí-lo em /tmp/portal-artifacts
backup="/opt/anducore-portal/artifacts-backup-pre-<versao>-$(date -u +%Y%m%dT%H%M%SZ)"
sudo cp -a /opt/anducore-portal/artifacts "$backup"
sudo install -m 0640 -o root -g 10001 /tmp/portal-artifacts/files/* /opt/anducore-portal/artifacts/files/
sudo install -m 0640 -o root -g 10001 /tmp/portal-artifacts/manifest.json /opt/anducore-portal/artifacts/manifest.json.new

# valide primeiro o conteúdo de manifest.json.new contra todos os arquivos já copiados,
# conferindo presença, tamanho e SHA-256 antes de ativar o novo catálogo;
# depois ative o manifesto por rename no mesmo filesystem, que é uma operação atômica:
sudo mv -T /opt/anducore-portal/artifacts/manifest.json.new /opt/anducore-portal/artifacts/manifest.json
```

Enquanto o novo manifesto não é ativado, o manifesto antigo continua consistente porque os arquivos antigos ainda estão presentes. Quando o rename ocorre, os arquivos novos já estão completos no destino. Somente depois de validar o catálogo ativo e idealmente exercitar consulta/download machine-to-machine com credencial válida controlada/removida em seguida, remova os arquivos de versões anteriores que não estejam mais referenciados pelo manifesto. Nunca remova os arquivos antigos antes dessa validação; o backup copiado deve permanecer fora do diretório ativo.

A remoção deve ser derivada do manifesto ativo — nunca apenas por data, prefixo de versão ou suposição de obsolescência — e cada arquivo não referenciado deve antes ser confirmado no backup com o mesmo tamanho e SHA-256. Em 2026-12-16, a retenção inadvertida de 88 artefatos antigos no diretório ativo consumia 1,25 GB adicionais e contribuiu para um alerta real de projeção de disco. Backups completos de catálogo também crescem centenas de megabytes por release; defina e execute uma política de retenção/limpeza separada para esses backups antes que a capacidade volte a ser projetada como crítica. Não relaxe limiares do monitoramento para esconder esse crescimento.

A validação de `manifest.json.new` precisa executar com privilégio suficiente para ler arquivos `root:10001` modo `0640` — por exemplo `sudo python3` quando o operador SSH é o usuário `ubuntu`. Testes de existência de caminhos dentro de `/opt/anducore-portal` também precisam ser executados com `sudo`/`root`; como o diretório operacional não é atravessável pelo usuário comum, um teste `[ -d caminho ]` sem privilégio retorna falso mesmo quando o backup já existe. Reexecutar `cp -a origem destino` nessa condição cria uma cópia aninhada redundante `destino/artifacts`, que deve ser removida somente depois de confirmado que o backup direto correto existe e preserva os arquivos originais.

Builds nativos repetidos na VPS acumulam cache Docker reconstruível. Quando o monitoramento alertar tendência de disco, inspecione `sudo docker system df` antes de considerar limpeza de backups ou artefatos; `sudo docker builder prune -af` remove apenas cache de build reconstruível e, em 2026-12-16, liberou 9.366 GB após sucessivas publicações. Nunca use essa limpeza como substituto da política pendente de retenção dos backups de catálogo e nunca remova volumes, banco, segredos ou backups confirmados como parte da mesma ação.

Depois da ativação, valide também a leitura dentro do próprio container, por exemplo `sudo docker exec anducore-portal-api sh -c 'test -r /artifacts/manifest.json'`; conferir arquivos como administrador no host não é suficiente porque o bind-mount é lido pelo UID/GID `10001` do container.

Não sobrescreva artefatos de uma mesma versão já publicada: a regra operacional é corrigir falhas criando versão nova. A única exceção registrada foi a republicação controlada dos artefatos 0.1.41 em 2026-12-13, decidida pelo responsável antes do uso externo da versão; ela usou arquivos `.new`, validação completa de hashes e rename em sequência curta. Se uma exceção semelhante for inevitável, trate-a como operação de emergência documentada e nunca como fluxo normal.

Na primeira leitura do catálogo, o portal valida presença, tamanho e SHA-256 dos arquivos; se o manifesto estiver inválido ou um artefato divergir, o catálogo inteiro retorna `artifact_catalog_unavailable` em vez de distribuir arquivo suspeito. A seleção de atualização do servidor considera somente artefatos `server` do canal `stable` com `update_signature` presente, escolhendo a maior versão semântica compatível com a plataforma solicitada. A validação criptográfica Ed25519 continua sendo responsabilidade obrigatória do servidor DMC cliente; o portal não possui a chave privada de assinatura de atualizações.

### 6.8 Iniciar e verificar a stack

Na primeira execução:

```bash
cd /opt/anducore-portal
sudo docker compose up -d --build
sudo docker compose ps
sudo docker compose logs -f portal-api
```

Verifique localmente:

```bash
curl http://127.0.0.1/api/v1/health
curl http://127.0.0.1/api/v1/licensing/public-key
curl -I http://127.0.0.1/
```

A resposta de saúde deve conter `status: ok` e a versão configurada em `PORTAL_VERSION`. A raiz deve responder HTML do portal-web com `Cache-Control: no-cache`; os arquivos versionados em `/assets/` devem responder com cache imutável. De outra máquina do laboratório, use `http://IP-DA-VM/api/v1/health`.

Para firewall básico em laboratório, ajuste conforme sua política antes de habilitar:

```bash
sudo ufw allow OpenSSH
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw enable
```

Não exponha a porta 8090 externamente; ela deve permanecer restrita a localhost no modo com Caddy.

### 6.9 Inicialização automática com systemd

Depois de validar o `docker compose` manualmente:

```bash
sudo cp /opt/anducore-dmc/infra/portal/docker/anducore-portal.service /etc/systemd/system/anducore-portal.service
sudo systemctl daemon-reload
sudo systemctl enable --now anducore-portal.service
sudo systemctl status anducore-portal.service
```

A unidade assume `WorkingDirectory=/opt/anducore-portal`. Se outro diretório operacional for usado, ajuste a unidade antes de habilitá-la.

### 6.10 Atualizações e operação

Para atualizar depois de alterar o código:

```bash
cd /opt/anducore-dmc
git pull   # ou copie o novo checkout
cd /opt/anducore-portal
sudo docker compose up -d --build
```

Se `docker-compose.yml`, `Caddyfile` ou a unidade systemd mudarem no repositório, copie novamente os artefatos alterados para `/opt/anducore-portal` ou `/etc/systemd/system` antes de reiniciar.

O Dockerfile do portal-api copia explicitamente os pacotes internos necessários de `packages/`. Sempre que o portal-api passar a importar outro pacote compartilhado, inclua a cópia correspondente no Dockerfile e execute `docker compose build portal-api` ou validação equivalente antes da implantação; testes Go locais não detectam essa omissão porque enxergam o monorepo completo.

Logs:

```bash
sudo docker compose logs -f portal-api
sudo docker compose logs -f postgres
sudo docker compose logs -f caddy
```

O banco fica no volume Docker nomeado pelo projeto, normalmente `anducore-portal_postgres-data`. Backups automatizados criptografados estão implementados pelo serviço `portal-backup` descrito na seção 6.11.1.

### 6.11.1 Backups automatizados criptografados do PostgreSQL

Desde 2026-12-13, o Compose inclui o serviço `portal-backup` (imagem `anducore/portal-backup`, Dockerfile em `infra/portal/backups/`). Arquitetura e propriedades:

- **Agendamento:** backup imediato na inicialização do container e depois exatamente no início de cada hora UTC. A execução das 00:00 UTC é tratada como backup diário e copiada ao destino externo.
- **Conteúdo:** `pg_dump` em formato customizado (`--no-owner --no-privileges`) do banco do portal, criptografado imediatamente com **age** antes de tocar o disco persistente — nenhum dump em texto claro fica em repouso.
- **Criptografia age:** par de chaves gerado uma única vez. Somente a **chave pública** fica no servidor (`/opt/anducore-portal/secrets/backup-age-public-key`); como a criptografia é assimétrica, um invasor com acesso à VPS não consegue descriptografar backups novos nem antigos. A **chave privada** fica exclusivamente com o operador, fora da VPS (na estação do operador em `C:\Users\andre\.anducore\portal-backup-age-private-key` e idealmente também em cofre de senhas/cópia offline). **Sem a chave privada os backups são irrecuperáveis** — perder essa chave equivale a perder todos os backups. A chave atual usa o formato híbrido pós-quântico do age moderno (`AGE-SECRET-KEY-PQ`/`age1pq...`); restaurações exigem age versão 1.3 ou superior, e o container `portal-backup` já embute essa versão.
- **Retenção local:** horários por `BACKUP_HOURLY_RETENTION_HOURS` (padrão 48 h) em `/opt/anducore-portal/backups/hourly/` e diários por `BACKUP_DAILY_RETENTION_DAYS` (padrão 31 dias, satisfazendo o mínimo de 30 dias do beta) em `daily/`. A reconciliação remove arquivos expirados a cada execução.
- **Cópia externa:** o backup diário sai do servidor por até dois canais independentes, que podem coexistir. Na **fase beta**, o canal ativo é o **e-mail**: `BACKUP_EMAIL_COPY_TO` recebe o backup diário como anexo criptografado via SMTP (o conteúdo já sai cifrado com age, portanto a caixa de e-mail não expõe dados; a caixa Titan é externa à VPS, cumprindo a exigência de cópia externa). A retenção de 30 dias é garantida pela própria caixa — não apague essas mensagens e crie pasta/filtro dedicado. `BACKUP_EMAIL_COPY_MAX_BYTES` (padrão 15 MB) protege contra crescimento do banco: ao estourar o limite, o backup falha com alerta exigindo a migração para object storage — esse é o critério de encerramento deste canal provisório. Para **produção**, o canal definitivo é o rclone: o backup diário é copiado para `BACKUP_RCLONE_REMOTE` (formato `<remote>:<bucket>/<prefixo>`) com `--immutable` e retenção externa reconciliada com `--min-age`, usando configuração em arquivo protegido no host (`PORTAL_BACKUP_RCLONE_CONFIG_HOST_FILE`). Com ambos os canais vazios, os backups ficam apenas locais — **configuração não aceita para beta**; ver "Configurar a cópia externa" abaixo.
- **Monitoramento de falhas:** cada execução grava `/backup-status/last-backup.json` com resultado, arquivo, tamanho e erro. O healthcheck do container fica não saudável se o último sucesso tiver mais de 26 horas (visível em `docker ps`). Toda falha dispara alerta operacional por e-mail SMTP (`BACKUP_ALERT_*`, reutilizando o relay transacional Brevo) e/ou webhook (`BACKUP_ALERT_WEBHOOK_URL`).
- **Serialização:** `flock` impede execuções concorrentes do agendador com execuções manuais de validação.

Operação e validação:

```bash
# acompanhar execuções
sudo docker logs -f anducore-portal-backup
# status da última execução
sudo docker exec anducore-portal-backup cat /backup-status/last-backup.json
# forçar backup manual (seguro; pg_dump é somente leitura)
sudo docker exec anducore-portal-backup /usr/local/bin/backup.sh
# validar canal de alerta
sudo docker exec anducore-portal-backup /usr/local/bin/alert.sh "teste" "validação do canal"
```

**Restauração:** use `restore.sh` dentro do container, fornecendo a chave privada age somente durante o procedimento:

```bash
# na estação do operador: copiar a chave privada temporariamente
scp portal-backup-age-private-key ubuntu@<vps>:/tmp/age-key.tmp
ssh ubuntu@<vps>
sudo docker cp /tmp/age-key.tmp anducore-portal-backup:/tmp/age-key && rm -f /tmp/age-key.tmp

# validação em banco de teste (recria o banco de destino do zero!)
sudo docker exec anducore-portal-backup /usr/local/bin/restore.sh \
  --file /backups/hourly/portal-<timestamp>.pgdump.age \
  --key /tmp/age-key \
  --target-db portal_restore_test --yes

# compare contagens de linhas entre os bancos e, concluído, limpe:
sudo docker exec anducore-portal-postgres psql -U portal -d postgres -c "DROP DATABASE IF EXISTS portal_restore_test"
sudo docker exec anducore-portal-backup rm -f /tmp/age-key
```

Para restauração real de produção, o procedimento é o mesmo com `--target-db portal`, precedido de parada do `portal-api` e seguido de verificação de contagens antes de religar o serviço. **Nunca deixe a chave privada no servidor após o procedimento.** O teste de restauração funcional foi executado em 2026-12-13: backup real das 17:00 UTC restaurado em `portal_restore_test` com as 11 tabelas do schema público e contagens de linhas idênticas à produção em todas elas (incluindo 5 contas, 5 instalações, 18 licenças e eventos de billing). O envio da cópia externa por e-mail foi validado no mesmo dia com mensagem real aceita pelo provedor Titan para `support@anducore.com`, e a integridade do anexo MIME/base64 foi verificada por decodificação e comparação de SHA-256 com o arquivo original. Confirme periodicamente no cliente de e-mail que as mensagens diárias chegam e que o anexo abre/baixa corretamente.

**Configurar a cópia externa definitiva de produção (obrigatória quando o canal de e-mail da fase beta se esgotar):** crie um bucket dedicado (recomendado: OCI Object Storage na mesma tenancy da VPS, ou Amazon S3/Wasabi/Backblaze B2) e um arquivo `rclone.conf` protegido no host. Exemplo OCI Object Storage compatível com S3:

```ini
[oci]
type = s3
provider = Other
env_auth = false
access_key_id = <customer-secret-key-id>
secret_access_key = <customer-secret-key>
endpoint = <namespace>.compat.objectstorage.<regiao>.oraclecloud.com
region = <regiao>
```

Depois ajuste no `.env`: `PORTAL_BACKUP_RCLONE_CONFIG_HOST_FILE=/opt/anducore-portal/secrets/rclone.conf` e `BACKUP_RCLONE_REMOTE=oci:<bucket>/daily`, e recrie o serviço com `docker compose up -d portal-backup`. Valide com um backup manual e `rclone lsf` no destino. O ideal é que o bucket tenha retenção/versionamento e credenciais somente de escrita ou de escopo mínimo, para que um invasor na VPS não consiga apagar os backups externos.

**Inventário de segredos necessários à recuperação do portal:** senha PostgreSQL, chave privada Ed25519 de assinatura de licenças, senha SMTP/segredos Paddle, chave privada age dos backups (somente para restaurar) e configuração rclone do destino externo. Todos exceto a chave age já residem em `/opt/anducore-portal/secrets/` e no `.env`; a chave age privada reside apenas com o operador.

### 6.11 Migração validada para a VPS Oracle

A migração do laboratório doméstico para a VPS Oracle foi concluída em 2026-12-12 com estes pontos operacionais:

- a VM usa arquitetura ARM64 (`VM.Standard.A1.Flex`); as imagens `anducore/portal-api` e `anducore/portal-web` foram construídas nativamente na própria VM, sem depender de imagens `linux/amd64` do laboratório;
- o repositório ficou em `/opt/anducore-dmc`, a configuração operacional em `/opt/anducore-portal`, e a unidade `anducore-portal.service` foi habilitada no systemd;
- os artefatos de download foram copiados para `/opt/anducore-portal/artifacts` e conferidos por SHA-256 antes da montagem;
- o PostgreSQL foi exportado do laboratório por dump e restaurado na VPS, preservando contas, instalações, licenças e a chave privada de assinatura de licenças;
- o `.env` foi ajustado para `https://portal.anducore.com`, cookies seguros e `PORTAL_SITE_ADDRESS=portal.anducore.com`; o Caddy emitiu automaticamente certificado Let's Encrypt;
- SMTP foi configurado com Titan em `smtp.titan.email:587` STARTTLS usando `support@anducore.com`, com senha somente em `/opt/anducore-portal/secrets/smtp-password`;
- a validação final confirmou HTTPS externo, redirecionamento HTTP→HTTPS, health `0.1.26`, login de conta migrada, catálogo de downloads protegido por autenticação e fluxo real de confirmação de e-mail.

Depois da migração inicial, o DNS raiz também foi consolidado na VPS: `anducore.com` passou a resolver somente para `<IP-da-VPS-antiga>` e `www.anducore.com` permaneceu como alias/CNAME do domínio raiz. Em seguida, o Caddy foi configurado para atender `portal.anducore.com`, `anducore.com` e `www.anducore.com`, emitir os certificados correspondentes e redirecionar permanentemente o domínio raiz/www para o host canônico `https://portal.anducore.com`. A validação confirmou certificados Let's Encrypt válidos para os três nomes e redirecionamento de raiz/www com status final HTTP 200 no host canônico.

Ao repetir uma migração, não copie dumps, pacotes ou arquivos de segredos para repositório nem os deixe em `/tmp` depois da restauração. Remova arquivos temporários sensíveis conscientemente e confirme contagem de contas/instalações/licenças antes de desligar a instalação anterior.


### 6.11.2 Monitoramento e alertas operacionais

**Monitoramento e alertas (serviço `portal-monitor`):** desde 2026-12-13 o Compose inclui também o serviço `portal-monitor` (imagem `anducore/portal-monitor`, fontes em `infra/portal/monitoring/`), que executa uma rodada de verificações na inicialização e a cada 15 minutos (`MONITOR_INTERVAL_SECONDS`), cobrindo o requisito 16.1.3 do portal:

1. **containers** — todos os serviços esperados rodando e saudáveis, via socket Docker montado;
2. **api-interna** — `GET /api/v1/health` pela rede interna;
3. **api-externa** — o mesmo health pelo caminho público HTTPS/Caddy, validando proxy e TLS ponta a ponta;
4. **postgres** — consulta real de saúde/capacidade, incluindo tamanho do banco em MB e número de conexões, com alerta antecipado ao atingir 80 conexões (`MONITOR_POSTGRES_MAX_CONNECTIONS`);
5. **disco** — espaço livre mínimo de 2 GB e uso máximo de 85% no filesystem que hospeda os dados;
6. **cpu** — uso médio de CPU da VPS entre rodadas, calculado pelos contadores acumulados de `/proc/stat`, com limite padrão de 90% e `loadavg` no detalhe;
7. **memoria** — percentual de memória efetivamente usada da VPS a partir de `MemTotal`/`MemAvailable`, com limite padrão de 90%;
8. **cpu-tendencia** — média móvel das últimas 6 horas de CPU, com alerta antecipado a partir de 75% antes que a saturação crítica se consolide;
9. **memoria-tendencia** — média móvel das últimas 24 horas de memória, com alerta antecipado a partir de 80%;
10. **postgres-tendencia** — taxa linear de crescimento do banco nas últimas 72 horas, com alerta antecipado quando a expansão média supera 100 MB/dia (`MONITOR_POSTGRES_GROWTH_WARN_MB_PER_DAY`) antes de comprometer o armazenamento;
11. **disco-tendencia** — projeção linear do uso de disco nas últimas 72 horas, alertando quando a tendência cruza o limite de 85% dentro das próximas 48 horas ou quando a média já passa de 75%;
12. **tls** — certificado de `portal.anducore.com` obtido por conexão real, com alerta quando faltam menos de 14 dias para expirar;
13. **backup** — frescor do último backup bem-sucedido (máximo 26 horas) pelo status JSON do serviço `portal-backup`;
14. **segredos** — comparação contínua de SHA-256, modo e dono dos arquivos de `secrets/` com a linha de base registrada;
15. **erros-aplicacao** — varredura dos últimos 20 minutos de logs do portal-api por entradas `"level":"ERROR"` (que incluem falhas de envio de e-mail, processamento de webhooks Paddle e billing), com as primeiras mensagens incluídas no alerta.

Cada verificação mantém estado persistente no volume `monitor-status`: o alerta por e-mail/webhook (mesmo canal SMTP dos alertas de backup) é enviado **somente na transição para falha**, uma mensagem de recuperação é enviada quando a verificação volta ao normal e lembretes são reenviados no máximo a cada 6 horas enquanto a falha persistir — evitando tanto silêncio quanto spam. Amostras de CPU, memória, disco e tamanho do PostgreSQL ficam em `/monitor-status/*.samples` por até 7 dias; as tendências entram em operação depois de pelo menos 8 amostras e cobertura temporal mínima de 2 horas para CPU, 6 horas para memória e 24 horas para disco/PostgreSQL, evitando projeções a partir de oscilações de poucos minutos ou histórico esparso. CPU e memória usam média móvel porque oscilam naturalmente; crescimento do PostgreSQL usa taxa linear em MB/dia; disco usa projeção linear porque consumo de armazenamento é cumulativo. Os limiares podem ser ajustados pelas variáveis `MONITOR_*` documentadas em `infra/portal/docker/.env.example`. O estado consolidado de cada rodada fica em `/monitor-status/last-run.json` e o healthcheck do container reflete rodadas recentes. Nota de segurança: o socket Docker é montado para inspeção de saúde e logs; o container não expõe portas e executa somente os scripts versionados, mas o socket equivale a controle do Docker — esse é um motivo adicional para manter a VPS endurecida e o acesso SSH restrito.

**Tolerância a janelas de deploy:** sem proteção, cada `compose up -d --build` gerava alertas falsos — o monitor sobe antes dos demais containers ficarem healthy e a primeira rodada enxergava api/caddy/backup ainda iniciando, disparando e-mails de falha seguidos de recuperação segundos depois (observado no deploy da 0.8.1 em 2026-12-24). Três proteções evitam o ruído sem silenciar falhas reais: `MONITOR_STARTUP_DELAY_SECONDS` (padrão 120s) atrasa a primeira rodada após o boot do container; a verificação `containers` trata `ausente`/`parado`/`starting` como transitórios e re-sonda a cada `MONITOR_SETTLE_POLL_SECONDS` (15s) até `MONITOR_SETTLE_MAX_SECONDS` (120s) antes de reportar — estados não transitórios como `unhealthy` após o `start_period` do healthcheck continuam imediatos; e `api-externa`/`tls` ganham uma segunda sondagem após `MONITOR_EXTERNAL_RETRY_SECONDS` (60s) quando a primeira falha, cobrindo a janela curta de recriação do caddy. Falhas reais seguem alertando, apenas 1–2 minutos depois. Nota de observabilidade: transições detectadas por rodadas manuais (`docker exec ... monitor.sh`) escrevem `FALHA`/`RECUPERADO`/envios de alerta no stdout da sessão do operador, não em `docker logs` — o e-mail continua sendo enviado normalmente.

Operação:

```bash
sudo docker logs -f anducore-portal-monitor          # acompanhar rodadas
sudo docker exec anducore-portal-monitor cat /monitor-status/last-run.json
sudo docker exec anducore-portal-monitor /usr/local/bin/monitor.sh   # rodada manual
sudo docker exec anducore-portal-monitor ls -l /monitor-status       # estados e histórico de amostras
sudo docker exec anducore-portal-monitor cat /monitor-status/disco.samples
```

A validação de 2026-12-13 confirmou as verificações originais passando na VPS e a cadeia completa de alerta: falha simulada de endpoint externo gerou transição para falha e e-mail real de alerta entregue pelo Titan. Em 0.1.44 a cobertura foi ampliada para capacidade da VPS e tendências; a validação de código conferiu sintaxe POSIX com `dash -n`, YAML do Compose e execução instrumentada com comandos simulados. A validação operacional na VPS deve acompanhar as primeiras rodadas após a implantação e, preferencialmente, um teste controlado de limiar reduzido para confirmar recebimento do e-mail antecipado. Dashboards gráficos seguem como evolução posterior; o requisito de beta cobre disponibilidade, capacidade e falhas operacionais com alertas antecipados, atendido por este serviço.


### 6.11.3 Provisionamento reproduzível com Ansible

Desde 2026-12-13, o provisionamento da VPS está versionado e é executável em `infra/portal/ansible/` (playbook.yml, templates, group_vars). O playbook converge uma VPS Ubuntu 24.04 Oracle Cloud do zero até o estado operacional: pacotes base, repositório e Docker oficiais com plugin Compose, grupo docker do usuário operacional, regras iptables com as exceções Oracle preservadas (validadas por `iptables-restore --test` antes de aplicar), estrutura de diretórios, sincronização da cópia do repositório a partir do nó de controle, instalação de compose/Caddyfile/unidade systemd, verificação de presença dos segredos e subida dos serviços com espera do health do portal-api.

Operação a partir de uma estação Linux/macOS ou WSL com ansible-core ≥ 2.16 e coleção `ansible.posix`:

```bash
cd infra/portal/ansible
cp inventory.example.ini inventory.ini   # ajuste host/usuário/chave
ansible-playbook playbook.yml --check --diff   # dry-run
ansible-playbook playbook.yml                  # aplica/converge
```

Propriedades e limites conscientes:

- **Idempotente e seguro para reexecutar**: a validação na VPS real em 2026-12-13 convergiu a máquina de produção sem indisponibilidade e a segunda execução reportou `changed=0, failed=0` com health 200. Pode ser usado como verificação contínua de drift.
- **Nunca sobrescreve `.env` nem segredos**: o `.env` é criado por template somente se inexistente (`force: false`); segredos são verificados quanto à presença e o playbook falha com orientação de restauração. Segredos podem ser centralizados cifrados com Ansible Vault — modelo em `group_vars/all/vault.yml.example` (`vault.yml` real nunca é versionado).
- **Escrita opcional de segredos a partir do Vault (2026-12-18)**: com `portal_write_secrets=true`, o playbook grava em `/opt/anducore-portal/secrets/` os valores definidos no vault cifrado — chave Ed25519 de licenciamento, chave pública age, senha SMTP, credenciais Paddle e configuração rclone — com `root:10001`/0640 e `no_log`. Somente variáveis definidas são gravadas; a restauração manual continua disponível quando a opção está desativada (padrão).
- **Sincronização opcional de artefatos (2026-12-18)**: com `portal_sync_artifacts=true`, o playbook republica o catálogo de `dist/portal-artifacts/` do nó de controle via rsync (`--chown=root:10001`, `delete:false` por segurança) e verifica automaticamente presença/tamanho/SHA-256 de todos os itens do manifesto ativo com `files/verify_artifacts.py`, falhando a execução em qualquer divergência.
- **Restauração automatizada do banco (2026-12-18)**: o playbook separado `restore.yml` executa o procedimento da seção 6.11.1 de ponta a ponta — copia backup/chave somente durante a execução, para o `portal-api`, roda o `restore.sh`, reporta contagens exatas das tabelas centrais, religa o serviço, aguarda health e remove todo material sensível mesmo em falha. Produção exige `-e portal_restore_confirm=RESTAURAR`; `-e portal_restore_test_mode=true` restaura em `portal_restore_test` sem interromper o serviço.
- O procedimento consolidado de reconstrução completa/migração de VPS, com ordem de execução, checklist de validação ponta a ponta e cutover de DNS, está em `docs/runbooks/portal-disaster-recovery.md`.
- **Passos manuais documentados restantes** em reconstrução total: criação da VPS/compartimento no provedor e regras de rede 80/443 no painel, provisionamento do acesso SSH inicial e ajuste do `.env` para o domínio correto. Fora isso, o playbook e o `restore.yml` cobrem todo o restante.
- A sincronização do repositório usa rsync a partir do checkout do nó de controle (mecanismo validado na VPS em 2026-12-13); com `portal_sync_repo=false` o playbook converge sem tocar na cópia do repositório.
- **Peculiaridade netfilter-persistent**: o serviço aplica regras com `--noflush` para preservar cadeias dinâmicas do Docker; reinícios manuais repetidos do serviço acumulam cópias benignas das regras estáticas (aceites duplicados sem efeito funcional). Em boot normal as tabelas partem vazias e não há duplicação. Não use restart do netfilter-persistent como rotina; mudanças de regras devem passar pelo template do playbook.
- A validação executada cobriu convergência e idempotência na máquina real de produção; uma reconstrução bare-metal completa em VPS nova permanece como exercício recomendado antes do beta (pode ser feita em VPS Always Free adicional temporária e destruída em seguida).


### 6.11.4 Proteção da chave de licenciamento na fase beta — controles compensatórios

Por decisão do responsável registrada em 2026-12-13 (item 16.1.1 de `docs/portal/portal-comercial.md`), a exigência de KMS/HSM foi adiada durante o beta fechado: a chave privada Ed25519 de assinatura de licenças permanece em arquivo na VPS, protegida pelos seguintes controles compensatórios implementados e verificados:

1. **Permissões restritas verificadas:** `/opt/anducore-portal/secrets/license-signing-private-key` com dono `root:10001` e modo `640` — somente o container portal-api (UID/GID 10001) lê a chave; nenhum outro serviço ou usuário comum tem acesso.
2. **Acesso SSH somente por chave pública** verificado na VPS: `PasswordAuthentication no`, `PermitRootLogin without-password` — não há superfície de força bruta de senha (por isso fail2ban é desnecessário neste perfil).
3. **Criptografia do volume em repouso:** os boot/block volumes OCI são cifrados por padrão pela plataforma Oracle, cobrindo o arquivo mesmo em caso de acesso ao armazenamento subjacente.
4. **Monitoramento de integridade contínuo:** o serviço `portal-monitor` calcula SHA-256, modo e dono de todos os arquivos de `secrets/` a cada 15 minutos e alerta por e-mail sobre qualquer divergência da linha de base — detecção testada em 2026-12-13 com divergência simulada gerando alerta. Após qualquer rotação/troca intencional de segredo, renove a linha de base: `sudo docker exec anducore-portal-monitor rm /monitor-status/secrets.baseline` e aguarde a próxima rodada (a baseline é recriada automaticamente).
5. **Cópia offline em custódia do operador:** a chave privada foi copiada com verificação de SHA-256 para a estação do operador (fora da VPS e fora do repositório, em `C:/Users/andre/.anducore/portal-license-signing-private-key`, assim como a chave age de backups). Recomenda-se mover/duplicar ambas para um cofre de senhas ou armazenamento cifrado offline. Sem essa cópia, a perda da VPS impediria novas assinaturas de licença ao fim da tolerância offline dos servidores.
6. **Inventário e recuperação documentados:** a chave consta do inventário de segredos da seção 6.11.1 e o procedimento de rotação/substituição da instalação está coberto pelo fluxo de migração do portal.
7. **Redução de blast radius:** a chave assina apenas tokens de licença de validade técnica curta (7 dias, renovação periódica); comprometimento detectado pode ser contido por revogação/rotação sem impacto permanente, e o monitoramento de erros/integridade reduz o tempo de detecção.

**Compromisso de saída:** antes da versão oficial final em produção, a assinatura migrará para solução robusta — HSM/token hardware com suporte nativo a Ed25519 (ex.: YubiHSM 2), mudança de esquema para curva NIST compatível com KMS cloud ou serviço gerenciado equivalente — decisão registrada no item 16.1.1 da especificação do portal. Na avaliação dessa migração, considerar que o AWS KMS não suporta Ed25519.

### 6.11.5 Implantação operacional do painel interno 0.2.3

A implantação da versão 0.2.3 na VPS Oracle foi concluída em 2026-12-14 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261214T153044Z.pgdump.age` (47.313 bytes) antes de qualquer alteração; backup pós-migração/bootstrap também concluído em `portal-20261214T154037Z.pgdump.age` (53.144 bytes);
- pacote fonte do commit `816a964384575875be682d3652418d7cd01c5171` transferido com SHA-256 `ff1f6e5ddb90a52128c7b8b25131227846af155a2165ab8bf7ac8091934420f3`; a cópia anterior do repositório ficou em `/opt/anducore-dmc-backup-pre-0.2.3-20261214T153116Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.3-20261214T153139Z`;
- imagens ARM64 `anducore/portal-api:0.2.3`, `anducore/portal-web:0.2.3`, `anducore/portal-backup:0.2.3` e `anducore/portal-monitor:0.2.3` construídas nativamente na VPS; todos os containers ficaram ativos após a recriação e os serviços com healthcheck ficaram saudáveis;
- migração `000005_internal_admin.sql` aplicada na inicialização; health interno e externo passaram a responder `{"status":"ok","version":"0.2.3"}` e o bundle público foi verificado contendo a rota/código da área `#/admin`;
- bootstrap criou `admin@anducore.com` como `operator`, com auditoria `admin.user.bootstrapped`; login HTTPS, cookie `portal_internal_session`, início da configuração de MFA, consulta de sessão e logout com invalidação posterior (HTTP 401) foram validados sem expor segredos nos logs;
- depois da validação, o `.env` voltou para `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_EMAIL=`, `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_PASSWORD_HOST_FILE=/dev/null` e `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_PASSWORD_CONTAINER_FILE=`; o arquivo temporário da senha bootstrap foi removido do host e o `portal-api` recriado. A senha inicial em texto claro existe somente na custódia da estação do operador, fora do repositório, e deve ser movida para um cofre de senhas;
- a conclusão do MFA no aplicativo autenticador é ação manual imediata do operador no primeiro acesso a `https://portal.anducore.com/#/admin`; até essa conclusão, os endpoints operacionais do painel permanecem bloqueados pela aplicação;
- o monitoramento registrou falhas transitórias esperadas de containers/API externa/TLS durante a recriação e divergência intencional de segredos pela adição/remoção do bootstrap; após renovação da linha de base de integridade, a rodada manual final reportou 15/15 verificações `ok` (`containers`, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional.

### 6.11.6 Implantação operacional do portal 0.2.6

A publicação dos artefatos 0.2.6 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-15 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261215T022114Z.pgdump.age` (53.262 bytes) antes de qualquer alteração;
- pacote fonte do commit `9166ab00f8c04f3ccf0c9056bab05fce85dadd27` transferido com SHA-256 `f38743ee7df48a886e1e108b1159144156c935d15592acd524f85ce802778565`; a cópia anterior do repositório ficou em `/opt/anducore-dmc-backup-pre-0.2.6-20261215T022401Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.6-20261215T022401Z`;
- pacote `portal-artifacts-0.2.6.tar.gz` transferido com SHA-256 `5448a06b36ead54cc0f300693d4414721b489d870c37ae5805ee2dd54bf1da4a`; o catálogo anterior ficou em `/opt/anducore-portal/artifacts-backup-pre-0.2.6-20261215T022236Z`; os quatro novos artefatos foram copiados no lugar com `root:10001`/`0640`, o manifesto novo foi validado contra presença, tamanho e SHA-256 antes do rename atômico e os arquivos de versões anteriores foram preservados fora do manifesto ativo;
- `.env` atualizado para `PORTAL_VERSION=0.2.6`; imagens ARM64 `anducore/portal-api:0.2.6`, `anducore/portal-web:0.2.6`, `anducore/portal-backup:0.2.6` e `anducore/portal-monitor:0.2.6` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.6"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.6` e o texto “Análise visual de uso de disco” da página `#/evolucao`;
- o endpoint `/api/v1/downloads` continuou exigindo autenticação interativa com HTTP 401 para acesso anônimo; dentro do container `portal-api`, os quatro arquivos 0.2.6 foram lidos e seus SHA-256 conferiram com o manifesto;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-6` versão 0.2.6 com SHA-256 e assinatura esperados, e uma faixa inicial do download retornou `Content-Disposition` e `X-Checksum-Sha256` corretos; nenhuma credencial temporária foi registrada em logs ou documentação;
- backup pós-recriação concluído com sucesso em `portal-20261215T022551Z.pgdump.age` (53.262 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (`containers`, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação).

### 6.11.7 Implantação operacional do portal 0.2.7

A publicação dos seis artefatos 0.2.7 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-15 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261215T115736Z.pgdump.age` (53.347 bytes) antes de qualquer alteração;
- pacote fonte do commit `8943206ecebff9e4d5a35afc2e8c05eac01162b5` transferido com SHA-256 `d89bee2f3ebef5d8843179a6f00c94ee762ca38bfb6b659974d80c3ee111e8df`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.7-20261215T120001Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.7-20261215T120001Z`;
- pacote `portal-artifacts-0.2.7.tar.gz` transferido com SHA-256 `b0ce8fe050c47614bb176b2fc97f7e6a7298872fc00a1819c31a2fa2f77bf6e1`; o catálogo anterior ficou em `/opt/anducore-portal/artifacts-backup-pre-0.2.7-20261215T120001Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640`, o manifesto novo foi validado contra presença, tamanho e SHA-256 antes do rename atômico e os arquivos de versões anteriores foram preservados fora do manifesto ativo;
- `.env` atualizado para `PORTAL_VERSION=0.2.7`; imagens ARM64 `anducore/portal-api:0.2.7`, `anducore/portal-web:0.2.7`, `anducore/portal-backup:0.2.7` e `anducore/portal-monitor:0.2.7` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.7"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.7` e as instruções Linux `systemctl status dmc-server.service` da central de ajuda;
- o endpoint `/api/v1/downloads` continuou exigindo autenticação interativa com HTTP 401 para acesso anônimo; dentro do container `portal-api`, os seis arquivos 0.2.7 foram lidos e seus SHA-256 conferiram com o manifesto;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-7` versão 0.2.7 com SHA-256 e assinatura esperados, e uma faixa inicial do download retornou `Content-Disposition` e `X-Checksum-Sha256` corretos; a consulta equivalente para `linux/amd64` retornou explicitamente `supported:false` e `update:null`, confirmando que os DEBs publicados não ativam autoatualização assistida nesta etapa; nenhuma credencial temporária foi registrada em logs ou documentação;
- backup pós-recriação concluído com sucesso em `portal-20261215T120208Z.pgdump.age` (53.347 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (`containers`, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional.

### 6.11.8 Implantação operacional do portal 0.2.8

A publicação dos seis artefatos 0.2.8 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-15 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261215T132725Z.pgdump.age` (53.514 bytes) antes de qualquer alteração;
- pacote fonte do commit `d63c427ec396e848a0c2a06f6ddd8cf04405ad06` transferido com SHA-256 `09d2ecc7742d910baff0f7fab99b813857704be6849ba712ef0b9a48eca6bc39`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.8-20261215T133019Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.8-20261215T133019Z`;
- pacote `portal-artifacts-0.2.8.tar.gz` transferido com SHA-256 `baa9919ecccd64b6f879bf98e6bcf8f5e7a40cc931f9ec43e657582159ddec39`; o catálogo anterior ficou em `/opt/anducore-portal/artifacts-backup-pre-0.2.8-20261215T132831Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640`, o manifesto novo foi validado contra presença, tamanho e SHA-256 antes do rename atômico e os arquivos de versões anteriores foram preservados fora do manifesto ativo;
- `.env` atualizado para `PORTAL_VERSION=0.2.8`; imagens ARM64 `anducore/portal-api:0.2.8`, `anducore/portal-web:0.2.8`, `anducore/portal-backup:0.2.8` e `anducore/portal-monitor:0.2.8` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.8"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.8` e o texto “Atualização assistida do servidor Linux”;
- o endpoint `/api/v1/downloads` continuou exigindo autenticação interativa com HTTP 401 para acesso anônimo; dentro do container `portal-api`, os seis arquivos 0.2.8 foram lidos e seus SHA-256 conferiram com o manifesto;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-8` para Windows x64, `server-linux-amd64-0-2-8` para Linux amd64 e `server-linux-arm64-0-2-8` para Linux arm64, todos versão 0.2.8 com `os_type`/`arch`, SHA-256 e assinatura esperados; uma faixa inicial de cada download retornou `Content-Disposition` e `X-Checksum-Sha256` corretos; nenhuma credencial temporária foi registrada em logs ou documentação;
- backup pós-recriação concluído com sucesso em `portal-20261215T133656Z.pgdump.age` (53.660 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (`containers`, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação.

### 6.11.9 Implantação operacional do portal 0.2.9

A publicação dos seis artefatos 0.2.9 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-15 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261215T150229Z.pgdump.age` (53.659 bytes) antes de qualquer alteração;
- pacote fonte do commit `2d8844c052a6ef4fe61e35cc6fbcaf94936493eb` transferido com SHA-256 `1da13c8795568198f98cf6474e2e3510303494344db94f4bf88dbe3d635b6816`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.9-20261215T150433Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.9-20261215T150433Z`;
- pacote `portal-artifacts-0.2.9.tar.gz` transferido com SHA-256 `543ea267b481f0be9ac0be1adf54a5d5e5b0c1a07dd804f8c365dcec40d9af7b`; o catálogo anterior ficou em `/opt/anducore-portal/artifacts-backup-pre-0.2.9-20261215T150333Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640`, o manifesto novo foi validado contra presença, tamanho e SHA-256 antes do rename atômico e os arquivos de versões anteriores foram preservados fora do manifesto ativo;
- `.env` atualizado para `PORTAL_VERSION=0.2.9`; imagens ARM64 `anducore/portal-api:0.2.9`, `anducore/portal-web:0.2.9`, `anducore/portal-backup:0.2.9` e `anducore/portal-monitor:0.2.9` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.9"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.9` e o texto “Anotações operacionais do dispositivo”;
- os endpoints `/api/v1/downloads` e `/api/v1/downloads/{artifactID}/file` continuaram exigindo autenticação interativa com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.9 foram lidos e seus SHA-256 conferiram com o manifesto;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-9` para Windows x64, `server-linux-amd64-0-2-9` para Linux amd64 e `server-linux-arm64-0-2-9` para Linux arm64, todos versão 0.2.9 com `os_type`/`arch`, SHA-256 e assinatura esperados; uma faixa inicial de cada download retornou `Content-Disposition` e `X-Checksum-Sha256` corretos; nenhuma credencial temporária foi registrada em logs ou documentação;
- backup pós-recriação concluído com sucesso em `portal-20261215T151116Z.pgdump.age` (53.795 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (`containers`, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação.

### 6.11.10 Implantação operacional do portal 0.2.10

A publicação dos seis artefatos 0.2.10 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-15 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261215T160355Z.pgdump.age` (53.795 bytes) antes de qualquer alteração;
- pacote fonte do commit `36895b42b1a828f19d7c33ea999317c11d2df7ee` transferido com SHA-256 `a2641779f4183007c9a7899c244e8ab24ed5b057f47748e916ba57c942607c52`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.10-20261215T160506Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.10-20261215T160506Z`;
- pacote `portal-artifacts-0.2.10.tar.gz` transferido com SHA-256 `86dae95199eb39460ec5314112cfd1d659276efe01d9ae2efffe6c32835569d3`; o catálogo anterior ficou em `/opt/anducore-portal/artifacts-backup-pre-0.2.10-20261215T160650Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640`, o manifesto novo foi validado contra presença, tamanho e SHA-256 antes do rename atômico e os arquivos de versões anteriores foram preservados fora do manifesto ativo;
- `.env` atualizado para `PORTAL_VERSION=0.2.10`; imagens ARM64 `anducore/portal-api:0.2.10`, `anducore/portal-web:0.2.10`, `anducore/portal-backup:0.2.10` e `anducore/portal-monitor:0.2.10` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.10"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.10` e o texto “Usuários e sessões no monitoramento”;
- os endpoints `/api/v1/downloads` e `/api/v1/downloads/{artifactID}/file` continuaram exigindo autenticação interativa com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.10 foram lidos e seus SHA-256 conferiram com o manifesto;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-10` para Windows x64, `server-linux-amd64-0-2-10` para Linux amd64 e `server-linux-arm64-0-2-10` para Linux arm64, todos versão 0.2.10 com `os_type`/`arch`, SHA-256 e assinatura esperados; uma faixa inicial de cada download retornou HTTP 206 com `Content-Disposition` e `X-Checksum-Sha256` corretos; nenhuma credencial temporária foi registrada em logs ou documentação;
- backup pós-recriação concluído com sucesso em `portal-20261215T161121Z.pgdump.age` (53.939 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (`containers`, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência foram removidos da VPS.

### 6.11.11 Implantação operacional do portal 0.2.12

A publicação dos seis artefatos 0.2.12 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-15 com este registro operacional. A versão 0.2.11 não foi publicada individualmente por ser estritamente inferior à 0.2.12, que a contém integralmente:

- backup manual pré-deploy concluído com sucesso em `portal-20261215T214519Z.pgdump.age` (54.053 bytes) antes de qualquer alteração;
- pacote fonte do commit `8b9434b` transferido com SHA-256 `6a9a9f8d496d32f52e76c7093aa7838107674b246161edf60d028ee3a62ca103`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.12-20261215T214535Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.12-20261215T214535Z`;
- pacote `portal-artifacts-0.2.12.tar.gz` transferido com SHA-256 `679cdeb52e0bf42e286265a5cc8a5b3c314947f826b6de99dbd486c99583401b`; o catálogo anterior ficou em `/opt/anducore-portal/artifacts-backup-pre-0.2.12-20261215T214535Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640`, o manifesto novo foi validado contra presença, tamanho, SHA-256 e versão antes do rename atômico e os arquivos de versões anteriores foram preservados fora do manifesto ativo;
- `.env` atualizado para `PORTAL_VERSION=0.2.12`; `docker-compose.yml` e `Caddyfile` permaneceram idênticos aos do repositório; imagens ARM64 `anducore/portal-api:0.2.12`, `anducore/portal-web:0.2.12`, `anducore/portal-backup:0.2.12` e `anducore/portal-monitor:0.2.12` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis e sem reinícios;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.12"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.12` ("Processos, serviços, telas e temperaturas no monitoramento") e a entrada `0.2.11`;
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.12 foram lidos e seus SHA-256 conferiram com os hashes do build;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-12` para Windows x64, `server-linux-amd64-0-2-12` para Linux amd64 e `server-linux-arm64-0-2-12` para Linux arm64, todos versão 0.2.12 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada download retornou HTTP 206 com `Content-Disposition` e `X-Checksum-Sha256` corretos; nenhuma credencial temporária foi registrada em logs ou documentação;
- backup pós-recriação concluído com sucesso em `portal-20261215T214930Z.pgdump.age` (54.273 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência foram removidos da VPS.

### 6.11.12 Implantação operacional do portal 0.2.13

A publicação dos seis artefatos 0.2.13 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-15 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261215T234810Z.pgdump.age` (54.316 bytes) antes de qualquer alteração;
- pacote fonte do commit `0ff006395fb98d4efa11f598293912463490407a` transferido com SHA-256 `c17810332e4265e749a86174b8d18818e63474e795c78e15d562bb6fdcb505d1`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.13-20261215T235041Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.13-20261215T235041Z`;
- pacote `portal-artifacts-0.2.13.tar.gz` transferido com SHA-256 `d93220f5a585abd04ea6ecde01935265c97b2454ac3db732ab61c1f3e7bc8052`; o catálogo anterior ficou em `/opt/anducore-portal/artifacts-backup-pre-0.2.13-20261215T234928Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640`, o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização antes do rename atômico e os arquivos de versões anteriores foram preservados fora do manifesto ativo;
- `.env` atualizado para `PORTAL_VERSION=0.2.13`; `docker-compose.yml` e `Caddyfile` permaneceram idênticos aos do repositório; imagens ARM64 `anducore/portal-api:0.2.13`, `anducore/portal-web:0.2.13`, `anducore/portal-backup:0.2.13` e `anducore/portal-monitor:0.2.13` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis e sem reinícios inesperados;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.13"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.13`;
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.13 foram lidos e seus SHA-256 conferiram com os hashes do build;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-13` para Windows x64, `server-linux-amd64-0-2-13` para Linux amd64 e `server-linux-arm64-0-2-13` para Linux arm64, todos versão 0.2.13 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada download retornou HTTP 206 com `Content-Disposition` e `X-Checksum-Sha256` corretos; nenhuma credencial temporária foi registrada em logs ou documentação;
- backup pós-recriação concluído com sucesso em `portal-20261215T235521Z.pgdump.age` (54.454 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência foram removidos da VPS.

### 6.11.13 Implantação operacional do portal 0.2.14

A publicação dos seis artefatos 0.2.14 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-16 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261216T014740Z.pgdump.age` (54.487 bytes) antes de qualquer alteração;
- pacote fonte do commit `6e98ac1f1acd09e4a67ef4ecfe6c43bd99883403` transferido com SHA-256 `a0e09e71667040b7ebc9b24a145c77c921815799c1de53fb2d093923ddba9373`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.14-20261216T014958Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.14-20261216T014958Z`;
- pacote `portal-artifacts-0.2.14.tar.gz` transferido com SHA-256 `7c18e973b0f01da7e1f0799a219cacd2477b936b249df45fdc348c79e332825c`; o catálogo anterior ficou em `/opt/anducore-portal/artifacts-backup-pre-0.2.14-20261216T014858Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640`, o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização antes do rename atômico e os arquivos de versões anteriores foram preservados fora do manifesto ativo;
- `.env` atualizado para `PORTAL_VERSION=0.2.14`; `docker-compose.yml` e `Caddyfile` permaneceram idênticos aos do repositório; imagens ARM64 `anducore/portal-api:0.2.14`, `anducore/portal-web:0.2.14`, `anducore/portal-backup:0.2.14` e `anducore/portal-monitor:0.2.14` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis e sem reinícios inesperados;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.14"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.14`;
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.14 foram lidos e seus SHA-256 conferiram com os hashes do build;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-14` para Windows x64, `server-linux-amd64-0-2-14` para Linux amd64 e `server-linux-arm64-0-2-14` para Linux arm64, todos versão 0.2.14 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial do download Windows retornou HTTP 206 com `Content-Disposition` e `X-Checksum-Sha256` corretos; nenhuma credencial temporária foi registrada em logs ou documentação;
- backup pós-recriação concluído com sucesso em `portal-20261216T015254Z.pgdump.age` (54.574 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência foram removidos da VPS.

### 6.11.14 Implantação operacional do portal 0.2.15

A publicação dos seis artefatos 0.2.15 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-16 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261216T085416Z.pgdump.age` (54.574 bytes) antes de qualquer alteração;
- pacote fonte do commit `45d33f1e3ff4f7724414db9cb40ddd51edc7a546` transferido com SHA-256 `7b53ecddcb2a845654505b608a7168dd17a8a9d6f71944e77862141b8c6f0bee`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.15-20261216T085553Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.15-20261216T085553Z`;
- pacote `portal-artifacts-0.2.15.tar.gz` transferido com SHA-256 `303dfa171f869d73102e168abc2b89987aca15ad1a628ae74aca22710b5b11c2`; o catálogo anterior ficou em `/opt/anducore-portal/artifacts-backup-pre-0.2.15-20261216T085615Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640`, o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização antes do rename atômico e os arquivos de versões anteriores foram preservados fora do manifesto ativo;
- `.env` atualizado para `PORTAL_VERSION=0.2.15`; `docker-compose.yml` e `Caddyfile` permaneceram idênticos aos do repositório; imagens ARM64 `anducore/portal-api:0.2.15`, `anducore/portal-web:0.2.15`, `anducore/portal-backup:0.2.15` e `anducore/portal-monitor:0.2.15` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis e sem reinícios inesperados;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.15"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.15` e o texto “Dashboard expansível do dispositivo”;
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.15 foram lidos e seus SHA-256 conferiram com os hashes do build;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-15` para Windows x64, `server-linux-amd64-0-2-15` para Linux amd64 e `server-linux-arm64-0-2-15` para Linux arm64, todos versão 0.2.15 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial do download Windows retornou HTTP 206 com `Content-Disposition` e `X-Checksum-Sha256` corretos; nenhuma credencial temporária foi registrada em logs ou documentação;
- backup pós-recriação concluído com sucesso em `portal-20261216T090214Z.pgdump.age` (54.635 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência foram removidos da VPS.

### 6.11.15 Implantação operacional do aviso de fase Beta no site comercial

A atualização de conteúdo do portal-web comunicando a fase Beta foi implantada na VPS Oracle em 2026-12-16 com este registro operacional. Por ser uma correção exclusivamente de conteúdo estático do frontend, sem alteração de API, banco, artefatos ou versão de produto, a implantação manteve a versão `0.2.15` e recriou somente o serviço `caddy` (imagem `anducore/portal-web`):

- backup manual pré-deploy concluído com sucesso em `portal-20261216T110122Z.pgdump.age` (54.668 bytes) antes de qualquer alteração;
- pacote fonte do commit `6a49312` transferido com SHA-256 `74aeb18267ebe4265313997b0b39efe07c7e6fecd304049b6c2f97d086c43b7a` e conferido na VPS; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-beta-notice-20261216T110122Z`;
- imagem ARM64 `anducore/portal-web:0.2.15` reconstruída nativamente na VPS a partir da nova árvore e o container `anducore-portal-caddy` recriado com `--no-deps`, sem tocar em `portal-api`, `postgres`, `portal-backup` ou `portal-monitor`;
- health externo continuou respondendo `{"status":"ok","version":"0.2.15"}`; a raiz respondeu HTTP 200 com `Cache-Control: no-cache`; o bundle público foi verificado contendo os textos “Produto em fase de testes”, “Indisponível no Beta” e “Versão Beta — Device Management Center self-hosted”, e o CSS público foi verificado contendo a classe `marketing-beta-banner`;
- a rodada manual final do monitoramento reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação). Arquivos temporários de transferência foram removidos da VPS.

### 6.11.16 Implantação operacional da correção de espaçamentos do portal

A correção da cascata de camadas CSS e a compactação de espaçamentos verticais do portal-web foram implantadas na VPS Oracle em 2026-12-16 com este registro operacional. Por ser correção exclusivamente visual do frontend, sem alteração de API, banco, artefatos ou versão de produto, a implantação manteve a versão `0.2.15` e recriou somente o serviço `caddy` (imagem `anducore/portal-web`):

- causa raiz registrada: o CSS customizado do portal-web estava fora de camadas (unlayered) enquanto o Tailwind v4 emite utilitários em `@layer utilities`; CSS fora de camadas tem prioridade sobre CSS em camadas, portanto overrides intencionais como `pt-0`, `pb-0` e `pt-4` eram ignorados e as seções acumulavam o padding completo de `.marketing-section` (5,5rem em cima e embaixo). A correção envelopa o CSS customizado em `@layer components` e modera os paddings de hero/seções;
- backup manual pré-deploy concluído com sucesso em `portal-20261216T111523Z.pgdump.age` (54.668 bytes) antes de qualquer alteração;
- pacote fonte do commit `8f610d5` transferido com SHA-256 `b8e487c1f2252e47538db96937f52f21588d73f384c113f5690b93afc19b11a9` e conferido na VPS; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-spacing-20261216T111523Z`;
- imagem ARM64 `anducore/portal-web:0.2.15` reconstruída nativamente na VPS e o container `anducore-portal-caddy` recriado com `--no-deps`, sem tocar nos demais serviços;
- health externo continuou respondendo `{"status":"ok","version":"0.2.15"}`; a renderização pública foi verificada em navegador com padding da faixa Beta em 16px/0 (antes 88px/88px incorretos), padding do hero em 64px e gap header→conteúdo reduzido;
- a rodada manual final do monitoramento reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação). Arquivos temporários de transferência foram removidos da VPS.

### 6.11.17 Implantação operacional do portal 0.2.16

A publicação dos seis artefatos 0.2.16 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-16 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261216T133047Z.pgdump.age` (54.668 bytes) antes de qualquer alteração;
- pacote fonte do commit `6cf12236120e1f3010334356c56849c6af509450` transferido com SHA-256 `df04b5ec5b37fbe114f560b304885066234c145bdda67c17cd1aa506d9ac25bc`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.16-20261216T133357Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.16-20261216T133357Z`;
- pacote `portal-artifacts-0.2.16.tar.gz` transferido com SHA-256 `f6aace9b1cf796ae3a4ab777c35b578d7aa2a1a77865c357c2a5891ece2be97a`; o catálogo anterior ficou em `/opt/anducore-portal/artifacts-backup-pre-0.2.16-20261216T133149Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640`, o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização antes do rename atômico;
- `.env` atualizado para `PORTAL_VERSION=0.2.16`; `docker-compose.yml` e `Caddyfile` permaneceram idênticos aos do repositório; imagens ARM64 `anducore/portal-api:0.2.16`, `anducore/portal-web:0.2.16`, `anducore/portal-backup:0.2.16` e `anducore/portal-monitor:0.2.16` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis e sem reinícios inesperados;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.16"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.16` e o texto “Gerenciamento inicial de programas de inicialização”;
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.16 foram lidos e seus SHA-256 conferiram com os hashes do build;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-16` para Windows x64, `server-linux-amd64-0-2-16` para Linux amd64 e `server-linux-arm64-0-2-16` para Linux arm64, todos versão 0.2.16 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; nenhuma credencial temporária foi registrada em logs ou documentação;
- após essa validação, os 88 arquivos não referenciados pelo manifesto ativo foram removidos do diretório operacional somente depois de cada um ter tamanho e SHA-256 confirmados como idênticos no backup do catálogo; a limpeza liberou 1.257.310.738 bytes, reduziu o uso observado do disco de 60% para 57% e reverteu o alerta de tendência de disco sem excluir as cópias preservadas no backup;
- backup pós-recriação concluído com sucesso em `portal-20261216T133854Z.pgdump.age` (54.803 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação e o alerta temporário de tendência de disco. Arquivos temporários de transferência foram removidos da VPS.

### 6.11.18 Implantação operacional do portal 0.2.18

A publicação dos seis artefatos 0.2.18 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-16 com este registro operacional. A 0.2.17 não tinha sido publicada separadamente no portal; a implantação atualizou o ambiente diretamente de 0.2.16 para 0.2.18, com a página pública de evolução já contendo ambas as entradas de changelog:

- backup manual pré-deploy concluído com sucesso em `portal-20261216T154832Z.pgdump.age` (54.834 bytes) antes de qualquer alteração;
- pacote fonte do commit `006d36054c4fefde419f55ef87e08ea02a49b8e0` transferido com SHA-256 `d72aa8a1347abb2228850adde7903b6ce4e3b6acc15eba9cb231de2ded0f29aa`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.18-20261216T155042Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.18-20261216T155042Z`;
- pacote `portal-artifacts-0.2.18.tar.gz` transferido com SHA-256 `de2013c44bb57d0affa17867a28ccb553b1aed78e25fce4cc0e807440b7b14b5`; o catálogo anterior ficou no backup direto `/opt/anducore-portal/artifacts-backup-pre-0.2.18-20261216T155042Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640` e o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização antes do rename atômico;
- a primeira validação do manifesto foi interrompida antes do rename porque o script a executava como usuário sem permissão de leitura em arquivo `root:10001`/`0640`; nenhum manifesto parcial foi ativado. A validação foi repetida com privilégio adequado e só então ocorreu a ativação atômica. A reexecução também criou uma cópia aninhada redundante dentro do backup porque o teste `[ -d ]` sem privilégio não conseguia atravessar `/opt/anducore-portal`; o backup direto original foi confirmado e somente a cópia redundante recém-criada foi removida;
- `.env` atualizado para `PORTAL_VERSION=0.2.18`; `docker-compose.yml` e `Caddyfile` foram sincronizados a partir da árvore do commit e permaneceram sem diferença funcional; imagens ARM64 `anducore/portal-api:0.2.18`, `anducore/portal-web:0.2.18`, `anducore/portal-backup:0.2.18` e `anducore/portal-monitor:0.2.18` construídas nativamente na VPS e todos os containers ficaram ativos, com os serviços healthchecked saudáveis e sem reinícios inesperados;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.18"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.18` e o texto “Consulta remota de logs do Windows e Linux”;
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.18 foram lidos e seus SHA-256 conferiram com os hashes do build;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-18` para Windows x64, `server-linux-amd64-0-2-18` para Linux amd64 e `server-linux-arm64-0-2-18` para Linux arm64, todos versão 0.2.18 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação;
- após essa validação, os seis arquivos 0.2.16 não referenciados pelo manifesto ativo foram removidos do diretório operacional somente depois de cada um ter tamanho e SHA-256 confirmados como idênticos no backup do catálogo; a remoção totalizou 100.377.774 bytes e preservou as cópias no backup;
- o monitoramento expôs alerta de tendência de disco já observado nesta data. A investigação com `docker system df` identificou 9.366 GB de cache de build Docker reconstruível como principal consumo transitório, além do crescimento documentado dos backups completos de catálogo. O cache foi removido com `docker builder prune -af`; conjuntamente com a remoção da cópia aninhada redundante, o uso observado do filesystem caiu de 59% para 42% e a verificação `disco-tendencia` recuperou sem alteração de limiares;
- backup pós-recriação concluído com sucesso em `portal-20261216T160540Z.pgdump.age` (55.557 bytes); a rodada manual final do monitoramento em `2026-12-16T16:07:14Z` reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação e o alerta temporário de tendência de disco. Arquivos temporários de transferência foram removidos da VPS.

### 6.11.19 Implantação operacional do portal 0.2.19

A publicação dos seis artefatos 0.2.19 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-16 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261216T181027Z.pgdump.age` (56.142 bytes) antes de qualquer alteração;
- pacote fonte do commit `8964baa727c679bbe445a77e5758c7286cc80f54` transferido com SHA-256 `81eb4759f2b74184a7e4766ac67a3d56f905cc195a0a6afd318b6b51c30f6b18`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.19-20261216T181151Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.19-20261216T181151Z`;
- pacote `portal-artifacts-0.2.19.tar.gz` transferido com SHA-256 `5a4ee2ccf9e1cf3a82cb10aa7a3e756ab6d9f5adc79e2dad59c96e909c12a64d`; o catálogo anterior ficou no backup direto `/opt/anducore-portal/artifacts-backup-pre-0.2.19-20261216T181151Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640` e o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização antes do rename atômico;
- a primeira invocação do build foi interrompida antes de qualquer compilação porque o shell não privilegiado não conseguia entrar em `/opt/anducore-portal`; o build foi reexecutado com privilégio adequado (`sudo` antes do `cd`), sem impacto ao serviço. A permissão da raiz da árvore fonte recém-extraída também foi conferida e ajustada de volta para `0775` depois da substituição;
- `.env` atualizado para `PORTAL_VERSION=0.2.19`; `docker-compose.yml`, `Caddyfile` e a unidade systemd foram sincronizados a partir da árvore do commit e permaneceram sem diferença funcional; imagens ARM64 `anducore/portal-api:0.2.19`, `anducore/portal-web:0.2.19`, `anducore/portal-backup:0.2.19` e `anducore/portal-monitor:0.2.19` foram construídas nativamente na VPS antes da recriação e todos os containers ficaram ativos, com os serviços healthchecked saudáveis e sem reinícios inesperados;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.19"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.19` e o texto “Bloqueio remoto básico de sessões”;
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.19 foram lidos e seus SHA-256 conferiram com os hashes do build;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-19` para Windows x64, `server-linux-amd64-0-2-19` para Linux amd64 e `server-linux-arm64-0-2-19` para Linux arm64, todos versão 0.2.19 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação;
- após essa validação, os seis arquivos 0.2.18 não referenciados pelo manifesto ativo foram removidos do diretório operacional somente depois de cada um ter tamanho e SHA-256 confirmados como idênticos no backup do catálogo; a remoção totalizou 100.669.086 bytes e preservou as cópias no backup;
- o cache de build Docker criado pela compilação foi inspecionado e removido com `docker builder prune -af` por ser integralmente reconstruível; a limpeza liberou 1.882 GB e o uso observado do filesystem caiu de 46% para 42%, sem remover imagens antigas, volumes, banco, segredos ou backups;
- backup pós-recriação concluído com sucesso em `portal-20261216T182751Z.pgdump.age` (56.266 bytes); a rodada manual final do monitoramento em `2026-12-16T18:28:53Z` reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência/validação foram removidos da VPS.

### 6.11.20 Implantação operacional do portal 0.2.20

A publicação dos seis artefatos 0.2.20 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-17 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261217T090141Z.pgdump.age` (56.348 bytes) antes de qualquer alteração;
- pacote fonte do commit `7e08fff877651c8a9033d12561f7f25ac47ba988` transferido com SHA-256 `0cb8a940bc4e15556815606822ea4a61acb80198e6110f51fd861d04396aa121`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.20-20261217T090903Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.20-20261217T090903Z`;
- pacote `portal-artifacts-0.2.20.tar.gz` transferido com SHA-256 `5789aaeb1b36f7c42b0ee7a036db158a45fde8aa52b75168e0eaca75cb68217f`; o catálogo anterior ficou no backup direto `/opt/anducore-portal/artifacts-backup-pre-0.2.20-20261217T091058Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640` e o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização antes do rename atômico;
- `.env` atualizado para `PORTAL_VERSION=0.2.20`; `docker-compose.yml`, `Caddyfile` e a unidade systemd foram sincronizados a partir da árvore do commit e permaneceram sem diferença funcional; imagens ARM64 `anducore/portal-api:0.2.20`, `anducore/portal-web:0.2.20`, `anducore/portal-backup:0.2.20` e `anducore/portal-monitor:0.2.20` foram construídas nativamente na VPS antes da recriação e todos os containers ficaram ativos, com os serviços healthchecked saudáveis e sem reinícios inesperados;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.20"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.20` e o texto “Grupos de dispositivos”;
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.20 foram lidos e seus SHA-256 conferiram com os hashes do build;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-20` para Windows x64, `server-linux-amd64-0-2-20` para Linux amd64 e `server-linux-arm64-0-2-20` para Linux arm64, todos versão 0.2.20 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação. A primeira tentativa de criar essa instalação temporária por SQL não produziu linhas porque o `docker exec` foi invocado sem `-i` para encaminhar stdin ao `psql`; a falha foi detectada imediatamente pelo HTTP 401, corrigida na reexecução e não afetou o serviço nem deixou credencial persistente;
- após essa validação, os seis arquivos 0.2.19 não referenciados pelo manifesto ativo foram removidos do diretório operacional somente depois de cada um ter tamanho e SHA-256 confirmados como idênticos no backup do catálogo; a remoção totalizou 100.889.090 bytes e preservou as cópias no backup;
- o cache de build Docker criado pela compilação foi inspecionado e removido com `docker builder prune -af` por ser integralmente reconstruível; o cache de build ficou em 0 B e o uso observado do filesystem caiu de 47% para 43%, sem remover imagens antigas, volumes, banco, segredos ou backups;
- backup pós-recriação concluído com sucesso em `portal-20261217T094729Z.pgdump.age` (56.516 bytes); a rodada manual final do monitoramento em `2026-12-17T09:47:29Z` reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação). Arquivos temporários de transferência/validação foram removidos da VPS.

### 6.11.21 Implantação operacional do portal 0.2.21

A publicação dos seis artefatos 0.2.21 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-17 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261217T135001Z.pgdump.age` (56.552 bytes) antes de qualquer alteração;
- pacote fonte do commit `1dc82c58bf3e65435e58f834f1b1081098b92d17` transferido com SHA-256 `fa5a821ac70aa8d4626a37a8f0908a3d804e534eb5277509a2cafeb009036df6`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.21-20261217T135403Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.21-20261217T135403Z`;
- pacote `portal-artifacts-0.2.21.tar.gz` transferido com SHA-256 `d78d63c17627d7f0d94ba353e361b378cad86670727b514eee4ef47be21807b2`; o catálogo anterior ficou no backup direto `/opt/anducore-portal/artifacts-backup-pre-0.2.21-20261217T135321Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640` e o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização antes do rename atômico;
- `.env` atualizado para `PORTAL_VERSION=0.2.21`; `docker-compose.yml`, `Caddyfile` e a unidade systemd foram sincronizados a partir da árvore do commit e permaneceram sem diferença funcional. A primeira invocação do build repetiu a armadilha operacional já registrada de tentar entrar em `/opt/anducore-portal` sem privilégio; ela falhou antes de qualquer compilação, foi reexecutada imediatamente com `sudo` antes do `cd` e não afetou o serviço. Imagens ARM64 `anducore/portal-api:0.2.21`, `anducore/portal-web:0.2.21`, `anducore/portal-backup:0.2.21` e `anducore/portal-monitor:0.2.21` foram construídas nativamente na VPS antes da recriação e todos os containers ficaram ativos, com os serviços healthchecked saudáveis;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.21"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado `/assets/index-Dfk4Alu5.js` respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.21` e o texto “Permissões de arquivos”;
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.21 foram lidos e seus SHA-256 conferiram com os hashes do build;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-21` para Windows x64, `server-linux-amd64-0-2-21` para Linux amd64 e `server-linux-arm64-0-2-21` para Linux arm64, todos versão 0.2.21 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação;
- os seis arquivos 0.2.20 da geração anterior permaneceram retidos no diretório operacional e no backup do catálogo, totalizando 100.962.930 bytes; uma limpeza posterior só deve ocorrer depois de confirmar individualmente presença, tamanho e SHA-256 no backup;
- o cache de build Docker criado pela compilação foi inspecionado e removido com `docker builder prune -af` por ser integralmente reconstruível; a limpeza removeu 1.882 GB de cache, o cache ficou em 0 B e o uso observado do filesystem caiu de 48% para 44%, sem remover imagens antigas, volumes, banco, segredos ou backups;
- backup pós-recriação concluído com sucesso em `portal-20261217T140440Z.pgdump.age` (56.695 bytes); a rodada manual final do monitoramento em `2026-12-17T14:05:23Z` reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação). Arquivos temporários de transferência/validação foram removidos da VPS.

### 6.11.22 Implantação operacional do portal 0.2.22

A publicação dos seis artefatos 0.2.22 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-17 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261217T190511Z.pgdump.age` (56.776 bytes) antes de qualquer alteração;
- pacote fonte do commit `fa7daabd1d950c181402e7099b4533392975f771` transferido com SHA-256 `d45c5538831d2642006f23530528063e2f8e8ff40da0f8a8a165c8bddfb7d417`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.22-20261217T190630Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.22-20261217T190630Z`;
- pacote `portal-artifacts-0.2.22.tar.gz` transferido com SHA-256 `b03abb9eedd5bdd8275372a7eb4c3ad15be780912e737e21050f185d2779c2de`; o catálogo anterior ficou no backup direto `/opt/anducore-portal/artifacts-backup-pre-0.2.22-20261217T190630Z`; os seis novos artefatos foram copiados no lugar com `root:10001`/`0640` e o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização antes do rename atômico;
- `.env` atualizado para `PORTAL_VERSION=0.2.22`; `docker-compose.yml`, `Caddyfile` e a unidade systemd foram comparados entre a árvore anterior e a nova e permaneceram sem diferença funcional; imagens ARM64 `anducore/portal-api:0.2.22`, `anducore/portal-web:0.2.22`, `anducore/portal-backup:0.2.22` e `anducore/portal-monitor:0.2.22` foram construídas nativamente na VPS antes da recriação e todos os containers ficaram ativos, com os serviços healthchecked saudáveis;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.22"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200 após o 308 esperado; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado `/assets/index-BPFNUo8K.js` respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.22` e o texto "Implantação remota WinRM confiável";
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.22 foram lidos com sucesso;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-22` para Windows x64, `server-linux-amd64-0-2-22` para Linux amd64 e `server-linux-arm64-0-2-22` para Linux arm64, todos versão 0.2.22 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos (o checksum do artefato Windows conferiu com o hash do build); a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação. A primeira versão do script de validação usou o parâmetro de consulta errado (`os_type` em vez de `os`) e produziu campos nulos; a falha foi detectada imediatamente, corrigida na reexecução e não afetou o serviço — a credencial dessa tentativa também foi removida e verificada com 401;
- após essa validação, os seis arquivos 0.2.20 não referenciados pelo manifesto ativo foram removidos do diretório operacional somente depois de cada um ter tamanho e SHA-256 confirmados como idênticos no backup do catálogo; a remoção totalizou 100.962.930 bytes e preservou as cópias no backup. Os seis arquivos 0.2.21 permaneceram retidos no diretório operacional como geração anterior, incluindo no backup do catálogo;
- o cache de build Docker criado pela compilação foi inspecionado e removido com `docker builder prune -af` por ser integralmente reconstruível; a limpeza removeu 1.882 GB e o uso observado do filesystem ficou em 45%, sem remover imagens antigas, volumes, banco, segredos ou backups;
- backup pós-recriação concluído com sucesso em `portal-20261217T191616Z.pgdump.age` (56.946 bytes); a rodada manual final do monitoramento em `2026-12-17T19:17:10Z` reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência/validação foram removidos da VPS.

### 6.11.23 Implantação operacional do portal 0.2.24

A publicação dos seis artefatos 0.2.24 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-18 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261218T014753Z.pgdump.age` (57.135 bytes) antes de qualquer alteração;
- pacote fonte do commit `72823b10894624ae906caab28a956a2d0a570f76` transferido com SHA-256 `97a3bdd8aeca8e441d49f94503bd6d5593d0f62605ec40f9e8e3aa3746c333e1`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.24-20261218T015640Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.24-20261218T015640Z`;
- pacote `portal-artifacts-0.2.24.tar.gz` transferido com SHA-256 `70568ea4ad41f3f58544cbe9fe6d52d6a5fe42a05de7767419e590db183688d6`; o catálogo anterior ficou no backup direto `/opt/anducore-portal/artifacts-backup-pre-0.2.24-20261218T015640Z`; os seis novos artefatos foram copiados com `root:10001`/`0640` e o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização antes do rename atômico;
- `.env` atualizado para `PORTAL_VERSION=0.2.24`; `docker-compose.yml`, `Caddyfile` e a unidade systemd foram comparados entre a árvore do commit e a configuração operacional e permaneceram sem diferença funcional. Imagens ARM64 `anducore/portal-api:0.2.24`, `anducore/portal-web:0.2.24`, `anducore/portal-backup:0.2.24` e `anducore/portal-monitor:0.2.24` foram construídas nativamente na VPS antes da recriação; todos os containers ficaram ativos, com `portal-api`, `portal-backup`, `portal-monitor` e PostgreSQL saudáveis;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.24"}`; `http://anducore.com/` retornou o 308 esperado e terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado `/assets/index-C1exNpNR.js` respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.24` e o texto "Acesso remoto autorizado";
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.24 foram lidos com sucesso;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-24` para Windows x64, `server-linux-amd64-0-2-24` para Linux amd64 e `server-linux-arm64-0-2-24` para Linux arm64, todos versão 0.2.24 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação;
- os arquivos das gerações 0.2.22 e 0.2.23 permaneceram retidos no diretório operacional junto com 0.2.24, totalizando 18 arquivos e 303.635.436 bytes; o backup completo do catálogo anterior também preserva a geração que estava ativa antes da troca;
- o cache de build Docker criado pela compilação foi inspecionado e removido com `docker builder prune -af` por ser integralmente reconstruível; a limpeza removeu 1,882 GB, o cache ficou em 0 B e o uso observado do filesystem ficou em 48%, sem remover imagens antigas, volumes, banco, segredos ou backups;
- backup pós-recriação concluído com sucesso em `portal-20261218T015940Z.pgdump.age` (57.267 bytes); a rodada manual final do monitoramento em `2026-12-18T01:59:45Z` reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação). Arquivos temporários de transferência/validação foram removidos da VPS.

### 6.11.24 Implantação operacional do portal 0.2.25

A publicação dos seis artefatos 0.2.25 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-18 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261218T085242Z.pgdump.age` (57.301 bytes) antes de qualquer alteração;
- pacote fonte do commit `4b01e9dff8f29a4a562a76056b7f4c149d362371` transferido com SHA-256 `b05ba2732047662f3b73e4a3dd7e64337c40adf692f92e8c3e029c9a939c0c4a`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.25-20261218T085442Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.25-20261218T085442Z`;
- pacote `portal-artifacts-0.2.25.tar.gz` transferido com SHA-256 `0bc2b902d0e4bc5b493095ce26eb147a40ae477256aa3dbfb5a749e5cb6be1b1`; o catálogo anterior ficou no backup direto `/opt/anducore-portal/artifacts-backup-pre-0.2.25-20261218T085442Z`; os seis novos artefatos foram copiados com `root:10001`/`0640` e o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização dos três artefatos de servidor antes do rename atômico;
- `.env` atualizado para `PORTAL_VERSION=0.2.25`; `docker-compose.yml`, `Caddyfile` e a unidade systemd foram comparados entre a árvore do commit e a configuração operacional e permaneceram sem diferença funcional. Imagens ARM64 `anducore/portal-api:0.2.25`, `anducore/portal-web:0.2.25`, `anducore/portal-backup:0.2.25` e `anducore/portal-monitor:0.2.25` foram construídas nativamente na VPS antes da recriação; todos os containers ficaram ativos, com `portal-api`, `portal-backup`, `portal-monitor` e PostgreSQL saudáveis;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.25"}`; `http://anducore.com/` retornou o 308 esperado e terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado `/assets/index-AaokAd1g.js` respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.25` e o texto "Novidades da atualização";
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.25 foram lidos com sucesso;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-25` para Windows x64, `server-linux-amd64-0-2-25` para Linux amd64 e `server-linux-arm64-0-2-25` para Linux arm64, todos versão 0.2.25 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação;
- os arquivos das gerações 0.2.22, 0.2.23 e 0.2.24 permaneceram retidos no diretório operacional junto com 0.2.25, totalizando 24 arquivos e 405.166.314 bytes; o backup completo do catálogo anterior também preserva a geração que estava ativa antes da troca;
- o cache de build Docker criado pela compilação foi inspecionado e removido com `docker builder prune -af` por ser integralmente reconstruível; a limpeza removeu 1,882 GB, o cache ficou em 0 B e o uso observado do filesystem ficou em 49%, sem remover imagens antigas, volumes, banco, segredos ou backups;
- backup pós-recriação concluído com sucesso em `portal-20261218T090310Z.pgdump.age` (57.434 bytes); a rodada manual final do monitoramento em `2026-12-18T09:03:16Z` reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência/validação da versão foram removidos da VPS.

### 6.11.25 Implantação operacional do portal 0.2.26

A publicação dos seis artefatos 0.2.26 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-18 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261218T140730Z.pgdump.age` (57.541 bytes) antes de qualquer alteração;
- pacote fonte do commit `6f83cc22e5bf92449f3245d2bc9899ce2f4aaa4f` transferido com SHA-256 `dfd137e3daa2c967c24dd984681a074ce33642e1c69fc78b4698bb7b828c8b4c`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.26-20261218T141022Z` e a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.26-20261218T141022Z`;
- pacote `portal-artifacts-0.2.26.tar.gz` transferido com SHA-256 `5d80997423fff3d5995a8375b850543a993db778d0d96f2f90f9f89592ebb9dd`, conferido na VPS antes da extração; o catálogo anterior ficou no backup direto `/opt/anducore-portal/artifacts-backup-pre-0.2.26-20261218T141022Z`; os seis novos artefatos foram copiados com `root:10001`/`0640` e o manifesto novo foi validado contra presença, tamanho, SHA-256, versão e assinaturas de atualização dos três artefatos de servidor antes do rename atômico;
- `.env` atualizado para `PORTAL_VERSION=0.2.26`; `docker-compose.yml`, `Caddyfile` e a unidade systemd foram comparados entre a árvore do commit e a configuração operacional e permaneceram sem diferença funcional. Imagens ARM64 `anducore/portal-api:0.2.26`, `anducore/portal-web:0.2.26`, `anducore/portal-backup:0.2.26` e `anducore/portal-monitor:0.2.26` foram construídas nativamente na VPS antes da recriação; todos os containers ficaram ativos, com `portal-api`, `portal-backup`, `portal-monitor` e PostgreSQL saudáveis;
- health interno e externo passaram a responder `{"status":"ok","version":"0.2.26"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado `/assets/index-DcoKaEiZ.js` respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.26` e o texto "Captura estática autorizada";
- os endpoints `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, os seis arquivos 0.2.26 foram lidos com sucesso;
- consulta e download machine-to-machine foram exercitados com uma conta/instalação/credencial controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-26` para Windows x64, `server-linux-amd64-0-2-26` para Linux amd64 e `server-linux-arm64-0-2-26` para Linux arm64, todos versão 0.2.26 com SHA-256 e assinatura Ed25519 presentes; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação;
- os arquivos das gerações 0.2.23 e 0.2.24 permaneceram retidos no diretório operacional junto com 0.2.26, totalizando 18 arquivos e 306.816.014 bytes; o backup completo do catálogo anterior também preserva a geração que estava ativa antes da troca;
- o cache de build Docker criado pela compilação foi inspecionado e removido com `docker builder prune -af` por ser integralmente reconstruível; a limpeza removeu 1,906 GB e o uso observado do filesystem ficou em 50%, sem remover imagens antigas, volumes, banco, segredos ou backups;
- backup pós-recriação concluído com sucesso em `portal-20261218T141902Z.pgdump.age` (57.711 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência/validação da versão foram removidos da VPS.

### 6.11.27 Implantação operacional do portal 0.2.28

A publicação dos seis artefatos 0.2.28 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-19 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261219T132704Z.pgdump.age` (60.059 bytes) antes de qualquer alteração;
- pacote fonte do commit `551ff6c` transferido com SHA-256 `357b5731ce6f93ea58856191d022851adec1e0443afd3274db6255c2d4e14f63`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.28-20261219T132716Z`, a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.28-20261219T132716Z` e o catálogo anterior em `/opt/anducore-portal/artifacts-backup-pre-0.2.28-20261219T132716Z`;
- pacote `portal-artifacts-0.2.28.tar.gz` transferido com SHA-256 `72b70b24a1bf4ea33343546b08cf6ff12d97e2e1d59d76720eeeb2ed8f6123ab`, conferido na VPS antes da extração; os seis novos artefatos foram copiados com `root:10001`/`0640`, o manifesto novo foi validado em staging pelo `verify_artifacts.py` versionado — presença, tamanho e SHA-256 dos seis artefatos — antes do rename atômico, e o catálogo operacional foi revalidado com o manifesto ativo;
- `.env` atualizado para `PORTAL_VERSION=0.2.28`; `docker-compose.yml` e `Caddyfile` comparados entre a árvore do commit e a configuração operacional permaneceram sem diferença. Imagens ARM64 `anducore/portal-api:0.2.28`, `anducore/portal-web:0.2.28`, `anducore/portal-backup:0.2.28` e `anducore/portal-monitor:0.2.28` foram construídas nativamente na VPS antes da recriação; todos os containers ficaram ativos e saudáveis;
- health externo passou a responder `{"status":"ok","version":"0.2.28"}` em `/api/v1/health`; `http://anducore.com/` terminou com HTTP 200 no host canônico; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado `/assets/index-BWoxr2yA.js` respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.28` e o texto "Consentimento local funcional";
- `/api/v1/downloads` continuou exigindo autenticação com HTTP 401 para acesso anônimo;
- consulta e download machine-to-machine foram exercitados com conta/instalação controladas, temporárias e removidas ao final (criadas diretamente no PostgreSQL e removidas com `DELETE` confirmado): `/server-updates/latest` selecionou `server-windows-x64-0-2-28` para Windows x64, `server-linux-amd64-0-2-28` para Linux amd64 e `server-linux-arm64-0-2-28` para Linux arm64, todos versão 0.2.28 com SHA-256 e assinatura Ed25519 presentes — os hashes dos três artefatos conferem com os artefatos locais; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação;
- os arquivos das gerações anteriores permaneceram retidos no diretório operacional, totalizando 30 arquivos e 517.591.506 bytes; os backups completos do catálogo e das árvores anteriores preservam a geração que estava ativa antes da troca;
- o cache de build Docker criado pela compilação foi removido com `docker builder prune -af` (1,909 GB reconstruível); o uso observado do filesystem ficou em 57%, sem remover imagens antigas, volumes, banco, segredos ou backups; o catálogo multi-geração cresce cerca de 150 MB por versão e a retenção precisa ser revista em breve — candidata a política de descarte documentada;
- backup pós-recriação concluído com sucesso em `portal-20261219T133218Z.pgdump.age` (60.188 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok`, com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência/validação da versão foram removidos da VPS.

### 6.11.26 Implantação operacional do portal 0.2.27

A publicação dos seis artefatos 0.2.27 e a atualização do portal comercial na VPS Oracle foram concluídas em 2026-12-19 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261219T124903Z.pgdump.age` (59.865 bytes) antes de qualquer alteração;
- pacote fonte do commit `59114e8` transferido com SHA-256 `5c31c7efe00906f9b3d9bf2c2154e1b572d96df9e18b7fa6e1a8a383bfdd614d`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.27-20261219T124922Z`, a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.27-20261219T124922Z` e o catálogo anterior em `/opt/anducore-portal/artifacts-backup-pre-0.2.27-20261219T124922Z`;
- pacote `portal-artifacts-0.2.27.tar.gz` transferido com SHA-256 `202cb96f1fa54638e734a0fd990076c4f651e78e7aac506616d250fef9cbb31b`, conferido na VPS antes da extração; os seis novos artefatos foram copiados com `root:10001`/`0640` e o manifesto novo foi validado na VPS contra presença, tamanho, SHA-256, versão e assinaturas de atualização dos três artefatos de servidor antes do rename atômico;
- `.env` atualizado para `PORTAL_VERSION=0.2.27`; `docker-compose.yml` e `Caddyfile` comparados entre a árvore do commit e a configuração operacional permaneceram sem diferença. Imagens ARM64 `anducore/portal-api:0.2.27`, `anducore/portal-web:0.2.27`, `anducore/portal-backup:0.2.27` e `anducore/portal-monitor:0.2.27` foram construídas nativamente na VPS antes da recriação; todos os containers ficaram ativos e saudáveis;
- health externo passou a responder `{"status":"ok","version":"0.2.27"}`; `http://anducore.com/` terminou em `https://portal.anducore.com/` com HTTP 200; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado `/assets/index-DRxwaifO.js` respondeu com cache imutável; o bundle público foi verificado contendo a entrada `0.2.27` e o texto "Captura Linux sem dependências";
- `/api/v1/downloads` continuou exigindo autenticação com HTTP 401 para acesso anônimo;
- consulta e download machine-to-machine foram exercitados com conta/instalação controladas, temporárias e removidas ao final: `/server-updates/latest` selecionou `server-windows-x64-0-2-27` para Windows x64, `server-linux-amd64-0-2-27` para Linux amd64 e `server-linux-arm64-0-2-27` para Linux arm64, todos versão 0.2.27 com SHA-256 e assinatura Ed25519 presentes — o hash do artefato Windows conferiu com o artefato local; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação;
- os arquivos das gerações anteriores permaneceram retidos no diretório operacional, totalizando 24 arquivos; os backups completos do catálogo e das árvores anteriores preservam a geração que estava ativa antes da troca;
- o cache de build Docker criado pela compilação foi removido com `docker builder prune -af` (1,909 GB reconstruível); o uso observado do filesystem ficou em 55%, sem remover imagens antigas, volumes, banco, segredos ou backups; a tendência de crescimento do catálogo multi-geração deve ser observada nas próximas publicações;
- backup pós-recriação concluído com sucesso em `portal-20261219T125536Z.pgdump.age` (60.024 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok`, com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação. Arquivos temporários de transferência/validação da versão foram removidos da VPS.

### 6.11.28 Implantação operacional do portal 0.2.29

A publicação dos seis artefatos 0.2.29 e a atualização do portal comercial na VPS Contabo — primeira publicação de versão executada já no provedor definitivo após o cutover — foram concluídas em 2026-12-19 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261219T191200Z.pgdump.age` (60.293 bytes) antes de qualquer alteração;
- pacote fonte do commit `2d424fc19beb409cbd2712c2129dd94b691a4248` transferido com SHA-256 `04daefda14fb2a726b81d8606823e5772f46ab9f34ba8ccf9c1d1c54aa5718fe`; a árvore anterior ficou em `/opt/anducore-dmc-backup-pre-0.2.29-20261219T191555Z`, a configuração operacional anterior em `/opt/anducore-portal/config-backup-pre-0.2.29-20261219T191555Z` e o catálogo anterior em `/opt/anducore-portal/artifacts-backup-pre-0.2.29-20261219T191555Z`;
- pacote `portal-artifacts-0.2.29.tar.gz` transferido com SHA-256 `8b1bfea10ae993817f886d5fda9ff8393dfcc40daebc6b159138e122e5766b0e`, conferido na VPS antes da extração; o manifesto do pacote foi validado em staging contra os seis artefatos, os arquivos foram copiados com `root:10001`/`0640`, o manifesto candidato foi revalidado já contra os arquivos operacionais copiados — presença, tamanho, SHA-256, versão 0.2.29 e assinaturas de atualização dos três artefatos de servidor — e somente depois ativado por rename atômico; o catálogo ativo foi revalidado com o `verify_artifacts.py` versionado;
- `.env` atualizado de `PORTAL_VERSION=0.2.3` para `PORTAL_VERSION=0.2.29` — o valor 0.2.3 era um resíduo da recriação do `.env` durante o cutover e fazia o health reportar versão incorreta, embora os artefatos 0.2.28 já estivessem no catálogo. `docker-compose.yml` estava byte-idêntico ao arquivo versionado; `Caddyfile` estava equivalente ignorando CR de fim de linha, sem diferença funcional. Imagens x86_64 `anducore/portal-api:0.2.29`, `anducore/portal-web:0.2.29`, `anducore/portal-backup:0.2.29` e `anducore/portal-monitor:0.2.29` foram construídas nativamente na VPS antes da recriação; todos os containers ficaram ativos, com `portal-api`, `portal-backup`, `portal-monitor` e PostgreSQL saudáveis;
- health externo passou a responder `{"status":"ok","version":"0.2.29"}` em `/api/v1/health`; a raiz respondeu HTML com `Cache-Control: no-cache` e o asset versionado `/assets/index-BEl62mr2.js` respondeu com `Cache-Control: public, max-age=31536000, immutable`; o bundle público foi verificado contendo a entrada `0.2.29` e o texto "Presença online/offline confiável";
- `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; dentro do container `portal-api` recriado, o manifesto e os seis arquivos 0.2.29 foram confirmados como legíveis pelo UID/GID operacional;
- consulta e download machine-to-machine foram exercitados com conta/instalação controladas, temporárias e removidas ao final (criadas diretamente no PostgreSQL e removidas com `DELETE` confirmado; contagens posteriores zero): `/server-updates/latest` selecionou `server-windows-x64-0-2-29` para Windows x64, `server-linux-amd64-0-2-29` para Linux amd64 e `server-linux-arm64-0-2-29` para Linux arm64, todos versão 0.2.29 com SHA-256 e assinatura Ed25519 presentes — os hashes conferem com os artefatos locais; uma faixa inicial de cada um dos três downloads retornou HTTP 206 com 1.024 bytes, `Content-Disposition` e `X-Checksum-Sha256` corretos; a credencial removida passou a responder HTTP 401 e nenhuma credencial temporária foi registrada em logs ou documentação;
- os arquivos das gerações anteriores permaneceram retidos no diretório operacional, totalizando 36 arquivos e 623.120.768 bytes; os backups completos do catálogo e das árvores anteriores preservam a geração que estava ativa antes da troca;
- durante a validação, as verificações externas do monitor falharam porque o `systemd-resolved` da própria VPS ainda respondia o IP antigo da Oracle (`<IP-da-VPS-antiga>`) para `portal.anducore.com`, enquanto o DNS público já apontava `<IP-da-VPS>`; `resolvectl flush-caches` corrigiu imediatamente a resolução local, sem alteração de DNS ou do serviço;
- o cache de build Docker criado pela compilação foi removido com `docker builder prune -af` (2,949 GB reconstruível); o uso observado do filesystem ficou em 6%, sem remover imagens antigas, volumes, banco, segredos ou backups;
- backup pós-recriação concluído com sucesso em `portal-20261219T192310Z.pgdump.age` (60.428 bytes); a rodada manual final do monitoramento reportou 15/15 verificações `ok` (containers, API interna/externa, PostgreSQL, disco, CPU, memória, tendências, TLS, backup, segredos e erros de aplicação), com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação e do cache DNS. Arquivos temporários de transferência/validação da versão foram removidos da VPS.

### 6.11.29 Implantação operacional do portal 0.2.30

A publicação dos seis artefatos 0.2.30 e a atualização do portal comercial na VPS Contabo foram concluídas em 2026-12-19 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261219T215603Z.pgdump.age` (60.540 bytes) antes de qualquer alteração;
- pacote fonte do commit `a9b453f` transferido com SHA-256 `db531468c810f4280f313c3b8667048c13dd9fccb273091ea8026e12dd108925`; backups das árvores em `/opt/anducore-dmc-backup-pre-0.2.30-20261219T215831Z`, `/opt/anducore-portal/config-backup-pre-0.2.30-20261219T215831Z` e `/opt/anducore-portal/artifacts-backup-pre-0.2.30-20261219T215831Z` — um primeiro backup parcial com sufixo vazio (`/opt/anducore-dmc-backup-pre-0.2.30-`) é resíduo de uma tentativa com variável de timestamp perdida no escape de shells aninhados e pode ser removido em manutenção futura;
- pacote `portal-artifacts-0.2.30.tar.gz` transferido com SHA-256 `ba810cf2a10465dd1a5a759a133a35f1533c5d13c1a098997b951612444a3bd2`, conferido na VPS antes da extração; os seis artefatos foram copiados com `root:10001`/`0640`, o manifesto candidato foi validado em staging com o `verify_artifacts.py` versionado (presença/tamanho/SHA-256 íntegros nos seis) e formato Ed25519 das três assinaturas de servidor conferido antes da ativação por rename atômico; o catálogo ativo foi revalidado íntegro após o rename;
- `.env` atualizado de `PORTAL_VERSION=0.2.29` para `PORTAL_VERSION=0.2.30`; `docker-compose.yml` e `Caddyfile` operacionais equivalentes aos versionados ignorando CR de fim de linha. As quatro imagens x86_64 0.2.30 foram construídas nativamente na VPS com `docker compose build` — a tentativa inicial com `docker build` manual falhou inofensivamente porque os Dockerfile ficam em `apps/portal-api/` e `infra/portal/` referenciados pelo compose, não em paths soltos — e todos os containers ficaram ativos e saudáveis após a recriação;
- health externo passou a responder `{"status":"ok","version":"0.2.30"}`; a raiz respondeu 200 e o bundle público `/assets/index-ZdE1dHAh.js` foi verificado contendo a entrada `0.2.30` ("Captura de tela em Linux/Wayland pelo portal do sistema"); `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo; o manifesto ativo foi confirmado legível de dentro do container `portal-api`;
- a validação machine-to-machine foi exercida por caminho real em vez de credencial sintética: o servidor DMC de laboratório ativado (Windows x64, 0.2.29) consultou `/server-updates/latest` do portal de produção com sua credencial de instalação real e recebeu a seleção correta `server-windows-x64-0-2-30` versão 0.2.30 com SHA-256 `67e44eb1ca6b8df159b3b3d8f83a18d1415982f65ac87dd3c11f395ceea3253d` — idêntico ao artefato local — e a atualização assistida foi aplicada pelo próprio mecanismo do produto, exercitando download autenticado, verificação de assinatura e instalação de ponta a ponta;
- backup pós-recriação concluído com sucesso em `portal-20261219T220450Z.pgdump.age` (60.540 bytes); cache de build Docker removido com `docker builder prune -af` (1,952 GB reconstruível), filesystem em 9%; a rodada manual final do monitoramento reportou 15/15 verificações `ok` com e-mails de recuperação enviados pelo canal operacional após as falhas transitórias esperadas da recriação.

### 6.11.30 Implantação operacional do portal 0.2.31

A publicação dos seis artefatos 0.2.31 e a atualização do portal comercial na VPS Contabo foram concluídas em 2026-12-19 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261219T230133Z.pgdump.age` (62.212 bytes) antes da recriação dos containers;
- pacote fonte transferido com SHA-256 `60e2f203c95712b101fba94f08bbff4d2c806f64aab0c22785b8e83d27c0020a`, conferido na VPS antes da extração; sincronização por `rsync -a --delete` sobre `/opt/anducore-dmc`; backups das árvores em `/opt/anducore-dmc-backup-pre-0.2.31-20261219T225944Z`, `/opt/anducore-portal/config-backup-pre-0.2.31-20261219T225944Z.tar.gz` e `/opt/anducore-portal/artifacts-backup-pre-0.2.31-20261219T230014Z`;
- pacote `portal-artifacts-0.2.31.tar.gz` transferido com SHA-256 `fb8216256ab24ecd23035d85bd532dd1ca04aef94f1df3b3c673ccaa375f9ad3`, conferido na VPS antes da extração; os seis artefatos foram copiados com `root:10001`/`0640`, o manifesto candidato foi validado em staging (presença/tamanho/SHA-256 íntegros nos seis) antes da ativação por rename atômico e o catálogo ativo foi revalidado íntegro após o rename com o `verify_artifacts.py` versionado; a leitura do manifesto foi confirmada de dentro do container `portal-api`;
- as seis assinaturas Ed25519 `dmc.server.update/v1` e `dmc.agent.update/v1` dos manifestos de atualização foram verificadas **criptograficamente** na estação com a chave pública de release custodiada (verificação real de `ed25519.Verify` sobre o payload canônico, não apenas conferência de presença/formato) — servidor Windows x64, servidores Linux amd64/arm64 e agentes Windows/Linux embutidos, todos válidos;
- `.env` atualizado de `PORTAL_VERSION=0.2.30` para `PORTAL_VERSION=0.2.31`; as imagens x86_64 0.2.31 de `portal-api` e `portal-web` (servida pelo container `caddy`) foram construídas nativamente na VPS com `docker compose build portal-api caddy` — na composição operacional não existe serviço `portal-web` separado, a imagem web é construída pelo serviço `caddy` via `infra/portal/docker/Caddy.Dockerfile` — e todos os containers ficaram ativos e saudáveis após a recriação;
- health externo passou a responder `{"status":"ok","version":"0.2.31"}`; a raiz respondeu 200 e o bundle público `/assets/index-DikjOkmY.js` foi verificado contendo a entrada `0.2.31` ("Console mais ágil no dia a dia e último usuário confiável em Linux"); a chave pública de licenciamento respondeu inalterada e idêntica a `tools/signing/license-portal-production-public-key.txt`; `/api/v1/downloads` e `/api/v1/server-updates/latest` continuaram exigindo autenticação com HTTP 401 para acesso anônimo;
- backup pós-recriação concluído com sucesso em `portal-20261219T230507Z.pgdump.age` (62.211 bytes); cache de build Docker removido com `docker builder prune -af` (1,951 GB reconstruível), filesystem em 11%; monitor `anducore-portal-monitor` saudável após a recriação;
- nesta publicação não houve alteração de schema de banco nem de segredos; os arquivos de artefatos de versões anteriores permanecem no diretório ativo à espera da política de retenção pendente já registrada neste runbook. A atualização assistida do laboratório para 0.2.31 ficou como exercício operacional posterior pelo console, no mesmo fluxo machine-to-machine validado na 0.2.30.

### 6.11.31 Implantação operacional do portal 0.4.0

A publicação dos seis artefatos 0.4.0 e a atualização do portal comercial na VPS Contabo foram concluídas em 2026-12-20. Este registro foi escrito retroativamente na preparação da 0.4.1 e resume os fatos essenciais — os mesmos controles das publicações 0.2.30/0.2.31 foram exercidos: backup manual pré-deploy concluído antes de qualquer alteração; pacote fonte e `portal-artifacts-0.4.0.tar.gz` transferidos e conferidos por SHA-256 na VPS (SHA-256 do pacote: `24b9fb594570ad0cdf188712bce380f6bbed1420be6b5ed91049a7bd46b67e2b`); os seis artefatos copiados com `root:10001`/`0640` com validação do manifesto candidato em staging pelo `verify_artifacts.py` antes da ativação por rename atômico e revalidação do catálogo ativo após o rename; as seis assinaturas Ed25519 dos manifestos de atualização verificadas criptograficamente na estação com a chave pública de release; `.env` atualizado para `PORTAL_VERSION=0.4.0`; imagens x86_64 construídas nativamente na VPS com `docker compose build portal-api caddy` e containers recriados ativos e saudáveis; health externo respondendo `{"status":"ok","version":"0.4.0"}` e bundle público verificado contendo a entrada 0.4.0; backup pós-recriação concluído; cache de build Docker removido.

Observação operacional relevante: a rodada do monitoramento executada segundos após a recriação dos containers reportou três falhas (`containers`, `api-externa` e `tls`) por capturar o instante em que o caddy ainda estava subindo — a rodada limpa seguinte reportou 15/15 verificações `ok`. O episódio reforça a orientação já praticada de sempre confirmar o monitoramento em uma rodada posterior à estabilização, nunca na imediatamente subsequente à recriação.

O servidor DMC de laboratório detectou a 0.4.0 pela verificação machine-to-machine real contra o portal de produção e se autoatualizou pelo mecanismo assistido do produto; o agente da VM Ubuntu de campo foi atualizado pela atualização remota assinada. A validação de campo do streaming na VM expôs os dois defeitos corrigidos na 0.4.1 (vigia de stdin dos helpers e instabilidade do portal GNOME sob captura contínua), documentados em `docs/decisions/problemas-e-solucoes.md`.

### 6.11.32 Implantação operacional do portal 0.4.1

A publicação dos seis artefatos 0.4.1 e a atualização do portal comercial na VPS Contabo foram concluídas em 2026-12-20 com este registro operacional:

- backup manual pré-deploy concluído com sucesso em `portal-20261220T014646Z.pgdump.age` (62.296 bytes) antes de qualquer alteração;
- pacote fonte do commit `18ee717` transferido com SHA-256 `b40ec87d746539f333f18ca34e3e0a4d18c4019ac314bef6afbe076ba6458d61`, conferido na VPS; sincronização por extração + `rsync -a --delete` sobre `/opt/anducore-dmc`; backups das árvores em `/opt/anducore-dmc-backup-pre-0.4.1-20261220T014801Z`, `/opt/anducore-portal/config-backup-pre-0.4.1-20261220T014801Z.tar.gz` e `/opt/anducore-portal/artifacts-backup-pre-0.4.1-20261220T014801Z`;
- pacote `portal-artifacts-0.4.1.tar.gz` transferido com SHA-256 `a67ba95c72f6a9c1be91ffffc629c87e5fa12c4ea1eb2ad3b87a68cbc5064470`, conferido na VPS; os seis artefatos copiados com `root:10001`/`0640`, manifesto candidato validado em staging pelo `verify_artifacts.py` versionado (6/6 íntegros) antes da ativação por rename atômico e catálogo ativo revalidado íntegro após o rename; leitura do manifesto confirmada de dentro do container `portal-api`;
- as seis assinaturas Ed25519 dos manifestos de atualização foram verificadas criptograficamente na estação com a chave pública de release custodiada, todas válidas;
- `.env` atualizado de `PORTAL_VERSION=0.4.0` para `PORTAL_VERSION=0.4.1`; nenhuma mudança de `infra/` ou `packaging/` entre os commits 0.4.0→0.4.1 (verificado por `git diff --stat`), portanto o compose/Caddyfile operacionais validados na publicação anterior permanecem corretos por construção — a comparação textual do compose foi substituída por essa verificação de diff porque o compose operacional é gerado por template Ansible e a comparação direta com o repositório não é trivial de automatizar por shell;
- imagens x86_64 0.4.1 de `portal-api` e `portal-web` construídas nativamente na VPS com `docker compose build portal-api caddy` e containers recriados ativos e saudáveis;
- health externo passou a responder `{"status":"ok","version":"0.4.1"}`; raiz 200; bundle público `/assets/index-BJ57NYSp.js` verificado contendo a entrada `0.4.1` ("Correções do streaming e descontinuação do modo Wayland por portal"); `/api/v1/downloads` e `/api/v1/server-updates/latest` seguiram exigindo autenticação com HTTP 401 para acesso anônimo;
- backup pós-recriação concluído em `portal-20261220T015220Z.pgdump.age` (62.296 bytes); cache de build Docker removido com `docker builder prune -af` (1,951 GB reconstruível), filesystem em 14%;
- a rodada do monitoramento executada segundos após a recriação reportou as mesmas três falhas transitórias da publicação anterior (`containers`/`api-externa`/`tls` — caddy ainda subindo); o monitor foi reiniciado após a estabilização para forçar uma rodada limpa, que reportou **15/15 verificações ok** às 01:59:02 UTC. O intervalo entre rodadas é longo o suficiente para que aguardar a rodada natural atrase a validação — reiniciar o monitor após a estabilização é o caminho prático;
- validação machine-to-machine real: o servidor DMC de laboratório (Windows x64, 0.4.0) detectou a 0.4.1 no portal de produção com sua credencial real e se autoatualizou pelo mecanismo assistido, confirmado em `current 0.4.1`;
- o agente da VM Ubuntu de campo **não** pôde ser atualizado pela atualização remota porque rodava um binário de desenvolvimento hot-swapped da sessão de depuração, compilado sem a chave pública de updates embutida — a recusa silenciosa é o comportamento correto do produto (não se instala atualização que não se pode verificar). O agente foi atualizado pela instalação manual do DEB 0.4.1, caminho suportado que preserva identidade e configuração, confirmado em `0.4.1 online`. Lição operacional: ao final de qualquer sessão de depuração com binário hot-swapped em máquina de campo, o binário oficial deve ser restaurado ou o pacote oficial reinstalado, para que a máquina volte ao ciclo normal de atualização remota;
- validação de campo da 0.4.1 na VM Ubuntu 26.04 GNOME/Wayland: o pedido de streaming contínuo foi recusado ponta a ponta com a mensagem clara de indisponibilidade em Wayland (consultado pela nova rota de listagem de sessões, também validada em produção neste exercício), e a captura estática por `portal-xdg` completou normalmente — confirmando que a remoção do streaming degradado não afetou a captura ocasional.

### 6.11.33 Implantação operacional do portal 0.5.0

A publicação dos seis artefatos 0.5.0 e a atualização do portal comercial na VPS Contabo foram concluídas em 2026-12-20 com este registro operacional — a primeira implantação executada pelo acesso SSH restabelecido (usuário `ubuntu` + chave `chave-deploy-portal` custodiada na estação; incidente de acesso e resgate documentados em `docs/decisions/problemas-e-solucoes.md`):

- backup manual pré-deploy concluído com sucesso em `portal-20261220T152717Z.pgdump.age` (62.339 bytes) antes de qualquer alteração;
- pacote fonte do commit `8bddaa8` transferido com SHA-256 `9127a960e2f68e2b4c30a48ba31fdd6ce7efcaecf4950bb4a5cab015bce2cd19`, conferido na VPS; sincronização por extração + `rsync -a --delete` sobre `/opt/anducore-dmc`; backups das árvores em `/opt/anducore-dmc-backup-pre-0.5.0-20261220T152805Z`, `/opt/anducore-portal/config-backup-pre-0.5.0-20261220T152805Z.tar.gz` e `/opt/anducore-portal/artifacts-backup-pre-0.5.0-20261220T152805Z`. Nota de processo: um primeiro pacote fonte do commit `a3873d8` foi transferido e substituído antes de qualquer uso porque a revisão pré-build identificou que faltava a entrada pública da 0.5.0 na página de evolução do produto do portal-web — a verificação da entrada no changelog público passa a integrar o checklist de release (a árvore final publicada é a do commit `8bddaa8`);
- pacote `portal-artifacts-0.5.0.tar.gz` transferido com SHA-256 `287726dd3e97fa018cfe2facd7010d40ec1024ddf16357cac996c3747645a385`, conferido na VPS; os seis artefatos copiados com `root:10001`/`0640`, manifesto candidato validado em staging pelo `verify_artifacts.py` versionado (6/6 íntegros) antes da ativação por rename atômico e catálogo ativo revalidado íntegro após o rename; leitura do manifesto confirmada de dentro do container `portal-api`;
- as seis assinaturas Ed25519 dos manifestos de atualização foram verificadas criptograficamente na estação com a chave pública de release custodiada, todas válidas;
- `.env` atualizado de `PORTAL_VERSION=0.4.1` para `PORTAL_VERSION=0.5.0`; entre os commits 0.4.1→0.5.0 a única mudança em `infra/`+`packaging/` foi `packaging/windows/agent.wxs` (componente do helper H.264 no MSI do agente — verificado por `git diff --stat`), irrelevante para o compose/Caddyfile operacionais, que permanecem corretos por construção;
- imagens x86_64 0.5.0 de `portal-api` e `portal-web` construídas nativamente na VPS com `docker compose build portal-api caddy` e containers recriados ativos e saudáveis;
- health externo passou a responder `{"status":"ok","version":"0.5.0"}`; raiz 200 com `Cache-Control: no-cache`; bundle público `/assets/index-DqU6ExBh.js` verificado contendo a entrada `0.5.0` ("Streaming em vídeo H.264: banda cerca de 30 vezes menor e visualização mais fluida") e asset versionado com cache imutável; `/api/v1/downloads` e `/api/v1/server-updates/latest` seguiram exigindo autenticação com HTTP 401 para acesso anônimo;
- backup pós-recriação concluído em `portal-20261220T153520Z.pgdump.age` (62.339 bytes); cache de build Docker removido com `docker builder prune -af` (1,62 GB reconstruível), filesystem em 14%;
- o monitor foi reiniciado após a estabilização para forçar uma rodada limpa, que reportou **15/15 verificações ok** às 15:35:37 UTC;
- validação machine-to-machine real: o servidor DMC de laboratório (Windows x64, 0.4.1) detectou a 0.5.0 no portal de produção com sua credencial real (`POST /server-update/check` manual pelo console), baixou o pacote assinado de 37,6 MiB, criou o backup criptografado de contingência, executou o instalador e reiniciou o serviço pelo mecanismo assistido — confirmado em `Servidor atualizado para 0.5.0` com a interface de volta online em cerca de um minuto. Esta atualização exerceu em uso real o caminho de upgrade MSI de servidor endurecido nesta release;
- validação do canal de atualização de agentes em uso real: os dispositivos CUBE e LAPTOP-077 (Windows x64, agentes 0.4.x) autoatualizaram para **0.5.0 online** pelo canal remoto assim que o servidor atualizado os atendeu (atualização automática de agentes ativada no laboratório) — o mesmo caminho de upgrade MSI de agente cujas falhas motivaram a blindagem de empacotamento da 0.5.0, agora validado de ponta a ponta em produção de laboratório. INSPIRON (0.4.1) e INSIDER (0.2.27) permanecem offline e atualizarão na próxima conexão.

### 6.11.68 — Publicação da versão 0.8.11 (revogação de identidade na remoção + desinstalação sem resíduos + pastas na lista do explorador)

Vigésima quarta release do ciclo publicada em 2026-12-29. Commit da release `bee3dfb`:

- pacotes conferidos na VPS: `portal-artifacts-0.8.11.tar.gz` SHA-256 `1161fb61e1cc15b1721398c861fc75348ac891d57ffe84353a92e54899e9b667` e fonte `anducore-src-0.8.11-bee3dfb.tar.gz` SHA-256 `f16b126116bbd2cee353e2fbc2d4418729ebb442a44e8292ece7c3a3866a4a42` — ambos idênticos aos gerados na estação;
- backup manual pré-deploy `portal-20261229T174012Z.pgdump.age` (93.244 bytes) concluído antes de qualquer alteração, com cópia externa por e-mail;
- publicação do catálogo: extração em `/tmp/pa-0811`, verificação SHA-256 dos 7 arquivos pelo manifesto (7/7 `OK`), backup `artifacts-backup-pre-0.8.11-20261229T174040Z`, instalação `root:10001`/`0640` via `install`, manifesto candidato validado contra os arquivos operacionais (7/7), `mv -T` atômico e revalidação do catálogo ativo (7/7); leitura do manifesto confirmada de dentro do container `portal-api` (`/artifacts/manifest.json`);
- os sete artefatos 0.8.10 foram removidos somente após confirmação individual arquivo×backup por `cmp` (7/7 `confirmado`) — `files/` passa a conter exatamente os sete artefatos 0.8.11;
- árvore anterior do repositório preservada em `/opt/anducore-dmc-backup-pre-0.8.11-20261229T174100Z` e fonte sincronizado por extração + `rsync -a --delete`; `.env` preservado em `/tmp/env-backup-pre-0.8.11` antes do bump de `PORTAL_VERSION=0.8.10` para `0.8.11`; `docker-compose.yml` e `Caddyfile` operacionais comparados com `infra/portal/docker/` do commit permaneceram idênticos;
- sem migrações novas nesta publicação (`git diff --name-only 96603f2..bee3dfb -- apps/portal-api/migrations/` vazio) e nenhuma alteração em `infra/`;
- as quatro imagens x86_64 `anducore/portal-api:0.8.11`, `anducore/portal-web:0.8.11`, `anducore/portal-backup:0.8.11` e `anducore/portal-monitor:0.8.11` construídas nativamente na VPS e containers recriados ativos e saudáveis;
- validação externa: health `{"status":"ok","version":"0.8.11"}`, `/api/v1/contracts/eula` com `current_version=beta-1`, `/evolucao` HTTP 200 com a entrada `0.8.11` confirmada no conteúdo servido (primeira entrada produzida pelo novo modelo bilíngue `changelog-data.ts`, pt+en), `/api/v1/downloads` `401` anônimo e rodada do monitor **15/15 ok** na primeira passada pós-recriação;
- as sete assinaturas Ed25519 dos manifestos de atualização (4× `dmc.agent.update/v1` + 3× `dmc.server.update/v1`) verificadas criptograficamente na estação com a chave pública de release (`HSj207PVjdhe-Ddpl58-MAaP4mUJhFOzWGSECIF0ge4`), todas válidas;
- backup pós-recriação `portal-20261229T175039Z.pgdump.age` (93.244 bytes) concluído; cache de build removido com `docker builder prune -af` (1,999 GB reconstruível, filesystem em 22%) e temporários 0.8.11 removidos da VPS (inclusive `.env` backup — `root`-owned, removido com `sudo`);
- **efeito esperado em campo**: instalações novas baixam 0.8.11. Servidores self-hosted que atualizarem passam a: (1) revogar a identidade local do agente ao remover um dispositivo — a instalação fica inerte e retorno exige código de ativação novo; (2) executar desinstalação remota sem deixar `%ProgramData%\Anducore\DMC\Agent`, chave de registro, `/etc/dmc/dmc-agent.json` ou proteção de desinstalação para trás; (3) ocultar a área de trabalho remota em hosts sem sessão gráfica (probe `session_type: "none"`, Windows agora verifica de fato sessão capturável) e exibi-la de volta se uma sessão surgir; (4) listar subpastas na lista de arquivos do explorador, com navegação e arrastar-e-soltar sobre elas. Agentes anteriores que receberem remoção apenas perdem acesso — a revogação no servidor vale para qualquer versão.

### 6.11.67 — Publicação da versão 0.8.10 (troca de monitor em sessão viva + topologia viva de monitores + compositor DXGI sob hot-plug)

Vigésima terceira release do ciclo publicada em 2026-12-29. Commit da release `96603f2` (entrada de `/evolucao` adicionada no commit seguinte `fa94cce`, sincronizado à árvore da VPS por cópia direta do arquivo antes do rebuild do `caddy`):

- pacotes conferidos na VPS: `portal-artifacts-0.8.10.tar.gz` SHA-256 `7fff0891b54605c4bb8016b43c8b062472e01037827b238f53c0318d2044117d` e fonte `anducore-src-0.8.10-96603f2.tar.gz` SHA-256 `08154213d20d3228274f447afc8a89a6451121ae220d490fabae914daa7d6590` — ambos idênticos aos gerados na estação;
- backup manual pré-deploy `portal-20261229T013825Z.pgdump.age` (93.094 bytes) concluído antes de qualquer alteração;
- publicação do catálogo: extração em `/tmp/pa-0810`, verificação SHA-256 dos 7 arquivos pelo manifesto (7/7 `OK` — atenção: o campo `file` do manifesto já carrega o prefixo `files/`, compor o caminho a partir da raiz da extração), backup `artifacts-backup-pre-0.8.10-20261229T013911Z` em `/opt`, instalação `root:10001`/`0640` via `install`, manifesto candidato validado contra cópia dos arquivos operacionais em `/tmp/verify-0810`, `install` + `mv -T` atômico e revalidação do catálogo ativo (7/7); leitura do manifesto confirmada de dentro do container `portal-api` (`/artifacts/manifest.json`);
- os sete artefatos 0.8.9 foram removidos somente após confirmação individual SHA-256 arquivo×backup (7/7 `OK`); **nota**: glob `*-0-8-9.*` não expande no shell do usuário `ubuntu` porque `/opt/anducore-portal` é `root`-only — remover com `sudo sh -c 'rm ...'`;
- árvore anterior do repositório preservada em `/opt/anducore-dmc-backup-pre-0.8.10-20261229T014041Z` e fonte sincronizado por extração + `rsync -a --delete`; `.env` preservado em `/tmp/env-backup-*` antes do bump de `PORTAL_VERSION=0.8.9` para `0.8.10`; `docker-compose.yml` e `Caddyfile` operacionais comparados com `infra/portal/docker/` do commit permaneceram idênticos;
- sem migrações novas nesta publicação (`git diff --name-only 2d9cced..96603f2 -- apps/portal-api/migrations/` vazio) e nenhuma alteração em `infra/`;
- as quatro imagens x86_64 `anducore/portal-api:0.8.10`, `anducore/portal-web:0.8.10`, `anducore/portal-backup:0.8.10` e `anducore/portal-monitor:0.8.10` construídas nativamente na VPS (build pelo serviço `caddy`) e containers recriados ativos e saudáveis;
- validação externa: health `{"status":"ok","version":"0.8.10"}` em `portal.anducore.com` (`www` redireciona 301), `/api/v1/contracts/eula` com `current_version=beta-1`, `/evolucao` HTTP 200 com a entrada `0.8.10` confirmada no bundle servido, `/api/v1/downloads` `401` anônimo e rodada do monitor **15/15 ok** após a recriação da stack;
- backup pós-recriação `portal-20261229T014947Z.pgdump.age` (93.094 bytes) concluído; cache de build removido com `docker builder prune -af` (2,007 GB reconstruível, filesystem em 21%) e temporários 0.8.10 removidos da VPS (inclusive `.env` backup — é `root`-owned, remover com `sudo`);
- **efeito esperado em campo**: instalações novas baixam 0.8.10. Servidores self-hosted que atualizarem passam a: (1) distribuir agentes que publicam a topologia viva de monitores no estado `started` da sessão — o dropdown de monitores individuais do console deixa de depender de inventário potencialmente desatualizado; (2) permitir a troca de monitor em sessão viva para agentes ≥0.8.10 no codec h264, sem reconectar; (3) entregar a visão de todos os monitores com resolução proporcional à topologia real e bitrate escalado por área; (4) sobreviver a hot-plug de monitores e trocas de modo de exibição do Windows durante a sessão sem cair na captura GDI.

### 6.11.66 — Publicação da versão 0.8.9 (seleção de sessão remota + gating de capacidade no terminal + tolerância a compat-shim no MSI)

Vigésima segunda release do ciclo publicada em 2026-12-28. Commit da release `2d9cced`:

- pacotes conferidos na VPS: `portal-artifacts-0.8.9.tar.gz` SHA-256 `1dd8ec4d7b3f53997a74c7d30086586cc506cee2cd6aad53855d6c4c95d8f041` e fonte `anducore-src-0.8.9-2d9cced.tar.gz` SHA-256 `caa563b01e7fabc172f19db004439d7e574c2172b1bec965ced66b1db0e54536` — ambos idênticos aos gerados na estação;
- publicação do catálogo: extração em `/tmp/pa-089`, verificação SHA-256 dos 7 arquivos pelo manifesto (7/7 `OK`), backup `artifacts-backup-pre-0.8.9-20261228T184104Z`, instalação `root:10001`/`0640`, manifesto candidato validado contra cópia dos arquivos operacionais em `/tmp/verify-089` antes do `mv -T` atômico e revalidação do catálogo ativo — `files/` passa a conter exatamente os sete artefatos 0.8.9; leitura do manifesto confirmada de dentro do container `portal-api`;
- os sete artefatos 0.8.8 foram removidos somente após confirmação individual SHA-256 arquivo×backup (7/7 `confirmado`);
- **nota operacional**: `cp` direto de `artifacts/manifest.json.new` falha com `Permission denied` para o usuário `ubuntu` (arquivo `root:10001`/`0640`) — ler com `sudo cat` ou montar a árvore de verificação com `sudo cp -a` + `chown`, em vez de tentar symlink sobre `files/` (que também resolve sob permissão do alvo);
- backup manual pré-deploy `portal-20261228T184039Z.pgdump.age` (92.658 bytes) concluído antes de qualquer alteração; árvore anterior do repositório preservada em `/opt/anducore-dmc-backup-pre-0.8.9-20261228T184141Z` e fonte sincronizado por extração + `rsync -a --delete`; `.env` preservado em `.env-backup-pre-0.8.9-*` antes do bump;
- `.env` atualizado de `PORTAL_VERSION=0.8.8` para `0.8.9`; `docker-compose.yml` e `Caddyfile` operacionais comparados com a árvore do commit permaneceram idênticos. As quatro imagens x86_64 `anducore/portal-api:0.8.9`, `anducore/portal-web:0.8.9`, `anducore/portal-backup:0.8.9` e `anducore/portal-monitor:0.8.9` foram construídas nativamente na VPS e os containers recriados ativos e saudáveis (build pelo serviço `caddy`, não `portal-web`);
- sem migrações novas nesta publicação (`git diff --name-only 404ed92..2d9cced -- apps/portal-api/migrations/` vazio);
- validação externa: health `{"status":"ok","version":"0.8.9"}` (o domínio `www.anducore.com` responde 301 para `portal.anducore.com` — seguir com `curl -L`), `/api/v1/contracts/eula` com `current_version=beta-1`, `/evolucao` contendo a entrada 0.8.9, `/api/v1/downloads` `401` anônimo, raiz 200 com `Cache-Control: no-cache` e rodada do monitor **15/15 ok** às 18:46:04 UTC, posterior à recriação da stack;
- as sete assinaturas Ed25519 dos manifestos de atualização (4× `dmc.agent.update/v1` + 3× `dmc.server.update/v1`) verificadas criptograficamente na estação com a chave pública de release (`HSj207PVjdhe-Ddpl58-MAaP4mUJhFOzWGSECIF0ge4`), todas válidas;
- backup pós-recriação `portal-20261228T184503Z.pgdump.age` (92.658 bytes) concluído; cache de build removido com `docker builder prune -af` (≈2 GB, filesystem em 21%) e temporários removidos da VPS;
- **efeito esperado em campo**: instalações novas baixam 0.8.9. Servidores self-hosted que atualizarem passam a: (1) distribuir MSIs de agente cuja `LaunchCondition` verifica o build real do SO no registro — agentes 0.8.5 em máquinas sob version-lie shim (o defeito que produzia 1603 em Windows 10/11 na atualização para 0.8.8) atualizam normalmente; (2) oferecer o seletor de sessão na visualização remota para agentes ≥0.8.9 — em hosts multi-sessão (RDS) o modo automático prefere o console físico em vez de uma sessão RDP arbitrária; (3) ocultar a aba de terminal remoto em agentes `x64-legacy` (sem ConPTY), com recusa terminal `409 terminal_unsupported` no servidor; (4) permitir a autoatualização do próprio sabor legado (`expectedUpdateArch`).

### 6.11.65 — Publicação da versão 0.8.8 (pacote do agente legado NT 6.x distribuído)

Vigésima primeira release do ciclo publicada em 2026-12-28 — a primeira a publicar **sete** artefatos no catálogo, com a entrada do MSI do sabor legado (`agent-windows-x64-legacy`). Commit da release `404ed92`:

- pacotes conferidos na VPS: `portal-artifacts-0.8.8.tar.gz` SHA-256 `dbd79fe720ee237a281dc7dca94232c33f65e28ec4ad3e7e0a211ac8bc128e8b` e fonte `anducore-src-0.8.8-404ed92.tar.gz` SHA-256 `0249dd02432d6fc668ab3bf88bb5705af4dd1523d6dce153666dd27ed87046b2` — ambos idênticos aos gerados na estação;
- a build da release rodou o **fork-build legado dentro do pipeline principal** pela primeira vez: `build-windows-installers.ps1 -Version 0.8.8` detectou o SDK Go 1.20.14, executou `tools/legacy/build-legacy-agent.ps1`, gerou `Anducore-DMC-Agent-0.8.8-x64-legacy.msi` e assinou `windows/x64-legacy/agent-update.json` — o `export-portal-artifacts.ps1` exportou o sétimo artefato automaticamente;
- publicação do catálogo: extração em `/tmp/pa-088`, verificação SHA-256 dos 7 arquivos pelo manifesto (7/7 `OK`), backups `artifacts-backup-pre-0.8.8-20261228T150500Z`/`150600Z` (duplicado por reexecução, inócuo), swap atômico por `artifacts.new`/`artifacts.old` e revalidação — `files/` passa a conter exatamente os sete artefatos 0.8.8, incluindo `agent-windows-x64-legacy-0-8-8.msi`;
- os seis artefatos 0.8.7 foram removidos somente após confirmação individual SHA-256 arquivo×backup (6/6 `confirmado`); `artifacts.old` removido após a verificação;
- backup manual pré-deploy `portal-20261228T150427Z.pgdump.age` (92.544 bytes) concluído antes de qualquer alteração; árvore anterior preservada em `/opt/anducore-dmc-backup-pre-0.8.8-20261228T151000Z` e fonte sincronizado por extração + `rsync -a --delete`; `.env` de `PORTAL_VERSION=0.8.7` para `0.8.8`;
- as quatro imagens x86_64 `anducore/portal-api:0.8.8`, `anducore/portal-web:0.8.8`, `anducore/portal-backup:0.8.8` e `anducore/portal-monitor:0.8.8` construídas nativamente na VPS e containers recriados ativos e saudáveis (o serviço do frontend chama-se `caddy` no compose — `docker compose build portal-web` falha com "no such service");
- sem migrações novas nesta publicação;
- validação externa: health `{"status":"ok","version":"0.8.8"}`, `/api/v1/contracts/eula` com `current_version=beta-1`, `/evolucao` contendo a entrada 0.8.8, `/api/v1/downloads` `401` anônimo e rodada do monitor **15/15 ok** na primeira passada pós-recriação;
- as sete assinaturas Ed25519 dos manifestos de atualização (4× `dmc.agent.update/v1` — incluindo `windows/x64-legacy` — + 3× `dmc.server.update/v1`) verificadas criptograficamente na estação com a chave pública de release (`HSj207PVjdhe-Ddpl58-MAaP4mUJhFOzWGSECIF0ge4`), todas válidas;
- backup pós-recriação `portal-20261228T151101Z.pgdump.age` (92.544 bytes) concluído; cache de build removido com `docker builder prune -af` (≈2 GB, filesystem em 21%) e temporários removidos da VPS;
- **nota operacional**: `ls`/glob sobre `/opt/anducore-portal/` fora de `sudo bash -c` falha silenciosamente porque o glob expande no shell do `ubuntu` antes do sudo — manter o padrão `sudo bash -c 'ls ...'` para qualquer caminho com curinga;
- **efeito esperado em campo**: instalações novas baixam 0.8.8; servidores self-hosted detectam a versão na próxima verificação machine-to-machine e, ao atualizar, passam a embutir o pacote `x64-legacy` no `update_root` — alvos Windows anteriores a 10/Server 2016 deixam de receber a falha explicativa e passam a ser instalados com o agente legado. O catálogo oferece o MSI legado para download manual, com descrição de uso restrito e conjunto reduzido de recursos (sem terminal remoto — ConPTY exige Windows 10 1809+).

### 6.11.64 — Publicação da versão 0.8.7 (seleção de pacote por SO do alvo + término comercial da assinatura + console compacto)

Vigésima release do ciclo publicada em 2026-12-28, pulando a 0.8.6 no catálogo operacional — a 0.8.6 foi versionada e commitada, mas sua publicação permaneceu etapa separada e a produção transitou diretamente de 0.8.5 para 0.8.7. Commit da release `ae0ecbe`:

- pacotes conferidos na VPS: `portal-artifacts-0.8.7.tar.gz` SHA-256 `60de12381fb6e4ca54bfa46174a96aa7d94e2320db4962a26eb6f7a49da8c83d` e fonte `anducore-src-0.8.7-ae0ecbe.tar.gz` SHA-256 `6b053d3dd14324c97096c7dc0ba468db99275f9f42436c924f972147a0584d8a` — ambos idênticos aos gerados na estação;
- publicação do catálogo em sequência única (`/tmp/publish-087.sh`): extração em `/tmp/stage-087`, verificação SHA-256 dos 6 arquivos pelo `verify_artifacts.py` versionado, backup `artifacts-backup-pre-0.8.7-20261228T141617Z`, instalação `root:10001`/`0640`, manifesto candidato validado contra os arquivos operacionais copiados (via symlink `files/` em `/tmp/verify-087`) antes do `mv -T` atômico e revalidação do catálogo ativo ("manifesto íntegro: 6 artefatos conferidos"); leitura do manifesto e dos 6 arquivos confirmada de dentro do container `portal-api`;
- os seis artefatos 0.8.5 foram removidos do catálogo somente após confirmação individual SHA-256 arquivo×backup (6/6 `OK`) — `files/` passa a conter exatamente os seis artefatos 0.8.7. O glob sobre `artifacts/files/` precisou ser expandido dentro de `sudo bash -c`, como já documentado;
- **nota operacional**: o manifesto exportado pelo PowerShell usa dois espaços após os dois-pontos (`"version":  "0.8.7"`); um `grep -c '"version": "0.8.7"'` com espaço único retornou 0 e abortou o script sob `set -e` — a verificação correta é `grep -o '"version":  *"0.8.7"'`. Sem efeito colateral: a ativação seguiu por script complementar;
- backup manual pré-deploy `portal-20261228T141531Z.pgdump.age` (92.500 bytes) concluído antes de qualquer alteração; árvore anterior do repositório preservada em `/opt/anducore-dmc-backup-pre-0.8.7-20261228T141707Z` e fonte sincronizado por extração + `rsync -a --delete`; `.env` preservado em `.env-backup-pre-0.8.7-*` antes do bump;
- `.env` atualizado de `PORTAL_VERSION=0.8.5` para `0.8.7`; `docker-compose.yml` e `Caddyfile` operacionais comparados com a árvore do commit permaneceram idênticos/equivalentes. As quatro imagens x86_64 `anducore/portal-api:0.8.7`, `anducore/portal-web:0.8.7`, `anducore/portal-backup:0.8.7` e `anducore/portal-monitor:0.8.7` foram construídas nativamente na VPS e os containers recriados ativos e saudáveis;
- sem migrações novas nesta publicação (`000011_portal_trusted_browsers.sql` já estava aplicada desde a 0.8.5; nenhum arquivo em `apps/portal-api/migrations/` entre os commits 0.8.5→0.8.7);
- validação externa: health `{"status":"ok","version":"0.8.7"}`, raiz 200 com `Cache-Control: no-cache`, `/api/v1/contracts/eula` respondendo `current_version=beta-1`, página `/evolucao` contendo a entrada 0.8.7 e `/api/v1/downloads` seguindo `401` para acesso anônimo; rodada do monitor **15/15 ok** às 14:22:40 UTC, após a recriação da stack;
- as seis assinaturas Ed25519 dos manifestos de atualização (3× `dmc.agent.update/v1` + 3× `dmc.server.update/v1`) foram verificadas criptograficamente na estação com a chave pública de release (`HSj207PVjdhe-Ddpl58-MAaP4mUJhFOzWGSECIF0ge4`), todas válidas e com SHA-256 dos manifestos conferindo com os artefatos locais;
- backup pós-recriação `portal-20261228T142324Z.pgdump.age` (92.501 bytes) concluído com sucesso; cache de build Docker removido com `docker builder prune -af` (1,998 GB reconstruível, filesystem em 20%) e arquivos temporários de transferência removidos da VPS;
- **efeito esperado em campo**: instalações novas baixam 0.8.7; servidores self-hosted detectam a versão na próxima verificação machine-to-machine e passam a escolher o sabor do pacote de agente pela versão de NT do alvo na implantação remota — alvos Windows anteriores a 10/Server 2016 recebem mensagem explicativa (pacote legado ainda não publicado). No portal, o claim `subscription_ends_at` passa a integrar os tokens emitidos na próxima renovação/ativação de cada instalação — instalações existentes só passam a exibir o "Fim da licença" quando o token for renovado.

### 6.11.63 — Publicação da versão 0.8.5 (controle Linux X11 + multi-monitor + sistema de chamados e navegador confiável)

Décima nona release do ciclo publicada em 2026-12-28 — a primeira que recriou a stack inteira desde a 0.8.4. Commit da release `4aeab17`:

- pacotes conferidos na VPS: `portal-artifacts-0.8.5.tar.gz` SHA-256 `6a8de8677807143abfbe5f9035e15423faa9e7612d49c763f029d19e37677e4b` e fonte `anducore-src-0.8.5-4aeab17.tar.gz` SHA-256 `3f8605795c305c1ea7d0ada05c4cf474c7dc8a227c633fe050c6b6f06f611cb7` — ambos idênticos aos gerados na estação;
- publicação do catálogo em sequência única (`/tmp/publish-085.sh`): extração em `/tmp/stage-085`, verificação SHA-256 dos 6 arquivos pelo `verify_artifacts.py`, backup `artifacts-backup-pre-0.8.5-20261228T090553Z`, instalação `root:10001`/`0640`, manifesto candidato validado antes do `mv -T` atômico e revalidação do catálogo ativo (3× "manifesto íntegro: 6 artefatos conferidos"); leitura confirmada dentro do container `portal-api`;
- os seis artefatos 0.8.4 foram removidos do catálogo somente após confirmação individual SHA-256 arquivo×backup (6/6 `OK`) — `files/` passa a conter exatamente os seis artefatos 0.8.5;
- backup manual pré-deploy `portal-20261228T090656Z.pgdump.age` concluído antes de qualquer alteração; árvore anterior do repositório preservada em `/opt/anducore-dmc-backup-pre-0.8.5-20261228T090705Z` e fonte sincronizado por `rsync -a --delete`;
- `.env` atualizado de `PORTAL_VERSION=0.8.4` para `0.8.5`; `docker-compose.yml` e `Caddyfile` comparados entre a árvore do commit e a configuração operacional permaneceram sem diferença. As quatro imagens x86_64 `anducore/portal-api:0.8.5`, `anducore/portal-web:0.8.5`, `anducore/portal-backup:0.8.5` e `anducore/portal-monitor:0.8.5` foram construídas nativamente na VPS e os containers recriados ativos e saudáveis;
- **migrações aplicadas automaticamente no start da API**: `000010_support_tickets.sql` e `000011_portal_trusted_browsers.sql` constam em `schema_migrations` e as tabelas `support_tickets`/`trusted_browsers` estão operacionais em produção — o sistema de chamados e o dispositivo confiável passam a valer nesta publicação;
- validação externa: health `{"status":"ok","version":"0.8.5"}`, `/api/v1/contracts/eula` respondendo `current_version=beta-1`, página `/evolucao` contendo a entrada 0.8.5 e `/api/v1/downloads` seguindo `401` para acesso anônimo; rodada manual do monitor **15/15 ok** sem transitório — as proteções da 0.8.3 absorveram a própria janela de recriação;
- as seis assinaturas Ed25519 dos manifestos de atualização (3× `dmc.agent.update/v1` + 3× `dmc.server.update/v1`) foram verificadas criptograficamente na estação com a chave pública de release (`HSj207PVjdhe-Ddpl58-MAaP4mUJhFOzWGSECIF0ge4`);
- backup pós-recriação `portal-20261228T090950Z.pgdump.age` concluído com sucesso; cache de build Docker removido com `docker builder prune -af` (3,786 GB reconstruível, filesystem em 19%) e arquivos temporários de transferência removidos da VPS;
- **efeito esperado em campo**: instalações novas baixam 0.8.5; servidores self-hosted detectam a versão na próxima verificação machine-to-machine e distribuem aos agentes — o controle remoto Linux X11 e a seleção de monitores Linux só se habilitam para agentes 0.8.5+, garantido pelo gate de versão do servidor. No portal, o formulário `#/suporte` passa a gerar tickets persistidos na fila interna `#/admin` → Suporte, a área do cliente ganha `#/conta/suporte` e o login oferece "não pedir código MFA neste dispositivo por 30 dias" para contas com TOTP ativo.
- **nota operacional**: a validação de manifesto candidato/arquivos operacionais exige `sudo python3 verify_artifacts.py` — o diretório `/opt/anducore-portal` não é atravessável pelo usuário `ubuntu`, e globs sobre `artifacts/files/` precisam ser expandidos dentro de `sudo bash -c` (duas tentativas nesta publicação falharam silenciosamente por glob não expandido, sem efeito colateral).

### 6.11.62 — Publicação da versão 0.8.4 (consentimento em três níveis + deploy completo da stack)

Décima oitava release do ciclo publicada em 2026-12-25 — e a primeira que recriou a stack inteira desde a 0.8.0. Commit da release `ba48bb7` (o commit anterior `ad12b34` versionou as correções do monitor da 0.8.3, que ainda não haviam sido implantadas e entraram em produção nesta mesma cerimônia):

- pacotes conferidos na VPS: `portal-artifacts-0.8.4.tar.gz` SHA-256 `4b35a38c03864d90bcd46bc9551df7767df8601314315276515a03534010fc78` e fonte `anducore-src-0.8.4-ba48bb7.tar.gz` SHA-256 `fdaf09ebe118d68469265acb16afcb7594c456546f3035cb94ce1c5456742cf5` — ambos idênticos aos gerados na estação;
- publicação do catálogo em sequência única (`/tmp/publish-084.sh`): extração em `/tmp/stage-084`, verificação SHA-256 dos 6 arquivos pelo `verify_artifacts.py`, backup `artifacts-backup-pre-0.8.4-20261225T155437Z`, instalação `root:10001`/`0640`, manifesto candidato validado antes do `mv -T` atômico e revalidação do catálogo ativo (3× "manifesto íntegro: 6 artefatos conferidos"); leitura confirmada dentro do container `portal-api`;
- os seis artefatos 0.8.2 foram removidos do catálogo somente após confirmação individual SHA-256 arquivo×backup (6/6 `OK`) — `files/` passa a conter exatamente os seis artefatos 0.8.4;
- backup manual pré-deploy `portal-20261225T155606Z.pgdump.age` concluído antes de qualquer alteração; árvore anterior do repositório preservada em `/opt/anducore-dmc-backup-pre-0.8.4-20261225T155538Z` e fonte sincronizado por `rsync -a --delete`;
- `.env` atualizado de `PORTAL_VERSION=0.8.1` para `0.8.4` (o valor 0.8.1 era resíduo — as publicações 0.8.2/0.8.3 não haviam bumpado); as quatro imagens x86_64 `anducore/portal-api:0.8.4`, `anducore/portal-web:0.8.4`, `anducore/portal-backup:0.8.4` e `anducore/portal-monitor:0.8.4` foram construídas nativamente na VPS e os containers recriados ativos e saudáveis — o `portal-monitor` passa a rodar as proteções de janela de deploy da 0.8.3 em produção;
- validação externa: health `{"status":"ok","version":"0.8.4"}`, `/api/v1/contracts/eula` respondendo `current_version=beta-1` e página `/evolucao` prerenderizada contendo a entrada 0.8.4; rodada manual do monitor **15/15 ok** sem nenhum transitório reportado — as proteções da 0.8.3 absorveram a própria janela de recriação;
- as seis assinaturas Ed25519 dos manifestos de atualização (3× `dmc.agent.update/v1` + 3× `dmc.server.update/v1`) foram verificadas criptograficamente na estação com a chave pública de release (`HSj207PVjdhe-Ddpl58-MAaP4mUJhFOzWGSECIF0ge4`);
- backup pós-recriação `portal-20261225T155905Z.pgdump.age` concluído com sucesso;
- **efeito esperado em campo**: instalações novas baixam 0.8.4 já com o padrão `notify` e a política por grupos; servidores self-hosted detectam a versão na próxima verificação machine-to-machine e distribuem aos agentes — a supressão da faixa de sessão só se aplica a agentes 0.8.4+, garantido pelo gate `silent_desktop_unsupported` do servidor.

### 6.11.57 — Sinais de confiança do site: responsável, contato direto e security.txt

Deploy só do `caddy` (commit `84deaa2`) — melhorias de credibilidade do site comercial, sem mudança de API:

- **Sobre**: novo painel "Quem está por trás" com o responsável identificado (André Ricardo Duarte, Monte Mor/SP — Brasil), declaração honesta de operação como pessoa física durante o beta (CNPJ previsto para a abertura comercial) e links de contato (`mailto:support@anducore.com` + LinkedIn).
- **Suporte + rodapé**: e-mail `support@anducore.com` visível como contato direto.
- **`/.well-known/security.txt`**: servido pelo Caddy a partir de `apps/portal-web/public/.well-known/` (Vite copia `public/` para a raiz do dist; `try_files` resolve sem extensão de rota). Conteúdo: contatos mailto/URL, `Expires` (revisitar antes do fim de 2027), `Preferred-Languages`.
- **Segurança/LGPD**: card "Telemetria de licenciamento" reescrito para explicitar o escopo da nova coleta da 0.8.2 — apenas quantidade agregada de dispositivos, sem identificadores ou dados individuais.
- **Nota de acesso à VPS Contabo** (nova produção, `<IP-da-VPS>`): SSH usa a chave `~/.ssh/chave-deploy-portal` (`ssh -i`), usuário `ubuntu`; monitor roda em `/usr/local/bin/monitor.sh` dentro do container (o caminho `/monitor.sh` do layout Oracle não existe aqui).

### 6.11.56 — Publicação da versão 0.8.2 dos artefatos servidor/agente

Catálogo de produção ativado com os seis artefatos 0.8.2 (MSIs servidor/agente Windows + DEBs amd64/arm64 de ambos), todos com manifestos Ed25519 assinados — commit da release `582f20d`, pacote `portal-artifacts-0.8.2.tar.gz` SHA-256 `b5d1c72f18d8d80f9047393bd67fc829f073a09c11df5d69b10c1393558117e5`.

- procedimento idêntico à 0.8.1 (seção 6.11.50): extração em staging `/tmp/stage-082`, verificação SHA-256 dos 6 arquivos, backup `artifacts-backup-pre-0.8.2-20261224T145644Z`, cópia dos arquivos, troca atômica do `manifest.json` (rename) e validação dos 6 hashes lidos dentro do container `portal-api` — 6/6 íntegros;
- removidos os seis artefatos 0.8.1 não referenciados após conferência dos hashes no backup — `files/` passa a conter só 0.8.2;
- o changelog público do site ganhou a entrada 0.8.2 com a explicação de escopo da coleta agregada (rebuild só do `caddy`);
- **efeito esperado**: servidores que atualizarem para 0.8.2 passam a reportar `device_count` na renovação — as colunas de uso no `#/admin` se populam sozinhas; consoles mostram o link "Ajuda → Suporte".

### 6.11.58 — Rotas por pathname + prerender estático das páginas públicas (SEO/deep links)

Deploy só do `caddy` (commit `81b3762`): segunda rodada de feedback de revisores externos — o site era SPA puro por hash (`#/planos`), então `/planos` etc. caíam no fallback e compartilhar links sempre abria a home; o changelog não era indexável.

- **Router**: `parsePathnameRoute` converte o pathname real no hash equivalente (`/planos` ≡ `#/planos`) e delega ao parser único — mesmos slugs nos dois modos. Pathname só vale quando o hash está vazio/`#/`; qualquer navegação por hash normaliza o pathname de volta para `/`. Links antigos `#/x` (inclusive tokens de e-mail `#/recuperar-senha?token=`) seguem válidos; `?token=` em path real também funciona (`/recuperar-senha?token=`).
- **Prerender no build**: `vite build --ssr src/ssr-entry.tsx` gera bundle Node e `apps/portal-web/scripts/prerender.mjs` renderiza cada página pública via `renderToString` em `dist/<path>/index.html` — 19 URLs (home, sobre, planos, segurança, evolução, suporte + solicitação, guias + 9 guias, contrato). Título/meta description/canonical injetados por página; `sitemap.xml` gerado e `public/robots.txt` (disallow /conta, /admin, /checkout). `/contrato` é pré-renderizado com o EULA vigente buscado da API pública em build time (`ssrContract` → `ContractPage initial`); se a API falhar, a página fica dinâmica sem quebrar o build.
- **SSR-safe**: guards `typeof window` em `detectPortalLanguage` (i18n), `App` (hash/pathname inicial) e `theme.ts`. `@paddle/paddle-js` já é guardado internamente.
- **Fallback preservado**: `dist/app.html` guarda o shell SPA vazio; Caddy `try_files {path} {path}/index.html /app.html` — rotas não pré-renderizadas (auth/conta/admin) recebem o shell, não o HTML da home.
- **Links internos** do site migrados de `#/x` para `/x` (codemod em marketing/PublicPages/guides/ContractPage) — navegação pública funciona até sem JS; área do cliente/admin continuam em hash.
- **Lição — Caddyfile é bind-mounted**: `/opt/anducore-portal/Caddyfile` (montado em `/etc/caddy/Caddyfile`) é cópia operacional, NÃO sai da imagem — mudanças no `infra/portal/docker/Caddyfile` do repo exigem `sudo cp` manual para `/opt/anducore-portal/Caddyfile` + recreate do caddy. Um deploy que só rebuilda a imagem NÃO atualiza a config.
- **Lição — dois diretórios**: fonte do repo vai em `/opt/anducore-dmc` (contexto de build via `PORTAL_REPO_ROOT`); `/opt/anducore-portal` contém SÓ o compose operacional + `.env` + artifacts/backups/secrets. Extrair o tar no diretório errado exige limpeza manual.
- **Quick wins do mesmo feedback**: KPIs do hero coerentes (Online 5 / Licença 5/5 / Alertas 1), passo 02 do "Como funciona" detalha instalação self-hosted (MSI/DEB nativos, sem Docker, 2 vCPU/4 GB/80 GB para até 50 dispositivos), copy de capacidades reescrita em tom de evolução contínua.
- **Pendente**: submeter `sitemap.xml` ao Google Search Console (ação manual do mantenedor).

### 6.11.59 — Capturas reais do console no site + og tags

Deploy só do `caddy` (commit `1697636`): a seção "Capacidades atuais" da home ganhou grid 2×2 com **4 screenshots reais** do console do lab (`public/showcase/`, JPEG q82, ~60–205 KB): inventário de dispositivos, monitor de recursos, desktop remoto ao vivo (com a faixa de consentimento visível — prova do modelo) e terminal PowerShell remoto. `prerender.mjs` passou a injetar Open Graph completo (`og:title/description/url/image`).

- **Técnica de captura sem acesso a CDP**: o browser interno do Devin não expõe debugging port e a sessão é HttpOnly — as capturas foram feitas por screenshot do SO (PowerShell `CopyFromScreen`) com crop exato do viewport guiado por borda magenta de referência injetada via `eval` (`#cap-border`, removida depois). `foreignObject`/canvas não funciona (canvas tainted) e downloads via `<a download>` são bloqueados pelo shell.
- **Op sec**: nenhuma imagem contém o IP público do lab; nomes visíveis são os devices reais do mantenedor (NEON, CUBE etc.) — validado antes de publicar.

### 6.11.61 — Página `/convite` (convite do beta por link)

Versão web do convite do beta fechado para compartilhamento por WhatsApp/outros mensageiros (commit `917fcbd`). Decisões:

- **Fora da navegação** — não há link em nenhum menu; acesso só por URL direta `portal.anducore.com/convite`.
- **Fora do índice de buscadores** — prerender injeta `<meta name="robots" content="noindex, nofollow">` (flag `noindex` no `pages[]` do `prerender.mjs`) e páginas `noindex` ficam de fora do `sitemap.xml`. Não consta no `robots.txt` para não anunciar a rota.
- **Pré-renderizada** — funciona sem JS e carrega og tags próprias → o link abre com card de preview no WhatsApp/Telegram.
- Conteúdo: mesmo do e-mail v3 (pitch, o que inclui, jornada em 7 passos, canais de ajuda), adaptado para a web — CTAs clicáveis (`/criar-conta`, guia início rápido) em vez dos caminhos por navegação do e-mail. PT+EN.
- Para atualizar o texto: `InvitePage` em `apps/portal-web/src/pages/PublicPages.tsx`.

### 6.11.60 — Google Search Console

Propriedade `https://portal.anducore.com/` (prefixo de URL) verificada por arquivo HTML `google0aefa5b9441be507.html` — servido por `docker cp` para `/srv/` no container caddy **e** commitado em `apps/portal-web/public/` (o Google exige que o arquivo permaneça; rebuilds futuros o incluem automaticamente). Sitemap `sitemap.xml` submetido — o status "Não foi possível buscar" na primeira hora é comportamento normal do GSC (re-tenta sozinho). Indexação manual solicitada para `/` (já indexada — Google havia rastreado por conta própria) e `/planos`. DNS permanece na Hostgator; se um dia quiser a propriedade de **domínio** (cobre todos os subdomínios), basta criar o TXT record no painel Hostgator.
- Validação: todas as rotas retornam HTML pré-renderizado com título próprio (`/evolucao` contém "0.8.2", `/contrato` traz EULA beta-1 completo), `/entrar` recebe o shell, API health ok, monitor 15/15.

### 6.11.55 — Contagem agregada de dispositivos na renovação de licença

Deploy de `portal-api` + `caddy` (commit `db3bc05`, migração **000009**): o portal passa a aceitar `device_count` opcional no corpo de `POST /api/v1/licenses/renew` — validado `0..10.000.000`, ausente em servidores antigos sem impacto. Persistido em `installations.reported_device_count`/`devices_reported_at` via `SetInstallationReportedDevices` e exposto em `adminInstallationResponse`.

- **Escopo de coleta (decisão do mantenedor)**: apenas a **quantidade** de dispositivos gerenciados — o servidor reporta `CountManagedDevices` (status online/offline/disabled), sem nenhum identificador ou dado de dispositivo. Objetivo: controle das licenças distribuídas e métricas internas de uso. A nota pública no changelog do site deve acompanhar a versão do servidor que começar a reportar (texto já redigido na seção `[Não publicado]` do `CHANGELOG.md`).
- **Painel `#/admin` → Instalações**: coluna Capacidade mostra `N em uso de M disp.` (ou "uso não reportado" até o primeiro reporte); primeira coluna exibe URL pública + ID — o `name` é constante `"Servidor DMC"` (hardcoded no payload de ativação do dmc-server). `public_url` é o endereço configurado no servidor da instalação e só aparece para operadores internos — nunca na área do cliente de outras contas.
- **Servidor (dmc-server)**: o envio de `device_count` está no código e sai na próxima versão dos artefatos (junto ao link de suporte de `7e50b7f`). Até lá, instalações exibem "uso não reportado".

### 6.11.54 — Filtro de contas ativas no painel interno + limpeza de contas de teste

Deploy de `portal-api` + `caddy` (commit `fbfa9cd`) com duas mudanças operacionais:

- **Filtro "Somente ativas"** na página Contas do `#/admin`: `GET /api/v1/admin/accounts?active=1` restringe a busca a contas com pelo menos uma instalação `status='active'` (não revogada) cujo `last_seen_at` esteja dentro dos últimos 12 meses — o mesmo critério de "instalação viva" usado para validação de licença. Implementado no `SearchAccounts` (assinatura ganhou `activeSince int64`; `0` desativa) e no checkbox da página Contas, que reexecuta a busca ao ser alternado. **Correção em produção** (`1bacd81`): o pgx inferia `int4` para o parâmetro epoch-ms e falhava com `greater than maximum value for int4` — resolvido com cast `$3::bigint` na query.
- **Colunas de capacidade e licença** (`1b2c556`, só portal-web) na tabela de Instalações do `#/admin`: capacidade licenciada total (com decomposição `grátis + comercial` quando há concessão) e plano vigente com validade da licença mais recente — dados já servidos por `adminInstallationResponse`, sem coleta nova dos servidores. O portal **não conhece** a contagem real de dispositivos ativados (servidores não reportam) — a coluna mostra a capacidade licenciada.
- **Limpeza de contas de teste** em produção: `DELETE FROM accounts WHERE email ILIKE '%@example.com'` removeu 3 contas criadas em validações internas (portalweb…, lifecycle…, portal-ui…) com 4 instalações associadas. Todas as FKs para `accounts` são `ON DELETE CASCADE`/`SET NULL`, então sessões, códigos de ativação, instalações, concessões e notas foram removidos juntos numa transação. Restaram 4 contas reais e 2 instalações.

### 6.11.53 — Área dedicada de guias (`#/guias/{slug}`) com os três primeiros guias completos

A biblioteca de guias deixou de ser seção da página de ajuda e virou área dedicada em formato de documentação (commit `60039f1`, só `apps/portal-web`): painel esquerdo lista os nove guias planejados — com selo "Em elaboração" nos incompletos — e a direita renderiza o selecionado. `#/guias` abre direto o primeiro item (início rápido, promovido a "guia 0"). Guias completos: **início rápido, conta comercial, servidor local e ativação/licenciamento** — o caminho mínimo do convidado do beta até o servidor ativado.

- conteúdo bilíngue como dados estruturados em `apps/portal-web/src/pages/guides-data.ts` (blocos `h2`/`p`/`list`/`commands`/`note`/`cta`, pt+en por bloco) — texto editorial longo fora do dicionário `translations-en.ts`, que continua cobrindo só o chrome da interface; o mesmo modelo vale para as notas de versão em `apps/portal-web/src/pages/changelog-data.ts` (pt+en por entrada, `en` obrigatório);
- roteamento: `parsePortalRoute` aceita `#/guias/{slug}` (slug desconhecido cai no início rápido via `guideBySlug`); `canonicalHashForRoute` devolve o permalink do guia;
- deploy enxuto: `docker compose build caddy` + `up -d caddy` — nenhuma mudança de backend; validado visualmente em PT e EN (sidebar, badges, conteúdo e placeholders);
- próximos guias (4–8) já têm slug e escopo definidos nos dados — completá-los é editar `blocks` e virar `available: true`, sem mexer em layout.

### 6.11.52 — Melhorias pré-beta: chave de avaliação no suporte, banner beta no topo e EULA em inglês

Deploy de frontend + backend (commits `efe4277` portal + `7e50b7f` admin-web — este último só afeta o servidor local, sem deploy no portal) empacotando quatro melhorias pedidas pelo mantenedor antes da abertura do beta:

- **terceiro tipo no formulário de suporte** (`beta-license`, temporário da fase beta): pedido de chave de ativação adicional gratuita para avaliação acima dos 5 dispositivos, com modelo de triagem (justificativa, quantidade, cenário) e `contact_email` obrigatório para a entrega da chave — backend valida e rotula `[Beta Key Request]`. Chaves aprovadas são emitidas como chaves promocionais com `grant_days=365` pelo painel interno (o formulário aceita até 1825);
- **banner beta movido para o topo da home** e expandido (compra indisponível, 5 gratuitos, chave extra gratuita via suporte válida por 1 ano); nota equivalente reforçada na página de planos;
- **revisão de conteúdo desatualizado**: capacidades da home agora incluem desktop remoto (card próprio com novo ícone `monitor`); "Estágio atual" da página Sobre reflete desktop remoto implementado (Windows visão+controle, Linux X11 visão) e remove a menção de "planejado"; exemplos de artefatos dos guias sobem para 0.8.1; evolução pública ganha notas de 0.8.0 e 0.8.1;
- **EULA `beta-1` traduzido ao inglês** (`contracts/legal/eula-beta-1.en.json`) como tradução de cortesia — `prevailing_language: pt-BR`, aviso explícito no `notice` e exibição automática de "Texto juridicamente prevalente" na página `#/contrato?lang=en`; `index.json` registra `en` no idioma da versão. O teste `TestDocumentForReturnsDraft` (obsoleto desde a promoção de `beta-1` a `current`) foi corrigido para `TestDocumentForReturnsCurrent` e ganhou cobertura da tradução.

- fonte publicado por `git archive HEAD` (`efe4277`) sobre `/opt/anducore-dmc` (backup `anducore-dmc.bak-20261224143858`); rebuild nativo `docker compose build portal-api caddy` (o bundle web é estágio do Caddy — não existe serviço `portal-web` no compose operacional) e `up -d portal-api caddy`;
- atenção ao contexto do build: o compose operacional é `/opt/anducore-portal/docker-compose.yml` com `.env` ao lado (que carrega `PORTAL_REPO_ROOT=/opt/anducore-dmc`) — rodar `docker compose` sempre a partir de `/opt/anducore-portal`;
- validação: health `{"status":"ok","version":"0.8.1"}`, cinco containers saudáveis, monitor **15/15 ok**; `GET /api/v1/contracts/eula/versions/beta-1?lang=en` retorna o documento em inglês com `prevailing_language: pt-BR`; `POST /support/requests` com `type=beta-license` rejeita sem `contact_email` (400) e aceita com (202 — e-mail `[Beta Key Request]` entregue à caixa support@).

### 6.11.51 — Reorganização do painel interno `#/admin` (seções e listas dedicadas)

Deploy de frontend no mesmo dia da publicação 0.8.1, motivado por feedback de usabilidade do operador: contas e instalações apareciam todas inline na coluna lateral de pesquisa, o que não escala com o crescimento da base. A mudança (commit `c8e84e6`, só `apps/portal-web`) substitui a coluna única por navegação lateral por seções — Visão geral, Contas, Instalações, Chaves promocionais e Backup. Contas e Instalações ganham páginas dedicadas em formato tabela (busca própria, filtro de status para instalações, clique na linha abre o dossiê completo na área principal, botão "Voltar" preserva a lista). Sinais de abuso e notas continuam navegando entre conta e instalação cruzadas.

- fonte publicado por `git archive HEAD` (commit `c8e84e6`) extraído sobre `/opt/anducore-dmc`; cópia anterior preservada em `/opt/anducore-dmc-backup-pre-adminnav-20261224`;
- diferente do deploy enxuto de 6.11.49 (só caddy, sem bump), aqui `PORTAL_VERSION` subiu para `0.8.1` e `docker compose up -d --build --remove-orphans` reconstruiu as quatro imagens x86_64 nativamente — o backend era byte-idêntico (mesmo commit da publicação), então api/backup/monitor saíram do cache e só o bundle web foi recompilado;
- validação: health `{"status":"ok","version":"0.8.1"}`, raiz 200 com `no-cache`, cinco containers saudáveis, rodada manual do monitor **15/15 ok** (RECUPERADO transitórios de api-externa/tls durante a recriação, com alertas por e-mail — que também exercitaram o relay Brevo em produção);
- sessões administrativas preservadas (cookie de sessão server-side); o painel reorganizado ficou disponível no refresh imediato;
- **gap encontrado e corrigido na mesma sessão**: a seção Backup do painel exibia "não configurada" — o `docker-compose.yml` instalado estava defasado em relação ao repositório (faltavam `PORTAL_BACKUP_STATUS_DIR` e o mount `backup-status` no portal-api). Reinstalado o compose a partir do repo (único diff era exatamente esse), `up -d` recriou só o portal-api; e o volume `backup-status` nascia `root:root 0755`, impossível para o portal-api (uid 10001) gravar `manual-trigger.json` — corrigido com `root:10001` + `2770` setgid no volume e tornado durável no `entrypoint.sh` do portal-backup (commit `8505290`, imagem reconstruída e backup imediato bem-sucedido na recriação). **A funcionalidade nunca havia sido exercida ponta a ponta em produção** — o compose operacional perdeu a reinstalação numa publicação anterior; ao alterar o compose do repo, reinstalá-lo em `/opt/anducore-portal` é parte obrigatória do deploy.

### 6.11.50 — Publicação 0.8.1 (correção do input remoto H.264 em rajadas)

Patch release de conteúdo único: correção do parser de stdin do helper `dmc-stream-h264` que destruía mensagens de controle concatenadas no pipe (ver entrada dedicada em `docs/decisions/problemas-e-solucoes.md`). A cerimônia foi executada em 2026-12-24 (UTC) — a segunda construída na estação OMEN, com a mesma chave de assinatura de release já migrada na publicação 0.8.0.

- pacote `portal-artifacts-0.8.1.tar.gz` (116.469.772 bytes) transferido por scp para `/tmp/` e conferido SHA-256 `3fd915c59418ac38701fe8a137a4a161046d39a581a2486111164fbbd20998bb` — idêntico ao gerado na estação; o export usou `tools/release/export-portal-artifacts.ps1 -Version 0.8.1` sobre build completo de `tools/build-windows-installers.ps1 0.8.1` (MSIs, DEBs amd64/arm64, seis manifestos Ed25519 de atualização, EULA `beta-1` renderizado no MSI do servidor);
- publicação em sequência única (`/tmp/publish-081.sh`): extração em `/tmp/portal-artifacts`, backup `artifacts-backup-pre-0.8.1-20261224T014445Z`, instalação `root:10001`/`0640` dos seis arquivos, manifesto candidato `manifest.json.new` validado antes do `mv -T` atômico por `verify_artifacts.py` apontando para diretório temporário com symlink para `files/` (`manifesto íntegro: 6 artefatos conferidos`), revalidação do catálogo ativo idêntica e leitura confirmada dentro do container `portal-api`;
- limpeza na mesma cerimônia: os seis artefatos 0.8.0 foram removidos do catálogo somente após confirmação individual SHA-256 arquivo×backup (6/6 `OK`), deixando o diretório ativo com exatamente os seis arquivos referenciados pelo manifesto;
- **lição operacional**: padrões glob sobre `/opt/anducore-portal` não expandem quando o shell não-root não pode listar o diretório — `sudo ls -dt caminho/padrão` falha com "No such file" mesmo com o alvo existente, porque o glob precisa expandir com privilégio (`sudo bash -c 'ls -dt padrão'`), mesma causa da armadilha já registrada para testes de existência;
- validação externa: `/api/v1/downloads` segue 401 anônimo e o site canônico responde normalmente; consulta/download machine-to-machine com credencial temporária não exercitada — comportamento do catálogo inalterado desde a publicação anterior;
- **efeito esperado em campo**: instalações novas baixam agente 0.8.1 já com o injetor corrigido; agentes 0.8.0 existentes atualizam por pacote assinado `dmc.agent.update/v1` servido pelo próprio servidor — a distribuição aos dispositivos é responsabilidade do servidor DMC local, não do portal.

### 6.11.49 — Publicação 0.8.0 (aceite contratual beta-1, desktop remoto R0 e operação comercial completa)

Décima sexta release do ciclo — e a primeira que habilita o aceite contratual: os artefatos 0.7.8 haviam sido exportados antes de `beta-1` virar `current` e não carregavam `contract_version` no manifesto nem `contractVersion` embutido nos binários. Como a sobrescrita de versão já publicada é proibida, o empacotamento correto exigiu a 0.8.0 — que aproveitou para distribuir também os fixes R0.2–R0.4 do desktop remoto (paridade H.264 segura, indicação local, política unattended) e a Etapa 2 completa do portal, nunca antes empacotados. A cerimônia foi executada em 2026-12-23 em quatro estágios (`/tmp/publish-stage{1..4}*.sh` preparados localmente e enviados por scp), e foi a **primeira publicação construída na estação OMEN** — a chave de assinatura Ed25519 foi copiada da estação de build anterior e verificada re-assinando o MSI 0.7.8 até assinatura byte-idêntica à publicada (Ed25519 é determinística).

- pacotes conferidos na VPS: `portal-artifacts-0.8.0.tar.gz` SHA-256 `75c0d04f…` e fonte do commit `6638d72` SHA-256 `73d84f0bc2b3717e…` — o tarball de fonte foi regenerado três vezes conforme os fixes de build abaixo entravam, sempre sincronizado por `rsync -a --delete` sobre `/opt/anducore-dmc` antes do rebuild;
- estágio 1 (TS `20261223T163417Z`): manifesto íntegro (6 artefatos, `contract_version=beta-1` em todos, `update_signature` nos três de servidor); backups pré-deploy — banco `portal-pre-080-20261223T163417Z.dump` (61.865 bytes), catálogo em `artifacts-backup-pre-080-20261223T163417Z` e tarballs de fonte+configuração;
- estágio 2: artefatos instalados `root:10001`/`0640`, manifesto candidato validado antes do `mv -T` atômico, catálogo lido de dentro do container, `.env` em `PORTAL_VERSION=0.8.0`;
- estágio 3: quatro imagens x86_64 0.8.0 (`portal-api`, `portal-web`/caddy, `portal-backup`, `portal-monitor`) construídas nativamente na VPS e containers recriados — `portal-api` healthy após correção da migração (lições abaixo);
- validação externa: health `{"status":"ok","version":"0.8.0"}`; **`/api/v1/contracts/eula` público respondendo `current_version=beta-1`** — a cadeia contratual está ativa de ponta a ponta; endpoints protegidos 401 anônimo; bundle `/assets/index-V9qpLpSd.js` contendo `pending_change` (Etapa 2 em produção); tabela `support_notes` presente (migração 000008 aplicada); rodada manual do monitor **15/15 ok** após os RECUPERADO transitórios usuais de recriação (containers/api-interna/api-externa/tls);
- backup pós-deploy `portal-pos-080-20261223T163417Z.dump` (72.088 bytes); os seis artefatos 0.7.8 foram removidos somente após comparação individual SHA-256 arquivo×backup×manifesto; staging removido, cache Docker podado e filesystem final em 20%;
- **lições da cerimônia (4 fixes de build empurrados durante a publicação)**: (a) o script de build renderizava o RTF do EULA em `dist/packaging/eula/` e depois apagava `dist/packaging` inteiro — quebrava o WiX com WIX0103; corrigido para `dist/eula/` (`e25b4f8`); (b) chaves duplicadas em `translations-en.ts` reprovaram o `tsc` dentro do build Docker do portal-web (`b6eadd7`) — o typecheck local anterior havia passado porque as chaves foram adicionadas depois; (c) o Dockerfile do portal-api não copiava `contracts/legal`, o embed do EULA introduzido nesta versão (`62d655d`); (d) **a mais relevante** — o `splitSQL` de migrações não reconhecia comentários `--`, e a migração 000008 tinha `;` dentro de um comentário: o statement quebrava no meio e o container entrava em crash-loop com `syntax error at or near "dados"`. O splitter passou a ignorar comentários de linha (e ganhou teste), e o `;` do comentário virou travessão (`6638d72`);
- **lições operacionais menores**: os scripts de estágio precisam de `sudo` para atravessar `/opt/anducore-portal`; a resposta de `/api/v1/contracts/eula` usa a chave `current_version` (não `current`); `monitor.sh` vive em `/usr/local/bin/` no container do monitor; `curl | grep | head` gera `curl: (23)` benigno por SIGPIPE — extrair o bundle para arquivo antes de conferir conteúdo;
- **efeito esperado em campo**: servidores self-hosted detectam a 0.8.0 na próxima verificação machine-to-machine; instalações novas passam a aceitar o EULA `beta-1` já no instalador (MSI exibe o RTF; binários embutem `contractVersion=beta-1`). O portal está pronto para o fluxo de convite do beta fechado (franquia gratuita + chaves promocionais — runbook `docs/runbooks/beta-convite-testadores.md`);
- **deploy complementar portal-web-only (mesmo dia, commit `2888822`)**: reorganização Guias × Suporte (`#/guias` canônica com `#/ajuda` como alias, `#/suporte` como canal de contato, `#/suporte/solicitacao` como página dedicada do formulário) e biblioteca de guias "em elaboração". Por envolver só o frontend, o deploy foi enxuto: fonte sincronizado por `rsync` sobre `/opt/anducore-dmc`, `docker compose build caddy` + `up -d --force-recreate caddy` — sem version bump (mudança cosmética/documental, `PORTAL_VERSION=0.8.0` mantido, tag `anducore/portal-web:0.8.0` reconstruída). Validado: health `0.8.0`, bundle `/assets/index-DogwEDab.js` idêntico ao build local contendo as rotas novas.

### 6.11.48 — Publicação 0.7.8 (seleção segura multi-monitor no desktop remoto Windows)

Décima quinta release do ciclo, com alterações de servidor, console e agente Windows. A publicação distribui o primeiro recurso que exige agente Windows 0.7.8 para seleção explícita de monitor; agentes mais antigos permanecem no comportamento legado e o console/servidor recusam a promessa de seleção.

- cerimônia executada em estágios com scripts preparados localmente e enviados por scp: estágio 1 conferência/staging/backups, estágio 2 cópia validada do catálogo+fonte, estágio 3 rebuild/recriação, validação/limpeza separada. O pacote `portal-artifacts-0.7.8.tar.gz` transferido conferiu SHA-256 `a08e08bb1616a6073802908dfec4d0d84aaaf2b997a573a9e415c4ac77d3c11a`; o pacote fonte do commit `4fdd4a274f0afd8d12c12b093d81b7d7c439f54b` conferiu SHA-256 `2e4f91802f32dad57a7ed573cf187bf2b37b617532c8e7c7419856fbb3f20602`;
- **lição operacional menor — `update_signature` do manifesto do portal é a string Ed25519, não um objeto**: o validador auxiliar inicial do estágio 1 falhou antes de qualquer alteração de produção por tentar ler `signature`/`public_key` como campos aninhados. O formato real exportado por `export-portal-artifacts.ps1` copia diretamente a string `signature` do manifesto de atualização do servidor. A checagem foi corrigida para exigir string não trivial nos três artefatos de servidor, sem impacto operacional;
- staging validado pelo `verify_artifacts.py` versionado (`manifesto íntegro: 6 artefatos conferidos`) e por checagem de versão 0.7.8/assinaturas dos três artefatos de servidor; backups pré-deploy concluídos antes de qualquer escrita: banco `portal-pre-078-20261222T234818Z.dump` com 61.707 bytes, catálogo completo em `/opt/anducore-portal/artifacts-backup-pre-078-20261222T234818Z`, fonte em `anducore-dmc-src-backup-pre-078-20261222T234818Z.tar.gz` com 1.618.541 bytes e configuração operacional em `portal-config-backup-pre-078-20261222T234818Z.tar.gz`;
- os seis artefatos foram instalados no catálogo operacional com `root:10001`/`0640` e diretórios `0750`; o manifesto candidato foi validado contra os arquivos operacionais antes da ativação, usando diretório temporário com symlink para `files/` e o verificador versionado, e somente depois ativado por `mv -T` atômico. O catálogo ativo foi revalidado íntegro e a leitura dos seis arquivos 0.7.8 foi confirmada de dentro do container `portal-api` antes do rebuild;
- fonte sincronizado em `/opt/anducore-dmc` com a entrada pública 0.7.8 presente; `.env` atualizado para `PORTAL_VERSION=0.7.8`; imagens x86_64 `anducore/portal-api:0.7.8` e `anducore/portal-web:0.7.8` construídas nativamente na VPS; `portal-api` e `caddy` recriados com `--force-recreate`, ficando `portal-api` healthy e `caddy` running;
- validação externa: health `{"status":"ok","version":"0.7.8"}` no host canônico; `/api/v1/server-updates/latest` e `/api/v1/server-updates/artifacts/server-windows-x64-0-7-8/download` respondendo 401 anônimo; bundle público `/assets/index-C-Lx0oQw.js` contendo "Desktop remoto Windows com seleção segura de monitores"; catálogo ativo revalidado no host e no container; rodada manual do monitor **15/15 ok, zero falhas** em 2026-12-22T23:50:31Z;
- backup pós-deploy `portal-pos-078-20261222T234818Z.dump` concluído com 61.707 bytes. Os seis artefatos 0.7.7 foram removidos somente depois de comparação individual SHA-256 entre arquivo ativo, cópia no backup pré-deploy e hash registrado no manifesto anterior; o catálogo final contém exatamente os seis arquivos 0.7.8. Staging da release removido, 1,621 GB de cache Docker recuperado e filesystem final em 17%;
- **efeito esperado em campo**: servidores self-hosted detectam a 0.7.8 na próxima verificação machine-to-machine. Depois da atualização do servidor, os agentes Windows precisam autoatualizar para 0.7.8 para que a seleção explícita de monitor apareça; até lá o desktop remoto continua no comportamento legado, sem regressão e sem seleção falsa.

### 6.11.47 — Publicação 0.7.7 (usuários locais independentes, ações rápidas e acesso rápido configurável)

Décima quarta release do ciclo, primeira desde a 0.7.0 com alterações de servidor (endpoints novos de renomear dispositivo e membership individual de grupos, preferência de atalhos da visão geral) — mas sem nenhuma mudança de agente, então a validação de upgrade de laboratório não era bloqueante e os binários de agente são funcionalmente idênticos aos da 0.7.6.

- cerimônia executada com auxílio dos scripts de publicação preparados localmente e enviados por scp (`/tmp/publish-stage*.sh`): estágio 1 staging+backups, estágio 2 swap+fonte, estágio 3 rebuild+recreate, validação e limpeza separadas — a divisão em estágios com confirmação entre eles se mostrou superior ao script único, porque cada falha fica isolada na etapa certa;
- **lição reincidente — a chave `file` do manifesto já inclui o prefixo `files/`**: o script de verificação de staging falhou na primeira execução por montar `/tmp/stage-077/files/files/<nome>` (duplo `files/`). O join correto é `os.path.join(<raiz>, a['file'])`. É a segunda release em que essa armadilha aparece de alguma forma — o export e os verificadores futuros devem usar sempre o caminho relativo direto;
- **lição reincidente confirmada — globs com sudo em `/opt/anducore-portal`**: o estágio 2 abortou no `chmod 0640 .../files/*` exatamente como documentado em 6.11.46 — a correção é envolver o glob em `sudo sh -c '...'`. Registro aqui pela repetição: qualquer operação em massa sobre o catálogo precisa do glob dentro do shell privilegiado;
- verificação criptográfica Ed25519 6/6 refeita com `packages/updatemeta.VerifyForSchema` contra a chave pública custodiada — incluindo os três manifestos de agente que ficam em `dist/packaging/server/updates/<plataforma>/agent-update.json` (atenção: os manifests de agente NÃO ficam na raiz de dist; os da raiz são só os 3 de servidor);
- validação externa: health `{"status":"ok","version":"0.7.7"}` no host canônico, endpoints protegidos `/api/v1/server-updates/latest` e `/api/v1/server-updates/artifacts/server-windows-x64/download` respondendo 401 anônimo, entrada pública "usuários em área própria" confirmada no bundle JS de produção, monitor 15/15 zero falhas;
- **falha operacional menor capturada pela validação**: o backup pós-deploy saiu com 0 bytes porque o script de validação manteve `pg_dump -U postgres` — o role correto é `-U portal` (o estágio 1 estava certo; o validate foi escrito antes da correção). O arquivo inválido foi removido e o backup refeito íntegro com 61.635 bytes. Lição: scripts de uma mesma cerimônia escritos em momentos diferentes divergem — a correção de um trecho precisa ser varrida em todos;
- backups: pré-deploy `portal-pre-077-20261222T180653Z.dump` (61.635 bytes), cópia completa do catálogo em `artifacts-backup-pre-077-20261222T180653Z`, backup do fonte em `/tmp/anducore-dmc-src-backup-pre-077.tar.gz`; pós-deploy `portal-pos-077-20261222T181203Z.dump` (61.635 bytes);
- limpeza: os 6 artefatos 0.7.6 removidos somente após confirmação SHA-256 individual de cada um no backup pré-deploy; catálogo final contém exatamente os 6 arquivos 0.7.7; 1,7 GB de cache Docker recuperados; filesystem 17%;
- **efeito esperado em campo**: servidores self-hosted detectam a 0.7.7 na próxima verificação machine-to-machine; as novidades (renomear dispositivo, membership individual, preferência de atalhos, console reorganizado) passam a valer após a atualização do servidor — os agentes não precisam ser atualizados.

### 6.11.46 — Publicação 0.7.6 (página do dispositivo compacta e captura como botão de download)

Décima terceira release do ciclo, inteiramente restrita ao console web — nenhuma alteração em servidor ou agentes; os instaladores foram republicados para manter a paridade de versão da família.

- release conduzida por sessão de IA diferente da que implementou a mudança, com a continuidade garantida pelo resumo de conversa — o registro reforça que a cerimônia documentada é suficiente para um operador novo executar sem redescobrir nada;
- cerimônia praticamente sem novidades, confirmando a maturidade do pipeline: export 6/6, tar.gz 116MB, staging+verificação SHA-256 hex pela chave `file` 6/6, swap com `install -m 0640 root:10001` + rename atômico do manifesto, fonte por tar do worktree para /opt/anducore-dmc, PORTAL_VERSION=0.7.6, rebuild `portal-api caddy` com --env-file explícito, recreate imediato, health externo `{"status":"ok","version":"0.7.6"}` HTTP 200 no host canônico, catálogo 6/6 dentro do container, entrada pública "Mais tela remota na tela" confirmada no bundle JS, monitor 15/15 (zero falhas), backup pós-deploy pg_dump 61KB, remoção dos 6 artefatos 0.7.5 somente após confirmação de cada um no backup pré-deploy com SHA-256 idêntico, 1,7 GB de cache Docker recuperados, filesystem 17%;
- **lição nova — globs não expandem para o usuário ubuntu em `/opt/anducore-portal`**: o diretório não é legível pelo usuário de operação, então padrões como `/opt/anducore-portal/artifacts-backup-pre-076-*` permanecem literais e falham com "No such file or directory" mesmo quando o alvo existe. Soluções: usar o caminho exato (verificado antes com `sudo ls`), ou executar o glob dentro de `sudo sh -c`. O mesmo motivo exige `sudo sh -c 'cd /opt/anducore-portal && docker compose ...'` em vez de `cd` direto — um script de rebuild falhou nesta release exatamente por isso;
- **lição reforçada — `set -euo pipefail` abortando cedo é o comportamento desejado**: o script de limpeza abortou duas vezes por causa do glob literal (exit 2 silencioso, antes de qualquer remoção) em vez de prosseguir com variável vazia — a falha fechada protegeu o catálogo;
- confirmação dos endpoints protegidos: `/api/v1/server-updates/latest` e `/api/v1/server-updates/artifacts/{id}/download` respondem 401 anônimo (atenção: `/api/v1/artifacts` sozinho não existe e devolve 404 — não confundir rota inexistente com falta de proteção);
- a verificação criptográfica Ed25519 das seis assinaturas de atualização foi refeita nesta release com o programa `tools/tmp-verifyrel` usando o próprio pacote `packages/updatemeta` — o mesmo código de verificação que os servidores executam — contra a chave pública de release custodiada: 6/6 válidas;
- **efeito esperado em campo**: nenhum — a mudança é de console; basta recarregar a interface (o build novo é servido automaticamente). Servidores e agentes que atualizarem para 0.7.6 não mudam de comportamento.

### 6.11.45 — Publicação 0.7.5 (a causa raiz definitiva da tela preta: corrida injeção/captura)

Décima segunda release do ciclo, fechando a saga da tela preta pela causa raiz final. Postmortem completo em `docs/decisions/problemas-e-solucoes.md`: a reanexação ao desktop normal podia acontecer dentro do caminho de injeção de input (que descarta o resultado) quando eventos estavam em trânsito na transição — cancelar o SAS clicando pelo viewer é o caso típico — e a captura nunca realocava os objetos GDI, que liam o Winlogon abandonado para sempre sem nenhum erro em camada alguma.

- **a validação empírica ANTES do empacotamento foi a disciplina decisiva desta release**: o binário corrigido foi construído em desenvolvimento, copiado sobre a instalação de produção do laboratório (script elevado por UAC, backup do binário 0.7.4 preservado) e o cenário exato da falha — SAS cancelado por clique injetado no visualizador em modo compatibilidade TCP — foi executado duas vezes com recuperação completa em segundos, contra 100% de preto permanente antes da correção. Somente depois disso o build de release começou;
- **lição de build de teste: o binário do agente precisa dos ldflags de versão** (`-X main.version=0.7.4`) mesmo para testes locais — sem eles o console recusa a visualização (`exige agente na versão 0.4.0 ou superior`) porque a versão embutida default não passa no gate;
- validação de upgrade Windows aprovada: MSI 0.7.5 sobre a instalação existente, serviço DMCAgent Running, versão reportada 0.7.5;
- cerimônia sem novidades — o investimento dos registros anteriores pagou: export 6/6, tar.gz 116MB, staging+verificação SHA-256 hex pela chave `file` 6/6, swap com install -m 0640 root:10001 + rename atômico do manifesto, fonte por `git archive` do commit da release para /opt/anducore-dmc, PORTAL_VERSION=0.7.5, rebuild `portal-api caddy` com --env-file explícito (sem ele o compose falha por PORTAL_POSTGRES_PASSWORD ausente — variável que mora no .env de /opt/anducore-portal), recreate, health externo `{"status":"ok","version":"0.7.5"}` HTTP 200 (atenção: www redireciona 301 — usar -L ou o host canônico portal.anducore.com), catálogo 6/6 dentro do container, entrada pública no bundle JS confirmada, monitor **15/15** (15 estados, zero falhas), backup pós-deploy pg_dump 61KB, remoção dos 6 artefatos 0.7.4 não referenciados somente após confirmação de cada um no backup pré-deploy com tamanho+SHA-256 idênticos;
- **atenção de campo — o benefício depende da atualização dos agentes**: servidor NEON 0.7.5 → agentes reportando 0.7.5 → o teste definitivo é Ctrl+Alt+Del cancelado clicando em "Cancelar" pelo console: o vídeo deve voltar em segundos.

### 6.11.44 — Publicação 0.7.4 (reparo definitivo da tela preta na saída do desktop seguro)

1. Validação laboratorial: upgrade 0.7.3→0.7.4 por MSI interativo no SURFACE11 aprovado (FileVersion 0.7.4, serviço Running); o binário do agente fica em `C:\Program Files\Anducore\DMC Agent\` (atenção: caminho com subpasta `Anducore`, diferente de releases anteriores que já tiveram grafias variadas — sempre localizar com `Get-ChildItem -Recurse` sob `C:\Program Files\Anducore`).
2. Backups pré-deploy: pg_dump via `docker exec anducore-portal-postgres pg_dump -U portal -Fc portal` (o nome do container é `anducore-portal-postgres`; pg_dump local no host não existe) — 61KB íntegro em `backups/portal-pre-0.7.4-manual.dump`; cópia de segurança dos artefatos com timestamp.
3. Export/transferência: `tools/release/export-portal-artifacts.ps1 -Version 0.7.4` no worktree de release, tar.gz de 116MB para `/tmp`, staging em `/tmp/stage-074`.
4. **Lição: o sha256 do manifest.json é HEX, não base64** — comparar `hashlib.sha256(data).hexdigest()` diretamente com o campo `sha256`. **Lição: o manifesto é uma lista; iterar `m["artifacts"]` e usar a chave `file` (caminho relativo `files/<nome>`), não o nome de exibição.** Resultado 6/6 íntegros.
5. Swap: backup versionado `artifacts-backup-pre-0.7.4-<ts>`, cópia de files+manifest, `chown -R root:10001`, dir 750 / arquivos 640.
6. Fonte: tar do worktree com exclusões de node_modules/.git/dist, rsync `-a --delete` para `/opt/anducore-dmc`, conferido go.mod/package.json/sqlc.yaml na raiz e entrada pública 0.7.4 presente em PublicPages.tsx antes do build.
7. **Lição: não existe serviço `portal-web` no compose** — a imagem `anducore/portal-web` é construída pelo serviço `caddy` (dockerfile `infra/portal/docker/Caddy.Dockerfile`); o rebuild correto é `docker compose build portal-api caddy`.
8. **Lição: os endpoints públicos corretos são `https://portal.anducore.com/api/v1/health` (não www, e com `/v1`)** — www responde 301/404 para essas rotas.
9. `PORTAL_VERSION=0.7.4` no `.env`, rebuild + recreate de portal-api e caddy; validação: health `{"status":"ok","version":"0.7.4"}`, catálogo 6/6 com arquivos 0.7.4 legíveis dentro do container (montagem em `/artifacts`, não `/srv/artifacts`), entrada pública "Fim da tela preta" confirmada no bundle JS de produção, rodada manual do monitor 15/15 ok, backup pós-deploy 61KB íntegro, staging removido, cache Docker limpo (1,5 GB recuperados), filesystem 16%.

### 6.11.43 Implantação operacional do portal 0.7.3

Nona release do dia (2026-12-21), corrigindo a tela preta longa ao sair do desktop seguro — o último defeito de experiência reportado na validação de campo da 0.7.2. Postmortem completo em `docs/decisions/problemas-e-solucoes.md`: três defeitos encadeados no pipeline de vídeo (descarte no relé sem reparo, ForceKeyframe morto no último elo da corrente, tolerância de captura de 5s menor que as janelas de transição de desktop seguro).

- **correção inteiramente server+agente, sem validação empírica de laboratório possível**: os defeitos são de lógica de pipeline — a verificação foi por testes de unidade verdes (desktopcapture + servidor completo) e a validação definitiva é o teste de campo do usuário (UAC → retorno do vídeo em segundos);
- validação de upgrade Windows aprovada: upgrade 0.7.2→0.7.3 por MSI, serviço `DMCAgent` Running, FileVersion 0.7.3;
- **lição de infraestrutura local nova — o OneDrive corrompe node_modules silenciosamente**: a cópia do node_modules do repo principal para o worktree de release produziu diretório vazio sem erro; a inspeção revelou o node_modules da origem com apenas 2 entradas (Files On-Demand ou sync parcial). Solução: `npm install` direto no worktree fora do OneDrive — 4 segundos com cache quente e resultado confiável. Regra permanente: nunca depender de node_modules dentro do OneDrive para a máquina de release;
- **lição de navegação de VPS registrada de vez**: a árvore de fonte que alimenta o build Docker é `/opt/anducore-dmc` (PORTAL_REPO_ROOT no .env), NÃO `/opt/anducore-portal` — o compose mora em /opt/anducore-portal mas o contexto de build aponta para a árvore do monorepo. Desta vez o fonte foi parar primeiro no lugar errado (/opt/anducore-portal/source) e a sincronização foi refeita no correto;
- **lição do manifesto registrada de vez**: as entradas usam a chave `file` com caminho relativo (`files/server-windows-x64-0-7-3.msi`) e `sha256` — o campo `name` é o nome de exibição ("Agente Linux (amd64)"), não o nome do arquivo. O verificador de integridade precisa ler `file`;
- hostname ssh não existe para a VPS — o acesso é `ssh -i ~/.ssh/chave-deploy-portal ubuntu@<IP-da-VPS>` (a produção migrou da Oracle para a Contabo em 2026-12-19);
- backup pré-deploy: pg_dump com usuário `portal` gzipado 29KB não trivial + cópia do diretório artifacts;
- cerimônia: staging 6/6 SHA-256 verde, merge-copy dos artefatos novos no catálogo (versões antigas convivem), permissões 0750/0640 root:10001, bump PORTAL_VERSION no .env, rebuild nativo, recreate imediato, health `{"status":"ok","version":"0.7.3"}`, catálogo 6/6 dentro do container, rodada manual do monitor **15/15 ok**, backup pós-deploy 29KB, limpeza total (2,3GB de cache Docker), filesystem 16%;
- **lição de validação do bundle público**: o portal é SPA — o HTML cru da homepage NÃO contém o texto das entradas (renderização client-side). A verificação correta: extrair o hash do asset JS do index.html e buscar o texto no próprio asset. E cuidado com falsos positivos de grep: o `/usr/share/caddy/index.html` é a página placeholder do caddy (contém "0.743" que casa com grep de "0.7.3"!) — o conteúdo real do portal vai em `/srv`;
- **lição de serviços do compose**: os serviços são postgres, portal-api, portal-backup, portal-monitor, caddy — não existe serviço `portal-web` no compose: a imagem `anducore/portal-web` É a imagem do container caddy (site estático + reverse proxy na mesma imagem). Build correto: `docker compose build portal-api caddy`;
- **atenção — como sempre, o benefício em campo depende da atualização dos agentes**: servidor NEON 0.7.3 → agente reportando 0.7.3 → testar UAC/tela de segurança observando o retorno do vídeo em segundos.

### 6.11.42 Implantação operacional do portal 0.7.2

Oitava release do dia (2026-12-21), destravando a última fronteira do controle remoto: interação real com o desktop seguro. Postmortem completo em `docs/decisions/problemas-e-solucoes.md` — duas causas raiz independentes, ambas isoladas por validação empírica com harness executável antes do empacotamento, na disciplina que virou padrão do ciclo.

- **a validação empírica do desktop seguro foi a mais elaborada do ciclo**: helper spawnado como SYSTEM na sessão via tarefa agendada (mesmo mecanismo da produção) injetando Alt+Y num prompt de UAC real — com vigilante Python alinhando o disparo do prompt à janela de injeção de 6 segundos. A prova: arquivo de evidência criado meio segundo após a injeção, com o thread anexado ao desktop Winlogon e SendInput aceito nos quatro eventos. Pelo caminho, dois achados que invalidariam qualquer teste ingênuo: o botão padrão do UAC no Windows atual é "Não" (Enter físico NEGA o prompt — descoberto pelo experimento de controle com teclado físico) e o atalho correto é Alt+Y mesmo em sistema pt-BR (o consent.exe é em inglês);
- **Ctrl+Alt+Del: três mecanismos testados até a verdade**: (1) a SAS window legada simplesmente não existe mais no Windows moderno (FindWindow=0 medido); (2) a API documentada SendSAS retorna sucesso mas é silenciosamente ignorada quando chamada de processo SYSTEM na sessão que não seja serviço SCM — evidência de campo independente de outro fornecedor descrevia o mesmo fenômeno medido; (3) a prova final com probe registrado como serviço temporário via sc.exe abriu a tela de segurança sozinha na primeira chamada — confirmada visualmente e pelo LogonUI.exe. Produção: o evento ctrl_alt_del é interceptado no processo do agente (serviço genuíno), que invoca SendSAS com política SoftwareSASGeneration temporária;
- **atenção de campo: o endurecimento KB5080542 de janeiro/2026** (CVE-2026-20824) restringe input em diálogos de credenciais do Windows a fontes confiáveis — campos de senha da tela de logon podem impor restrições adicionais conforme o patch level do dispositivo; a validação de campo orientará a trilha seguinte;
- validação de upgrade Windows aprovada: upgrade 0.7.1→0.7.2 por MSI, serviço `DMCAgent` Running, FileVersion 0.7.2; suítes Go verdes (desktopcapture + servidor completo); tsc do portal-web limpo;
- **lição de procedimento nova**: o tar do fonte para a VPS precisa incluir os arquivos da raiz do monorepo (go.mod/go.sum/package.json/sqlc.yaml) — o build Docker falha com "/go.sum not found" sem eles. Desta vez o tar levou só os diretórios e a falha foi corrigida no ato com sync complementar;
- **lição de backup registrada de vez**: o pg_dump é com o usuário `portal` (não `postgres`) — o primeiro backup saiu com 0 bytes por role inexistente e foi refeito (170KB não trivial). Sempre conferir tamanho antes de prosseguir, como manda a 6.11.37;
- cerimônia no fluxo já consolidado: staging 6/6 SHA-256 (atenção: o manifesto usa a chave `artifacts`, não `files` — o script de verificação agora vai em base64 para escapar do inferno de quoting ssh+sudo+python), swap por rename com permissões 0750/0640 root:10001, recreate imediato, health `{"status":"ok","version":"0.7.2"}`, catálogo 6/6 legível de dentro do container, backup pós-deploy 170KB, limpeza total (4,83GB de cache Docker), filesystem 16%;
- a entrada pública do portal-web foi escrita após o primeiro deploy — exigiu sync do arquivo + rebuild complementar (a ordem correta documentada: documentação pública ANTES do build, como parte da máquina de release);
- **atenção — como sempre, o benefício em campo depende da atualização dos agentes**: sequência de validação — servidor NEON atualizado → agente reportando 0.7.2 → testar clique em UAC, Ctrl+Alt+Del e tela de logon.

### 6.11.41 Implantação operacional do portal 0.7.1

Sétima release do dia (2026-12-21), corrigindo o controle remoto completamente morto da 0.7.0 — a regressão exposta pela primeira validação de campo em menos de uma hora. Postmortem completo em `docs/decisions/problemas-e-solucoes.md`: `SetThreadDesktop` redundante corrompe a injeção do thread no win32k (descoberta por bisect com injeção real observada pelo cursor) + cota vitalícia de 64KB do canal de controle removida.

- **a disciplina de validação empírica se pagou pela terceira vez no dia**: primeiro o harness SYSTEM descartou a teoria de privilégio em 20 minutos (injeção como SYSTEM funciona mecanicamente — cursor responde); depois a instrumentação temporária no injetor expôs o `ERROR_ACCESS_DENIED`; por fim o bisect por construções sucessivas isolou a variável única em ciclos de ~3 minutos cada. Em campo, esse mistério custaria dias de idas e vindas com logs insuficientes;
- validação funcional local decisiva: helper executado diretamente com eventos de input piped no stdin — antes da correção cursor imóvel e ACCESS_DENIED, depois da correção cursor respondendo a eventos em direções opostas e parando no alvo exato de 5% da tela;
- validação de upgrade Windows aprovada em SURFACE11: upgrade 0.7.0→0.7.1 por MSI exit 0, serviço Running, FileVersion 0.7.1, helper preservado; suítes Go verdes (desktopcapture + servidor completo);
- cerimônia de publicação sem incidentes desta vez: backups pré-deploy (32KB não trivial), staging 6/6 SHA-256, swap com permissões corretas na primeira, recreate imediato, rebuild nativo, containers healthy, health `{"status":"ok","version":"0.7.1"}`, catálogo 6/6 dentro do container, bundle público com entrada 0.7.1, rodada manual do monitor **15/15 ok**, backup pós-deploy concluído, limpeza total (1,53 GB de cache Docker), filesystem 18%;
- **atenção — a correção está no agente**: em campo exige servidor 0.7.1 + agente atualizado. E a questão aberta documentada no postmortem precisa de resposta na validação de campo: testar explicitamente o clique no prompt de UAC — se a anexação genuína ao desktop seguro também corromper a injeção, o controle sob UAC permanece limitado e a arquitetura de injeção precisará de revisão mais profunda (threads dedicados de injeção).

### 6.11.40 Implantação operacional do portal 0.7.0

Release menor publicada em 2026-12-21, a sexta do dia, unindo duas frentes: o controle remoto com privilégio pleno (UAC, aplicativos elevados, tela de logon, Ctrl+Alt+Del — ADR 0005) mais a estabilização do modo jpeg-tiles (keepalive, fim da espiral de adaptação, corrida de atribuição, encode paralelo), e a proteção contra desinstalação do agente por senha que já estava em desenvolvimento na main. Decisão de versionamento: o trabalho da proteção de desinstalação já estava mergeado na main desde antes das releases 0.6.x, e o usuário optou por publicar tudo como 0.7.0 em vez de fatiar uma 0.6.6 — a branch `release/0.7.0` nasceu da própria main sem cherry-picks, pela primeira vez no ciclo.

- **validação empírica do spawn SYSTEM antes da publicação — a estrela desta release**: harness standalone executado como SYSTEM via tarefa agendada comprovou o mecanismo completo de token — processo filho nascendo como `SISTEMA` na sessão 1 interativa (saída gravada em arquivo pelo próprio filho) — e a execução como usuário comum falhou em `SetTokenInformation` com "privilege not held", confirmando que o mecanismo não é reproduzível sem privilégio. Mesma disciplina da validação de SendInput da 0.6.5, agora aplicada ao mecanismo de spawn: sem isso, uma regressão no spawn mataria o vídeo inteiro em campo;
- validação de upgrade Windows aprovada em SURFACE11: upgrade de agente 0.6.5→0.7.0 por MSI exit 0, serviço Running, FileVersion 0.7.0, helper preservado. Falso alarme de procedimento registrado: a primeira verificação consultou o caminho errado (`DMC\` sem espaço) e reportou binário ausente com o serviço rodando — o caminho real permanece `C:\Program Files\Anducore\DMC Agent\` com espaço, como já registrado na 6.11.37;
- teste novo de adaptação do modo jpeg reescrito com seeding determinístico dos contadores do relé: a tentativa original de exercitar congestão por inundação real falhou por uma razão instrutiva — em loopback, o transporte agente→servidor é o gargalo e suaviza a chegada dos frames, de modo que a fila do visualizador nunca enche em tempo determinístico. A decisão de adaptação é o que se testa; o descarte por fila cheia é trivial. Cobertura: tela parada com fps baixo não degrada (a espiral morta), descartes degradam, janelas limpas recuperam;
- encode jpeg paralelo coberto por teste de equivalência byte-a-byte contra o encode unitário — a paralelização não pode alterar conteúdo nem ordem, e o teste prova ambos;
- **atenção — como na 0.6.5, o benefício em campo depende da autoatualização dos agentes**: o spawn SYSTEM e as correções de input/capture estão no agente. Sequência de validação em campo: servidor atualizado → aguardar agente reportar 0.7.0 → testar controle, UAC, Gerenciador de Tarefas, tela de logon e Ctrl+Alt+Del;
- nota de escopo registrada: no pipeline h264 o spawn SYSTEM já alcança aplicativos elevados, mas o acompanhamento de desktop seguro (UAC/logon) depende de porte no helper Rust e fica para a trilha seguinte — no modo jpeg-tiles a implementação está completa.

- backups pré-deploy concluídos (catálogo, env, banco 32KB não trivial); upload de 116MB de artefatos + fonte por `git archive` da branch de release; staging validado **6/6 SHA-256** — atenção registrada: o campo `file` do manifesto já inclui o prefixo `files/`, e a primeira verificação montou caminho duplicado `files/files/` (corrigida na hora, sem impacto);
- swap por rename atômico com permissões na forma corrigida da lição da 0.6.5: diretórios 0750, arquivos 0640, dono `root:10001` — desta vez sem incidente; recreate imediato do `portal-api` conforme a regra permanente, antes mesmo do rebuild das imagens;
- fonte extraído sobre `/opt/anducore-dmc` com rsync `--delete` preservando o que não é fonte, `.env` em `PORTAL_VERSION=0.7.0`, rebuild nativo na VPS e subida dos containers com as imagens novas — todos healthy em segundos. Armadilha de procedimento registrada: existe um `docker-compose.yml` no fonte (`infra/portal/docker/`) e o compose real de produção em `/opt/anducore-portal/docker-compose.yml` — confirmado pelo label `com.docker.compose.project.config_files` do container em execução antes de prosseguir;
- validação externa: health público `{"status":"ok","version":"0.7.0"}` pelo caminho real `https://www.anducore.com/api/v1/health` (o `/api/health` simples responde 404 — a rota é versionada; registro para as próximas validações); catálogo conferido de dentro do container `portal-api` com os seis artefatos 0.7.0 legíveis; bundle público `/assets/index-DqmH3o7w.js` com a entrada 0.7.0;
- a primeira rodada do monitor pegou o instante da recriação dos containers e reportou `containers=fail` transitório (caddy/backup reiniciando) com alerta por e-mail — comportamento esperado e já conhecido; rodada limpa manual subsequente: **15/15 ok**;
- backup pós-deploy concluído (32KB), staging e catálogos antigos removidos, cache Docker limpo (1,53 GB), filesystem 18%.

### 6.11.39 Implantação operacional do portal 0.6.5

Quinta release de patch no mesmo dia (2026-12-21), implementando o controle remoto de ponta a ponta no modo de compatibilidade jpeg-tiles — funcionalidade estruturalmente ausente nas três camadas (console, servidor, agente), exposta pelo primeiro uso real do modo compatibilidade em campo. Branch `release/0.6.5` derivada da main no commit da feature, build em worktree (`dmc-rel-065`, exigindo `npm install` na raiz do worktree).

- **validação empírica de SendInput antes da publicação — a estrela desta release**: teste executável na estação comprovou a matemática de coordenadas normalizadas (erro de 1 pixel) e a aceitação de teclas, e expôs um bug fatal de ordem de argumentos da syscall (`SendInput(cInputs, pInputs, cbSize)` — contagem primeiro) que produzia `ERROR_NOACCESS` em 100% das chamadas. A investigação passou por descartar cbSize (varredura 28–48), alinhamento e keepalive antes de encontrar a ordem na issue golang/go#31685 — o erro é enganosamente idêntico ao de tamanho errado. Sem o exercício real, o controle chegaria natimorto ao campo;
- validação de upgrade Windows aprovada em SURFACE11: upgrade de agente 0.6.4→0.6.5 por MSI exit 0, serviço `DMCAgent` Running, binário 0.6.5, helper preservado (atenção permanente ao caminho: `C:/Program Files/Anducore/DMC Agent/` com espaço); suítes Go verdes nas duas plataformas; `tsc` do admin-web limpo no build;
- **atenção — como na 0.6.4, o benefício em campo depende da autoatualização dos agentes**: a injeção de input chega na 0.6.5 do agente, e os gates de versão no servidor/console recusam controle jpeg contra agentes anteriores. Sequência de validação em campo: servidor atualizado → aguardar agente reportar 0.6.5 → só então testar o controle;
- backups pré-deploy concluídos (catálogo, config, banco 29KB — container `anducore-portal-postgres`; cuidado: o diretório `/opt/anducore-portal` é `root:root 750` e todo o procedimento exige sudo — comandos com `cd` prévio falham silenciosamente na primeira tentativa);
- staging validado 6/6 SHA-256 na VPS; swap por rename atômico; **incidente menor de procedimento**: `chmod -R 0640` aplicado recursivamente removeu o bit de execução dos diretórios do catálogo — `ls` dentro do container listava os nomes mas falhava o stat com "Permission denied". Correção: diretórios 0750, arquivos 0640, dono `root:10001`. A verificação de leitura de dentro do container continua sendo a prova decisiva — dessa vez ela pegou o erro no ato;
- fonte extraído sobre `/opt/anducore-dmc`, `.env` em `PORTAL_VERSION=0.6.5`, rebuild nativo na VPS e recriação imediata dos containers conforme a regra permanente;
- validação externa: health `{"status":"ok","version":"0.6.5"}` (atenção: a raiz responde 301 e o curl precisa de `-L`; endpoint interno na porta 8090, não 8080); catálogo conferido de dentro do container `portal-api` com os seis artefatos 0.6.5 legíveis; bundle público `/assets/index-WR3mvygq.js` com a entrada 0.6.5; endpoints protegidos 401; rodada limpa do monitor **15/15 ok**; backup pós-deploy concluído (29KB), staging removido, cache Docker limpo (1,98 GB), filesystem 18%.

### 6.11.38 Implantação operacional do portal 0.6.4

Quarta release de patch no mesmo dia (2026-12-21), corrigindo a corrida agente-side da substituição de sessões — a última camada da cadeia de defeitos da visualização em campo, exposta pelo log de ciclo de vida da 0.6.3 (postmortem em `docs/decisions/problemas-e-solucoes.md`). Branch `release/0.6.4` derivada da `release/0.6.3` com cherry-pick do fix da main, build em worktree (`C:\Users\andre\dmc-rel-064`).

- **diferença crítica desta release: a correção está no agente, não no servidor** — em campo, o benefício só se materializa depois que os agentes dos dispositivos são atualizados pelo ciclo de autoatualização (o servidor atualizado distribui o pacote aos agentes). Validar a autoatualização de um agente em campo é parte da verificação pós-publicação;
- validação de upgrade Windows aprovada em SURFACE11: upgrade de agente 0.6.3→0.6.4 por MSI exit 0, serviço Running, FileVersion 0.6.4, helper preservado; suítes Go do agente e do servidor verdes, incluindo o teste novo de espera de teardown com spawn injetável;
- backups pré-deploy com verificação de tamanho não trivial do dump (container `anducore-portal-postgres`); staging validado 6/6 SHA-256 na VPS; swap por rename atômico seguido de **recriação imediata dos containers** conforme a regra permanente;
- validação externa: health `{"status":"ok","version":"0.6.4"}`; catálogo conferido de dentro do container `portal-api` com os seis artefatos 0.6.4; bundle público com a entrada 0.6.4; rodada limpa do monitor sem falhas; backup pós-deploy concluído, staging removido, cache Docker limpo.

### 6.11.37 Implantação operacional do portal 0.6.3

Terceira release de patch no mesmo dia (2026-12-21), corrigindo a corrida de eventos tardios de socket que encerrava a visualização pela internet em segundos — postmortem em `docs/decisions/problemas-e-solucoes.md`. Mesmo desenho das anteriores: branch `release/0.6.3` derivada da `release/0.6.2` com cherry-pick do fix da main, build em worktree (`C:\Users\andre\dmc-rel-063`).

- validação de upgrade Windows aprovada em SURFACE11: upgrade de agente 0.6.2→0.6.3 por MSI exit 0, serviço Running, FileVersion 0.6.3, helper preservado (atenção ao caminho real de instalação: `C:\Program Files\Anducore\DMC Agent\` — com espaço, sem subpasta `Agent`); suíte Go do servidor verde;
- validação lógica da correção central: simulação executável da sequência completa da corrida (close tardio do socket substituído chegando com a sessão nova no ar) confirmando que a guarda de identidade neutraliza o derrubamento indevido e que o close genuíno do socket corrente continua encerrando — o defeito é irredutivelmente não reproduzível em localhost pela própria natureza (depende de latência de rede), então a validação é por análise+simulação, não por reprodução empírica;
- backups pré-deploy concluídos (catálogo, banco — atenção: o container postgres atende por `anducore-portal-postgres`, não `portal-postgres`; um primeiro backup saiu vazio por nome errado e foi refeito — sempre conferir tamanho não trivial do dump antes de prosseguir);
- artefatos exportados por `export-portal-artifacts.ps1 0.6.3` (o script vive em `tools/release/`, não em `tools/`), staging validado 6/6 SHA-256 na VPS, swap por rename atômico no padrão `root:10001`/`0640`;
- fonte extraído sobre `/opt/anducore-dmc`, `.env` em `PORTAL_VERSION=0.6.3`, rebuild nativo na VPS e **recriação imediata dos containers após o rename — regra permanente do registro 6.11.36 aplicada sem exceção**;
- validação externa: health `{"status":"ok","version":"0.6.3"}`; **catálogo conferido de dentro do container `portal-api`** — os seis artefatos 0.6.3 visíveis em `/artifacts` (a verificação que teria pego o desastre do bind mount da 0.6.2, agora parte obrigatória do procedimento); bundle público `/assets/index-Dplpjc3N.js` com a entrada 0.6.3; rodada limpa do monitor **0 verificações falhando (15/15 ok)**; backup pós-deploy concluído, staging e catálogo antigo removidos, cache Docker limpo (1,98 GB), filesystem 17%.

### 6.11.36 Implantação operacional do portal 0.6.2

Segunda release de patch no mesmo dia (2026-12-21), corrigindo as sessões de visualização zumbis descobertas no primeiro teste de campo da 0.6.1 — ver postmortem em `docs/decisions/problemas-e-solucoes.md`. Mesmo desenho da 0.6.1: branch `release/0.6.2` derivada da `release/0.6.1` com cherry-pick do fix commitado na main, build em worktree (`C:\Users\andre\dmc-rel-062`).

- validação de upgrade Windows aprovada em SURFACE11: upgrade de agente 0.6.1→0.6.2 por MSI exit 0, serviço Running, FileVersion 0.6.2, helper preservado. A correção central (ciclo de vida de sessões) é server-side e chegou coberta pela suíte Go — teste novo de deslocamento de órfã verde e teste de concorrência ajustado à semântica preservada;
- **incidente de processo registrado**: após o primeiro build, uma revisão de código encontrou guarda defeituosa no retry do fallback (podia abortar silenciosamente o fluxo em cenário marginal) — decisão de reconstruir tudo em vez de publicar código sabidamente defeituoso. Como o portal apenas distribui os instaladores (não embute o admin-web), foi suficiente reexportar/republicar os artefatos sem reconstruir imagens — mas **não** sem recriar os containers: o bind mount de `/artifacts` é resolvido por inode na criação do container, e a segunda ativação por rename deixou o `portal-api` preso ao diretório antigo (depois apagado), servindo catálogo vazio — o servidor de cliente verificava atualização e recebia "nenhuma" (causa raiz identificada em campo horas depois, corrigida com `docker compose up -d --force-recreate portal-api`). **Regra permanente: qualquer ativação de artefatos por rename exige recriar os containers que montam o diretório, sem exceção** — a ordem segura é sempre swap primeiro, recreate imediatamente depois;
- backups pré-deploy concluídos (catálogo, árvore fonte, banco); artefatos reexportados do segundo build, validados em staging (6/6 SHA-256) e ativados por rename atômico no padrão `root:10001`/`0640`;
- fonte final extraído sobre `/opt/anducore-dmc` **depois** do fix do retry (atenção: o primeiro sync ficou defasado — em releases com rebuild, o sync do fonte precisa ser refeito ou adiado para depois do build definitivo);
- `.env` em `PORTAL_VERSION=0.6.2`, imagens reconstruídas nativamente na VPS com `docker compose build` completo, containers saudáveis;
- validação externa: health `{"status":"ok","version":"0.6.2"}`, bundle público com entrada 0.6.2, endpoints protegidos 401, rodada limpa do monitor **15/15 ok** após restart; backup pós-deploy concluído, cache Docker limpo (1,98 GB), filesystem 16%.

### 6.11.35 Implantação operacional do portal 0.6.1

Release de patch publicada em 2026-12-21, no mesmo dia da 0.6.0, corrigindo as duas falhas de campo da visualização remota (postmortem completo em `docs/decisions/problemas-e-solucoes.md`). Particularidade de engenharia: a árvore main já continha trabalho paralelo da 0.7.0 commitado, então a release foi construída em **branch dedicada `release/0.6.1`** derivada do commit de fechamento da 0.6.0 (`3d06912`) com cherry-pick exatamente dos dois fixes (`d4c17c4` firewall UDP, `ae38902` fallback ICE) — isolando o patch do trabalho em desenvolvimento. O build rodou em worktree (`C:\Users\andre\dmc-rel-061`), exigindo `npm ci` na raiz do monorepo do worktree (workspaces) e a cópia de `tools/cache`+`.wix` para reutilizar o WiX; o toolchain Rust é compartilhado por máquina via `%USERPROFILE%` e não precisou de cópia.

- validação de release direcionada às correções, em SURFACE11: upgrade de agente 0.6.0→0.6.1 por MSI exit 0 com serviço `DMCAgent` Running, FileVersion 0.6.1, helper preservado, dispositivo reportando 0.6.1 online no laboratório e stream iniciando (`state: started`); instalação fresca do MSI de servidor validando a criação da regra de firewall **"Anducore DMC Server WebRTC" UDP 49999** e sua remoção limpa na desinstalação — a correção central da release exercitada de verdade, não apenas inspecionada no fonte;
- backups pré-deploy concluídos: catálogo em `artifacts-backup-pre-0.6.1-*`, árvore fonte em `anducore-dmc-backup-pre-0.6.1-*` e banco em `db-backup-pre-0.6.1-*.sql.gz`;
- artefatos exportados por `export-portal-artifacts.ps1 0.6.1` e transferidos via scp para staging na VPS; manifesto candidato validado na própria VPS (6/6 íntegros SHA-256) antes da ativação por rename atômico; permissões finais no padrão documentado `root:10001`/`0640` com leitura confirmada de dentro do container `portal-api`;
- fonte da branch de release transferido como tarball e extraído sobre `/opt/anducore-dmc`; `.env` para `PORTAL_VERSION=0.6.1`; imagens reconstruídas nativamente na VPS com `docker compose build` completo (atenção: o compose de produção **não tem serviço `portal-web`** — o bundle web é compilado dentro das imagens; construir serviços individualmente por nome falha com `no such service`) e containers recriados saudáveis;
- validação externa: health `{"status":"ok","version":"0.6.1"}`; bundle `/assets/index-CMBHA4NS.js` contém a entrada pública 0.6.1; `/api/v1/downloads` e `/api/v1/server-updates/latest` retornando 401 para anônimos; catálogo ativo com os seis artefatos 0.6.1;
- **armadilha reincidente registrada**: as rodadas do monitor que coincidem com a janela de recriação dos containers reportam falhas transitórias (api-externa HTTP 000, tls, containers starting/parado) e disparam alertas por e-mail — o procedimento correto continua sendo reiniciar o `portal-monitor` após a estabilização para uma rodada limpa, que reportou **15/15 verificações ok**; backup pós-deploy concluído, staging removido, cache Docker limpo (1,98 GB), filesystem em 16%;
- após a publicação, a branch `release/0.6.1` é incorporada de volta à main para que o trabalho da 0.7.0 prossiga sobre os fixes.

### 6.11.34 Implantação operacional do portal 0.6.0

A publicação dos seis artefatos 0.6.0 e a atualização do portal comercial na VPS Contabo foram concluídas em 2026-12-21:

- validação obrigatória de upgrade Windows (runbook `instalacao-windows-lab.md` §8.1) aprovada antes da publicação, em SURFACE11: fresh install 0.5.0 silencioso sem enrollment exit 0 com serviço `DMCAgent` Running e FileVersion 0.5.0; upgrade 0.5.0→0.6.0 exit 0 com binário substituído (FileVersion 0.6.0) e helper `dmc-stream-h264.exe` preservado; desinstalação limpa. O MSI 0.5.0 usado no teste foi o próprio artefato publicado, recuperado da VPS com SHA-256 conferindo com o manifesto — o original em `dist/` era placeholder desidratado do OneDrive de tamanho zero (armadilha documentada em `docs/decisions/problemas-e-solucoes.md`);
- as três assinaturas Ed25519 `dmc.server.update/v1` dos manifestos de atualização (MSI Windows, DEB amd64, DEB arm64) verificadas criptograficamente na estação com a chave pública de release custodiada, todas válidas — atenção ao domínio: a verificação de manifestos de servidor exige `VerifyServer`/`ServerSchema`, não o `Verify` padrão de agente;
- backup manual pré-deploy concluído em `portal-20261221T121821Z.pgdump.age` (62.529 bytes);
- pacote `portal-artifacts-0.6.0.tar.gz` transferido com SHA-256 `ba2a3d039b27e5d3f2a5144503d28db6fb17ed39b7b3198cdfbec281fcd0541a`, conferido na VPS; catálogo anterior em `artifacts-backup-pre-0.6.0-20261221T121841Z`; os seis arquivos instalados no lugar com `root:10001`/`0640`, manifesto candidato validado em staging pelo `verify_artifacts.py` (6/6 íntegros — montagem por symlink do `files/` real com o manifesto candidato, pois o script espera diretório-base) e ativação por rename atômico com revalidação do catálogo ativo íntegro; leitura confirmada de dentro do container `portal-api`;
- pacote fonte do commit `0429348` transferido com SHA-256 `6cce77e418bea0da9e6460513d183f94167c3f183b060e4b1244bc9e63b63534`, conferido na VPS; árvore anterior em `anducore-dmc-backup-pre-0.6.0-20261221T121948Z` e configuração em `config-backup-pre-0.6.0-20261221T121948Z.tar.gz`; entre 0.5.0→0.6.0 nenhuma mudança em `infra/`+`packaging/` (verificado por `git diff --stat`), compose/Caddyfile corretos por construção;
- `.env` atualizado para `PORTAL_VERSION=0.6.0`; imagens x86_64 0.6.0 de `portal-api` e `portal-web` construídas nativamente na VPS com `docker compose build portal-api caddy` e containers recriados saudáveis;
- validação externa: health responde `{"status":"ok","version":"0.6.0"}`; raiz 200 com `Cache-Control: no-cache`; bundle `/assets/index--XU72vNE.js` contém a entrada pública 0.6.0 ("Controle remoto de mouse e teclado") e assets versionados com cache imutável; `/api/v1/downloads` e `/api/v1/server-updates/latest` exigem autenticação com HTTP 401 para anônimos;
- backup pós-recriação concluído; monitor reiniciado para rodada limpa reportando **15/15 verificações ok**; cache Docker removido com `docker builder prune -af` (1,62 GB), filesystem em 16%;
- validação machine-to-machine com credencial real **não exercitada nesta publicação**: o laboratório não possui mais nenhum servidor DMC instalado por MSI/licenciado (a frota de desenvolvimento migrou para processos dev no SURFACE11) — o caminho m2m está inalterado desde a validação de uso real da 0.5.0 e os artefatos/assinaturas foram verificados criptograficamente, mas a primeira autoatualização assistida de um servidor de cliente exercitará o fluxo em campo; recomenda-se acompanhar o primeiro ciclo.

### 6.12 Configurar o servidor DMC para usar o portal

No servidor DMC, configure preferencialmente o endereço HTTPS operacional:

```json
"license_portal_url": "https://portal.anducore.com",
"license_public_key": "conteúdo-de-license-signing-public-key"
```

Em laboratório isolado sem DNS/HTTPS, substitua a URL pelo endereço HTTP real da VM. Em seguida reinicie o serviço do servidor DMC e siga o fluxo de criação de conta, MFA, código de ativação e ativação descrito abaixo.

## 7. Endpoints implementados

API base: `/api/v1`.

Públicos ou de servidor self-hosted:

- `GET /health` — saúde do serviço;
- `GET /licensing/public-key` — chave pública Ed25519, `kid`, emissor e audience;
- `POST /installations/activate` — ativação de instalação por código, chave pública e prova de posse; repetição pela mesma identidade é tratada como recuperação/reativação com rotação da credencial;
- `POST /licenses/renew` — renovação por `Authorization: Bearer <installation_credential>`;
- `GET /billing/checkout-config` — configuração pública mínima da página `/checkout`, incluindo somente o token client-side público;
- `POST /billing/webhooks/paddle` — destino operacional das notificações Paddle, verificado por HMAC e idempotente;
- `GET /contracts/{contract}` — índice público do contrato versionado (hoje apenas `eula`): versão vigente, histórico imutável e URL imutável de cada versão no portal-web (`#/contrato/v/{versão}`); a fonte de verdade é `contracts/legal/` embutida no binário;
- `GET /contracts/{contract}/versions/{version}?lang=` — documento contratual completo e imutável da versão (`draft`/`current`/`superseded`), servido para a página `#/contrato` e para links referenciados por instaladores/avisos de atualização.

Conta e sessão:

- `POST /accounts/signup` — cria conta comercial e emite e-mail de confirmação;
- `POST /accounts/email-verifications/confirm` — confirma e-mail por token de uso único;
- `POST /accounts/password-resets` — solicita recuperação de senha sem revelar se o e-mail existe;
- `POST /accounts/password-resets/confirm` — redefine senha, consome o token e invalida sessões antigas e navegadores confiáveis;
- `POST /auth/login` — autentica por e-mail/senha e TOTP quando habilitado; o campo `trust_browser: true` junto a um TOTP válido emite o cookie `portal_trusted_browser` (HttpOnly, 30 dias, tabela `trusted_browsers`), que dispensa o TOTP nos próximos logins daquele dispositivo;
- `POST /auth/logout` — encerra sessão;
- `GET /auth/session` — consulta sessão;
- `POST /auth/mfa/setup/start` — inicia configuração TOTP;
- `POST /auth/mfa/setup/verify` — confirma e habilita TOTP;
- `POST /auth/mfa/verify` — marca sessão existente como verificada por MFA;
- `POST /auth/email-verifications` — reenvia a confirmação da conta autenticada, invalidando tokens anteriores;
- `GET /accounts/me` — dados da conta autenticada;
- `PUT /accounts/me/language` — atualiza o idioma preferido da conta (pt-BR/en), que orienta interface e e-mails;
- `GET /accounts/me/export` — baixa ZIP de JSONs com os dados da conta (perfil, instalações, pedidos, assinaturas, concessões, códigos e auditoria);
- `POST /accounts/me/deletion` — encerramento irreversível da conta: exige o e-mail da conta como confirmação e novo TOTP; cancela renovações no provedor, revoga sessões e navegadores confiáveis e anonimiza imediatamente, com retenção de 1 ano dos registros fiscais/operacionais até o purge pelo job de manutenção;
- `POST /accounts/me/trusted-browsers/revoke` — esquece todos os navegadores confiáveis da conta e limpa o cookie deste dispositivo, voltando a exigir TOTP no próximo login;
- `POST /support/requests` — formulário público/autenticado de Bug Report / Feature Request / chave beta: cria ticket persistido (`tkt_*` com número público sequencial) e notifica o suporte por e-mail, com honeypot e rate limit;
- `POST /support/attachments` — upload de imagem do composer de tickets (PNG/JPEG/WebP/GIF, ≤3 MB, ≤4 por mensagem), autenticado por cookie de cliente ou de usuário interno;
- `GET /support/attachments/{attachmentID}` — serve a imagem com checagem de titularidade (dono do ticket ou equipe interna);
- `POST /support/tickets` — abre chamado autenticado a partir de `#/conta/suporte` (type/summary/message/anexos);
- `GET /support/tickets` — lista os chamados da conta, mais recentes primeiro;
- `GET /support/tickets/{ticketID}` — detalha o chamado e a conversa; mensagens e imagens `internal_only` nunca são devolvidas aqui;
- `POST /support/tickets/{ticketID}/messages` — resposta do cliente: reabre ticket resolvido e move `waiting_customer`→`waiting_support`;
- `POST /support/tickets/{ticketID}/close` — o cliente encerra o próprio chamado.

Administração interna, com cookie `portal_internal_session` independente:

- `POST /admin/auth/login` — autentica usuário interno por e-mail/senha e exige TOTP quando já habilitado;
- `POST /admin/auth/logout` — encerra a sessão administrativa;
- `GET /admin/auth/session` — consulta usuário, papel, estado MFA e expiração da sessão administrativa;
- `POST /admin/auth/mfa/setup/start` — inicia ou recupera a configuração pendente de TOTP interno;
- `POST /admin/auth/mfa/setup/verify` — confirma o segredo e marca a sessão inicial como verificada;
- `POST /admin/auth/mfa/verify` — marca uma sessão administrativa existente como verificada por MFA;
- `GET /admin/accounts?query=` — pesquisa até 25 contas por e-mail, nome ou ID, incluindo contagem de instalações;
- `GET /admin/accounts/{accountID}` — detalha conta, instalações, assinaturas, pedidos e auditoria relacionada;
- `GET /admin/installations?query=` — pesquisa até 25 instalações por nome, fingerprint, URL, IDs ou dados da conta proprietária;
- `GET /admin/installations/{installationID}` — detalha instalação, conta proprietária, licenças, billing e auditoria relacionada;
- `POST /admin/installations/{installationID}/revoke` — revoga instalação/licenças ativas somente para `operator`, exigindo confirmação `REVOGAR`, motivo e novo TOTP de step-up;
- `GET /admin/metrics` — métricas comerciais agregadas (contas, instalações, assinaturas, pedidos, receita 30d, concessões, exclusões pendentes e MRR estimado pelo catálogo);
- `GET /admin/abuse-signals` — triagem heurística de abuso por conta (past_due, rajadas de resgates/negações, múltiplas revogações, volume incomum de instalações);
- `GET/POST /admin/accounts/{accountID}/notes` — notas de suporte internas por conta (criação somente para `operator`);
- `GET /admin/webhooks?unprocessed=1` — fila de eventos Paddle pendentes ou falhos;
- `POST /admin/webhooks/{eventID}/reprocess` — reprocessamento idempotente de evento armazenado, somente `operator`, com motivo e novo TOTP de step-up;
- `GET/POST /admin/backup/status|run` — acompanhamento e disparo manual auditado do backup completo (step-up TOTP, arquivo-gatilho no volume `backup-status`);
- `GET/POST /admin/promo-keys`, `POST /admin/promo-keys/{keyID}/revoke` — geração/listagem/revogação de chaves promocionais (criação e revogação com step-up TOTP);
- `GET /admin/support/tickets?status=&priority=&query=` — fila de chamados com filtros (status open/in_progress/waiting_customer/waiting_support/resolved/closed, prioridade 1–5, busca por resumo/e-mail/número), até 200 itens ordenados por prioridade e atividade;
- `GET /admin/support/tickets/{ticketID}` — conversa completa incluindo notas internas `internal_only`, dados do solicitante e vínculo com a conta;
- `POST /admin/support/tickets/{ticketID}/messages` — resposta ao cliente (move para `waiting_customer` e dispara e-mail) ou nota interna (`internal_only:true`, sem e-mail); exige `operator`;
- `PATCH /admin/support/tickets/{ticketID}` — triagem: status, prioridade 1–5 e `assigned_to` (id de usuário interno, ou vazio para desatribuir); exige `operator`;
- `GET /admin/support/stats` — agregados da operação: total, ativos por status e por prioridade, abertos/encerrados em 30d, tempo médio de primeira resposta e idade do chamado ativo mais antigo.

Licenciamento autenticado:

- `POST /activation-codes` — cria código de ativação de instalação, somente depois da confirmação de e-mail;
- `GET /activation-codes` — lista metadados dos códigos da conta;
- `GET /installations` — lista instalações da conta e o resumo da licença mais recente, sem expor credencial ou hash de credencial;
- `POST /installations/{installationID}/revoke` — revoga instalação e licenças ativas depois de confirmação textual `REVOGAR` e código TOTP válido;
- `POST /installations/{installationID}/migrate` — revoga a instalação atual e retorna uma única vez um código de migração de uso único válido por uma hora, depois de confirmação textual `MIGRAR` e código TOTP válido.

Billing autenticado:

- `GET /billing/catalog` — catálogo interno de produtos, preços e disponibilidade do checkout;
- `GET /billing/overview` — capacidade gratuita/paga por instalação, assinaturas e pedidos recentes;
- `POST /billing/checkouts` — cria pedido e transação Paddle para uma instalação ativa da conta, exigindo e-mail confirmado;
- `POST /billing/subscriptions/{subscriptionID}/cancel` — agenda o cancelamento da renovação para o fim do ciclo após novo TOTP;
- `POST /billing/subscriptions/{subscriptionID}/change` — altera produto/ciclo/quantidade com novo TOTP: upgrades/aumentos cobrados imediatamente com `prorated_immediately`; downgrades/reduções agendados localmente e aplicados pelo job de manutenção antes do fim do período pago;
- `POST /billing/subscriptions/{subscriptionID}/change/cancel` — desfaz a mudança agendada com novo TOTP;
- `GET /billing/payments` — histórico de cobranças concluídas consultado ao vivo no Paddle;
- `GET /billing/payments/{transactionID}/invoice` — URL PDF da fatura fiscal emitida pelo provedor;
- `POST /promo-keys/redeem` — resgate de chave promocional vinculada a uma instalação ativa da conta;
- `GET /promo-grants` — concessões promocionais ativas/expiradas/revogadas da conta.

Downloads autenticados:

- `GET /downloads` — lista metadados dos artefatos publicados, sem expor caminhos internos;
- `GET /downloads/{artifactID}/file` — baixa o artefato autenticado, retornando `Content-Disposition` e `X-Checksum-Sha256`.

Atualização machine-to-machine do servidor DMC:

- `GET /server-updates/latest?os=<os>&arch=<arch>` — informa a versão estável assinada mais recente do servidor para a plataforma, autenticada por `Authorization: Bearer <installation_credential>`; a resposta inclui `contract_version`/`contract_url` quando o artefato está vinculado a uma versão contratual do EULA;
- `GET /server-updates/artifacts/{artifactID}/download` — baixa o MSI de atualização do servidor com a mesma credencial machine-to-machine, sem exigir sessão interativa/MFA no navegador.

Esses endpoints não aceitam cookie de conta comercial. A credencial é a mesma usada na renovação de licença, conhecida apenas pela instalação ativada e verificada por hash no portal.

Requisições mutáveis baseadas em cookie precisam enviar:

```text
X-DMC-Requested-With: XMLHttpRequest
```

## 8. Fluxo ponta a ponta de desenvolvimento

Com interface web:

1. Inicie o portal-api com PostgreSQL e chave de licenciamento estável.
2. Execute `npm run dev:portal` ou abra a raiz servida pelo Caddy na implantação Docker.
3. Crie a conta comercial na tela **Criar conta**. Abra o link de confirmação enviado por e-mail; em laboratório com entrega `log`, copie o link dos logs do container `portal-api`.
4. Faça login, cadastre o QR Code/segredo TOTP no aplicativo autenticador e conclua a verificação MFA.
5. Em **Códigos**, gere um código de ativação e copie o valor exibido uma única vez.
6. No console administrativo do servidor DMC, abra **Licenciamento**, cole o código e ative a instalação.
7. Verifique no servidor estado `valid`, plano `free`, capacidade `5` e datas de emissão/expiração.
8. Use **Baixar licença atualizada** e confirme incremento de `license_version`.
9. Em **Instalações** no portal, confirme nome, fingerprint, versão do servidor, último contato, plano, limite e versão/status da licença mais recente.
10. Aprove dispositivos até a capacidade e confirme que a aprovação excedente retorna `license_capacity_exceeded`.
11. Com Paddle sandbox configurado, em **Assinaturas** selecione instalação, produto, ciclo e quantidade; crie o checkout, conclua o pagamento de teste em `/checkout`, aguarde os webhooks e confirme assinatura ativa, pedido concluído e e-mail de ativação.
12. Use **Baixar licença atualizada** no servidor DMC e confirme que o `device_limit` passou a somar franquia gratuita e capacidade comercial. Sem renovação manual, a renovação automática continua ocorrendo no ciclo normal de até 24 horas.
13. Simule ou aguarde um evento `subscription.past_due` e confirme que a capacidade permanece durante a tolerância de até sete dias, mas deixa de entrar nos próximos tokens depois dela.
14. Cancele a renovação em **Assinaturas** com novo código MFA e confirme `cancel_at_period_end`; a capacidade deve permanecer somente até o fim do período já pago.
15. Para testar recuperação de senha, use **Esqueci minha senha**, abra o link recebido e confirme que as sessões antigas são invalidadas.
16. Para testar revogação, em **Instalações** escolha **Revogar**, digite `REVOGAR` e um código MFA válido; a renovação do servidor deve passar a falhar.
17. Para testar migração, escolha **Migrar instalação**, digite `MIGRAR` e um código MFA válido, copie o código de migração exibido uma única vez e use-o na página **Licenciamento** do servidor restaurado/novo. Se a restauração preservar a identidade criptográfica da instalação, o portal reativará essa identidade com nova credencial e próxima versão de licença; se for uma instalação nova, o código criará uma nova instalação ativa.
18. Em **Downloads**, confirme que os artefatos publicados aparecem com versão, tamanho, canal e SHA-256; baixe um MSI ou DEB, compare o hash e valide que usuários não autenticados recebem `401` no endpoint do arquivo.

O fluxo equivalente por API continua disponível para automação: `POST /accounts/signup`, login/MFA, `POST /activation-codes`, ativação no servidor e `GET /installations`.

Os testes automatizados cobrem o fluxo do portal com MFA e e-mail confirmado, confirmação de e-mail, recuperação de senha com invalidação de sessões e consumo único do token, rejeição de segunda instalação gratuita, código inválido, recuperação/idempotência da ativação da mesma instalação, revogação bloqueando renovação, migração reativando identidade restaurada com rotação de credencial, listagem autenticada de instalações/licenças, ativação/renovação no cliente do servidor DMC, tolerância de clock skew de dois minutos, verificação de assinatura, bloqueio de capacidade e envio SMTP autenticado com envelope/mensagem MIME corretos. Em billing, cobrem catálogo autenticado, criação de checkout, verificação HMAC do webhook, idempotência, rejeição de evento fora de ordem, capacidade somada no token renovado, tolerância `past_due`, fim da capacidade após período cancelado e cancelamento com TOTP. No painel interno, cobrem exigência de MFA, isolamento do cookie de cliente, pesquisa/detalhes, consulta permitida a `viewer`, bloqueio de revogação para `viewer`, revogação por `operator` com step-up, bloqueio da renovação posterior e atribuição da auditoria ao usuário interno. O build TypeScript/Vite do portal-web também é obrigatório.

## 9. Limitações conscientes deste marco

- A publicação de artefatos ainda é operacional/manual por manifesto e diretório montado, sem upload, revisão editorial ou administração de canal pela interface web. O fluxo atual copia um código gerado na conta comercial para o servidor. O fluxo primário definitivo de device authorization, no qual o servidor inicia a ativação e exibe código curto/URL de verificação, ainda será implementado em evolução do portal-web.
- O portal-web é operacionalmente mínimo e somente em português nesta etapa. A compra inicial, renovação automática pelo Paddle e cancelamento ao fim do ciclo já existem; não há upgrade/downgrade com proration, alteração de método de pagamento pela área do cliente, histórico completo de faturas, tratamento automatizado de reembolsos/chargebacks, alteração de e-mail, recuperação de MFA por suporte ou reconciliação de eventos de dispositivos. O painel administrativo interno mínimo já existe, mas ainda não possui gestão completa de usuários pela interface, reset self-service controlado de senha/MFA, pesquisa paginada, notas de suporte, reenvio de e-mails, reprocessamento de webhooks, ajustes comerciais ou métricas/antifraude agregados. Revogar uma instalação não cancela assinaturas automaticamente. A migração que preserva a identidade criptográfica mantém o vínculo; migração para identidade/instalação nova ainda não transfere assinaturas automaticamente.
- Não há KMS/HSM integrado neste esqueleto; arquivo/variável de ambiente são aceitos para desenvolvimento interno e no ambiente operacional controlado atual, mas KMS/HSM continua obrigatório antes de beta pública ou produção formal. No servidor DMC, a chave privada da instalação e a credencial de renovação também ainda aguardam proteção adicional em repouso.
- Rotação operacional de múltiplas chaves está prevista no núcleo de licenciamento, mas ainda não há administração de chaves no portal.
- Backups automatizados criptografados e monitoramento operacional com alertas estão implementados e validados (seções 6.11.1 e 6.11.2), com cópia externa diária por e-mail para a fase beta; a cópia definitiva por object storage (bucket/configuração rclone) será contratada quando o projeto entrar em produção formal ou quando o banco superar o limite de e-mail, o que ocorrer primeiro. Testes periódicos agendados de restauração e KMS/HSM ainda são etapas posteriores e requisitos antes de beta pública ou produção formal. O provisionamento reproduzível por Ansible está implementado e validado por convergência/idempotência na VPS real (seção 6.11.3), restando apenas o exercício opcional de reconstrução bare-metal em VPS descartável.
- A redução de capacidade passa a ser refletida nos próximos tokens emitidos, mas o estado de adequação/excesso de capacidade de sete dias descrito no modelo de licenciamento ainda não está implementado no servidor DMC; atualmente novas aprovações acima da capacidade são bloqueadas e dispositivos já administrados não são desativados automaticamente.
- Notificações de billing são enviadas de forma síncrona no processamento do webhook e não possuem fila persistente/reentrega própria; falhas são registradas em log, enquanto o Paddle reentrega apenas o evento de webhook conforme sua política.
- A operação real de cobrança depende de conta Paddle aprovada, domínio/payment link aprovado, price IDs corretos, segredos configurados e revisão jurídica/fiscal antes da abertura comercial ampla.
- Rate limiting, proteção avançada contra enumeração e controles antifraude comerciais ainda são etapas posteriores.
