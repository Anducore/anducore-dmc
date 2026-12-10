import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes } from "react";
import { useId } from "react";

export function TextField({ label, hint, id, ...props }: InputHTMLAttributes<HTMLInputElement> & { label: string; hint?: string }) {
  const generatedId = useId();
  const inputId = id ?? generatedId;
  return (
    <label className="block" htmlFor={inputId}>
      <span className="mb-1.5 block text-xs font-semibold uppercase tracking-[0.14em] text-slate-400">{label}</span>
      <input
        id={inputId}
        className="w-full rounded-lg border border-slate-700 bg-slate-950/80 px-3.5 py-2.5 text-sm text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-cyan-400 focus:ring-4 focus:ring-cyan-400/10 disabled:cursor-not-allowed disabled:opacity-60"
        {...props}
      />
      {hint ? <span className="mt-1.5 block text-xs leading-5 text-slate-500">{hint}</span> : null}
    </label>
  );
}

export function SelectField({ label, hint, id, children, ...props }: SelectHTMLAttributes<HTMLSelectElement> & { label: string; hint?: string; children: ReactNode }) {
  const generatedId = useId();
  const inputId = id ?? generatedId;
  return (
    <label className="block" htmlFor={inputId}>
      <span className="mb-1.5 block text-xs font-semibold uppercase tracking-[0.14em] text-slate-400">{label}</span>
      <select
        id={inputId}
        className="w-full rounded-lg border border-slate-700 bg-slate-950/80 px-3.5 py-2.5 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-4 focus:ring-cyan-400/10 disabled:cursor-not-allowed disabled:opacity-60"
        {...props}
      >
        {children}
      </select>
      {hint ? <span className="mt-1.5 block text-xs leading-5 text-slate-500">{hint}</span> : null}
    </label>
  );
}

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  loading?: boolean;
  variant?: "primary" | "secondary" | "ghost" | "danger";
  size?: "sm" | "md";
}

const variants = {
  primary: "bg-cyan-400 font-semibold text-slate-950 shadow-lg shadow-cyan-950/30 hover:bg-cyan-300",
  secondary: "border border-slate-700 bg-slate-900/80 font-medium text-slate-200 hover:border-slate-500 hover:bg-slate-800",
  ghost: "font-medium text-slate-400 hover:bg-slate-800/80 hover:text-slate-100",
  danger: "bg-red-600 font-semibold text-white hover:bg-red-500",
};

export function Button({ loading, variant = "primary", size = "md", children, disabled, className = "", ...props }: ButtonProps) {
  const sizeClasses = size === "sm" ? "px-2.5 py-1.5 text-xs" : "px-4 py-2.5 text-sm";
  return (
    <button
      className={`inline-flex items-center justify-center gap-2 rounded-lg transition focus:outline-none focus:ring-4 focus:ring-cyan-300/20 disabled:cursor-not-allowed disabled:opacity-55 ${sizeClasses} ${variants[variant]} ${className}`}
      disabled={disabled || loading}
      {...props}
    >
      {loading ? "Aguarde..." : children}
    </button>
  );
}

export function Alert({ variant, children }: { variant: "error" | "success" | "info" | "warning"; children: ReactNode }) {
  const classes = {
    error: "border-red-500/35 bg-red-500/10 text-red-100",
    success: "border-emerald-500/35 bg-emerald-500/10 text-emerald-100",
    info: "border-cyan-500/35 bg-cyan-500/10 text-cyan-100",
    warning: "border-amber-500/35 bg-amber-500/10 text-amber-100",
  }[variant];
  return <div className={`rounded-lg border px-4 py-3 text-sm leading-6 ${classes}`}>{children}</div>;
}

export function Card({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-2xl border border-slate-800/90 bg-slate-900/72 shadow-2xl shadow-slate-950/25 backdrop-blur ${className}`}>{children}</section>;
}

export function Panel({ title, description, actions, children, className = "", flush = false }: { title: string; description?: string; actions?: ReactNode; children: ReactNode; className?: string; flush?: boolean }) {
  return (
    <Card className={className}>
      <header className="flex flex-col gap-3 border-b border-slate-800 px-5 py-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 className="text-base font-semibold text-slate-100">{title}</h2>
          {description ? <p className="mt-1 text-sm leading-6 text-slate-400">{description}</p> : null}
        </div>
        {actions ? <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div> : null}
      </header>
      <div className={flush ? "" : "p-5"}>{children}</div>
    </Card>
  );
}

export function Badge({ tone = "neutral", children }: { tone?: "success" | "warning" | "danger" | "neutral" | "info"; children: ReactNode }) {
  const classes = {
    success: "border-emerald-500/35 bg-emerald-500/10 text-emerald-200",
    warning: "border-amber-500/35 bg-amber-500/10 text-amber-200",
    danger: "border-red-500/35 bg-red-500/10 text-red-200",
    neutral: "border-slate-600 bg-slate-800/70 text-slate-300",
    info: "border-cyan-500/35 bg-cyan-500/10 text-cyan-200",
  }[tone];
  return <span className={`inline-flex items-center rounded-full border px-2.5 py-1 text-xs font-medium ${classes}`}>{children}</span>;
}

export function LoadingBlock({ message = "Carregando..." }: { message?: string }) {
  return (
    <div className="flex items-center justify-center rounded-xl border border-dashed border-slate-700 px-4 py-10 text-sm text-slate-400">
      {message}
    </div>
  );
}
