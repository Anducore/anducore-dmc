# Runbook — desenvolvimento e implantação laboratorial do portal

Este runbook descreve como executar, testar, implantar em laboratório e evoluir o portal comercial mínimo e o serviço de licenciamento do Anducore DMC.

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
- publicação da chave pública de verificação;
- persistência PostgreSQL com migrações embutidas;
- catálogo autenticado de artefatos de produto com validação de manifesto, tamanho e SHA-256 antes da disponibilização;
- download autenticado de instaladores publicados operacionalmente, com auditoria da solicitação;
- auditoria comercial inicial;
- contrato em `contracts/openapi/portal-api-v1.yaml`;
- artefatos mínimos de implantação Linux/Docker em `infra/portal/docker/`.

A interface web do portal (`apps/portal-web/`) foi reestruturada como vitrine comercial e área do cliente. O site público possui homepage, segurança/LGPD, evolução do produto, suporte, sobre nós, central de ajuda e planos/preços em tema ciano/branco. A área autenticada mantém cadastro, login/logout, configuração/verificação de MFA TOTP, confirmação de e-mail, solicitação/confirmação de recuperação de senha, visão geral da conta, emissão e listagem de códigos de ativação, listagem de instalações/licenças, ações confirmadas de revogação/migração e downloads autenticados de artefatos publicados. Ela possui seleção de aparência claro/escuro/sistema. Pagamentos, upload/administração de artefatos pela interface, abertura de chamados, alteração de e-mail, recuperação de MFA por suporte e administração comercial continuam fora deste marco.

Estrutura de rotas implementada:

- públicas: `#/`, `#/seguranca`, `#/evolucao`, `#/suporte`, `#/sobre`, `#/ajuda` e `#/planos`;
- autenticação: `#/entrar`, `#/criar-conta`, `#/solicitar-recuperacao`, `#/recuperar-senha` e `#/confirmar-email`;
- conta autenticada: `#/conta`, `#/conta/codigos`, `#/conta/instalacoes` e `#/conta/downloads`;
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
- a chave pública em base64url deve ser configurada no servidor DMC para verificação dos tokens.

Nunca commite chaves privadas reais no repositório.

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
- `artifacts_dir`: diretório contendo `manifest.json` e `files/` dos artefatos publicados para download.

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

## 6. Implantação mínima em VM Ubuntu/Docker

Os artefatos em `infra/portal/docker/` formam a implantação mínima de laboratório, já na topologia prevista para a fase física inicial:

- `apps/portal-api/Dockerfile` — imagem multiestágio do `portal-api`, compilada em Go e executada como usuário não-root;
- `infra/portal/docker/docker-compose.yml` — PostgreSQL 16 persistente, `portal-api` e imagem Caddy/portal-web;
- `infra/portal/docker/Caddy.Dockerfile` — build multiestágio do portal-web React/Vite, copiado como arquivos estáticos para a imagem Caddy;
- `infra/portal/docker/Caddyfile` — reverse proxy de `/api/*` para o portal-api e hospedagem da SPA com fallback para `index.html`, cache imutável de assets e HTML sem cache; o endereço vem de `PORTAL_SITE_ADDRESS`, usando `:80` em laboratório HTTP ou o domínio público para HTTPS automático;
- `infra/portal/docker/.env.example` — modelo de configuração operacional;
- `infra/portal/docker/anducore-portal.service` — unidade systemd para iniciar a stack com a VM.

Esta implantação ainda é de laboratório. Ela usa chave privada em arquivo protegido e HTTP interno; KMS/HSM, HTTPS definitivo, backups automatizados, monitoramento e Ansible continuam pendentes. Na fase de laboratório doméstico, a decisão operacional é manter o portal em HTTP com `PORTAL_SITE_ADDRESS=:80` e cookies não seguros, sem contratar servidor em nuvem. Para testes externos controlados, pode-se encaminhar uma porta não padrão do roteador — por exemplo TCP `8081` — para a porta interna `80` da VM e usar `http://portal.anducore.com:8081` como URL pública temporária. Essa configuração continua sendo exclusivamente laboratorial: o tráfego não é criptografado, portanto use somente contas e dados de teste e evite credenciais reais. HTTPS, cookies seguros e URL pública `https://` passam a ser requisitos obrigatórios quando o portal for implantado em servidor de nuvem/produção com entrada pública realmente alcançável.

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

Crie os diretórios e copie o repositório. Se o GitHub estiver configurado na VM, o repositório pode ser clonado diretamente; caso contrário, copie o checkout por `scp`/outro meio controlado:

```bash
sudo mkdir -p /opt/anducore-dmc /opt/anducore-portal/secrets
sudo chown -R "$USER:$USER" /opt/anducore-dmc
sudo chown -R root:root /opt/anducore-portal
sudo chmod 750 /opt/anducore-portal
sudo chmod 700 /opt/anducore-portal/secrets
# git clone git@github.com:Superard/anducore-dmc.git /opt/anducore-dmc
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

Leia somente a chave pública para configurar o servidor DMC:

```bash
sudo cat /opt/anducore-portal/secrets/license-signing-public-key
```

### 6.4 Configurar o `.env`

Edite `/opt/anducore-portal/.env`. Para uma VM com IP `192.168.0.50`, o mínimo a ajustar normalmente será:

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

Para o laboratório externo controlado validado nesta fase, o roteador encaminha TCP externo `8081` para TCP `80` da VM e o `.env` usa a porta externa somente na URL pública/issuer, sem alterar o mapeamento interno do Caddy:

```dotenv
PORTAL_SITE_ADDRESS=:80
PORTAL_PUBLIC_URL=http://portal.anducore.com:8081
PORTAL_ISSUER=http://portal.anducore.com:8081
PORTAL_SECURE_COOKIES=false
```

Antes de usar esse modo, valide o endereço a partir de pontos externos independentes. Como todo o tráfego é HTTP, restrinja o uso a contas/dados de teste.

Se depois houver nome DNS e HTTPS, ajuste `PORTAL_SITE_ADDRESS` para o domínio sem esquema e configure `PORTAL_PUBLIC_URL`, `PORTAL_ISSUER` e `PORTAL_SECURE_COOKIES=true` de forma consistente. Antes de ativar esse modo, valide a partir de um ponto externo que as portas 80/443 realmente alcançam o servidor; acesso pela mesma rede local pode funcionar por NAT loopback mesmo quando a Internet não consegue entrar, impedindo o desafio ACME/Let's Encrypt. Em laboratório controlado, `PORTAL_EMAIL_DELIVERY=log` faz o portal escrever o conteúdo completo dos e-mails — inclusive links com tokens de confirmação/recuperação — nos logs do container; não use esse modo fora de ambiente controlado. Para operação real, use `PORTAL_EMAIL_DELIVERY=postmark` e coloque o Server Token em arquivo protegido indicado por `PORTAL_POSTMARK_SERVER_TOKEN_HOST_FILE`, preferencialmente `root:10001` com modo `640`, assim como a chave de licenciamento.

### 6.5 Configurar entrega real de e-mails

O modo `smtp` permite testar entrega real de confirmação de e-mail e recuperação de senha com Gmail, Brevo, Outlook ou outro provedor SMTP compatível. Ele é adequado para laboratório; para produção, a recomendação permanece um serviço transacional dedicado — por exemplo Postmark — com domínio autenticado, SPF/DKIM, monitoramento de entregabilidade e segredo gerenciado.

Exemplo típico com Gmail:

```dotenv
PORTAL_EMAIL_DELIVERY=smtp
PORTAL_EMAIL_FROM=Anducore DMC <seu-usuario@gmail.com>
PORTAL_SMTP_HOST=smtp.gmail.com
PORTAL_SMTP_PORT=587
PORTAL_SMTP_USERNAME=seu-usuario@gmail.com
PORTAL_SMTP_TLS_MODE=starttls
PORTAL_SMTP_PASSWORD_HOST_FILE=/opt/anducore-portal/secrets/smtp-password
```

No Gmail, use uma **senha de aplicativo** gerada em uma conta com verificação em duas etapas. Não use a senha principal da conta. Outros provedores podem exigir usuário diferente do endereço remetente ou validação prévia do remetente; siga as instruções do provedor. `smtp_tls_mode=none` deve ser usado somente com relay local confiável, nunca para atravessar a Internet sem TLS.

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

Solicite uma recuperação de senha ou crie uma conta descartável e confirme a entrega na caixa de entrada/spam do destinatário. Falhas de autenticação normalmente indicam senha de aplicativo incorreta, usuário incompleto ou provedor exigindo configuração adicional. O portal não registra a senha nem o corpo do e-mail quando usa `smtp`; use o modo `log` somente quando quiser inspecionar tokens em laboratório controlado.

### 6.6 Publicar artefatos de download

Os instaladores não são commitados no Git nem copiados para a imagem. Eles devem ser exportados para um diretório operacional montado somente leitura pelo `portal-api`. Na estação Windows que gerou os MSIs, use:

```powershell
powershell -ExecutionPolicy Bypass -File tools/release/export-portal-artifacts.ps1 -Version 0.1.20
```

Sem `-OutputRoot`, o script gera `dist/portal-artifacts/` com:

```text
manifest.json
files/<artifact-id>.msi
```

O manifesto contém produto, versão, sistema operacional, arquitetura, canal, nome original, tamanho, SHA-256 e caminho relativo interno. Copie o diretório completo para a VM e instale-o como `/opt/anducore-portal/artifacts` com propriedade root e leitura pelo grupo/usuário do container; como o volume é montado somente leitura, o portal não altera esse conteúdo em tempo de execução. Exemplo operacional:

```bash
sudo rm -rf /opt/anducore-portal/artifacts.new
sudo mkdir -p /opt/anducore-portal/artifacts.new
sudo cp -a /tmp/portal-artifacts/. /opt/anducore-portal/artifacts.new/
sudo chown -R root:root /opt/anducore-portal/artifacts.new
sudo chmod 755 /opt/anducore-portal/artifacts.new /opt/anducore-portal/artifacts.new/files
sudo chmod 644 /opt/anducore-portal/artifacts.new/manifest.json /opt/anducore-portal/artifacts.new/files/*
if [ -d /opt/anducore-portal/artifacts ]; then sudo mv /opt/anducore-portal/artifacts /opt/anducore-portal/artifacts.old; fi
sudo mv /opt/anducore-portal/artifacts.new /opt/anducore-portal/artifacts
```

Em seguida reinicie ou recrie o `portal-api` se o diretório ainda não estiver montado. Na primeira leitura do catálogo, o portal valida presença, tamanho e SHA-256 dos arquivos; se o manifesto estiver inválido ou um artefato divergir, o catálogo inteiro retorna `artifact_catalog_unavailable` em vez de distribuir arquivo suspeito.

### 6.7 Iniciar e verificar a stack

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

### 6.8 Inicialização automática com systemd

Depois de validar o `docker compose` manualmente:

```bash
sudo cp /opt/anducore-dmc/infra/portal/docker/anducore-portal.service /etc/systemd/system/anducore-portal.service
sudo systemctl daemon-reload
sudo systemctl enable --now anducore-portal.service
sudo systemctl status anducore-portal.service
```

A unidade assume `WorkingDirectory=/opt/anducore-portal`. Se outro diretório operacional for usado, ajuste a unidade antes de habilitá-la.

### 6.9 Atualizações e operação

Para atualizar depois de alterar o código:

```bash
cd /opt/anducore-dmc
git pull   # ou copie o novo checkout
cd /opt/anducore-portal
sudo docker compose up -d --build
```

Se `docker-compose.yml`, `Caddyfile` ou a unidade systemd mudarem no repositório, copie novamente os artefatos alterados para `/opt/anducore-portal` ou `/etc/systemd/system` antes de reiniciar.

Logs:

```bash
sudo docker compose logs -f portal-api
sudo docker compose logs -f postgres
sudo docker compose logs -f caddy
```

O banco fica no volume Docker nomeado pelo projeto, normalmente `anducore-portal_postgres-data`. Backup automatizado ainda não faz parte desta implantação mínima; qualquer exportação manual deve ser protegida como dado sensível.

### 6.10 Configurar o servidor DMC para usar a VM

No servidor DMC, configure:

```json
"license_portal_url": "http://192.168.0.50",
"license_public_key": "conteúdo-de-license-signing-public-key"
```

Substitua o IP pelo endereço real da VM. Em seguida reinicie o serviço do servidor DMC e siga o fluxo de criação de conta, MFA, código de ativação e ativação descrito abaixo.

## 7. Endpoints implementados

API base: `/api/v1`.

Públicos ou de servidor self-hosted:

- `GET /health` — saúde do serviço;
- `GET /licensing/public-key` — chave pública Ed25519, `kid`, emissor e audience;
- `POST /installations/activate` — ativação de instalação por código, chave pública e prova de posse; repetição pela mesma identidade é tratada como recuperação/reativação com rotação da credencial;
- `POST /licenses/renew` — renovação por `Authorization: Bearer <installation_credential>`.

Conta e sessão:

- `POST /accounts/signup` — cria conta comercial e emite e-mail de confirmação;
- `POST /accounts/email-verifications/confirm` — confirma e-mail por token de uso único;
- `POST /accounts/password-resets` — solicita recuperação de senha sem revelar se o e-mail existe;
- `POST /accounts/password-resets/confirm` — redefine senha, consome o token e invalida sessões antigas;
- `POST /auth/login` — autentica por e-mail/senha e TOTP quando habilitado;
- `POST /auth/logout` — encerra sessão;
- `GET /auth/session` — consulta sessão;
- `POST /auth/mfa/setup/start` — inicia configuração TOTP;
- `POST /auth/mfa/setup/verify` — confirma e habilita TOTP;
- `POST /auth/mfa/verify` — marca sessão existente como verificada por MFA;
- `POST /auth/email-verifications` — reenvia a confirmação da conta autenticada, invalidando tokens anteriores;
- `GET /accounts/me` — dados da conta autenticada.

Licenciamento autenticado:

- `POST /activation-codes` — cria código de ativação de instalação, somente depois da confirmação de e-mail;
- `GET /activation-codes` — lista metadados dos códigos da conta;
- `GET /installations` — lista instalações da conta e o resumo da licença mais recente, sem expor credencial ou hash de credencial;
- `POST /installations/{installationID}/revoke` — revoga instalação e licenças ativas depois de confirmação textual `REVOGAR` e código TOTP válido;
- `POST /installations/{installationID}/migrate` — revoga a instalação atual e retorna uma única vez um código de migração de uso único válido por uma hora, depois de confirmação textual `MIGRAR` e código TOTP válido.

Downloads autenticados:

- `GET /downloads` — lista metadados dos artefatos publicados, sem expor caminhos internos;
- `GET /downloads/{artifactID}/file` — baixa o artefato autenticado, retornando `Content-Disposition` e `X-Checksum-Sha256`.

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
8. Use **Renovar agora** e confirme incremento de `license_version`.
9. Em **Instalações** no portal, confirme nome, fingerprint, versão do servidor, último contato, plano, limite e versão/status da licença mais recente.
10. Aprove dispositivos até a capacidade e confirme que a aprovação excedente retorna `license_capacity_exceeded`.
11. Para testar recuperação de senha, use **Esqueci minha senha**, abra o link recebido e confirme que as sessões antigas são invalidadas.
12. Para testar revogação, em **Instalações** escolha **Revogar**, digite `REVOGAR` e um código MFA válido; a renovação do servidor deve passar a falhar.
13. Para testar migração, escolha **Migrar instalação**, digite `MIGRAR` e um código MFA válido, copie o código de migração exibido uma única vez e use-o na página **Licenciamento** do servidor restaurado/novo. Se a restauração preservar a identidade criptográfica da instalação, o portal reativará essa identidade com nova credencial e próxima versão de licença; se for uma instalação nova, o código criará uma nova instalação ativa.
14. Em **Downloads**, confirme que os artefatos publicados aparecem com versão, tamanho, canal e SHA-256; baixe um MSI, compare o hash e valide que usuários não autenticados recebem `401` no endpoint do arquivo.

O fluxo equivalente por API continua disponível para automação: `POST /accounts/signup`, login/MFA, `POST /activation-codes`, ativação no servidor e `GET /installations`.

Os testes automatizados cobrem o fluxo do portal com MFA e e-mail confirmado, confirmação de e-mail, recuperação de senha com invalidação de sessões e consumo único do token, rejeição de segunda instalação gratuita, código inválido, recuperação/idempotência da ativação da mesma instalação, revogação bloqueando renovação, migração reativando identidade restaurada com rotação de credencial, listagem autenticada de instalações/licenças, ativação/renovação no cliente do servidor DMC, tolerância de clock skew de dois minutos, verificação de assinatura, bloqueio de capacidade e envio SMTP autenticado com envelope/mensagem MIME corretos. O build TypeScript/Vite do portal-web também é obrigatório.

## 9. Limitações conscientes deste marco

- A publicação de artefatos ainda é operacional/manual por manifesto e diretório montado, sem upload, revisão editorial ou administração de canal pela interface web. O fluxo atual copia um código gerado na conta comercial para o servidor. O fluxo primário definitivo de device authorization, no qual o servidor inicia a ativação e exibe código curto/URL de verificação, ainda será implementado em evolução do portal-web.
- O portal-web é operacionalmente mínimo e somente em português nesta etapa. Não há pagamentos, planos comerciais, upgrade/downgrade, alteração de e-mail, recuperação de MFA por suporte, painel administrativo interno ou reconciliação de eventos de dispositivos.
- Não há KMS/HSM integrado neste esqueleto; arquivo/variável de ambiente são aceitos apenas para desenvolvimento interno. No servidor DMC, a chave privada da instalação e a credencial de renovação também ainda aguardam proteção adicional em repouso.
- Rotação operacional de múltiplas chaves está prevista no núcleo de licenciamento, mas ainda não há administração de chaves no portal.
- Rate limiting, proteção avançada contra enumeração e controles antifraude comerciais ainda são etapas posteriores.
