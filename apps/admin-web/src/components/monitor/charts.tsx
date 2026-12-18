import { useId, useMemo } from "react";
import { formatPercent, formatRate } from "../../lib/format";
import { usePreferences } from "../../lib/preferences";
import type { DeviceMetrics } from "../../types";
import { numericValue, type DashboardTone } from "./model";

const usageToneClasses: Record<DashboardTone, string> = {
  success: "bg-emerald-400",
  warning: "bg-amber-400",
  error: "bg-red-400",
  neutral: "bg-slate-500",
  info: "bg-cyan-400",
};

export function UsageBar({ value, tone = "info", className = "" }: { value?: number; tone?: DashboardTone; className?: string }) {
  const width = Math.max(0, Math.min(100, value ?? 0));
  return (
    <div className={`h-2 overflow-hidden rounded-full bg-slate-800 ${className}`}>
      <div className={`h-full rounded-full transition-all duration-500 ${usageToneClasses[tone]}`} style={{ width: `${width}%` }} />
    </div>
  );
}

export interface TrendSeries {
  label: string;
  color: string;
  selectValue: (metric: DeviceMetrics) => number;
}

interface TrendChartProps {
  label: string;
  metrics: DeviceMetrics[];
  series: TrendSeries[];
  color?: string;
  maxValue?: number;
  formatValue?: (value: number) => string;
  compact?: boolean;
  emptyMessage?: string;
}

function normalizeSeriesValues(samples: DeviceMetrics[], series: TrendSeries[], fixedMax?: number) {
  if (fixedMax && fixedMax > 0) {
    return fixedMax;
  }
  let highest = 0;
  for (const metric of samples) {
    for (const item of series) {
      highest = Math.max(highest, numericValue(item.selectValue(metric)));
    }
  }
  return highest > 0 ? highest * 1.15 : 1;
}

export interface MetricsTimeScale {
  startMs: number;
  endMs: number;
  durationMs: number;
  sampleCount: number;
  timestampedSampleCount: number;
}

export function buildMetricsTimeScale(samples: DeviceMetrics[]): MetricsTimeScale | null {
  const timestamps = samples.map((metric) => numericValue(metric.timestampMs)).filter((timestamp) => timestamp > 0);
  if (timestamps.length === 0) {
    return null;
  }
  const startMs = Math.min(...timestamps);
  const endMs = Math.max(...timestamps);
  return {
    startMs,
    endMs,
    durationMs: Math.max(0, endMs - startMs),
    sampleCount: samples.length,
    timestampedSampleCount: timestamps.length,
  };
}

export function formatCompactDuration(durationMs: number) {
  const totalMinutes = Math.max(0, Math.round(durationMs / 60000));
  if (totalMinutes < 1) {
    return "<1 min";
  }
  if (totalMinutes < 120) {
    return `${totalMinutes} min`;
  }
  const hours = Math.floor(totalMinutes / 60);
  const minutes = totalMinutes % 60;
  if (hours < 48) {
    return minutes > 0 ? `${hours}h ${minutes}min` : `${hours}h`;
  }
  const days = Math.floor(hours / 24);
  const remainingHours = hours % 24;
  return remainingHours > 0 ? `${days}d ${remainingHours}h` : `${days}d`;
}

function formatScaleEndpoint(valueMs: number, includeDate: boolean, language: string) {
  const options: Intl.DateTimeFormatOptions = includeDate
    ? { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" }
    : { hour: "2-digit", minute: "2-digit" };
  return new Intl.DateTimeFormat(language, options).format(new Date(valueMs));
}

function scaleIncludesMultipleDays(scale: MetricsTimeScale) {
  const start = new Date(scale.startMs);
  const end = new Date(scale.endMs);
  return start.getFullYear() !== end.getFullYear() || start.getMonth() !== end.getMonth() || start.getDate() !== end.getDate();
}

function timeScaledX(metric: DeviceMetrics, index: number, sampleCount: number, scale: MetricsTimeScale | null) {
  if (scale && scale.durationMs > 0) {
    const timestamp = numericValue(metric.timestampMs);
    if (timestamp > 0) {
      return Math.max(0, Math.min(100, ((timestamp - scale.startMs) / scale.durationMs) * 100));
    }
  }
  return sampleCount <= 1 ? 100 : (index / (sampleCount - 1)) * 100;
}

function TimeScaleAxis({ scale, sampleCount, compact = false }: { scale: MetricsTimeScale | null; sampleCount: number; compact?: boolean }) {
  const { preferences, t } = usePreferences();
  const className = `flex items-center justify-between gap-2 text-slate-500 ${compact ? "mt-0.5 text-[9px] leading-3" : "mt-1.5 text-[10px] leading-4"}`;
  if (!scale) {
    return (
      <div className={className}>
        <span>{t("Escala temporal indisponível")}</span>
        <span className="tabular-nums">{t("{count} amostras", { count: sampleCount })}</span>
      </div>
    );
  }
  const includeDate = scaleIncludesMultipleDays(scale);
  const duration = formatCompactDuration(scale.durationMs);
  return (
    <div className={className}>
      <span className="shrink-0 tabular-nums">{formatScaleEndpoint(scale.startMs, includeDate, preferences.language)}</span>
      <span className="truncate text-center" title={t("{count} amostras • {duration}", { count: scale.sampleCount, duration })}>
        {t("{count} amostras • {duration}", { count: scale.sampleCount, duration })}
      </span>
      <span className="shrink-0 tabular-nums">{formatScaleEndpoint(scale.endMs, includeDate, preferences.language)}</span>
    </div>
  );
}

export function TrendChart({ label, metrics, series, color = "var(--color-cyan-400)", maxValue, formatValue = formatPercent, compact = false, emptyMessage }: TrendChartProps) {
  const { t } = usePreferences();
  const gradientId = useId().replaceAll(":", "");
  const samples = useMemo(() => [...metrics].reverse().slice(-60), [metrics]);
  const timeScale = useMemo(() => buildMetricsTimeScale(samples), [samples]);
  const normalizedMax = useMemo(() => normalizeSeriesValues(samples, series, maxValue), [samples, series, maxValue]);
  const plottedSeries = useMemo(() => {
    return series.map((item, seriesIndex) => {
      const points = samples.map((metric, index) => {
        const x = timeScaledX(metric, index, samples.length, timeScale);
        const rawValue = Math.max(0, numericValue(item.selectValue(metric)));
        const scaled = Math.max(0, Math.min(1, rawValue / normalizedMax));
        const y = 38 - scaled * 34;
        return { x, y, value: rawValue };
      });
      return {
        ...item,
        color: series.length === 1 ? color : item.color,
        key: `${item.label}-${seriesIndex}`,
        latest: points.length > 0 ? points[points.length - 1].value : 0,
        pointList: points.map((point) => `${point.x},${point.y}`).join(" "),
        areaPointList: points.length > 0 ? `0,38 ${points.map((point) => `${point.x},${point.y}`).join(" ")} 100,38` : "",
      };
    });
  }, [color, normalizedMax, samples, series, timeScale]);
  const primary = plottedSeries[0];
  const message = emptyMessage ?? t("Sem amostras de métricas ainda.");

  return (
    <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-4">
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-sm font-medium text-slate-300">{label}</h3>
        {series.length === 1 ? <span className="text-sm font-semibold text-slate-100">{formatValue(primary?.latest ?? 0)}</span> : null}
      </div>
      {series.length > 1 ? (
        <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-slate-400">
          {plottedSeries.map((item) => (
            <span key={item.key} className="inline-flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-full" style={{ backgroundColor: item.color }} />
              {item.label}: <span className="font-medium text-slate-200">{formatValue(item.latest)}</span>
            </span>
          ))}
        </div>
      ) : null}
      {samples.length === 0 ? (
        <div className={`mt-3 flex items-center justify-center rounded-lg border border-dashed border-slate-800 text-sm text-slate-500 ${compact ? "h-12" : "h-24"}`}>
          {message}
        </div>
      ) : (
        <>
          <svg className={`mt-3 w-full ${compact ? "h-12" : "h-24"}`} viewBox="0 0 100 40" preserveAspectRatio="none" role="img" aria-label={label}>
            <defs>
              {plottedSeries.map((item, index) => (
                <linearGradient key={item.key} id={`${gradientId}-${index}`} x1="0" x2="0" y1="0" y2="1">
                  <stop offset="0%" stopColor={item.color} stopOpacity="0.24" />
                  <stop offset="100%" stopColor={item.color} stopOpacity="0.02" />
                </linearGradient>
              ))}
            </defs>
            <line x1="0" x2="100" y1="38" y2="38" stroke="currentColor" strokeOpacity="0.15" strokeWidth="0.5" className="text-slate-500" />
            {plottedSeries.map((item, index) => (
              <g key={item.key}>
                {item.areaPointList && !compact ? <polygon fill={`url(#${gradientId}-${index})`} points={item.areaPointList} /> : null}
                {samples.length > 1 ? <polyline fill="none" stroke={item.color} strokeWidth={compact ? 1.5 : 1.8} points={item.pointList} vectorEffect="non-scaling-stroke" strokeLinecap="round" strokeLinejoin="round" /> : null}
              </g>
            ))}
          </svg>
          <TimeScaleAxis scale={timeScale} sampleCount={samples.length} compact={compact} />
        </>
      )}
    </div>
  );
}

export function MetricChart({ label, metrics, selectValue, color }: {
  label: string;
  metrics: DeviceMetrics[];
  selectValue: (metric: DeviceMetrics) => number;
  color: string;
}) {
  return <TrendChart label={label} metrics={metrics} series={[{ label, color, selectValue }]} color={color} maxValue={100} formatValue={formatPercent} />;
}

export function NetworkRateChart({ label, metrics }: { label: string; metrics: DeviceMetrics[] }) {
  const { t } = usePreferences();
  const rxSelect = useMemo(() => (metric: DeviceMetrics) => numericValue(metric.networkRxBytesPerSec), []);
  const txSelect = useMemo(() => (metric: DeviceMetrics) => numericValue(metric.networkTxBytesPerSec), []);
  return (
    <TrendChart
      label={label}
      metrics={metrics}
      series={[
        { label: t("Recepção"), color: "var(--color-cyan-400)", selectValue: rxSelect },
        { label: t("Transmissão"), color: "var(--color-violet-400)", selectValue: txSelect },
      ]}
      formatValue={formatRate}
    />
  );
}

export function Sparkline({ metrics, series, maxValue = 100, className = "" }: {
  metrics: DeviceMetrics[];
  series: TrendSeries[];
  maxValue?: number;
  className?: string;
}) {
  const samples = useMemo(() => [...metrics].reverse().slice(-36), [metrics]);
  const timeScale = useMemo(() => buildMetricsTimeScale(samples), [samples]);
  const normalizedMax = useMemo(() => normalizeSeriesValues(samples, series, maxValue), [samples, series, maxValue]);
  if (samples.length < 2) {
    return <div className={`h-10 rounded-lg border border-dashed border-slate-800 bg-slate-950/40 ${className}`} aria-hidden="true" />;
  }
  return (
    <div className={className}>
      <svg className="h-10 w-full" viewBox="0 0 100 28" preserveAspectRatio="none" aria-hidden="true">
        {series.map((item) => {
          const points = samples.map((metric, index) => {
            const x = timeScaledX(metric, index, samples.length, timeScale);
            const value = Math.max(0, Math.min(1, numericValue(item.selectValue(metric)) / normalizedMax));
            const y = 26 - value * 23;
            return `${x},${y}`;
          }).join(" ");
          return <polyline key={item.label} fill="none" stroke={item.color} strokeWidth="1.8" points={points} vectorEffect="non-scaling-stroke" strokeLinecap="round" />;
        })}
      </svg>
      <TimeScaleAxis scale={timeScale} sampleCount={samples.length} compact />
    </div>
  );
}
