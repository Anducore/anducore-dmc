export function BrandMark({ size = "md" }: { size?: "sm" | "md" | "lg" }) {
  const classes = size === "lg" ? "h-14 w-14 rounded-2xl text-2xl" : size === "sm" ? "h-8 w-8 rounded-lg text-sm" : "h-10 w-10 rounded-xl text-lg";
  return (
    <div className={`brand-mark relative flex items-center justify-center font-black text-white ${classes}`} aria-hidden="true">
      <span className="relative z-10 -translate-y-px">A</span>
    </div>
  );
}

export function BrandLockup({ subtitle = "Device Management Center", compact = false }: { subtitle?: string; compact?: boolean }) {
  return (
    <div className="flex items-center gap-3">
      <BrandMark size={compact ? "sm" : "md"} />
      <div className="leading-tight">
        <div className="text-sm font-bold tracking-tight text-inherit">Anducore DMC</div>
        {!compact ? <div className="text-[11px] font-medium uppercase tracking-[0.16em] opacity-65">{subtitle}</div> : null}
      </div>
    </div>
  );
}
