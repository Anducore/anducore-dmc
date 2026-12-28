# Runbook — desenvolvimento local do servidor DMC

Este runbook descreve como executar, testar e evoluir o backend inicial do servidor DMC em ambiente de desenvolvimento.

## 1. Pré-requisitos

- Git;
- Go 1.27 ou superior;
- sqlc 1.31.1 para regenerar o acesso ao banco após alterar SQL;
- Node.js 22 ou superior e npm;
- .NET 8 Runtime ou SDK para gerar MSIs;
- `protoc` e `protoc-gen-go` para regenerar bindings Protocol Buffers;
- Windows PowerShell para usar `tools/dev.ps1`.

Instalação do sqlc como ferramenta Go:

```powershell
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
```

O script `tools/dev.ps1` tenta localizar `go` no PATH e em `C:\Program Files\Go\bin\go.exe`, e `sqlc` no PATH e em `%USERPROFILE%\go\bin\sqlc.exe`.

## 2. Comandos de desenvolvimento

Na raiz do repositório:

```powershell
.\tools\dev.ps1 fmt     # formata código Go
.\tools\dev.ps1 tidy    # organiza go.mod/go.sum
.\tools\dev.ps1 sqlc    # regenera internal/store/sqlcgen
.\tools\dev.ps1 vet     # executa go vet
.\tools\dev.ps1 test    # executa testes
.\tools\dev.ps1 build      # gera dist/dmc-server.exe e dist/dmc-agent.exe
.\tools\dev.ps1 check      # vet + test + build
.\tools\dev.ps1 installer  # gera MSIs Windows e DEBs Linux de servidor/agentes; versão opcional, ex.: installer 0.1.0
.\tools\dev.ps1 run        # executa o servidor com go run
```

Também é possível passar argumentos ao servidor:

```powershell
.\tools\dev.ps1 run -config apps/dmc-server/configs/dmc-server.example.json
```

Execução direta equivalente:

```powershell
go run ./apps/dmc-server/cmd/dmc-server -config apps/dmc-server/configs/dmc-server.example.json
```

Regeneração dos bindings Go depois de alterar `contracts/proto/dmc/agent/v1/agent.proto`:

```powershell
protoc --go_out=packages/protocol/gen/go --go_opt=paths=source_relative -I contracts/proto contracts/proto/dmc/agent/v1/agent.proto
```

Comandos da interface administrativa inicial:

```powershell
npm ci               # instala dependências conforme package-lock.json
npm run typecheck    # verifica TypeScript
npm run test:admin   # executa testes unitários de utilidades do admin-web
npm run build:admin  # gera build de produção em apps/admin-web/dist
npm run dev:admin    # executa Vite em http://127.0.0.1:5173
```

O Vite encaminha `/api` para `http://127.0.0.1:8080`, permitindo executar backend e frontend separadamente em desenvolvimento. A interface possui fluxo funcional de primeiro acesso, login, configuração/verificação MFA, logout, navegação responsiva, geração e gerenciamento de códigos de ativação (revogação e extensão de validade), aprovação/rejeição de dispositivos, página de licenciamento com ativação/status/capacidade/renovação manual, lista de dispositivos ordenável com abertura de cada dispositivo em nova guia, área de trabalho dedicada por dispositivo com guias internas persistentes para monitoramento, terminal, explorador de arquivos, captura estática da área de trabalho e comandos, página separada de auditoria e página de configurações com idioma e tema por usuário. O explorador de arquivos usa árvore hierárquica expansível de pastas à esquerda de cada painel e lista somente arquivos da pasta atual à direita; pastas são navegadas, selecionadas ou arrastadas pela árvore. Antes do login, o idioma inicial é detectado do navegador quando for inglês; após autenticação, a preferência persistida no servidor prevalece. Textos novos devem passar pelo mecanismo `t()` e receber entrada em `translations-en.ts`; a cobertura de tradução permanece progressiva nesta etapa.

Para instalação Windows com MSIs, upgrade e validação em laboratório, consulte também `docs/runbooks/instalacao-windows-lab.md`. Para instalação do servidor em Linux com DEB/systemd, consulte `docs/runbooks/instalacao-servidor-linux.md`.

Para testar manualmente em um banco descartável:

1. Execute o backend com `DMC_DATABASE_PATH` apontando para um arquivo temporário em `data/`;
2. Execute `npm run dev:admin`;
3. Abra `http://127.0.0.1:5173`;
4. Crie o administrador inicial;
5. Faça login;
6. Cadastre o QR code ou segredo manual no aplicativo autenticador;
7. Informe o código TOTP;
8. Verifique o dashboard e a auditoria;
9. Use `Sair` e faça login novamente, agora com senha e código MFA;
10. Para validar navegador confiável, marque **Confiar neste navegador por 30 dias** em um login com código MFA válido, saia e confirme que o próximo login naquele navegador exige usuário e senha, mas não MFA.

## 3. Configuração

Modelo em `apps/dmc-server/configs/dmc-server.example.json`:

- `http_address`: endereço de escuta HTTP;
- `database_path`: caminho do SQLite;
- `environment`: ambiente lógico;
- `public_url`: URL pública futura da instalação;
- `log_level`: `debug`, `info`, `warn` ou `error`;
- `secure_cookies`: deve ser `true` quando o servidor estiver atrás de HTTPS;
- `web_root`: diretório da interface web compilada;
- `update_root`: diretório contendo os pacotes e manifestos assinados de atualização de agentes. Se omitido, o servidor usa o diretório `updates` ao lado do executável, o que preserva upgrades MSI mesmo com configurações antigas;
- `license_portal_url`: URL base do portal comercial/serviço de licenciamento;
- `license_public_key`: chave pública Ed25519 em base64url usada para verificar tokens de licença emitidos pelo portal. Instaladores operacionais embutem a chave do portal de produção como fallback quando o campo está vazio; configure-o explicitamente em desenvolvimento/laboratório ou quando precisar substituir o fallback;
- `update_public_key`: chave pública Ed25519 em base64url usada para verificar os metadados assinados de autoatualização do servidor; instaladores de produção embutem a chave operacional;
- `email_delivery`: `disabled` (padrão seguro), `smtp` ou `log`. O modo `log` grava o conteúdo completo, inclusive link/token de recuperação, no log e só deve ser usado em laboratório controlado;
- `email_from`: remetente das mensagens transacionais;
- `smtp_host`, `smtp_port`, `smtp_username`, `smtp_password`/`smtp_password_file` e `smtp_tls_mode`: configuração SMTP. `smtp_tls_mode` aceita `starttls` (padrão), `tls` ou `none`; use `none` somente em laboratório isolado. Para produção, prefira `smtp_password_file` com permissão restrita em vez de senha no JSON principal.

Overrides por ambiente:

- `DMC_CONFIG`
- `DMC_HTTP_ADDRESS`
- `DMC_DATABASE_PATH`
- `DMC_ENVIRONMENT`
- `DMC_PUBLIC_URL`
- `DMC_LOG_LEVEL`
- `DMC_SECURE_COOKIES`
- `DMC_WEB_ROOT`
- `DMC_UPDATE_ROOT`
- `DMC_LICENSE_PORTAL_URL`
- `DMC_LICENSE_PUBLIC_KEY`
- `DMC_UPDATE_PUBLIC_KEY`
- `DMC_EMAIL_DELIVERY`
- `DMC_EMAIL_FROM`
- `DMC_SMTP_HOST`
- `DMC_SMTP_PORT`
- `DMC_SMTP_USERNAME`
- `DMC_SMTP_PASSWORD`
- `DMC_SMTP_PASSWORD_FILE`
- `DMC_SMTP_TLS_MODE`

O caminho padrão `data/dmc-server.db` é local e está ignorado pelo Git.

## 4. Fluxo funcional implementado

API base: `/api/v1`.

Endpoints iniciais:

Nos endpoints marcados como "restrito a administradores", o acesso é compartilhado pelos papéis `admin` e `manager` — o `manager` tem os mesmos poderes administrativos sobre dispositivos e a instalação, mas não administra usuários locais. As mutações de administração de usuários (`POST /users`, `PATCH /users/{id}`, `POST /users/{id}/password`, `POST /users/{id}/mfa/reset`) são exclusivas do papel `admin`; `GET /users` permanece disponível a `manager` em somente leitura para permitir a configuração de exceções por usuário.

- `GET /health` — saúde do servidor e do SQLite;
- `GET /bootstrap/status` — indica se o primeiro administrador precisa ser criado;
- `POST /bootstrap/admin` — cria o primeiro administrador;
- `POST /auth/login` — login local com senha e, quando aplicável, TOTP ou cookie válido de navegador confiável; pode emitir esse cookie por 30 dias quando `trust_browser` é enviado com um TOTP válido;
- `POST /auth/logout` — encerra a sessão;
- `GET /auth/session` — consulta a sessão atual;
- `POST /auth/mfa/setup/start` — inicia configuração TOTP;
- `POST /auth/mfa/setup/verify` — confirma TOTP e marca a sessão como verificada;
- `POST /auth/mfa/verify` — verifica uma sessão já existente usando o TOTP habilitado;
- `GET /users` — lista usuários locais, disponível a `admin` e `manager` (somente leitura);
- `POST /users` — cria usuário local `admin`/`manager`/`operator`/`viewer` com MFA pendente de configuração, restrito a administradores;
- `PATCH /users/{id}` — atualiza perfil, papel e ativação de usuário local, impedindo rebaixar/desativar a própria conta ou remover o último administrador ativo, restrito a administradores;
- `POST /users/{id}/password` — redefine senha de outro usuário e revoga suas sessões/navegadores confiáveis, restrito a administradores;
- `POST /users/{id}/mfa/reset` — remove o MFA de outro usuário e revoga suas sessões/navegadores confiáveis, restrito a administradores;
- `GET /users/me` — usuário autenticado;
- `PUT /users/me/profile` — atualiza nome de exibição e e-mail do usuário autenticado;
- `POST /users/me/password` — altera a senha mediante senha atual, preservando a sessão atual e revogando demais sessões/navegadores confiáveis;
- `GET /auth/password-reset/status` — indica se recuperação por e-mail está configurada;
- `POST /auth/password-reset/request` — cria token de recuperação hash SHA-256, uso único, expiração de 30 minutos e resposta genérica anti-enumeração;
- `POST /auth/password-reset/confirm` — redefine senha e revoga todas as sessões/navegadores confiáveis do usuário;
- `GET /users/me/preferences` — preferências de interface do usuário autenticado;
- `PUT /users/me/preferences` — salva idioma e tema de interface do usuário autenticado;
- `GET /license` — estado operacional, capacidade e datas da licença da instalação, restrito a administradores;
- `POST /license/activate` — ativa a instalação no portal comercial usando código de ativação e prova de posse da identidade Ed25519 local, restrito a administradores;
- `POST /license/renew` — renova manualmente o token de licença junto ao portal, restrito a administradores;
- `GET /server-update` — estado da autoatualização do servidor e versão disponível, restrito a administradores;
- `POST /server-update/check` — verifica imediatamente no portal comercial se há atualização assinada do servidor, restrito a administradores;
- `POST /server-update/apply` — confirma e inicia a atualização do servidor para a versão disponível informada, restrito a administradores; quando a atualização carrega `contract_version` diferente do aceito pela instalação, o corpo deve repetir `contract_version` (aceite confirmado no aviso contratual do console, persistido e auditado em `server.contract_version_accepted`);
- `GET /server-settings` — configurações gerais da instalação, restrito a administradores;
- `PUT /server-settings` — salva configurações gerais da instalação, incluindo atualização automática de agentes e política global de indicação/consentimento local para terminal/comandos/captura de área de trabalho, restrito a administradores;
- `GET /devices` — lista dispositivos, incluindo o último usuário interativo conhecido quando reportado pelo agente e resumos `id`/`name` dos grupos manuais associados;
- `GET /devices/{id}` — detalhes do dispositivo, inventário atual, métrica mais recente, histórico curto de métricas, retrato mais recente de usuários/sessões e grupos associados; linhas de comando de programas de inicialização são omitidas para `operator`/`viewer`;
- `GET /device-groups` — lista grupos manuais de dispositivos, contagens e identificadores de membros, disponível a todos os usuários autenticados;
- `GET /device-groups/{id}` — consulta um grupo e seus membros, disponível a todos os usuários autenticados;
- `POST /device-groups` — cria grupo com nome único sem distinção de maiúsculas/minúsculas e descrição opcional, restrito a administradores;
- `PATCH /device-groups/{id}` — atualiza nome e/ou descrição do grupo, restrito a administradores;
- `DELETE /device-groups/{id}` — exclui o grupo e suas associações sem remover dispositivos, removendo exceções de arquivos/terminal/comandos/área de trabalho vinculadas por integridade referencial e auditando suas contagens; restrito a administradores;
- `PUT /device-groups/{id}/members` — substitui atomicamente o conjunto de membros por até mil identificadores de dispositivos existentes, restrito a administradores;
- `GET /devices/{id}/notes` — lista anotações operacionais do dispositivo persistidas no servidor, disponível a todos os usuários autenticados;
- `POST /devices/{id}/notes` — cria anotação com conteúdo de até 4000 caracteres Unicode, restrito a administradores e operadores;
- `PATCH /devices/{id}/notes/{noteId}` — atualiza anotação; administradores podem alterar qualquer registro e operadores somente os próprios;
- `DELETE /devices/{id}/notes/{noteId}` — exclui anotação com a mesma regra de propriedade da atualização;
- `POST /enrollment-codes` — cria código de ativação com validade e limite de usos configuráveis, restrito a administradores;
- `GET /enrollment-codes` — lista códigos de ativação com uso, validade, revogação e indicador `revealable`, sem expor código em claro nem hash, restrito a administradores;
- `DELETE /enrollment-codes/{id}` — revoga um código de ativação, tornando-o inutilizável para novos autorregistros, restrito a administradores;
- `POST /enrollment-codes/{id}/extend` — estende a validade de um código a partir do momento da solicitação (5 minutos a 7 dias), restrito a administradores;
- `POST /enrollment-codes/{id}/reveal` — exibe um código válido criado com cópia reversível cifrada, exigindo senha atual, MFA quando habilitado e registrando tentativa/exibição em auditoria; códigos antigos continuam irrecuperáveis;
- `POST /devices/{id}/approve` — aprova dispositivo pendente, restrito a administradores;
- `DELETE /devices/{id}` — remove/rejeita dispositivo, restrito a administradores;
- `POST /agents/enroll` — autorregistro público de agente por código de ativação;
- `GET /agents/connect` — canal persistente WebSocket/Protobuf do agente;
- `GET /agent-updates/current` — metadados dos pacotes de agentes distribuídos pelo servidor por plataforma/arquitetura, restrito a administradores;
- `GET /agent-downloads/{osType}/{arch}` — download autenticado e auditado dos pacotes MSI/DEB pela página local de implantação, restrito a administradores;
- `POST /agent-downloads/windows-installer-cmd` — gera CMD Windows pré-configurado com novo código de ativação, download local do MSI, verificação SHA-256 e chamada silenciosa do `msiexec`; a resposta é `no-store` e a geração é auditada;
- `GET /agent-updates/{osType}/{arch}/download` — download público dos pacotes MSI/DEB usados por agentes após comando autorizado; não é o endpoint administrativo usado pelo console;
- `POST /devices/{id}/update-agent` — solicita atualização remota imediata de agente Windows compatível, restrito a administradores;
- `GET /devices/{id}/terminal` — abre WebSocket de terminal interativo mediante autorização RBAC efetiva da permissão `terminal`, com aplicação da política de consentimento local;
- `POST /devices/{id}/commands` — executa comando remoto não interativo mediante autorização RBAC efetiva da permissão `command`, com aplicação da política de consentimento local;
- `GET/PUT/DELETE /devices/{id}/consent-policy` — consulta, grava ou remove a exceção de política de consentimento local do dispositivo, restrita a administradores e auditada, com herança da política do grupo/global quando ausente;
- `GET/PUT/DELETE /device-groups/{id}/consent-policy` — consulta, grava ou remove a exceção de política de consentimento local do grupo de dispositivos, restrita a administradores e auditada, prevalecendo sobre a política global para membros sem exceção própria;
- `GET /devices/{id}/commands/{commandId}` — consulta execução de comando criada pelo próprio usuário;
- `GET /devices/{id}/remote-access` — expõe ao usuário autenticado o acesso efetivo `terminal`/`command`/`desktop` no dispositivo, incluindo fonte/motivo da decisão;
- `GET /remote-access-grants` — lista concessões base de terminal/comandos/área de trabalho por dispositivo para `operator`, restrito a administradores;
- `GET /devices/{id}/remote-access-grants` — lista concessões base de terminal/comandos/área de trabalho do dispositivo, restrito a administradores;
- `PUT /devices/{id}/remote-access-grants` — cria concessão base `terminal`, `command` ou `desktop` somente para `operator`, restrito a administradores;
- `DELETE /remote-access-grants/{id}` — remove concessão base de terminal/comandos/área de trabalho, restrito a administradores;
- `GET /remote-access-overrides` — lista exceções de terminal/comandos/área de trabalho por usuário em grupos/dispositivos, restrito a administradores;
- `PUT /remote-access-overrides` — cria ou substitui exceção `deny`/`allow` para usuário `operator`, em escopo `device_group`/`device` e permissão `terminal`/`command`/`desktop`; viewer nunca obtém acesso efetivo mesmo se o papel mudar depois da criação da exceção, restrito a administradores;
- `DELETE /remote-access-overrides/{id}` — remove exceção de terminal/comandos/área de trabalho, restaurando a herança do nível inferior, restrito a administradores;
- `POST /devices/{id}/speed-tests` — inicia teste explícito e limitado de velocidade dispositivo–servidor em agente 0.2.13 ou superior, restrito a administradores;
- `GET /devices/{id}/speed-tests` — lista o histórico curto em memória dos testes de velocidade do dispositivo, restrito a administradores;
- `GET /devices/{id}/speed-tests/{testId}` — consulta fase, progresso e resultado de um teste de velocidade, restrito a administradores;
- `POST /devices/{id}/speed-tests/{testId}/cancel` — solicita cancelamento cooperativo de um teste de velocidade ativo, restrito a administradores;
- `POST /devices/{id}/startup-program-operations` — solicita habilitação/desabilitação reversível de uma entrada de inicialização presente no inventário atual de agente Windows/Linux 0.2.16 ou superior, restrito a administradores;
- `GET /devices/{id}/startup-program-operations/{operationId}` — consulta estado/resultado em memória de uma operação de inicialização por até dez minutos, restrito a administradores;
- `POST /devices/{id}/log-queries` — solicita consulta sob demanda de logs em agente Windows/Linux 0.2.18 ou superior, restrita a administradores;
- `GET /devices/{id}/log-queries` — lista execuções e resultados curtos de consultas de logs mantidos somente em memória por até dez minutos, restrito a administradores;
- `GET /devices/{id}/log-queries/{queryId}` — consulta estado e entradas sanitizadas de uma consulta de logs, restrito a administradores;
- `POST /devices/{id}/lock-operations` — solicita bloqueio/desbloqueio remoto básico em agente Windows/Linux 0.2.19 ou superior, restrito a administradores; desbloqueio Windows é rejeitado antes do envio;
- `GET /devices/{id}/lock-operations/{operationId}` — consulta estado/resultado em memória de uma operação de bloqueio/desbloqueio por até dez minutos, restrito a administradores;
- `POST /devices/{id}/desktop-captures` — solicita captura estática única da área de trabalho em agente Windows/Linux 0.2.26 ou superior, mediante autorização RBAC efetiva `desktop` e política de consentimento local;
- `GET /devices/{id}/desktop-captures` — lista capturas recentes em memória visíveis ao usuário, com administradores vendo todas as capturas retidas e demais usuários somente as próprias;
- `GET /devices/{id}/desktop-captures/{captureId}` — consulta estado/metadados de captura visível por até dois minutos;
- `GET /devices/{id}/desktop-captures/{captureId}/image` — baixa o JPEG temporário com cabeçalhos de não armazenamento, auditando cada acesso à imagem;
- `GET /devices/{id}/file-policy` — consulta a política de diretórios de leitura/escrita do dispositivo, retornando o padrão irrestrito quando não houver configuração persistida, restrito a administradores;
- `PUT /devices/{id}/file-policy` — cria ou substitui a política com modos `unrestricted`/`allowlist`/`denylist` e até 32 raízes absolutas por regra, restrito a administradores;
- `DELETE /devices/{id}/file-policy` — remove a configuração persistida e restaura o acesso irrestrito do módulo de arquivos, restrito a administradores;
- `GET /devices/{id}/file-access-grants` — lista concessões base de acesso a arquivos por papel/dispositivo, restrito a administradores;
- `POST /devices/{id}/file-access-grants` — cria concessão base `read`/`write` para `operator` ou `viewer`, com raízes vazias representando o dispositivo inteiro; escrita implica leitura e viewer não recebe escrita, restrito a administradores;
- `DELETE /file-access-grants/{id}` — remove concessão base de acesso a arquivos, restrito a administradores;
- `GET /file-access-overrides` — lista exceções de acesso a arquivos por usuário em grupos/dispositivos, restrito a administradores;
- `PUT /file-access-overrides` — cria ou substitui exceção `deny`/`read`/`write` para usuário `operator`/`viewer` em um grupo ou dispositivo individual, restrito a administradores;
- `DELETE /file-access-overrides/{id}` — remove exceção de acesso a arquivos, restaurando a herança do nível inferior, restrito a administradores;

- `GET /devices/{id}/files?path=...` — lista entradas de um diretório remoto em agente Windows/Linux 0.1.39 ou superior; administradores têm acesso direto, enquanto operator/viewer precisam de autorização RBAC de leitura aplicável ao dispositivo/caminho;
- `GET /devices/{id}/files/download?path=...` — baixa um arquivo regular do agente para o navegador através do servidor em chunks sequenciais verificados por SHA-256, sujeito à autorização RBAC de leitura para operator/viewer;
- `POST /devices/{id}/files/upload?path=...&size_bytes=...&overwrite=...` — envia corpo binário bruto do navegador para um arquivo regular no agente através do servidor, com escrita temporária e validação de tamanho/SHA-256 antes da promoção, sujeito à autorização RBAC de escrita para operator/viewer;
- `POST /devices/{id}/files/operations` — executa `mkdir`, `rename` ou `delete` em agente compatível, sujeito à autorização RBAC de escrita para operator/viewer; `delete` simples remove arquivo/link/diretório vazio, enquanto `delete` com `recursive=true` exige agente 0.2.4 ou superior, confirmação explícita na interface e auditoria do flag para remover árvores de diretório sem seguir symlinks;
- `POST /file-transfers` — enfileira persistentemente a cópia de um arquivo regular entre dois dispositivos aprovados com agentes 0.1.39 ou superior, mesmo que estejam offline no momento do pedido; operator/viewer precisam de autorização RBAC de leitura na origem e escrita no destino;
- `GET /file-transfers` — lista fila, execução e histórico durável de transferências persistidas no banco, com `limit` padrão 100 e máximo 500; administradores veem todas e operator/viewer somente as próprias;
- `GET /file-transfers/{id}` — consulta estado, etapa, progresso em bytes, erro e SHA-256 de uma transferência; operator/viewer só acessam trabalhos criados pelo próprio usuário;
- `DELETE /file-transfers/{id}` — cancela uma transferência enfileirada ou em execução; operator/viewer só cancelam trabalhos criados pelo próprio usuário;
- `POST /file-copy-jobs` — enfileira persistentemente a cópia recursiva de uma pasta entre dois dispositivos aprovados com agentes 0.1.39 ou superior, mesmo que estejam offline no momento do pedido; operator/viewer precisam de autorização RBAC de leitura na origem e escrita no destino;
- `GET /file-copy-jobs` — lista fila, execução e histórico durável de cópias recursivas com contadores agregados, `limit` padrão 100 e máximo 500; administradores veem todas e operator/viewer somente as próprias;
- `GET /file-copy-jobs/{id}` — consulta estado, estágio, erro e contadores agregados de uma cópia recursiva; operator/viewer só acessam trabalhos criados pelo próprio usuário;
- `DELETE /file-copy-jobs/{id}` — cancela uma cópia recursiva enfileirada ou em execução, incluindo expansões pendentes e transferências filhas ativas; operator/viewer só cancelam trabalhos criados pelo próprio usuário;
- `GET /file-delete-jobs` — lista fila, execução e histórico durável de exclusões recursivas com contadores de entradas; administradores veem todas e operator/viewer somente as próprias;
- `GET /file-delete-jobs/{id}` — consulta estado, estágio, erro, caminho atual e progresso de uma exclusão recursiva; operator/viewer só acessam trabalhos criados pelo próprio usuário;
- `DELETE /file-delete-jobs/{id}` — solicita cancelamento cooperativo de uma exclusão recursiva enfileirada ou em execução; operator/viewer só cancelam trabalhos criados pelo próprio usuário;
- `POST /backups/export` — exporta backup manual criptografado do SQLite e da configuração efetiva, restrito a administradores;
- `POST /backups/verify` — verifica senha, autenticidade, checksums e integridade SQLite de um arquivo `.dmcbackup`, restrito a administradores;
- `POST /backups/import` — importa e restaura um backup validado no banco do servidor após confirmação textual `RESTAURAR`, restrito a administradores;
- `GET /audit-events` — eventos de auditoria, restrito a administradores;
- `GET /remote-deployments/capabilities` — pacotes de implantação remota disponíveis no diretório de atualizações, restrito a administradores;
- `POST /remote-deployments/ssh-host-key-scan` — descobre sem autenticação o fingerprint SHA-256 da host key SSH de um host/porta para conferência humana e preenchimento do formulário, restrito a administradores;
- `POST /remote-deployments` — cria lote de instalação remota assistida de agentes com credenciais efêmeras; alvos Linux exigem fingerprint SHA-256 conferido pelo administrador e verificado por pinning estrito, restrito a administradores;
- `GET /remote-deployments` — lista lotes de implantação remota, restrito a administradores;
- `GET /remote-deployments/{id}` — detalha um lote com o progresso individual de cada alvo, restrito a administradores;
- `POST /remote-deployments/{id}/cancel` — cancela um lote em andamento, restrito a administradores; alvos não iniciados nunca executam e alvos em andamento são interrompidos na melhor oportunidade possível, com marcação otimista imediata e consolidação do estado final real ao desenrolar da operação;
- `POST /remote-deployments/{id}/retry` — cria um novo lote clonando somente os alvos sem sucesso (falha, interrupção ou cancelamento) de uma implantação concluída, restrito a administradores; reutiliza endereço do servidor, hosts, portas, usuários, métodos, protocolo e parâmetros TLS persistidos, exigindo os segredos novamente porque as credenciais de implantação são efêmeras; aceita filtro opcional `target_ids` e nunca repete alvos instalados com sucesso;
- `POST /remote-deployments/{id}/resume` — retoma manualmente no mesmo lote somente alvos reconciliados como `interrupted` após reinicialização do servidor, exigindo credenciais efêmeras novamente e preservando sucessos/falhas já conhecidos, restrito a administradores;
- `POST /server/restart` — reinicia o serviço do servidor DMC pelo gerenciador de serviços do sistema operacional, restrito a administradores; disponível somente quando o processo executa como serviço do Windows ou sob systemd no Linux (`Restart=always`).

O contrato HTTP correspondente está em `contracts/openapi/dmc-server-v1.yaml`.

### Grupos de dispositivos

Desde a versão 0.2.20, a migração `000021_device_groups.sql` cria `device_groups` e `device_group_memberships`. Os grupos são manuais e many-to-many. Desde a versão 0.2.21, eles são escopo estável das exceções RBAC de arquivos por grupo/técnico; sem uma exceção correspondente, a participação no grupo continua não alterando autorização. O nome é obrigatório, único sem distinção de maiúsculas/minúsculas e limitado a 80 caracteres Unicode; a descrição é opcional e limitada a 240 caracteres. Caracteres de controle/formato são rejeitados.

A página `#/grupos` do console permite que administradores criem/editem/excluam grupos e escolham o conjunto final de membros em uma única gravação. A substituição valida todos os dispositivos, remove duplicados, executa inclusões/remoções em transação e atualiza `updated_at` somente quando há mudança efetiva. A exclusão do grupo exige confirmação e remove associações e exceções vinculadas de arquivos/terminal/comandos/área de trabalho, preservando os dispositivos e auditando as contagens removidas. Operadores/visualizadores podem consultar grupos e membros, mas recebem `403` nas mutações.

A lista `#/dispositivos` exibe os grupos sob o nome do dispositivo, inclui os nomes na busca e oferece filtro por grupo específico ou por dispositivos sem grupo. Como a filtragem é do lado do cliente nesta etapa, ela segue o limite já existente da listagem de dispositivos. As operações gravam `device_group.created`, `device_group.updated`, `device_group.membership_updated` e `device_group.deleted` na auditoria.

### Exceções RBAC de arquivos

Desde a versão 0.2.21, a migração `000022_file_access_overrides.sql` cria exceções de acesso ao módulo de arquivos por usuário e escopo. `scope_type=device` representa exceção individual por computador e `scope_type=device_group` representa exceção herdada pelos membros atuais do grupo. O acesso pretendido pode ser `deny`, `read` ou `write`; escrita implica leitura. O alvo deve ser `operator` ou `viewer`, e viewer não pode receber nova exceção de escrita. Se o papel mudar posteriormente para viewer, uma escrita preexistente passa a operar efetivamente como leitura.

A precedência efetiva é: exceção por dispositivo individual, depois exceção por grupo, depois concessão base por papel/dispositivo/caminho. Quando vários grupos com exceções contiverem o mesmo dispositivo, a mais restritiva prevalece na ordem `deny` > `read` > `write`. Uma exceção aplicável decide o acesso ao módulo de arquivos no escopo inteiro, inclusive negando acesso que existiria pela política base; raízes/caminhos granulares existem apenas no nível base `file_access_grants`. As políticas de diretórios `device_file_policies` continuam sendo restrições independentes aplicadas depois do RBAC, inclusive para administradores.

A página `#/permissoes-arquivos`, visível somente a administradores, centraliza criação, substituição e remoção das exceções e exibe usuário, escopo, acesso efetivo/pretendido e precedência. As mutações gravam `device.file_access_override_created`, `device.file_access_override_updated` ou `device.file_access_override_deleted`; bloqueios de operações continuam em `device.file_access_denied` com a fonte da decisão. Trabalhos persistentes de transferência, cópia recursiva e exclusão recursiva são revalidados no despacho com o criador, portanto mudanças posteriores nas exceções também afetam itens ainda pendentes.

### RBAC granular de terminal, comandos e área de trabalho

Desde a versão 0.2.24, terminal interativo e execução de comandos usam autorização efetiva independente dos arquivos; desde a 0.2.26 a captura estática da área de trabalho usa a permissão independente `desktop` na mesma matriz. Administradores continuam irrestritos; o papel `operator` começa sem acesso e pode receber concessão base por dispositivo em `remote_access_grants` ou exceção por usuário em `remote_access_overrides`; `viewer` nunca recebe acesso efetivo a essas ações de controle nem à visualização remota potencialmente sensível da tela, mesmo que uma exceção `allow` exista para preservar a intenção caso o papel volte a ser operator. A precedência é exceção individual > exceção de grupo > concessão base. Em múltiplos grupos, a decisão mais restritiva vence (`deny` > `allow`). Exceções se movem dinamicamente conforme associações atuais de grupos e bloqueios são auditados como `device.remote_access_denied` com fonte/motivo. A página de permissões centraliza concessões/exceções de acesso remoto; `GET /devices/{id}/remote-access` informa ao próprio usuário se terminal/comando/área de trabalho estão disponíveis e por quê.

O bloqueio por RBAC ocorre antes do envio ao agente. Aberturas de terminal, comandos, capturas e visualização de área de trabalho passam pela política de consentimento local resolvida em três níveis — `disabled` não exibe nenhum aviso local, `notify` tenta aviso local sem bloquear e `consent` exige aprovação explícita de usuário interativo local dentro do timeout de 15 a 120 segundos. A precedência é dispositivo > grupo > global (`GET/PUT/DELETE /devices/{id}/consent-policy` desde a 0.2.28 e `/device-groups/{id}/consent-policy` desde a 0.8.4, ambos restritos a administradores e auditados); em dispositivos de vários grupos com política, vale o modo mais protetivo do usuário local e, em empate, o menor tempo limite definido. Desde a 0.8.4 o padrão de fábrica é `notify` — instalações que nunca gravaram a configuração passam a exibir indicação local; instalações que já haviam gravado `disabled` explicitamente permanecem silenciosas. Para impedir contorno silencioso, os modos `notify`/`consent` exigem agente 0.2.24 ou superior e agentes antigos retornam `409 local_consent_unsupported`; capturas exigem 0.2.26 pelo próprio recurso. Na direção oposta, a visualização de área de trabalho com política `disabled` exige agente 0.8.4 ou superior — versões anteriores sempre exibem a faixa persistente de sessão e são recusadas com `409 silent_desktop_unsupported` para não quebrar a promessa do modo silencioso; terminal, comandos e capturas em `disabled` seguem sem aviso em qualquer versão. Em `consent`, ausência de sessão gráfica, mecanismo indisponível, erro do helper, recusa ou timeout falham a operação fechada; o conteúdo do comando não é exibido localmente porque pode conter segredos. Em terminal e visualização, o agente tenta manter indicação visível durante a sessão quando suportado pela sessão/plataforma e o modo não for `disabled`. O agente Linux exibe diálogo nativo próprio via protocolo X11 (funcionando também em Wayland por Xwayland), sem depender de zenity/kdialog como caminho primário. Não há ainda encerramento local pelo usuário, gravação/transcrição de sessões nem timeout de inatividade.

### Licenciamento e capacidade

A instalação gera e preserva uma identidade Ed25519 própria na tabela `installation_identity`. Na ativação, o servidor assina uma mensagem canônica contendo fingerprint e código, envia a prova ao portal configurado e valida o token JWT/JWS Ed25519 retornado antes de persistir `license_state`. O token tem validade técnica de sete dias; a renovação automática é avaliada a cada hora e executada quando a última validação online completa 24 horas. A tolerância operacional offline segue a regra de até 30 dias contados da última validação online bem-sucedida.

O servidor trata o token persistido como fonte assinada do estado comercial e rejeita divergências entre token e campos locais antes de autorizar capacidade. Renovações precisam incrementar `license_version`, impedindo rollback. Aprovação de dispositivos exige licença em estado `valid` ou `grace`; dispositivos com status `online`, `offline` ou `disabled` consomem capacidade, enquanto registros `pending` não consomem. Quando o limite é atingido, a aprovação retorna `409 license_capacity_exceeded`; sem ativação retorna `412 license_activation_required`; licença inválida/adulterada ou fora da tolerância bloqueia a operação.

A tela **Licenciamento** da interface mostra ativação, estado, validade, tolerância, renovação manual, último erro e capacidade usada/disponível. Para o fluxo local completo, consulte `docs/runbooks/portal-api-desenvolvimento.md`.

### Inventário e monitoramento de agentes

Agentes Windows 0.1.12 ou superior e agentes Linux enviam inventário na conexão/aprovação e em intervalos de aproximadamente 15 minutos, além de métricas de CPU, memória, discos e rede aproximadamente a cada minuto. O inventário contém arquitetura, modelo/núcleos lógicos de CPU, memória total, tempo de atividade, volumes fixos e interfaces/endereços de rede. A partir da versão 0.2.14, ele também inclui inventário ampliado de hardware interno/externo: componentes heterogêneos com categoria, identificação comum e propriedades técnicas flexíveis, estado de coleta `ok`/`partial`/`unavailable`/`unsupported` e fontes ausentes explícitas. Windows usa WMI/CIM e dispositivos PnP; Linux usa sysfs/DMI, `/proc/cpuinfo`, dmidecode/lspci/lsusb quando disponíveis, input, ALSA, power_supply e TPM. A coleta detalhada fica cacheada no agente por até seis horas para evitar consultas repetidas custosas; componentes não expostos pelo hardware/sistema operacional não são simulados. A partir da versão 0.2.16, o inventário também inclui programas de inicialização em agentes Windows/Linux atualizados, com identificador opaco estável, escopo, mecanismo, origem, estado e capacidade de alteração reversível. A cobertura atual é deliberadamente limitada a entradas Run/RunOnce do Registro do Windows — incluindo hives de usuários carregados — e arquivos XDG autostart regulares do Linux; fontes como pastas Startup, tarefas agendadas, hives offline, units systemd e scripts de sessão são declaradas como ausentes/não cobertas em vez de simuladas.

Agentes Windows e Linux 0.2.10 ou superior também enviam um retrato de usuários/sessões junto à telemetria de fundo. No Windows, a coleta usa `WTSEnumerateSessionsW`/`WTSQuerySessionInformationW` e o registro `LogonUI` para o último usuário; sessões ativas e desconectadas são representadas quando expostas pelo sistema. No Linux, a fonte principal é `systemd-logind` por `loginctl`, com fallback para `who` e consulta de último usuário por `last`; o formato tabular variável de `loginctl` não é usado como contrato. Linux não possui uma fonte uniforme de sessões desconectadas equivalente ao Windows, portanto o relatório declara explicitamente quando essa capacidade não é exposta. Dados indisponíveis aparecem como desconhecidos/parciais, sem simulação.

Dispositivos pendentes não enviam inventário, métricas nem sessões. Quando um dispositivo conectado é aprovado, o servidor envia o aviso `device_approved` pelo canal do agente para habilitar a telemetria sem aguardar reinício ou nova conexão. Agentes de versões anteriores continuam funcionando, mas não enviam esses dados até serem atualizados.

O servidor persiste apenas o inventário atual, o retrato atual de sessões em `device_user_sessions` e amostras de métricas das últimas 24 horas neste marco. O último usuário conhecido também é denormalizado em `devices.last_logged_in_user` para listagem eficiente. Como proteção inicial contra abuso ou reconexões em excesso, atualizações de inventário mais frequentes que 5 minutos e amostras de métricas ou retratos de sessões mais frequentes que 30 segundos são descartadas pelo servidor; cada dispositivo também fica limitado às 2880 amostras de métricas mais recentes. A página de detalhes do dispositivo retorna no máximo 120 amostras por padrão e até 480 por requisição por meio do parâmetro `limit`.

### Consulta remota de logs do sistema

Agentes Windows e Linux 0.2.18 ou superior aceitam `LogQueryRequest` pelo canal WebSocket/Protobuf e retornam `LogQueryResult` somente em memória. Em Windows, a coleta usa PowerShell/`Get-WinEvent`; quando nenhum canal é informado, são consultados `Application` e `System`. Em Linux, a coleta usa `journalctl --output=json`; sistemas sem `journalctl` respondem explicitamente como não suportados. Cada consulta tem timeout de 20 segundos no agente e 25 segundos no servidor, no máximo 200 entradas, mensagens truncadas em 2048 caracteres e orçamento de varredura operacional de 2000 eventos; o agente mantém teto defensivo próprio de 5000. A API devolve período, canais e severidades da execução, mas omite os textos livres de fonte/conteúdo pesquisado para reduzir exposição a outros administradores.

O servidor aceita somente administradores, exige dispositivo aprovado/online, valida plataforma/versão, período máximo de sete dias — padrão de 24 horas —, até oito canais e severidades `critical`, `error`, `warning`, `information` e `verbose`. Há no máximo duas consultas ativas por dispositivo e doze globais. O conteúdo retornado é sanitizado novamente no servidor e permanece apenas em memória por até dez minutos; não é persistido no SQLite nem enviado ao portal. A auditoria `device.log_query_requested`/`device.log_query_finished` registra metadados, contagens, truncamento e duração, mas grava somente os comprimentos dos filtros livres de fonte/texto. Coleta contínua, histórico, cancelamento dedicado, macOS e permissão granular separada não fazem parte da implementação inicial.

### Anotações operacionais do dispositivo

As anotações do dispositivo são persistidas exclusivamente no SQLite do servidor na tabela `device_notes`; nenhuma mensagem é enviada ao agente e o recurso também funciona para dispositivos offline ou pendentes. Todos os usuários autenticados podem ler as anotações; `admin` e `operator` podem criar. Na alteração/exclusão, administradores têm acesso total e operadores ficam limitados às anotações que criaram. O conteúdo é aparado nas extremidades, não pode ser vazio e aceita no máximo 4000 caracteres Unicode. Criação, edição e exclusão são auditadas como `device.note_created`, `device.note_updated` e `device.note_deleted`; não há versionamento do texto anterior nesta etapa.

### Autoatualização do servidor

Instalações ativadas em Windows x64 e Linux `amd64`/`arm64` verificam o portal comercial após a inicialização, logo após uma nova ativação e a cada seis horas, usando a credencial machine-to-machine da instalação. Quando há versão mais nova no canal estável, o dashboard e **Configurações** avisam o administrador. A atualização nunca é aplicada automaticamente nesta etapa: um administrador precisa confirmar a versão exata na interface. Na confirmação, o servidor passa a executar o fluxo em segundo plano, independentemente da conexão do navegador: baixa o pacote pelo endpoint machine-to-machine do portal, valida anti-rollback, plataforma, assinatura Ed25519, SHA-256 e tamanho, cria um backup `.dmcbackup` criptografado de contingência antes da instalação e inicia o mecanismo da plataforma. Em Windows, o serviço é substituído e reiniciado pelo próprio MSI. Em Linux 0.2.8 ou superior, o servidor grava uma solicitação confinada em `/var/lib/dmc-server/server-updates/apply-request.json`; `dmc-server-update-helper.path` aciona um helper root `oneshot` que valida novamente os metadados assinados e o próprio DEB antes de executar `dpkg -i` a partir de `/var/lib/dmc-server-update-helper`. A senha aleatória do backup de contingência fica em arquivo `.key` ao lado dele, protegida pelas permissões locais restritas, para possibilitar recuperação operacional; ela não substitui backup exportado com senha controlada pelo administrador. Se a interface não estiver operacional, o próprio executável do servidor pode restaurar esse arquivo offline com `-restore-backup`, `-restore-key-file` e `-restore-confirm RESTAURAR`. Se o servidor reiniciar antes da conclusão, o estado persistido passa a indicar falha para investigação do log do Windows Installer ou do helper systemd Linux. Outras plataformas respondem como não suportadas sem alterar o funcionamento do servidor. Detalhes Linux em `docs/runbooks/instalacao-servidor-linux.md`.

### Atualização automática de agentes

A página **Configurações** possui a opção global `Atualização automática dos agentes`, persistida em `server_settings` e desativada por padrão em instalações novas ou atualizadas que ainda não tenham a chave gravada. Quando um administrador ativa a opção, o servidor verifica cada conexão autenticada de agente. Se o dispositivo já foi aprovado, é Windows, possui versão compatível com atualização remota e está abaixo da versão do pacote embutido no servidor, o comando assinado de atualização é enviado automaticamente pelo canal WebSocket/Protobuf, sem exigir clique manual no botão de atualização. Se um agente ainda pendente já estiver conectado no momento da aprovação, essa mesma verificação é executada imediatamente após a aprovação, evitando depender de uma nova conexão do serviço.

Dispositivos pendentes, agentes de outras plataformas, versões sem receptor de atualização remota e agentes já na versão distribuída são ignorados. O envio automático e falhas de entrega são registrados em auditoria como `device.agent_auto_update_requested` e `device.agent_auto_update_failed`. A alteração da opção é registrada como `server.settings_updated`.

### Exploração e transferência de arquivos

Agentes Windows e Linux 0.1.39 ou superior aceitam mensagens Protobuf de listagem, operação e chunks de transferência de arquivos. O servidor mantém o controle de fluxo: cada chunk de até 256 KiB é lido da origem somente após o chunk anterior ter sido confirmado no destino. O destino grava em arquivo temporário `.dmctransfer-<id>.tmp` no mesmo diretório e promove para o caminho final apenas após validar tamanho e SHA-256. Listagens são limitadas a 5000 entradas, operações simples a oito simultâneas por dispositivo e transferências a duas simultâneas envolvendo o mesmo dispositivo ou dezesseis ativas no servidor.

As operações de listagem/criação/renomeação/exclusão exigem dispositivo aprovado, status online e autorização efetiva do módulo de arquivos: administradores têm acesso completo, enquanto operator/viewer dependem das exceções e concessões base descritas na seção de RBAC. Antes do envio ao agente, o servidor também aplica a política persistida em `device_file_policies`: leitura controla listagem, download e origem de transferências/cópias; escrita controla `mkdir`, `rename`/`delete`, upload, destino de transferências/cópias e exclusões recursivas. O modo `allowlist` aceita apenas caminhos iguais ou descendentes das raízes configuradas (lista vazia bloqueia tudo daquele tipo), enquanto `denylist` bloqueia essas raízes e permite o restante. Alterações e bloqueios são auditados; a avaliação é lexical no servidor e não substitui controles futuros de sandbox no agente nem cobre terminal/comandos remotos. Agentes antigos retornam `409 files_unsupported` até serem atualizados. O endpoint de transferência aceita um arquivo regular por vez e grava primeiro uma linha `queued` na tabela `file_transfers`; dispositivos aprovados podem estar offline no pedido. Um reconciliador do servidor inicia a transferência quando ambos estiverem online/conectados e houver capacidade. A cópia recursiva de pastas é criada por `/file-copy-jobs` como trabalho persistente: o servidor expande progressivamente a árvore em `file_copy_items`, cria os diretórios no destino, ignora symlinks com contabilização própria e cria transferências filhas persistentes conforme descobre arquivos. Expansões pendentes aguardam agentes offline e são retomadas após reinício. Progresso, resultado, erro e cancelamento ficam no banco e sobrevivem ao reinício. Desconexão de qualquer agente participante ou reinício do servidor recoloca a transferência individual na fila. Com origem e destino em agentes 0.2.4 ou superior, o destino preserva o temporário em interrupções recuperáveis e o servidor persiste `transferred_bytes`/`resume_sha256`; antes de continuar, os agentes releem os prefixos locais e validam o encadeamento SHA-256 dos chunks confirmados. Divergência, ausência de hash/temporário, mudança de tamanho ou agente mais antigo reiniciam do zero. Cancelamento e falha terminal descartam o temporário; se o destino estiver inalcançável, uma limpeza defensiva é enviada quando ele reconectar. Transferências e cópias recursivas aceitam `collision_strategy` `fail`/`overwrite`/`rename`; `overwrite=true` permanece como compatibilidade legada, enquanto `rename` exige agente de destino 0.2.5+ e pode alterar o caminho final persistido para um sufixo `(n)`. Agentes 0.2.5+ propagam data de modificação e bits POSIX de arquivos regulares quando representáveis no destino; o servidor não transforma modos artificiais de origem Windows em permissões POSIX de destino Linux. Cópias recursivas aceitam `incompatible_name_strategy` `skip`/`rename` para nomes inválidos em Windows. A exclusão recursiva de pastas em agentes 0.2.4+ é criada por `/devices/{id}/files/operations` com `recursive=true` como trabalho persistente em `file_delete_jobs` e acompanhada por `/file-delete-jobs`: uma execução por dispositivo, bloqueio de caminhos sobrepostos, progresso de entradas processadas/descobertas, cancelamento cooperativo e reconciliação conservadora como interrompida/incerta se o servidor reiniciar durante a execução. Uploads e downloads entre navegador e agente usam `/devices/{id}/files/upload` e `/devices/{id}/files/download`: o corpo do upload é binário bruto com `size_bytes` exato, cada chunk aguarda confirmação do agente, os prazos HTTP são renovados por chunk para aplicar limite de ociosidade em vez de limite total fixo, o servidor não persiste o conteúdo e a concorrência compartilha os mesmos limites das transferências agente-agente. O upload grava em temporário e só promove o destino após validar tamanho/SHA-256; o download retransmite os chunks ao navegador com uma posição de atraso e retém somente o último chunk até conferir o hash final, impedindo conclusão válida se houver divergência. Essas transferências são vinculadas à conexão HTTP ativa: cancelar, fechar a página ou reiniciar o servidor interrompe a operação, sem fila durável nem retomada parcial. Na interface atual, downloads são montados em memória antes de acionar a gravação local, o que pode pressionar memória da aba em arquivos muito grandes.

### Análise visual de uso de disco

Agentes Windows e Linux 0.2.6 ou superior aceitam `FileScanRequest` para varredura sob demanda de uma unidade/pasta. A operação lê somente metadados de nome/tipo/tamanho, não segue symlinks, emite progresso por entradas/bytes/erros e honra cancelamento cooperativo entre entradas. O servidor expõe `POST/GET /devices/{id}/disk-scans`, `GET /devices/{id}/disk-scans/{scanId}` e `POST /devices/{id}/disk-scans/{scanId}/cancel`; exige a mesma concessão de leitura do módulo de arquivos e aplica políticas de diretório, permite uma análise ativa por dispositivo, limita profundidade/entradas/filhos visíveis e mantém resultados somente em memória por retenção curta. O treemap do explorador usa os campos `other_*` para representar itens omitidos dos limites de visualização; `truncated=true` ou `scan_errors` positivo significam totais parciais/subestimados. Em validação manual, use uma pasta de teste com arquivos de tamanhos variados, acompanhe progresso/cancelamento, verifique o treemap e os eventos `device.disk_scan_requested`, `device.disk_scan_cancel_requested` quando aplicável e `device.disk_scan_finished` na Auditoria.

### Teste de velocidade dispositivo–servidor

Agentes Windows e Linux 0.2.13 ou superior aceitam `SpeedTestStart`/`SpeedTestCancel` e executam medição explícita de velocidade do canal DMC. O administrador inicia o teste no Monitor de recursos após confirmação; o servidor medeia a latência estimada e transmite/recebe chunks sintéticos aleatórios de 128 KiB, sem persistir conteúdo. Cada direção usa o primeiro limite atingido entre duração de 3 a 15 segundos e 1 a 128 MiB de payload. Somente um teste ativo é permitido por dispositivo e no máximo quatro testes ativos no servidor. Os endpoints `/devices/{id}/speed-tests` mantêm histórico curto somente em memória; reinício do servidor descarta resultados e a desconexão do agente falha testes ativos. O resultado informa payload observado pelo receptor de cada direção e não deve ser interpretado como capacidade total da interface nem da internet. Em validação manual, execute um teste completo, um cancelamento durante a fase de download ou upload e uma tentativa com agente antigo/offline; verifique progresso/resultado/cancelamento no console e os eventos `device.speed_test_requested`, `device.speed_test_cancel_requested` quando aplicável e `device.speed_test_finished` na Auditoria.

### Programas de inicialização

Agentes Windows e Linux 0.2.16 ou superior aceitam `StartupProgramOperationRequest` para habilitar/desabilitar entradas reversíveis de inicialização. No Windows, desativar move o valor Run/RunOnce para uma subchave controlada pelo DMC sem apagar o comando original; reativar reverte a movimentação e recusa sobrescrever um valor diferente já existente. No Linux, a alteração atualiza `Hidden` e, quando presente, `X-GNOME-Autostart-enabled` em arquivo `.desktop` regular usando escrita atômica que preserva proprietário/permissões; symlinks ficam somente leitura e arquivos não regulares são ignorados por segurança. O servidor valida papel `admin`, dispositivo aprovado/online, versão mínima, inventário atual e limite de quatro operações simultâneas por dispositivo. Resultados são memória operacional por até dez minutos, operações ativas falham na desconexão e o inventário persistido é corrigido quando o agente retorna o novo estado. A linha de comando é omitida para `operator`/`viewer` no detalhe do dispositivo e nunca é gravada em auditoria. Em validação manual, crie uma entrada inofensiva de teste, desabilite/reabilite pelo cartão **Inicialização**, confirme estado no sistema operacional, uma tentativa com operador/viewer, uma tentativa com agente antigo/offline e os eventos `device.startup_program_operation_requested`/`device.startup_program_operation_finished` na Auditoria.

### Bloqueio/desbloqueio remoto básico

Agentes Windows e Linux 0.2.19 ou superior aceitam `DeviceLockRequest` para ação única de bloqueio/desbloqueio de sessões gráficas. No Windows, o agente enumera sessões interativas com usuário pelas APIs WTS e executa um helper oculto dentro de cada sessão ativa/conectada para chamar `LockWorkStation`; aplicativos continuam em execução e o usuário pode desbloquear localmente. O servidor rejeita desbloqueio Windows porque não existe mecanismo legítimo equivalente sem credenciais. No Linux, o agente exige `loginctl`, identifica sessões logind que declaram `CanLock` e executa `lock-sessions`/`unlock-sessions`; a efetividade depende do ambiente de área de trabalho e do gerenciador de tela de bloqueio. O servidor valida papel `admin`, dispositivo aprovado/online, plataforma, versão mínima, uma operação ativa por dispositivo e até oito globais. Resultados ficam em memória por até dez minutos, timeout/desconexão falham operações ativas e solicitação/término geram `device.lock_operation_requested`/`device.lock_operation_finished`. Em validação manual, execute primeiro em máquina descartável ou com usuário presente: bloqueie uma sessão Windows e confirme desbloqueio local; em Linux, valide lock/unlock conforme o ambiente gráfico. Teste também operador/viewer, agente antigo/offline e confirme que a auditoria registra ação, mecanismo, quantidades e resultado. Este recurso não é anti-roubo, não aplica bloqueio contínuo e não deve ser usado para contornar credenciais locais.

### Captura estática da área de trabalho

Agentes Windows e Linux 0.2.26 ou superior aceitam `DesktopCaptureRequest` para produzir uma única imagem JPEG da sessão gráfica ativa, sempre sob demanda. No Windows, o serviço escolhe sessão interativa com usuário pelas APIs WTS e executa um helper dentro dessa sessão para captura GDI da área virtual completa; o helper falha explicitamente em tela bloqueada, desktop seguro de credenciais/UAC ou ausência de sessão. No Linux, o agente usa `loginctl` para escolher sessão gráfica `x11`/`wayland`, executa a ferramenta como o usuário da sessão com ambiente gráfico/barramento e tenta mecanismos legítimos disponíveis: ImageMagick `import` em X11, `grim` em Wayland/wlroots, `gnome-screenshot` ou KDE `spectacle`. A imagem é redimensionada proporcionalmente dentro de limites de 320x240 a 4096x4096 e qualidade JPEG de 45 a 90, com novas reduções automáticas quando necessário para permanecer abaixo de 3 MiB.

O servidor exige dispositivo aprovado/online, plataforma Windows/Linux, agente 0.2.26+, autorização efetiva `desktop` e passa a operação pela mesma política global de indicação/consentimento local usada por terminal/comandos. Há uma captura ativa por dispositivo, quatro globais, timeout de 155 segundos e falha automática se o agente desconectar. Metadados e bytes ficam somente em memória por até dois minutos e no máximo dezesseis resultados, nunca em SQLite/disco/backup/portal; reinício descarta tudo. Operadores não administradores só consultam capturas que criaram; administradores podem acessar capturas retidas para operação/auditoria. Auditoria registra `device.desktop_capture_requested`, `device.desktop_capture_finished` e `device.desktop_capture_image_accessed` sem armazenar a imagem. A interface exige confirmação explícita e avisa que documentos, credenciais visíveis e notificações podem aparecer; baixar o JPEG cria cópia persistente no computador do operador por decisão dele.

Em validação manual, execute primeiro em laboratório ou com o usuário avisado: capture uma sessão Windows desbloqueada e confirme JPEG válido, dimensões, mecanismo e eventos de auditoria; tente novamente com a tela bloqueada e confirme erro explícito; em Linux X11/Wayland real, valide o mecanismo disponível e a falha clara quando a sessão estiver bloqueada ou a ferramenta gráfica não existir. Teste usuário sem concessão/exceção, viewer, agente antigo/offline, concorrência na mesma máquina e os modos `notify`/`consent`. A captura Windows foi comprovada em ambiente real nesta etapa; X11/Wayland ainda precisam de validação gráfica real antes de serem considerados comprovados. Esta etapa não é streaming contínuo, não controla mouse/teclado, não implementa unattended nem seleção individual de monitor e não usa PipeWire/portal diretamente.

O explorador de arquivos é um recurso da área de trabalho dedicada do dispositivo, não uma página global da navegação. Ele abre com o dispositivo atual no painel esquerdo e o painel direito aguardando a escolha de outro agente online. Para validação manual em laboratório, conecte dois agentes 0.1.39+, abra o dispositivo em nova guia, navegue nos painéis, crie uma pasta de teste, arraste um arquivo pequeno e uma pasta com subarquivos entre os painéis e verifique hash/tamanho no destino, progresso agregado da cópia de pasta, progresso/cancelamento das transferências na lista inferior; em agentes 0.2.5+, valide também as opções de colisão falhar/substituir/manter ambos, a preservação da data de modificação e a renomeação opcional de nomes inválidos; para retomada parcial use dois agentes 0.2.4+, interrompa um agente ou reinicie o servidor durante um arquivo grande, reconecte e confirme que o progresso continua do byte persistido em vez de voltar a zero; verifique também os eventos `device.files_listed`, `device.file_operation`, `device.file_copy_requested`, `device.file_copy_finished`, `device.file_transfer_requested`, `device.file_transfer_requeued`/`device.file_transfer_resumed`/`device.file_transfer_resume_rejected` quando aplicáveis e `device.file_transfer_finished` em Auditoria. Para exclusão recursiva use agente 0.2.4+, digite o nome exato da pasta, acompanhe o trabalho em “Exclusões de pastas”, valide progresso/cancelamento e os eventos `device.file_operation_requested`, `device.file_delete_cancel_requested` quando aplicável e `device.file_operation` em Auditoria. Para upload/download pelo navegador, selecione um arquivo e use **Baixar**, depois abra uma pasta de destino e use **Enviar arquivo** com um arquivo pequeno e também um arquivo vazio; verifique hash/tamanho no agente ou no download local, progresso/cancelamento em “Transferências com este navegador” e eventos `device.browser_file_download_requested/finished` ou `device.browser_file_upload_requested/finished` em Auditoria.

## 5. Cookies, CSRF e MFA

A autenticação usa cookie `dmc_session` com `HttpOnly` e `SameSite=Lax`.

Toda requisição mutável deve enviar:

```text
X-DMC-Requested-With: XMLHttpRequest
```

No primeiro acesso, o administrador inicial consegue autenticar-se sem MFA somente para configurar TOTP. Endpoints protegidos principais retornam `403 mfa_required` até que a configuração seja concluída. Depois que MFA é habilitado, o login exige `totp_code`, exceto em navegador confiável válido.

A tela de login possui a opção **Confiar neste navegador por 30 dias**. Quando ela é marcada e o login é concluído com senha e código TOTP válidos, o servidor emite o cookie `dmc_trusted_browser` com `HttpOnly`, `SameSite=Lax` e expiração de 30 dias. O valor é um token opaco aleatório de 256 bits, persistido apenas como SHA-256 na tabela `trusted_browsers`, vinculado ao usuário autenticado. Enquanto o token estiver válido, esse navegador pode autenticar-se com usuário e senha sem informar MFA; a senha continua obrigatória e tokens expirados são removidos quando reutilizados ou em limpeza durante logins bem-sucedidos. A opção não deve ser usada em dispositivos compartilhados. Neste marco ainda não há interface para listar ou revogar navegadores confiáveis individualmente.

Senhas usam Argon2id com perfil inicial de 128 MiB, 4 iterações, paralelismo 2 e derivação limitada a uma operação por vez para reduzir risco de esgotamento de memória. Tentativas para usuários inexistentes também executam derivação contra um hash dummy, reduzindo diferença de tempo observável. O IP registrado em auditoria é o endereço TCP direto; cabeçalhos `X-Forwarded-For` ainda não são confiáveis porque não há configuração de proxies confiáveis neste marco.

## 5.1. Conta local, recuperação e códigos reveláveis

- Em **Configurações → Conta local**, o usuário autenticado edita nome de exibição/e-mail e altera a própria senha informando a senha atual. A alteração preserva somente a sessão atual e revoga as demais sessões e navegadores confiáveis.
- A recuperação de senha aparece no login somente quando `email_delivery` está operacional. O token enviado por e-mail é aleatório, armazenado somente como SHA-256, expira em 30 minutos, tem uso único e invalida tokens anteriores do mesmo usuário. A resposta pública é genérica para não revelar contas; a conclusão revoga todas as sessões e navegadores confiáveis.
- Se SMTP não estiver configurado, `GET /auth/password-reset/status` retorna indisponível e a API orienta recuperação administrativa/configuração segura em vez de simular envio.
- Códigos de ativação continuam sendo verificados por hash no enrollment. Códigos novos também recebem uma cópia reversível cifrada com XChaCha20-Poly1305 para exibição operacional; a chave operacional fica nas configurações internas do servidor e é necessária para decifrar essas cópias. Códigos criados antes da migração 000012 não possuem cópia reversível e permanecem irrecuperáveis.
- A revelação exige administrador, senha atual e MFA quando habilitado. O valor nunca é colocado em URL, logs ou metadados de auditoria; apenas a ação e o identificador interno são auditados.
- A página **Implantação remota** lista os pacotes MSI/DEB já publicados no diretório de atualizações local e gera o CMD Windows pré-configurado. O CMD contém código de ativação em claro e, portanto, é emitido com `Cache-Control: private, no-store`; ele baixa o MSI do próprio servidor, valida SHA-256 e executa `msiexec` com `SERVERURL`, `ENROLLMENTCODE` e `ALLOWINSECUREHTTP`.

## 6. Banco de dados e migrações

- O SQLite é aberto em modo WAL com `foreign_keys`, `busy_timeout` e `synchronous=NORMAL`.
- Migrações SQL ficam em `apps/dmc-server/migrations/` e são aplicadas automaticamente na inicialização. A migração 000012 adiciona tokens de recuperação/cópia cifrada de códigos; a 000013 converte a unicidade de e-mail em índice parcial de e-mail (`WHERE email <> ''`) para permitir e-mail opcional sem abrir mão da unicidade dos endereços preenchidos.
- Consultas sqlc ficam em `apps/dmc-server/internal/store/queries/`.
- Código gerado fica em `apps/dmc-server/internal/store/sqlcgen/` e não deve ser editado manualmente.

Fluxo para alterar o modelo de dados:

1. Criar nova migração SQL com sequência numérica nova;
2. Alterar ou adicionar consultas em `internal/store/queries/`;
3. Executar `.\tools\dev.ps1 sqlc`;
4. Executar `.\tools\dev.ps1 check`;
5. Revisar o diff gerado antes de commitar.

## 7. Auditoria implementada

Eventos registrados neste marco inicial:

- criação do administrador inicial;
- login com sucesso, incluindo se o MFA foi validado por TOTP ou navegador confiável;
- falhas de login;
- criação de navegador confiável por 30 dias;
- início, falha e conclusão da configuração MFA;
- verificação MFA de sessões existentes;
- criação de códigos de ativação;
- exibição controlada e falhas de step-up de códigos de ativação;
- downloads autenticados de pacotes de agentes pelo console administrativo;
- geração de CMD pré-configurado de instalação do agente Windows, sem registrar o código em claro;
- atualização de perfil local, alteração de senha, solicitações/conclusão de recuperação de senha e falhas relevantes;
- autorregistro de dispositivos;
- ativação, renovação manual/automática e falhas de renovação de licenças;
- bloqueio de aprovação de dispositivos por licença ausente, inválida, vencida ou capacidade esgotada;
- aprovação e remoção/rejeição de dispositivos;
- primeiro inventário recebido de um dispositivo;
- solicitação manual/automática de atualização remota de agentes, falhas de entrega automática e estados reportados pelos agentes;
- exportação, falha de exportação, verificação, falha de verificação, importação e falha de importação de backups;
- atualização de preferências de interface do usuário e de configurações gerais do servidor;
- logout.

A auditoria é gravada em `audit_events` com ação, ator, alvo, metadados JSON, IP de origem e timestamp.

## 8. Backup criptografado implementado

A interface administrativa possui uma área de backup manual com exportação e verificação. O formato inicial `.dmcbackup` é binário e usa o magic `DMCBKUP1`, cabeçalho JSON com parâmetros de KDF e chunks criptografados com XChaCha20-Poly1305. A chave é derivada da senha informada pelo administrador usando Argon2id com 128 MiB, 4 iterações e paralelismo 2; a senha não é persistida nem registrada em auditoria.

Cada chunk autentica o cabeçalho de KDF, seu índice e sua marca de finalização. Isso impede reordenação, truncamento silencioso e alteração dos parâmetros criptográficos sem falha de verificação. O conteúdo interno é um tar contendo:

- `manifest.json` com versão do servidor, data, migrações aplicadas, componentes, tamanhos e SHA-256;
- `database/dmc-server.db` como snapshot online consistente obtido por `VACUUM INTO` do SQLite;
- `config/server-effective.json` com a configuração efetiva conhecida pelo processo do servidor.

A verificação descriptografa todos os chunks, exige chunk final autenticado, rejeita entradas inesperadas, confere SHA-256/tamanho do banco e da configuração e executa `PRAGMA integrity_check` e `PRAGMA foreign_key_check` no SQLite extraído em diretório temporário. Os uploads de verificação e importação estão limitados nesta etapa a 1 GiB.

A importação exige que o administrador digite `RESTAURAR` na interface e envie o arquivo com a senha. Antes de substituir dados, o servidor valida novamente o backup e verifica se as migrações registradas são um prefixo exato das migrações suportadas pela versão em execução; backups de linhas desconhecidas ou mais novas são rejeitados. Um snapshot temporário do estado atual é criado para rollback automático. A cópia usa a API online de backup/restauração do SQLite enquanto a conexão única do pool é mantida exclusiva, bloqueando consultas concorrentes durante a operação. Depois da cópia, os PRAGMAs operacionais são reaplicados, migrações pendentes da versão atual são executadas e `PRAGMA integrity_check` e `PRAGMA foreign_key_check` são repetidos. Se cópia, migração ou verificação falharem, o servidor tenta restaurar automaticamente o snapshot anterior.

Quando a importação é concluída, os agentes conectados são desconectados para reautenticarem contra as identidades restauradas. Sessões administrativas presentes no backup continuam válidas; sessões ausentes deixam de autenticar, então o administrador pode precisar entrar novamente usando credenciais existentes no backup. O mesmo ocorre com tokens de navegadores confiáveis presentes no backup, respeitando a validade original de 30 dias e o endereço usado pelo navegador. A auditoria de importação é gravada no banco restaurado. A configuração efetiva incluída no backup é validada, mas não é aplicada automaticamente nesta etapa, porque caminhos, endereço HTTP e URL pública podem ser específicos da instalação de origem; ajuste manual da configuração continua necessário em migrações.

Em uma instalação nova usada para recuperação, ainda é necessário concluir temporariamente o bootstrap e o MFA do primeiro administrador local para autenticar a importação. Esses dados temporários serão substituídos pelo conteúdo do backup. Após a restauração, entre com um usuário existente no backup e revise manualmente `dmc-server.json`/variáveis de ambiente antes de colocar a instância em produção.

Para validar manualmente:

1. Faça login como administrador com MFA;
2. Em **Backup criptografado**, informe e confirme uma senha forte exclusiva;
3. Baixe o arquivo `.dmcbackup` e guarde-o fora do servidor;
4. Envie o mesmo arquivo e senha em **Verificar arquivo de backup**;
5. Confirme que a interface informa validade, data, versão do servidor, tamanho e SHA-256 do banco;
6. Para testar restauração em ambiente descartável, exporte primeiro um backup do estado atual, envie arquivo e senha em **Importar e restaurar backup**, digite `RESTAURAR` e confirme que alterações posteriores ao backup desaparecem;
7. Verifique na auditoria do banco restaurado o evento `backup.imported` e reconecte/faça login novamente se a sessão anterior não existir no backup.

A senha do backup é irrecuperável. Se ela for perdida, o conteúdo do backup também estará perdido. O snapshot SQLite temporário existe apenas no disco local do servidor durante a montagem e é removido; ele não é transmitido em claro.

## 9. Limitações conscientes deste marco

Este ainda não é um servidor pronto para produção. As próximas etapas devem tratar, entre outros pontos:

- gerenciamento de usuários adicionais e permissões;
- proteção adicional de segredos TOTP, chave privada Ed25519 da instalação e credencial de renovação de licença em repouso;
- rate limiting por IP além do bloqueio por conta;
- TLS terminado por proxy reverso ou pelo próprio servidor;
- limpeza periódica de sessões e navegadores confiáveis expirados;
- listagem e revogação administrativa de navegadores confiáveis;
- rollout faseado/automático de atualizações e rollback recuperável;
- bloqueio operacional completo de telas/endpoints não essenciais antes da ativação, além do bloqueio já aplicado à aprovação de dispositivos;
- sincronização/reconciliação de eventos de dispositivos com o serviço comercial;
- fluxo device-authorization iniciado pelo servidor, reativação/migração assistida e revogação;
- assistente de migração/restauração de configuração, backup agendado, retenção configurável e teste periódico automatizado;
- inclusão de identidade do servidor, certificados e credenciais futuras no backup quando esses componentes existirem.

Não expor esta versão diretamente à internet.
