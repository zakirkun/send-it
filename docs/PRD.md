# Product Requirements Document (PRD) — Send-It

**Product Name:** Send-It  
**Document Version:** 2.0 (Synced with Current Implementation)  
**Target Market:** Indonesia / Southeast Asia & Global  
**Product Category:** Full-Stack Email Delivery, Hosted Custom-Domain Mailboxes & Webmail SaaS with Native Unbypassable Anti-Fraud, Spam Checker, and Deliverability Guard  
**Delivery Model:** Native Linux Hybrid MTA (`KumoMTA` / `Postfix` / `Direct-MX` + AWS SES Warmup/Overflow/Failover) + Maildir++/Dovecot IMAP/POP3  

---

## 1. Executive Summary & Product Vision

**Send-It** is a next-generation Email Infrastructure & Engagement SaaS that unifies **ultra-fast transactional email delivery** (OTPs, receipts, password resets) and **scalable marketing/broadcast campaigns** (newsletters, audiences, automation) under a single **Trust-First Guard Architecture**.

### The Core Problem
Modern businesses and developers face three compounding pain points with existing Email Service Providers (ESPs):
1. **Fragile Deliverability & Sudden Bans:** Legacy shared-IP ESPs suffer from "noisy neighbors" (spammers/phishers ruining IP reputation), while strict providers suspend legitimate accounts abruptly without transparent diagnostics when a sudden bounce or compromised API key occurs.
2. **Fragmented Tooling:** Teams stitch together 4–5 separate vendors: an SMTP/API relay (SES/SendGrid), a marketing tool (Brevo/Mailtarget), an email verification API (ZeroBounce/NeverBounce), a spam tester (Mail-Tester/GlockApps), and a DMARC monitor.
3. **2024–2026 Bulk Sender Compliance & Local Friction:** Google, Yahoo, and Microsoft now strictly enforce SPF+DKIM+DMARC alignment, `<0.3%` spam complaint rates, and RFC 8058 one-click unsubscribe. Meanwhile, Indonesian and Southeast Asian companies struggle with USD-only billing, lack of QRIS/Virtual Account payments, high USD exchange volatility, and Indonesia **UU PDP (Law No. 27/2022)** compliance gaps.

### The Vision
> **Make inbox placement predictable, automatic, and fraud-proof.** Every email sent through Send-It passes through a real-time **4-Layer Guard Pipeline** (Identity/Anti-Fraud, Recipient Hygiene, Pre-Send Spam/Auth Audit, and AI Phishing Detection) *before* touching an outbound IP—protecting both the customer's sender reputation and Send-It's shared/dedicated IP pools.

---

## 2. Target Personas & Jobs-to-be-Done (JTBD)

| Persona | Profile | Primary Goals | Key Pain Points |
| :--- | :--- | :--- | :--- |
| **1. Backend / Product Engineer** | SaaS startup, fintech, or e-commerce developer (Go, Node, Python, PHP, Laravel) | Send OTPs & transactional receipts via REST API or SMTP in <2s with reliable webhooks & SDKs | Cryptic SMTP bounce codes, slow delivery during traffic spikes, painful AWS SES boilerplate |
| **2. Growth / Lifecycle Marketer** | E-commerce, edtech, or digital agency marketer | Build segmented audiences, run A/B-tested broadcast campaigns, track clicks/conversions | Emails landing in Spam/Promotions, manual list cleaning, complex unsubscribe/UU PDP rules |
| **3. Security / Fraud & Trust Lead** | Fintech, marketplace, or SaaS security engineer | Prevent leaked API keys from sending phishing blasts; monitor brand spoofing & DMARC health | Compromised credentials destroying domain reputation overnight before anyone notices |
| **4. Agency / Multi-Brand Operator** | Digital agency or SaaS platform managing 10–500 client domains | Isolate client reputations via sub-accounts, custom domains, and per-client quota limits | One sloppy client getting the entire agency account suspended |
| **5. Founder / Finance Ops (ID/SEA & Global)** | Startup CTO or Finance Manager | Predictable IDR/USD pricing with QRIS, VA, or Stripe + proper PPN tax invoices (e-Faktur) | Corporate credit card requirements, unpredictable overage bills, FX fees |

---

## 3. Product Pillars & Functional Requirements

Send-It is organized into **7 Core Product Pillars**. Requirements are prioritized using MoSCoW (`P0 = MVP Launch`, `P1 = Growth/V1.5`, `P2 = Scale/V2`).

---

### Pillar 1: Dual-Stream Email Delivery (REST API & SMTP Relay)

Send-It enforces **architectural isolation** between **Transactional** and **Broadcast/Marketing** traffic via distinct `Message Streams`, dedicated queue priorities, and completely separated IP pools.

#### 1.1 Transactional Email API & SMTP (`P0`)
- **REST Send API (`POST /v1/emails` & `POST /v1/emails/batch`):**
  - Supports HTML, plain-text, attachments (up to 25 MB base64 or pre-uploaded S3 reference), inline CID images, custom headers, Reply-To, CC/BCC, tags/metadata, and scheduled sending (`scheduled_at` up to 72 hours).
  - Supports `Idempotency-Key` header (24h window) to prevent duplicate OTPs/invoices on client retries.
  - Batch endpoint accepts up to 1,000 personalized recipients per request.
- **High-Throughput SMTP Relay (`smtp.send-it.io`):**
  - Ports `587` (STARTTLS mandatory), `465` (Implicit TLS), and `2525` (alternative cloud-friendly STARTTLS).
  - TLS 1.2+ / TLS 1.3 enforced; plaintext auth rejected.
  - Per-tenant/per-stream SMTP credentials (`username` / scoped API key) with optional IP allowlisting.
  - Supports custom X-Headers (`X-SendIt-Stream`, `X-SendIt-Tags`, `X-SendIt-Metadata`, `X-SendIt-Guard-Mode`).
- **Delivery Latency SLA:**
  - Transactional p95 ingestion-to-ISP-handoff `< 1.5 seconds` (excluding intentional greylisting retries).

#### 1.2 Hybrid MTA & IP Pool Routing (`P0` / `P1`)
- **Stream-Based Pool Separation (`P0`):**
  - `pool_tx_shared_warm` (Transactional shared pool — highest reputation).
  - `pool_mkt_shared_warm` (Broadcast shared pool — isolated from transactional).
  - `pool_probation_ses` (AWS SES / Probation relay for T0/T1 untrusted tenants & IP-warmup overflow).
- **Dedicated IPs & Automated IP Warmup (`P1`):**
  - Self-serve Dedicated IP provisioning on Scale+ plans.
  - Built-in 30-day automated warmup scheduler that ramps daily volume per ISP (Gmail, Microsoft, Yahoo, Corporate MX) and automatically spills excess volume to shared warm pool or SES overflow so customer traffic is never dropped during warmup.
- **Automatic ISP Failover (`P0`):**
  - If a KumoMTA IP encounters sustained ISP deferral (`421`/`451` throttling) or an RBL hit, traffic dynamically reroutes to healthy pool IPs or AWS SES failover relay within 60 seconds.

#### 1.3 Domain Authentication & DNS Management (`P0`)
- Guided one-click DNS verification wizard (including Cloudflare / GoDaddy / Route53 auto-connect in `P1`):
  - **DKIM:** Automatic 2048-bit RSA keypair generation (`s1._domainkey`, `s2._domainkey` for zero-downtime key rotation); Ed25519 dual-signing option (`P1`).
  - **SPF / Custom Return-Path:** Custom bounce domain (`bounces.yourdomain.com`) for strict SPF alignment.
  - **DMARC:** Automated DNS check + DMARC record generator (`p=none` -> `p=quarantine` -> `p=reject`) + RUA aggregate XML report ingestion dashboard (`P1`).
  - **Custom Tracking Domain:** CNAME setup (`track.yourdomain.com`) with automated Let's Encrypt TLS certificates so open/click links align with the sender's root domain (critical to avoid spam filters flagging shared ESP redirect domains).
  - **BIMI & MTA-STS Readiness Audit (`P1`):** Validates SVG Tiny-PS logo, VMC certificate, and MTA-STS policy file.

---

### Pillar 2: Send-It Guard (4-Layer Anti-Fraud, Spam Checker & Hygiene Engine)

This is Send-It's **signature competitive moat**. Every outbound email (and standalone Guard API requests) passes through up to four configurable security & deliverability layers.

#### 2.1 Layer 1 — Outbound Anti-Fraud & Abuse Guard (`P0`)
- **Dynamic Tenant Trust Score (0–100) & 5 Trust Tiers (`T0`–`T4`):**
  - Continuously computed from account age, verification status (email/phone/payment/KYB), rolling bounce rate, spam complaint rate, Guard block history, and sending consistency.
  - Controls hourly/daily velocity caps, egress pool assignment, and Guard inspection strictness.
- **Velocity & Anomaly Circuit Breakers:**
  - Real-time sliding-window rate monitors per Tenant, API Key, Domain, and Template.
  - **Compromised Key Detection:** Alerts and auto-throttles if an API key suddenly shifts sending profile (e.g., 50x spike from a new ASN/country, sudden switch from Indonesian OTPs to English crypto/banking links, or burst of unique subjects).
- **Auto-Quarantine & Escalation Workflow:**
  - Suspicious messages are paused in a `quarantined` state rather than blindly delivered or permanently lost.
  - Tenant admins receive real-time alerts (Dashboard + Webhook + Email); high-severity abuse triggers Security Ops review.
- **Sign-Up Fraud Shield (`P0`):**
  - Blocks disposable sign-up emails, datacenter/VPN abuse patterns, and stolen-card velocity during tenant onboarding; enforces KYB/business verification (NPWP/NIB in Indonesia, Stripe Identity/corporate domain globally) before lifting Probation (`T1`) limits.

#### 2.2 Layer 2 — Recipient Hygiene & Bounce Shield (`P0` / `P1`)
- **Real-Time Auto-Suppression Engine (`P0`):**
  - Automatically suppresses recipients on **Hard Bounce** (RFC 3463 `5.1.1`, `5.1.2`, `5.2.1`, etc.), **Spam Complaint (FBL)**, or **Unsubscribe** — per tenant and (for confirmed invalid/spam-trap/abusive traps) global shield.
  - Attempts to send to suppressed addresses are cleanly short-circuited (`suppressed` event) without consuming reputation or hitting the ISP.
- **Pre-Send Inline Recipient Guard (`P0`):**
  - Sub-5ms inline check blocking malformed syntax, non-existent MX domains, and configurable blocking of **Disposable Email Addresses (DEA)** (e.g., Mailinator, TempMail — >50,000 updated domains) and risky **Role Accounts** (`admin@`, `noreply@`, `abuse@`) on marketing streams.
- **Deep Email Verification API & Bulk List Cleaner (`P1`):**
  - Standalone API (`POST /v1/verify`, `POST /v1/verify/bulk`) and CSV uploader powered by a dedicated Rust SMTP-probe engine (using isolated verification IPs, never sending IPs).
  - Returns granular verdict (`deliverable`, `risky`, `undeliverable`, `unknown`) with flags: `is_disposable`, `is_role_account`, `is_catch_all`, `mx_accepts_mail`, `smtp_check`, `risk_score (0-100)`, and typo suggestions (`gmial.com` -> `gmail.com`).

#### 2.3 Layer 3 — Pre-Send Spam & Deliverability Checker (`P0`)
- **Inline Outbound Content Scanner (`P0`):**
  - Powered by outbound-tuned **Rspamd** cluster + custom Send-It Lua rules.
  - Evaluates HTML-to-text ratio, broken MIME structure, deceptive subject/header tricks, image-only spam, hidden text/zero-font padding, shortener abuse (`bit.ly`/`tinyurl` misuse), and attachment malware scanning (**ClamAV**).
- **URL & Domain Threat Intelligence (`P0`):**
  - Extracts all links (including redirect targets up to 2 hops on suspicious URLs) and checks against local high-speed caches of **URLhaus**, **PhishTank**, **OpenPhish**, **Spamhaus DBL**, and **SURBL**.
- **Pre-Send "Spam Check" Sandbox Tool & API (`POST /v1/guard/check`) (`P0`):**
  - Developers and marketers can test any email payload *before* launching a campaign or deploying a template.
  - Returns:
    - Overall **Deliverability Score (0–100)** & Spam Score (`0.0–15.0+`).
    - Triggered rules with plain-English actionable fixes (e.g., *"Add plain-text part (-1.2 pts)"*, *"DKIM domain misaligned with From header"*, *"Missing RFC 8058 List-Unsubscribe header"*).
    - Live DNS Auth Audit (SPF, DKIM, DMARC, BIMI, MX, PTR).
    - Blacklist / RBL check of sending domain and assigned IP across 40+ major RBLs (Spamhaus ZEN, Barracuda, SpamCop, SORBS, UCEPROTECT).

#### 2.4 Layer 4 — AI/ML Phishing & Scam Inspector (`P0` Core / `P1` Multilingual & LLM Review)
- **Sub-20ms Inline ONNX Transformer Classifier (`P0`):**
  - Runs quantized INT8 **DistilBERT / DeBERTa-v3** model locally on CPU/GPU inference nodes analyzing `Subject + Display Name + Visible Text + URL Host/Anchor Mismatch`.
  - Classifies threats into structured categories:
    - `credential_harvesting` (fake login/password reset lures)
    - `brand_impersonation` (spoofing banks, BCA/Mandiri/BRI/GoPay/OVO/DANA, PayPal, Microsoft, Apple, Google, JNE/J&T)
    - `bec_wire_fraud` (urgent invoice/executive impersonation)
    - `crypto_investment_scam` (giveaway/wallet drainer/pig-butchering)
    - `malware_lure` (fake tax/PDF/APK download lures — huge vector in Indonesia!)
- **Gray-Zone Async LLM Escalation (`P1`):**
  - Messages scoring in the uncertain band (`0.55–0.84`) from low-trust (`T0`–`T2`) tenants are held briefly in quarantine and evaluated asynchronously by a contextual LLM adjudicator that outputs a human-readable explanation and `RELEASE` vs `BLOCK` recommendation for Trust & Safety review.
- **Continuous Feedback Loop (`P1`):**
  - Confirmed spam complaints (FBL/ARF) and Trust & Safety verdicts retrain both Rspamd Neural weights and periodic ONNX fine-tuning datasets.

#### 2.5 Configurable Guard Modes per Tenant/Stream
| Guard Mode | Behavior | Default For |
| :--- | :--- | :--- |
| **`strict`** | Blocks/quarantines on moderate risk (Spam ≥ 6.0, AI Phish ≥ 0.65), enforces DEA block & strict DMARC alignment | `T0` Sandbox, `T1` Probation, Security-sensitive apps |
| **`balanced`** (Default) | Blocks high risk (Spam ≥ 8.0, AI Phish ≥ 0.80, any Malware/URLhaus hit), flags medium risk in headers & dashboard | `T2` Standard, `T3` Trusted |
| **`monitor_only`** | Logs all Guard scores & fires webhooks without blocking (except the **In-Process Hard Safety Floor**: executable/APK attachments, active `<script>`/`<iframe>` XSS HTML, lookalike phishing URLs, AI phishing `>= 0.92`, and spam `>= 12.0` which can NEVER be bypassed) | `T4` Enterprise (after security sign-off) |

**Non-Negotiable Safety Invariants (All Modes & Surfaces):**
- **Fail-Closed Outbound:** REST API (`/v1/emails`, `/v1/emails/batch`), SMTP Relay (`587`/`465`/`2525`), and Hosted Mailbox sends (`/v1/mailboxes/{id}/send`) refuse dispatch if the Guard Engine is unreachable.
- **Fail-Safe Inbound:** Hosted Mailbox receives (`/v1/mailboxes/receive`) and Inbound Parse (`/v1/inbound/parse`) never fail open to Inbox—degraded Guard routes safely to Spam quarantine, strips active HTML scripts server-side, and enforces **Hard-Floor Spam Lock** (`403 guard_hard_floor_locked`) preventing users from rescuing hard-floor threats to Inbox.

---

### Pillar 3: Marketing, Broadcasts, Audiences & Templates

#### 3.1 Audience & Contact Management (`P0` / `P1`)
- Contact store supporting standard fields (`email`, `first_name`, `last_name`, `phone`, `locale`, `timezone`) + arbitrary typed JSON custom properties (`plan`, `city`, `ltv`).
- **UU PDP & GDPR Consent Ledger (`P0`):** Every contact tracks `consent_status` (`subscribed`, `unsubscribed`, `pending_double_opt_in`, `bounced`, `complained`), `consent_source`, `consent_timestamp`, `consent_ip`, and legal basis—enabling 1-click Data Subject Access / Erasure (DSAR) exports and deletions.
- **Dynamic Segmentation (`P1`):** Real-time query builder combining contact properties + behavioral engagement (e.g., *"Opened in last 30 days AND tag = pro AND NOT unsubscribed"*).
- **CSV / API Bulk Import with Automatic Hygiene Pre-Scan (`P0`):** Automatically deduplicates, flags disposable/invalid emails, and blocks unverified purchased-list patterns (e.g., >15% invalid addresses triggers list-hygiene quarantine before campaign send).

#### 3.2 Template Studio (`P0` / `P1`)
- **Code & React Email Editor (`P0`):** Supports Handlebars/Liquid variables (`{{first_name}}`), live preview (Desktop/Mobile/Dark Mode), and native **React Email** JSX template upload/rendering.
- **Visual Drag-and-Drop Builder (`P1`):** Block-based WYSIWYG email designer for non-technical marketers.
- **Template Versioning & Inline Spam Score (`P0`):** Live Guard Deliverability Score badge inside the template editor so marketers fix spam triggers *while writing*.

#### 3.3 Broadcast Campaigns & Automations (`P0` / `P1` / `P2`)
- **Broadcast Campaigns (`P0`):**
  - Scheduled sends, timezone-aware delivery (`P1`), send-rate throttling/batch pacing (to prevent landing-page traffic spikes and ISP throttling).
  - Automatic injection of **RFC 8058** `List-Unsubscribe` + `List-Unsubscribe-Post` headers and mandatory hosted Unsubscribe Preference Center footer.
  - **Pre-Flight Campaign Guard Gate:** Before sending to >500 recipients, runs a mandatory Pre-Send Spam Check + sample recipient hygiene audit; blocks launch if critical auth (DKIM/DMARC) is broken.
- **A/B Testing (`P1`):** Split test subject lines, sender names, or content on 10–30% sample, auto-send winner by open/click rate after N hours.
- **Drip / Event-Triggered Workflows (`P2`):** Visual journey builder (Welcome series, Cart abandonment, Re-engagement) triggered by REST API events or segment entry.

---

### Pillar 4: Deliverability Intelligence, Analytics & Webhooks

#### 4.1 Real-Time Logs & Event Explorer (`P0`)
- Searchable message timeline by `message_id`, recipient, sender domain, stream, tags, status, and Guard verdict.
- Full lifecycle event trail: `accepted` -> `guard_passed` / `guard_quarantined` / `guard_blocked` -> `queued` -> `sent` -> `delivered` / `deferred` / `bounced` (hard/soft + RFC 3463 code + human explanation) -> `opened` -> `clicked` -> `complained` -> `unsubscribed`.
- Retention tiered by plan (7 / 30 / 60 / 90 / 365 days) with optional PII body redaction for compliance (e.g., mask OTP bodies immediately after delivery!).

#### 4.2 Deliverability & Reputation Command Center (`P1`)
- **ISP Breakdown Dashboard:** Delivery rate, latency, bounce rate, and complaint rate sliced by recipient ISP (Gmail, Outlook/Hotmail, Yahoo, Apple iCloud, Indonesian Corporate/Telkom/Custom MX).
- **External Reputation Feeds:**
  - Native **Google Postmaster Tools API** integration (domain reputation, spam rate compliance `<0.1%` / `<0.3%` gauge).
  - Automated **Microsoft SNDS & JMRP** FBL monitoring for dedicated & shared IPs.
  - Continuous **RBL Watchdog** scanning all sending IPs & customer domains every 15 minutes across 40+ blocklists with instant Slack/Webhook/Email alerts.

#### 4.3 Webhooks & Developer Ergonomics (`P0`)
- Real-time HTTP webhooks for all 14+ email & guard events.
- Cryptographic signature verification (**HMAC-SHA256** with timestamp replay protection, Standard Webhooks spec compliant).
- Exponential backoff retries (up to 24 hours across 10 attempts), dead-letter queue inspection, and manual replay from the dashboard.
- Official SDKs (`P0`/`P1`): TypeScript/Node.js, Go, Python, PHP/Laravel, plus drop-in SMTP examples for Rails, Java/Spring, WordPress, and Supabase/Auth0.

---

### Pillar 5: Multi-Tenancy, Security & Access Control

- **Organization -> Workspaces / Sub-Accounts (`P0`/`P1`):** Agencies and enterprise teams can isolate environments (`Production`, `Staging`) or client brands with separate domains, suppressions, API keys, and sending limits.
- **Role-Based Access Control (RBAC) (`P0`):** `Owner`, `Admin`, `Developer`, `Marketer`, `Security/Guard Analyst`, `Billing`, `Read-Only`.
- **Scoped API Keys (`P0`):** Granular permissions (`emails:send`, `guard:read`, `verify:run`, `campaigns:write`, `domains:manage`) + optional IP CIDR allowlist + key expiration.
- **Audit Logs (`P0`):** Immutable audit trail of API key creation, DNS changes, Guard overrides, quarantine releases, and DSAR deletions.
- **Security Standards:** MFA (TOTP/Passkeys), SSO/SAML 2.0 (`P2`), TLS 1.3 everywhere, AES-256-GCM encryption at rest for DKIM private keys & stored bodies (envelope encryption via KMS/Vault).

---

### Pillar 6: Billing, Usage Metering & Regional Compliance (ID/SEA + Global)

- **Dual-Currency Billing Engine (`P0`):**
  - **IDR Billing (Indonesia):** Virtual Accounts (BCA, Mandiri, BNI, BRI, Permata), QRIS, GoPay/OVO/DANA/ShopeePay via **Midtrans** & **Xendit**; automated monthly invoice reminders + grace period for push-payment VA/QRIS renewals; automated **11% effective PPN** calculation & e-Faktur export data.
  - **USD Billing (Global):** Cards, Apple Pay, Google Pay, ACH/SEPA via **Stripe Billing** with Stripe Tax.
- **Real-Time Metering & Soft/Hard Quotas (`P0`):**
  - Per-second usage counters in Redis synced to billing ledger; configurable overage protection (e.g., cap marketing sends at 100% quota while allowing critical transactional OTPs to burst with overage billing so apps never break!).

---

### Pillar 7: Hosted Custom-Domain Mailboxes & 3-Pane Webmail (`P1 — Live`)

- **Custom-Domain Mailbox Provisioning (`/console/mailboxes` & `/v1/mailboxes/*`):**
  - Provision human & team mailboxes (`support@yourdomain.com`, `billing@yourdomain.com`) with configurable storage quotas, PBKDF2-hashed IMAP/POP3/SMTP app passwords (rotatable on demand), forwarding aliases, catch-all routing, vacation auto-reply, and signatures.
  - Native Linux **Maildir++** storage (`SENDIT_MAILDIR_ROOT`) and 1-click export of **Dovecot IMAP (`993`)/POP3 (`995`)** virtual `userdb` and **Postfix** `vmailbox`/`valias` config maps (`GET /v1/mailboxes/linux-config`).
- **3-Pane Webmail Client (`/mail` & `/mail/[folder]`):**
  - Unified Inbox, Sent, Drafts, Starred, Archive, Spam, and Trash views with conversation threading, compose/reply/forward, draft autosave, folder/label management, and bulk folder emptying.
  - Protected end-to-end by Send-It's Guard Safety Pipeline: outbound sends run fail-closed through the 4-Layer Guard + Hard Safety Floor, inbound receives run fail-safe with HTML script neutralization, and hard-floor threats remain locked in Spam.
- **Internal Admin Mailbox Oversight (`/admin/mailboxes`):**
  - Cross-tenant visibility into mailbox counts, storage utilization, and spam/quarantine volumes with Step-Up MFA protected emergency suspension and quota resizing.

---

## 4. Non-Functional Requirements (NFRs)

| Category | Requirement / Target |
| :--- | :--- |
| **API Availability** | 99.95% (Scale), 99.99% (Enterprise) for ingestion API & SMTP submission |
| **Ingestion Latency** | API `POST /v1/emails` p95 `< 80ms` (including inline Guard L1–L4 budget `< 60ms`) |
| **Transactional E2E Delivery** | p95 `< 2.0s` from API acceptance to remote MX `250 OK` (healthy MX) |
| **Throughput Scalability** | Phase 1: 500 msg/sec (~50M/mo); Phase 2: 5,000 msg/sec (~500M/mo); Phase 3: 50,000+ msg/sec horizontally scalable |
| **Zero Message Loss** | Durable persistence before returning `202 Accepted` (NATS JetStream replicated + KumoMTA RocksDB disk spool) |
| **Guard Latency Budget** | L1 Redis `< 3ms` + L2 Hygiene `< 5ms` + L3 Rspamd `< 25ms` + L4 ONNX AI `< 20ms` (parallelized L2/L3/L4 -> `< 45ms` p95) |
| **Data Privacy & Residency** | EU/SG/ID data residency options (`P2`), OTP/PII zero-body-retention mode (`no_store_body: true`), UU PDP & GDPR DSAR SLA `< 72h` |
| **Inbox Placement Benchmark** | ≥ 98.5% transactional delivery rate; platform-wide spam complaint rate maintained `< 0.05%` (6x below Google/Yahoo 0.3% limit) |

---

## 5. Success Metrics & North Star KPIs

1. **North Star Metric:** **Clean Delivered Emails per Month** (messages delivered to inbox with `< 0.05%` complaint rate).
2. **Product Quality KPIs:**
   - Guard False Positive Rate (legitimate emails wrongly blocked): `< 0.05%` on `T2+` tenants.
   - Outbound Abuse Catch Rate (phishing/spam caught pre-wire): `> 99.0%`.
   - Time to First Verified Email (TTFE) for new developers: `< 5 minutes`.
3. **Business KPIs:**
   - Free-to-Paid Conversion Rate: `> 6%` (within 60 days).
   - Net Dollar Retention (NDR): `> 115%` (driven by natural volume expansion + Dedicated IP / Verification add-ons).
   - Gross Margin: `≥ 72%` in Year 1 (hybrid SES + KumoMTA), expanding to `≥ 82%` in Year 2+ (85%+ own KumoMTA delivery).

---

## 6. Out of Scope (Explicit Non-Goals)

To keep engineering velocity sharp and prevent scope creep, the following remain explicitly outside core email infrastructure scope:
- Full multi-channel omnichannel CRM (WhatsApp Business API, SMS, Voice, Live Chat) — *Send-It focuses deeply on being the best Email Delivery, Hosted Mailbox & Anti-Fraud Guard platform first.*
- Enterprise groupware suites (Calendar/CalDAV, Contacts/CardDAV, Cloud Drive, Video Conferencing) — *Send-It delivers Maildir++/Dovecot IMAP/POP3/SMTP & 3-Pane Webmail without bloating into a full office suite.*
