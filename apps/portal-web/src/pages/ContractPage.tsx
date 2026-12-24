import { useEffect, useState } from "react";

import { api, errorMessage } from "../lib/api";
import { usePortalLang, type PortalLanguage } from "../lib/i18n";
import { PageHero } from "../components/marketing";

type ContractBlock = {
  type: string;
  text?: string;
  ordered?: boolean;
  items?: string[];
};

type ContractSection = {
  number: string;
  title: string;
  blocks: ContractBlock[];
};

type ContractDocument = {
  contract: string;
  version: string;
  status: string;
  effective_date: string;
  language: string;
  prevailing_language: string;
  supersedes: string;
  title: string;
  notice?: string;
  preamble: string[];
  sections: ContractSection[];
};

type ContractVersionEntry = {
  version: string;
  status: string;
  effective_date: string;
  url: string;
};

type ContractIndexResponse = {
  contract: string;
  current_version: string;
  versions: ContractVersionEntry[];
};

type ContractVersionResponse = {
  document: ContractDocument;
  current_version: string;
  url: string;
};

function contractStatusLabel(status: string, lang: PortalLanguage) {
  const labels: Record<string, Record<PortalLanguage, string>> = {
    draft: { "pt-BR": "Minuta em revisão", en: "Draft under review" },
    current: { "pt-BR": "Vigente", en: "Current" },
    superseded: { "pt-BR": "Substituída", en: "Superseded" },
  };
  return labels[status]?.[lang] ?? status;
}

function formatContractDate(value: string, lang: PortalLanguage) {
  if (!value) {
    return "";
  }
  const parsed = new Date(`${value}T00:00:00`);
  if (Number.isNaN(parsed.getTime())) {
    return value;
  }
  return new Intl.DateTimeFormat(lang === "en" ? "en-US" : "pt-BR", { dateStyle: "long" }).format(parsed);
}

function ContractBlockView({ block }: { block: ContractBlock }) {
  if (block.type === "list" && block.items) {
    const Tag = block.ordered ? "ol" : "ul";
    return (
      <Tag className={block.ordered ? "contract-list-ordered" : "contract-list"}>
        {block.items.map((item, index) => (
          <li key={index}>{item}</li>
        ))}
      </Tag>
    );
  }
  if (block.type === "note") {
    return <p className="contract-note">{block.text}</p>;
  }
  return <p>{block.text}</p>;
}

export type ContractInitialData = { index: ContractIndexResponse; document: ContractDocument; currentVersion: string };

export function ContractPage({ version, langOverride, initial }: { version?: string; langOverride?: string; initial?: ContractInitialData }) {
  const { lang, t } = usePortalLang();
  const requestedLang: PortalLanguage = langOverride === "en" || langOverride === "pt-BR" ? langOverride : lang;
  const [index, setIndex] = useState<ContractIndexResponse | null>(initial?.index ?? null);
  const [document, setDocument] = useState<ContractDocument | null>(initial?.document ?? null);
  const [currentVersion, setCurrentVersion] = useState(initial?.currentVersion ?? "");
  const [loadError, setLoadError] = useState("");

  useEffect(() => {
    let cancelled = false;
    setLoadError("");
    setDocument(null);
    (async () => {
      try {
        const idx = await api<ContractIndexResponse>("/contracts/eula");
        if (cancelled) {
          return;
        }
        setIndex(idx);
        const target = version || idx.current_version || idx.versions[0]?.version || "";
        if (!target) {
          setLoadError(t("Nenhuma versão contratual foi publicada ainda."));
          return;
        }
        // A API serve o idioma pedido via ?lang=; quando a tradução da versão
        // ainda não existe, cai para o idioma prevalente e o banner avisa.
        let result: ContractVersionResponse;
        try {
          result = await api<ContractVersionResponse>(
            `/contracts/eula/versions/${encodeURIComponent(target)}?lang=${encodeURIComponent(requestedLang)}`,
          );
        } catch (cause) {
          if (requestedLang === "pt-BR") {
            throw cause;
          }
          result = await api<ContractVersionResponse>(
            `/contracts/eula/versions/${encodeURIComponent(target)}?lang=pt-BR`,
          );
        }
        if (cancelled) {
          return;
        }
        setDocument(result.document);
        setCurrentVersion(result.current_version);
      } catch (cause) {
        if (!cancelled) {
          setLoadError(version ? t("A versão contratual solicitada não foi encontrada.") : errorMessage(cause));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [version, requestedLang, t]);

  const superseded = document ? Boolean(currentVersion) && document.version !== currentVersion : false;
  const langFallback = document ? document.language !== requestedLang : false;
  const uiLang = requestedLang;

  return (
    <>
      <PageHero
        eyebrow={t("Contrato — EULA")}
        title={document ? document.title : t("Termos contratuais do Anducore DMC.")}
        description={
          document
            ? t("Versão contratual {version}", { version: document.version }) +
              (document.effective_date ? t(", vigente desde {date}", { date: formatContractDate(document.effective_date, uiLang) }) : t(" (data de vigência a definir)")) +
              "."
            : t("Carregando a versão contratual publicada.")
        }
      />
      <section className="marketing-section pt-0">
        <div className="marketing-container">
          {loadError ? (
            <div className="contract-banner contract-banner-warning" role="alert">{loadError}</div>
          ) : null}
          {document ? (
            <div className="contract-layout">
              <article className="contract-doc">
                {langFallback ? (
                  <div className="contract-banner" role="note">
                    {t("Esta versão contratual ainda não foi publicada em inglês; exibindo o texto no idioma juridicamente prevalente.")}
                  </div>
                ) : null}
                {document.status === "draft" ? (
                  <div className="contract-banner contract-banner-warning" role="note">
                    {t("Minuta em revisão jurídica — este documento ainda não é a versão contratual vigente.")}
                  </div>
                ) : null}
                {document.status !== "draft" && superseded ? (
                  <div className="contract-banner" role="note">
                    {t("Esta versão foi substituída pela versão contratual {version}.", { version: currentVersion })}{" "}
                    <a href="/contrato">{t("Ver a versão vigente")}</a>.
                  </div>
                ) : null}
                {document.notice ? (
                  <div className="contract-banner contract-banner-warning" role="note">
                    {document.notice}
                  </div>
                ) : null}
                {document.preamble.map((paragraph, index) => (
                  <p key={`preamble-${index}`}>{paragraph}</p>
                ))}
                {document.sections.map((section) => (
                  <section key={section.number} className="contract-section">
                    <h2>{section.number}. {section.title}</h2>
                    {section.blocks.map((block, index) => (
                      <ContractBlockView key={`${section.number}-${index}`} block={block} />
                    ))}
                  </section>
                ))}
                {document.prevailing_language ? (
                  <p className="contract-note">
                    {t("Texto juridicamente prevalente:")} {document.prevailing_language === "pt-BR" ? t("português (Brasil)") : document.prevailing_language}.
                  </p>
                ) : null}
              </article>
              {index ? (
                <aside className="contract-history" aria-label={t("Histórico de versões contratuais")}>
                  <h2>{t("Versões contratuais")}</h2>
                  <p className="contract-history-lead">
                    {t("Cada versão permanece disponível em endereço imutável. Instaladores e avisos de atualização referenciam a versão exata de cada artefato.")}
                  </p>
                  <ul>
                    {index.versions.map((entry) => (
                      <li key={entry.version}>
                        <a className={entry.version === document.version ? "contract-history-active" : ""} href={`/contrato/v/${entry.version}`}>
                          {entry.version}
                        </a>
                        <span className={`contract-status contract-status-${entry.status}`}>{contractStatusLabel(entry.status, uiLang)}</span>
                        {entry.effective_date ? <span className="contract-history-date">{formatContractDate(entry.effective_date, uiLang)}</span> : null}
                      </li>
                    ))}
                  </ul>
                </aside>
              ) : null}
            </div>
          ) : null}
        </div>
      </section>
    </>
  );
}
