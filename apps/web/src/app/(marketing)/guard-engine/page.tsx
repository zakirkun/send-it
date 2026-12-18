"use client";

import { ClosingCtaSection } from "@/components/marketing/sections/ClosingCtaSection";
import { GuardPipelineSection } from "@/components/marketing/sections/GuardPipelineSection";
import { MtaArchitectureSection } from "@/components/marketing/sections/MtaArchitectureSection";
import { ButtonLink } from "@/components/marketing/ui/ButtonLink";
import { ArrowRightIcon } from "@/components/marketing/ui/Icons";
import { SectionShell } from "@/components/marketing/ui/SectionShell";
import { useI18n } from "@/lib/i18n";

const TRUST_TIERS = [
  {
    tier: "T0",
    nameEn: "Probation / Sandbox",
    nameId: "Probasi / Sandbox",
    routingEn: "Isolated AWS SES probation shield & Virtual Sandbox",
    routingId: "Perisai probasi AWS SES terisolasi & Virtual Sandbox",
    guardEn: "Strict velocity & mandatory quarantine on elevated spam",
    guardId: "Batas kecepatan ketat & karantina wajib saat skor naik",
  },
  {
    tier: "T1",
    nameEn: "Verified Starter",
    nameId: "Starter Terverifikasi",
    routingEn: "Shared Warm Transactional & Broadcast pools (isolated)",
    routingId: "Pool Hangat Transaksional & Siaran terisolasi",
    guardEn: "SPF/DKIM/DMARC verified · GCRA burst expansion",
    guardId: "SPF/DKIM/DMARC terverifikasi · ekspansi burst GCRA",
  },
  {
    tier: "T2",
    nameEn: "Established Production",
    nameId: "Produksi Mapan",
    routingEn: "Priority KumoMTA warm pools · automated MX traffic shaping",
    routingId: "Pool hangat KumoMTA prioritas · shaping MX otomatis",
    guardEn: "Balanced thresholds · Hard Safety Floor always enforced",
    guardId: "Ambang seimbang · Lantai Keamanan Mutlak tetap berlaku",
  },
  {
    tier: "T3–T4",
    nameEn: "Scale & Enterprise Dedicated",
    nameId: "Scale & Enterprise Khusus",
    routingEn: "Dedicated IPv4 / BYOIP prefixes · 30-day automated warmup + failover",
    routingId: "IPv4 Khusus / prefiks BYOIP · warmup otomatis 30 hari + failover",
    guardEn: "Custom workspace rules · 99.95%–99.99% SLA · SIEM audit",
    guardId: "Aturan workspace kustom · SLA 99,95%–99,99% · audit SIEM",
  },
];

export default function GuardEnginePage() {
  const { lang, t } = useI18n();

  return (
    <>
      <SectionShell tone="paper" bordered={false}>
        <div className="max-w-3xl">
          <h1 className="text-balance text-4xl font-semibold tracking-[-0.035em] text-[#141413] sm:text-5xl sm:leading-[1.06]">
            {t(
              "4-Layer Anti-Fraud Guard & Native Linux KumoMTA Architecture",
              "Arsitektur Guard Anti-Fraud 4-Lapis & Native Linux KumoMTA"
            )}
          </h1>
          <p className="mt-5 max-w-[66ch] text-base leading-relaxed text-[#524F48]">
            {t(
              "Every outbound message is evaluated across Go ingress (:8080), the Rust Guard Engine (:8081), and the Python EN/ID AI Adjudicator (:8082) before KumoMTA signs and shapes delivery to recipient MX servers.",
              "Setiap pesan keluar dievaluasi melintasi ingres Go (:8080), Rust Guard Engine (:8081), dan Python AI Adjudicator EN/ID (:8082) sebelum KumoMTA menandatangani dan mengatur pengiriman ke server MX tujuan."
            )}
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <ButtonLink href="/console" variant="primary" size="lg">
              {t("Test Guard Live in Console", "Uji Guard Langsung di Konsol")}
              <ArrowRightIcon className="h-4 w-4" />
            </ButtonLink>
            <ButtonLink href="/console/guard" variant="secondary" size="lg">
              {t("Open Quarantine & Guard Ops", "Buka Karantina & Guard Ops")}
            </ButtonLink>
          </div>
        </div>

        {/* Service Plane Topology Strip */}
        <div className="mt-12 grid grid-cols-1 gap-4 border-t border-[#DAD4C8] pt-8 sm:grid-cols-2 lg:grid-cols-4">
          {[
            {
              port: ":8080 · Go Core",
              titleEn: "REST, SMTP & Policy Engine",
              titleId: "REST, SMTP & Mesin Kebijakan",
              descEn: "Idempotency, Trust Tiers T0–T4, GCRA velocity limits, DKIM signing, and Postgres/Valkey/NATS coordination.",
              descId: "Idempotensi, Tingkat Trust T0–T4, batas GCRA, tanda tangan DKIM, dan koordinasi Postgres/Valkey/NATS.",
            },
            {
              port: ":8081 · Rust Guard",
              titleEn: "Sub-10ms MIME & Hygiene Engine",
              titleId: "Mesin MIME & Higienitas Sub-10ms",
              descEn: "Disposable domain checks, syntax/MX hygiene, URL threat lists, attachment safety floor, and Rspamd bridge.",
              descId: "Cek domain sekali pakai, higienitas sintaks/MX, daftar URL ancaman, lantai lampiran, dan jembatan Rspamd.",
            },
            {
              port: ":8082 · Python AI",
              titleEn: "Bilingual EN/ID Phishing Inspector",
              titleId: "Inspektor Phishing Dwi-Bahasa EN/ID",
              descEn: "Detects Indonesian banking lures, APK scams, credential harvesting, and async LLM quarantine triage.",
              descId: "Mendeteksi modus penipuan bank Indonesia, skema APK, pencurian kredensial, dan triase karantina asinkron.",
            },
            {
              port: "Linux Native · MTA",
              titleEn: "KumoMTA + Hybrid Failover",
              titleId: "KumoMTA + Failover Hibrida",
              descEn: "Per-MX Lua traffic shaping, isolated tx/broadcast pools, 30-day IP warmup ramps, Postfix & SES failover.",
              descId: "Shaping trafik Lua per-MX, pool tx/siaran terisolasi, warmup IP 30 hari, Postfix & failover SES.",
            },
          ].map((svc) => (
            <div key={svc.port} className="rounded-xl border border-[#DAD4C8] bg-white p-5">
              <h2 className="text-sm font-semibold text-[#141413]">
                {lang === "id" ? svc.titleId : svc.titleEn}
              </h2>
              <div className="mt-1 font-mono text-[11px] font-medium text-[#047857]">{svc.port}</div>
              <p className="mt-2 text-xs leading-relaxed text-[#524F48]">
                {lang === "id" ? svc.descId : svc.descEn}
              </p>
            </div>
          ))}
        </div>
      </SectionShell>

      <GuardPipelineSection showDeepDiveLink={false} />
      <MtaArchitectureSection />

      {/* Trust Tier Graduation Table */}
      <SectionShell tone="white">
        <div className="max-w-2xl">
          <h2 className="text-balance text-2xl font-semibold tracking-[-0.025em] text-[#141413] sm:text-3xl">
            {t("Trust Tier graduation (T0 → T4)", "Graduasi Tingkat Kepercayaan (T0 → T4)")}
          </h2>
          <p className="mt-2 text-sm text-[#524F48]">
            {t(
              "Reputation is earned automatically through clean authentication, low bounce rates, and verified domain history—eliminating noisy-neighbor pool contamination.",
              "Reputasi diperoleh otomatis melalui autentikasi bersih, bounce rendah, dan riwayat domain terverifikasi—menghilangkan kontaminasi pool dari pengirim lain."
            )}
          </p>
        </div>

        <div className="mt-8 overflow-x-auto rounded-xl border border-[#DAD4C8]">
          <table className="w-full min-w-[640px] text-left text-xs">
            <thead className="border-b border-[#DAD4C8] bg-[#EFECE4] font-mono text-[#141413]">
              <tr>
                <th className="px-4 py-3">{t("Tier", "Tingkat")}</th>
                <th className="px-4 py-3">{t("Stage", "Tahap")}</th>
                <th className="px-4 py-3">{t("MTA Pool & Routing", "Pool MTA & Routing")}</th>
                <th className="px-4 py-3">{t("Guard Policy", "Kebijakan Guard")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#DAD4C8] bg-white">
              {TRUST_TIERS.map((row) => (
                <tr key={row.tier}>
                  <td className="px-4 py-3.5 font-mono font-bold text-[#047857]">{row.tier}</td>
                  <td className="px-4 py-3.5 font-medium text-[#141413]">
                    {lang === "id" ? row.nameId : row.nameEn}
                  </td>
                  <td className="px-4 py-3.5 text-[#524F48]">
                    {lang === "id" ? row.routingId : row.routingEn}
                  </td>
                  <td className="px-4 py-3.5 text-[#524F48]">
                    {lang === "id" ? row.guardId : row.guardEn}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </SectionShell>

      <ClosingCtaSection />
    </>
  );
}
