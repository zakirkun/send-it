"use client";

import { useI18n } from "@/lib/i18n";

export interface DeliverabilityTrendPoint {
  label: string;
  delivered: number;
  bounced: number;
  complaints: number;
}

export interface ISPBreakdownRow {
  isp: string;
  region: string;
  delivered: number;
  bounceRatePct: number;
  complaintRatePct: number;
  reputation: "HIGH" | "MEDIUM" | "LOW" | "WATCH";
  avgHandoffMs: number;
}

export function DeliveryTrendChart({
  points,
  bounceRatePct,
  complaintRatePct,
}: {
  points: DeliverabilityTrendPoint[];
  bounceRatePct: number;
  complaintRatePct: number;
}) {
  const { t } = useI18n();
  const safePoints = points.length > 0 ? points : [{ label: "Today", delivered: 0, bounced: 0, complaints: 0 }];
  const maxVal = Math.max(10, ...safePoints.map((p) => p.delivered + p.bounced + p.complaints));

  const chartW = 540;
  const chartH = 160;
  const padL = 38;
  const padB = 26;
  const padT = 14;
  const plotW = chartW - padL - 12;
  const plotH = chartH - padT - padB;
  const slotW = plotW / safePoints.length;
  const barW = Math.max(12, Math.min(34, slotW * 0.56));

  return (
    <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-sm font-semibold text-zinc-100">
            {t("Delivery, Bounce & Complaint Telemetry", "Telemetri Pengiriman, Bounce & Komplain")}
          </h3>
          <p className="text-xs text-zinc-400">
            {t(
              "Gmail / Yahoo bulk sender complaint ceiling: 0.30% · Hard bounce circuit-breaker: 5.0%",
              "Batas komplain massal Gmail / Yahoo: 0,30% · Circuit-breaker hard bounce: 5,0%"
            )}
          </p>
        </div>
        <div className="flex flex-wrap gap-3 font-mono text-[11px] tabular-nums">
          <span className="flex items-center gap-1.5 text-emerald-300">
            <span className="inline-block h-2 w-2 rounded-full bg-emerald-400" />
            {t("Delivered", "Terkirim")}
          </span>
          <span className="flex items-center gap-1.5 text-amber-300">
            <span className="inline-block h-2 w-2 rounded-full bg-amber-400" />
            {t("Bounced", "Bounce")} ({bounceRatePct.toFixed(2)}%)
          </span>
          <span className="flex items-center gap-1.5 text-rose-300">
            <span className="inline-block h-2 w-2 rounded-full bg-rose-400" />
            {t("Complaints", "Komplain")} ({complaintRatePct.toFixed(3)}%)
          </span>
        </div>
      </div>

      <div className="w-full overflow-x-auto">
        <svg
          viewBox={`0 0 ${chartW} ${chartH}`}
          className="h-44 w-full min-w-[340px]"
          role="img"
          aria-label={t("Delivery and bounce trend chart", "Grafik tren pengiriman dan bounce")}
        >
          {[0, 0.25, 0.5, 0.75, 1].map((frac) => {
            const y = padT + plotH * (1 - frac);
            const labelVal = Math.round(maxVal * frac);
            return (
              <g key={frac}>
                <line x1={padL} y1={y} x2={chartW - 12} y2={y} stroke="#27272a" strokeDasharray="3 3" />
                <text x={padL - 6} y={y + 3} textAnchor="end" fill="#71717a" fontSize="9" fontFamily="monospace">
                  {labelVal}
                </text>
              </g>
            );
          })}
          {safePoints.map((pt, idx) => {
            const x = padL + idx * slotW + (slotW - barW) / 2;
            const total = pt.delivered + pt.bounced + pt.complaints;
            const delH = (pt.delivered / maxVal) * plotH;
            const bncH = (pt.bounced / maxVal) * plotH;
            const cmpH = (pt.complaints / maxVal) * plotH;
            const baseY = padT + plotH;
            return (
              <g key={`${pt.label}-${idx}`}>
                <rect
                  x={x}
                  y={baseY - delH}
                  width={barW}
                  height={Math.max(0, delH)}
                  rx={3}
                  fill="#10b981"
                  fillOpacity={0.85}
                >
                  <title>{`${pt.label}: ${pt.delivered} delivered, ${pt.bounced} bounced, ${pt.complaints} complaints`}</title>
                </rect>
                {bncH > 0 && (
                  <rect
                    x={x}
                    y={baseY - delH - bncH}
                    width={barW}
                    height={Math.max(2, bncH)}
                    fill="#f59e0b"
                  />
                )}
                {cmpH > 0 && (
                  <rect
                    x={x}
                    y={baseY - delH - bncH - cmpH}
                    width={barW}
                    height={Math.max(2, cmpH)}
                    fill="#f43f5e"
                  />
                )}
                {total === 0 && (
                  <rect x={x} y={baseY - 2} width={barW} height={2} fill="#3f3f46" />
                )}
                <text
                  x={x + barW / 2}
                  y={chartH - 8}
                  textAnchor="middle"
                  fill="#a1a1aa"
                  fontSize="9"
                  fontFamily="monospace"
                >
                  {pt.label}
                </text>
              </g>
            );
          })}
        </svg>
      </div>
    </div>
  );
}

export function WarmupRampChart({
  currentDay,
  ipLabel,
}: {
  currentDay: number;
  ipLabel: string;
}) {
  const { t } = useI18n();
  const clampedDay = Math.max(1, Math.min(30, currentDay || 1));
  // Standard 30-day KumoMTA exponential IP warmup curve (200 -> 250,000/day)
  const schedule = [
    { day: 1, cap: 200 },
    { day: 5, cap: 1500 },
    { day: 10, cap: 8000 },
    { day: 15, cap: 25000 },
    { day: 20, cap: 65000 },
    { day: 25, cap: 140000 },
    { day: 30, cap: 250000 },
  ];
  const w = 500;
  const h = 135;
  const padL = 46;
  const padB = 22;
  const padT = 12;
  const plotW = w - padL - 14;
  const plotH = h - padT - padB;
  const maxCap = 250000;

  const toX = (day: number) => padL + ((day - 1) / 29) * plotW;
  const toY = (cap: number) => padT + plotH - (cap / maxCap) * plotH;

  const polylinePoints = schedule.map((s) => `${toX(s.day).toFixed(1)},${toY(s.cap).toFixed(1)}`).join(" ");
  const areaPoints = `${padL},${padT + plotH} ${polylinePoints} ${toX(30).toFixed(1)},${padT + plotH}`;
  const markerX = toX(clampedDay);

  return (
    <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-zinc-100">
          {t("30-Day KumoMTA IP Warmup Ramp", "Kurva Warmup IP KumoMTA 30 Hari")}
        </h3>
        <span className="rounded-md border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 font-mono text-[11px] text-emerald-300 tabular-nums">
          {ipLabel} · {t(`Day ${clampedDay}/30`, `Hari ${clampedDay}/30`)}
        </span>
      </div>
      <svg
        viewBox={`0 0 ${w} ${h}`}
        className="h-36 w-full"
        role="img"
        aria-label={t("30-day IP warmup curve", "Kurva warmup IP 30 hari")}
      >
        {[0, 50000, 150000, 250000].map((v) => {
          const y = toY(v);
          return (
            <g key={v}>
              <line x1={padL} y1={y} x2={w - 14} y2={y} stroke="#27272a" strokeDasharray="3 3" />
              <text x={padL - 6} y={y + 3} textAnchor="end" fill="#71717a" fontSize="9" fontFamily="monospace">
                {v === 0 ? "0" : `${v / 1000}k`}
              </text>
            </g>
          );
        })}
        <polygon points={areaPoints} fill="#10b981" fillOpacity={0.14} />
        <polyline points={polylinePoints} fill="none" stroke="#10b981" strokeWidth="2.2" />
        <line x1={markerX} y1={padT} x2={markerX} y2={padT + plotH} stroke="#34d399" strokeDasharray="4 2" />
        {schedule.map((s) => (
          <g key={s.day}>
            <circle cx={toX(s.day)} cy={toY(s.cap)} r={3} fill={s.day <= clampedDay ? "#34d399" : "#3f3f46"} />
            <text x={toX(s.day)} y={h - 6} textAnchor="middle" fill="#a1a1aa" fontSize="9" fontFamily="monospace">
              D{s.day}
            </text>
          </g>
        ))}
      </svg>
    </div>
  );
}

export function ISPDeliverabilityGrid({ rows }: { rows: ISPBreakdownRow[] }) {
  const { t } = useI18n();
  return (
    <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-zinc-100">
          {t("ISP & Regional MX Breakdown", "Rincian Deliverability per ISP & MX Regional")}
        </h3>
        <span className="font-mono text-[11px] text-zinc-400">
          Gmail · Outlook · Yahoo · iCloud · ID MX
        </span>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs tabular-nums">
          <thead className="border-b border-zinc-800 font-mono text-[11px] text-zinc-400">
            <tr>
              <th className="py-2 pr-4">{t("ISP / Mailbox Provider", "Penyedia Mailbox / ISP")}</th>
              <th className="py-2 pr-4">{t("Region", "Wilayah")}</th>
              <th className="py-2 pr-4">{t("Delivered", "Terkirim")}</th>
              <th className="py-2 pr-4">{t("Bounce %", "Bounce %")}</th>
              <th className="py-2 pr-4">{t("Complaint %", "Komplain %")}</th>
              <th className="py-2 pr-4">{t("Handoff p95", "Handoff p95")}</th>
              <th className="py-2">{t("Reputation", "Reputasi")}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-zinc-800/70 font-mono">
            {rows.map((r) => (
              <tr key={r.isp}>
                <td className="py-2.5 pr-4 font-sans font-medium text-zinc-100">{r.isp}</td>
                <td className="py-2.5 pr-4 text-zinc-400">{r.region}</td>
                <td className="py-2.5 pr-4 text-zinc-200">{r.delivered.toLocaleString()}</td>
                <td className={`py-2.5 pr-4 ${r.bounceRatePct >= 5 ? "text-rose-300" : r.bounceRatePct >= 2 ? "text-amber-300" : "text-emerald-300"}`}>
                  {r.bounceRatePct.toFixed(2)}%
                </td>
                <td className={`py-2.5 pr-4 ${r.complaintRatePct >= 0.3 ? "text-rose-300" : r.complaintRatePct >= 0.15 ? "text-amber-300" : "text-emerald-300"}`}>
                  {r.complaintRatePct.toFixed(3)}%
                </td>
                <td className="py-2.5 pr-4 text-zinc-300">{r.avgHandoffMs}ms</td>
                <td className="py-2.5">
                  <span
                    className={`rounded px-2 py-0.5 text-[10px] font-semibold ${
                      r.reputation === "HIGH"
                        ? "bg-emerald-500/15 text-emerald-300"
                        : r.reputation === "MEDIUM"
                          ? "bg-sky-500/15 text-sky-300"
                          : r.reputation === "WATCH"
                            ? "bg-amber-500/15 text-amber-300"
                            : "bg-rose-500/15 text-rose-300"
                    }`}
                  >
                    {r.reputation}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
