export function BrandMark({ size = "md" }: { size?: "sm" | "md" | "lg" }) {
  const classes = size === "lg" ? "h-14 w-14" : size === "sm" ? "h-8 w-8" : "h-10 w-10";
  return <img src="/anducore-logo.svg" alt="" className={`brand-mark object-contain ${classes}`} aria-hidden="true" />;
}

export function BrandLockup({ subtitle = "Device Management Center", compact = false }: { subtitle?: string; compact?: boolean }) {
  return (
    <div className="flex items-center gap-3">
      <BrandMark size={compact ? "sm" : "md"} />
      <div className="leading-tight">
        <div className="text-sm font-bold tracking-tight text-inherit">Anducore</div>
        {!compact ? <div className="text-[11px] font-medium uppercase tracking-[0.16em] opacity-65">{subtitle}</div> : null}
      </div>
    </div>
  );
}
