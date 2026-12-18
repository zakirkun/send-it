"use client";

import Link from "next/link";
import { useState } from "react";
import { LanguageSwitcher, useI18n } from "@/lib/i18n";

type Currency = "IDR" | "USD";
type Cycle = "monthly" | "annual";

interface PricingTier {
  code: string;
  name: string;
  taglineEn: string;
  taglineId: string;
  monthlyUSD: number | null;
  monthlyIDR: number | null;
  overageUSD: string;
  overageIDR: string;
  highlighted?: boolean;
  specsEn: string[];
  specsId: string[];
  ctaEn: string;
  ctaId: string;
}

const TIERS: PricingTier[] = [
  {
    code: "free",
    name: "Free",
    taglineEn: "Test transactional APIs, Guard verdicts, and Sandbox Inbox with zero credit card.",
    taglineId: "Uji API transaksional, Guard, dan Sandbox Inbox tanpa kartu kredit.",
    monthlyUSD: 0,
    monthlyIDR: 0,
    overageUSD: "Hard stop at 3,000/mo",
    overageIDR: "Batas keras 3.000/bln",
    specsEn: [
      "3,000 emails / month (150/day cap)",
      "500 contacts · 1 sending domain",
      "50 Guard checks & 100 email verifications",
      "Virtual Sandbox Inbox + 4-Layer Guard",
    ],
    specsId: [
      "3.000 email / bulan (batas 150/hari)",
      "500 kontak · 1 domain pengirim",
      "50 cek Guard & 100 verifikasi email",
      "Sandbox Inbox Virtual + Guard 4-Lapis",
    ],
    ctaEn: "Start Free in Console",
    ctaId: "Mulai Gratis di Konsol",
  },
  {
    code: "starter",
    name: "Starter",
    taglineEn: "For production apps shipping OTPs, receipts, and early broadcast newsletters.",
    taglineId: "Untuk aplikasi produksi dengan OTP, kuitansi, dan newsletter awal.",
    monthlyUSD: 15,
    monthlyIDR: 229000,
    overageUSD: "$0.60 / 1,000 extra",
    overageIDR: "Rp 9.000 / 1.000 ekstra",
    specsEn: [
      "50,000 emails / month",
      "5,000 contacts · 5 sending domains",
      "500 Guard checks & 1,000 verifications",
      "Shared Warm Pool + RFC 8058 One-Click Unsub",
    ],
    specsId: [
      "50.000 email / bulan",
      "5.000 kontak · 5 domain pengirim",
      "500 cek Guard & 1.000 verifikasi email",
      "Shared Warm Pool + RFC 8058 One-Click Unsub",
    ],
    ctaEn: "Choose Starter",
    ctaId: "Pilih Starter",
  },
  {
    code: "growth",
    name: "Growth (Pro)",
    taglineEn: "Full Anti-Fraud Guard, automated broadcasts, sub-accounts, and e-Faktur self-serve.",
    taglineId: "Guard Anti-Fraud penuh, siaran otomatis, sub-akun, dan e-Faktur mandiri.",
    monthlyUSD: 49,
    monthlyIDR: 749000,
    overageUSD: "$0.45 / 1,000 extra",
    overageIDR: "Rp 7.000 / 1.000 ekstra",
    highlighted: true,
    specsEn: [
      "200,000 emails / month",
      "25,000 contacts · 25 domains · 5 sub-accounts",
      "2,500 Guard checks & 10,000 verifications",
      "Dedicated IP add-on ready · A/B & STO planner",
    ],
    specsId: [
      "200.000 email / bulan",
      "25.000 kontak · 25 domain · 5 sub-akun",
      "2.500 cek Guard & 10.000 verifikasi email",
      "Siap add-on IP Khusus · A/B & jadwal STO",
    ],
    ctaEn: "Choose Growth",
    ctaId: "Pilih Growth",
  },
  {
    code: "scale",
    name: "Scale",
    taglineEn: "High-volume sending with an included Dedicated IP, 30-day warmup, and 99.95% SLA.",
    taglineId: "Pengiriman volume tinggi dengan 1 IP Khusus, warmup 30 hari, dan SLA 99,95%.",
    monthlyUSD: 149,
    monthlyIDR: 2299000,
    overageUSD: "$0.30 / 1,000 extra",
    overageIDR: "Rp 4.500 / 1.000 ekstra",
    specsEn: [
      "1,000,000 emails / month",
      "100,000 contacts · Unlimited domains · 25 sub-accounts",
      "1 Dedicated IPv4 included + KumoMTA 30d warmup",
      "50,000 verifications · 99.95% delivery SLA",
    ],
    specsId: [
      "1.000.000 email / bulan",
      "100.000 kontak · Domain tak terbatas · 25 sub-akun",
      "Termasuk 1 IPv4 Khusus + warmup KumoMTA 30 hari",
      "50.000 verifikasi · SLA pengiriman 99,95%",
    ],
    ctaEn: "Choose Scale",
    ctaId: "Pilih Scale",
  },
  {
    code: "enterprise",
    name: "Enterprise",
    taglineEn: "Custom 3M–500M+ clusters, BYOIP, SAML SSO, Jakarta/SG data residency & UU PDP SLA.",
    taglineId: "Klaster 3 Jt–500 Jt+, BYOIP, SAML SSO, residensi data Jakarta/SG & SLA UU PDP.",
    monthlyUSD: null,
    monthlyIDR: null,
    overageUSD: "Custom volume tiers",
    overageIDR: "Tarif volume kustom",
    specsEn: [
      "3M to 500M+ emails / month",
      "Multiple Dedicated IPs & BYOIP prefix routing",
      "Zero-Retention OTP streams & SIEM log export",
      "99.99% SLA · Coretax e-Faktur & PO invoicing",
    ],
    specsId: [
      "3 Juta hingga 500 Juta+ email / bulan",
      "Multi IP Khusus & routing prefiks BYOIP",
      "Stream OTP Zero-Retention & ekspor log SIEM",
      "SLA 99,99% · Coretax e-Faktur & invoice PO",
    ],
    ctaEn: "Configure in Console",
    ctaId: "Konfigurasi di Konsol",
  },
];

function formatPrice(tier: PricingTier, currency: Currency, cycle: Cycle, lang: "en" | "id"): string {
  if (tier.monthlyUSD === null || tier.monthlyIDR === null) {
    return currency === "IDR" ? "Rp 7,9 jt+" : "$499+";
  }
  const factor = cycle === "annual" ? 0.8 : 1;
  if (currency === "IDR") {
    const val = Math.round((tier.monthlyIDR * factor) / 1000) * 1000;
    return val === 0 ? "Rp 0" : `Rp ${val.toLocaleString(lang === "id" ? "id-ID" : "en-US")}`;
  }
  const val = Math.round(tier.monthlyUSD * factor);
  return `$${val}`;
}

export default function PublicPricingPage() {
  const { lang, t } = useI18n();
  const [currency, setCurrency] = useState<Currency>("IDR");
  const [cycle, setCycle] = useState<Cycle>("monthly");

  return (
    <div className="min-h-screen bg-zinc-950 text-zinc-100">
      <header className="sticky top-0 z-20 border-b border-zinc-800/80 bg-zinc-950/90 backdrop-blur">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4 px-6 py-4">
          <Link href="/" className="flex items-center gap-2.5">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500/15 font-mono text-sm font-bold text-emerald-400 ring-1 ring-emerald-500/30">
              SI
            </span>
            <span className="text-base font-semibold tracking-tight text-zinc-100">Send-It</span>
          </Link>

          <nav className="flex flex-wrap items-center gap-3 text-xs">
            <a href="#guard" className="text-zinc-400 transition hover:text-zinc-100">
              {t("4-Layer Guard", "Guard 4-Lapis")}
            </a>
            <a href="#pricing" className="text-zinc-400 transition hover:text-zinc-100">
              {t("Pricing", "Harga")}
            </a>
            <a href="#addons" className="text-zinc-400 transition hover:text-zinc-100">
              {t("Add-Ons", "Tambahan")}
            </a>
            <LanguageSwitcher />
            <Link
              href="/"
              className="rounded-lg bg-emerald-500 px-3.5 py-2 font-semibold text-zinc-950 transition hover:bg-emerald-400"
            >
              {t("Open Console", "Buka Konsol")}
            </Link>
          </nav>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-6 py-16">
        {/* Hero */}
        <section className="max-w-3xl">
          <h1 className="text-balance text-4xl font-semibold tracking-tight text-zinc-50 sm:text-5xl">
            {t(
              "Transactional and broadcast email built for inbox placement and zero outbound abuse.",
              "Email transaksional dan siaran yang dirancang untuk masuk kotak masuk utama tanpa penyalahgunaan keluar."
            )}
          </h1>
          <p className="mt-5 max-w-[68ch] text-base leading-relaxed text-zinc-400">
            {t(
              "Send-It pairs a unified REST & SMTP email platform with a 4-Layer Anti-Fraud Guard, real-time Email Verifier, Native Linux KumoMTA delivery, and Indonesian billing + UU PDP compliance out of the box.",
              "Send-It memadukan platform email REST & SMTP terpadu dengan Guard Anti-Fraud 4-Lapis, Verifier Email waktu nyata, pengiriman Native Linux KumoMTA, serta dukungan tagihan IDR e-Faktur dan kepatuhan UU PDP."
            )}
          </p>
          <div className="mt-8 flex flex-wrap gap-3 text-sm">
            <Link
              href="/"
              className="rounded-lg bg-emerald-500 px-5 py-2.5 font-semibold text-zinc-950 transition hover:bg-emerald-400"
            >
              {t("Start Free — 3,000 emails/mo", "Mulai Gratis — 3.000 email/bln")}
            </Link>
            <a
              href="#pricing"
              className="rounded-lg border border-zinc-700 px-5 py-2.5 font-medium text-zinc-200 transition hover:border-zinc-500 hover:bg-zinc-900"
            >
              {t("Compare IDR & USD Plans", "Bandingkan Paket IDR & USD")}
            </a>
          </div>
        </section>

        {/* Engineering Targets (Explicitly grounded in PRODUCT.md architecture targets) */}
        <section id="guard" className="mt-16 border-y border-zinc-800/80 py-10">
          <h2 className="text-xl font-semibold text-zinc-100">
            {t("Engineered delivery & safety targets", "Target arsitektur pengiriman & keamanan")}
          </h2>
          <div className="mt-6 grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-4">
            <div>
              <div className="font-mono text-2xl font-semibold text-emerald-400 tabular-nums">&lt; 45ms</div>
              <div className="mt-1 text-sm font-medium text-zinc-200">
                {t("p95 4-Layer Guard scan", "Pemindaian Guard 4-Lapis p95")}
              </div>
              <p className="mt-1 text-xs leading-relaxed text-zinc-400">
                {t(
                  "GCRA velocity, DEA & syntax checks, Rspamd MIME scoring, and EN/ID phishing detection before MTA handoff.",
                  "Batas kecepatan GCRA, cek domain sekali pakai, skor MIME Rspamd, dan deteksi phishing EN/ID sebelum dikirim MTA."
                )}
              </p>
            </div>
            <div>
              <div className="font-mono text-2xl font-semibold text-zinc-100 tabular-nums">&lt; 1.5s</div>
              <div className="mt-1 text-sm font-medium text-zinc-200">
                {t("p95 transactional handoff", "Serah terima transaksional p95")}
              </div>
              <p className="mt-1 text-xs leading-relaxed text-zinc-400">
                {t(
                  "Isolated tx-otp and tx-default streams with zero-body-retention and per-domain 2048-bit DKIM signing.",
                  "Stream tx-otp dan tx-default terisolasi dengan zero-body-retention dan tanda tangan DKIM 2048-bit per domain."
                )}
              </p>
            </div>
            <div>
              <div className="font-mono text-2xl font-semibold text-zinc-100 tabular-nums">&lt; 0.30%</div>
              <div className="mt-1 text-sm font-medium text-zinc-200">
                {t("Enforced complaint ceiling", "Batas atas komplain ketat")}
              </div>
              <p className="mt-1 text-xs leading-relaxed text-zinc-400">
                {t(
                  "Automatic circuit breakers, RFC 8058 one-click unsubscribe headers, and KumoMTA per-MX traffic shaping.",
                  "Circuit breaker otomatis, header berhenti berlangganan RFC 8058 satu-klik, dan pengaturan trafik per-MX KumoMTA."
                )}
              </p>
            </div>
            <div>
              <div className="font-mono text-2xl font-semibold text-zinc-100 tabular-nums">UU PDP</div>
              <div className="mt-1 text-sm font-medium text-zinc-200">
                {t("Indonesia & global compliance", "Kepatuhan Indonesia & global")}
              </div>
              <p className="mt-1 text-xs leading-relaxed text-zinc-400">
                {t(
                  "PMK 131/2024 Coretax e-Faktur (11% effective PPN), IDR Midtrans/Xendit + USD Stripe, and 72-hour breach tooling.",
                  "Coretax e-Faktur PMK 131/2024 (PPN efektif 11%), Midtrans/Xendit IDR + Stripe USD, serta alur notifikasi 3x24 jam."
                )}
              </p>
            </div>
          </div>
        </section>

        {/* Pricing Section */}
        <section id="pricing" className="mt-16">
          <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
            <div>
              <h2 className="text-2xl font-semibold tracking-tight text-zinc-100">
                {t("Transparent dual-currency pricing", "Harga transparan dalam IDR dan USD")}
              </h2>
              <p className="mt-1.5 text-sm text-zinc-400">
                {t(
                  "Switch between Indonesian Rupiah (Midtrans / Xendit) and US Dollar (Stripe). Annual billing saves 20%.",
                  "Pilih Rupiah Indonesia (Midtrans / Xendit) atau Dolar AS (Stripe). Pembayaran tahunan hemat 20%."
                )}
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-2 font-mono text-xs">
              <div className="inline-flex rounded-lg border border-zinc-800 bg-zinc-900 p-1">
                {(["IDR", "USD"] as Currency[]).map((cur) => (
                  <button
                    key={cur}
                    type="button"
                    onClick={() => setCurrency(cur)}
                    className={`rounded-md px-3 py-1.5 transition ${
                      currency === cur ? "bg-zinc-100 font-semibold text-zinc-950" : "text-zinc-400 hover:text-zinc-200"
                    }`}
                  >
                    {cur}
                  </button>
                ))}
              </div>
              <div className="inline-flex rounded-lg border border-zinc-800 bg-zinc-900 p-1">
                <button
                  type="button"
                  onClick={() => setCycle("monthly")}
                  className={`rounded-md px-3 py-1.5 transition ${
                    cycle === "monthly" ? "bg-emerald-500/20 font-semibold text-emerald-300" : "text-zinc-400 hover:text-zinc-200"
                  }`}
                >
                  {t("Monthly", "Bulanan")}
                </button>
                <button
                  type="button"
                  onClick={() => setCycle("annual")}
                  className={`rounded-md px-3 py-1.5 transition ${
                    cycle === "annual" ? "bg-emerald-500/20 font-semibold text-emerald-300" : "text-zinc-400 hover:text-zinc-200"
                  }`}
                >
                  {t("Annual (-20%)", "Tahunan (-20%)")}
                </button>
              </div>
            </div>
          </div>

          <div className="mt-8 grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-5">
            {TIERS.map((tier) => (
              <div
                key={tier.code}
                className={`flex flex-col justify-between rounded-2xl border p-5 ${
                  tier.highlighted
                    ? "border-emerald-500/60 bg-zinc-900/90 shadow-lg shadow-emerald-950/30"
                    : "border-zinc-800 bg-zinc-900/50"
                }`}
              >
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <h3 className="text-base font-semibold text-zinc-100">{tier.name}</h3>
                    {tier.highlighted && (
                      <span className="rounded-full bg-emerald-500/15 px-2 py-0.5 font-mono text-[10px] font-semibold text-emerald-300">
                        {t("Popular", "Populer")}
                      </span>
                    )}
                  </div>
                  <p className="mt-2 min-h-[3.5rem] text-xs leading-relaxed text-zinc-400">
                    {lang === "id" ? tier.taglineId : tier.taglineEn}
                  </p>
                  <div className="mt-4 border-t border-zinc-800 pt-4">
                    <div className="font-mono text-2xl font-bold text-zinc-50 tabular-nums">
                      {formatPrice(tier, currency, cycle, lang)}
                      {tier.monthlyUSD !== null && (
                        <span className="text-xs font-normal text-zinc-400">
                          {t(" / mo", " / bln")}
                        </span>
                      )}
                    </div>
                    <div className="mt-1 font-mono text-[11px] text-zinc-400">
                      {currency === "IDR" ? tier.overageIDR : tier.overageUSD}
                    </div>
                  </div>
                  <ul className="mt-4 space-y-2 text-xs text-zinc-300">
                    {(lang === "id" ? tier.specsId : tier.specsEn).map((spec) => (
                      <li key={spec} className="flex items-start gap-2">
                        <svg
                          viewBox="0 0 16 16"
                          className="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-400"
                          fill="none"
                          stroke="currentColor"
                          strokeWidth="2"
                        >
                          <path d="M3.5 8.5L6.5 11.5L12.5 4.5" strokeLinecap="round" strokeLinejoin="round" />
                        </svg>
                        <span>{spec}</span>
                      </li>
                    ))}
                  </ul>
                </div>

                <Link
                  href={
                    tier.code === "free"
                      ? "/"
                      : tier.code === "enterprise"
                        ? "/enterprise"
                        : "/billing"
                  }
                  className={`mt-6 block w-full rounded-lg px-3 py-2 text-center text-xs font-semibold transition ${
                    tier.highlighted
                      ? "bg-emerald-500 text-zinc-950 hover:bg-emerald-400"
                      : "border border-zinc-700 bg-zinc-950 text-zinc-200 hover:border-zinc-500"
                  }`}
                >
                  {lang === "id" ? tier.ctaId : tier.ctaEn}
                </Link>
              </div>
            ))}
          </div>

          <p className="mt-4 text-xs text-zinc-400">
            {t(
              "Tax note: IDR prices exclude 11% effective PPN (PMK 131/2024: 12% × 11/12 DPP Nilai Lain). USD prices exclude applicable local VAT/GST.",
              "Catatan pajak: Harga IDR belum termasuk PPN efektif 11% (PMK 131/2024: 12% × 11/12 DPP Nilai Lain). Harga USD belum termasuk PPN/GST lokal."
            )}
          </p>
        </section>

        {/* Add-ons Table */}
        <section id="addons" className="mt-16 rounded-2xl border border-zinc-800 bg-zinc-900/50 p-6">
          <h2 className="text-lg font-semibold text-zinc-100">
            {t("Usage add-ons & dedicated infrastructure", "Add-on penggunaan & infrastruktur khusus")}
          </h2>
          <div className="mt-4 overflow-x-auto">
            <table className="w-full text-left text-xs tabular-nums">
              <thead className="border-b border-zinc-800 font-mono text-zinc-400">
                <tr>
                  <th className="py-2.5 pr-4">{t("Add-On", "Tambahan")}</th>
                  <th className="py-2.5 pr-4">USD</th>
                  <th className="py-2.5 pr-4">IDR</th>
                  <th className="py-2.5">{t("Availability", "Ketersediaan")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-800/70 text-zinc-300">
                <tr>
                  <td className="py-3 pr-4 font-medium text-zinc-100">
                    {t("Dedicated IPv4 + 30-day KumoMTA Warmup", "IPv4 Khusus + Warmup KumoMTA 30 Hari")}
                  </td>
                  <td className="py-3 pr-4 font-mono">$30 / mo</td>
                  <td className="py-3 pr-4 font-mono">Rp 450.000 / bln</td>
                  <td className="py-3 text-zinc-400">{t("Growth, Scale & Enterprise", "Growth, Scale & Enterprise")}</td>
                </tr>
                <tr>
                  <td className="py-3 pr-4 font-medium text-zinc-100">
                    {t("Additional Email Verification Pack (+10,000)", "Paket Verifikasi Email Ekstra (+10.000)")}
                  </td>
                  <td className="py-3 pr-4 font-mono">$12 / pack</td>
                  <td className="py-3 pr-4 font-mono">Rp 185.000 / paket</td>
                  <td className="py-3 text-zinc-400">{t("All paid tiers", "Semua paket berbayar")}</td>
                </tr>
                <tr>
                  <td className="py-3 pr-4 font-medium text-zinc-100">
                    {t("Extra Agency Sub-Accounts (+10 workspaces)", "Sub-Akun Agensi Ekstra (+10 workspace)")}
                  </td>
                  <td className="py-3 pr-4 font-mono">$25 / mo</td>
                  <td className="py-3 pr-4 font-mono">Rp 380.000 / bln</td>
                  <td className="py-3 text-zinc-400">{t("Growth, Scale & Enterprise", "Growth, Scale & Enterprise")}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </main>
    </div>
  );
}
