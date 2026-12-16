import type { ReactNode } from "react";

export function DetailBlock({ title, description, actions, children, className = "" }: {
  title: string;
  description?: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={`rounded-lg border border-slate-800 bg-slate-950/35 p-4 ${className}`}>
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <h3 className="text-sm font-semibold tracking-wide text-slate-100">{title}</h3>
          {description ? <p className="mt-1 text-sm text-slate-400">{description}</p> : null}
        </div>
        {actions ? <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div> : null}
      </div>
      <div className="mt-4">{children}</div>
    </section>
  );
}

export function EmptyDetail({ children }: { children: ReactNode }) {
  return <p className="rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">{children}</p>;
}

export function Field({ label, value }: { label: string; value?: string }) {
  return (
    <div className="min-w-0 rounded-md border border-slate-800/80 bg-slate-950/45 px-3 py-2.5">
      <dt className="text-xs uppercase tracking-wide text-slate-500">{label}</dt>
      <dd className="mt-1 break-words text-sm text-slate-200">{value || "—"}</dd>
    </div>
  );
}
