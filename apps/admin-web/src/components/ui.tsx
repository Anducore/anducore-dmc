import type { ButtonHTMLAttributes, FormEvent, HTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes } from "react";
import { createContext, useContext, useEffect, useId, useRef, useState } from "react";
import { usePreferences } from "../lib/preferences";
import { Icon, type IconName } from "./icons";

/* ------------------------------------------------------------------ */
/* Form controls                                                       */
/* ------------------------------------------------------------------ */

const inputClasses =
  "w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2.5 text-base text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:cursor-not-allowed disabled:opacity-60 sm:py-2 sm:text-sm";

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
  const sizeClasses = size === "sm"
    ? "min-h-10 px-3 py-2 text-xs sm:min-h-8 sm:px-2.5 sm:py-1.5"
    : "min-h-11 px-4 py-2.5 text-sm sm:min-h-9 sm:py-2";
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
/* Toolbar menus                                                       */
/* ------------------------------------------------------------------ */

const MenuCloseContext = createContext<() => void>(() => undefined);

interface MenuProps {
  label: ReactNode;
  icon?: IconName;
  title?: string;
  // Pontinho no gatilho sinalizando que alguma função do grupo está ligada.
  active?: boolean;
  children: ReactNode;
}

// Menu suspenso de ações agrupadas em barras de ferramentas: o gatilho usa
// a mesma densidade "sm" dos botões vizinhos e o painel fecha por clique
// fora ou Esc. Itens de ação fecham ao selecionar; itens de alternância
// (MenuItem com checked) usam keepOpen para o novo estado ficar visível.
export function Menu({ label, icon, title, active = false, children }: MenuProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) {
      return;
    }
    function handlePointerDown(event: PointerEvent) {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    }
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setOpen(false);
      }
    }
    document.addEventListener("pointerdown", handlePointerDown);
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("pointerdown", handlePointerDown);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, [open]);

  return (
    <div ref={rootRef} className="relative">
      <Button
        type="button"
        size="sm"
        variant="secondary"
        title={title}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((current) => !current)}
      >
        {icon ? <Icon name={icon} size={14} /> : null}
        {label}
        <Icon name="chevron-down" size={12} className={`transition-transform ${open ? "rotate-180" : ""}`} />
        {active ? <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-cyan-400" /> : null}
      </Button>
      {/* O painel fica montado com o atributo hidden quando fechado (padrão
          disclosure com aria-expanded no gatilho): os seletores internos
          seguem acessíveis a testes de markup sem custo visual. */}
      <MenuCloseContext.Provider value={() => setOpen(false)}>
        <div
          hidden={!open}
          className="absolute left-0 top-full z-40 mt-1 min-w-64 rounded-md border border-slate-700 bg-slate-900 py-1 shadow-xl shadow-slate-950/60"
        >
          {children}
        </div>
      </MenuCloseContext.Provider>
    </div>
  );
}

interface MenuItemProps {
  icon?: IconName;
  // checked transforma o item em alternância (menuitemcheckbox) com a
  // caixa de marcação à direita; itens sem checked são ações comuns.
  checked?: boolean;
  danger?: boolean;
  disabled?: boolean;
  title?: string;
  description?: string;
  keepOpen?: boolean;
  onSelect: () => void;
  children: ReactNode;
}

export function MenuItem({ icon, checked, danger = false, disabled = false, title, description, keepOpen = false, onSelect, children }: MenuItemProps) {
  const close = useContext(MenuCloseContext);
  const toggle = checked !== undefined;
  return (
    <button
      type="button"
      role={toggle ? "menuitemcheckbox" : "menuitem"}
      aria-checked={toggle ? checked : undefined}
      disabled={disabled}
      title={title}
      className={`flex w-full items-start gap-2.5 px-3 py-2 text-left text-xs transition-colors disabled:cursor-not-allowed disabled:opacity-50 ${danger ? "text-red-300 hover:bg-red-500/10" : "text-slate-200 hover:bg-slate-800"}`}
      onClick={() => {
        onSelect();
        if (!keepOpen) {
          close();
        }
      }}
    >
      {icon ? <Icon name={icon} size={14} className="mt-0.5 shrink-0 text-slate-400" /> : null}
      <span className="min-w-0 flex-1">
        <span className="block font-medium">{children}</span>
        {description ? <span className="mt-0.5 block text-[11px] leading-snug text-slate-500">{description}</span> : null}
      </span>
      {toggle ? (
        <span aria-hidden="true" className={`mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded border ${checked ? "border-cyan-400 bg-cyan-400/20 text-cyan-300" : "border-slate-600 text-transparent"}`}>
          <Icon name="check" size={11} />
        </span>
      ) : null}
    </button>
  );
}

export function MenuSeparator() {
  return <div className="mx-1 my-1 border-t border-slate-800" />;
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
/* Dialogs                                                             */
/* ------------------------------------------------------------------ */

const focusableElementsSelector = "button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex='-1'])";

interface DialogFrameProps {
  title: string;
  description?: ReactNode;
  children: ReactNode;
  onClose: () => void;
}

export function DialogFrame({ title, description, children, onClose }: DialogFrameProps) {
  const titleId = useId();
  const descriptionId = useId();
  const panelRef = useRef<HTMLDivElement>(null);
  const onCloseRef = useRef(onClose);

  useEffect(() => {
    onCloseRef.current = onClose;
  }, [onClose]);

  useEffect(() => {
    const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const panel = panelRef.current;
    const focusable = panel ? Array.from(panel.querySelectorAll<HTMLElement>(focusableElementsSelector)) : [];
    const preferredFocus = panel?.querySelector<HTMLElement>("[data-autofocus='true']");
    (preferredFocus ?? focusable[0] ?? panel)?.focus();

    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        event.preventDefault();
        onCloseRef.current();
        return;
      }
      if (event.key !== "Tab" || !panelRef.current) {
        return;
      }
      const elements = Array.from(panelRef.current.querySelectorAll<HTMLElement>(focusableElementsSelector));
      if (elements.length === 0) {
        event.preventDefault();
        return;
      }
      const first = elements[0];
      const last = elements[elements.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    }

    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("keydown", handleKeyDown);
      if (previousFocus?.isConnected) {
        previousFocus.focus();
      }
    };
  }, []);

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-slate-950/70 backdrop-blur-sm sm:items-center sm:px-4 sm:py-6">
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={description ? descriptionId : undefined}
        tabIndex={-1}
        className="max-h-[88dvh] w-full overflow-y-auto rounded-t-2xl border border-b-0 border-slate-700 bg-slate-900 p-4 pb-[calc(1rem_+_env(safe-area-inset-bottom))] text-slate-100 shadow-2xl outline-none sm:max-h-[90vh] sm:max-w-md sm:rounded-lg sm:border-b sm:p-5"
      >
        <h2 id={titleId} className="text-base font-semibold tracking-tight text-slate-50">{title}</h2>
        {description ? <div id={descriptionId} className="mt-2 text-sm leading-6 text-slate-400">{description}</div> : null}
        {children}
      </div>
    </div>
  );
}

interface ConfirmDialogProps {
  title: string;
  description?: ReactNode;
  children?: ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  destructive?: boolean;
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

export function ConfirmDialog({ title, description, children, confirmLabel, cancelLabel, destructive = false, busy = false, onConfirm, onCancel }: ConfirmDialogProps) {
  const { t } = usePreferences();
  return (
    <DialogFrame title={title} description={description} onClose={onCancel}>
      {children}
      <div className="mt-6 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <Button type="button" variant="secondary" className="w-full sm:w-auto" data-autofocus={destructive ? "true" : undefined} disabled={busy} onClick={onCancel}>
          {cancelLabel ?? t("Cancelar")}
        </Button>
        <Button type="button" variant={destructive ? "danger" : "primary"} className="w-full sm:w-auto" data-autofocus={destructive ? undefined : "true"} loading={busy} onClick={onConfirm}>
          {confirmLabel ?? t("Confirmar")}
        </Button>
      </div>
    </DialogFrame>
  );
}

interface PromptDialogProps {
  title: string;
  description?: ReactNode;
  label: string;
  initialValue?: string;
  hint?: string;
  inputType?: string;
  min?: number;
  max?: number;
  confirmLabel?: string;
  cancelLabel?: string;
  destructive?: boolean;
  validate?: (value: string) => string;
  onSubmit: (value: string) => void;
  onCancel: () => void;
}

export function PromptDialog({ title, description, label, initialValue = "", hint, inputType = "text", min, max, confirmLabel, cancelLabel, destructive = false, validate, onSubmit, onCancel }: PromptDialogProps) {
  const { t } = usePreferences();
  const [value, setValue] = useState(initialValue);
  const [validationError, setValidationError] = useState("");

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    const error = validate?.(value) ?? "";
    if (error) {
      setValidationError(error);
      return;
    }
    onSubmit(value);
  }

  return (
    <DialogFrame title={title} description={description} onClose={onCancel}>
      <form className="mt-4" onSubmit={handleSubmit}>
        <TextField label={label} hint={validationError || hint} type={inputType} min={min} max={max} value={value} data-autofocus="true" autoComplete="off" onChange={(event) => { setValue(event.target.value); setValidationError(""); }} />
        <div className="mt-6 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
          <Button type="button" variant="secondary" className="w-full sm:w-auto" onClick={onCancel}>{cancelLabel ?? t("Cancelar")}</Button>
          <Button type="submit" variant={destructive ? "danger" : "primary"} className="w-full sm:w-auto">{confirmLabel ?? t("Confirmar")}</Button>
        </div>
      </form>
    </DialogFrame>
  );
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
  collapsible?: boolean;
  defaultCollapsed?: boolean;
}

export function Panel({ title, description, actions, children, className = "", bodyClassName = "", flush = false, collapsible = false, defaultCollapsed = false }: PanelProps) {
  const { t } = usePreferences();
  const [expanded, setExpanded] = useState(!defaultCollapsed);
  const bodyId = useId();
  const showBody = !collapsible || expanded;
  return (
    <Card className={className}>
      <header className={`flex flex-col gap-2 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:px-5 ${showBody ? "border-b border-slate-800" : ""}`}>
        {collapsible ? (
          <h2 className="min-w-0 flex-1 text-sm font-semibold tracking-wide text-slate-100">
            <button
              type="button"
              className="group flex w-full items-center gap-3 text-left"
              aria-expanded={expanded}
              aria-controls={bodyId}
              aria-label={`${expanded ? t("Recolher") : t("Expandir")}: ${title}`}
              onClick={() => setExpanded((current) => !current)}
            >
              <span className="min-w-0 flex-1">
                <span className="block">{title}</span>
                {description ? <span className="mt-0.5 block text-xs font-normal text-slate-400">{description}</span> : null}
              </span>
              <span className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-full border border-slate-700 bg-slate-950/70 text-slate-400 transition group-hover:border-slate-500 group-hover:text-cyan-200 ${expanded ? "rotate-180 border-cyan-500/30 text-cyan-300" : ""}`}>
                <Icon name="chevron-down" size={14} />
              </span>
            </button>
          </h2>
        ) : (
          <div className="min-w-0">
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{title}</h2>
            {description ? <p className="mt-0.5 text-xs text-slate-400">{description}</p> : null}
          </div>
        )}
        {actions ? <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div> : null}
      </header>
      {showBody ? <div id={bodyId} className={flush ? bodyClassName : `px-4 py-4 sm:px-5 ${bodyClassName}`}>{children}</div> : null}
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
        <h1 className="text-lg font-semibold tracking-tight text-slate-50 sm:text-xl">{title}</h1>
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

const statusToneClasses: Record<StatusTone, { dot: string; badge: string }> = {
  success: { dot: "bg-emerald-400", badge: "border-emerald-500/35 bg-emerald-500/10 text-emerald-300" },
  warning: { dot: "bg-amber-400", badge: "border-amber-500/35 bg-amber-500/10 text-amber-300" },
  error: { dot: "bg-red-400", badge: "border-red-500/35 bg-red-500/10 text-red-300" },
  neutral: { dot: "bg-slate-500", badge: "border-slate-600 bg-slate-800/70 text-slate-300" },
  info: { dot: "bg-cyan-400", badge: "border-cyan-500/35 bg-cyan-500/10 text-cyan-300" },
};

export function StatusBadge({ tone, children }: { tone: StatusTone; children: ReactNode }) {
  const toneClass = statusToneClasses[tone];
  return (
    <span className={`inline-flex select-none items-center gap-1.5 whitespace-nowrap rounded-full border px-2 py-0.5 text-xs font-semibold ${toneClass.badge}`}>
      <span aria-hidden="true" className={`h-1.5 w-1.5 rounded-full ${toneClass.dot}`} />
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

export function DataTable({ children, minWidth = "44rem", tableClassName = "" }: { children: ReactNode; minWidth?: string; tableClassName?: string }) {
  return (
    <div className="overflow-x-auto">
      <table className={`w-full text-left text-sm ${tableClassName}`.trim()} style={{ minWidth }}>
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
