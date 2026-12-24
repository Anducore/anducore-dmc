import { usePortalLang } from "../lib/i18n";
import { PageHero } from "../components/marketing";
import { guideBySlug, guides, type GuideBlock } from "./guides-data";

function pick(lang: string, pt: string, en: string): string {
  return lang === "en" ? en : pt;
}

function GuideCommands({ lines }: { lines: string[] }) {
  return (
    <pre className="mt-4 overflow-x-auto rounded-2xl bg-slate-950 p-4 text-xs leading-6 text-cyan-100 shadow-inner">
      {lines.join("\n")}
    </pre>
  );
}

function GuideBlockRenderer({ block, lang }: { block: GuideBlock; lang: string }) {
  switch (block.kind) {
    case "h2":
      return <h2 className="mt-10 text-xl font-bold tracking-[-0.015em] text-slate-950">{pick(lang, block.pt, block.en)}</h2>;
    case "p":
      return <p className="mt-4 text-sm leading-7 text-slate-600">{pick(lang, block.pt, block.en)}</p>;
    case "list":
      return block.ordered ? (
        <ol className="mt-4 list-decimal space-y-2.5 pl-6 text-sm leading-7 text-slate-600 marker:font-semibold marker:text-cyan-700">
          {block.items.map((item, index) => (
            <li key={index}>{pick(lang, item.pt, item.en)}</li>
          ))}
        </ol>
      ) : (
        <ul className="mt-4 list-disc space-y-2.5 pl-6 text-sm leading-7 text-slate-600 marker:text-cyan-700">
          {block.items.map((item, index) => (
            <li key={index}>{pick(lang, item.pt, item.en)}</li>
          ))}
        </ul>
      );
    case "commands":
      return <GuideCommands lines={block.lines} />;
    case "note":
      return (
        <div className="mt-5 rounded-2xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm leading-6 text-amber-900">
          {pick(lang, block.pt, block.en)}
        </div>
      );
    case "cta":
      return (
        <div className="mt-6 flex flex-wrap gap-3">
          {block.buttons.map((button, index) => (
            <a
              key={index}
              className={`marketing-button ${button.primary ? "marketing-button-primary" : "marketing-button-secondary"}`}
              href={button.href}
            >
              {pick(lang, button.pt, button.en)}
            </a>
          ))}
        </div>
      );
  }
}

export function GuidesPage({ guideSlug }: { guideSlug?: string }) {
  const { lang, t } = usePortalLang();
  const current = guideBySlug(guideSlug);

  return (
    <>
      <PageHero
        eyebrow={t("Guias")}
        title={t("Aprenda a usar o Anducore DMC, passo a passo.")}
        description={t("Documentação de uso do sistema — da abertura da conta comercial à instalação e ativação do servidor local, passando por cada recurso do console. Selecione um guia na lista ao lado; os ainda em elaboração mostram o escopo planejado.")}
      />

      <section className="marketing-section pt-0">
        <div className="marketing-container grid grid-cols-1 gap-8 lg:grid-cols-[280px_minmax(0,1fr)]">
          <nav aria-label={t("Biblioteca de guias")} className="lg:sticky lg:top-24 lg:self-start">
            <div className="overflow-hidden rounded-3xl border border-cyan-100 bg-white/88 shadow-[0_20px_60px_rgb(8_145_178/0.08)] backdrop-blur">
              <div className="border-b border-cyan-100 px-5 py-4">
                <div className="text-xs font-bold uppercase tracking-[0.16em] text-cyan-800">{t("Biblioteca de guias")}</div>
                <p className="mt-1 text-xs leading-5 text-slate-500">
                  {t("{done} de {total} guias completos", {
                    done: String(guides.filter((guide) => guide.available).length),
                    total: String(guides.length),
                  })}
                </p>
              </div>
              <ul className="divide-y divide-slate-100">
                {guides.map((guide) => {
                  const active = guide.slug === current.slug;
                  return (
                    <li key={guide.slug}>
                      <a
                        href={`#/guias/${guide.slug}`}
                        aria-current={active ? "page" : undefined}
                        className={`block px-5 py-3.5 transition ${
                          active ? "bg-cyan-50/80 text-cyan-900" : "text-slate-600 hover:bg-slate-50 hover:text-slate-900"
                        }`}
                      >
                        <div className="flex items-center gap-3">
                          <span
                            className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-[11px] font-black ${
                              active ? "bg-cyan-600 text-white shadow-[0_8px_18px_rgb(8_145_178/0.35)]" : "bg-slate-100 text-slate-500"
                            }`}
                          >
                            {guide.number}
                          </span>
                          <div className="min-w-0">
                            <div className="truncate text-sm font-bold">{pick(lang, guide.pt.title, guide.en.title)}</div>
                            <div className="mt-0.5 text-[11px] leading-4 text-slate-500">{pick(lang, guide.pt.summary, guide.en.summary)}</div>
                          </div>
                        </div>
                        {!guide.available ? (
                          <span className="ml-10 mt-1.5 inline-block rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold uppercase tracking-[0.1em] text-amber-800">
                            {t("Em elaboração")}
                          </span>
                        ) : null}
                      </a>
                    </li>
                  );
                })}
              </ul>
            </div>
          </nav>

          <article className="min-w-0 rounded-3xl border border-cyan-100 bg-white/88 p-6 shadow-[0_20px_60px_rgb(8_145_178/0.08)] backdrop-blur sm:p-8">
            <div className="marketing-eyebrow">
              {current.number === "0" ? t("Guia de entrada") : `${t("Guia")} ${current.number}`}
            </div>
            <h1 className="mt-3 text-3xl font-bold tracking-[-0.03em] text-slate-950">{pick(lang, current.pt.title, current.en.title)}</h1>
            <p className="mt-2 text-sm leading-7 text-slate-500">{pick(lang, current.pt.summary, current.en.summary)}</p>

            {current.available ? (
              <div className="mt-2">
                {current.blocks.map((block, index) => (
                  <GuideBlockRenderer key={index} block={block} lang={lang} />
                ))}
              </div>
            ) : (
              <div className="mt-6">
                <div className="rounded-2xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm leading-6 text-amber-900">
                  <strong>{t("Guia em elaboração:")}</strong> {t("este conteúdo está sendo escrito e será publicado em breve. Escopo planejado:")} {current.plannedScope ? pick(lang, current.plannedScope.pt, current.plannedScope.en) : null}
                </div>
                <p className="mt-4 text-sm leading-7 text-slate-600">
                  {t("Enquanto isso, o início rápido cobre o caminho essencial e a página de suporte orienta o diagnóstico de problemas.")}
                </p>
                <div className="mt-5 flex flex-wrap gap-3">
                  <a className="marketing-button marketing-button-secondary" href="#/guias/inicio-rapido">{t("Ver início rápido")}</a>
                  <a className="marketing-button marketing-button-secondary" href="#/suporte">{t("Falar com o suporte")}</a>
                </div>
              </div>
            )}

            <div className="mt-10 flex flex-wrap items-center justify-between gap-3 border-t border-slate-100 pt-5">
              <p className="text-xs leading-5 text-slate-500">{t("Não encontrou o que procurava? A equipe de suporte pode ajudar.")}</p>
              <a className="marketing-button marketing-button-secondary" href="#/suporte/solicitacao">{t("Abrir solicitação de suporte")}</a>
            </div>
          </article>
        </div>
      </section>
    </>
  );
}
