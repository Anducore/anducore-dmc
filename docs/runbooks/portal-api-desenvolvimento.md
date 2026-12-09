# Runbook — desenvolvimento local do portal-api

Este runbook descreve como executar, testar e evoluir o primeiro esqueleto do portal comercial e serviço de licenciamento do Anducore DMC.

## 1. Escopo implementado neste marco

O `apps/portal-api/` já possui:

- contas comerciais com senha Argon2id;
- sessões em cookie HttpOnly e proteção CSRF por cabeçalho;
- MFA TOTP obrigatório para operações autenticadas de licenciamento;
- criação e listagem de códigos de ativação de instalações;
- endpoint público de ativação de servidores DMC;
- identidade criptográfica Ed25519 da instalação e prova de posse na ativação;
- concessão transacional da franquia gratuita de cinco dispositivos a uma única instalação ativa por conta, com consumo de código, criação da instalação e primeira licença confirmados ou revertidos juntos;
- emissão de licenças como JWS/JWT compactos Ed25519/EdDSA com validade técnica de sete dias;
- credencial secreta de instalação para renovação;
- renovação com incremento monotônico de `license_version`;
- publicação da chave pública de verificação;
- persistência PostgreSQL com migrações embutidas;
- auditoria comercial inicial;
- contrato em `contracts/openapi/portal-api-v1.yaml`.

A interface web do portal (`apps/portal-web/`) ainda não foi implementada. Neste marco, as chamadas autenticadas podem ser exercitadas por testes automatizados, `curl` ou outro cliente HTTP.

## 2. Pré-requisitos

- Go 1.27 ou superior;
- PostgreSQL 16 ou superior acessível localmente;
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

A saída contém:

- `private_key_base64url`: configure somente no portal, preferencialmente por variável de ambiente, gerenciador de segredos ou arquivo com permissão restrita;
- `public_key_base64url`: configure no servidor DMC para verificação dos tokens.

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
- `license_signing_private_key_file`: alternativa por arquivo protegido.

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

## 6. Endpoints implementados

API base: `/api/v1`.

Públicos ou de servidor self-hosted:

- `GET /health` — saúde do serviço;
- `GET /licensing/public-key` — chave pública Ed25519, `kid`, emissor e audience;
- `POST /installations/activate` — ativação de instalação por código, chave pública e prova de posse;
- `POST /licenses/renew` — renovação por `Authorization: Bearer <installation_credential>`.

Conta e sessão:

- `POST /accounts/signup` — cria conta comercial;
- `POST /auth/login` — autentica por e-mail/senha e TOTP quando habilitado;
- `POST /auth/logout` — encerra sessão;
- `GET /auth/session` — consulta sessão;
- `POST /auth/mfa/setup/start` — inicia configuração TOTP;
- `POST /auth/mfa/setup/verify` — confirma e habilita TOTP;
- `POST /auth/mfa/verify` — marca sessão existente como verificada por MFA;
- `GET /accounts/me` — dados da conta autenticada.

Licenciamento autenticado:

- `POST /activation-codes` — cria código de ativação de instalação;
- `GET /activation-codes` — lista metadados dos códigos da conta.

Requisições mutáveis baseadas em cookie precisam enviar:

```text
X-DMC-Requested-With: XMLHttpRequest
```

## 7. Fluxo ponta a ponta de desenvolvimento

1. Inicie o portal-api com PostgreSQL e chave de licenciamento estável.
2. Obtenha `public_key_base64url` da chave configurada e coloque-a em `license_public_key` do servidor DMC ou em `DMC_LICENSE_PUBLIC_KEY`.
3. Crie uma conta comercial em `POST /api/v1/accounts/signup`.
4. Faça login, configure MFA e conclua a verificação da sessão.
5. Crie um código em `POST /api/v1/activation-codes` e copie o valor retornado uma única vez.
6. No console administrativo do servidor DMC, abra **Licenciamento**, cole o código e ative a instalação.
7. Verifique estado `valid`, plano `free`, capacidade `5`, versão `1` e datas de emissão/expiração.
8. Use **Renovar agora** e confirme incremento de `license_version`.
9. Aprove dispositivos até a capacidade e confirme que a aprovação excedente retorna `license_capacity_exceeded`.

Os testes automatizados cobrem o fluxo do portal com MFA, rejeição de segunda instalação gratuita, código inválido, ativação/renovação no cliente do servidor DMC, verificação de assinatura e bloqueio de capacidade.

## 8. Limitações conscientes deste marco

- O fluxo atual copia um código gerado na conta comercial para o servidor. O fluxo primário definitivo de device authorization, no qual o servidor inicia a ativação e exibe código curto/URL de verificação, ainda será implementado junto do portal-web.
- Não há portal-web, pagamentos, planos comerciais, upgrade/downgrade, revogação manual, migração assistida, e-mails, painel administrativo interno ou reconciliação de eventos de dispositivos.
- Não há KMS/HSM integrado neste esqueleto; arquivo/variável de ambiente são aceitos apenas para desenvolvimento interno. No servidor DMC, a chave privada da instalação e a credencial de renovação também ainda aguardam proteção adicional em repouso.
- Rotação operacional de múltiplas chaves está prevista no núcleo de licenciamento, mas ainda não há administração de chaves no portal.
- Rate limiting, proteção avançada contra enumeração e controles antifraude comerciais ainda são etapas posteriores.
