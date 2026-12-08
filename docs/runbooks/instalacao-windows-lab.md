# Runbook — laboratório Windows com instaladores MSI

Este runbook descreve como gerar, instalar, autorizar e atualizar a versão inicial do servidor DMC e do agente Windows em um laboratório isolado.

## 1. Limitações da versão de laboratório

Esta versão é funcional para validar arquitetura e fluxo operacional, mas ainda não é uma versão de produção:

- o servidor instala HTTP simples na porta TCP 8080, sem TLS;
- use `ALLOWINSECUREHTTP=1` somente em laboratório isolado;
- os MSIs ainda não são assinados digitalmente;
- o servidor executa inicialmente como `LocalSystem`; o endurecimento de conta de serviço será tratado antes da produção;
- não há ainda licenciamento, backup automatizado, terminal remoto ou atualização automática;
- os códigos de ativação gerados pela interface têm uso único.

Não exponha esta versão diretamente à internet.

## 2. Gerar os instaladores

Pré-requisitos na máquina de build:

- Go;
- Node.js/npm;
- .NET 8 Runtime ou SDK;
- acesso à internet na primeira execução, para baixar o WiX 6.0.2 do NuGet.

Na raiz do repositório:

```powershell
.\tools\dev.ps1 installer 0.1.3
```

ou diretamente:

```powershell
powershell -ExecutionPolicy Bypass -File .\tools\build-windows-installers.ps1 0.1.3
```

Artefatos gerados:

```text
dist\Anducore-DMC-Server-0.1.3-x64.msi
dist\Anducore-DMC-Server-0.1.3-x64.msi.sha256
dist\Anducore-DMC-Agent-0.1.3-x64.msi
dist\Anducore-DMC-Agent-0.1.3-x64.msi.sha256
```

Os arquivos `.sha256` permitem conferir a integridade depois de copiar os pacotes para as máquinas do laboratório. No Windows, compare o conteúdo do arquivo com a saída de:

```powershell
Get-FileHash .\Anducore-DMC-Server-0.1.3-x64.msi -Algorithm SHA256
```

A versão do MSI deve usar três partes numéricas, por exemplo `0.1.0`, `0.1.1` ou `0.2.0`.

## 3. Instalar o servidor Windows

Execute em um terminal elevado, no computador que será o servidor do laboratório:

```powershell
msiexec /i Anducore-DMC-Server-0.1.3-x64.msi /qn /l*v dmc-server-install.log
```

Para instalação interativa, execute o MSI sem `/qn`.

Importante: copie o MSI para um disco local do computador, como `C:\Temp\AnducoreDMC`, antes de instalar. Não execute a partir de unidade mapeada ou compartilhamento de rede; a instalação é processada também no contexto `SYSTEM`, que não enxerga unidades mapeadas do usuário e pode falhar com erro 2/arquivo não encontrado.

A instalação:

- copia o servidor para `C:\Program Files\Anducore\DMC Server\`;
- instala os arquivos da interface web em `web\`;
- registra e inicia o serviço Windows `DMCServer`;
- configura escuta HTTP em `0.0.0.0:8080`;
- cria uma regra de entrada no firewall do Windows para TCP 8080;
- usa o banco SQLite em `C:\ProgramData\Anducore\DMC\Server\dmc-server.db`;
- grava log do serviço em `C:\ProgramData\Anducore\DMC\Server\logs\dmc-server.log`.

Verifique:

```powershell
Get-Service DMCServer
Invoke-RestMethod http://127.0.0.1:8080/api/v1/health
```

Resposta esperada:

```json
{"database":"ok","status":"ok","version":"0.1.3"}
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

O código expira em 60 minutos e tem uso único. Para cada agente, gere um novo código nesta versão.

## 5. Instalar o agente Windows silenciosamente

Copie o MSI para um disco local do computador gerenciado e execute em terminal elevado:

```powershell
msiexec /i Anducore-DMC-Agent-0.1.3-x64.msi /qn `
  SERVERURL="http://SERVIDOR:8080" `
  ENROLLMENTCODE="COLE-O-CODIGO-AQUI" `
  ALLOWINSECUREHTTP=1 `
  /l*v dmc-agent-install.log
```

Observações:

- substitua `SERVIDOR` pelo IP ou nome DNS do servidor do laboratório;
- `ALLOWINSECUREHTTP=1` é obrigatório quando `SERVERURL` usa `http://`;
- quando houver HTTPS, use `https://servidor` e omita `ALLOWINSECUREHTTP` ou use `ALLOWINSECUREHTTP=0`;
- as propriedades são gravadas temporariamente no registro em `HKLM\SOFTWARE\Anducore\DMC\Agent` para o primeiro autorregistro;
- após o enrollment, o código é removido do registro e a identidade do dispositivo fica em `C:\ProgramData\Anducore\DMC\Agent\dmc-agent.json`;
- o serviço Windows instalado é `DMCAgent`;
- log do serviço: `C:\ProgramData\Anducore\DMC\Agent\logs\dmc-agent.log`;
- o autorregistro é assíncrono: o MSI pode instalar com sucesso mesmo quando o servidor está temporariamente indisponível ou o código está incorreto; o serviço continuará tentando até conseguir ou até a configuração ser corrigida.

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

## 6. Aprovar o dispositivo

Todo autorregistro entra inicialmente como:

```text
status: pending
grupo: PENDING_APPROVAL / Aguardando autorização
```

Enquanto estiver pendente, o dispositivo não é administrado e não deve consumir licença. No painel web:

1. localize o dispositivo na lista;
2. clique em `Aprovar`;
3. aguarde até aproximadamente 20 segundos, intervalo máximo do próximo heartbeat;
4. o status deve mudar para `Online`.

Se o agente for encerrado, o servidor deve marcá-lo como `Offline`.

Para rejeitar um autorregistro, clique em `Rejeitar`. Isso remove o registro temporário. Para remover um dispositivo já aprovado, use `Remover`.

## 7. Testar upgrade por MSI mais novo

Os pacotes usam `UpgradeCode` estável e `MajorUpgrade`. Para atualizar, gere um pacote com versão superior:

```powershell
.\tools\dev.ps1 installer 0.1.4
```

Depois instale normalmente por cima, em terminal elevado:

```powershell
msiexec /i Anducore-DMC-Server-0.1.4-x64.msi /qn /l*v dmc-server-upgrade.log
msiexec /i Anducore-DMC-Agent-0.1.4-x64.msi /qn /l*v dmc-agent-upgrade.log
```

O Windows Installer remove a versão anterior e instala a nova. Devem ser preservados:

- banco e dados do servidor em `C:\ProgramData\Anducore\DMC\Server\`;
- identidade e configuração do agente em `C:\ProgramData\Anducore\DMC\Agent\`.

Não é necessário informar `SERVERURL` ou `ENROLLMENTCODE` no upgrade de um agente já registrado. A instalação de uma versão mais antiga deve ser recusada pelo `MajorUpgrade`.

## 8. Desinstalação e limpeza

Desinstalar pelos aplicativos instalados do Windows ou por comando elevado:

```powershell
msiexec /x Anducore-DMC-Server-0.1.3-x64.msi /qn
msiexec /x Anducore-DMC-Agent-0.1.3-x64.msi /qn
```

A desinstalação remove executáveis, serviços e a regra de firewall do servidor. Os dados em `C:\ProgramData\Anducore\DMC\` são preservados intencionalmente para upgrade/reinstalação.

Para reiniciar completamente um laboratório, depois de desinstalar, remova manualmente:

```text
C:\ProgramData\Anducore\DMC\Server
C:\ProgramData\Anducore\DMC\Agent
```

Essa remoção apaga banco, administradores, dispositivos, identidades criptográficas e logs. Faça isso apenas em laboratório descartável.

## 9. Diagnóstico rápido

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
