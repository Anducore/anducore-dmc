# Runbook — instalação do servidor DMC em Linux

Este runbook descreve como instalar, validar, atualizar e remover o servidor DMC em Linux usando os pacotes DEB `amd64`/`arm64` e a unidade systemd `dmc-server.service`.

## 1. Escopo e limitações desta etapa

- O pacote é destinado inicialmente a Ubuntu Server 22.04/24.04 com systemd. Outras distribuições Debian-like podem funcionar, mas exigem validação própria antes de uso operacional.
- O artefato `amd64` é a plataforma Linux principal nesta etapa. O artefato `arm64` é gerado para validação e uso controlado em laboratório/VPS ARM64.
- O servidor executa com o usuário de sistema dedicado `dmc-server`, sem privilégio root. O console web, a API, o banco SQLite e os pacotes de atualização de agentes ficam disponíveis sem depender de sessão interativa.
- Não há repositório APT nem assinatura de repositório nesta etapa. Antes de instalar manualmente, verifique o SHA-256 publicado no portal ou no arquivo `.sha256` correspondente.
- A partir da versão 0.2.8, a autoatualização assistida do servidor também é suportada em Linux `amd64`/`arm64`: o servidor detecta a versão estável, avisa na interface e um administrador precisa confirmar a aplicação. Não há instalação sem intervenção humana, agendamento ou anéis nesta etapa. Servidores Linux 0.2.7 precisam fazer uma última migração manual para 0.2.8 ou superior; depois disso passam a ter o helper systemd de atualização. O upgrade manual por DEB verificado continua documentado como caminho de contingência e migração inicial.
- A implantação remota de agentes Windows por **SMB/RPC** continua exclusiva de servidores DMC executando em Windows. Em um servidor Linux, use WinRM para agentes Windows quando disponível e SSH para agentes Linux; valide o acesso de rede/credenciais do ambiente.
- O pacote não configura TLS nem firewall automaticamente. Em produção, coloque o serviço atrás de HTTPS/reverse proxy validado e ajuste `secure_cookies`, `public_url` e regras de firewall conforme a instalação. Onde houver firewall de host ativo, libere a porta TCP do console/API (padrão 8080) **e a porta UDP 49999** (canal de vídeo WebRTC do desktop remoto, configurável por `webrtc_udp_port`) — sem a UDP, toda sessão de vídeo falha com "a conexão de vídeo com o servidor falhou".

## 2. Artefatos e geração

O build completo da versão gera os DEBs do servidor junto com os demais instaladores:

```powershell
powershell -ExecutionPolicy Bypass -File tools/build-windows-installers.ps1 -Version <versão>
```

Artefatos esperados para a versão:

```text
dist/linux/<versão>/dmc-server_<versão>_amd64.deb
dist/linux/<versão>/dmc-server_<versão>_amd64.deb.sha256
dist/linux/<versão>/dmc-server_<versão>_amd64.deb.update.json
dist/linux/<versão>/dmc-server_<versão>_arm64.deb
dist/linux/<versão>/dmc-server_<versão>_arm64.deb.sha256
dist/linux/<versão>/dmc-server_<versão>_arm64.deb.update.json
```

O script `apps/dmc-server/packaging/linux/build-deb.sh` monta o DEB sem exigir `dpkg-deb` no computador de build, incluindo binário Linux, console web compilado e pacotes/manifestos de atualização dos agentes. Ele espera o payload completo gerado em `dist/packaging/server/`; por isso o caminho operacional recomendado é o build completo acima, não a execução isolada do script.

Antes de copiar ou instalar, confira o hash no Linux de destino:

```bash
sha256sum -c dmc-server_<versão>_amd64.deb.sha256
dpkg-deb --info dmc-server_<versão>_amd64.deb
dpkg-deb --contents dmc-server_<versão>_amd64.deb
```

Use o artefato `arm64` somente em máquina ARM64. Verifique com `uname -m`: `x86_64` corresponde a `amd64`; `aarch64` corresponde a `arm64`.

## 3. Instalação

Copie o DEB para um disco local do servidor Linux e instale:

```bash
sudo dpkg -i ./dmc-server_<versão>_amd64.deb
```

O `postinst`:

- cria o grupo/usuário de sistema `dmc-server` quando ausentes;
- cria `/etc/dmc-server` e `/var/lib/dmc-server`;
- copia a configuração inicial para `/etc/dmc-server/dmc-server.json` somente se ela ainda não existir;
- aplica propriedade/permissões restritas;
- habilita e reinicia `dmc-server.service`;
- habilita e reinicia `dmc-server-update-helper.path`, que monitora solicitações de atualização e executa `dmc-server-update-helper.service` somente quando uma atualização confirmada precisa ser aplicada.

Layout instalado:

| Caminho | Finalidade |
|---|---|
| `/opt/anducore/dmc-server/dmc-server` | executável do servidor |
| `/opt/anducore/dmc-server/web/` | console administrativo compilado |
| `/opt/anducore/dmc-server/updates/` | pacotes e manifestos de agentes distribuídos pelo servidor |
| `/etc/dmc-server/dmc-server.json` | configuração efetiva, preservada em upgrades |
| `/var/lib/dmc-server/` | banco SQLite, estado operacional e dados graváveis |
| `/lib/systemd/system/dmc-server.service` | unidade systemd principal |
| `/lib/systemd/system/dmc-server-update-helper.service` | helper root `oneshot` que valida novamente e instala o DEB assinado |
| `/lib/systemd/system/dmc-server-update-helper.path` | monitor systemd da solicitação de atualização |
| `/var/lib/dmc-server/server-updates/` | pacote baixado, backup local de contingência e resultado do helper; modo `0700` do usuário do serviço |
| `/var/lib/dmc-server-update-helper/` | área staging restrita a root usada somente durante a instalação |
| `/usr/share/doc/dmc-server/eula*` | documento contratual do EULA vinculado ao pacote e `eula.txt` com versão contratual e link imutável; presentes apenas em builds com versão contratual vigente |

Permissões esperadas:

- configuração: `root:dmc-server`, modo `0640`;
- diretório de dados: `dmc-server:dmc-server`, modo `0750`;
- banco criado pelo serviço: normalmente modo `0600` por causa do `UMask` da unidade;
- executável/pacotes/web: `root:root`, leitura pública conforme necessário, sem escrita pelo serviço.

## 4. Configuração inicial

A configuração padrão escuta em `0.0.0.0:8080` e usa `public_url` local de laboratório. Antes de uso por outros computadores, revise `/etc/dmc-server/dmc-server.json`:

```bash
sudo nano /etc/dmc-server/dmc-server.json
```

Campos que normalmente exigem atenção:

- `public_url`: URL que os administradores/agentes devem usar para alcançar a instalação;
- `secure_cookies`: use `true` somente quando o acesso real for HTTPS;
- `email_delivery` e campos SMTP: necessários para recuperação de senha por e-mail;
- `smtp_password_file`: preferível a `smtp_password` em produção. Se usar arquivo separado, mantenha-o legível pelo grupo `dmc-server`, por exemplo `root:dmc-server` modo `0640`;
- `license_portal_url`, `license_public_key` e `update_public_key`: os builds operacionais já embutem os valores públicos adequados; altere somente em laboratório ou orientação de suporte.

Depois de alterar a configuração:

```bash
sudo systemctl restart dmc-server.service
```

Se a distribuição usar `ufw` e o acesso remoto for desejado, permita explicitamente a porta escolhida somente depois de revisar TLS e exposição de rede:

```bash
sudo ufw allow 8080/tcp
```

Não exponha o serviço HTTP diretamente à internet nesta fase. Prefira rede interna, VPN ou reverse proxy HTTPS validado.

## 5. Validação pós-instalação

Execute no servidor:

```bash
systemctl is-enabled dmc-server.service
systemctl is-active dmc-server.service
systemctl status dmc-server.service --no-pager
curl http://127.0.0.1:8080/api/v1/health
curl http://127.0.0.1:8080/api/v1/bootstrap/status
/opt/anducore/dmc-server/dmc-server -version
journalctl -u dmc-server.service -n 80 --no-pager
```

Também valide usuário e permissões:

```bash
ps -o user,group,comm,args -p "$(systemctl show dmc-server.service -p ExecMainPID --value)"
stat -c '%U:%G %a %n' /etc/dmc-server/dmc-server.json /var/lib/dmc-server /var/lib/dmc-server/dmc-server.db
```

Resultado esperado:

- serviço `active` e `enabled`;
- processo executando como `dmc-server:dmc-server`;
- health retornando `status: ok`, `database: ok` e a versão instalada;
- console em `http://<servidor>:8080` acessível a partir da rede autorizada.

No primeiro acesso ao console:

1. crie o administrador inicial;
2. configure MFA TOTP;
3. ative a instalação em **Licenciamento** com código gerado no portal comercial;
4. confirme capacidade disponível;
5. somente então instale/implante agentes e aprove dispositivos manualmente.

## 6. Atualização assistida e upgrade manual

### Atualização assistida pela interface

Em servidores 0.2.8 ou superior, a instalação ativada consulta o portal comercial após a inicialização e periodicamente usando a credencial machine-to-machine da instalação. Quando há DEB estável mais novo para `linux/amd64` ou `linux/arm64`, o dashboard e **Configurações** avisam o administrador. A atualização não é aplicada sozinha: um administrador precisa revisar a versão e confirmar.

Na confirmação, o fluxo executado é:

1. o servidor baixa o DEB pelo endpoint autenticado do portal;
2. valida anti-rollback, esquema `dmc.server.update/v1`, assinatura Ed25519, SHA-256, tamanho e plataforma antes da instalação;
3. cria um backup `.dmcbackup` criptografado de contingência em `/var/lib/dmc-server/server-updates/rollback/`, com arquivo `.key` local restrito;
4. grava uma solicitação atômica em `/var/lib/dmc-server/server-updates/apply-request.json`;
5. `dmc-server-update-helper.path` aciona `dmc-server-update-helper.service`, que executa como root somente durante a operação;
6. o helper valida novamente assinatura, anti-rollback, plataforma, tamanho/SHA-256 e metadados do próprio DEB, copia o pacote para `/var/lib/dmc-server-update-helper/` em área restrita a root e executa `dpkg -i` de forma não interativa;
7. o `postinst` reinicia `dmc-server.service`; ao responder na versão-alvo, o servidor reconcilia o estado como atualizado e a interface pede recarregamento.

Comandos úteis durante a investigação:

```bash
systemctl is-enabled dmc-server-update-helper.path
systemctl is-active dmc-server-update-helper.path
systemctl status dmc-server-update-helper.service --no-pager
journalctl -u dmc-server-update-helper.service -n 120 --no-pager
sudo ls -la /var/lib/dmc-server/server-updates /var/lib/dmc-server-update-helper
sudo ls -la /var/lib/dmc-server/server-updates/rollback /var/lib/dmc-server-update-helper/logs
```

Se a instalação falhar antes de substituir o serviço, o helper grava `apply-result.json` e a interface passa a exibir a falha. Se o serviço não voltar, use o backup de contingência e a restauração offline documentada abaixo. Não inicie uma segunda tentativa antes de revisar `journalctl -u dmc-server-update-helper.service` e o estado do `dpkg`.

Servidores Linux 0.2.7 não possuem esse helper. Eles precisam receber uma vez o DEB 0.2.8 ou superior pelo procedimento manual abaixo; somente a partir dessa versão a atualização assistida passa a existir.

### Upgrade manual ou migração inicial

Baixe o DEB mais novo, verifique o SHA-256 e instale sobre a versão anterior:

```bash
sha256sum ./dmc-server_<nova-versão>_amd64.deb
sudo dpkg -i ./dmc-server_<nova-versão>_amd64.deb
systemctl status dmc-server.service --no-pager
/opt/anducore/dmc-server/dmc-server -version
curl http://127.0.0.1:8080/api/v1/health
```

O upgrade substitui binário, console, pacotes de agentes e unidades do helper, reiniciando o serviço no `postinst`. `/etc/dmc-server/dmc-server.json` e `/var/lib/dmc-server/` são preservados. Antes de upgrades em ambiente relevante, exporte um backup criptografado pela interface administrativa.

## 7. Backup, restauração e diagnóstico

Use preferencialmente o backup criptografado da interface administrativa. Para restauração offline de um arquivo `.dmcbackup` com seu arquivo `.key`, execute o binário com identidade do serviço para não alterar a propriedade do banco:

```bash
sudo systemctl stop dmc-server.service
sudo -u dmc-server /opt/anducore/dmc-server/dmc-server \
  -config /etc/dmc-server/dmc-server.json \
  -restore-backup /caminho/backup.dmcbackup \
  -restore-key-file /caminho/backup.key \
  -restore-confirm RESTAURAR
sudo systemctl start dmc-server.service
```

Diagnóstico inicial:

```bash
systemctl cat dmc-server.service
systemctl status dmc-server.service --no-pager
journalctl -u dmc-server.service -n 200 --no-pager
sudo ls -l /etc/dmc-server/dmc-server.json
sudo ls -la /var/lib/dmc-server
```

Não compartilhe configuração, backups ou logs sem remover senhas SMTP, credenciais, tokens e dados operacionais sensíveis.

## 8. Remoção

Para remover o pacote preservando configuração, banco e identidade da instalação:

```bash
sudo dpkg -r dmc-server
```

A remoção para e desabilita o serviço principal e as unidades do helper de atualização, mas não apaga `/etc/dmc-server/`, `/var/lib/dmc-server/` nem `/var/lib/dmc-server-update-helper/`. Essa preservação é intencional para permitir reinstalação ou recuperação. Apagar esses diretórios é uma operação destrutiva e só deve ser feita manualmente depois de backup confirmado e decisão explícita do administrador.

## 9. Problemas comuns

- **`curl` retorna HTML em vez de JSON**: o healthcheck correto é `/api/v1/health`; a raiz serve o console web.
- **serviço não inicia após editar configuração**: execute `journalctl -u dmc-server.service -n 100 --no-pager` e valide JSON, caminhos e permissões.
- **console não aparece para outros computadores**: revise bind `http_address`, firewall, rede/WSL e `public_url`.
- **licenciamento falha por chave ausente em build manual**: use os pacotes do build completo operacional ou configure explicitamente a chave pública de licenciamento apropriada ao ambiente.
- **SMB/RPC indisponível**: comportamento esperado quando o servidor DMC executa em Linux; use WinRM para Windows ou SSH para Linux nesta etapa.
- **atualização do servidor não oferecida em Linux 0.2.7**: esperado; execute uma vez o upgrade manual para 0.2.8 ou superior. Em 0.2.8+, verifique licenciamento/ativação, canal publicado no portal e `dmc-server-update-helper.path`.
- **falha durante aplicação assistida**: revise `journalctl -u dmc-server-update-helper.service`, os logs em `/var/lib/dmc-server-update-helper/logs/` e o resultado em `/var/lib/dmc-server/server-updates/apply-result.json`; confirme também se não há outra operação `dpkg` em andamento.
