# ADR 0002 — Cópia do pacote por pull HTTP na instalação remota WinRM

Data: 2026-12-17
Status: aceito

## Contexto

Até a versão 0.2.21, a instalação remota assistida de agentes Windows pelo método WinRM copiava o MSI transmitindo seus bytes pelo stdin de um processo PowerShell remoto (push). Em campo, lotes ficavam paralisados na etapa "Copiando pacote" por horas sem concluir nem falhar.

A investigação identificou a causa raiz na combinação de três fatores:

1. o transporte NTLM da biblioteca `masterzen/winrm` limita a sessão a **uma única conexão TCP por host** (`MaxConnsPerHost = 1`), porque a autenticação NTLM é vinculada à conexão; requisições concorrentes são enfileiradas no cliente HTTP;
2. a biblioteca mantém um laço contínuo de operações `Receive` (polling de saída) enquanto o comando remoto executa; como o script de cópia não produz saída, cada `Receive` fica retido no serviço WinRM do destino por até 60 segundos (o `OperationTimeout` PT60S), ocupando a única conexão disponível;
3. os chunks de stdin (cada um uma requisição HTTP `Send` de ~32 KiB) ficam famintos atrás desses `Receive` bloqueantes, reduzindo a cópia a dezenas de KiB por minuto — um MSI levaria muitas horas. O encerramento por timeout/cancelamento também precisava disputar a mesma conexão, o que explica nem mesmo as falhas aparecerem no tempo esperado.

Documentação completa da investigação em `docs/decisions/problemas-e-solucoes.md`.

## Alternativas consideradas

1. **Manter push por stdin com otimizações** (chunks maiores, saída periódica artificial para destravar `Receive`, reduzir OperationTimeout): continua estruturalmente lento — centenas de round-trips HTTP criptografados NTLM para um arquivo de dezenas de MiB — e dependente de comportamento sutil de concorrência da biblioteca. Mesmo no cenário otimista, ordens de grandeza mais lento que qualquer transferência de arquivo real.
2. **Copiar em chunks por comandos separados** (cada chunk um comando curto `powershell` com Base64): elimina o bloqueio de longa duração, mas multiplica envelopes WinRM, exige remontagem/verificação manual e segue muito mais lento que SMB/HTTP nativo.
3. **Exigir SMB/RPC sempre**: o método SMB/RPC copia nativamente pelo compartilhamento `C$` em velocidade de rede real, mas só está disponível quando o próprio servidor DMC executa em Windows e exige porta 445/administrador local — cenários em que o WinRM é a única opção continuariam sem solução.
4. **Pull HTTP: o destino baixa o MSI do próprio servidor DMC**: o PowerShell remoto executa um download HTTP normal (`System.Net.WebClient`) do endpoint público `/api/v1/agent-updates/windows/x64/download`, o mesmo já usado pelos agentes para autoatualização. A conectividade destino→servidor já é requisito funcional do produto: sem ela, o agente instalado nunca conseguiria se autorregistrar nem ser administrado.

## Decisão

Adotar a alternativa 4. Na etapa "copying" do método WinRM, o servidor não transmite mais bytes pelo canal WinRM: executa no destino um script PowerShell que baixa o pacote diretamente do endereço do servidor informado no lote, com até três tentativas, e verifica **tamanho e SHA-256 contra os valores do manifesto assinado Ed25519** antes de aceitar o arquivo. A validação de certificado TLS é desativada somente nesse download porque a integridade já é garantida criptograficamente pelo hash do manifesto e o artefato é público (nada confidencial trafega); isso evita falhas com certificados autoassinados comuns em redes empresariais.

O WinRM passa a ser usado somente para o que ele é adequado: comandos curtos de orquestração (preparar diretório, instalar, verificar), nunca para transferência de volume. Como nenhum comando usa mais stdin, a concorrência entre `Send` e `Receive` que causava a asfixia deixa de existir; o polling de saída remanescente é inofensivo.

Mudanças complementares na mesma decisão:

- o endpoint público de download do pacote foi excluído do timeout genérico de 30s do middleware HTTP e passou a estender seu prazo de escrita para 30 minutos, evitando truncamento em links lentos — proteção que também beneficia a autoatualização de agentes;
- `deploy.Artifacts` passou a carregar SHA-256/tamanho do manifesto assinado; sem eles o método WinRM falha explicitamente em vez de instalar pacote não verificado;
- o método SMB/RPC não é afetado e continua copiando pelo compartilhamento `C$`.

## Consequências

Positivas:

- a cópia passa a ocorrer em velocidade de rede real (download HTTP único e contínuo), eliminando a paralisia observada em campo;
- integridade do pacote verificada no destino contra o manifesto assinado, independente de TLS;
- cancelamento de lotes e o timeout de 15 minutos por alvo voltam a operar em tempo previsível, pois não há mais tráfego de stdin disputando a conexão única;
- nenhum endpoint ou artefato novo precisou ser criado: reutiliza o download público já distribuído aos agentes.

Negativas e mitigações:

- o destino precisa alcançar o endereço HTTP/HTTPS do servidor DMC durante a instalação — mitigado pelo fato de essa conectividade já ser obrigatória para o autorregistro e a operação do agente; a mensagem de falha orienta explicitamente a verificar o endereço informado;
- cenários excepcionais em que o servidor é alcançável pelo operador (WinRM) mas não pelos destinos deixam de funcionar — aceito conscientemente porque o agente instalado seria inútil nesses cenários;
- a verificação de integridade depende da cadeia de confiança do manifesto assinado já existente no servidor, mesma base da autoatualização de agentes;
- a validação de certificado é desligada no download para maximizar compatibilidade; quem exigir validação estrita de TLS pode servir o DMC com certificado válido, mas a integridade nunca depende dela.
