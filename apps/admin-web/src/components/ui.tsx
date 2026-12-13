import type { ButtonHTMLAttributes, HTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes } from "react";
import { useId } from "react";
import { usePreferences } from "../lib/preferences";

/* ------------------------------------------------------------------ */
/* Form controls                                                       */
/* ------------------------------------------------------------------ */

const inputClasses =
  "w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:cursor-not-allowed disabled:opacity-60";

interface TextFieldProps extends InputHTMLAttributes<HTMLInputElement> {
  label: string;
  hint?: string;
}

export function TextField({ label, hint, id, ...props }: TextFieldProps) {
  const generatedId = useId();
  const inputId = id ?? generatedId;
  return (
    <label className="block" htmlFor={inputId}>
      <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{label}</span>
      <input id={inputId} className={inputClasses} {...props} />
      {hint ? <span className="mt-1.5 block text-xs text-slate-500">{hint}</span> : null}
    </label>
  );
}

interface SelectFieldProps extends SelectHTMLAttributes<HTMLSelectElement> {
  label: string;
  hint?: string;
  children: ReactNode;
}

export function SelectField({ label, hint, id, children, ...props }: SelectFieldProps) {
  const generatedId = useId();
  const inputId = id ?? generatedId;
  return (
    <label className="block" htmlFor={inputId}>
      <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{label}</span>
      <select id={inputId} className={inputClasses} {...props}>
        {children}
      </select>
      {hint ? <span className="mt-1.5 block text-xs text-slate-500">{hint}</span> : null}
    </label>
  );
}

/* ------------------------------------------------------------------ */
/* Buttons                                                             */
/* ------------------------------------------------------------------ */

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  loading?: boolean;
  variant?: "primary" | "secondary" | "danger" | "ghost";
  size?: "sm" | "md";
}

const buttonVariants = {
  primary: "bg-cyan-500 font-semibold text-slate-950 hover:bg-cyan-400",
  secondary: "border border-slate-700 bg-slate-900 font-medium text-slate-200 hover:border-slate-500 hover:bg-slate-800",
  danger: "bg-red-600 font-semibold text-white hover:bg-red-500",
  ghost: "font-medium text-slate-400 hover:bg-slate-800 hover:text-slate-100",
};

export function Button({ loading, variant = "primary", size = "md", children, disabled, className = "", ...props }: ButtonProps) {
  const { t } = usePreferences();
  const sizeClasses = size === "sm" ? "px-2.5 py-1.5 text-xs" : "px-4 py-2 text-sm";
  return (
    <button
      className={`inline-flex items-center justify-center gap-1.5 rounded-md transition focus:outline-none focus:ring-2 focus:ring-cyan-300/60 disabled:cursor-not-allowed disabled:opacity-55 ${sizeClasses} ${buttonVariants[variant]} ${className}`}
      disabled={disabled || loading}
      {...props}
    >
      {loading ? t("Aguarde...") : children}
    </button>
  );
}

export function PrimaryButton({ loading, children, disabled, className = "", ...props }: ButtonProps) {
  return (
    <Button loading={loading} disabled={disabled} className={`w-full ${className}`} {...props}>
      {children}
    </Button>
  );
}

/* ------------------------------------------------------------------ */
/* Feedback                                                            */
/* ------------------------------------------------------------------ */

interface AlertProps {
  variant: "error" | "success" | "info";
  children: ReactNode;
}

export function Alert({ variant, children }: AlertProps) {
  const classes = {
    error: "border-red-500/40 bg-red-500/10 text-red-200",
    success: "border-emerald-500/40 bg-emerald-500/10 text-emerald-200",
    info: "border-cyan-500/40 bg-cyan-500/10 text-cyan-100",
  }[variant];
  return <div className={`rounded-md border px-3.5 py-2.5 text-sm ${classes}`}>{children}</div>;
}

/* ------------------------------------------------------------------ */
/* Surfaces                                                            */
/* ------------------------------------------------------------------ */

export function Card({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-lg border border-slate-800 bg-slate-900/70 ${className}`}>{children}</section>;
}

interface PanelProps {
  title: string;
  description?: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
  bodyClassName?: string;
  flush?: boolean;
}

export function Panel({ title, description, actions, children, className = "", bodyClassName = "", flush = false }: PanelProps) {
  return (
    <Card className={className}>
      <header className="flex flex-col gap-2 border-b border-slate-800 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:px-5">
        <div className="min-w-0">
          <h2 className="text-sm font-semibold tracking-wide text-slate-100">{title}</h2>
          {description ? <p className="mt-0.5 text-xs text-slate-400">{description}</p> : null}
        </div>
        {actions ? <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div> : null}
      </header>
      <div className={flush ? bodyClassName : `px-4 py-4 sm:px-5 ${bodyClassName}`}>{children}</div>
    </Card>
  );
}

/* ------------------------------------------------------------------ */
/* Page structure                                                      */
/* ------------------------------------------------------------------ */

interface PageHeaderProps {
  title: string;
  description?: string;
  actions?: ReactNode;
}

export function PageHeader({ title, description, actions }: PageHeaderProps) {
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
      <div className="min-w-0">
        <h1 className="text-xl font-semibold tracking-tight text-slate-50">{title}</h1>
        {description ? <p className="mt-1 max-w-3xl text-sm text-slate-400">{description}</p> : null}
      </div>
      {actions ? <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div> : null}
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Data display                                                        */
/* ------------------------------------------------------------------ */

type StatusTone = "success" | "warning" | "error" | "neutral" | "info";

const statusToneClasses: Record<StatusTone, { dot: string; text: string }> = {
  success: { dot: "bg-emerald-400", text: "text-emerald-300" },
  warning: { dot: "bg-amber-400", text: "text-amber-300" },
  error: { dot: "bg-red-400", text: "text-red-300" },
  neutral: { dot: "bg-slate-500", text: "text-slate-400" },
  info: { dot: "bg-cyan-400", text: "text-cyan-300" },
};

export function StatusBadge({ tone, children }: { tone: StatusTone; children: ReactNode }) {
  const toneClass = statusToneClasses[tone];
  return (
    <span className={`inline-flex items-center gap-1.5 whitespace-nowrap text-xs font-medium ${toneClass.text}`}>
      <span className={`h-1.5 w-1.5 rounded-full ${toneClass.dot}`} />
      {children}
    </span>
  );
}

interface StatCardProps {
  label: string;
  value: ReactNode;
  hint?: ReactNode;
  tone?: StatusTone;
  href?: string;
}

export function StatCard({ label, value, hint, tone, href }: StatCardProps) {
  const body = (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-medium uppercase tracking-wide text-slate-400">{label}</span>
        {tone ? <span className={`h-2 w-2 rounded-full ${statusToneClasses[tone].dot}`} /> : null}
      </div>
      <div className="mt-2 text-2xl font-semibold tracking-tight text-slate-50">{value}</div>
      {hint ? <div className="mt-1 text-xs text-slate-500">{hint}</div> : null}
    </>
  );
  const classes = "block rounded-lg border border-slate-800 bg-slate-900/70 px-4 py-3.5 transition";
  if (href) {
    return (
      <a href={href} className={`${classes} hover:border-slate-600 hover:bg-slate-900`}>
        {body}
      </a>
    );
  }
  return <div className={classes}>{body}</div>;
}

export function EmptyState({ title, description, action }: { title: string; description?: string; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center px-6 py-12 text-center">
      <p className="text-sm font-medium text-slate-300">{title}</p>
      {description ? <p className="mt-1 max-w-md text-xs text-slate-500">{description}</p> : null}
      {action ? <div className="mt-4">{action}</div> : null}
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Table primitives                                                    */
/* ------------------------------------------------------------------ */

export function DataTable({ children, minWidth = "44rem" }: { children: ReactNode; minWidth?: string }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm" style={{ minWidth }}>
        {children}
      </table>
    </div>
  );
}

export function TableHead({ children }: { children: ReactNode }) {
  return <thead className="border-b border-slate-800 bg-slate-950/60 text-[11px] font-semibold uppercase tracking-wider text-slate-500">{children}</thead>;
}

interface TableRowProps extends HTMLAttributes<HTMLTableRowElement> {
  children: ReactNode;
}

export function TableRow({ children, className = "", ...props }: TableRowProps) {
  return <tr className={`transition-colors hover:bg-slate-800/40 ${className}`} {...props}>{children}</tr>;
}

export function Th({ children, className = "" }: { children?: ReactNode; className?: string }) {
  return <th className={`px-4 py-2.5 font-semibold sm:px-5 ${className}`}>{children}</th>;
}

export function Td({ children, className = "", colSpan, onClick }: { children?: ReactNode; className?: string; colSpan?: number; onClick?: () => void }) {
  return <td className={`px-4 py-3 align-middle sm:px-5 ${className}`} colSpan={colSpan} onClick={onClick}>{children}</td>;
}
