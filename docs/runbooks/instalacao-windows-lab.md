# Runbook — laboratório Windows com instaladores MSI

Este runbook descreve como gerar, instalar, autorizar e atualizar a versão inicial do servidor DMC e do agente Windows em um laboratório isolado.

## 1. Limitações da versão de laboratório

Esta versão é funcional para validar arquitetura e fluxo operacional, mas ainda não é uma versão de produção:

- o servidor instala HTTP simples na porta TCP 8080, sem TLS;
- use `ALLOWINSECUREHTTP=1` somente em laboratório isolado;
- os MSIs ainda não são assinados digitalmente;
- o servidor executa inicialmente como `LocalSystem`; o endurecimento de conta de serviço será tratado antes da produção;
- o licenciamento inicial depende do portal-api operacional ou de um portal de laboratório configurado; ainda não possui fluxo device-authorization definitivo, reconciliação comercial completa ou proteção adicional em repouso da chave privada/credencial de licenciamento da instalação;
- não há backup agendado externo nem rollout faseado/agendado de atualizações; a autoatualização do servidor cria apenas um backup local de contingência antes da instalação confirmada.

Não exponha esta versão diretamente à internet.

## 2. Gerar os instaladores

Pré-requisitos na máquina de build:

- Go;
- Node.js/npm;
- .NET 8 Runtime ou SDK;
- Git for Windows com Git Bash, usado preferencialmente pelo build para empacotar os DEBs Linux com os paths/toolchain Windows corretos;
- acesso à internet na primeira execução, para baixar o WiX 6.0.2 e as extensões WiX UI/Util do NuGet.

Na raiz do repositório:

```powershell
.\tools\dev.ps1 installer 0.1.41
```

ou diretamente:

```powershell
powershell -ExecutionPolicy Bypass -File .\tools\build-windows-installers.ps1 0.1.41
```

Artefatos gerados:

```text
dist\Anducore-DMC-Server-0.1.41-x64.msi
dist\Anducore-DMC-Server-0.1.41-x64.msi.sha256
dist\Anducore-DMC-Server-0.1.41-x64.msi.update.json
dist\Anducore-DMC-Agent-0.1.41-x64.msi
dist\Anducore-DMC-Agent-0.1.41-x64.msi.sha256
```

No início de cada build, o script move automaticamente os MSIs, arquivos `.sha256`, manifestos `.update.json` e `.wixpdb` de versões anteriores de `dist\` para `dist\versoes-anteriores\`. Assim `dist\` sempre contém apenas os artefatos da versão mais recente, enquanto o histórico completo fica preservado na subpasta. Ao copiar instaladores manualmente, siga a mesma regra.

Os arquivos `.sha256` permitem conferir a integridade depois de copiar os pacotes para as máquinas do laboratório. No Windows, compare o conteúdo do arquivo com a saída de:

```powershell
Get-FileHash .\Anducore-DMC-Server-0.1.41-x64.msi -Algorithm SHA256
```

A versão do MSI deve usar três partes numéricas, por exemplo `0.1.0`, `0.1.1` ou `0.2.0`.

Desde a versão 0.1.4, o build também gera um pacote de atualização do agente embutido no MSI do servidor. Esse pacote possui manifesto Ed25519 assinado. A chave privada usada pelo build fica fora do repositório em:

```text
%LOCALAPPDATA%\Anducore\DMC\release-signing-key.json
```

Na primeira execução, o script cria automaticamente uma chave local de desenvolvimento. Preserve esse arquivo se quiser que agentes e servidores já instalados continuem aceitando atualizações geradas por builds futuros: a chave pública correspondente é embutida no agente e no servidor no momento da compilação. Em produção, essa chave deve ser substituída por um processo de assinatura protegido e controlado. Nunca copie a chave privada para o repositório.

O build também embute no executável do servidor a chave pública operacional de verificação de licenças registrada em `tools/signing/license-portal-production-public-key.txt`. Esse arquivo contém apenas chave pública e pode ser commitado. Para gerar um instalador contra outro portal controlado, defina `DMC_BUILD_LICENSE_PUBLIC_KEY` no ambiente de build com a chave pública base64url desse portal; `license_public_key`/`DMC_LICENSE_PUBLIC_KEY` em runtime continuam tendo precedência para laboratórios e correções operacionais.

O build resolve ainda a **versão contratual do EULA** em `contracts/legal/index.json` (campo `current`, sobreponível por `-ContractVersion`). Quando há versão vigente, o script renderiza o documento contratual para RTF e o MSI do servidor o exibe na tela de aceite, com versão e link imutável `#/contrato/v/{versão}`; a mesma versão é embutida no executável (`-X main.contractVersion`) como versão aceita da instalação. Versões em `draft` (minutas) são recusadas — sem `current` vigente, o MSI usa as notas de instalação no lugar do EULA. Nos DEBs do servidor, a versão contratual segue pelo ambiente `DMC_BUILD_CONTRACT_VERSION` (exportado pelo script) e o documento integral é empacotado em `/usr/share/doc/dmc-server/`.

## 3. Instalar o servidor Windows

Execute em um terminal elevado, no computador que será o servidor do laboratório:

```powershell
msiexec /i Anducore-DMC-Server-0.1.41-x64.msi /qn /l*v dmc-server-install.log
```

Para instalação interativa, execute o MSI sem `/qn`. O assistente do servidor exibe:

- uma tela inicial explicando os componentes instalados, a porta liberada no firewall e os diretórios de dados;
- uma barra de progresso com o status das etapas do Windows Installer;
- uma tela final explícita de conclusão, com a opção marcada por padrão para abrir `http://localhost:8080` no navegador.

A tela final de sucesso só aparece quando o Windows Installer conclui a instalação sem erro. Se preferir não abrir o navegador, desmarque a opção antes de clicar em `Concluir`. Instalações com `/qn` continuam totalmente silenciosas e não abrem navegador.

Importante: copie o MSI para um disco local do computador, como `C:\Temp\AnducoreDMC`, antes de instalar. Não execute a partir de unidade mapeada ou compartilhamento de rede; a instalação é processada também no contexto `SYSTEM`, que não enxerga unidades mapeadas do usuário e pode falhar com erro 2/arquivo não encontrado.

A instalação:

- copia o servidor para `C:\Program Files\Anducore\DMC Server\`;
- instala os arquivos da interface web em `web\`;
- instala os pacotes assinados de atualização dos agentes em `updates\windows\x64\`, `updates\linux\amd64\` e `updates\linux\arm64\`;
- registra e inicia o serviço Windows `DMCServer`;
- configura escuta HTTP em `0.0.0.0:8080`;
- cria regras de entrada no firewall do Windows para TCP 8080 (console/API) e UDP 49999 (canal de vídeo WebRTC do desktop remoto);
- usa o banco SQLite em `C:\ProgramData\Anducore\DMC\Server\dmc-server.db`;
- grava log do serviço em `C:\ProgramData\Anducore\DMC\Server\logs\dmc-server.log`.

Verifique:

```powershell
Get-Service DMCServer
Invoke-RestMethod http://127.0.0.1:8080/api/v1/health
```

Resposta esperada:

```json
{"database":"ok","status":"ok","version":"0.1.41"}
```

A versão do servidor também deve aparecer no cabeçalho da interface web.

## 4. Configurar o administrador e gerar código de ativação

Em um navegador, abra:

```text
http://SERVIDOR:8080
```

Também pode ser `http://127.0.0.1:8080` no próprio servidor.

Fluxo inicial:

1. crie o administrador;
2. faça login;
3. cadastre o QR code/segredo TOTP em um aplicativo autenticador;
4. informe o código TOTP;
5. no painel, clique em `Gerar código`;
6. copie o código exibido.

Por padrão, o código expira em 60 minutos e tem uso único. Para implantação em massa, ajuste `Validade` e `Número de usos` antes de gerar o código. Um mesmo código reutilizável pode ser embutido em script, GPO ou imagem de implantação; cada autorregistro bem-sucedido consome permanentemente um uso. Independentemente do número de usos, os dispositivos continuam entrando como aguardando autorização.

Depois que o MFA estiver habilitado, a tela de login oferece **Confiar neste navegador por 30 dias**. Para validar o recurso no laboratório, marque a opção somente em um navegador controlado, conclua o login com senha e código TOTP válidos, saia e faça login novamente: usuário e senha continuarão obrigatórios, mas o MFA não será solicitado naquele navegador enquanto o token estiver válido. Não use essa opção em dispositivos compartilhados; nesta versão ainda não há tela para listar ou revogar navegadores confiáveis.

## 4.1. Downloads locais e CMD pré-configurado

A partir da versão 0.2.0, a página **Implantação remota** também serve como distribuição local dos agentes:

- os cartões de download exibem plataforma, arquitetura, versão, tamanho e SHA-256 dos pacotes presentes no próprio servidor (`updateswindowsd`, `updateslinuxamd64` e `updateslinuxarm64`);
- o botão **Baixar** obtém o MSI/DEB diretamente do servidor local, sem depender do portal comercial na operação diária;
- o formulário **CMD pré-configurado para Windows** cria um novo código de ativação com validade/uso escolhidos e baixa um `.cmd` sensível. Execute-o como administrador no Windows de destino: ele baixa o MSI do próprio servidor, confere o SHA-256 embutido e só então chama `msiexec` com `SERVERURL`, `ENROLLMENTCODE` e `ALLOWINSECUREHTTP`;
- o CMD contém o código em claro. Transmita/armazene somente em mídia controlada, apague cópias temporárias após a implantação e revogue o código na página de códigos se houver suspeita de exposição;
- a geração do CMD é auditada sem registrar o código em claro. O identificador interno retornado no cabeçalho da resposta pode ser correlacionado à auditoria, mas não é o segredo de enrollment.

Para códigos novos criados pela interface, a página **Códigos de ativação** permite exibir novamente um código ainda válido mediante senha atual e código MFA. Códigos criados antes da versão 0.2.0 permanecem irrecuperáveis.

### Configurar SMTP para recuperação de senha

A recuperação por e-mail fica desabilitada por padrão. Para habilitá-la, edite `C:Program FilesAnducoreDMC Serverdmc-server.json` com `email_delivery: "smtp"`, `email_from`, `smtp_host`, `smtp_port`, `smtp_tls_mode` (`starttls` ou `tls`) e, quando necessário, `smtp_username`. Prefira `smtp_password_file` apontando para um arquivo restrito a administradores em vez de gravar `smtp_password` no JSON principal. Reinicie `DMCServer` e confirme que a tela de login passa a exibir **Esqueci minha senha**. Nunca use `email_delivery: "log"` fora de laboratório, porque esse modo grava o link/token completo no log.


## 5. Ativar a licença da instalação

A partir desta versão, dispositivos pendentes só podem ser aprovados depois da ativação da instalação.

### Instalações operacionais/beta

Instaladores operacionais do servidor a partir da 0.2.1 embutem a chave pública Ed25519 do portal `https://portal.anducore.com`; nenhuma configuração manual de chave é necessária nesse fluxo. Basta entrar no console administrativo como administrador com MFA, abrir **Licenciamento**, gerar um código de ativação na conta comercial e colá-lo na tela. Confirme estado `valid`, plano/capacidade e datas de validade/renovação.

**Exceção — servidores instalados pela 0.2.0:** o MSI publicado dessa versão ainda não embutia a chave e pode exibir `license_public_key` não configurada. Para desbloquear uma instalação 0.2.0 existente sem reinstalar, edite `C:\Program Files\Anducore\DMC Server\dmc-server.json` em terminal elevado e use:

```json
"license_portal_url": "https://portal.anducore.com",
"license_public_key": "nMY_MNngIYM_POX6rfBedsZEJr69G1ScUPa0-wkX1gU"
```

A chave acima é pública e pode ser conferida em `https://portal.anducore.com/api/v1/licensing/public-key`; se o endpoint operacional divergir, o valor publicado pelo endpoint prevalece. Reinicie o serviço depois de salvar:

```powershell
Restart-Service DMCServer
```

Como alternativa, quando um MSI corrigido estiver disponível, o administrador pode aplicar manualmente o upgrade por MSI mesmo sem ativação prévia; o fallback embutido no novo executável passa a valer porque o campo permanece vazio no config preservado.

### Laboratório com portal-api local

Para laboratório isolado ou desenvolvimento com portal-api local, a chave operacional embutida não corresponde à chave de teste. Continue configurando explicitamente:

1. Execute o portal-api conforme `docs/runbooks/portal-api-desenvolvimento.md` e gere/obtenha a chave pública Ed25519 de verificação.
2. Edite `C:\Program Files\Anducore\DMC Server\dmc-server.json` e preencha `license_portal_url` com a URL base do portal local e `license_public_key` com a chave pública em base64url desse portal. Um valor explícito tem precedência sobre a chave operacional embutida.
3. Reinicie o serviço `DMCServer`.
4. Entre no console administrativo como administrador com MFA, abra **Licenciamento** e ative com um código gerado nessa conta/portal de laboratório.

Sem essa ativação, a aprovação de dispositivos retorna `license_activation_required`. Quando a capacidade estiver esgotada, novas aprovações retornam `license_capacity_exceeded`; remova dispositivos administrados para liberar posições ou use uma licença maior quando planos comerciais estiverem implementados.

## 6. Instalar o agente Windows silenciosamente

Copie o MSI para um disco local do computador gerenciado e execute em terminal elevado:

```powershell
msiexec /i Anducore-DMC-Agent-0.1.41-x64.msi /qn `
  SERVERURL="http://SERVIDOR:8080" `
  ENROLLMENTCODE="COLE-O-CODIGO-AQUI" `
  ALLOWINSECUREHTTP=1 `
  /l*v dmc-agent-install.log
```

Para evitar redigitar as propriedades no laboratório atual, use `dist\instalar-agente-lab.cmd`, copiado automaticamente pelo build para a mesma pasta dos MSIs. O script solicita elevação quando necessário, usa `http://<IP-externo-do-laboratório>:8080` como servidor e pergunta o código de ativação quando ele não é informado. Também é possível passar o código como primeiro argumento:

```cmd
instalar-agente-lab.cmd COLE-O-CODIGO-AQUI
```

Para instalação totalmente silenciosa via script de inicialização, GPO ou outra ferramenta de implantação, informe o código e use `/qn`:

```cmd
instalar-agente-lab.cmd COLE-O-CODIGO-AQUI /qn
```

Como alternativa, o código reutilizável pode ser definido uma vez na variável `DEPLOYMENT_ENROLLMENTCODE` dentro do script ou na variável de ambiente `DMC_ENROLLMENT_CODE`. Proteja esse código como credencial de implantação: ele não autoriza administrar dispositivos diretamente, mas permite criar autorregistros pendentes até esgotar o número de usos.

Observações:

- substitua `SERVIDOR` pelo IP ou nome DNS do servidor do laboratório;
- `ALLOWINSECUREHTTP=1` é obrigatório quando `SERVERURL` usa `http://`;
- quando houver HTTPS, use `https://servidor` e omita `ALLOWINSECUREHTTP` ou use `ALLOWINSECUREHTTP=0`;
- as propriedades são gravadas temporariamente no registro em `HKLM\SOFTWARE\Anducore\DMC\Agent` para o primeiro autorregistro;
- após o enrollment, o código é removido do registro e a identidade do dispositivo fica em `C:\ProgramData\Anducore\DMC\Agent\dmc-agent.json`;
- o serviço Windows instalado é `DMCAgent`;
- log do serviço: `C:\ProgramData\Anducore\DMC\Agent\logs\dmc-agent.log`;
- o autorregistro é assíncrono: o MSI pode instalar com sucesso mesmo quando o servidor está temporariamente indisponível ou o código está incorreto; o serviço continuará tentando até conseguir ou até a configuração ser corrigida.

#### Permissões do serviço do agente

A partir da versão 0.1.44, o MSI define explicitamente a DACL do serviço `DMCAgent`. `SYSTEM` recebe controle operacional do serviço, o grupo de administradores recebe controle completo e usuários interativos não administradores recebem apenas consulta/interrogação de estado (`CCLCSWLORC`), sem direito de iniciar, parar, pausar, alterar configuração ou alterar a própria ACL. Isso reduz interferência acidental ou indevida de usuários comuns, mas não é uma garantia contra administrador local — um administrador sempre pode reconfigurar ou remover o serviço.

Para validar uma instalação, execute em terminal elevado:

```powershell
sc.exe sdshow DMCAgent
```

O descritor esperado contém, no mínimo, ACEs equivalentes a `SY` com controle operacional, `BA` com controle completo e `IU` restrito a consulta/interrogação. Em versões anteriores à 0.1.44, o Windows aplicava a DACL padrão do Service Control Manager; ela já não concedia start/stop a usuários interativos comuns, mas não era uma superfície explícita controlada pelo produto.

Se o log indicar `código de ativação inválido`, gere um novo código e atualize o registro no computador do agente:

```powershell
reg add "HKLM\SOFTWARE\Anducore\DMC\Agent" /v EnrollmentCode /t REG_SZ /d "NOVO-CODIGO" /f
```

A partir da versão 0.1.3, o serviço relê o registro e o arquivo de configuração durante as tentativas de autorregistro, sem exigir reinício apenas para aplicar a correção. Nas versões anteriores, reinicie o serviço após atualizar o registro:

```powershell
Restart-Service DMCAgent
```

Também é possível executar enrollment manualmente:

```powershell
& "C:\Program Files\Anducore\DMC Agent\dmc-agent.exe" enroll `
  --server-url "http://SERVIDOR:8080" `
  --code "COLE-O-CODIGO-AQUI" `
  --allow-insecure-http
```

Depois reinicie o serviço:

```powershell
Restart-Service DMCAgent
```

## 7. Aprovar o dispositivo

Todo autorregistro entra inicialmente como:

```text
status: pending
grupo: PENDING_APPROVAL / Aguardando autorização
```

Enquanto estiver pendente, o dispositivo não é administrado e não deve consumir licença. No painel web:

1. localize o dispositivo na lista;
2. clique em `Aprovar`;
3. aguarde até aproximadamente 20 segundos, intervalo máximo do próximo heartbeat;
4. o status deve mudar para `Online`;
5. abra o nome do dispositivo para ver a página de detalhes.

Em agentes 0.1.12 ou superior, a aprovação também habilita imediatamente inventário e métricas pelo canal já conectado. A página de detalhes deve passar a exibir processador, memória, tempo de atividade, discos, interfaces de rede e amostras de uso. Em agentes 0.2.14 ou superior, o painel **Inventário de hardware** também deve exibir componentes internos/externos por categoria, propriedades técnicas e estado de coleta; fontes WMI/CIM indisponíveis devem aparecer como coleta parcial, sem simulação. Em agentes 0.2.16 ou superior, o cartão **Inicialização** deve listar entradas Run/RunOnce do Registro por escopo sistema/usuário e permitir que administradores desabilitem/reabilitem itens reversíveis após confirmação; pastas Startup, tarefas agendadas e hives offline permanecem declarados como não cobertos. Agentes mais antigos continuam com heartbeat e atualização remota quando compatíveis, mas precisam ser atualizados para 0.1.12 ou superior antes de enviar inventário/métricas, para 0.2.14 ou superior antes de enviar o inventário ampliado e para 0.2.16 ou superior antes do gerenciamento de inicialização. Em agentes 0.2.18 ou superior, administradores também devem conseguir abrir o cartão **Logs do sistema** e executar uma consulta curta ao Event Viewer; por padrão os canais `Application` e `System` são lidos sob demanda, com resultado temporário e auditado, sem persistência do conteúdo no servidor. Em agentes 0.2.19 ou superior, o cartão **Bloqueio remoto** permite que administradores bloqueiem sessões interativas ativas após confirmação; o comando legítimo `LockWorkStation` é executado dentro da sessão do usuário, sem encerrar aplicativos. Não há botão de desbloqueio para Windows: o usuário deve desbloquear localmente com suas credenciais. Faça a validação apenas em laboratório ou com o usuário avisado, verifique a tela de bloqueio e os eventos `device.lock_operation_requested`/`device.lock_operation_finished` na Auditoria. Em agentes 0.2.26 ou superior, usuários com autorização efetiva `desktop` também devem conseguir abrir **Área de trabalho remota** e solicitar uma captura estática da sessão desbloqueada, mediante confirmação; valide JPEG, dimensões, mecanismo `windows_gdi_session_helper`, erro explícito com a tela bloqueada/em desktop seguro e os eventos `device.desktop_capture_requested`/`device.desktop_capture_finished`/`device.desktop_capture_image_accessed` na Auditoria.

Se o agente for encerrado, o servidor deve marcá-lo como `Offline`.

Para rejeitar um autorregistro, clique em `Rejeitar`. Isso remove o registro temporário. Para remover um dispositivo já aprovado, use `Remover`.

## 8. Testar upgrade por MSI mais novo

Os pacotes usam `UpgradeCode` estável e `MajorUpgrade`. Para atualizar, gere um pacote com versão superior:

```powershell
.\tools\dev.ps1 installer 0.1.41
```

Depois instale normalmente por cima, em terminal elevado:

```powershell
msiexec /i Anducore-DMC-Server-0.1.41-x64.msi /qn /l*v dmc-server-upgrade.log
msiexec /i Anducore-DMC-Agent-0.1.41-x64.msi /qn /l*v dmc-agent-upgrade.log
```

O Windows Installer remove a versão anterior e instala a nova. Devem ser preservados:

- banco e dados do servidor em `C:\ProgramData\Anducore\DMC\Server\`;
- identidade e configuração do agente em `C:\ProgramData\Anducore\DMC\Agent\`;
- configuração do servidor `dmc-server.json` na pasta de instalação, preservada em upgrades entre versões iguais ou posteriores a 0.1.30.

**Atenção — transição para 0.1.30:** versões até 0.1.29 instalavam o `dmc-server.json` como componente comum, removido na desinstalação da versão antiga durante o upgrade. Ao atualizar de qualquer versão até 0.1.29 (inclusive) para 0.1.30 ou superior, o arquivo é resetado para o placeholder de fábrica uma última vez. Antes dessa atualização específica:

1. Copie `C:\Program Files\Anducore\DMC Server\dmc-server.json` para um local temporário.
2. Execute a atualização normalmente.
3. Restaure o arquivo copiado por cima do placeholder e reinicie o serviço `DMCServer` (ou, alternativamente, anote `license_portal_url` e `license_public_key` e edite o placeholder após o upgrade).

Sem essa precaução, o servidor perde a configuração de licenciamento: a validação local do token falha ("licença local inválida ou adulterada") e a renovação fica indisponível até a correção, embora os dados em ProgramData permaneçam intactos.

Não é necessário informar `SERVERURL` ou `ENROLLMENTCODE` no upgrade de um agente já registrado. A instalação de uma versão mais antiga deve ser recusada pelo `MajorUpgrade`.

### 8.1 Teste de upgrade real — obrigatório na validação de release

Desde a 0.5.0, todo candidato a release Windows precisa passar pelo teste de upgrade real em máquina local ou VM **antes** da publicação. O canal de atualização remota da frota usa o mesmo MSI, então uma regressão aqui compromete todos os dispositivos:

1. Gere os MSIs da versão anterior `N` e da candidata `N+1` (ambos com o script de build, que embute recurso de versão Win32 nos binários — obrigatório para a substituição por comparação de versão do MSI).
2. Instale `N` silenciosamente **sem propriedades de enrollment** — a instalação precisa terminar com exit 0 e serviço `DMCAgent` em Running mesmo sem configuração nenhuma (o agente permanece ativo aguardando configuração; um agente que encerra sem config faz o MSI reverter tudo com erro 1920/1603 — regressão corrigida na 0.5.0, ver `docs/decisions/problemas-e-solucoes.md`).
3. Verifique `(Get-Item 'C:\Program Files\Anducore\DMC Agent\dmc-agent.exe').VersionInfo.FileVersion` — deve ser `N`.
4. Instale `N+1` por cima, silenciosamente, sem repassar propriedades. Exit code precisa ser 0.
5. Verifique que o `FileVersion` do binário agora é `N+1`, o serviço está Running e o helper `dmc-stream-h264.exe` continua presente.
6. Desinstale e confirme remoção limpa.

Armadilhas conhecidas de metodologia de teste:

- **Códigos de enrollment são de uso único** — reutilizar um código já consumido deixa o agente em retry infinito sem jamais gravar configuração, envenenando silenciosamente o cenário de teste. Use código fresco ou nenhum.
- Em upgrades silenciosos, as propriedades de registro (`SERVERURL` etc.) são regravadas com os valores da linha de comando — ou vazios, se omitidas. Para agentes já registrados isso é inócuo porque a configuração real vive em `C:\ProgramData\Anducore\DMC\Agent\` e tem precedência, mas a instalação inicial de teste deve usar as propriedades quando o objetivo for validar enrollment.


## 9. Terminal remoto e execução de comandos

A partir da versão 0.1.14, dispositivos Windows aprovados, online e com agente 0.1.14 ou superior podem receber terminal interativo e comandos não interativos pela página de detalhes do dispositivo.

Na versão 0.1.41, a página de detalhes passou a ser uma área de trabalho dedicada aberta em nova guia do navegador. `Monitor de recursos` abre como guia padrão com CPU, memória, rede, gráficos, discos e interfaces; `Comando remoto` e `Terminal remoto` abrem como guias internas persistentes. O terminal embutido permite escolher shell/contexto e conectar na própria guia, com opção de abrir a rota/janela dedicada legada quando uma janela separada for preferível.

Requisitos operacionais:

- dispositivo aprovado e `Online`;
- sistema operacional Windows;
- agente 0.1.14 ou superior para terminal SYSTEM e comandos remotos;
- agente 0.1.17 ou superior para terminal no contexto de usuário informado;
- usuário autenticado com MFA válida e autorização efetiva `terminal`/`command` no dispositivo; administradores são irrestritos, operator depende de concessão/exceção desde a 0.2.24 e viewer não executa essas ações;
- agente 0.2.24 ou superior quando a política global de indicação/consentimento local estiver em `notify` ou `consent`.

O terminal remoto usa ConPTY no agente e xterm.js no navegador. Ele preserva entrada, saída ANSI/VT, aplicativos de tela cheia e redimensionamento de colunas/linhas em tempo real, aproximando o comportamento de um terminal local do Windows. Shells disponíveis:

- Windows PowerShell (`powershell`), padrão;
- CMD (`cmd`);
- PowerShell 7 (`pwsh`), quando instalado no dispositivo.

O terminal pode ser aberto em dois contextos:

- **SYSTEM**: executa no contexto do serviço do agente, inicialmente `LocalSystem`. É adequado para administração profunda do Windows, mas não carrega perfil, PATH nem aplicativos instalados exclusivamente para um usuário interativo.
- **Usuário informado**: executa no contexto da conta local ou de domínio informada pelo operador. O agente carrega o perfil e o ambiente dessa conta, aproximando o comportamento de um terminal local, incluindo aliases e instalações por usuário. Em contas administradoras, esta primeira versão não contorna o token filtrado por UAC; use SYSTEM quando a operação exigir privilégio administrativo direto.

No modo usuário, a senha é informada a cada conexão, enviada apenas no primeiro frame WebSocket da sessão e encaminhada ao agente em memória. Ela não é persistida pela interface, pelo servidor ou pelo agente e nunca aparece na auditoria; a auditoria registra somente contexto e usuário-alvo. Se a interface estiver sem HTTPS, o aviso da tela deve ser tratado seriamente porque a rede entre navegador, servidor e agente precisa ser confiável. Abertura e encerramento são registrados em auditoria. Há limite inicial de 4 sessões simultâneas por dispositivo. Desde a versão 0.2.24, a política global do servidor pode indicar localmente a sessão sem bloquear ou exigir consentimento explícito de usuário presente na sessão gráfica antes da conexão; em modo de consentimento, ausência de sessão gráfica, erro do mecanismo local, recusa ou timeout bloqueiam a abertura. Quando a plataforma/sessão oferece mecanismo adequado, o agente tenta manter indicação visível durante a sessão.

Para o `winget`, o agente localiza o pacote real do Desktop App Installer em `C:\Program Files\WindowsApps` sem importar PATH controlado por usuários comuns para um shell privilegiado. A partir da versão 0.1.18, ele também prepara um launcher não empacotado em `C:\Program Files\Anducore\DMC Agent\winget-unpackaged`, copiando os arquivos já instalados, e o coloca antes dos aliases por usuário no PATH remoto. Esse modo faz o índice da fonte ser mantido como arquivo local do contexto em execução, evitando a implantação MSIX por usuário que falha em sessões criadas por serviços. Operações do winget continuam sendo executadas na perspectiva do contexto escolhido; use o modo usuário quando for necessário reproduzir a sessão de uma conta específica e SYSTEM quando a operação exigir administração do Windows. Recursos do winget que dependam de componentes MSIX além do núcleo de linha de comando podem continuar limitados pelo próprio Windows.

Validação rápida do terminal:

1. clique no nome do dispositivo na lista e confirme a abertura da área dedicada em nova guia do navegador;
2. abra o recurso `Terminal remoto`, mantenha `Windows PowerShell` selecionado, escolha o contexto **SYSTEM** e clique em `Conectar`;
3. aguarde o prompt aparecer na guia interna;
4. execute `echo %COMPUTERNAME%` no CMD ou `$env:COMPUTERNAME` no PowerShell;
5. execute `winget --version` e confirme que o executável é localizado também no contexto SYSTEM; se houver rede, execute `winget search microsoft.powershell --accept-source-agreements` e confirme que a fonte responde sem `Falha ao pesquisar origem`;
6. alterne para `Monitor de recursos` e volte ao terminal, confirmando que a sessão continua aberta e o conteúdo não foi reiniciado;
7. redimensione a janela do navegador e confirme que o layout do terminal acompanha;
8. teste um aplicativo interativo simples compatível com console;
9. encerre a sessão e abra outra no contexto **Usuário informado**, com uma conta de teste autorizada, confirmando `whoami`, o perfil/PATH do usuário, a ausência da senha na auditoria e, se houver rede, a listagem de `winget upgrade` sem falha da fonte `winget`;
10. use `Abrir em nova janela` para validar também a rota/janela dedicada legada e confirme conexão, redimensionamento e encerramento nela;
11. clique em `Encerrar terminal` e confirme os eventos na página de auditoria.

A execução remota de comandos é não interativa e adequada para ações pontuais com saída capturada. Ela oferece timeout de 1 a 300 segundos, captura stdout/stderr em UTF-8 sempre que o shell cooperar e encerra a árvore de processos quando o tempo expira. Resultados permanecem consultáveis por até 10 minutos no processo do servidor. Há limite inicial de 8 comandos simultâneos por dispositivo. Solicitações e conclusões são registradas em auditoria. A mesma política de indicação/consentimento local se aplica antes do envio do comando; o conteúdo do comando não aparece no aviso local porque pode conter segredos.

Validação rápida de comandos:

1. abra a área dedicada do dispositivo, clique no recurso `Comando remoto` e selecione `CMD`;
2. execute `echo DMC_TESTE & hostname` com timeout 30;
3. confirme `completed`, código de saída 0, stdout com `DMC_TESTE` e o hostname;
4. execute `exit 7` e confirme código de saída 7;
5. execute um comando longo com timeout baixo e confirme estado `timeout`;
6. confira os eventos correspondentes na página de auditoria.

### Captura estática da área de trabalho

A partir da versão 0.2.26, dispositivos Windows aprovados/online podem gerar uma captura JPEG única e sob demanda da sessão gráfica ativa pelo recurso **Área de trabalho remota**. Esta etapa não é desktop remoto interativo: não há streaming contínuo, mouse/teclado, seleção individual de monitor nem modo unattended próprio. O agente escolhe uma sessão interativa com usuário pelas APIs WTS e executa um helper dentro dela para captura GDI da área virtual completa; telas bloqueadas, desktops seguros de credenciais/UAC e ausência de sessão falham explicitamente em vez de produzir imagem incorreta.

Requisitos operacionais:

- agente Windows 0.2.26 ou superior;
- sessão gráfica desbloqueada com usuário;
- usuário autenticado com autorização efetiva `desktop`; administradores são irrestritos, operator depende de concessão/exceção e viewer não recebe a permissão nesta etapa;
- política global de indicação/consentimento local satisfeita antes da captura.

Validação rápida em laboratório ou com usuário avisado:

1. abra **Área de trabalho remota**, escolha dimensão/qualidade e confirme conscientemente a captura;
2. confirme estado concluído, JPEG exibido, dimensões finais/originais, tamanho, duração e mecanismo `windows_gdi_session_helper`;
3. confirme que uma segunda solicitação simultânea no mesmo dispositivo é recusada e que a imagem expira do servidor após poucos minutos;
4. bloqueie a estação e repita a captura, confirmando falha explícita sem imagem;
5. valide aviso/consentimento local conforme a política configurada, recusa/timeout no modo de consentimento e bloqueio de usuário sem concessão/exceção;
6. verifique `device.desktop_capture_requested`, `device.desktop_capture_finished` e `device.desktop_capture_image_accessed` na Auditoria. Baixar ou abrir o JPEG em nova guia é uma decisão do operador e cria/exibe uma cópia sensível fora da retenção curta do servidor.

### Desktop remoto interativo e seleção de monitores

O streaming interativo existe desde as versões 0.5.x/0.6.x e, a partir da versão 0.7.8, agentes Windows permitem escolher antes da sessão entre monitor primário, um monitor individual da topologia atual ou todos os monitores. A seleção é fixa durante a sessão; para controlar outro monitor, encerre e inicie uma nova visualização. O modo de todos os monitores usa a moldura retangular da área virtual e pode conter espaços vazios em topologias não retangulares.

Requisitos operacionais adicionais:

- agente Windows 0.7.8 ou superior para seleção explícita;
- autorização efetiva `desktop` para visualizar e `desktop_control` para habilitar mouse/teclado;
- inventário de displays atualizado no console, usado somente para apresentação — o agente revalida a topologia viva ao iniciar e durante a captura.

Validação recomendada em estação com pelo menos dois monitores:

1. no inventário do dispositivo, confirme posição `(x,y)`, resolução, primário, DPI/escala e identificador operacional de cada monitor;
2. inicie uma sessão no monitor primário, habilite o controle e valide clique, arraste, rolagem, digitação e posição do cursor remoto;
3. repita em um monitor secundário individual, preferencialmente posicionado à esquerda ou acima do primário para produzir coordenadas negativas, e confirme que os cliques caem exatamente na janela visível;
4. use escalas diferentes por monitor, por exemplo 100% e 150%/175%, e confirme alinhamento de cliques e cursor em pixels reais;
5. inicie o modo de todos os monitores e confirme enquadramento, leitura da moldura, input em cada monitor e comportamento correto nos espaços vazios;
6. desconecte ou desative o monitor selecionado durante uma sessão de teste e confirme falha explícita/bloqueio de input em vez de deslocamento silencioso para outra área;
7. em agente anterior à 0.7.8, confirme que o console não oferece seleção explícita e que o servidor recusa pedidos explícitos incompatíveis;
8. verifique início/fim da sessão na auditoria com a seleção registrada.

Validação opcional de consentimento/indicação local em laboratório:

1. em **Configurações**, selecione indicação local sem bloqueio e execute um comando com um usuário autorizado em um dispositivo com sessão gráfica ativa, confirmando o aviso local e a execução imediata;
2. altere para exigir consentimento, execute outro comando e confirme que nada inicia antes da aprovação local; depois repita recusando ou deixando expirar e confirme falha fechada/auditoria;
3. abra um terminal no modo de consentimento, aprove localmente e confirme a indicação persistente durante a sessão quando a sessão gráfica/plataforma oferecer suporte;
4. verifique bloqueio esperado ao executar com usuário sem exceção/concessão aplicável e a impossibilidade de viewer receber acesso efetivo;
5. retorne a política ao modo desejado após o teste. A validação automatizada cobre regras e protocolo, mas o comportamento visual varia conforme sessão/ambiente gráfico.

Limitações iniciais:

- o terminal não executa dentro da sessão interativa de um usuário logado; desktop remoto interativo/controle de sessão continua em fase posterior, embora já exista captura estática sob demanda desde a 0.2.26;
- copiar/colar depende das capacidades do navegador e do xterm.js, como no terminal web local;
- não há replay/gravação de conteúdo digitado ou exibido no terminal; a auditoria registra metadados da sessão, não um vídeo/transcrição completa;
- saídas de comandos são limitadas a 256 KiB por fluxo no agente, com indicação de truncamento;
- execução de scripts versionados/aprovados ainda será implementada; desde a 0.2.24/0.2.26 existe RBAC granular próprio para terminal/comandos/área de trabalho, mas não há ainda encerramento local pelo usuário, timeout de inatividade, gravação/transcrição nem consentimento distinto por usuário/grupo/dispositivo.

### Exploração e transferência de arquivos

A partir da versão 0.1.39, dispositivos Windows e Linux aprovados/online com agente 0.1.39 ou superior podem ser navegados pelo explorador de arquivos. Na versão 0.1.40, esse explorador deixou de ser uma página global e passou a ser um recurso da área de trabalho dedicada do dispositivo: clique no nome de um dispositivo para abrir sua nova guia, acione **Explorador de arquivos** e use o painel esquerdo já aberto no dispositivo atual. O painel direito permanece vazio até que outro dispositivo online seja escolhido. Cada painel mostra pastas à esquerda e arquivos à direita; arquivos e pastas podem ser arrastados entre os painéis. Desde a versão 0.1.43, pastas viram trabalhos recursivos persistentes no servidor, que expande a árvore, cria diretórios e enfileira arquivos individualmente sem depender da guia do navegador.

Validação rápida em laboratório:

1. mantenha dois agentes 0.1.39 ou superiores aprovados e online, pelo menos um deles Windows neste runbook;
2. na lista de dispositivos, teste ordenação por pelo menos nome, status e último contato;
3. clique no nome do dispositivo Windows, confirme a abertura de nova guia do navegador e verifique o **Monitor de recursos** aberto por padrão;
4. abra **Terminal remoto** e **Explorador de arquivos**, alterne entre as guias internas e confirme que o estado/sessão não é reiniciado a cada alternância; clicar de novo no botão de um recurso já aberto deve apenas ativar sua guia;
5. no explorador, selecione o segundo dispositivo no painel direito e navegue até diretórios de teste;
6. crie uma pasta nova, renomeie-a e exclua-a vazia, confirmando os resultados nos painéis;
7. crie um arquivo pequeno na origem e arraste-o para o painel de destino ou use a seta central; acompanhe a transferência na parte inferior pelos estados `queued`/`running` até `completed`;
8. crie uma pasta de teste com subpasta e arquivos pequenos, arraste-a para o outro painel e acompanhe a seção **Cópias de pastas** até `completed`; confirme criação recursiva e hashes no destino, inclusive após fechar e reabrir a guia durante a operação;
9. compare tamanho e SHA-256 de arquivos no destino, por exemplo com `Get-FileHash` no Windows ou `sha256sum` no Linux;
10. tente copiar novamente sem marcar substituição e confirme erro de arquivo existente;
11. marque substituição e confirme que o conteúdo é atualizado;
12. copie um arquivo maior e teste cancelamento, confirmando que nenhum arquivo final parcial nem `.dmctransfer-*.tmp` permanece no destino;
13. verifique `device.files_listed`, `device.file_operation`, `device.file_copy_requested`, `device.file_copy_finished`, `device.file_transfer_requested`, `device.file_transfer_requeued`/`device.file_transfer_resumed`/`device.file_transfer_resume_rejected` quando aplicáveis e `device.file_transfer_finished` em **Auditoria**;
14. opcionalmente, deixe um dos agentes offline antes de criar a transferência e confirme que ela permanece `queued`; ao reconectar o agente, a fila persistente deve iniciar a transferência automaticamente;
15. reinicie o servidor durante uma transferência maior e confirme que, após o retorno do serviço e dos agentes, o item volta à fila e retoma do progresso validado em agentes 0.2.4+ — ou reinicia do zero em agentes antigos/validação inválida; o histórico final permanece consultável na própria tela;
16. opcionalmente, reinicie o servidor durante a expansão de uma pasta grande e confirme que o trabalho recursivo volta a expandir/enfileirar diretórios pendentes após o retorno do serviço e dos agentes.

Limitações atuais: links simbólicos são ignorados e contabilizados na cópia recursiva; a expansão é limitada a 32 níveis e 5000 entradas por listagem; não há pausa manual nem limite de banda. Transferências agente-agente entre agentes 0.2.4 ou superior retomam bytes já confirmados após validação criptográfica do temporário; agentes anteriores ou validação inválida reiniciam do zero. Upload/download direto do navegador já existe, mas depende da conexão HTTP ativa e não possui fila durável/retomada. Agentes em versões anteriores exibem indisponibilidade até serem atualizados.

## 10. Autoatualização do servidor Windows

A partir da versão 0.1.31, uma instalação Windows x64 ativada pode ser atualizada pela própria interface administrativa quando o portal comercial publicar um MSI mais novo no canal estável. O aviso aparece no dashboard e em **Configurações**. A ação nunca é automática nesta etapa: um administrador precisa clicar em atualizar e confirmar a versão exata.

Fluxo de validação em laboratório:

1. mantenha o portal-api com o catálogo de artefatos da versão nova publicado, incluindo `update_signature` no artefato `server` Windows x64;
2. instale ou mantenha um servidor da versão anterior já ativado no portal;
3. abra o dashboard ou **Configurações** e confirme o aviso de versão disponível;
4. clique em `Atualizar servidor` e confirme a operação;
5. acompanhe na própria interface o progresso persistido do download/verificação/backup e a tela de espera da instalação; o download exibe bytes e percentual, enquanto backup, instalação MSI e reinício são indeterminados porque o Windows Installer não publica um percentual confiável ao servidor;
6. quando a nova versão responder online, confirme o aviso bloqueante de recarregamento para carregar os arquivos atualizados da interface;
7. depois do recarregamento, confirme a nova versão no cabeçalho e em `GET /api/v1/health`;
8. verifique na página de auditoria os eventos `server.update_available`, `server.update_requested` e `server.update_installer_started`.

Quando a atualização está vinculada a uma **versão contratual do EULA diferente da aceita pela instalação**, o console exibe `contract_changed`, avisa que a versão exige aceite contratual e o diálogo de confirmação mostra a versão e o link imutável `contract_url` — confirmar nesse aviso envia o aceite (`contract_version` no apply), que o servidor persiste como `accepted_contract_version` e registra no evento de auditoria `server.contract_version_accepted`. O servidor rejeita `apply` sem esse aceite, e a URL contratual só é aceita quando aponta para a página de contrato do portal de licenciamento configurado. A versão aceita inicial é a embutida no instalador (o aceite dado na tela do EULA da instalação).

Antes de iniciar o MSI, o servidor valida anti-rollback, assinatura Ed25519, SHA-256 e tamanho do pacote e cria um backup completo `.dmcbackup` criptografado em `C:\ProgramData\Anducore\DMC\Server\server-updates\rollback\`. A senha aleatória fica no arquivo `.key` correspondente, protegida por permissões locais restritas a SYSTEM/administradores, para recuperação de contingência. Esse arquivo não substitui exportação manual/agendada de backup com senha controlada pelo administrador.

Logs e arquivos úteis:

```text
C:\ProgramData\Anducore\DMC\Server\server-updates\logs\
C:\ProgramData\Anducore\DMC\Server\server-updates\rollback\
C:\ProgramData\Anducore\DMC\Server\logs\dmc-server.log
```

Se o servidor reiniciar sem concluir a instalação, o estado persistido passa a indicar falha e a interface orienta a revisão do log do Windows Installer. Verifique primeiro o log específico em `server-updates\logs` e o estado do serviço `DMCServer`. Não execute uma segunda atualização antes de entender se o MSI anterior foi aplicado parcialmente.

Se a falha impedir o servidor/interface de operar e for necessário restaurar o backup local de contingência, pare o serviço e use o próprio executável instalado em terminal elevado, informando o backup e o arquivo `.key` correspondente. A restauração é destrutiva para o banco atual e exige a confirmação textual `RESTAURAR`:

```powershell
Stop-Service DMCServer
& "C:\Program Files\Anducore\DMC Server\dmc-server.exe" `
  -config "C:\Program Files\Anducore\DMC Server\dmc-server.json" `
  -restore-backup "C:\ProgramData\Anducore\DMC\Server\server-updates\rollback\<arquivo>.dmcbackup" `
  -restore-key-file "C:\ProgramData\Anducore\DMC\Server\server-updates\rollback\<arquivo>.dmcbackup.key" `
  -restore-confirm RESTAURAR
Start-Service DMCServer
```

O comando valida senha, autenticidade, checksums e integridade do SQLite, aplica migrações compatíveis e cria um snapshot temporário do estado atual para rollback automático se a restauração falhar. Depois de recuperar o serviço, preserve ou descarte conscientemente os arquivos de contingência.

Limitações iniciais:

- este runbook cobre Windows x64; Linux `amd64`/`arm64` possui fluxo equivalente por helper systemd a partir da versão 0.2.8, documentado em `docs/runbooks/instalacao-servidor-linux.md`; demais plataformas continuam sem suporte;
- não há anéis, agendamento, janela de manutenção nem aplicação sem confirmação do administrador;
- não há rollback automático garantido se o Windows Installer falhar parcialmente; o backup de contingência é o mecanismo de recuperação manual;
- o servidor instalado precisa ter a chave pública de assinatura de atualização embutida/configurada e credencial de instalação válida;
- a versão 0.1.31 é a primeira que contém o cliente de autoatualização; servidores em versões anteriores precisam ser atualizados manualmente para 0.1.31 ou superior, e o fluxo automatizado só poderá ser exercido ponta a ponta quando uma versão futura for publicada no portal.

## 11. Atualização remota de agentes Windows e Linux

A partir da versão 0.1.4, o MSI do servidor embute o MSI correspondente do agente Windows x64 e um manifesto assinado com Ed25519. A partir da versão 0.1.41, o MSI do servidor também embute DEBs Linux `amd64`/`arm64` e manifestos assinados por arquitetura. Quando o servidor é atualizado, a interface passa a oferecer atualização para agentes compatíveis e desatualizados conforme o sistema operacional e a arquitetura informados pelo agente.

A partir da versão 0.1.14, a página **Configurações** também possui a opção global `Atualização automática dos agentes`. Ela fica desativada por padrão em novas instalações e em instalações atualizadas que ainda não tenham essa configuração gravada. Quando um administrador a ativa, sempre que um agente aprovado, compatível e desatualizado se conectar, o servidor envia automaticamente o comando de atualização pelo canal do agente. Se um autorregistro pendente já estiver conectado quando for aprovado, a mesma verificação automática é executada imediatamente após a aprovação. O botão manual por dispositivo continua disponível para intervenção pontual.

Requisitos para atualização remota manual ou automática:

- dispositivo aprovado, não pendente;
- sistema operacional Windows ou Linux com arquitetura possuindo pacote embutido no servidor;
- agente Windows na versão 0.1.4 ou superior, porque versões anteriores não possuem receptor do comando remoto;
- agente Linux na versão 0.1.41 ou superior, porque versões anteriores não possuem receptor do comando remoto nem informam arquitetura operacional ao servidor;
- versão do agente inferior à versão do pacote compatível embutido no servidor.

Para o botão manual aparecer, o dispositivo também precisa estar `Online`. Na atualização automática, o comando é enviado logo após a autenticação da conexão do agente, sem depender do primeiro heartbeat dessa conexão.

Importante: um agente Windows 0.1.3 ou anterior precisa ser atualizado manualmente uma vez com o MSI 0.1.4 ou superior. Um agente Linux anterior a 0.1.41 precisa ser atualizado uma vez pelo DEB manual ou pela instalação remota SSH com servidor 0.1.41 ou superior; essa reinstalação controlada preserva `/etc/dmc/dmc-agent.json` existente. Depois disso, atualizações futuras podem ser solicitadas remotamente pela interface ou aplicadas automaticamente se a opção global estiver ativada.

Fluxo operacional manual:

1. instale/atualize o servidor com o MSI mais novo;
2. abra o painel web;
3. localize o dispositivo Windows ou Linux online;
4. clique em `Atualizar para X.Y.Z`;
5. confirme a operação;
6. aguarde o dispositivo ficar offline e retornar online;
7. confirme que a coluna `Agente` passou a exibir a nova versão e que o mesmo dispositivo continua aprovado, sem duplicidade.

Fluxo operacional automático:

1. instale/atualize o servidor com o MSI mais novo;
2. abra **Configurações** no painel web;
3. marque `Atualização automática dos agentes` e aguarde a confirmação de salvamento;
4. reinicie o serviço/agente ou aguarde a próxima reconexão natural de um agente desatualizado;
5. aguarde o dispositivo ficar offline durante a instalação e retornar online;
6. confirme que a coluna `Agente` passou a exibir a nova versão;
7. se desejar manter o comportamento somente durante uma janela de atualização, desmarque a opção ao final.

O agente executa as seguintes verificações antes de instalar:

- a versão alvo precisa ser mais nova que a atual;
- o manifesto precisa ter assinatura Ed25519 válida para a chave pública embutida no agente;
- o arquivo precisa ser baixado do mesmo servidor configurado no agente;
- SHA-256 e tamanho precisam corresponder exatamente ao manifesto.

Arquivos úteis no dispositivo Windows durante a atualização:

```text
C:\ProgramData\Anducore\DMC\Agent\updates\
C:\ProgramData\Anducore\DMC\Agent\updates\apply-agent-update.log
```

Arquivos úteis no dispositivo Linux durante a atualização:

```text
/var/lib/dmc-agent/updates/
/var/lib/dmc-agent/updates/apply-agent-update.log
```

Se a instalação falhar, o script auxiliar tenta reiniciar o serviço antigo `DMCAgent` no Windows ou `dmc-agent.service` no Linux. Verifique os logs acima e o log normal do agente. A solicitação e os estados reportados também ficam na página Auditoria do servidor. No Linux, a instalação é executada por uma unidade transient do systemd, porque o próprio `dpkg`/`postinst` pode interromper e reiniciar o serviço do agente durante a atualização.

Limitações desta implementação:

- a atualização automática ocorre na conexão do agente ou imediatamente após aprovação de um agente já conectado, mas não possui agendamento, anéis, rollout faseado ou seleção de grupos;
- não há rollback automático garantido para uma instalação MSI/DEB que falhe parcialmente;
- o pacote é assinado com chave Ed25519 de conteúdo/manifesto, mas o MSI ainda não possui assinatura Authenticode e o DEB não pertence a um repositório APT assinado;
- o fluxo Windows foi projetado inicialmente para x64; o fluxo Linux cobre os pacotes `amd64`/`arm64` produzidos pelo build oficial.

## 12. Instalação remota assistida de agentes (push)

Desde a versão 0.1.32, o servidor pode instalar o agente remotamente em dispositivos Windows e Linux pela interface administrativa, na página **Implantação remota** (`#/implantacao`), restrita a administradores.

### Pré-requisitos nos destinos Windows

- WinRM habilitado e alcançável a partir do servidor: `winrm quickconfig` no destino, ou habilitação por GPO; portas TCP 5985 (HTTP) ou 5986 (HTTPS) liberadas no firewall.
- Credencial com permissão de administrador local no destino (conta local ou de domínio no formato `DOMINIO\usuario` ou `usuario@dominio`).
- Autenticação NTLM é o padrão e funciona sobre HTTP porque as mensagens são criptografadas no nível WinRM; autenticação Basic só é aceita pelo servidor quando HTTPS estiver selecionado.
- Em redes workgroup, contas locais diferentes de Administrator podem ser afetadas por restrições de token remoto (LocalAccountTokenFilterPolicy); valide no laboratório antes de uso amplo.

### Pré-requisitos nos destinos Linux

- SSH habilitado e alcançável (porta TCP 22 por padrão).
- Usuário `root` direto, ou usuário com `sudo` — sem senha (`NOPASSWD`) ou com a mesma senha usada na autenticação por senha.
- O pacote DEB da arquitetura correspondente precisa estar no diretório de atualizações do servidor. Em servidores Windows instalados pela versão 0.1.41 ou superior, os pacotes oficiais `amd64`/`arm64` já são embutidos em `C:\Program Files\Anducore\DMC Server\updates\linux\`. Em servidores mais antigos ou quando um artefato precisar ser substituído manualmente, copie os arquivos oficiais verificados por SHA-256 para `updates\linux\amd64\` e `updates\linux\arm64\`, criando as subpastas se necessário. A página de implantação avisa quais pacotes foram encontrados.

### Procedimento

1. Abra **Implantação remota** no menu lateral.
2. Informe o **endereço do servidor para os agentes** — é o endereço pelo qual os dispositivos de destino alcançarão este servidor DMC, não necessariamente o endereço usado no seu navegador.
3. Liste os dispositivos (nome ou IP), escolhendo o sistema operacional de cada um; a porta padrão é automática (5985/5986 no Windows, 22 no Linux).
4. Para cada alvo Linux, informe o fingerprint SHA-256 da host key SSH ou use **Descobrir** para consultá-lo sem autenticação. A descoberta facilita o preenchimento, mas não é prova de identidade por si só: confira o fingerprint por um canal confiável antes de implantar. Desde a versão 0.2.24, alvo SSH sem fingerprint é rejeitado e divergência da chave apresentada bloqueia a conexão; o fingerprint aprovado é persistido por não ser segredo.
5. Preencha as credenciais compartilhadas de cada sistema presente no lote. As credenciais são efêmeras: usadas apenas durante a execução, nunca gravadas no servidor, e os campos são limpos na interface após o envio.
6. Inicie o lote e acompanhe o progresso individual por dispositivo: conexão, cópia do pacote, instalação e verificação do serviço.
7. Ao final, aprove os novos dispositivos na fila normal de **Dispositivos**; a instalação remota nunca aprova automaticamente e nenhuma licença é consumida antes da aprovação.

Notas operacionais:

- Um lote executa até cinco instalações simultâneas e, no máximo, 100 alvos; para instalar em um único dispositivo, use um lote com uma linha.
- O servidor cria automaticamente um código de ativação dedicado por lote (usos limitados à quantidade de alvos, validade de 24 horas); não é necessário gerar códigos manualmente.
- Desde a versão 0.2.22, o método WinRM copia o pacote por **pull**: o destino baixa o MSI diretamente do endpoint público `/api/v1/agent-updates/windows/x64/download` do servidor DMC e verifica tamanho e SHA-256 do manifesto assinado antes de instalar. Por isso, além do WinRM, o destino precisa alcançar o endereço HTTP/HTTPS do servidor informado no lote — a mesma conectividade exigida depois para o autorregistro do agente. Até a versão 0.2.21, o MSI era transmitido pelo stdin do canal WinRM, o que tornava a cópia inviavelmente lenta ou paralisada; detalhes em `docs/decisions/problemas-e-solucoes.md` e no ADR `0002`.
- Desde a versão 0.2.22, um lote em andamento pode ser cancelado pelo botão **Cancelar lote** no acompanhamento ou por `POST /remote-deployments/{id}/cancel`. Alvos ainda não iniciados nunca executam; alvos em andamento são interrompidos na melhor oportunidade possível — se o `msiexec` já estiver rodando no destino, a instalação pode concluir mesmo assim, e o estado desses dispositivos deve ser verificado manualmente.
- Se o servidor reiniciar durante um lote, alvos pendentes/em andamento são marcados como interrompidos porque o resultado no dispositivo é incerto. Desde a versão 0.2.24, o acompanhamento oferece **Retomar lote**: informe as credenciais novamente e somente os alvos interrompidos voltam a executar no mesmo histórico, preservando sucessos e falhas já conhecidos. A retomada é manual e auditada; se o resultado do destino for duvidoso ou o lote não estiver no estado interrompido, use **Tentar novamente** ou verifique manualmente. Desde a versão 0.2.22, o próprio serviço do servidor pode ser reiniciado pela interface em **Configurações → Reiniciar o serviço do servidor** quando o processo executa como serviço do Windows ou sob systemd no Linux.
- O autorregistro do agente é assíncrono: mesmo com a instalação concluída, o dispositivo pode levar alguns segundos para aparecer como pendente.
- Em destinos Linux que já possuam `/etc/dmc/dmc-agent.json`, a instalação remota preserva esse arquivo e executa o DEB como upgrade, mantendo identidade e `device_id`; use esse caminho para migrar agentes Linux antigos uma única vez para uma versão com receptor de atualização.
- O pinning SSH da versão 0.2.24 protege contra substituição silenciosa da host key, mas a aprovação inicial continua dependendo de conferência humana: se o fingerprint for copiado de uma rede interceptada sem validação externa, um interceptador pode ser aprovado. Compare com console do provedor, acesso local, inventário confiável ou canal fora de banda.
- Para credenciais diferentes por dispositivo, crie lotes separados.

## 13. Desinstalação e limpeza

Desinstalar pelos aplicativos instalados do Windows ou por comando elevado:

```powershell
msiexec /x Anducore-DMC-Server-0.1.41-x64.msi /qn
msiexec /x Anducore-DMC-Agent-0.1.41-x64.msi /qn
```

A desinstalação remove executáveis, serviços e a regra de firewall do servidor. Os dados em `C:\ProgramData\Anducore\DMC\` são preservados intencionalmente para upgrade/reinstalação.

### 13.1 Proteção contra desinstalação por senha (agente 0.7.0+)

Quando o servidor tem proteção de desinstalação ativa para o dispositivo (senha global, de grupo ou individual), a desinstalação do **agente** exige senha:

- **interativa**: desinstalar pelos aplicativos instalados ou `msiexec /x` sem `/qn` abre a caixa de credenciais do Windows na sessão do usuário pedindo a senha de desinstalação; cancelar ou errar aborta a remoção sem tocar em nada;
- **silenciosa/automação**: passe a senha na propriedade `UNINSTALLPASSWORD`:

```powershell
msiexec /x Anducore-DMC-Agent-0.7.0-x64.msi /qn UNINSTALLPASSWORD="senha-definida-no-servidor"
```

A propriedade é ocultada dos logs do Windows Installer (`Hidden`). Senha incorreta ou ausente em modo silencioso falha imediatamente com erro de custom action — é o comportamento esperado da proteção, não um defeito do pacote. Qualquer senha válida de qualquer nível (global, grupo do dispositivo ou individual) autoriza. Com o dispositivo offline do servidor, a última senha recebida continua válida; se o recurso estiver desativado em todos os níveis, a desinstalação segue livre. Upgrades nunca pedem senha.

A alternativa administrativa é a **desinstalação remota** pela página do dispositivo no console — dispensa a senha local por ser decisão autenticada do próprio servidor.

**Validação de laboratório da proteção:**

1. Defina uma senha global ou de dispositivo no console e aguarde o agente sincronizar (ou reconecte-o).
2. `msiexec /x <pacote> /qn` sem senha deve falhar; o produto permanece instalado.
3. `msiexec /x <pacote> /qn UNINSTALLPASSWORD="errada"` deve falhar igualmente.
4. `msiexec /x <pacote> /qn UNINSTALLPASSWORD="correta"` deve remover normalmente.
5. Repita o passo 2 com o agente offline do servidor — a proteção continua valendo.

Para reiniciar completamente um laboratório, depois de desinstalar, remova manualmente:

```text
C:\ProgramData\Anducore\DMC\Server
C:\ProgramData\Anducore\DMC\Agent
```

Essa remoção apaga banco, administradores, dispositivos, identidades criptográficas e logs. Faça isso apenas em laboratório descartável.

## 14. Diagnóstico rápido

Servidor:

```powershell
Get-Service DMCServer
Get-Content "C:\ProgramData\Anducore\DMC\Server\logs\dmc-server.log" -Tail 100
Invoke-RestMethod http://127.0.0.1:8080/api/v1/health
Get-NetFirewallRule -DisplayName "Anducore DMC Server"
```

Agente:

```powershell
Get-Service DMCAgent
Get-Content "C:\ProgramData\Anducore\DMC\Agent\logs\dmc-agent.log" -Tail 100
Get-Content "C:\ProgramData\Anducore\DMC\Agent\dmc-agent.json"
Test-NetConnection SERVIDOR -Port 8080
```

Instalação:

```powershell
Get-Content dmc-server-install.log -Tail 100
Get-Content dmc-agent-install.log -Tail 100
```

### Código MFA não aceito

TOTP depende de o relógio UTC do servidor e do celular estarem sincronizados. O fuso horário exibido não importa, mas o deslocamento real do relógio sim. No servidor Windows, force sincronização em terminal elevado:

```powershell
w32tm /resync
```

Também verifique:

- digite somente os números; versões atuais ignoram espaços automaticamente;
- aguarde o código mudar e tente o novo código, se o anterior estiver quase expirando;
- se o Microsoft Authenticator tiver criado uma conta de tipo incorreto, remova-a e cadastre manualmente como conta TOTP usando o segredo exibido na tela;
- a conta deve usar SHA1, 6 dígitos e período de 30 segundos.

Se `w32tm /resync` informar que não há dados de hora disponíveis, teste `w32tm /stripchart /computer:a.ntp.br /samples:2 /dataonly`. Quando o stripchart responde mas a sincronização falha, verifique `MaxAllowedPhaseOffset` em `w32tm /query /configuration`. Um valor muito baixo, como `1`, faz o Windows rejeitar correções maiores. Para laboratório, ajuste para 300 segundos e sincronize:

```powershell
reg add "HKLM\SYSTEM\CurrentControlSet\Services\W32Time\Config" /v MaxAllowedPhaseOffset /t REG_DWORD /d 300 /f
w32tm /config /update
net stop w32time
net start w32time
w32tm /resync /rediscover
```

### 12.1 Método SMB/RPC (sem WinRM)

Para destinos Windows onde o WinRM não pode ser habilitado, a página de implantação oferece o método **SMB/RPC (sem WinRM)** no seletor de método de acesso das credenciais Windows:

1. O destino precisa ter o compartilhamento de arquivos ativo e a porta TCP 445 alcançável a partir do servidor DMC (o compartilhamento administrativo `C$` existe por padrão em Windows cliente e servidor);
2. A conta informada precisa ser administradora local do destino; em redes workgroup, contas locais diferentes de `Administrator` embutida são bloqueadas para acesso remoto pelo UAC — nesse caso, use a conta `Administrator` ou ajuste `LocalAccountTokenFilterPolicy` (DWORD 1) em `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System` no destino;
3. O método está disponível apenas quando o próprio servidor DMC executa em Windows, pois usa os clientes SMB/RPC nativos do sistema operacional;
4. O fluxo copia o MSI pelo compartilhamento `C$` para `C:\Windows\Temp\dmc-deploy`, cria um serviço temporário `dmcdeploy` via RPC do Service Control Manager e executa a instalação silenciosa; serviço, arquivos temporários e sessão são removidos ao final;
5. Se a instalação falhar, a mensagem do alvo indica o código de erro do MSI e a causa provável; o log completo do `msiexec` não é preservado no destino após a limpeza — em caso de falhas repetidas, execute a instalação manual com `/l*v` para diagnóstico.
