"use client";

import { useState } from "react";
import { STREAM_TOPOLOGIES } from "@/data/marketing/landingContent";
import { useI18n } from "@/lib/i18n";
import { ButtonLink } from "@/components/marketing/ui/ButtonLink";
import { SectionShell } from "@/components/marketing/ui/SectionShell";
import { ArrowRightIcon, CheckIcon, ServerIcon } from "@/components/marketing/ui/Icons";

export function MtaArchitectureSection() {
  const { lang, t } = useI18n();
  const [streamId, setStreamId] = useState<"tx-otp" | "tx-default" | "mkt-broadcast">("tx-otp");

  const active = STREAM_TOPOLOGIES.find((s) => s.id === streamId) ?? STREAM_TOPOLOGIES[0];

  return (
    <SectionShell id="mta-architecture" tone="paper">
      <div className="flex flex-col justify-between gap-6 lg:flex-row lg:items-end">
        <div className="max-w-2xl">
          <h2 className="text-balance text-3xl font-semibold tracking-[-0.03em] text-[#141413] sm:text-4xl">
            {t(
              "Native Linux Hybrid KumoMTA with strict stream & IP pool isolation.",
              "Native Linux Hybrid KumoMTA dengan isolasi stream & pool IP ketat."
            )}
          </h2>
          <p className="mt-4 max-w-[66ch] text-sm leading-relaxed text-[#524F48] sm:text-base">
            {t(
              "Transactional OTPs never wait behind marketing blasts, and unverified T0 probation tenants never touch warm production IP pools. Inspect how each stream routes across Send-It's Linux MTA layer.",
              "OTP transaksional tidak pernah antre di belakang siaran pemasaran, dan akun probasi T0 tidak pernah menyentuh pool IP produksi hangat. Tinjau rute tiap stream pada lapisan MTA Linux Send-It."
            )}
          </p>
        </div>

        <div className="inline-flex flex-wrap rounded-xl border border-[#DAD4C8] bg-[#EFECE4] p-1">
          {STREAM_TOPOLOGIES.map((st) => {
            const isSel = st.id === streamId;
            return (
              <button
                key={st.id}
                type="button"
                onClick={() => setStreamId(st.id)}
                className={`mk-pressable rounded-lg px-3.5 py-2 font-mono text-xs ${
                  isSel
                    ? "bg-[#141413] font-semibold text-[#F7F5F0]"
                    : "text-[#524F48] hover:text-[#141413]"
                }`}
              >
                {st.slug}
              </button>
            );
          })}
        </div>
      </div>

      {/* Interactive Technical Blueprint (SVG Schematic + Live Stream Spec Readout) */}
      <div className="mt-10 grid grid-cols-1 gap-6 lg:grid-cols-12">
        <div className="rounded-2xl border border-[#282D35] bg-[#111315] p-5 text-[#F4F2EC] lg:col-span-7">
          <div className="mb-4 flex items-center justify-between font-mono text-xs text-[#9CA3AF]">
            <span className="inline-flex items-center gap-2 text-[#F4F2EC]">
              <ServerIcon className="h-4 w-4 text-[#34D399]" />
              {t("Linux MTA Routing Schematic", "Skema Routing MTA Linux")}
            </span>
            <span>{active.queueClass}</span>
          </div>

          <svg
            viewBox="0 0 680 270"
            className="h-auto w-full"
            role="img"
            aria-label={t(
              "Send-It Native Linux KumoMTA stream isolation and routing diagram",
              "Diagram isolasi stream dan routing Native Linux KumoMTA Send-It"
            )}
          >
            {/* Background subtle grid */}
            <defs>
              <pattern id="mtaGrid" width="24" height="24" patternUnits="userSpaceOnUse">
                <path d="M 24 0 L 0 0 0 24" fill="none" stroke="#222730" strokeWidth="0.7" />
              </pattern>
            </defs>
            <rect width="680" height="270" rx="10" fill="#0D0F12" />
            <rect width="680" height="270" rx="10" fill="url(#mtaGrid)" />

            {/* Connection Paths */}
            {/* Ingress -> Guard */}
            <path d="M 148 135 L 194 135" stroke="#34D399" strokeWidth="2" />
            {/* Guard -> tx-otp */}
            <path
              d="M 314 115 C 344 115, 344 52, 376 52"
              fill="none"
              stroke={streamId === "tx-otp" ? "#34D399" : "#374151"}
              strokeWidth={streamId === "tx-otp" ? "2.4" : "1.4"}
            />
            {/* Guard -> tx-default */}
            <path
              d="M 314 135 L 376 135"
              fill="none"
              stroke={streamId === "tx-default" ? "#34D399" : "#374151"}
              strokeWidth={streamId === "tx-default" ? "2.4" : "1.4"}
            />
            {/* Guard -> mkt-broadcast */}
            <path
              d="M 314 155 C 344 155, 344 218, 376 218"
              fill="none"
              stroke={streamId === "mkt-broadcast" ? "#34D399" : "#374151"}
              strokeWidth={streamId === "mkt-broadcast" ? "2.4" : "1.4"}
            />

            {/* Queues -> Egress Pools */}
            <path
              d="M 508 52 L 542 52"
              stroke={streamId === "tx-otp" ? "#34D399" : "#374151"}
              strokeWidth={streamId === "tx-otp" ? "2.4" : "1.4"}
            />
            <path
              d="M 508 135 L 542 135"
              stroke={streamId === "tx-default" ? "#34D399" : "#374151"}
              strokeWidth={streamId === "tx-default" ? "2.4" : "1.4"}
            />
            <path
              d="M 508 218 L 542 218"
              stroke={streamId === "mkt-broadcast" ? "#34D399" : "#374151"}
              strokeWidth={streamId === "mkt-broadcast" ? "2.4" : "1.4"}
            />

            {/* Node 1: Ingress */}
            <rect x="20" y="92" width="128" height="86" rx="8" fill="#171A1F" stroke="#374151" strokeWidth="1.2" />
            <text x="34" y="118" fill="#9CA3AF" fontSize="10" fontFamily="monospace">INGRESS</text>
            <text x="34" y="138" fill="#F4F2EC" fontSize="12" fontWeight="600" fontFamily="sans-serif">REST &amp; SMTP</text>
            <text x="34" y="156" fill="#6EE7B7" fontSize="10" fontFamily="monospace">:8080 · :587/:465</text>

            {/* Node 2: 4-Layer Guard */}
            <rect x="194" y="84" width="120" height="102" rx="8" fill="#13221D" stroke="#10B981" strokeWidth="1.4" />
            <text x="208" y="110" fill="#6EE7B7" fontSize="10" fontFamily="monospace">GUARD L1–L4</text>
            <text x="208" y="130" fill="#F4F2EC" fontSize="12" fontWeight="600" fontFamily="sans-serif">Pre-Egress</text>
            <text x="208" y="148" fill="#A1A1AA" fontSize="10" fontFamily="monospace">DKIM 2048-bit</text>
            <text x="208" y="166" fill="#6EE7B7" fontSize="10" fontFamily="monospace">&lt; 45ms p95</text>

            {/* Node 3A: tx-otp */}
            <rect
              x="376"
              y="22"
              width="132"
              height="60"
              rx="8"
              fill={streamId === "tx-otp" ? "#142620" : "#16191D"}
              stroke={streamId === "tx-otp" ? "#34D399" : "#2D333D"}
              strokeWidth={streamId === "tx-otp" ? "1.6" : "1.1"}
            />
            <text x="390" y="45" fill="#F4F2EC" fontSize="12" fontWeight="600" fontFamily="monospace">tx-otp</text>
            <text x="390" y="64" fill={streamId === "tx-otp" ? "#6EE7B7" : "#9CA3AF"} fontSize="10" fontFamily="monospace">
              Zero-Retention P0
            </text>

            {/* Node 3B: tx-default */}
            <rect
              x="376"
              y="105"
              width="132"
              height="60"
              rx="8"
              fill={streamId === "tx-default" ? "#142620" : "#16191D"}
              stroke={streamId === "tx-default" ? "#34D399" : "#2D333D"}
              strokeWidth={streamId === "tx-default" ? "1.6" : "1.1"}
            />
            <text x="390" y="128" fill="#F4F2EC" fontSize="12" fontWeight="600" fontFamily="monospace">tx-default</text>
            <text x="390" y="147" fill={streamId === "tx-default" ? "#6EE7B7" : "#9CA3AF"} fontSize="10" fontFamily="monospace">
              Receipts / Alerts P1
            </text>

            {/* Node 3C: mkt-broadcast */}
            <rect
              x="376"
              y="188"
              width="132"
              height="60"
              rx="8"
              fill={streamId === "mkt-broadcast" ? "#142620" : "#16191D"}
              stroke={streamId === "mkt-broadcast" ? "#34D399" : "#2D333D"}
              strokeWidth={streamId === "mkt-broadcast" ? "1.6" : "1.1"}
            />
            <text x="390" y="211" fill="#F4F2EC" fontSize="12" fontWeight="600" fontFamily="monospace">mkt-broadcast</text>
            <text x="390" y="230" fill={streamId === "mkt-broadcast" ? "#6EE7B7" : "#9CA3AF"} fontSize="10" fontFamily="monospace">
              Lua MX-Shaped P2
            </text>

            {/* Node 4: Egress Pools */}
            <rect
              x="542"
              y="22"
              width="118"
              height="60"
              rx="8"
              fill="#171A1F"
              stroke={streamId === "tx-otp" ? "#34D399" : "#2D333D"}
              strokeWidth="1.2"
            />
            <text x="554" y="46" fill="#F4F2EC" fontSize="11" fontWeight="600" fontFamily="sans-serif">TX Warm Pool</text>
            <text x="554" y="64" fill="#9CA3AF" fontSize="10" fontFamily="monospace">KumoMTA + SES</text>

            <rect
              x="542"
              y="105"
              width="118"
              height="60"
              rx="8"
              fill="#171A1F"
              stroke={streamId === "tx-default" ? "#34D399" : "#2D333D"}
              strokeWidth="1.2"
            />
            <text x="554" y="129" fill="#F4F2EC" fontSize="11" fontWeight="600" fontFamily="sans-serif">Dedicated / T2</text>
            <text x="554" y="147" fill="#9CA3AF" fontSize="10" fontFamily="monospace">Overflow Ready</text>

            <rect
              x="542"
              y="188"
              width="118"
              height="60"
              rx="8"
              fill="#171A1F"
              stroke={streamId === "mkt-broadcast" ? "#34D399" : "#2D333D"}
              strokeWidth="1.2"
            />
            <text x="554" y="212" fill="#F4F2EC" fontSize="11" fontWeight="600" fontFamily="sans-serif">30d Warmup IP</text>
            <text x="554" y="230" fill="#9CA3AF" fontSize="10" fontFamily="monospace">RFC 8058 Auto</text>
          </svg>
        </div>

        {/* Right: Active Stream Telemetry Spec */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#DAD4C8] bg-white p-6 lg:col-span-5">
          <div>
            <div className="flex items-center justify-between border-b border-[#DAD4C8] pb-4">
              <div>
                <h3 className="text-lg font-semibold text-[#141413]">
                  {lang === "id" ? active.label.id : active.label.en}
                </h3>
                <div className="mt-0.5 font-mono text-xs text-[#047857]">{active.slug}</div>
              </div>
              <span className="rounded-md border border-[#DAD4C8] bg-[#F7F5F0] px-2.5 py-1 font-mono text-xs font-semibold text-[#141413] tabular-nums">
                {active.handoffTarget}
              </span>
            </div>

            <dl className="mt-4 space-y-3 text-xs">
              <div>
                <dt className="font-mono text-[#524F48]">{t("IP Pool Assignment", "Penempatan Pool IP")}</dt>
                <dd className="mt-0.5 font-medium text-[#141413]">
                  {lang === "id" ? active.ipPool.id : active.ipPool.en}
                </dd>
              </div>
              <div>
                <dt className="font-mono text-[#524F48]">{t("Body Retention Policy", "Kebijakan Retensi Isi")}</dt>
                <dd className="mt-0.5 font-medium text-[#141413]">
                  {lang === "id" ? active.retention.id : active.retention.en}
                </dd>
              </div>
              <div>
                <dt className="font-mono text-[#524F48]">{t("Hybrid Failover Path", "Jalur Failover Hibrida")}</dt>
                <dd className="mt-0.5 font-medium text-[#141413]">
                  {lang === "id" ? active.failoverPath.id : active.failoverPath.en}
                </dd>
              </div>
            </dl>

            <ul className="mt-5 space-y-2 border-t border-[#DAD4C8] pt-4 text-xs text-[#524F48]">
              {active.safeguards.map((sg) => (
                <li key={sg.en} className="flex items-start gap-2">
                  <CheckIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#047857]" />
                  <span>{lang === "id" ? sg.id : sg.en}</span>
                </li>
              ))}
            </ul>
          </div>

          <div className="mt-6 flex flex-wrap gap-2.5 pt-2">
            <ButtonLink href="/console/streams" variant="primary" size="sm">
              {t("Configure Streams", "Atur Stream")}
              <ArrowRightIcon className="h-3.5 w-3.5" />
            </ButtonLink>
            <ButtonLink href="/console/deliverability" variant="secondary" size="sm">
              {t("IP Warmup Pools", "Pool Warmup IP")}
            </ButtonLink>
          </div>
        </div>
      </div>
    </SectionShell>
  );
}
