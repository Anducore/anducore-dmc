import { useEffect, useState } from "react";

import { api, errorMessage } from "../lib/api";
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

const contractStatusLabel: Record<string, string> = {
  draft: "Minuta em revisão",
  current: "Vigente",
  superseded: "Substituída",
};

function formatContractDate(value: string) {
  if (!value) {
    return "";
  }
  const parsed = new Date(`${value}T00:00:00`);
  if (Number.isNaN(parsed.getTime())) {
    return value;
  }
  return new Intl.DateTimeFormat("pt-BR", { dateStyle: "long" }).format(parsed);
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

export function ContractPage({ version }: { version?: string }) {
  const [index, setIndex] = useState<ContractIndexResponse | null>(null);
  const [document, setDocument] = useState<ContractDocument | null>(null);
  const [currentVersion, setCurrentVersion] = useState("");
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
          setLoadError("Nenhuma versão contratual foi publicada ainda.");
          return;
        }
        const result = await api<ContractVersionResponse>(`/contracts/eula/versions/${encodeURIComponent(target)}`);
        if (cancelled) {
          return;
        }
        setDocument(result.document);
        setCurrentVersion(result.current_version);
      } catch (cause) {
        if (!cancelled) {
          setLoadError(version ? "A versão contratual solicitada não foi encontrada." : errorMessage(cause));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [version]);

  const superseded = document ? Boolean(currentVersion) && document.version !== currentVersion : false;

  return (
    <>
      <PageHero
        eyebrow="Contrato — EULA"
        title={document ? document.title : "Termos contratuais do Anducore DMC."}
        description={
          document
            ? `Versão contratual ${document.version}` +
              (document.effective_date ? `, vigente desde ${formatContractDate(document.effective_date)}` : " (data de vigência a definir)") +
              "."
            : "Carregando a versão contratual publicada."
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
                {document.status === "draft" ? (
                  <div className="contract-banner contract-banner-warning" role="note">
                    Minuta em revisão jurídica — este documento ainda não é a versão contratual vigente.
                  </div>
                ) : null}
                {document.status !== "draft" && superseded ? (
                  <div className="contract-banner" role="note">
                    Esta versão foi substituída pela versão contratual {currentVersion}.{" "}
                    <a href="#/contrato">Ver a versão vigente</a>.
                  </div>
                ) : null}
                {document.notice ? <p className="contract-notice">{document.notice}</p> : null}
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
                    Texto juridicamente prevalente: {document.prevailing_language === "pt-BR" ? "português (Brasil)" : document.prevailing_language}.
                  </p>
                ) : null}
              </article>
              {index ? (
                <aside className="contract-history" aria-label="Histórico de versões contratuais">
                  <h2>Versões contratuais</h2>
                  <p className="contract-history-lead">
                    Cada versão permanece disponível em endereço imutável. Instaladores e avisos de atualização referenciam a versão exata de cada artefato.
                  </p>
                  <ul>
                    {index.versions.map((entry) => (
                      <li key={entry.version}>
                        <a className={entry.version === document.version ? "contract-history-active" : ""} href={`#/contrato/v/${entry.version}`}>
                          {entry.version}
                        </a>
                        <span className={`contract-status contract-status-${entry.status}`}>{contractStatusLabel[entry.status] ?? entry.status}</span>
                        {entry.effective_date ? <span className="contract-history-date">{formatContractDate(entry.effective_date)}</span> : null}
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
