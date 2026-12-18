import type { BilingualText } from "./navigation";

export type SdkLanguageId = "typescript" | "go" | "curl" | "smtp";

export interface SdkTabItem {
  id: SdkLanguageId;
  label: string;
  filename: string;
  protocolNote: BilingualText;
  code: string;
}

export interface GuardPresetSimulation {
  id: "otp" | "promo" | "phish";
  label: BilingualText;
  stream: string;
  from: string;
  to: string;
  subject: string;
  attachment?: string;
  verdict: "pass" | "quarantine" | "block";
  grade: "A" | "C" | "F";
  deliverabilityScore: number;
  latencyMs: number;
  spamScore: number;
  spamThreshold: number;
  aiPhishScore: number;
  threatCategory: string;
  summary: BilingualText;
  layerChecks: Array<{
    layer: "L1" | "L2" | "L3" | "L4";
    name: BilingualText;
    status: "pass" | "warn" | "block";
    latencyMs: number;
    detail: BilingualText;
  }>;
  triggeredSymbols: Array<{
    code: string;
    layer: string;
    score: string;
    fix: BilingualText;
  }>;
}

export interface StreamTopologyItem {
  id: "tx-otp" | "tx-default" | "mkt-broadcast";
  slug: string;
  label: BilingualText;
  queueClass: string;
  ipPool: BilingualText;
  retention: BilingualText;
  handoffTarget: string;
  failoverPath: BilingualText;
  safeguards: Array<BilingualText>;
}

export interface FaqItem {
  id: string;
  question: BilingualText;
  answer: BilingualText;
}

export const ENGINEERING_SPECS: Array<{
  metric: string;
  label: BilingualText;
  detail: BilingualText;
}> = [
  {
    metric: "< 45ms",
    label: { en: "p95 4-Layer Guard scan target", id: "Target p95 pindai Guard 4-Lapis" },
    detail: {
      en: "GCRA velocity, DEA hygiene, Rspamd MIME scoring, and EN/ID phishing inspection before MTA egress.",
      id: "Batas GCRA, cek domain sekali pakai, skor MIME Rspamd, dan inspeksi phishing EN/ID sebelum keluar MTA.",
    },
  },
  {
    metric: "< 1.5s",
    label: { en: "p95 transactional handoff target", id: "Target p95 serah terima transaksional" },
    detail: {
      en: "Isolated tx-otp & tx-default queues with 2048-bit RSA DKIM signing and optional Zero-Body-Retention.",
      id: "Antrean tx-otp & tx-default terisolasi dengan tanda tangan DKIM RSA 2048-bit dan Zero-Body-Retention.",
    },
  },
  {
    metric: "< 0.30%",
    label: { en: "Enforced spam complaint ceiling", id: "Batas atas komplain spam ketat" },
    detail: {
      en: "Automated circuit breakers, RFC 8058 one-click unsubscribe headers, and KumoMTA per-MX traffic shaping.",
      id: "Circuit breaker otomatis, header berhenti berlangganan RFC 8058 satu-klik, dan shaping per-MX KumoMTA.",
    },
  },
  {
    metric: "587 / 465 / REST",
    label: { en: "Unified Linux MTA & API ingress", id: "Ingres terpadu Linux MTA & REST API" },
    detail: {
      en: "REST JSON (/v1/emails, /v1/emails/batch), STARTTLS/SMTPS relay, idempotency keys, and signed webhooks.",
      id: "REST JSON (/v1/emails, /v1/emails/batch), relay STARTTLS/SMTPS, kunci idempotensi, dan webhook HMAC.",
    },
  },
];

export const SDK_SNIPPETS: SdkTabItem[] = [
  {
    id: "typescript",
    label: "TypeScript",
    filename: "send-otp.ts",
    protocolNote: {
      en: "Typed SDK · Idempotency-Key · Zero-Body-Retention",
      id: "SDK Bertipe · Idempotency-Key · Zero-Body-Retention",
    },
    code: `import { SendIt } from "@send-it/sdk";

const sendit = new SendIt(process.env.SENDIT_API_KEY!);

const res = await sendit.emails.send(
  {
    stream: "tx-otp",
    from: "Acme Security <no-reply@acme.co.id>",
    to: ["budi@gmail.com"],
    template_id: "otp-login",
    locale: "id",
    variables: { name: "Budi", otp_code: "492810", expires_minutes: "5" },
    options: { zero_body_retention: true, guard_mode: "balanced" },
  },
  { idempotencyKey: "otp-user-88412" }
);

// => { id: "msg_01j...", status: "queued_mta", guard: { verdict: "pass", grade: "A" } }`,
  },
  {
    id: "go",
    label: "Go",
    filename: "main.go",
    protocolNote: {
      en: "Zero-dependency net/http SDK · Context-aware",
      id: "SDK net/http tanpa dependensi · Mendukung Context",
    },
    code: `client := sendit.NewClient(os.Getenv("SENDIT_API_KEY"))

res, err := client.SendEmail(ctx, &sendit.SendEmailRequest{
    Stream:     "tx-otp",
    From:       "Acme Security <no-reply@acme.co.id>",
    To:         []string{"budi@gmail.com"},
    TemplateID: "otp-login",
    Locale:     "id",
    Variables: map[string]any{
        "name":     "Budi",
        "otp_code": "492810",
    },
}, "otp-user-88412")`,
  },
  {
    id: "curl",
    label: "REST / cURL",
    filename: "POST /v1/emails",
    protocolNote: {
      en: "Pre-send check at /v1/guard/check · Batch up to 500 at /v1/emails/batch",
      id: "Cek pra-kirim di /v1/guard/check · Batch hingga 500 di /v1/emails/batch",
    },
    code: `curl -X POST https://api.send-it.io/v1/emails \\
  -H "Authorization: Bearer sk_live_..." \\
  -H "Idempotency-Key: otp-user-88412" \\
  -H "Content-Type: application/json" \\
  -d '{
    "stream": "tx-otp",
    "from": "Acme Security <no-reply@acme.co.id>",
    "to": ["budi@gmail.com"],
    "subject": "Kode verifikasi Anda: 492810",
    "text": "Berlaku 5 menit. Jangan bagikan kode ini.",
    "options": { "zero_body_retention": true }
  }'`,
  },
  {
    id: "smtp",
    label: "Linux SMTP",
    filename: "smtp-relay.conf",
    protocolNote: {
      en: "STARTTLS :587 · SMTPS :465 · Alt :2525 · Native KumoMTA / Postfix",
      id: "STARTTLS :587 · SMTPS :465 · Alt :2525 · Native KumoMTA / Postfix",
    },
    code: `# Postfix relayhost or Nodemailer / Laravel / Rails SMTP
SMTP_HOST=smtp.send-it.io
SMTP_PORT=587            # STARTTLS (465 SMTPS, 2525 alt)
SMTP_USER=sendit
SMTP_PASS=sk_live_...    # Scoped workspace credential

# Optional stream routing header
X-SendIt-Stream: tx-default
X-SendIt-Zero-Retention: true`,
  },
];

export const GUARD_SIMULATIONS: GuardPresetSimulation[] = [
  {
    id: "otp",
    label: { en: "Clean Transactional OTP", id: "OTP Transaksional Bersih" },
    stream: "tx-otp",
    from: "Acme Security <no-reply@acme.co.id>",
    to: "budi@gmail.com",
    subject: "Your verification code is 492810",
    verdict: "pass",
    grade: "A",
    deliverabilityScore: 98,
    latencyMs: 19,
    spamScore: 0.4,
    spamThreshold: 5.0,
    aiPhishScore: 0.03,
    threatCategory: "clean_transactional",
    summary: {
      en: "Passed all 4 Guard layers; signed with 2048-bit RSA DKIM and handed off to isolated tx-otp KumoMTA pool.",
      id: "Lolos seluruh 4 lapis Guard; ditandatangani DKIM RSA 2048-bit dan diteruskan ke pool KumoMTA tx-otp terisolasi.",
    },
    layerChecks: [
      {
        layer: "L1",
        name: { en: "Trust Tier & GCRA Velocity", id: "Tingkat Trust & Kecepatan GCRA" },
        status: "pass",
        latencyMs: 2,
        detail: {
          en: "Workspace T2 verified · 14/250 req/min burst budget available",
          id: "Workspace T2 terverifikasi · kuota burst 14/250 req/menit tersedia",
        },
      },
      {
        layer: "L2",
        name: { en: "Hygiene & Auto-Suppression", id: "Higienitas & Supresi Otomatis" },
        status: "pass",
        latencyMs: 3,
        detail: {
          en: "MX valid (gmail-smtp-in.l.google.com) · not disposable or suppressed",
          id: "MX valid (gmail-smtp-in.l.google.com) · bukan domain sekali pakai/supresi",
        },
      },
      {
        layer: "L3",
        name: { en: "Rspamd MIME & URL Threat Floor", id: "Rspamd MIME & Lantai Ancaman URL" },
        status: "pass",
        latencyMs: 8,
        detail: {
          en: "HTML+text balanced · SPF/DKIM/DMARC aligned · spam score 0.4 / 5.0",
          id: "HTML+teks seimbang · alignment SPF/DKIM/DMARC lulus · skor spam 0.4 / 5.0",
        },
      },
      {
        layer: "L4",
        name: { en: "EN/ID AI Phishing Adjudicator", id: "Adjudikator AI Phishing EN/ID" },
        status: "pass",
        latencyMs: 6,
        detail: {
          en: "Intent=auth_otp · brand impersonation probability 0.03",
          id: "Niat=auth_otp · probabilitas peniruan merek 0.03",
        },
      },
    ],
    triggeredSymbols: [],
  },
  {
    id: "promo",
    label: { en: "Risky Marketing Blast", id: "Promo Berisiko Spam" },
    stream: "mkt-default",
    from: "Deals <promo@example.com>",
    to: "throwaway@mailinator.com",
    subject: "URGENT!!! FREE 90% DISCOUNT CLAIM NOW!!!",
    verdict: "quarantine",
    grade: "C",
    deliverabilityScore: 44,
    latencyMs: 34,
    spamScore: 6.8,
    spamThreshold: 5.0,
    aiPhishScore: 0.31,
    threatCategory: "aggressive_promo",
    summary: {
      en: "Held in Workspace Quarantine before touching shared broadcast IPs. Exact remediation steps returned instead of silent suspension.",
      id: "Ditahan di Karantina Workspace sebelum menyentuh IP siaran bersama. Langkah perbaikan eksplisit dikembalikan tanpa pemblokiran diam-diam.",
    },
    layerChecks: [
      {
        layer: "L1",
        name: { en: "Trust Tier & GCRA Velocity", id: "Tingkat Trust & Kecepatan GCRA" },
        status: "pass",
        latencyMs: 2,
        detail: {
          en: "Broadcast stream isolated from transactional pool",
          id: "Stream siaran terisolasi dari pool transaksional",
        },
      },
      {
        layer: "L2",
        name: { en: "Hygiene & Auto-Suppression", id: "Higienitas & Supresi Otomatis" },
        status: "warn",
        latencyMs: 5,
        detail: {
          en: "Disposable email domain detected (mailinator.com)",
          id: "Domain email sekali pakai terdeteksi (mailinator.com)",
        },
      },
      {
        layer: "L3",
        name: { en: "Rspamd MIME & URL Threat Floor", id: "Rspamd MIME & Lantai Ancaman URL" },
        status: "warn",
        latencyMs: 14,
        detail: {
          en: "URL shortener (bit.ly), ALL-CAPS urgency, missing plain-text & RFC 8058 header",
          id: "Pemendek URL (bit.ly), huruf kapital mendesak, tanpa teks polos & header RFC 8058",
        },
      },
      {
        layer: "L4",
        name: { en: "EN/ID AI Phishing Adjudicator", id: "Adjudikator AI Phishing EN/ID" },
        status: "pass",
        latencyMs: 13,
        detail: {
          en: "Promotional spam pattern (0.31) — routed to human/LLM quarantine review",
          id: "Pola spam promosi (0.31) — dialihkan ke peninjauan karantina",
        },
      },
    ],
    triggeredSymbols: [
      {
        code: "DEA_DISPOSABLE_RECIPIENT",
        layer: "L2",
        score: "+2.5",
        fix: {
          en: "Strip mailinator.com via Send-It Deep Verifier before launching broadcast.",
          id: "Hapus mailinator.com melalui Deep Verifier Send-It sebelum mengirim siaran.",
        },
      },
      {
        code: "URL_SHORTENER_IN_BODY",
        layer: "L3",
        score: "+2.8",
        fix: {
          en: "Replace bit.ly with your authenticated tracking domain (clicks.yourdomain.com).",
          id: "Ganti bit.ly dengan domain pelacakan terverifikasi milik Anda.",
        },
      },
      {
        code: "MISSING_RFC8058_UNSUB",
        layer: "L3",
        score: "+1.5",
        fix: {
          en: "Enable automatic List-Unsubscribe-Post headers on broadcast streams.",
          id: "Aktifkan header List-Unsubscribe-Post otomatis pada stream siaran.",
        },
      },
    ],
  },
  {
    id: "phish",
    label: { en: "ID Bank / APK Phishing", id: "Phishing Bank ID / APK" },
    stream: "tx-default",
    from: "CS BCA <alert@bca-verifikasi-tarif.xyz>",
    to: "nasabah@gmail.com",
    subject: "URGENT!!! Verifikasi Perubahan Tarif BCA",
    attachment: "cek_resi_paket.apk",
    verdict: "block",
    grade: "F",
    deliverabilityScore: 4,
    latencyMs: 28,
    spamScore: 15.2,
    spamThreshold: 5.0,
    aiPhishScore: 0.97,
    threatCategory: "id_bank_apk_phishing",
    summary: {
      en: "Hard-blocked by unbypassable Safety Floor (executable .apk attachment + Bahasa Indonesia bank impersonation >= 0.92). Egress IP reputation stayed untouched.",
      id: "Diblokir keras oleh Lantai Keamanan mutlak (lampiran .apk + peniruan bank Bahasa Indonesia >= 0.92). Reputasi IP egress tetap aman.",
    },
    layerChecks: [
      {
        layer: "L1",
        name: { en: "Trust Tier & GCRA Velocity", id: "Tingkat Trust & Kecepatan GCRA" },
        status: "warn",
        latencyMs: 2,
        detail: {
          en: "Sender domain bca-verifikasi-tarif.xyz is unverified on workspace",
          id: "Domain pengirim bca-verifikasi-tarif.xyz belum terverifikasi di workspace",
        },
      },
      {
        layer: "L2",
        name: { en: "Hygiene & Auto-Suppression", id: "Higienitas & Supresi Otomatis" },
        status: "pass",
        latencyMs: 3,
        detail: {
          en: "Recipient syntax valid; proceeding to content & threat inspection",
          id: "Sintaks penerima valid; lanjut ke inspeksi konten & ancaman",
        },
      },
      {
        layer: "L3",
        name: { en: "Rspamd MIME & URL Threat Floor", id: "Rspamd MIME & Lantai Ancaman URL" },
        status: "block",
        latencyMs: 11,
        detail: {
          en: "HARD FLOOR: Executable .apk attachment & lookalike TLD (.xyz)",
          id: "LANTAI KERAS: Lampiran eksekusi .apk & TLD tiruan (.xyz)",
        },
      },
      {
        layer: "L4",
        name: { en: "EN/ID AI Phishing Adjudicator", id: "Adjudikator AI Phishing EN/ID" },
        status: "block",
        latencyMs: 12,
        detail: {
          en: "HARD FLOOR: Indonesian banking lure ('Perubahan Tarif BCA') score 0.97",
          id: "LANTAI KERAS: Modus penipuan bank ID ('Perubahan Tarif BCA') skor 0.97",
        },
      },
    ],
    triggeredSymbols: [
      {
        code: "HARD_FLOOR_EXECUTABLE_APK",
        layer: "L3",
        score: "+9.0",
        fix: {
          en: "Executable binaries (.apk, .exe, .scr) are unconditionally blocked across all modes.",
          id: "Berkas eksekusi (.apk, .exe, .scr) diblokir tanpa pengecualian di semua mode.",
        },
      },
      {
        code: "AI_ID_BANK_IMPERSONATION",
        layer: "L4",
        score: "+6.2",
        fix: {
          en: "Credential-harvesting & Indonesian bank tariff scams trigger automatic Abuse Desk review.",
          id: "Modus pencurian kredensial & perubahan tarif bank memicu tinjauan Abuse Desk otomatis.",
        },
      },
    ],
  },
];

export const STREAM_TOPOLOGIES: StreamTopologyItem[] = [
  {
    id: "tx-otp",
    slug: "tx-otp",
    label: { en: "Zero-Retention OTP", id: "OTP Tanpa Simpan Isi" },
    queueClass: "Priority-0 · Latency SLA",
    ipPool: { en: "Dedicated Transactional Warm Pool", id: "Pool Hangat Transaksional Khusus" },
    retention: {
      en: "Zero-Body-Retention — HTML/text purged post-handoff, resend blocked (422)",
      id: "Zero-Body-Retention — isi HTML/teks dihapus pasca-kirim, resend ditolak (422)",
    },
    handoffTarget: "< 1.5s p95",
    failoverPath: {
      en: "KumoMTA Local Egress → Warm Standby Relay → AWS SES Failover",
      id: "KumoMTA Egress Lokal → Relay Siaga Hangat → Failover AWS SES",
    },
    safeguards: [
      { en: "2048-bit RSA DKIM signing per authenticated sending domain", id: "Tanda tangan DKIM RSA 2048-bit per domain pengirim terverifikasi" },
      { en: "Never shares queues, connections, or IP reputation with bulk campaigns", id: "Tidak pernah berbagi antrean, koneksi, atau reputasi IP dengan kampanye massal" },
      { en: "Open/click tracking disabled by default to protect auth links & speed", id: "Pelacakan buka/klik nonaktif secara bawaan demi keamanan & kecepatan tautan" },
    ],
  },
  {
    id: "tx-default",
    slug: "tx-default",
    label: { en: "Core Transactional", id: "Transaksional Inti" },
    queueClass: "Priority-1 · Receipts & Alerts",
    ipPool: { en: "Transactional Shared or Dedicated Pool", id: "Pool Transaksional Bersama atau Khusus" },
    retention: {
      en: "Metadata + searchable delivery timeline with 1-click Console resend",
      id: "Metadata + linimasa pengiriman dapat dicari dengan kirim ulang 1-klik",
    },
    handoffTarget: "< 1.5s p95",
    failoverPath: {
      en: "KumoMTA Per-MX Shaping → Overflow Burst Relay → SES Probation (T0)",
      id: "Shaping Per-MX KumoMTA → Relay Burst Overflow → Probasi SES (T0)",
    },
    safeguards: [
      { en: "Idempotency-Key deduplication prevents double-charging or duplicate invoices", id: "Deduplikasi Idempotency-Key mencegah pengiriman kuitansi ganda" },
      { en: "Native send_at scheduling and Virtual Sandbox Inbox capture for CI/CD", id: "Penjadwalan send_at bawaan dan tangkapan Sandbox Inbox untuk uji CI/CD" },
      { en: "Real-time HMAC-SHA256 webhooks on delivered, bounced, and complained events", id: "Webhook HMAC-SHA256 waktu nyata untuk event terkirim, bounce, dan komplain" },
    ],
  },
  {
    id: "mkt-broadcast",
    slug: "mkt-broadcast",
    label: { en: "Isolated Broadcast", id: "Siaran Terisolasi" },
    queueClass: "Priority-2 · Per-ISP Shaped",
    ipPool: { en: "Isolated Broadcast Pool / 30-Day Auto-Warmup IP", id: "Pool Siaran Terisolasi / IP Auto-Warmup 30 Hari" },
    retention: {
      en: "Campaign engagement telemetry + UU PDP consent & Auto-Sunset ledger",
      id: "Telemetri keterlibatan kampanye + buku besar izin UU PDP & Auto-Sunset",
    },
    handoffTarget: "ISP-paced",
    failoverPath: {
      en: "KumoMTA Lua Per-Domain Throttling (Gmail/Yahoo/MS) + 30d Warmup Ramp",
      id: "Throttling Lua Per-Domain KumoMTA (Gmail/Yahoo/MS) + Warmup 30 Hari",
    },
    safeguards: [
      { en: "Automatic RFC 8058 One-Click List-Unsubscribe + Hosted Preference Center", id: "Otomatis menyertakan RFC 8058 One-Click Unsubscribe + Preference Center" },
      { en: "CSV pre-send hygiene verification & automated cold-contact sunsetting", id: "Verifikasi higienitas CSV pra-kirim & Auto-Sunset kontak tidak aktif" },
      { en: "Automatic circuit breaker pauses stream before hitting 0.30% complaint ceiling", id: "Circuit breaker otomatis menjeda stream sebelum menyentuh batas komplain 0,30%" },
    ],
  },
];

export const LANDING_FAQS: FaqItem[] = [
  {
    id: "native-linux-mta",
    question: {
      en: "How does Send-It's Native Linux Hybrid MTA differ from a pure SES wrapper?",
      id: "Apa bedanya Native Linux Hybrid MTA Send-It dengan sekadar pembungkus AWS SES?",
    },
    answer: {
      en: "Send-It runs a native Linux delivery engine supporting KumoMTA (with Lua per-MX traffic shaping and 30-day automated IP warmup), Postfix/Sendmail, or Direct-MX alongside AWS SES probation and overflow failover. New T0 accounts are shielded on probation relays until they earn trust, while production and Scale+ workspaces route over dedicated warm IPs without noisy-neighbor spillover.",
      id: "Send-It menjalankan mesin pengiriman Linux native yang mendukung KumoMTA (dengan Lua per-MX shaping dan warmup IP otomatis 30 hari), Postfix/Sendmail, atau Direct-MX berdampingan dengan probasi dan failover AWS SES. Akun T0 baru dilindungi di relay probasi hingga mendapat reputasi, sedangkan workspace produksi dan Scale+ mengirim melalui IP hangat khusus tanpa efek noisy-neighbor.",
    },
  },
  {
    id: "guard-bypass",
    question: {
      en: "Can a workspace disable the 4-Layer Guard in monitor_only mode?",
      id: "Apakah workspace bisa menonaktifkan Guard 4-Lapis pada mode monitor_only?",
    },
    answer: {
      en: "Workspaces can tune spam thresholds or test rules in monitor_only mode, but the Hard Safety Floor is strictly unbypassable: executable malware attachments (.apk, .exe, .scr), active threat-intel URLs, extreme spam (>= 12.0), and high-confidence phishing (>= 0.92) are always blocked before touching egress IPs—protecting every tenant on the platform.",
      id: "Workspace dapat menyesuaikan ambang spam atau menguji aturan pada mode monitor_only, tetapi Lantai Keamanan Mutlak tidak dapat dilewati: lampiran malware eksekusi (.apk, .exe, .scr), URL ancaman aktif, spam ekstrem (>= 12.0), dan phishing keyakinan tinggi (>= 0.92) selalu diblokir sebelum menyentuh IP egress.",
    },
  },
  {
    id: "zero-retention",
    question: {
      en: "How does Zero-Body-Retention protect OTPs and regulated banking/fintech payloads?",
      id: "Bagaimana Zero-Body-Retention melindungi OTP dan payload fintech/perbankan teregulasi?",
    },
    answer: {
      en: "Streams configured with zero_body_retention (such as tx-otp) evaluate the payload in memory through the 4-Layer Guard, sign it with 2048-bit DKIM, hand it off to the MTA, and immediately discard HTML and plain-text bodies. Audit timelines retain only delivery metadata, and 1-click resend is intentionally blocked (HTTP 422) so secrets never linger in logs.",
      id: "Stream dengan zero_body_retention (seperti tx-otp) mengevaluasi payload di memori melalui Guard 4-Lapis, menandatanganinya dengan DKIM 2048-bit, meneruskannya ke MTA, lalu langsung membuang isi HTML dan teks polos. Linimasa audit hanya menyimpan metadata pengiriman dan kirim ulang 1-klik sengaja diblokir (HTTP 422).",
    },
  },
  {
    id: "indonesia-billing",
    question: {
      en: "How do Indonesian IDR payments, PMK 131/2024 PPN, and Coretax e-Faktur work?",
      id: "Bagaimana cara kerja pembayaran IDR, PPN PMK 131/2024, dan Coretax e-Faktur?",
    },
    answer: {
      en: "Indonesian workspaces can pay in IDR via Midtrans (Virtual Account & QRIS) or Xendit e-wallets, while international teams pay in USD via Stripe. Under PMK 131/2024, taxable Indonesian invoices apply 11% effective PPN (12% × 11/12 DPP Nilai Lain). PKP corporate customers enter their 16-digit NPWP in FinOps and export Coretax-ready e-Faktur CSV files self-serve.",
      id: "Workspace Indonesia dapat membayar dalam IDR melalui Midtrans (Virtual Account & QRIS) atau e-wallet Xendit, sementara tim global membayar dalam USD via Stripe. Sesuai PMK 131/2024, faktur kena pajak Indonesia menerapkan PPN efektif 11% (12% × 11/12 DPP Nilai Lain). Pelanggan PKP cukup mengisi NPWP 16-digit di FinOps untuk mengunduh CSV e-Faktur siap Coretax secara mandiri.",
    },
  },
  {
    id: "migration",
    question: {
      en: "Can we test everything safely before cutting over production traffic?",
      id: "Bisakah kami menguji semua alur dengan aman sebelum memindahkan trafik produksi?",
    },
    answer: {
      en: "Yes. Every Free workspace includes 3,000 emails/month, a Virtual Sandbox Inbox (catch-all testing for CI/CD OTP verification without sending to real recipients), pre-send Guard simulation via POST /v1/guard/check, and drop-in SMTP credentials on ports 587, 465, and 2525.",
      id: "Ya. Setiap workspace Free menyertakan 3.000 email/bulan, Kotak Masuk Sandbox Virtual (uji catch-all untuk verifikasi OTP CI/CD tanpa mengirim ke penerima asli), simulasi Guard pra-kirim melalui POST /v1/guard/check, serta kredensial SMTP standar pada port 587, 465, dan 2525.",
    },
  },
];
