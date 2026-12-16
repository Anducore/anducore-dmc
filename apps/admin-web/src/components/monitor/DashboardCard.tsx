import { useEffect, useState, type ReactNode } from "react";
import { usePreferences } from "../../lib/preferences";
import { Icon, type IconName } from "../icons";
import type { DashboardTone } from "./model";

const toneClasses: Record<DashboardTone, { border: string; icon: string; badge: string }> = {
  success: {
    border: "border-emerald-500/25 hover:border-emerald-400/45",
    icon: "border-emerald-500/25 bg-emerald-500/10 text-emerald-300",
    badge: "border-emerald-500/30 bg-emerald-500/10 text-emerald-300",
  },
  warning: {
    border: "border-amber-500/35 hover:border-amber-400/60",
    icon: "border-amber-500/30 bg-amber-500/10 text-amber-300",
    badge: "border-amber-500/35 bg-amber-500/10 text-amber-300",
  },
  error: {
    border: "border-red-500/40 hover:border-red-400/65",
    icon: "border-red-500/35 bg-red-500/10 text-red-300",
    badge: "border-red-500/40 bg-red-500/10 text-red-300",
  },
  neutral: {
    border: "border-slate-800 hover:border-slate-600",
    icon: "border-slate-700 bg-slate-950/80 text-slate-300",
    badge: "border-slate-700 bg-slate-800/70 text-slate-300",
  },
  info: {
    border: "border-cyan-500/25 hover:border-cyan-400/45",
    icon: "border-cyan-500/25 bg-cyan-500/10 text-cyan-300",
    badge: "border-cyan-500/30 bg-cyan-500/10 text-cyan-300",
  },
};

interface DashboardCardProps {
  id: string;
  title: string;
  icon: IconName;
  tone: DashboardTone;
  status?: string;
  summary: ReactNode;
  expanded: boolean;
  featured?: boolean;
  onToggle: () => void;
  children: ReactNode;
}

export default function DashboardCard({ id, title, icon, tone, status, summary, expanded, featured = false, onToggle, children }: DashboardCardProps) {
  const { t } = usePreferences();
  const [hasOpened, setHasOpened] = useState(expanded);
  const toneClass = toneClasses[tone];
  const contentId = `${id}-content`;
  const summaryId = `${id}-summary`;

  useEffect(() => {
    if (expanded) {
      setHasOpened(true);
    }
  }, [expanded]);

  useEffect(() => {
    if (!expanded) {
      return;
    }
    function handleKeyDown(event: KeyboardEvent) {
      const target = event.target as HTMLElement | null;
      const editing = target?.closest("input, select, textarea, [contenteditable='true'], [role='dialog']");
      if (event.key === "Escape" && !editing && !document.querySelector("[role='dialog']")) {
        onToggle();
      }
    }
    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [expanded, onToggle]);

  const widthClass = expanded ? "md:col-span-2 xl:col-span-4" : featured ? "md:col-span-2" : "";

  return (
    <article className={`group/card relative overflow-hidden rounded-xl border bg-slate-900/75 shadow-sm transition-all duration-300 ease-out motion-reduce:transition-none ${widthClass} ${toneClass.border} ${expanded ? "shadow-xl shadow-slate-950/30 ring-1 ring-cyan-400/10" : "hover:bg-slate-900"}`}>
      <div className="relative p-4 sm:p-5">
        <div className="flex items-start gap-3">
          <span className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border transition ${toneClass.icon}`}>
            <Icon name={icon} size={19} />
          </span>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-sm font-semibold tracking-wide text-slate-100">{title}</h2>
              {status ? <span className={`rounded-full border px-2 py-0.5 text-[11px] font-semibold ${toneClass.badge}`}>{status}</span> : null}
            </div>
            <div className={`grid transition-[grid-template-rows] duration-300 ease-out motion-reduce:transition-none ${expanded ? "grid-rows-[0fr]" : "grid-rows-[1fr]"}`}>
              <div className="min-h-0 overflow-hidden">
                <div
                  id={summaryId}
                  aria-hidden={expanded}
                  inert={expanded}
                  className={`pt-3 transition-opacity duration-200 motion-reduce:transition-none ${expanded ? "opacity-0" : "opacity-100 delay-100"}`}
                >
                  {summary}
                </div>
              </div>
            </div>
          </div>
          <span className={`mt-1 flex h-7 w-7 shrink-0 items-center justify-center rounded-full border border-slate-700 bg-slate-950/70 text-slate-400 transition duration-300 group-hover/card:text-cyan-200 ${expanded ? "rotate-90 border-cyan-500/30 text-cyan-300" : ""}`}>
            <Icon name="chevron-right" size={14} />
          </span>
        </div>
        <button
          type="button"
          className="absolute inset-0 z-10 cursor-pointer rounded-t-xl outline-none transition focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-cyan-300/70"
          aria-expanded={expanded}
          aria-controls={contentId}
          aria-describedby={expanded ? undefined : summaryId}
          aria-label={`${expanded ? t("Recolher") : t("Expandir")}: ${title}${status ? `, ${status}` : ""}`}
          onClick={onToggle}
        />
      </div>
      <div
        id={contentId}
        aria-hidden={!expanded}
        inert={!expanded}
        className={`grid transition-[grid-template-rows] duration-300 ease-out motion-reduce:transition-none ${expanded ? "grid-rows-[1fr]" : "grid-rows-[0fr]"}`}
      >
        <div className="min-h-0 overflow-hidden">
          <div className={`border-t border-slate-800/90 px-4 py-4 transition-opacity duration-200 motion-reduce:transition-none sm:px-5 sm:py-5 ${expanded ? "opacity-100 delay-100" : "opacity-0"}`}>
            {hasOpened || expanded ? children : null}
          </div>
        </div>
      </div>
    </article>
  );
}
