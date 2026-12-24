# `contracts/legal/` — Documentos contratuais versionados

Fonte de verdade dos documentos contratuais publicados pelo portal comercial
(EULA e, futuramente, demais termos aplicáveis). Os arquivos são embutidos no
`portal-api` via `go:embed` (`legal.go`) e servidos publicamente em
`/api/v1/contracts/{contrato}` e `/api/v1/contracts/{contrato}/versions/{versão}`;
o portal-web os apresenta em `#/contrato` e nos links imutáveis
`#/contrato/v/{versão}`.

## Imutabilidade

Versões já publicadas **nunca são editadas**. Qualquer alteração contratual é
uma versão nova (`beta-2`, `1.0`, …) com `supersedes` apontando para a anterior.
É essa imutabilidade que permite que instaladores e avisos de atualização
apontem para a versão contratual exata de cada artefato.

## Estado atual

- `eula` → `current: beta-1` (vigente desde 2026-12-23), em pt-BR com tradução
  de cortesia em inglês (`eula-beta-1.en.json`) — o texto pt-BR permanece o
  juridicamente prevalente, avisado no próprio documento e na página `#/contrato`.
- **Publicada aguardando revisão jurídica externa** por decisão do mantenedor:
  o documento exibe aviso "REVISÃO JURÍDICA PENDENTE" no portal, no RTF do MSI
  e nos avisos de atualização, informando que alterações podem ocorrer. Quando
  a versão revisada chegar, publica-se como nova versão (`beta-2`) que
  substitui esta — o fluxo de aceite contratual é disparado normalmente.

## Ciclo de vida (`status`)

1. `draft` — minuta em redação/revisão jurídica; a página pública a exibe com
   aviso visível de não vigente e ela não deve aparecer em instaladores.
2. `current` — versão vigente; `index.json` aponta `current` para ela e
   `effective_date` é preenchido com a data de vigência.
3. `superseded` — substituída por versão mais nova; permanece servida para
   histórico e para artefatos antigos que a referenciam.

## Como publicar uma nova versão

1. Copie o documento vigente para `{contrato}-{nova-versão}.{idioma}.json` e
   edite o novo arquivo (version, effective_date, supersedes, conteúdo).
2. Em `index.json`: adicione a entrada da nova versão com `status: "draft"`
   enquanto estiver em revisão; ao promover, mude a anterior para `superseded`,
   a nova para `current` e atualize `current` do contrato.
3. Artefatos publicados a partir de então passam a referenciar a nova versão
   contratual no manifesto (`contract_version` — ver fatia de catálogo/updates).

## Efeitos da promoção a `current`

Quando `current` aponta para uma versão vigente, a vinculação flui por todo o
pipeline sem passos manuais adicionais:

- `tools/release/export-portal-artifacts.ps1` carimba `contract_version` nos
  artefatos do manifesto (recusa `draft`);
- `tools/build-windows-installers.ps1` renderiza o documento para o RTF de
  aceite do MSI do servidor e embute a versão no binário
  (`-X main.contractVersion`, opção `-ContractVersion` para sobrepor);
- `apps/dmc-server/packaging/linux/build-deb.sh` embute a mesma versão nos
  DEBs do servidor via `DMC_BUILD_CONTRACT_VERSION` e empacota o documento em
  `/usr/share/doc/dmc-server/`;
- servidores existentes passam a ver `contract_changed` na resposta de
  atualização e o console exige o aceite da nova versão antes de aplicar.

## Formato do documento

JSON estruturado (não markdown): `preamble` (parágrafos), `sections` numeradas
com `blocks` do tipo `paragraph`, `list` (ordered/unordered) e `note`. A
estrutura é validada por `DocumentFor` com `DisallowUnknownFields`. O idioma
juridicamente prevalente é indicado em `prevailing_language`; traduções são
arquivos `{contrato}-{versão}.{idioma}.json` adicionais registrados em
`languages` do índice.
