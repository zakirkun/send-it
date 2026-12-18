export type ConsoleModuleKey =
  | "sandbox"
  | "mailboxes"
  | "sandbox_inbox"
  | "streams_activity"
  | "webhooks_keys"
  | "templates"
  | "visual_builder_sto"
  | "broadcasts"
  | "engagement_prefs"
  | "domains"
  | "guard_ops"
  | "deliverability"
  | "coach_alerts"
  | "verifier_billing"
  | "finops_siem_mcp"
  | "agency_inbound"
  | "enterprise"
  | "team_onboarding";

export interface ConsoleNavItem {
  id: ConsoleModuleKey;
  href: string;
  labelEn: string;
  labelId: string;
  descEn: string;
  descId: string;
}

export interface ConsoleNavGroup {
  id: string;
  labelEn: string;
  labelId: string;
  items: ConsoleNavItem[];
}

export const CONSOLE_NAV_GROUPS: ConsoleNavGroup[] = [
  {
    id: "sending",
    labelEn: "Core Sending & API",
    labelId: "Pengiriman & API Inti",
    items: [
      {
        id: "sandbox",
        href: "/console",
        labelEn: "Guard & Send Sandbox",
        labelId: "Sandbox Guard & Kirim",
        descEn: "Interactive 4-Layer Anti-Fraud Guard check, single & batch email sending, and live audit log.",
        descId: "Uji Guard Anti-Fraud 4-Lapis, kirim email tunggal & batch, serta log audit langsung.",
      },
      {
        id: "mailboxes",
        href: "/console/mailboxes",
        labelEn: "Hosted Mailboxes & IMAP",
        labelId: "Mailbox & IMAP Hosting",
        descEn: "Provision custom-domain mailboxes, aliases, IMAP/SMTP credentials, Linux Dovecot maps, and open Webmail.",
        descId: "Kelola mailbox domain khusus, alias, kredensial IMAP/SMTP, peta Dovecot Linux, dan buka Webmail.",
      },
      {
        id: "sandbox_inbox",
        href: "/console/sandbox-inbox",
        labelEn: "Virtual Sandbox Inbox",
        labelId: "Kotak Masuk Sandbox",
        descEn: "Catch-all testing inbox for CI/CD OTP assertions, HTML clip detection, and link inspection.",
        descId: "Kotak masuk uji catch-all untuk verifikasi OTP CI/CD, deteksi pemotongan HTML, dan inspeksi tautan.",
      },
      {
        id: "streams_activity",
        href: "/console/streams",
        labelEn: "Streams & Schedule",
        labelId: "Stream & Jadwal Kirim",
        descEn: "Isolate transactional vs broadcast streams, manage scheduled sends, and inspect message timelines.",
        descId: "Isolasi stream transaksional vs siaran, kelola jadwal kirim, dan tinjau linimasa pesan.",
      },
      {
        id: "webhooks_keys",
        href: "/console/webhooks",
        labelEn: "Webhooks & API Keys",
        labelId: "Webhook & Kunci API",
        descEn: "Manage scoped API credentials, HMAC-signed webhook endpoints, and delivery event logs.",
        descId: "Kelola kunci API berskop, endpoint webhook bertanda tangan HMAC, dan log event pengiriman.",
      },
    ],
  },
  {
    id: "content",
    labelEn: "Content & Broadcasts",
    labelId: "Konten & Siaran",
    items: [
      {
        id: "templates",
        href: "/console/templates",
        labelEn: "Template Studio",
        labelId: "Studio Templat",
        descEn: "Versioned multi-locale email templates with variable previews, publishing, and instant rollback.",
        descId: "Templat email multi-bahasa berversi dengan pratinjau variabel, publikasi, dan rollback instan.",
      },
      {
        id: "visual_builder_sto",
        href: "/console/visual-builder",
        labelEn: "Visual Builder & STO",
        labelId: "Editor Visual & STO",
        descEn: "Block-based email builder, brand kits, dark-mode preview, and Send Time Optimization.",
        descId: "Editor email berbasis blok, brand kit, pratinjau mode gelap, dan Send Time Optimization.",
      },
      {
        id: "broadcasts",
        href: "/console/broadcasts",
        labelEn: "Broadcasts & Audiences",
        labelId: "Siaran & Audiens",
        descEn: "Manage subscriber audiences, A/B split experiments, and RFC 8058 one-click broadcasts.",
        descId: "Kelola audiens pelanggan, eksperimen A/B, dan siaran dengan unsubscribe satu-klik RFC 8058.",
      },
      {
        id: "engagement_prefs",
        href: "/console/contacts",
        labelEn: "Contacts 360 & Prefs",
        labelId: "Kontak 360 & Preferensi",
        descEn: "Subscriber engagement tiers, Auto-Sunset hygiene sweeps, and Hosted Preference Center tokens.",
        descId: "Tingkat keterlibatan pelanggan, sapuan Auto-Sunset, dan token Hosted Preference Center.",
      },
    ],
  },
  {
    id: "trust",
    labelEn: "Trust & Deliverability",
    labelId: "Kepercayaan & Deliverability",
    items: [
      {
        id: "domains",
        href: "/console/domains",
        labelEn: "Domains & DKIM",
        labelId: "Domain & DKIM",
        descEn: "Onboard sending domains, verify SPF/2048-bit DKIM/DMARC DNS records, and rotate keys.",
        descId: "Daftarkan domain pengirim, verifikasi DNS SPF/DKIM 2048-bit/DMARC, dan rotasi kunci.",
      },
      {
        id: "guard_ops",
        href: "/console/guard",
        labelEn: "Quarantine & Guard Ops",
        labelId: "Karantina & Guard",
        descEn: "Inspect quarantined messages, manage suppression lists, and tune workspace Guard thresholds.",
        descId: "Tinjau pesan karantina, kelola daftar supresi, dan atur ambang batas Guard workspace.",
      },
      {
        id: "deliverability",
        href: "/console/deliverability",
        labelEn: "Deliverability & IP Pools",
        labelId: "Deliverability & Pool IP",
        descEn: "Monitor inbox placement telemetry, KumoMTA 30-day IP warmup ramps, and bounce diagnostics.",
        descId: "Pantau telemetri kotak masuk, pemanasan IP 30 hari KumoMTA, dan diagnostik bounce.",
      },
      {
        id: "coach_alerts",
        href: "/console/coach",
        labelEn: "Health Coach & SDK",
        labelId: "Pelatih Kesehatan & SDK",
        descEn: "Live 0–100 bilingual Deliverability Advisor, Slack/Webhook alerts, and multi-language SDK generator.",
        descId: "Penasihat Deliverability 0–100, peringatan Slack/Webhook, dan generator SDK multi-bahasa.",
      },
    ],
  },
  {
    id: "workspace",
    labelEn: "Billing, FinOps & Workspace",
    labelId: "Tagihan, FinOps & Workspace",
    items: [
      {
        id: "verifier_billing",
        href: "/console/billing",
        labelEn: "Verifier & Billing Plans",
        labelId: "Verifier & Paket Tagihan",
        descEn: "Deep single & bulk email verification alongside IDR/USD plan subscriptions and usage quotas.",
        descId: "Verifikasi email tunggal & massal bersama langganan paket IDR/USD dan kuota pemakaian.",
      },
      {
        id: "finops_siem_mcp",
        href: "/console/finops",
        labelEn: "FinOps, e-Faktur & MCP",
        labelId: "FinOps, e-Faktur & MCP",
        descEn: "PMK 131/2024 Coretax e-Faktur invoices, usage budget guardrails, SIEM log export, and MCP.",
        descId: "Faktur pajak e-Faktur Coretax PMK 131/2024, batas anggaran, ekspor log SIEM, dan MCP.",
      },
      {
        id: "agency_inbound",
        href: "/console/agency",
        labelEn: "Agency & Inbound Parse",
        labelId: "Agensi & Inbound Parse",
        descEn: "Multi-tenant client sub-accounts, isolated quotas, and inbound email-to-webhook routing.",
        descId: "Sub-akun klien multi-tenant, kuota terisolasi, dan routing email masuk ke webhook.",
      },
      {
        id: "enterprise",
        href: "/console/enterprise",
        labelEn: "Automations & Enterprise",
        labelId: "Otomasi & Enterprise",
        descEn: "Event-triggered workflows, SAML/OIDC SSO, data residency controls, and workspace audit trail.",
        descId: "Alur kerja berbasis event, SAML/OIDC SSO, kontrol residensi data, dan jejak audit workspace.",
      },
      {
        id: "team_onboarding",
        href: "/console/team",
        labelEn: "Team & Account Security",
        labelId: "Tim & Keamanan Akun",
        descEn: "Customer portal sign-in, RFC 6238 TOTP MFA enrollment, launch checklist, and team RBAC.",
        descId: "Login portal pelanggan, aktivasi MFA TOTP RFC 6238, daftar periksa peluncuran, dan RBAC tim.",
      },
    ],
  },
];

const MODULE_ROUTE_MAP: Record<ConsoleModuleKey, string> = {
  sandbox: "/console",
  mailboxes: "/console/mailboxes",
  sandbox_inbox: "/console/sandbox-inbox",
  streams_activity: "/console/streams",
  webhooks_keys: "/console/webhooks",
  templates: "/console/templates",
  visual_builder_sto: "/console/visual-builder",
  broadcasts: "/console/broadcasts",
  engagement_prefs: "/console/contacts",
  domains: "/console/domains",
  guard_ops: "/console/guard",
  deliverability: "/console/deliverability",
  coach_alerts: "/console/coach",
  verifier_billing: "/console/billing",
  finops_siem_mcp: "/console/finops",
  agency_inbound: "/console/agency",
  enterprise: "/console/enterprise",
  team_onboarding: "/console/team",
};

/**
 * Resolves either a canonical Next.js path (e.g. "/console/domains") or a legacy tab key
 * (e.g. "engagement_prefs", "verifier_billing") into its proper multi-page route.
 */
export function resolveConsoleRoute(target?: string): string {
  const raw = (target ?? "").trim();
  if (!raw) return "/console";
  if (raw.startsWith("/console")) return raw;
  if (raw.startsWith("/")) return `/console${raw}`;
  const key = raw as ConsoleModuleKey;
  if (key in MODULE_ROUTE_MAP) {
    return MODULE_ROUTE_MAP[key];
  }
  return "/console";
}

export function findConsoleNavByPath(
  pathname: string
): { group: ConsoleNavGroup; item: ConsoleNavItem } | null {
  const normalized = pathname === "/" ? "/" : pathname.replace(/\/+$/, "");
  for (const group of CONSOLE_NAV_GROUPS) {
    for (const item of group.items) {
      if (item.href === normalized) {
        return { group, item };
      }
    }
  }
  return null;
}
