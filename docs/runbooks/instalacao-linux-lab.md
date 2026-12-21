# Runbook — laboratório Linux com pacote DEB do agente

Este runbook descreve como gerar, instalar, autorizar, validar e atualizar o agente Linux do DMC em um laboratório isolado, usando os pacotes DEB e o serviço systemd.

## 1. Escopo e limitações da versão inicial

- O pacote é destinado inicialmente a Ubuntu 24.04 e distribuições Linux compatíveis com systemd; valide outras distribuições antes de uso amplo.
- O agente executa como `root` porque terminal, comandos e administração do sistema exigem privilégios elevados nesta etapa.
- O terminal Linux usa PTY e executa no contexto do serviço. Terminal em contexto de usuário informado continua disponível apenas no Windows.
- Desde a versão 0.2.26, a captura estática da área de trabalho é suportada de melhor esforço em sessões gráficas X11/Wayland locais por ferramentas legítimas já instaladas no sistema; ela não é streaming, não controla input e não garante cobertura universal de Wayland nesta etapa.
- A partir da versão 0.1.41 o agente Linux participa da atualização remota assinada por pacote DEB. Agentes Linux anteriores não possuem receptor de atualização e precisam ser atualizados uma vez por instalação manual do DEB ou pela implantação remota SSH, que preserva a identidade existente.
- Não há repositório APT nem assinatura de repositório nesta etapa; a verificação SHA-256 do artefato é obrigatória antes da instalação manual, e a atualização remota usa manifesto Ed25519, SHA-256, tamanho e anti-rollback verificados pelo agente.
- `allow_insecure_http: true` é exclusivamente para laboratório isolado com servidor HTTP. Não use essa opção em redes não controladas.

## 2. Gerar os pacotes DEB

Na raiz do repositório, em um ambiente com Go e Bash:

```bash
bash agents/linux/packaging/build-deb.sh 0.1.41 amd64
bash agents/linux/packaging/build-deb.sh 0.1.41 arm64
```

Artefatos esperados:

```text
dist/linux/0.1.41/dmc-agent_0.1.41_amd64.deb
dist/linux/0.1.41/dmc-agent_0.1.41_amd64.deb.sha256
dist/linux/0.1.41/dmc-agent_0.1.41_arm64.deb
dist/linux/0.1.41/dmc-agent_0.1.41_arm64.deb.sha256
```

O script não depende de `dpkg-deb` no computador de build: ele monta `control.tar.gz`, `data.tar.gz` e o contêiner `ar` do DEB de forma determinística. Mesmo assim, a validação final da instalação deve ocorrer em um sistema Linux real. Para pacotes com receptor de atualização funcional, a chave pública Ed25519 precisa ser embutida no binário. O build completo por `tools/build-windows-installers.ps1` já faz isso automaticamente usando a chave de release; builds manuais de laboratório podem informar `DMC_UPDATE_PUBLIC_KEY` no ambiente antes de chamar `build-deb.sh`.

Como o build oficial atualmente ocorre em Windows/Git Bash, o script normaliza scripts de mantenedor, unit systemd e exemplo de configuração para LF dentro do pacote. Não basta confiar no `.gitattributes` nem no estilo de checkout local. Se uma instalação falhar em `postinst` com erro de interpretador `/bin/sh` inexistente/terminado em controle de carro, inspecione o artefato por `dpkg-deb -e` e confirme que não há bytes CR nos scripts antes de tentar contornos no destino.

Antes de copiar o pacote, confira o hash no Linux de destino ou em outra máquina confiável:

```bash
sha256sum -c dmc-agent_0.1.41_amd64.deb.sha256
```

Também é possível inspecionar os metadados sem instalar:

```bash
dpkg-deb --info dmc-agent_0.1.41_amd64.deb
dpkg-deb --contents dmc-agent_0.1.41_amd64.deb
```

## 3. Preparar o servidor DMC e o código de enrollment

1. Instale ou atualize primeiro o servidor DMC e confirme o healthcheck.
2. Ative a licença da instalação e confirme capacidade disponível.
3. No console administrativo, gere um código de ativação/enrollment.
4. Para implantação em lote, use validade e número de usos adequados. Mesmo códigos reutilizáveis continuam criando dispositivos pendentes de aprovação manual.

O servidor pode ser o servidor Windows já existente no laboratório; o agente Linux usa o mesmo canal e API de enrollment.

## 3.1. Downloads locais de pacotes Linux

A partir da versão 0.2.0, a página **Implantação remota** do console local lista os DEBs `amd64`/`arm64` já instalados no servidor, com versão, tamanho e SHA-256, e faz download autenticado/auditado sem depender do portal comercial. Ainda assim, confira o hash no destino antes da instalação manual. O CMD pré-configurado da mesma página é específico para Windows; para Linux continue usando o arquivo `/etc/dmc/dmc-agent.json` descrito abaixo.

## 4. Instalação silenciosa por arquivo de configuração

Crie um arquivo local temporário `dmc-agent.json` com os dados de autorregistro:

```json
{
  "server_url": "http://SERVIDOR:8080",
  "enrollment_code": "COLE-O-CODIGO-AQUI",
  "allow_insecure_http": true
}
```

Ajuste os valores:

- substitua `SERVIDOR` pelo IP ou nome DNS do servidor DMC;
- use `https://...` quando houver TLS e omita `allow_insecure_http` ou mantenha o valor `false`;
- proteja o arquivo porque o código de enrollment é uma credencial de implantação.

Copie o DEB e o arquivo de configuração para um disco local do Linux de destino e execute:

```bash
sudo install -d -m 700 /etc/dmc
sudo install -m 600 dmc-agent.json /etc/dmc/dmc-agent.json
sudo dpkg -i ./dmc-agent_0.1.41_amd64.deb
```

O `postinst` habilita o serviço e, quando `/etc/dmc/dmc-agent.json` já existe, aplica permissão `600` e reinicia `dmc-agent.service`. Verifique:

```bash
systemctl status dmc-agent.service --no-pager
journalctl -u dmc-agent.service -n 100 --no-pager
```

#### Permissões do serviço do agente

O agente é uma unidade systemd de sistema executada como `root`. Usuários comuns não recebem controle direto sobre ela: chamadas `systemctl start/stop/restart` de uma conta não privilegiada passam por polkit e exigem autenticação administrativa (`auth_admin`/`auth_admin_keep` na política padrão do systemd), enquanto `sudo systemctl ...` continua disponível para administradores. O unit é instalado como `root:root` modo `0644`; `/etc/dmc` é criado com modo `700` e `/etc/dmc/dmc-agent.json` — que contém identidade/chave do dispositivo — é mantido com modo `600`. O diretório `/var/lib/dmc-agent/updates` também é criado pelo agente com modo `700`.

Para validar uma instalação:

```bash
ls -ld /etc/dmc /var/lib/dmc-agent/updates
ls -l /etc/dmc/dmc-agent.json /lib/systemd/system/dmc-agent.service
pkaction --action org.freedesktop.systemd1.manage-units --verbose 2>/dev/null | grep -E 'implicit (any|inactive|active)'
```

A saída deve mostrar dono `root` e permissões restritas nos arquivos do agente; quando polkit estiver instalado, a ação de gerenciar unidades deve exigir autenticação administrativa. Regras locais personalizadas de polkit ou sudoers podem ampliar esse acesso por decisão do administrador e devem ser tratadas como configuração do sistema operacional, não do pacote. Assim como no Windows, essas restrições não são garantia contra administrador local/root.

O autorregistro é assíncrono. Se o servidor estiver indisponível ou o código estiver incorreto, o serviço continuará tentando com backoff; corrija `/etc/dmc/dmc-agent.json` e reinicie o serviço se necessário:

```bash
sudo systemctl restart dmc-agent.service
```

## 5. Alternativa: instalação remota assistida (push)

Desde a versão 0.1.32, o servidor pode instalar o agente Linux remotamente via SSH pela página **Implantação remota** da interface administrativa, inclusive em lote misto com Windows. Pré-requisitos: SSH alcançável, usuário root ou com sudo, e pacote DEB da arquitetura correspondente disponível no servidor. A partir da versão 0.1.41, os DEBs `amd64`/`arm64` já vêm embutidos no MSI do servidor; em instalações antigas ou substituições manuais eles podem ser copiados para `updates/linux/<arch>/` no diretório de atualizações do servidor.

Se `/etc/dmc/dmc-agent.json` já existir no destino, o script remoto preserva esse arquivo e executa o DEB como upgrade. Isso permite corrigir/atualizar agentes Linux antigos sem apagar `device_id`, chave privada e aprovação existente. O procedimento completo e as limitações estão na seção 12 de `docs/runbooks/instalacao-windows-lab.md`; desde a versão 0.2.24, a implantação SSH exige conferência/aprovação explícita do fingerprint SHA-256 da host key e aplica pinning estrito.

## 6. Alternativa: enrollment manual

Também é possível instalar primeiro e executar o enrollment manualmente:

```bash
sudo dpkg -i ./dmc-agent_0.1.41_amd64.deb
sudo /opt/anducore/dmc-agent/dmc-agent enroll \
  --server-url "http://SERVIDOR:8080" \
  --code "COLE-O-CODIGO-AQUI" \
  --allow-insecure-http
sudo systemctl restart dmc-agent.service
```

O enrollment cria/atualiza `/etc/dmc/dmc-agent.json` com identidade Ed25519, chaves do dispositivo e `device_id`. Não copie esse arquivo para outro computador: cada dispositivo precisa ter identidade própria ou passar pelo fluxo correto de reinstalação/vinculação quando esse fluxo estiver implementado para Linux.

## 7. Aprovar e validar o dispositivo

No console administrativo:

1. localize o novo dispositivo como pendente;
2. confira hostname, sistema operacional e versão do agente;
3. clique em **Aprovar**;
4. aguarde o próximo heartbeat ou a notificação imediata pelo canal;
5. abra a página de detalhes.

Validações esperadas:

- status online após aprovação;
- sistema `linux` e arquitetura (`amd64`/`arm64`) corretos na lista/detalhe do dispositivo;
- inventário com CPU, memória, uptime, discos e interfaces de rede; em agentes 0.2.14 ou superior, também inventário ampliado de hardware por sysfs/DMI, PCI/USB, input, ALSA, power_supply e TPM conforme exposição da plataforma;
- em agentes 0.2.16 ou superior, cartão **Inicialização** com arquivos XDG autostart por escopo sistema/usuário; administradores podem alternar arquivos regulares por `Hidden`/metadados XDG, enquanto symlinks, units systemd e scripts de sessão permanecem somente leitura/não cobertos;
- em agentes 0.2.18 ou superior, cartão **Logs do sistema** executando consulta sob demanda ao journald com filtros por período, severidade, fonte e texto; o resultado é temporário, limitado, auditado e não é persistido no servidor;
- em agentes 0.2.19 ou superior, cartão **Bloqueio remoto** permitindo que administradores enviem `lock-sessions`/`unlock-sessions` pelo systemd-logind para sessões que declarem suporte a bloqueio; a efetividade depende do ambiente gráfico e do gerenciador de tela de bloqueio. Execute a validação em laboratório ou com o usuário avisado e confirme os eventos de auditoria correspondentes;
- métricas periódicas de CPU, memória, disco e rede;
- comando remoto com shell `bash`, por exemplo `uname -a && df -h`, executado por usuário com autorização efetiva `command`; se a política global estiver em `notify`/`consent`, use agente 0.2.24+ e valide aviso/consentimento na sessão gráfica, incluindo falha fechada em recusa/timeout/ausência de sessão;
- terminal remoto na guia interna da área de trabalho do dispositivo com `bash` ou `sh` — a rota/janela dedicada legada também continua compatível; usuário precisa de autorização efetiva `terminal` e a política de consentimento local pode bloquear até aprovação na sessão gráfica;
- em agentes 0.2.26 ou superior instalados em máquina com sessão gráfica local ativa, recurso **Área de trabalho remota** produzindo uma captura JPEG única mediante autorização efetiva `desktop` e confirmação do operador. Em agentes 0.2.27 ou superior, sessões X11 são capturadas nativamente pelo protocolo X11 implementado no próprio binário do agente (`linux_native_x11`), sem nenhuma dependência de pacotes; ImageMagick `import` permanece como alternativa. Em Wayland/wlroots, `grim`; `gnome-screenshot` ou KDE `spectacle` podem ser usados conforme o ambiente. O painel sonda e exibe as capacidades reais do dispositivo (tipo de sessão, ambiente, distribuição e métodos utilizáveis) e permite escolher o método de captura — automático é o padrão. Em GNOME/Wayland sem ferramenta instalada, a plataforma bloqueia deliberadamente captura silenciosa por terceiros (confirmado em laboratório no Ubuntu 26.04); administradores podem usar o botão de instalação remota do gnome-screenshot, executada pelo agente com whitelist rígida de pacote único via apt, verificação pós-instalação, saída sanitizada e auditoria `device.desktop_capture_tool_install_*`. Valide dimensões, mecanismo reportado, erro explícito com sessão bloqueada/método inaplicável, consentimento local quando configurado e eventos `device.desktop_capture_*` na Auditoria;
- no recurso **Explorador de arquivos** da área de trabalho do dispositivo, listagem de `/tmp` ou outro diretório de teste, criação/renomeação/exclusão de pasta vazia e cópia de arquivo pequeno ou pasta de teste arrastada para outro agente 0.1.39 ou superior, com comparação de tamanho/SHA-256 no destino; em transferências grandes entre agentes 0.2.4 ou superior, interrompa/reconecte um agente e confirme retomada do progresso validado em vez de reinício do zero; pastas devem aparecer como trabalhos persistentes em **Cópias de pastas** e continuar mesmo se a guia for reaberta;
- auditoria de aprovação, terminal, comandos, operações de arquivo, trabalhos de cópia recursiva e transferências.

Exemplo de verificação local complementar no Linux:

```bash
/opt/anducore/dmc-agent/dmc-agent --version
systemctl is-enabled dmc-agent.service
systemctl is-active dmc-agent.service
```

### Captura estática da área de trabalho

A captura de desktop da versão 0.2.26 é deliberadamente limitada a uma imagem estática por solicitação. O agente localiza uma sessão gráfica local pelo systemd-logind, recusa sessão bloqueada quando `LockedHint` estiver ativo e executa a ferramenta de captura como o usuário da sessão, com `DISPLAY`/`WAYLAND_DISPLAY`, `XDG_RUNTIME_DIR` e barramento de sessão. Não há captura direta por PipeWire/portal nem promessa universal em Wayland; ambientes que exigem portal interativo, recusam captura em segundo plano ou não possuem uma das ferramentas suportadas devem retornar erro explícito. Instale uma ferramenta legítima adequada ao ambiente se quiser validar o recurso: ImageMagick em X11, `grim` em compositores wlroots, `gnome-screenshot` no GNOME ou `spectacle` no KDE.

A captura exige agente Linux 0.2.26+, dispositivo aprovado/online, sessão gráfica desbloqueada e autorização efetiva `desktop`. A mesma política global de indicação/consentimento local de terminal/comandos é aplicada antes da captura. O servidor mantém o JPEG somente em memória por até dois minutos e audita solicitação, resultado e acesso à imagem; baixar o arquivo é decisão explícita do operador. Nesta etapa não há streaming, controle de mouse/teclado, unattended nem seleção individual de monitor. X11/Wayland ainda precisam de validação em laboratório gráfico real antes de serem considerados comprovados.

## 8. Upgrade do agente Linux

### Upgrade manual controlado

Gere ou obtenha o DEB da versão mais nova, verifique o SHA-256 e instale sobre a versão anterior:

```bash
sudo dpkg -i ./dmc-agent_NOVA-VERSAO_amd64.deb
systemctl status dmc-agent.service --no-pager
```

O `postinst` reinicia o serviço quando a configuração existe. A identidade e o `device_id` em `/etc/dmc/dmc-agent.json` são preservados porque não fazem parte dos arquivos empacotados.

### Atualização remota assinada (0.1.41 ou superior)

A partir da versão 0.1.41, agentes Linux `amd64`/`arm64` já em execução com versão 0.1.41 ou superior podem receber atualização pelo mesmo modelo assinado dos agentes Windows:

- o servidor embute manifestos Ed25519 e DEBs em `updates/linux/amd64/` e `updates/linux/arm64/`;
- a interface só habilita a ação quando o dispositivo está online, aprovado e possui pacote de versão superior compatível com `linux` + arquitetura informada pelo agente;
- se a atualização automática global estiver ativada, o comando também é enviado na conexão/aprovação de agentes Linux compatíveis e desatualizados;
- o agente valida anti-rollback, assinatura Ed25519, SHA-256, tamanho e origem do download antes de instalar;
- a instalação usa `dpkg -i` em unidade transient do systemd, fora do ciclo de vida do processo principal, para sobreviver à reinicialização controlada do serviço pelo `postinst`.

Após disparar a atualização, valide no Linux:

```bash
systemctl status dmc-agent.service --no-pager
/opt/anducore/dmc-agent/dmc-agent --version
sudo ls -lh /var/lib/dmc-agent/updates/
sudo cat /var/lib/dmc-agent/updates/apply-agent-update.log 2>/dev/null || true
journalctl -u dmc-agent.service -n 120 --no-pager
```

A conexão do agente cai e retorna durante a atualização; isso é esperado. No console, confirme que a versão e o heartbeat foram atualizados e que o mesmo `device_id` continua aprovado, sem criar dispositivo duplicado.

Se `dpkg` falhar, o script de aplicação tenta iniciar novamente o serviço anterior e registra o código de saída em `apply-agent-update.log`. Pacotes com assinatura inválida, hash divergente, tamanho divergente, versão não superior ou arquitetura não suportada são rejeitados antes da instalação.

**Migração de agentes antigos:** versões Linux anteriores a 0.1.41 não possuem receptor de atualização. Para migrá-las, execute uma vez o upgrade manual do DEB ou use a instalação remota SSH com um servidor 0.1.41 ou superior; o script remoto preserva `/etc/dmc/dmc-agent.json` existente e instala o pacote novo sem apagar identidade/aprovação.

## 9. Remoção e diagnóstico

Para remover o pacote mantendo a configuração/identidade local:

```bash
sudo dpkg -r dmc-agent
```

A remoção interrompe e desabilita o serviço. `/etc/dmc/dmc-agent.json` não é removido automaticamente, preservando a identidade para reinstalação manual controlada. Remova esse arquivo manualmente somente quando quiser descartar definitivamente a identidade local e criar um novo autorregistro.

### 9.1 Proteção contra desinstalação por senha (agente 0.7.0+)

Quando o servidor tem proteção de desinstalação ativa para o dispositivo (senha global, de grupo ou individual), o `prerm` do pacote exige a senha antes de parar o serviço:

- **interativa**: em `sudo dpkg -r dmc-agent` ou `sudo apt remove dmc-agent` num terminal, a senha é pedida no próprio terminal; errar ou abortar cancela a remoção sem tocar em nada;
- **não interativa/automação**: forneça pela variável de ambiente:

```bash
sudo DMC_UNINSTALL_PASSWORD="senha-definida-no-servidor" dpkg -r dmc-agent
```

Sem TTY e sem a variável (por exemplo, remoção disparada por scripts sem terminal), a remoção falha — comportamento esperado da proteção. Qualquer senha válida de qualquer nível autoriza; offline, a última senha recebida continua válida; recurso desativado em todos os níveis deixa a remoção livre. Upgrades (`dpkg -i` de versão mais nova) nunca pedem senha. A alternativa administrativa é a desinstalação remota pela página do dispositivo no console, que dispensa a senha local.

**Validação de laboratório da proteção:**

1. Defina uma senha no console, aguarde a sincronização do agente.
2. `sudo dpkg -r dmc-agent` sem TTY/senha deve falhar com "remoção abortada pela proteção de desinstalação"; o pacote permanece instalado.
3. `sudo DMC_UNINSTALL_PASSWORD="errada" dpkg -r dmc-agent` deve falhar igualmente.
4. `sudo DMC_UNINSTALL_PASSWORD="correta" dpkg -r dmc-agent` deve remover normalmente.
5. `sudo dpkg -i` de versão mais nova (upgrade) deve passar sem pedir senha mesmo com proteção ativa.

Diagnóstico inicial:

```bash
systemctl cat dmc-agent.service
systemctl status dmc-agent.service --no-pager
journalctl -u dmc-agent.service -n 200 --no-pager
sudo ls -l /etc/dmc/dmc-agent.json
sudo cat /etc/dmc/dmc-agent.json
```

Ao compartilhar logs ou configuração para suporte, remova `private_key`, `enrollment_code` e qualquer dado sensível.

Problemas comuns:

- **serviço não inicia antes da configuração**: a unidade tem `ConditionPathExists=/etc/dmc/dmc-agent.json`; crie a configuração e inicie/reinicie o serviço;
- **código inválido ou expirado**: gere outro código, corrija `enrollment_code` e reinicie o serviço;
- **servidor HTTP recusado**: use `allow_insecure_http: true` somente em laboratório ou configure HTTPS;
- **dispositivo permanece pendente**: isso é esperado até aprovação manual; dispositivos pendentes não enviam telemetria nem consomem licença;
- **capacidade esgotada**: remova dispositivos administrados ou aguarde a implementação/licenciamento de capacidade adicional.
