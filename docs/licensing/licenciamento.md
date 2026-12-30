# MODELO DE LICENCIAMENTO E POLÍTICA COMERCIAL DO DMC
**Versão 2.4 — Baseline comercial/técnica para revisão e aprovação**

> **Status: documento histórico (era proprietária).** Desde o ADR `docs/adr/0008-transicao-para-codigo-aberto-agpl.md` (2026-12-30), o DMC é distribuído como software livre sob **AGPL-3.0**, sem ativação obrigatória, conta comercial ou limite de capacidade. Este documento descreve o mecanismo de licenciamento comercial que permanece no código como opt-in desativado por padrão (`licensing.enabled=false`) — útil para entender o código preservado e para eventual modelo de serviço futuro. O modelo vigente é definido pelo `LICENSE`, `TRADEMARK.md` e o EULA `agpl-1` em `contracts/legal/`.

---

> **Nomenclatura:** este documento usa **DMC** como nome interno do Device Management Center. O nome comercial completo do produto é **Anducore DMC**; a marca **Anducore** é reservada ao nome comercial do produto e ao site oficial **www.anducore.com**.

## 1. Modelo de distribuição e hospedagem

O DMC será distribuído como software proprietário no modelo self-hosted. Cada cliente será responsável por instalar, hospedar, proteger e administrar seu próprio servidor, mantendo controle sobre sua infraestrutura e seu ambiente de gerenciamento.

A filosofia do DMC será baseada nos seguintes princípios:

- **Servidor do cliente:** a infraestrutura de gerenciamento pertence ao cliente.
- **Dados operacionais do cliente:** métricas, históricos, arquivos, comandos, sessões e registros operacionais permanecem no ambiente do cliente.
- **Licenciamento centralizado:** a empresa desenvolvedora operará somente os serviços comerciais, de contas, pagamentos, ativação, renovação e revogação de licenças.
- **Single-tenant:** cada instalação de servidor atenderá uma única organização operacional.

A empresa desenvolvedora não hospedará os dados operacionais dos clientes. Entretanto, nas primeiras versões, a conexão com a internet será obrigatória para ativação e manutenção das licenças, inclusive da licença gratuita.

## 2. Conta comercial

A criação de uma conta no site oficial **www.anducore.com** será necessária para ativar qualquer instalação, inclusive instalações que utilizem apenas a capacidade gratuita.

Por meio da conta, o cliente poderá progressivamente:

- Consultar licenças e capacidade contratada.
- Registrar e consultar instalações ativadas.
- Adquirir licenças adicionais.
- Gerenciar assinaturas mensais e anuais.
- Consultar pagamentos, vencimentos, faturas e recibos.
- Renovar, alterar ou cancelar assinaturas.
- Consultar histórico de aquisições.
- Gerenciar migrações de servidor.
- Gerenciar usuários da conta comercial, em versão posterior.

Cada servidor é single-tenant, mas uma mesma conta poderá registrar mais de um servidor no site comercial para administrar as licenças de cada servidor. Isso permite que um mesmo cliente tenha vários tenants, cada um com servidor separado e totalmente independente dos demais.

As licenças pagas atribuídas a uma instalação não são transferíveis automaticamente para outra instalação. Entretanto, apenas uma instalação por vez poderá usar a franquia gratuita de cinco dispositivos da conta. O titular poderá escolher ou alterar essa instalação pelo portal; a reatribuição exigirá validação online e revogará a capacidade gratuita da instalação anterior.

A conta comercial será independente das contas de usuários existentes dentro do servidor self-hosted. Um mesmo usuário pode ter credenciais diferentes no portal comercial e no servidor operacional.

## 3. Ativação obrigatória

Toda instalação do servidor deverá ser ativada online antes do uso operacional.

A ativação inicial deverá:

1. Criar ou identificar a instalação do servidor.
2. Associar a instalação à conta comercial do cliente.
3. Emitir a licença gratuita quando a instalação for a designada da conta ou aplicar licenças comerciais disponíveis.
4. Registrar uma identidade criptográfica da instalação.
5. Entregar ao servidor um token de licença assinado.

Sem ativação, o servidor poderá permitir apenas acesso ao assistente inicial de configuração e às telas necessárias para concluir a ativação.

### 3.1 Licença gratuita também exige ativação

A capacidade gratuita de cinco dispositivos não será simplesmente embutida e ilimitada em qualquer instalação sem registro. Ela será concedida por meio de uma licença gratuita ativada online e vinculada a uma instalação.

Isso permitirá:

- controlar múltiplas instalações abusivas;
- vincular a capacidade gratuita a uma conta;
- permitir migração e revogação;
- reduzir uso fraudulento;
- manter o mesmo fluxo operacional para licenças gratuitas e comerciais.

### 3.2 Recuperação da ativação da instalação

A ativação envolve dois sistemas independentes: o portal precisa registrar a instalação e o servidor precisa persistir o token/credencial retornados. Como não há transação distribuída entre eles, a repetição da ativação pela **mesma identidade criptográfica de instalação** deve ser tratada como recuperação quando autorizada por código da mesma conta comercial.

Nessa recuperação:

1. a prova de posse da chave privada da instalação continua obrigatória;
2. o portal rotaciona a credencial secreta de renovação, invalidando a credencial anterior;
3. uma nova versão monotônica da licença é emitida;
4. o mesmo código original pode ser reapresentado para recuperar a mesma instalação mesmo depois de consumido ou expirado, desde que não tenha sido revogado;
5. um código novo, válido e não consumido da mesma conta também pode ser usado e passa a ser a referência de recuperação da instalação.

Isso não cria uma segunda instalação nem concede capacidade adicional; serve apenas para concluir ou refazer a entrega da licença da mesma instalação. Migração para uma identidade/instalação diferente continuará exigindo fluxo assistido e revogação da instalação anterior.

## 4. Comunicação com os serviços de licenciamento

O servidor self-hosted precisará de conexão com a internet para:

- realizar a ativação inicial;
- validar a conta e a instalação;
- obter e renovar tokens de licença;
- registrar alterações de capacidade;
- verificar revogação, migração ou bloqueio da instalação;
- sincronizar eventos de licenciamento.

A comunicação será minimizada e não deverá transmitir dados operacionais, comandos, arquivos, conteúdo de sessões remotas, credenciais de usuários locais ou métricas detalhadas dos dispositivos.

A conexão pode ocorrer 1 vez por dia, não precisa ser permanente, mas caso o usuário cliente altere o licenciamento, como compra ou cancelamento, a interface de administração deve possuir um botão para atualizar as licenças sob demanda, para que não seja necessário esperar a próxima consulta automática de licenças ao site comercial.

Os dados enviados deverão ser restritos ao necessário para licenciamento, por exemplo:

- identificador da conta;
- identificador da instalação;
- identificadores pseudonimizados de licenças;
- versão do servidor;
- capacidade contratada e contagem de dispositivos;
- eventos de ativação, remoção, reinstalação e migração;
- endereço IP de origem observado pela conexão, para segurança e prevenção a abuso;
- data/hora e resultados de validação.

A política de privacidade deverá documentar exatamente esses dados.

## 5. Período de tolerância para falta de internet

A indisponibilidade temporária da internet ou dos serviços de licenciamento não deverá interromper imediatamente o DMC.

Regras definidas:

- O servidor deverá tentar renovar seu token de licença uma vez a cada 24 horas.
- Tokens terão validade técnica de 7 dias.
- Se a renovação falhar, o servidor poderá continuar operando por até 30 dias contados da última validação online bem-sucedida.
- Enquanto o token técnico estiver válido, a operação permanece normal.
- Quando o token técnico expirar antes do fim da tolerância de 30 dias, o servidor poderá usar o último estado de licença validado apenas para continuidade temporária, sem permitir aumento de capacidade ou alterações comerciais.
- A interface deverá exibir avisos crescentes durante a tolerância, informando a data limite.
- Restauração/migração de servidor, aumento de capacidade e alterações comerciais exigirão validação online.
- Durante o período de tolerância, novos dispositivos poderão ser ativados localmente somente se houver capacidade disponível na licença já validada. Esses eventos ficarão pendentes e deverão ser sincronizados quando a conectividade retornar.
- O serviço de licenciamento aplicará limites antifraude configuráveis a ativações offline repetidas ou anômalas.
- Após 30 dias sem validação online, o servidor entrará em modo restrito de licenciamento.

Em modo restrito:

- o acesso administrativo para regularizar licenças, exportar dados essenciais e remover dispositivos continuará disponível;
- novas sessões de gerenciamento remoto, execução de comandos, transferências de arquivos e automações serão bloqueadas até regularização;
- a interface deverá orientar o administrador a restaurar a conectividade ou regularizar a licença;
- o DMC não apagará dispositivos, dados ou histórico automaticamente por expiração de licença.

Esses prazos passam a ser a política inicial de implementação. Alterações futuras devem ser comunicadas com antecedência e aplicadas apenas a novos ciclos de licenciamento, salvo exigência legal ou de segurança.

## 6. Contagem de dispositivos

### 6.1 Definição de dispositivo

Para fins de licenciamento, **dispositivo** significa cada registro de agente instalado, aprovado e mantido como dispositivo administrado no servidor do cliente.

Registros temporários criados por instalação silenciosa/autorregistro enquanto aguardam autorização não são considerados dispositivos administrados. Eles não contam para a capacidade licenciada e não podem ser gerenciados até que um usuário autorizado os aprove. Ao ser aprovado, o dispositivo passa a consumir capacidade, sujeito à disponibilidade da licença; ao ser removido ou rejeitado, não consome capacidade em momento algum.

Um dispositivo administrado contará para a capacidade licenciada independentemente de estar:

- online;
- offline;
- temporariamente desligado;
- inacessível;
- com agente desatualizado;
- ou sem uso recente.

A contagem será baseada nos registros aprovados como administrados no servidor, não no estado momentâneo de conexão nem em registros temporários aguardando autorização.

### 6.2 Adição e remoção

O administrador poderá adicionar ou remover dispositivos a qualquer momento pelo seu próprio servidor.

- Ao remover um dispositivo, a capacidade correspondente será liberada.
- Dispositivos removidos não continuarão contando para o licenciamento.
- A remoção poderá revogar as credenciais do agente.
- Se o agente removido tentar se conectar novamente, o acesso deverá ser negado até novo enrollment.
- A remoção deverá ser registrada em auditoria.

### 6.3 Reinstalação e reaproveitamento de posição

O administrador poderá marcar um dispositivo para reinstalação. Nesse caso:

1. O registro existente será colocado em estado “aguardando reinstalação”.
2. O servidor poderá gerar um código de ativação vinculado àquele registro.
3. O novo agente instalado com esse código assumirá a identidade lógica daquele dispositivo.
4. A reinstalação não criará um segundo dispositivo e não consumirá capacidade adicional.
5. Credenciais antigas do agente serão revogadas após a conclusão da reinstalação.
6. O histórico do dispositivo poderá ser preservado, conforme configuração do administrador.

Esse mecanismo atende troca de sistema operacional, reinstalação do agente, recuperação de falhas e substituição controlada da instalação local.

### 6.4 Troca de hardware, clones e identidade

O sistema deverá tratar adequadamente situações como:

- reinstalação do sistema operacional;
- substituição de hardware;
- clones de máquinas virtuais;
- imagens de sistema contendo agente pré-instalado;
- restauração de snapshot;
- duplicação de identificadores.

O agente deverá possuir identidade criptográfica própria, e não depender exclusivamente de hostname, endereço MAC ou serial de hardware.

Se o servidor detectar identidade duplicada, credenciais reutilizadas ou comportamento consistente com clone, ele deverá colocar o dispositivo em quarentena ou exigir decisão do administrador. O administrador poderá:

- manter o registro original;
- reinstalar/revincular o agente;
- cadastrar o clone como novo dispositivo, consumindo capacidade adicional;
- remover o registro duplicado.

### 6.5 Limite de capacidade

Se a contagem de dispositivos administrados atingir ou exceder a capacidade licenciada, a instalação entrará em estado de excesso de capacidade.

Enquanto estiver nesse estado:

- novos dispositivos não poderão ser ativados;
- dispositivos aguardando autorização não poderão ser aprovados até haver capacidade disponível;
- operações de gerenciamento remoto poderão ser bloqueadas após o fim de qualquer período de tolerância aplicável;
- o administrador ainda poderá remover dispositivos, regularizar licenças e exportar dados essenciais;
- a interface deverá exibir aviso claro indicando capacidade contratada, quantidade de dispositivos administrados e ações necessárias.

Como a contagem inclui todos os dispositivos aprovados como administrados, a forma correta de adequação será remover dispositivos ou adquirir capacidade adicional.

## 7. Capacidade gratuita

A capacidade gratuita será de até **5 dispositivos administrados simultaneamente** e será concedida como **uma franquia gratuita por conta comercial**, não por servidor.

Regras definidas:

- cada conta comercial poderá designar apenas uma instalação ativa para usar a franquia gratuita de cinco dispositivos;
- o titular poderá escolher ou alterar no portal qual instalação receberá essa franquia;
- a reatribuição da franquia exigirá validação online e revogará a capacidade gratuita da instalação anterior;
- instalações adicionais da mesma conta poderão operar normalmente, mas dependerão exclusivamente de licenças/pacotes pagos;
- a franquia gratuita não terá prazo comercial de expiração enquanto as condições vigentes permitirem;
- não haverá cobrança de manutenção da franquia gratuita;
- a franquia gratuita não será limitada artificialmente quanto às funcionalidades principais;
- ativação e renovação online continuam obrigatórias.

### 7.1 Regra de uso

A capacidade gratuita será uma capacidade da instalação designada, não uma propriedade permanente dos cinco primeiros dispositivos adicionados.

Portanto:

- o administrador poderá remover um dispositivo e cadastrar outro;
- a capacidade liberada poderá ser reutilizada;
- não haverá bloqueio permanente baseado apenas na ordem histórica de cadastro;
- o sistema limitará a quantidade total de dispositivos administrados simultâneos à capacidade licenciada.

Essa abordagem controla capacidade simultânea de dispositivos administrados, e não uma lista fixa de máquinas. Registros temporários aguardando autorização não entram nesse limite porque não são administrados e não consomem licença.

### 7.2 Prevenção de abuso

Mesmo permitindo remoção e substituição legítima de dispositivos, o sistema adotará proteções operacionais:

- códigos de ativação de uso controlado, com uso único como padrão e limite de usos configurável para implantação em lote;
- expiração de códigos de ativação;
- registro de eventos de criação, uso, reinstalação e revogação;
- detecção de volume anormal de reinstalações;
- bloqueio ou revisão manual em caso de abuso evidente;
- vinculação da licença gratuita a uma instalação ativada;
- apenas uma franquia gratuita ativa por conta comercial;
- detecção de múltiplas instalações tentando usar a mesma franquia.

A substituição legítima de computadores não será tratada como violação.

## 8. Licenciamento de dispositivos adicionais

A capacidade poderá ser ampliada por meio da aquisição de licenças adicionais.

Durante a versão Beta, será adotada a seguinte política comercial inicial, sujeita à revisão antes do lançamento:

### 8.1 Licenças individuais

Para necessidades pequenas, será possível adquirir licenças individuais pelo valor de **USD 1,00 por dispositivo adicional, por mês**.

Quando a instalação possuir a franquia gratuita da conta, os cinco dispositivos gratuitos serão somados às licenças pagas. Instalações adicionais sem a franquia gratuita contarão apenas a capacidade paga atribuída a elas.

Exemplo: uma instalação designada com a franquia gratuita e cinco licenças individuais adicionais poderá cadastrar até dez dispositivos simultaneamente.

### 8.2 Pacotes de licenças adicionais

Serão disponibilizados pacotes adicionais:

| Pacote | Capacidade adicional | Valor mensal |
|---|---:|---:|
| Pacote 10 | 10 dispositivos | USD 9,00 |
| Pacote 50 | 50 dispositivos | USD 40,00 |
| Pacote 100 | 100 dispositivos | USD 75,00 |

Os pacotes representam capacidade adicional somada à franquia gratuita atribuída, quando houver, e às demais licenças contratadas.

Pacotes poderão ser combinados e qualquer cliente poderá adquirir qualquer pacote, independentemente da quantidade total de dispositivos. Não haverá requisito mínimo de tamanho para contratar Pacote 10, Pacote 50 ou Pacote 100.

### 8.3 Plano Ilimitado

Será disponibilizado um plano de capacidade ilimitada por instalação:

| Plano | Capacidade | Valor mensal | Valor anual |
|---|---:|---:|---:|
| Ilimitado | ilimitada¹ | USD 350,00 | USD 3.360,00 |

¹ Na implementação, a capacidade ilimitada é emitida no token de licença como a capacidade sentinela de **1.000.000 de dispositivos**, ilimitada na prática para instalações self-hosted single-tenant. A escolha de um inteiro alto, em vez de um novo formato de token, permite que servidores de versões anteriores imponham o limite sem nenhuma alteração de protocolo.

Regras específicas do plano Ilimitado:

- a contratação é por instalação e em quantidade fixa 1 — não faz sentido acumular mais de uma assinatura ilimitada no mesmo servidor;
- antes da compra, o portal avisa explicitamente que as demais assinaturas da mesma instalação serão substituídas;
- quando a assinatura ilimitada é ativada, todas as demais assinaturas canceláveis **da mesma instalação** são agendadas automaticamente para cancelamento ao fim do período já pago, sem reembolso automático proporcional, com notificação por e-mail; assinaturas de outras instalações da conta não são afetadas;
- enquanto a assinatura ilimitada estiver elegível, a capacidade total da instalação é fixada exatamente na capacidade sentinela, sem somar pacotes ainda vigentes, mantendo o token estável enquanto eles expiram;
- cada instalação continua com licenciamento independente: uma mesma conta pode manter, por exemplo, um servidor gratuito, um servidor com pacotes e um servidor ilimitado.

O plano comercial emitido no token de licença reflete o estado atual da instalação: `free` sem capacidade paga, `commercial` com capacidade paga contratada por licenças individuais ou pacotes, e `unlimited` com assinatura ilimitada elegível. Os tokens também carregam a composição da capacidade (`free_device_limit` e `paid_device_limit`) para exibição operacional, sem impacto na imposição do limite total, e a expiração comercial da assinatura (`subscription_ends_at`, §13.3): o fim mais distante entre os períodos pagos vigentes e concessões promocionais ativas — ausente quando não há capacidade comercial com término conhecido, como em instalações puramente gratuitas.

### 8.4 Capacidade total

A capacidade total da instalação será:

```text
capacidade_total = franquia_gratuita_atribuida (0 ou 5)
                 + licenças individuais ativas
                 + capacidade dos pacotes ativos
```

Com assinatura ilimitada elegível, a capacidade total é a capacidade sentinela de 1.000.000 de dispositivos, conforme a seção anterior.

A capacidade será calculada no serviço comercial e entregue ao servidor self-hosted por token de licença assinado.

### 8.5 Concessões promocionais por chave de ativação

O licenciamento deverá suportar concessões promocionais emitidas manualmente pela administração interna da Anducore para campanhas, testes ampliados, ações comerciais ou compensações de suporte. Essas concessões não substituem o catálogo de assinaturas nem criam cobrança automática.

Cada chave promocional deverá definir, no mínimo:

- tipo de capacidade concedida: licença individual, Pacote 10, Pacote 50, Pacote 100 ou Ilimitado;
- quantidade de unidades do tipo escolhido concedidas por resgate e, quando houver geração em lote, quantidade de chaves emitidas; para a concessão Ilimitada, a quantidade de unidades não se aplica e será tratada como uma única concessão de capacidade ilimitada pelo período definido;
- data/hora limite para resgate da chave;
- período de validade da capacidade após o resgate ou data fixa de expiração;
- instalações elegíveis, quando a campanha exigir restrição;
- regra de acúmulo com capacidade existente e com outras promoções;
- estado ativa, resgatada, expirada, revogada ou esgotada, com trilha de auditoria.

O resgate deve ocorrer **na conta comercial do cliente no portal**, não diretamente no servidor DMC. Essa é a opção preferencial porque a conta comercial é o ponto legítimo de vínculo do benefício ao titular, escolha da instalação elegível, verificação antifraude, auditoria e suporte. O servidor self-hosted apenas consumirá a capacidade resultante quando o portal emitir/renovar o token de licença. A página de licenciamento do servidor poderá futuramente oferecer um link/assistente para abrir o resgate no portal, mas não deve transformar o servidor em canal primário de concessão comercial.

As chaves devem ser de uso único por padrão, revogáveis antes do resgate, rate-limited contra enumeração e exibidas internamente com proteção equivalente a segredos comerciais. A concessão Ilimitada promocional usa a mesma capacidade sentinela do plano Ilimitado enquanto estiver válida; ao expirar ou ser revogada, a capacidade retorna conforme franquia gratuita e assinaturas/promoções ainda elegíveis, aplicando-se as regras de adequação de capacidade deste documento. Concessões promocionais não criam renovação automática nem obrigação de continuidade após expiração, salvo contrato escrito específico.

## 9. Assinaturas mensais e anuais

As licenças comerciais serão disponibilizadas por assinatura.

**Mensal:** pagamento recorrente a cada mês, sem desconto adicional.

**Anual:** pagamento antecipado de doze meses, com desconto de 20% sobre o valor equivalente à contratação mensal.

O desconto anual será aplicado aos valores vigentes no momento da contratação.

As licenças estarão vinculadas à validade da assinatura correspondente.

## 10. Alterações de plano e capacidade

As regras operacionais iniciais de alteração de capacidade são:

- aumento de licenças ou contratação de pacote entra em vigor imediatamente após confirmação do pagamento;
- aumentos são cobrados proporcionalmente pelo tempo restante do ciclo quando o processador de pagamento suportar proration;
- reduções de quantidade ou cancelamento de pacotes entram em vigor no próximo ciclo de cobrança;
- cancelamento de renovação interrompe cobranças futuras, mas mantém a capacidade até o fim do período já pago;
- mudança de mensal para anual pode ser aplicada imediatamente com crédito proporcional quando suportado pelo processador;
- mudança de anual para mensal ocorre somente na próxima renovação, salvo exigência legal;
- não haverá reembolso automático proporcional em cancelamentos comuns;
- exceções legais de reembolso serão tratadas conforme legislação aplicável e política comercial publicada.

Na implementação inicial de billing do portal (`0.1.28`), cada compra cria uma assinatura independente vinculada a uma instalação ativa. O portal reconhece a capacidade assim que o webhook assinado do pagamento/assinatura é processado e a inclui nos próximos tokens emitidos; o administrador pode usar a renovação manual no servidor para aplicá-la sem aguardar o ciclo automático. Upgrade/downgrade de uma assinatura existente com proration e alteração de método de pagamento pela área do cliente ainda não estão implementados; as regras acima representam a política alvo dessas evoluções, não uma disponibilidade já existente. A transferência de assinaturas em migração é preservada quando a mesma identidade criptográfica da instalação é restaurada, mas ainda não é automática quando a migração cria uma identidade/instalação nova.

Quando uma redução, expiração ou cancelamento diminuir a capacidade total abaixo da quantidade de dispositivos administrados, o servidor entrará primeiro em estado de adequação de capacidade por 7 dias. Durante esse período, a operação continuará com avisos. Ao final, se a contagem continuar acima da capacidade, aplicam-se as regras de excesso de capacidade deste documento.

## 11. Expiração, cancelamento e inadimplência

Estados comerciais mínimos:

- ativa;
- em renovação;
- pagamento pendente;
- vencida em tolerância;
- cancelada ao fim do ciclo;
- cancelada;
- expirada;
- suspensa;
- revogada.

Regras definidas:

1. Se o pagamento falhar, o sistema tentará nova cobrança conforme regras do processador de pagamento.
2. O cliente será notificado por e-mail e pelo portal.
3. Haverá tolerância comercial de 7 dias após vencimento sem redução imediata da capacidade.
4. Após a tolerância, a capacidade comercial vencida deixará de ser incluída no token de licença.
5. A franquia gratuita continuará disponível na instalação designada enquanto sua licença gratuita estiver válida.
6. Se a quantidade de dispositivos administrados exceder a nova capacidade, a instalação entrará em estado de adequação de capacidade e depois em excesso de capacidade conforme este documento.
7. O administrador poderá remover dispositivos ou regularizar a assinatura.
8. O DMC não apagará automaticamente dispositivos ou dados do cliente por inadimplência.

## 12. Natureza das licenças

Durante esta fase do projeto, não serão comercializadas licenças perpétuas.

Todas as licenças comerciais serão disponibilizadas exclusivamente por assinatura mensal ou anual.

A capacidade gratuita de cinco dispositivos não será considerada licença comercial perpétua transferível, mas uma franquia de uso vinculada à instalação ativada e às condições vigentes.

## 13. Mecanismo criptográfico de licenciamento

Esta seção define o mecanismo de implementação selecionado para a primeira versão.

### 13.1 Princípios

- A licença será um token assinado digitalmente.
- O servidor self-hosted não precisará confiar em dados não assinados enviados pela interface.
- A chave privada de licenciamento ficará sob controle exclusivo da empresa desenvolvedora, protegida em KMS/HSM ou controle equivalente aprovado.
- O servidor do cliente conterá somente chaves públicas de verificação.
- A licença deverá ser renovável, revogável e vinculada a uma instalação.
- O sistema deverá minimizar dados enviados ao serviço de licenciamento.

### 13.2 Algoritmos definidos

Algoritmos definidos:

- **Ed25519/EdDSA** para assinatura de licenças e tokens.
- **TLS 1.3** para comunicação com o serviço de licenciamento.
- **X25519** para troca de chaves quando for necessário canal adicional além do TLS.
- **XChaCha20-Poly1305** para dados sensíveis em repouso e backups; AES-256-GCM apenas quando uma integração específica o exigir.
- **SHA-256** como algoritmo padrão para hashes, fingerprints e identificadores derivados.
- **Argon2id** para derivação de chaves a partir de senhas, quando houver proteção por senha.

O formato definitivo do token será JWS/JWT compacto usando EdDSA/Ed25519, devido à ampla disponibilidade de bibliotecas auditadas e à facilidade de interoperabilidade.

### 13.3 Conteúdo do token de licença

O token deverá conter, no mínimo:

- identificador da licença;
- identificador da conta;
- identificador da instalação;
- capacidade total de dispositivos;
- capacidade gratuita;
- capacidade comercial;
- recursos comerciais habilitados, se houver;
- data de emissão;
- data de início de validade;
- data de expiração técnica do token;
- data de expiração comercial da assinatura, quando aplicável;
- versão do esquema de licença;
- contador ou versão de revogação;
- identificador da instância de ativação;
- assinatura digital.

O token não deverá conter dados operacionais, nomes de dispositivos, endereços IP internos, usuários, comandos ou informações desnecessárias.

### 13.4 Identidade da instalação

Durante a ativação, o servidor deverá gerar uma identidade criptográfica própria.

O processo definido é:

1. O servidor gera um par de chaves Ed25519 de instalação.
2. O servidor envia uma solicitação de ativação autenticada pela conta do cliente.
3. O serviço de licenciamento emite desafio aleatório.
4. O servidor assina o desafio, provando posse da chave privada.
5. O serviço registra a chave pública ou fingerprint da instalação.
6. O serviço emite token de licença vinculado a essa instalação.

A chave privada da instalação deverá ser protegida em repouso e incluída apenas em backup criptografado.

### 13.5 Renovação e revogação

- O token de licença terá validade técnica de 7 dias.
- O servidor deverá renová-lo a cada 24 horas quando houver conectividade.
- A renovação deverá retornar token atualizado com nova capacidade, estado comercial e versão de revogação.
- O serviço de licenciamento poderá recusar renovação para instalações migradas, revogadas, duplicadas ou bloqueadas.
- O servidor deverá armazenar a versão mais recente válida da licença e impedir rollback para licenças antigas ou inferiores.
- O servidor deverá detectar alterações de relógio e rollback de estado por meio de contadores monotônicos e registros de última validação.

### 13.6 Ativação de dispositivos

A central de administração do servidor poderá gerar códigos de ativação de agentes.

Características definidas:

- código de uso controlado, com uso único como padrão e quantidade máxima de usos configurável para implantação silenciosa em lote;
- entropia mínima de 128 bits antes da codificação;
- codificação Base32 estilo Crockford, sem caracteres ambíguos;
- validade padrão de 60 minutos;
- validade máxima configurável de 7 dias;
- vínculo opcional a um dispositivo existente marcado para reinstalação;
- escopo de grupo/perfil inicial;
- revogável antes do uso;
- registrado em auditoria;
- protegido contra brute force e enumeração.

Reinstalações vinculadas poderão ocorrer automaticamente até 5 vezes por dispositivo em uma janela móvel de 30 dias. Acima desse limite, será exigida validação online adicional ou confirmação no portal comercial. O limite poderá ser ajustado pelo serviço comercial conforme análise de risco, sem alterar o histórico do cliente.

Quando o agente usar o código:

1. O servidor validará o código.
2. Será criada ou reutilizada a posição do dispositivo.
3. O agente receberá credenciais próprias.
4. O código será invalidado.
5. O evento de licenciamento será registrado localmente e sincronizado com o serviço comercial quando necessário.

Para reduzir possibilidade de fraude, o servidor deverá sincronizar com o serviço de licenciamento os eventos que aumentarem a contagem total de dispositivos. Quando houver capacidade disponível em uma licença válida, a ativação poderá ocorrer durante o período de tolerância offline e será reconciliada depois. O serviço comercial poderá impor limites de segurança a ativações offline repetidas ou anômalas. Reinstalações vinculadas a uma posição existente não aumentam a contagem e poderão ser tratadas de forma mais simples, desde que devidamente autenticadas.

## 14. Proteção contra hacks e bypass de licenciamento

Como o servidor roda na infraestrutura do cliente, não existe proteção técnica absoluta contra um usuário avançado que modifique binários, banco de dados ou ambiente de execução. Isso deve ser reconhecido internamente.

O objetivo da proteção será dificultar bypass casual, detectar uso irregular e preservar o modelo comercial, combinando medidas técnicas e contratuais.

Medidas definidas:

1. Tokens de licença assinados com Ed25519.
2. Renovação periódica obrigatória.
3. Verificação anti-rollback de licenças.
4. Vinculação à identidade criptográfica da instalação.
5. Sincronização obrigatória e reconciliação de eventos de ativação de dispositivos, com limites antifraude para ativações offline.
6. Códigos de ativação de uso controlado, curta validade e limite de usos configurável.
7. Credenciais individuais para cada agente.
8. Validação pelo agente de credenciais e licença/servidor autorizado.
9. Binários de servidor e agentes assinados digitalmente.
10. Atualizações assinadas e verificadas antes da instalação.
11. Detecção de múltiplas instalações simultâneas usando a mesma licença.
12. Detecção de padrões anômalos de ativação e reinstalação.
13. Revogação remota de instalação ou licença.
14. Proteção de credenciais em repouso.
15. Auditoria local e sincronização de eventos mínimos de licenciamento.
16. Ofuscação e hardening como medidas complementares, nunca como única proteção.

Nenhuma técnica de ofuscação deverá ser considerada segurança principal. A segurança real deverá depender de criptografia, assinatura, rotina de renovação, vinculação e revogação.

## 15. Backup, restauração e migração de licenças

### 15.1 Backup

O backup do servidor será completo e criptografado. Ele poderá incluir:

- banco de dados;
- configurações;
- identidade do servidor;
- chaves e credenciais necessárias para continuidade operacional;
- estado local de licenciamento;
- certificados;
- histórico e auditoria;
- metadados de versão.

Por conter credenciais e chaves, o backup deverá ser tratado como altamente sensível. A senha ou chave de recuperação deverá ser controlada pelo cliente; se for perdida, o backup poderá ser irrecuperável. Essa credencial não deverá ser enviada ao serviço comercial.

### 15.2 Restauração no mesmo servidor

Se o backup for restaurado para recuperação no mesmo ambiente, o servidor poderá tentar continuar operando com a identidade existente.

A restauração deverá:

- validar integridade e criptografia;
- validar versão do backup;
- verificar compatibilidade do banco de dados;
- sincronizar licenciamento assim que houver internet;
- impedir rollback indevido de licença por meio do estado mais recente conhecido.

### 15.3 Restauração em outro servidor ou migração

Ao restaurar um backup em outro servidor com intenção de assumir o ambiente, o processo deverá operar em modo de migração.

O assistente deverá informar claramente que:

- a instalação anterior será revogada;
- a licença será transferida para a nova instância de ativação;
- o servidor antigo será bloqueado;
- a operação poderá impedir o servidor antigo de continuar administrando dispositivos.

A migração só será concluída após confirmação explícita do administrador.

Processo definido:

1. O novo servidor valida e restaura o backup criptografado.
2. O administrador confirma no servidor que deseja migrar a instalação.
3. O servidor autentica-se na conta comercial.
4. O portal exige confirmação adicional do titular autorizado da conta com MFA/step-up authentication.
5. O serviço de licenciamento registra uma nova instância de ativação.
6. A instância anterior é marcada como revogada/substituída.
7. O novo servidor recebe token atualizado.
8. O titular da conta recebe notificação por e-mail sobre a migração.
9. O antigo servidor será bloqueado quando tentar renovar licença.
10. Se o antigo permanecer offline, ele continuará apenas até o fim de sua validade técnica/tolerância local, não indefinidamente.

Sempre que possível, a identidade de servidor confiável pelos agentes será preservada no backup para evitar re-registro de todos os dispositivos. A migração usará uma credencial adicional de instância de ativação, permitindo distinguir a ativação legítima atual mesmo que o backup contenha a identidade antiga.

### 15.4 Migração assistida de dispositivos entre instalações

A migração assistida de dispositivos entre dois servidores DMC — sem restauração do backup da instalação de origem — não transfere automaticamente licenças, assinaturas, identidade da instalação ou capacidade comercial. Ela é uma operação de enrollment/controle operacional dos agentes, com implicações de licenciamento separadas:

- dispositivos migrados entram no servidor de destino como autorregistros pendentes e, enquanto pendentes, não consomem licença nem podem ser administrados;
- a aprovação no destino consome capacidade da instalação de destino normalmente; se não houver capacidade suficiente, a aprovação deve ser bloqueada com orientação clara;
- a remoção/reconciliação dos registros migrados no servidor de origem libera capacidade dessa instalação conforme as regras já existentes, sem criar uma janela de uso duplo de posições licenciadas;
- se origem e destino pertencerem à mesma conta comercial e dependerem da franquia gratuita — atribuível a uma única instalação por vez — o cliente poderá precisar transferir explicitamente a atribuição da franquia ou contratar/atribuir capacidade ao destino antes da aprovação em massa; essa transferência comercial não deve ser presumida pelo servidor nem contornada pelo fluxo de migração;
- transferência de assinaturas/capacidade entre instalações distintas, quando oferecida, deverá ocorrer pela conta comercial com MFA/step-up e auditoria, podendo ser uma etapa assistida do fluxo futuro, mas sempre decisão comercial explícita do titular;
- uma janela curta de conectividade transitória do agente com os dois servidores é aceita somente para concluir/abortar a migração; ela não autoriza administração simultânea nem consumo duplo, pois o destino permanece pendente até aprovação.

O portal não precisa conhecer o estado de cada dispositivo migrado, mas os eventos mínimos de licenciamento — ativação, capacidade, revogação e transferência comercial explícita — continuam aplicáveis. A implementação operacional detalhada está na especificação técnica.

### 15.5 Servidor clonado

Se dois servidores com a mesma identidade aparecerem online ou apresentarem eventos inconsistentes, o serviço de licenciamento poderá:

- sinalizar conflito;
- exigir revalidação;
- bloquear renovações;
- exigir confirmação do cliente no portal;
- revogar a instalação suspeita conforme política de segurança.

## 16. Política comercial da versão Beta

Os valores e condições comerciais apresentados neste documento são exclusivos da fase Beta e sujeitos à revisão antes do lançamento.

A política de preços da versão Beta tem como objetivo facilitar adoção inicial, incentivar testes em ambientes reais e permitir que os primeiros clientes utilizem o DMC com custo reduzido.

A empresa reserva-se o direito de revisar condições comerciais futuras.

Alterações que afetem valores ou condições de renovação deverão ser comunicadas com antecedência mínima de **30 dias em relação ao vencimento da assinatura vigente**.

As condições já contratadas serão respeitadas durante o período de validade. Novos valores serão aplicados somente a renovações posteriores, após comunicação prévia.

### 16.1 EULA da fase Beta e versionamento contratual

A fase Beta deverá possuir um contrato de licença de uso — EULA — completo, redigido em linguagem clara e submetido à revisão jurídica antes de qualquer ampliação do beta externo ou distribuição comercial. O contrato deve explicar, no mínimo:

- responsabilidades da empresa desenvolvedora quanto ao licenciamento, portal, contas comerciais, disponibilidade e suporte, usando a denominação societária final validada juridicamente;
- responsabilidades do cliente pela instalação, hospedagem, segurança, backups legais, administração dos dispositivos e cumprimento das leis aplicáveis em seu ambiente;
- natureza proprietária do software e limitações da licença de uso;
- regras de licenciamento, ativação online, renovação, tolerância, revogação e alterações de capacidade;
- limitações da fase Beta, ausência de garantias na medida permitida por lei, responsabilidades e exclusões exigidas pela jurisdição aplicável;
- condições de privacidade e proteção de dados, remetendo também à política publicada no portal.

O contrato deve deixar claro que informações sensíveis dos dispositivos administrados — telas, comandos, conteúdo de arquivos, credenciais, métricas detalhadas e dados operacionais — permanecem no servidor self-hosted do cliente e não são transmitidas aos servidores da Anducore pelo funcionamento normal do produto. O portal da Anducore mantém os dados da conta comercial e recebe apenas identificadores, contadores, versões, estados e eventos técnicos mínimos necessários para licenciamento, segurança e continuidade do serviço. Essa afirmação deve preservar uma exceção transparente para dados que o próprio cliente decidir enviar voluntariamente em solicitações de suporte, anexos, relatórios de erro ou integrações opcionais futuras.

O EULA terá versão contratual, data de vigência, URL pública imutável e histórico de versões. Toda criação ou edição do contrato exigirá publicação de uma nova versão coordenada de todo o sistema, mesmo sem alterações funcionais, de modo que a versão instalada/atualizada indique qual contrato passa a vigorar. Instalações e atualizações deverão apresentar aviso de aceite conforme a especificação técnica; quando a atualização introduzir novo contrato, o aviso deverá informar que ele é exigido para atualizar e que prosseguir será tratado como concordância com a versão vinculada, dentro dos limites jurídicos aplicáveis. Mesmo mudanças meramente editoriais geram nova versão contratual e nova versão coordenada do sistema; a necessidade de reaceite explícito ou da aceitação pela atualização deve ser avaliada por assessoria jurídica, sem apagar o histórico contratual.

## 17. Princípios comerciais

A política de licenciamento deverá preservar:

- preços acessíveis e proporcionais à capacidade utilizada;
- descontos progressivos para maiores quantidades;
- transparência na aquisição e renovação;
- ausência de cobrança separada por funcionalidades essenciais;
- uma franquia gratuita de cinco dispositivos simultâneos por conta comercial, mediante ativação;
- independência entre licenciamento comercial e armazenamento de dados operacionais;
- ausência de obrigação de contratar hospedagem da empresa desenvolvedora;
- preservação do controle do cliente sobre sua infraestrutura;
- possibilidade de remover e substituir dispositivos de forma legítima;
- proteção razoável contra uso fraudulento e bypass de licenciamento.

## 18. Decisões comerciais fechadas e validações externas

### 18.1 Regras fechadas para implementação inicial

1. Tolerância offline de até 30 dias contados da última validação online bem-sucedida.
2. Renovação automática diária e token técnico de 7 dias.
3. Tolerância de 7 dias após falha de pagamento antes da remoção da capacidade comercial vencida.
4. Uma franquia gratuita de cinco dispositivos por conta comercial, atribuída a uma única instalação por vez.
5. Instalações adicionais permitidas, mas sem franquia gratuita própria.
6. Pacotes disponíveis sem exigência de quantidade mínima de dispositivos.
7. Upgrades imediatos com cobrança proporcional quando suportada pelo processador.
8. Downgrades e cancelamentos com efeito no próximo ciclo.
9. Sem reembolso automático proporcional em cancelamentos comuns, respeitadas exceções legais.
10. Reinstalações automáticas limitadas a 5 por dispositivo em janela móvel de 30 dias, com validação adicional acima disso.
11. Telemetria de licenciamento restrita a identificadores, contadores, eventos, versão, estado e dados técnicos mínimos necessários à segurança do licenciamento.
12. Recuperação e operações comerciais sensíveis devem exigir autenticação forte, registros de auditoria e notificação do titular.
13. Chaves promocionais de licenciamento são emitidas somente pela administração interna e resgatadas na conta comercial do cliente, não diretamente no servidor self-hosted.
14. O EULA da fase Beta é requisito contratual obrigatório antes de ampliação do beta externo e toda criação/edição exige nova versão coordenada do sistema vinculada à versão contratual.

### 18.2 Validações externas antes da operação comercial pública

Estas pendências não alteram a arquitetura técnica, mas precisam ser concluídas antes do lançamento comercial:

1. Revisão jurídica e contábil de impostos, notas fiscais, reembolsos e obrigações por jurisdição.
2. Contratação e aprovação da conta do processador de pagamentos.
3. Redação final e revisão jurídica do EULA da fase Beta, termos de uso, política de reembolso, política de privacidade e condições de assinatura, incluindo validação do mecanismo de aceite em instalação/atualização.
4. Confirmação de preços públicos, moedas exibidas e política de reajuste.
5. Definição operacional de suporte, contestação de cobranças e recuperação manual de contas.

---

**FIM DO MODELO DE LICENCIAMENTO**
