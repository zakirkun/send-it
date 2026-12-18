export interface BilingualText {
  en: string;
  id: string;
}

export interface MarketingNavLink {
  href: string;
  label: BilingualText;
}

export interface MarketingFooterColumn {
  title: BilingualText;
  links: MarketingNavLink[];
}

export const MARKETING_NAV_LINKS: MarketingNavLink[] = [
  { href: "/", label: { en: "Overview", id: "Ringkasan" } },
  { href: "/guard-engine", label: { en: "Guard & MTA", id: "Guard & MTA" } },
  { href: "/compliance", label: { en: "Compliance", id: "Kepatuhan" } },
  { href: "/pricing", label: { en: "Pricing", id: "Harga" } },
];

export const MARKETING_FOOTER_COLUMNS: MarketingFooterColumn[] = [
  {
    title: { en: "Platform", id: "Platform" },
    links: [
      { href: "/", label: { en: "Product Overview", id: "Ringkasan Produk" } },
      { href: "/guard-engine", label: { en: "4-Layer Guard & KumoMTA", id: "Guard 4-Lapis & KumoMTA" } },
      { href: "/compliance", label: { en: "UU PDP & Deliverability", id: "UU PDP & Deliverability" } },
      { href: "/pricing", label: { en: "IDR / USD Pricing", id: "Harga IDR / USD" } },
    ],
  },
  {
    title: { en: "Developer Surfaces", id: "Permukaan Developer" },
    links: [
      { href: "/console", label: { en: "Guard & Send Sandbox", id: "Sandbox Guard & Kirim" } },
      { href: "/console/mailboxes", label: { en: "Hosted Mailboxes & IMAP", id: "Mailbox & IMAP Hosting" } },
      { href: "/mail/inbox", label: { en: "Webmail Client (/mail)", id: "Klien Webmail (/mail)" } },
      { href: "/console/sandbox-inbox", label: { en: "Virtual Sandbox Inbox", id: "Kotak Masuk Sandbox" } },
      { href: "/console/streams", label: { en: "Streams & Scheduled Sends", id: "Stream & Jadwal Kirim" } },
      { href: "/console/webhooks", label: { en: "Webhooks & API Keys", id: "Webhook & Kunci API" } },
      { href: "/console/coach", label: { en: "SDK & SMTP Generator", id: "Generator SDK & SMTP" } },
    ],
  },
  {
    title: { en: "Growth & Deliverability", id: "Pertumbuhan & Deliverability" },
    links: [
      { href: "/console/domains", label: { en: "Domains & 2048-bit DKIM", id: "Domain & DKIM 2048-bit" } },
      { href: "/console/templates", label: { en: "Multi-Locale Template Studio", id: "Studio Templat Multi-Bahasa" } },
      { href: "/console/visual-builder", label: { en: "Visual Builder & AI STO", id: "Editor Visual & AI STO" } },
      { href: "/console/broadcasts", label: { en: "Broadcasts & Audiences", id: "Siaran & Audiens" } },
      { href: "/console/deliverability", label: { en: "IP Pools & 30d Warmup", id: "Pool IP & Warmup 30 Hari" } },
    ],
  },
  {
    title: { en: "Operations & Billing", id: "Operasional & Tagihan" },
    links: [
      { href: "/console/billing", label: { en: "Email Verifier & Plans", id: "Verifier Email & Paket" } },
      { href: "/console/finops", label: { en: "Coretax e-Faktur & SIEM", id: "Coretax e-Faktur & SIEM" } },
      { href: "/console/enterprise", label: { en: "SSO & Audit Trail", id: "SSO & Jejak Audit" } },
      { href: "/console/team", label: { en: "Team RBAC & MFA", id: "RBAC Tim & MFA" } },
      { href: "/admin", label: { en: "Internal Staff Admin", id: "Admin Internal Staf" } },
    ],
  },
];
