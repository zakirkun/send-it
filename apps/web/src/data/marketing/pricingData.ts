import type { BilingualText } from "./navigation";

export type CurrencyCode = "IDR" | "USD";
export type BillingCycle = "monthly" | "annual";

export interface PricingPlan {
  code: "free" | "starter" | "growth" | "scale" | "enterprise";
  name: string;
  tagline: BilingualText;
  monthlyUSD: number | null;
  monthlyIDR: number | null;
  includedEmails: number; // max monthly included volume (3_000_000 for enterprise floor)
  overagePer1kUSD: number | null;
  overagePer1kIDR: number | null;
  overageNote: BilingualText;
  highlighted?: boolean;
  ctaHref: string;
  cta: BilingualText;
  specs: Array<BilingualText>;
}

export interface AddOnItem {
  id: string;
  name: BilingualText;
  usd: string;
  idr: string;
  availability: BilingualText;
}

export interface FeatureMatrixRow {
  category: BilingualText;
  feature: BilingualText;
  values: {
    free: string;
    starter: string;
    growth: string;
    scale: string;
    enterprise: string;
  };
}

export const PRICING_PLANS: PricingPlan[] = [
  {
    code: "free",
    name: "Free",
    tagline: {
      en: "Test REST/SMTP APIs, 4-Layer Guard verdicts, and Virtual Sandbox Inbox with zero credit card.",
      id: "Uji API REST/SMTP, putusan Guard 4-Lapis, dan Sandbox Inbox Virtual tanpa kartu kredit.",
    },
    monthlyUSD: 0,
    monthlyIDR: 0,
    includedEmails: 3_000,
    overagePer1kUSD: null,
    overagePer1kIDR: null,
    overageNote: {
      en: "Hard cap at 3,000/mo (150/day)",
      id: "Batas keras 3.000/bln (150/hari)",
    },
    ctaHref: "/console",
    cta: { en: "Start Free in Console", id: "Mulai Gratis di Konsol" },
    specs: [
      { en: "3,000 emails / mo (150/day cap)", id: "3.000 email / bln (batas 150/hari)" },
      { en: "500 contacts · 1 sending domain", id: "500 kontak · 1 domain pengirim" },
      { en: "50 Guard checks · 100 verifications", id: "50 cek Guard · 100 verifikasi" },
      { en: "Virtual Sandbox Inbox + 4-Layer Guard", id: "Sandbox Inbox Virtual + Guard 4-Lapis" },
    ],
  },
  {
    code: "starter",
    name: "Starter",
    tagline: {
      en: "Production transactional OTPs, receipts, and early broadcast newsletters on warm pools.",
      id: "OTP transaksional produksi, kuitansi, dan newsletter awal di pool IP hangat.",
    },
    monthlyUSD: 15,
    monthlyIDR: 229_000,
    includedEmails: 50_000,
    overagePer1kUSD: 0.6,
    overagePer1kIDR: 9_000,
    overageNote: {
      en: "$0.60 / 1k extra · Rp 9.000 / 1k",
      id: "Rp 9.000 / 1rb ekstra · $0.60 / 1rb",
    },
    ctaHref: "/console/billing",
    cta: { en: "Choose Starter", id: "Pilih Starter" },
    specs: [
      { en: "50,000 emails / month", id: "50.000 email / bulan" },
      { en: "5,000 contacts · 5 sending domains", id: "5.000 kontak · 5 domain pengirim" },
      { en: "500 Guard checks · 1,000 verifications", id: "500 cek Guard · 1.000 verifikasi" },
      { en: "Shared Warm Pool + RFC 8058 One-Click Unsub", id: "Shared Warm Pool + RFC 8058 Satu-Klik" },
    ],
  },
  {
    code: "growth",
    name: "Growth (Pro)",
    tagline: {
      en: "Full Anti-Fraud Guard, automated broadcasts, sub-accounts, AI STO, and self-serve e-Faktur.",
      id: "Guard Anti-Fraud penuh, siaran otomatis, sub-akun, AI STO, dan e-Faktur mandiri.",
    },
    monthlyUSD: 49,
    monthlyIDR: 749_000,
    includedEmails: 200_000,
    overagePer1kUSD: 0.45,
    overagePer1kIDR: 7_000,
    overageNote: {
      en: "$0.45 / 1k extra · Rp 7.000 / 1k",
      id: "Rp 7.000 / 1rb ekstra · $0.45 / 1rb",
    },
    highlighted: true,
    ctaHref: "/console/billing",
    cta: { en: "Choose Growth", id: "Pilih Growth" },
    specs: [
      { en: "200,000 emails / month", id: "200.000 email / bulan" },
      { en: "25,000 contacts · 25 domains · 5 sub-accounts", id: "25.000 kontak · 25 domain · 5 sub-akun" },
      { en: "5,000 Guard checks · 10,000 verifications", id: "5.000 cek Guard · 10.000 verifikasi" },
      { en: "Dedicated IP add-on ready · A/B & AI STO", id: "Siap add-on IP Khusus · A/B & AI STO" },
    ],
  },
  {
    code: "scale",
    name: "Scale",
    tagline: {
      en: "High-volume infrastructure with 1 Dedicated IP included, 30-day KumoMTA warmup & 99.95% SLA.",
      id: "Infrastruktur volume tinggi dengan 1 IP Khusus, warmup KumoMTA 30 hari & SLA 99,95%.",
    },
    monthlyUSD: 149,
    monthlyIDR: 2_299_000,
    includedEmails: 1_000_000,
    overagePer1kUSD: 0.3,
    overagePer1kIDR: 4_500,
    overageNote: {
      en: "$0.30 / 1k extra · Rp 4.500 / 1k",
      id: "Rp 4.500 / 1rb ekstra · $0.30 / 1rb",
    },
    ctaHref: "/console/billing",
    cta: { en: "Choose Scale", id: "Pilih Scale" },
    specs: [
      { en: "1,000,000 emails / month", id: "1.000.000 email / bulan" },
      { en: "100,000 contacts · Unlimited domains · 25 sub-accounts", id: "100.000 kontak · Domain tak terbatas · 25 sub-akun" },
      { en: "1 Dedicated IPv4 included + 30d auto-warmup", id: "Termasuk 1 IPv4 Khusus + auto-warmup 30 hari" },
      { en: "25,000 Guard checks · 50,000 verifications · 99.95% SLA", id: "25.000 cek Guard · 50.000 verifikasi · SLA 99,95%" },
    ],
  },
  {
    code: "enterprise",
    name: "Enterprise",
    tagline: {
      en: "3M–500M+ clusters, BYOIP prefix routing, SAML SSO, Jakarta/SG residency & 99.99% SLA.",
      id: "Klaster 3 Jt–500 Jt+, BYOIP, SAML SSO, residensi Jakarta/SG & SLA 99,99%.",
    },
    monthlyUSD: null,
    monthlyIDR: null,
    includedEmails: 3_000_000,
    overagePer1kUSD: null,
    overagePer1kIDR: null,
    overageNote: {
      en: "Custom volume tiers & PO invoicing",
      id: "Tarif volume kustom & faktur PO",
    },
    ctaHref: "/console/enterprise",
    cta: { en: "Configure Enterprise", id: "Konfigurasi Enterprise" },
    specs: [
      { en: "3M to 500M+ emails / month", id: "3 Juta hingga 500 Juta+ email / bulan" },
      { en: "Unlimited contacts, domains & sub-accounts", id: "Kontak, domain & sub-akun tak terbatas" },
      { en: "BYOIP / Dedicated Pool · 365-day logs · SIEM", id: "BYOIP / Pool Khusus · Log 365 hari · SIEM" },
      { en: "99.99% SLA · SAML SSO · Coretax e-Faktur", id: "SLA 99,99% · SAML SSO · Coretax e-Faktur" },
    ],
  },
];

export const PRICING_ADDONS: AddOnItem[] = [
  {
    id: "dedicated-ip",
    name: {
      en: "Dedicated IPv4 + 30-Day KumoMTA Auto-Warmup",
      id: "IPv4 Khusus + Auto-Warmup KumoMTA 30 Hari",
    },
    usd: "$29 / mo",
    idr: "Rp 449.000 / bln",
    availability: { en: "Growth, Scale (1 incl.), Enterprise", id: "Growth, Scale (termasuk 1), Enterprise" },
  },
  {
    id: "verify-10k",
    name: {
      en: "Deep Email Verification Pack (+10,000 credits)",
      id: "Paket Verifikasi Email Mendalam (+10.000 kredit)",
    },
    usd: "$35 / pack",
    idr: "Rp 540.000 / paket",
    availability: { en: "All paid tiers", id: "Semua paket berbayar" },
  },
  {
    id: "verify-100k",
    name: {
      en: "Deep Email Verification Pack (+100,000 credits)",
      id: "Paket Verifikasi Email Mendalam (+100.000 kredit)",
    },
    usd: "$190 / pack",
    idr: "Rp 2.950.000 / paket",
    availability: { en: "Growth, Scale & Enterprise", id: "Growth, Scale & Enterprise" },
  },
  {
    id: "verify-1m",
    name: {
      en: "Deep Email Verification Pack (+1,000,000 credits)",
      id: "Paket Verifikasi Email Mendalam (+1.000.000 kredit)",
    },
    usd: "$950 / pack",
    idr: "Rp 14.900.000 / paket",
    availability: { en: "Scale & Enterprise", id: "Scale & Enterprise" },
  },
  {
    id: "standalone-guard",
    name: {
      en: "Standalone Pre-Send Guard API (/v1/guard/check)",
      id: "API Guard Pra-Kirim Mandiri (/v1/guard/check)",
    },
    usd: "$19 / mo",
    idr: "Rp 299.000 / bln",
    availability: { en: "All tiers", id: "Semua paket" },
  },
  {
    id: "archive-365",
    name: {
      en: "365-Day Audit & Delivery Archive + SIEM Export",
      id: "Arsip Audit & Pengiriman 365 Hari + Ekspor SIEM",
    },
    usd: "$49 / mo",
    idr: "Rp 749.000 / bln",
    availability: { en: "Growth, Scale (Enterprise incl.)", id: "Growth, Scale (Enterprise termasuk)" },
  },
  {
    id: "extra-contacts",
    name: {
      en: "Extra Contact Capacity (+10,000 contacts)",
      id: "Kapasitas Kontak Ekstra (+10.000 kontak)",
    },
    usd: "$10 / mo",
    idr: "Rp 150.000 / bln",
    availability: { en: "Starter, Growth & Scale", id: "Starter, Growth & Scale" },
  },
];

export const FEATURE_MATRIX_ROWS: FeatureMatrixRow[] = [
  {
    category: { en: "Sending & Quotas", id: "Pengiriman & Kuota" },
    feature: { en: "Monthly included emails", id: "Kuota email bulanan" },
    values: { free: "3,000", starter: "50,000", growth: "200,000", scale: "1,000,000", enterprise: "3M – 500M+" },
  },
  {
    category: { en: "Sending & Quotas", id: "Pengiriman & Kuota" },
    feature: { en: "REST API + SMTP (:587 / :465 / :2525)", id: "REST API + SMTP (:587 / :465 / :2525)" },
    values: { free: "Included", starter: "Included", growth: "Included", scale: "Included", enterprise: "Included" },
  },
  {
    category: { en: "Sending & Quotas", id: "Pengiriman & Kuota" },
    feature: { en: "Verified sending domains (2048-bit DKIM)", id: "Domain pengirim terverifikasi (DKIM 2048-bit)" },
    values: { free: "1", starter: "5", growth: "25", scale: "Unlimited", enterprise: "Unlimited" },
  },
  {
    category: { en: "Guard & Hygiene", id: "Guard & Higienitas" },
    feature: { en: "4-Layer Anti-Fraud Guard checks / mo", id: "Cek Guard Anti-Fraud 4-Lapis / bln" },
    values: { free: "50", starter: "500", growth: "5,000", scale: "25,000", enterprise: "Custom" },
  },
  {
    category: { en: "Guard & Hygiene", id: "Guard & Higienitas" },
    feature: { en: "Deep Email Verification credits / mo", id: "Kredit Verifikasi Email Mendalam / bln" },
    values: { free: "100", starter: "1,000", growth: "10,000", scale: "50,000", enterprise: "Custom" },
  },
  {
    category: { en: "Guard & Hygiene", id: "Guard & Higienitas" },
    feature: { en: "Zero-Body-Retention OTP stream (tx-otp)", id: "Stream OTP Zero-Body-Retention (tx-otp)" },
    values: { free: "Included", starter: "Included", growth: "Included", scale: "Included", enterprise: "Included" },
  },
  {
    category: { en: "MTA & Deliverability", id: "MTA & Deliverability" },
    feature: { en: "Dedicated IPv4 + 30-day KumoMTA Warmup", id: "IPv4 Khusus + Warmup KumoMTA 30 Hari" },
    values: { free: "—", starter: "—", growth: "Add-on", scale: "1 Included", enterprise: "Multi / BYOIP" },
  },
  {
    category: { en: "MTA & Deliverability", id: "MTA & Deliverability" },
    feature: { en: "Hosted Preference Center & RFC 8058 Unsub", id: "Preference Center & RFC 8058 Satu-Klik" },
    values: { free: "Included", starter: "Included", growth: "Included", scale: "Included", enterprise: "Custom Domain" },
  },
  {
    category: { en: "Workspace & Compliance", id: "Workspace & Kepatuhan" },
    feature: { en: "Agency client sub-accounts", id: "Sub-akun klien agensi" },
    values: { free: "—", starter: "—", growth: "5", scale: "25", enterprise: "Unlimited" },
  },
  {
    category: { en: "Workspace & Compliance", id: "Workspace & Kepatuhan" },
    feature: { en: "PMK 131/2024 Coretax e-Faktur & Spend Caps", id: "Coretax e-Faktur PMK 131/2024 & Batas Belanja" },
    values: { free: "—", starter: "Included", growth: "Included", scale: "Included", enterprise: "Included + PO" },
  },
  {
    category: { en: "Workspace & Compliance", id: "Workspace & Kepatuhan" },
    feature: { en: "SAML/OIDC SSO, SIEM Export & Delivery SLA", id: "SAML/OIDC SSO, Ekspor SIEM & SLA Pengiriman" },
    values: { free: "—", starter: "—", growth: "SIEM Add-on", scale: "99.95% SLA", enterprise: "99.99% + SSO" },
  },
];

export const VOLUME_STEPS = [
  3_000,
  25_000,
  50_000,
  100_000,
  200_000,
  500_000,
  1_000_000,
  2_000_000,
  3_000_000,
];

export function formatCurrencyAmount(
  amount: number,
  currency: CurrencyCode,
  lang: "en" | "id"
): string {
  if (currency === "IDR") {
    const rounded = Math.round(amount / 1000) * 1000;
    return rounded === 0
      ? "Rp 0"
      : `Rp ${rounded.toLocaleString(lang === "id" ? "id-ID" : "en-US")}`;
  }
  const hasCents = Math.abs(amount - Math.round(amount)) >= 0.005;
  return `$${amount.toLocaleString("en-US", {
    minimumFractionDigits: hasCents ? 2 : 0,
    maximumFractionDigits: hasCents ? 2 : 0,
  })}`;
}

export function getPlanDisplayPrice(
  plan: PricingPlan,
  currency: CurrencyCode,
  cycle: BillingCycle,
  lang: "en" | "id"
): string {
  if (plan.monthlyUSD === null || plan.monthlyIDR === null) {
    return currency === "IDR" ? "Rp 7,9 jt+" : "$499+";
  }
  const factor = cycle === "annual" ? 0.8 : 1;
  const raw = currency === "IDR" ? plan.monthlyIDR * factor : plan.monthlyUSD * factor;
  return formatCurrencyAmount(raw, currency, lang);
}

/**
 * Recommends the most economical tier for a given monthly email volume,
 * including PMK 131/2024 11% effective PPN (12% × 11/12 DPP Nilai Lain) for IDR.
 */
export function estimateVolumePricing(
  monthlyEmails: number,
  currency: CurrencyCode,
  cycle: BillingCycle
): {
  plan: PricingPlan;
  baseCost: number | null;
  overageCost: number;
  subtotal: number | null;
  ppn11: number | null;
  totalWithTax: number | null;
  overageEmails: number;
} {
  if (monthlyEmails >= 3_000_000) {
    const ent = PRICING_PLANS[4];
    return {
      plan: ent,
      baseCost: null,
      overageCost: 0,
      subtotal: null,
      ppn11: null,
      totalWithTax: null,
      overageEmails: 0,
    };
  }
  if (monthlyEmails <= 3_000) {
    const free = PRICING_PLANS[0];
    return {
      plan: free,
      baseCost: 0,
      overageCost: 0,
      subtotal: 0,
      ppn11: 0,
      totalWithTax: 0,
      overageEmails: 0,
    };
  }

  const paidTiers = PRICING_PLANS.slice(1, 4); // starter, growth, scale
  const factor = cycle === "annual" ? 0.8 : 1;

  let bestPlan = paidTiers[0];
  let bestSubtotal = Number.POSITIVE_INFINITY;
  let bestBase = 0;
  let bestOverage = 0;
  let bestOverageEmails = 0;

  for (const plan of paidTiers) {
    const base =
      currency === "IDR"
        ? Math.round(((plan.monthlyIDR ?? 0) * factor) / 1000) * 1000
        : Math.round((plan.monthlyUSD ?? 0) * factor);
    const overageEmails = Math.max(0, monthlyEmails - plan.includedEmails);
    const ratePer1k = currency === "IDR" ? (plan.overagePer1kIDR ?? 0) : (plan.overagePer1kUSD ?? 0);
    const overageCost = Math.ceil(overageEmails / 1000) * ratePer1k;
    const subtotal = base + overageCost;

    if (subtotal < bestSubtotal) {
      bestPlan = plan;
      bestSubtotal = subtotal;
      bestBase = base;
      bestOverage = overageCost;
      bestOverageEmails = overageEmails;
    }
  }

  // PMK 131/2024: 12% × (11/12) DPP Nilai Lain = 11% effective PPN on IDR
  const ppn11 = currency === "IDR" ? Math.round(bestSubtotal * 0.11) : null;
  const totalWithTax = ppn11 !== null ? bestSubtotal + ppn11 : bestSubtotal;

  return {
    plan: bestPlan,
    baseCost: bestBase,
    overageCost: bestOverage,
    subtotal: bestSubtotal,
    ppn11,
    totalWithTax,
    overageEmails: bestOverageEmails,
  };
}
