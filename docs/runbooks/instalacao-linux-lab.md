# Runbook — laboratório Linux com pacote DEB do agente

Este runbook descreve como gerar, instalar, autorizar, validar e atualizar o agente Linux do DMC em um laboratório isolado, usando os pacotes DEB e o serviço systemd.

## 1. Escopo e limitações da versão inicial

- O pacote é destinado inicialmente a Ubuntu 24.04 e distribuições Linux compatíveis com systemd; valide outras distribuições antes de uso amplo.
- O agente executa como `root` porque terminal, comandos e administração do sistema exigem privilégios elevados nesta etapa.
- O terminal Linux usa PTY e executa no contexto do serviço. Terminal em contexto de usuário informado continua disponível apenas no Windows.
- O agente Linux ainda não participa da atualização remota assinada implementada para agentes Windows. Upgrades Linux são feitos instalando um DEB mais novo.
- Não há repositório APT nem assinatura de repositório nesta etapa; a verificação SHA-256 do artefato é obrigatória antes da instalação.
- `allow_insecure_http: true` é exclusivamente para laboratório isolado com servidor HTTP. Não use essa opção em redes não controladas.

## 2. Gerar os pacotes DEB

Na raiz do repositório, em um ambiente com Go e Bash:

```bash
bash agents/linux/packaging/build-deb.sh 0.1.40 amd64
bash agents/linux/packaging/build-deb.sh 0.1.40 arm64
```

Artefatos esperados:

```text
dist/linux/0.1.40/dmc-agent_0.1.40_amd64.deb
dist/linux/0.1.40/dmc-agent_0.1.40_amd64.deb.sha256
dist/linux/0.1.40/dmc-agent_0.1.40_arm64.deb
dist/linux/0.1.40/dmc-agent_0.1.40_arm64.deb.sha256
```

O script não depende de `dpkg-deb` no computador de build: ele monta `control.tar.gz`, `data.tar.gz` e o contêiner `ar` do DEB de forma determinística. Mesmo assim, a validação final da instalação deve ocorrer em um sistema Linux real.

Antes de copiar o pacote, confira o hash no Linux de destino ou em outra máquina confiável:

```bash
sha256sum -c dmc-agent_0.1.40_amd64.deb.sha256
```

Também é possível inspecionar os metadados sem instalar:

```bash
dpkg-deb --info dmc-agent_0.1.40_amd64.deb
dpkg-deb --contents dmc-agent_0.1.40_amd64.deb
```

## 3. Preparar o servidor DMC e o código de enrollment

1. Instale ou atualize primeiro o servidor DMC e confirme o healthcheck.
2. Ative a licença da instalação e confirme capacidade disponível.
3. No console administrativo, gere um código de ativação/enrollment.
4. Para implantação em lote, use validade e número de usos adequados. Mesmo códigos reutilizáveis continuam criando dispositivos pendentes de aprovação manual.

O servidor pode ser o servidor Windows já existente no laboratório; o agente Linux usa o mesmo canal e API de enrollment.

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
sudo dpkg -i ./dmc-agent_0.1.40_amd64.deb
```

O `postinst` habilita o serviço e, quando `/etc/dmc/dmc-agent.json` já existe, aplica permissão `600` e reinicia `dmc-agent.service`. Verifique:

```bash
systemctl status dmc-agent.service --no-pager
journalctl -u dmc-agent.service -n 100 --no-pager
```

O autorregistro é assíncrono. Se o servidor estiver indisponível ou o código estiver incorreto, o serviço continuará tentando com backoff; corrija `/etc/dmc/dmc-agent.json` e reinicie o serviço se necessário:

```bash
sudo systemctl restart dmc-agent.service
```

## 5. Alternativa: instalação remota assistida (push)

Desde a versão 0.1.32, o servidor pode instalar o agente Linux remotamente via SSH pela página **Implantação remota** da interface administrativa, inclusive em lote misto com Windows. Pré-requisitos: SSH alcançável, usuário root ou com sudo, e o DEB da arquitetura correspondente copiado para `updates/linux/<arch>/` no diretório de atualizações do servidor. O procedimento completo e as limitações (inclusive aceitação de qualquer host key nesta etapa) estão na seção 12 de `docs/runbooks/instalacao-windows-lab.md`.

## 6. Alternativa: enrollment manual

Também é possível instalar primeiro e executar o enrollment manualmente:

```bash
sudo dpkg -i ./dmc-agent_0.1.40_amd64.deb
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
- inventário com CPU, memória, uptime, discos e interfaces de rede;
- métricas periódicas de CPU, memória, disco e rede;
- comando remoto com shell `bash`, por exemplo `uname -a && df -h`;
- terminal remoto na guia interna da área de trabalho do dispositivo com `bash` ou `sh` — a rota/janela dedicada legada também continua compatível;
- no recurso **Explorador de arquivos** da área de trabalho do dispositivo, listagem de `/tmp` ou outro diretório de teste, criação/renomeação/exclusão de pasta vazia e cópia de arquivo pequeno ou pasta de teste arrastada para outro agente 0.1.39 ou superior, com comparação de tamanho/SHA-256 no destino;
- auditoria de aprovação, terminal, comandos, operações de arquivo e transferências.

Exemplo de verificação local complementar no Linux:

```bash
/opt/anducore/dmc-agent/dmc-agent --version
systemctl is-enabled dmc-agent.service
systemctl is-active dmc-agent.service
```

## 8. Upgrade do agente Linux

Gere ou obtenha o DEB da versão mais nova, verifique o SHA-256 e instale sobre a versão anterior:

```bash
sudo dpkg -i ./dmc-agent_NOVA-VERSAO_amd64.deb
systemctl status dmc-agent.service --no-pager
```

O `postinst` reinicia o serviço quando a configuração existe. A identidade e o `device_id` em `/etc/dmc/dmc-agent.json` são preservados porque não fazem parte dos arquivos empacotados.

A atualização remota de agentes Linux ainda não está implementada. Não use a ação de atualização de agentes Windows como referência para Linux nesta versão.

## 9. Remoção e diagnóstico

Para remover o pacote mantendo a configuração/identidade local:

```bash
sudo dpkg -r dmc-agent
```

A remoção interrompe e desabilita o serviço. `/etc/dmc/dmc-agent.json` não é removido automaticamente, preservando a identidade para reinstalação manual controlada. Remova esse arquivo manualmente somente quando quiser descartar definitivamente a identidade local e criar um novo autorregistro.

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
