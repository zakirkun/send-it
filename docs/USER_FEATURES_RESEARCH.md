# Deep Feature Research: User / Customer Console & Developer Experience — Send-It

**Status:** Implemented Across Waves 1–3 + Multi-Page `/console/*` (18 Dedicated Pages) + Hosted Mailboxes & 3-Pane Webmail (`/mail`)  
**Applies To:** Send-It Customer Console (`/console/*`), Hosted Webmail (`/mail/*`), Preference Center (`/preferences/*`), Public REST & SMTP APIs  
**Companion Internal Ops Doc:** [`docs/ADMIN_PANEL_RESEARCH.md`](./ADMIN_PANEL_RESEARCH.md)  
**Target Benchmarks:** Resend, Postmark, Mailtrap, Brevo, Twilio SendGrid, Loops  
**Target Personas:** Backend/Full-Stack Developers, Product Engineers, Growth Marketers, Agencies/OEMs, Indonesian PKP Finance Teams  

---

## 1. Executive Summary & Industry Benchmark

Winning customers in the modern Email Service Provider (ESP) market requires combining **Resend's developer ergonomics**, **Postmark's transactional stream isolation and 45-day observability**, **Mailtrap's safe catch-all testing sandbox**, and **Brevo's unified marketing + transactional accessibility**—all differentiated by Send-It's **4-Layer Anti-Fraud Guard**, **Native Linux KumoMTA reliability**, and **Indonesia/SEA (IDR + UU PDP + Coretax PKP) native support**.

### Competitive Benchmark: Customer Console & DX

| Capability | Resend | Postmark | Mailtrap | Brevo | **Send-It Target Standard** |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Developer Experience (DX)** | React Email, clean UI, native `scheduled_at` & Idempotency | Battle-tested REST/SMTP, rock-solid streams | Catch-all Sandbox → 1-click Prod switch + MCP AI tools | Unified marketing + API | **Multi-language live SDK generator, `send_at`, Idempotency, Catch-All Sandbox, Template Studio** |
| **Safe Email Testing** | Test mode addresses | Sandbox token | **Best-in-class Virtual Inbox** (HTML/CSS/Spam check) | Test lists only | **Built-in Virtual Sandbox Inbox** with Desktop/Mobile preview, 102KB Gmail clip check & Guard score |
| **Template Management** | React Email external code | Hosted templates + layouts | Basic hosted templates | Drag-and-drop visual editor | **Versioned Template Studio** (Draft/Published `v1/v2`, `{{variables}}` JSON preview, `id`/`en` localization, rollback) |
| **Traffic Isolation** | API key scoped | **Message Streams** (TX vs. Broadcast) | Sending streams | Separate SMTP/Campaigns | **Explicit Message Streams** with independent tracking, suppression, webhooks, and rate caps |
| **Observability & Logs** | 30-day activity logs | **45-day full-body logs** & deep bounce classification | 30-day logs + mailbox analytics | Standard event logs | **45-day Message Lifecycle Timeline** (respecting Zero-Body-Retention OTPs) + 1-click Resend |
| **Audience & Compliance** | Basic audiences | Basic suppressions | Basic contacts | Full CRM + Preferences | **Contact 360°, Engagement Scoring, Auto-Sunset, Hosted Preference Center, UU PDP Consent Ledger** |
| **Team & Self-Serve Billing** | Org roles + USD Stripe | Account roles + USD | Team roles + USD | Multi-user + EUR/USD | **Workspace RBAC (`Owner`→`Read-Only`), TOTP MFA, IDR/USD Forecast, Hard Spend Caps, PKP NPWP e-Faktur** |

---

## 2. Current Send-It Customer Console Implementation Status (Synced with Codebase)

All 3 customer waves plus multi-page App Router navigation (`5618a68`), Daylight Editorial marketing split (`0e3bf0a`), Hosted Mailboxes & 3-Pane Webmail (`7caf483`), and Guard Safety Enforcement (`b17a987`) are live across `apps/web/src/app/console/`, `apps/web/src/app/mail/`, and `services/go/internal/modules/`:

| Feature Area | Current Status in Repo | Live Surface / Route |
| :--- | :--- | :--- |
| **Email Send (`POST /v1/emails`, `/batch`), Idempotency, `send_at` Scheduling, GCRA Rate Limits & Templates** | **Live (Backend + UI)** | `/console`, `/console/streams` |
| **4-Layer Send-It Guard Simulator, Unbypassable Hard Safety Floor, Quarantine & Suppressions** | **Live (Backend + UI)** | `/console/guard` |
| **Hosted Custom-Domain Mailboxes, Aliases, Dovecot/Postfix Export & 3-Pane Webmail Client** | **Live (Backend + UI)** | `/console/mailboxes`, `/mail`, `/mail/[folder]` |
| **Domain Onboarding Wizard (2048-bit DKIM `s1`+`s2`, SPF/DMARC/MX)** | **Live (Backend + UI)** | `/console/domains` |
| **Audiences, CSV Hygiene Shield, Broadcasts, A/B, Segments, Contact 360° & Auto-Sunset** | **Live (Backend + UI)** | `/console/contacts`, `/console/broadcasts` |
| **Hosted Preference Center (`/preferences/[token]`) & RFC 8058 One-Click Unsubscribe** | **Live (Backend + UI)** | `/preferences/[token]` |
| **Versioned Template Studio (`en`/`id`/`ms`), Visual Block Builder & AI Send-Time Optimization** | **Live (Backend + UI)** | `/console/templates`, `/console/visual-builder` |
| **Virtual Email Testing Sandbox / Catch-All Inbox (102KB Gmail Clip + Guard Score)** | **Live (Backend + UI)** | `/console/sandbox-inbox` |
| **Customer Account Auth, TOTP MFA, Guided 4-Step Onboarding & Workspace Team RBAC** | **Live (Backend + UI)** | `/console`, `/console/team`, `GET /v1/user/auth/me` |
| **Dedicated IPs, 30-Day Warmup, RBL, DMARC RUA, Deliverability Health Coach & Proactive Alerts** | **Live (Backend + UI)** | `/console/deliverability`, `/console/coach` |
| **45-Day Rich Activity Timeline, 1-Click Resend, Scoped API Keys & Signed Webhooks** | **Live (Backend + UI)** | `/console`, `/console/webhooks` |
| **Self-Serve Billing Forecast, Hard Spend Caps, 16-Digit PKP NPWP & Coretax e-Faktur** | **Live (Backend + UI)** | `/console/billing`, `/console/finops` |
| **Agency Sub-Accounts, Inbound MIME Parser, SSO/SAML, BYOIP, SIEM Export & MCP Manifest** | **Live (Backend + UI)** | `/console/agency`, `/console/enterprise` |

---

## 3. Complete 16-Module User / Customer Console Taxonomy

Structured across **6 Customer Experience Pillars** spanning Developers, Marketers, Agencies, and Enterprise Security/Finance buyers:

```mermaid
flowchart LR
    subgraph U1["1. Identity & Team"]
        F1["Auth, MFA & Guided Onboarding"]
        F2["Workspace Team RBAC & Switcher"]
    end
    subgraph U2["2. Developer Core & DX"]
        F3["Virtual Testing Sandbox Inbox"]
        F4["Interactive SDK & Webhook Tester"]
        F5["Message Streams & Scheduled Send"]
        F6["Rich Activity Timeline & Resend"]
    end
    subgraph U3["3. Template Engineering"]
        F7["Versioned Template Studio"]
        F8["i18n Localization & Brand Kit"]
    end
    subgraph U4["4. Marketing & Subscribers"]
        F9["Hosted Preference Center"]
        F10["Contact 360, Scoring & Auto-Sunset"]
        F11["Visual Block Builder & AI STO"]
    end
    subgraph U5["5. Deliverability & Alerts"]
        F12["Deliverability Health Coach (0-100)"]
        F13["Pre-Send Guard & Spam Highlighter"]
        F14["Slack / Discord / Webhook Alerts"]
    end
    subgraph U6["6. Self-Serve FinOps & Legal"]
        F15["Billing Forecast, Caps & NPWP"]
        F16["Compliance Center & SIEM Export"]
    end
```

---

### Pillar 1 — Identity, Onboarding & Workspace Team Governance

#### Module 1: Customer Auth, MFA & Guided 4-Step Onboarding Checklist *(P0 New)*
- **Real Customer Portal Auth:** Self-serve Registration, Password Login (`PBKDF2-HMAC-SHA256`), Optional TOTP MFA, Password Reset, and Session Management—eliminating manual raw API-key copy-pasting to use the web console.
- **Interactive First-Email Onboarding Checklist:** Persistent progress bar until complete:
  1. *Create Workspace & Choose Region (`Jakarta UU PDP` / `Singapore` / `Frankfurt GDPR`)*
  2. *Send a Safe Test Email to your Virtual Sandbox Inbox (0 DNS needed)*
  3. *Add & Verify Your Sending Domain (SPF + 2048-bit DKIM + DMARC)*
  4. *Generate a Production Scoped API Key & Send First Live Email*

#### Module 2: Workspace Team Management & Customer RBAC *(P0 New)*
- **Role-Based Team Collaboration:** Invite teammates via email with pre-built workspace roles:
  - `Owner` (full control including billing, SSO, workspace deletion)
  - `Admin` (domains, keys, streams, team invites)
  - `Developer` (API keys, sandbox, templates, webhooks, logs — no billing/export PII)
  - `Marketer` (audiences, templates, broadcasts, preference center — no API keys/DNS)
  - `Billing` (plans, IDR/USD payment methods, NPWP, Coretax e-Faktur invoices)
  - `Read-Only` (logs, analytics, deliverability dashboards)
- **Workspace & Environment Switcher:** Instantly switch between `Production`, `Staging`, and Agency Client Sub-Accounts from the top navigation bar without re-logging in.

---

### Pillar 2 — Developer Experience (DX), Sandbox & Sending Core

#### Module 3: Virtual Email Testing Sandbox / Catch-All Inbox *(P0 Killer DX Feature)*
- **Zero-Risk Dev/Staging Testing:** Send via `POST /v1/emails` with `sandbox: true` (or using a `sk_sandbox_*` API key / sandbox SMTP credentials). Messages are intercepted safely and **never touch real recipients or affect sender reputation**.
- **Rich Sandbox Inspector UI:**
  - **Rendered HTML Preview** with Desktop (600px), Mobile (375px), and Plain-Text tabs.
  - **Raw RFC 5322 Headers & MIME Inspector** (`DKIM-Signature`, `List-Unsubscribe`, custom headers).
  - **Automated QA Checks:** HTML byte size vs. **Gmail 102KB clipping warning**, extracted link inventory (flags broken/HTTP/shortener URLs), attachment metadata, and live **Send-It Guard Score** (`Grade A–F`).
  - **Automated CI/CD Assertion API:** `GET /v1/sandbox/messages?to=test@example.com` lets Playwright/Cypress/Go integration tests assert OTP codes and magic links automatically!

#### Module 4: Interactive Developer Quickstart, SDK Generator & Webhook Debugger *(New)*
- **Live Multi-Language Code Generator:** Generates copy-pasteable snippets for `cURL`, `TypeScript (@send-it/sdk)`, `Go`, `Python`, `PHP/Laravel`, and `SMTP (Nodemailer)` dynamically pre-filled with the user's selected stream, verified From domain, and active template variables.
- **Interactive Webhook Event Simulator & HMAC Verifier:** Lets developers fire synthetic `email.delivered`, `email.bounced`, `email.complained`, or `guard.blocked` events directly at their webhook URL and verify their `X-SendIt-Signature` HMAC-SHA256 verification code live.

#### Module 5: Message Streams Isolation & Native Scheduled Sending (`send_at`) *(P0 New)*
- **Explicit Message Streams (Postmark Pattern):** Create isolated streams (e.g., `tx-otp`, `tx-billing`, `mkt-newsletter`, `mkt-product`) where each stream independently configures:
  - Stream Type (`transactional` vs. `broadcast`)
  - Open/Click tracking toggles (e.g., disable tracking on OTP streams for privacy & speed)
  - Zero-Body-Retention enforcement (for sensitive OTPs / password resets)
  - Dedicated suppression scope (unsubscribing from `mkt-newsletter` never suppresses `tx-billing` receipts!)
- **Native Scheduled Sending (`send_at`):** Pass `send_at: "2026-12-20T09:00:00+07:00"` in `POST /v1/emails` to schedule up to 72 hours ahead, view scheduled queue (`GET /v1/emails/scheduled`), and cancel before dispatch (`DELETE /v1/emails/scheduled/{id}`).

#### Module 6: 45-Day Rich Activity Timeline & 1-Click Resend *(Upgrade Existing Logs)*
- **Deep Search & Filters:** Search by `Message-ID`, recipient email, stream, template ID, status (`queued`/`delivered`/`bounced`/`quarantined`/`scheduled`), or date range.
- **Per-Message Lifecycle Drawer:**
  - Step-by-step chronological timeline: `Accepted → Guard Evaluated (L1–L4 score & latency) → DKIM Signed → Queued on Stream → MTA Delivered (250 OK) / Bounced (550 5.1.1) → Opened / Clicked`.
  - Rendered HTML/Text preview (automatically redacted with *"Protected by Zero-Body-Retention"* badge for OTPs).
  - **1-Click Resend** for failed/bounced messages once a customer corrects their mailbox or DNS.

---

### Pillar 3 — Template Studio & Content Engineering

#### Module 7: Versioned Email Template Studio *(P0 New)*
- **Code-First + Live Preview Editor:** Split-screen HTML & Plain-Text editor with Handlebars/Go-style variable substitution (`{{first_name}}`, `{{otp_code}}`, `{{invoice_total}}`).
- **Live JSON Mock Payload Sandbox:** Type sample JSON variables and watch both Desktop & Mobile previews update live, complete with **Gmail 102KB clipping gauge** and **1-click Send-It Guard Spam Pre-Check**.
- **Git-Style Versioning & Safe Rollback:**
  - Separate **Draft** vs. **Published** states (`v1`, `v2`, `v3`) with changelog notes so editing a draft never breaks live production OTPs.
  - Visual version history with **1-click Rollback** to any previous published version.
- **Direct API Integration:** Call `POST /v1/emails` with `{ "template_id": "tpl_otp_login", "locale": "id", "variables": { "name": "Budi", "code": "492810" } }` (and optional `"template_version": 2`).

#### Module 8: Multi-Locale Localization (`id`, `en`, `ms`, RTL) & Brand Kit *(New)*
- **Per-Template Locale Variants:** Attach localized subjects, HTML, and text bodies (`id` Bahasa Indonesia, `en` English, `ms` Malay, `ar` RTL) under a single `template_id` with automatic fallback to the default locale when a requested locale is missing.
- **Shared Brand Kit:** Workspace-level logo URL, primary brand hex color, physical business address (required for CAN-SPAM / UU PDP), and support footer auto-injected via `{{brand.*}}` tokens.

---

### Pillar 4 — Marketing, Audiences & Subscriber Trust

#### Module 9: Hosted Branded Preference Center & Unsubscribe Page *(New)*
- **Zero-Login Tokenized Preference Page (`/preferences/[token]`):** Signed with HMAC-SHA256 so subscribers click once from any email footer to manage preferences without creating an account:
  - Toggle individual **Topics / Streams** (e.g., *Product Releases*, *Weekly Digest*, *Promotions & Flash Sales*).
  - Select **Frequency Preference** (`All`, `Weekly Digest`, `Pause for 30 Days`).
  - Full **One-Click Global Unsubscribe** (RFC 8058 compliant) that writes an immutable proof record directly into the workspace's **UU PDP / GDPR Consent Ledger**.
- **Self-Serve Customization:** Users customize logo, accent color, bilingual (`ID`/`EN`) copy, and available topics from the Console.

#### Module 10: Contact 360° Timeline, Engagement Scoring & Automated Sunset Policy *(New)*
- **Contact 360° Drawer:** Click any subscriber to view all attributes, verified opt-in source/IP/timestamp, list memberships, recent emails received/opened/clicked, and preference history.
- **Dynamic Engagement Scoring (`0–100`):** Categorizes every contact into `VIP (80–100)`, `Engaged (50–79)`, `Slipping (20–49)`, or `Cold (0–19)` based on recency of opens/clicks vs. sends.
- **Automated Sunset Policy:** 1-click toggle to automatically suppress or move contacts with **0 opens/clicks across the last 90 or 180 days (and ≥ 5 sends)** into a re-engagement/sunset segment—keeping Gmail/Yahoo spam rates well under `0.30%`.

#### Module 11: Visual Block Email Builder & AI Send-Time Optimization (STO) *(Upgrade Broadcasts)*
- **Modular Visual Block Composer:** Add/reorder pre-tested responsive blocks (`Header`, `Hero`, `Text`, `CTA Button`, `Divider`, `Invoice Summary`, `Compliance Footer`) that compile to Outlook/Gmail-safe table HTML—usable by non-technical marketers alongside raw HTML mode.
- **AI Send-Time Optimization (STO):** Optional broadcast toggle that distributes sends across a 24-hour window matched to each recipient's historical peak open hour (with timezone awareness for `WIB`/`WITA`/`WIT` and global zones).

---

### Pillar 5 — Deliverability Coach, Guard & Proactive Alerting

#### Module 12: Deliverability Health Coach (`0–100` Actionable Fix-It Advisor) *(New)*
- Computes a live **0–100 Workspace Deliverability Score** combining Domain Auth (SPF/DKIM/DMARC/MX), Bounce Rate (`< 2%`), Spam Complaint Rate (`< 0.1%` ideal / `< 0.3%` hard ceiling), RBL Cleanliness, and Suppression Hygiene.
- Outputs prioritized, plain-language (`EN` + `ID`) action cards with direct fix links (e.g., *"Upgrade DMARC on `acme.co.id` from `p=none` to `p=quarantine` (+12 pts)"* or *"Enable Auto-Sunset for 310 cold contacts (+8 pts)"*).

#### Module 13: Pre-Send Guard Simulator & Spam-Word Highlighter *(Upgrade GuardOpsTab)*
- Enhances `POST /v1/guard/check` UI with inline **highlighted trigger spans** (exact spammy subject phrases, URL shorteners, risky `.apk`/`.exe` attachment warnings, missing plain-text fallback) so marketers fix issues before hitting Send.

#### Module 14: Proactive Workspace Alert Rules (Slack / Discord / Telegram / Webhook / Email) *(New)*
- Self-service alert policies managed inside the customer Console:
  - `bounce_rate_spike` (e.g., hard bounce `> 3%` over 1h)
  - `complaint_rate_warning` (e.g., FBL complaint `> 0.15%`, alerting *before* Google's `0.30%` cliff!)
  - `domain_dns_drift` (DKIM or SPF record accidentally deleted by ops)
  - `webhook_failure_streak` (customer webhook endpoint returning 5xx repeatedly)
  - `quota_threshold` (monthly plan usage hits `80%` or `100%`)
  - `trust_circuit_breaker` (immediate notification if Guard freezes the workspace)
- Supports **Test Alert** dispatch and alert history log.

---

### Pillar 6 — Self-Service FinOps, Compliance & Enterprise Controls

#### Module 15: Self-Service Billing Portal, Usage Forecast, Spend Caps & PKP NPWP Profile *(Upgrade Billing)*
- **Real-Time Usage Forecast:** Projects end-of-month email volume and estimated overage cost in **IDR** (with PMK 131/2024 `11%` effective PPN breakdown) or **USD**.
- **Hard Monthly Spend Cap:** Lets startups cap overage spend (e.g., max `Rp 500,000` overage/month) with automatic alerts at 80% so runaway loops never cause surprise bills.
- **Indonesian PKP Tax Profile:** Self-serve form for 16-digit **NPWP / NIK**, legal PT/CV name, and tax address—auto-populating Coretax e-Faktur invoices every month.

#### Module 16: Customer Compliance Center & SIEM Audit Export *(Upgrade EnterpriseTab)*
- Unified self-service hub for **UU PDP / GDPR Consent Ledger**, **One-Click DSAR Export & Erasure** (with downloadable SHA-256 Certificate of Erasure), **SAML 2.0 / OIDC SSO + SCIM**, **Data Residency pinning (`ap-southeast-3` Jakarta / `eu-central-1`)**, and **Workspace Audit Log CSV/JSON SIEM Export**.

---

## 4. End-to-End Customer Developer & Marketer Journey

```mermaid
flowchart TD
    SIGNUP(["1. Self-Serve Register / Login + TOTP MFA"]) --> ONBOARD["2. Guided 4-Step Onboarding Checklist"]
    ONBOARD --> SANDBOX["3. Test Safely in Virtual Sandbox Inbox\n(Desktop/Mobile Preview + 102KB Check + Guard Score)"]
    SANDBOX --> TEMPLATE["4. Author & Publish Versioned Template\n({{variables}} + EN/ID Localization)"]
    TEMPLATE --> DOMAIN["5. Onboard Sending Domain (DKIM/SPF/DMARC)\n+ Admin T0->T1 Approval"]
    DOMAIN --> STREAM{"6. Send via Isolated Message Stream"}
    STREAM -->|"Transactional (tx-otp)"| TX["Zero-Body-Retention + Fast Path\n+ Optional send_at Scheduling"]
    STREAM -->|"Broadcast (mkt-promo)"| MKT["Visual/Template Campaign + AI STO\n+ Auto-Sunset + Preference Center"]
    TX --> TIMELINE["7. 45-Day Activity Timeline + 1-Click Resend\n+ Proactive Slack/Discord Alerts + Health Coach"]
    MKT --> TIMELINE
```

---

## 5. Recommended Phased Implementation Roadmap (Customer Console)

### User Wave 1 — Core DX, Auth, Virtual Sandbox, Templates & Streams (**Implemented**)
*Transforms Send-It from a raw API testbench into a true Resend + Postmark + Mailtrap class developer & team console.*
1. **[Done] Customer Auth (Register/Login/TOTP MFA), Guided 4-Step Onboarding Checklist & Workspace Team RBAC** (`internal/userdx`, `TeamOnboardingTab.tsx`, `/v1/user/auth/*`, `/v1/user/onboarding`, `/v1/user/team*`: PBKDF2 + RFC 6238 TOTP MFA, signed `usrsess_*` tokens accepted across all customer APIs, 6 workspace roles `owner`→`readonly`).
2. **[Done] Virtual Email Testing Sandbox / Catch-All Inbox** (`SandboxInboxTab.tsx`, `/v1/sandbox/messages*`, `options.sandbox: true`: safe dev/staging capture, Desktop/Mobile HTML preview, raw source, extracted links, Gmail 102KB clip check, Guard score, and CI/CD query API).
3. **[Done] Versioned Email Template Studio with Localization (`id`/`en`/`ms`)** (`TemplatesTab.tsx`, `/v1/template-studio/*`: Draft/Published semantic versions, `{{variables}}` live JSON preview, 1-click rollback, and native `POST /v1/emails` rendering via `template_id` + `locale` + `variables`).
4. **[Done] Message Streams Isolation, Native Scheduled Send (`send_at`) & Rich Activity Timeline + 1-Click Resend** (`StreamsActivityTab.tsx`, `/v1/streams`, `/v1/emails/scheduled*`, `/v1/messages/{id}*`: stream-enforced Zero-Body-Retention on `tx-otp`, 72h future scheduling with cancel/dispatch-now, per-message Guard+MTA event timeline & 1-click Resend).

### User Wave 2 — Subscriber Trust, Engagement, Alerts & Deliverability Coach (**Implemented**)
*Drives customer retention, protects shared IP reputation, and prevents silent delivery failures.*
5. **[Done] Hosted Branded Preference Center & Unsubscribe Page** (`apps/web/src/app/preferences/[token]/page.tsx`, `/v1/preferences/*`: zero-login HMAC-SHA256 signed links, bilingual EN/ID topic toggles, Weekly Digest & 30-day pause, RFC 8058 global opt-out synced straight to UU PDP Consent Ledger & Suppression store).
6. **[Done] Contact 360° Timeline, Engagement Scoring (`0–100`) & Automated Sunset Policy** (`EngagementPrefsTab.tsx`, `/v1/engagement/*`: VIP/Engaged/Slipping/Cold tiers, live event scoring, 1-click Auto-Sunset sweep suppressing dormant Cold contacts).
7. **[Done] Workspace Proactive Alert Rules** (`CoachAlertsSdkTab.tsx`, `/v1/alerts*`: Slack/Discord/Telegram/Webhook/Email rules for bounce spikes, 0.15% complaint warnings, DNS drift, and quota exhaustion + live Test Alert dispatch).
8. **[Done] Deliverability Health Coach (`0–100` Fix-It Advisor) & Live Multi-Language SDK Code Generator** (`GET /v1/deliverability/coach`, `CoachAlertsSdkTab.tsx`: composite 0–100 score + bilingual EN/ID fix cards + live `cURL`/`TypeScript`/`Go`/`Python`/`PHP`/`SMTP` generator).

### User Wave 3 — Power Marketers, Self-Serve FinOps & AI Agent Readiness (**Implemented**)
*Completes full Brevo/SendGrid/Mailtrap commercial readiness.*
9. **[Done] Visual Block Email Builder & AI Send-Time Optimization (STO)** (`internal/userwave3`, `VisualBuilderStoTab.tsx`, `/v1/builder/compile`, `/v1/builder/save-template`, `/v1/sto/plan`: drag-free visual block editor with Outlook/Gmail-safe table HTML compiler, Gmail 102KB clip check, Desktop/Mobile preview, 1-click Save to Template Studio & Send to Sandbox, plus 24h WIB/WITA/UTC individualized AI STO slots & expected open-rate lift).
10. **[Done] Self-Service Billing Forecast, Hard Monthly Spend Caps, PKP NPWP Profile & Invoice History** (`FinOpsSiemMcpTab.tsx`, `/v1/billing/self-serve`, `/v1/billing/tax-profile`, `/v1/billing/spend-cap`, `/v1/billing/self-serve/efaktur`: real-time end-of-month usage & IDR/USD projection with PMK 131/2024 11% effective PPN, configurable hard monthly spend cap & overage kill-switch, validated 15/16-digit Indonesian PKP NPWP/NIK profile, and self-serve Coretax e-Faktur CSV export).
11. **[Done] SIEM Audit Log Export (CSV/NDJSON/CEF) & MCP / AI-Agent Tooling Manifest** (`FinOpsSiemMcpTab.tsx`, `/v1/enterprise/audit-logs/export`, `/v1/developer/mcp-manifest`: SOC-ready `CSV`, `NDJSON`, and ArcSight `CEF` audit log downloads plus machine-readable MCP JSON tool manifest & IDE config for Cursor / Claude / Antigravity AI agents).
