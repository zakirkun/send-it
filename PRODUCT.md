# Product

<!-- impeccable:product-schema 1 -->

## Platform

web, native cross-platform CLI & Linux MTA/Maildir server (Linux · macOS · Windows)

## Users

- **Primary — Growth & Lifecycle Marketers:** E-commerce, SaaS, edtech, and digital marketing teams running broadcast campaigns, managing audiences and dynamic segments, building multi-locale or visual block templates, optimizing send times, maintaining list hygiene, and keeping campaigns out of Spam/Promotions while meeting Google/Yahoo/Microsoft bulk sender rules and UU PDP/GDPR consent laws.
- **Secondary — Backend & Product Engineers:** Developers shipping transactional emails (OTPs, receipts, password resets) via REST API (`/v1/emails`, `/v1/emails/batch`) or SMTP relay (`587`/`465`/`2525`) with idempotency, signed webhooks, virtual sandbox capture, SDKs, and MCP tooling.
- **Secondary — Security / Trust & Safety Leads, Agencies & Finance Ops:** External teams auditing domain authentication (SPF/DKIM/DMARC), isolating client sub-accounts, monitoring brand spoofing, and managing IDR/USD budgets, spend caps, PKP NPWP profiles, and Coretax e-Faktur tax invoices.
- **Internal Operators (`/admin`):** Send-It's Trust & Safety analysts, Deliverability/MTA SREs, Billing Ops, DPO/Privacy Officers, and Super Admins operating dynamic RBAC, domain approval queues, abuse/quarantine adjudication, emergency kill switches, KumoMTA queues/shaping, and UU PDP breach/DSAR workflows.

## Product Purpose

Send-It is a full-stack **Transactional + Marketing/Broadcast Email SaaS** built on a **Trust-First Guard Architecture** and **Native Linux Hybrid MTA** (`KumoMTA`, `Postfix/Sendmail`, or `Direct-MX` paired with AWS SES probation, warmup overflow, and failover).

It exists so growth teams and developers stop stitching together separate relays, list cleaners, spam testers, and DMARC monitors—and stop suffering sudden, opaque account bans or noisy-neighbor IP blacklisting. Success means predictable inbox placement, proactive pre-send protection before messages touch egress IPs, transparent diagnostics, and frictionless compliance across Indonesia/Southeast Asia and global markets.

## Positioning

- **Transparent 4-Layer Real-Time Send-It Guard:** Every outbound message (and pre-send check) runs through Layer 1 (Trust Tiers `T0–T4`, GCRA velocity & circuit breaker), Layer 2 (auto-suppression, disposable/role hygiene, typo detection), Layer 3 (outbound Rspamd, URL threat intel, malware attachment floor, RFC 8058 compliance), and Layer 4 (English + Bahasa Indonesia phishing/scam/brand-impersonation AI inspection + async LLM quarantine adjudication)—explaining *exact* triggered rules and fixes instead of silent bans.
- **Strict Stream & Pool Isolation on Native Linux Hybrid MTA:** Transactional and broadcast streams never share queues or IP pools; new low-trust accounts send through probation shielding until graduated, while Scale+ tenants get dedicated IPs with automated 30-day warmup and seamless overflow/failover.
- **Native Indonesia/SEA + Global Dual-Market Infrastructure:** Dual-currency IDR (Midtrans VA/QRIS, Xendit e-wallets, PMK 131/2024 11% effective PPN, 16-digit PKP NPWP, self-serve Coretax e-Faktur CSV) and USD (Stripe), built-in UU PDP Law No. 27/2022 consent ledgers, 3x24h breach tracking, PSE Komdigi legal holds, and Bahasa Indonesia phishing/APK-scam detection.

## Operating Context

- **Web Surfaces:**
  - Public Marketing & Docs Surfaces (`/` `/pricing` `/guard-engine` `/compliance`) — Daylight Editorial + Dark Live Instruments landing pages, interactive 4-Layer Guard simulator, KumoMTA routing blueprint, and IDR/USD + PMK 131/2024 PPN pricing calculator.
  - Multi-Page Customer Console (`/console/*` — 18 dedicated pages) — overview, broadcasts, versioned templates, visual block builder, AI send-time optimization, audiences/segments, hosted mailboxes (`/console/mailboxes`), contact engagement & auto-sunset, deliverability coach, domain onboarding wizard, virtual sandbox inbox, streams/scheduling, Guard ops, API keys/webhooks, agency/inbound, team RBAC, self-serve billing/NPWP/spend caps, enterprise SIEM/SSO/MCP.
  - Hosted 3-Pane Webmail Client (`/mail`, `/mail/[folder]`) — Inbox, Sent, Drafts, Starred, Archive, Spam, Trash, conversation threading, composer/reply/forward, sandboxed HTML preview with neutralized active scripts, and Hard-Floor Spam Lock protection.
  - Multi-Page Internal Admin Panel (`/admin/*` — 18 dedicated pages + dynamic `/admin/[...slug]`) — RBAC-governed, server-driven navigation console with TOTP MFA, Step-Up MFA, Executive Ops, Abuse Desk, MTA Fleet & KumoMTA Queues/Radar, Domain/KYC approvals, Four-Eyes Maker-Checker governance, Kill Switches, Guard Policy Studio, Hosted Mailbox Oversight (`/admin/mailboxes`), Global Message Trace, Billing Ops, and UU PDP Privacy/DSAR/Incident controls.
  - Hosted Preference Center (`/preferences/[token]`) — zero-login HMAC-SHA256 signed subscriber page for topic toggles, digest frequency, pause, and RFC 8058 global opt-out synced immediately to consent ledgers and suppressions.
- **API, Protocol & Distribution Surfaces:** REST API (`:8080`, OpenAPI 3.1 in `docs/openapi.yaml`), SMTP submission relay (`:587` STARTTLS, `:465` SMTPS, `:2525`), Native Linux Maildir++ / Dovecot IMAP (`993`) / POP3 (`995`) / Postfix virtual mailbox configs, Rust Guard Engine (`:8081`), Python AI Adjudicator (`:8082`), TypeScript (`sdks/typescript`) and Go (`sdks/go`) SDKs, plus a single universal polyglot installer (`install.sh`) and cross-platform CI/CD release pipeline (6 native OS/arch targets + multi-arch GHCR images).
- **Compliance & Delivery Regimes:** Google/Yahoo/Microsoft bulk sender rules (SPF/DKIM/DMARC alignment, `<0.3%` spam complaint ceiling, RFC 8058 one-click unsubscribe), Indonesia UU PDP (Law No. 27/2022), PSE Komdigi, PMK 131/2024 (11% effective PPN), and GDPR/CAN-SPAM.

## Capabilities and Constraints

- **Confirmed Capabilities:** Dual-stream REST & SMTP sending with idempotency and `send_at` scheduling; Hosted Custom-Domain Mailboxes (Maildir++, Dovecot IMAP/POP3, Postfix virtual maps, aliases, threads, 3-pane Webmail `/mail`, Admin Mailbox Oversight `/admin/mailboxes`); 4-Layer Guard pre-send checks, in-process unbypassable Hard Safety Floor (fail-closed outbound, fail-safe inbound Spam routing, Hard-Floor Spam Lock, HTML script neutralization), quarantine adjudication, and circuit breakers; visual block email builder + versioned multi-locale template studio (`en`/`id`/`ms`) + AI STO; audiences, CSV hygiene pre-scan, dynamic segments, A/B split campaigns, drip automations; deep email verification; hosted preference center, contact 360° engagement scoring & auto-sunset; domain onboarding with 2048-bit RSA DKIM & DNS verification; dedicated IP pools, 30-day warmup, RBL/DMARC/FBL/Postmaster/SNDS monitoring; dual-currency IDR/USD billing with hard monthly spend caps & Coretax e-Faktur; immutable SHA-256 hash-chained audit logs with CSV/NDJSON/CEF SIEM export; MCP AI-agent manifest; dynamic Explicit-Deny RBAC admin console; universal polyglot installer (`install.sh`) and 6-target cross-platform CI/CD release pipeline.
- **Technical Constraints:** In-process Hard Safety Floor (executable/APK/malware attachments, `<script>`/`<iframe>`/inline-event HTML XSS payloads, lookalike/threat URLs, AI phishing `>= 0.92`, spam `>= 12.0`) can never be bypassed—even if the external Guard Engine is offline or `monitor_only` mode is enabled. Outbound sends fail CLOSED on Guard unavailability; inbound receives fail SAFE to Spam quarantine with Hard-Floor Spam Lock preventing users from rescuing hard-floor malware/phishing into Inbox. Verified `spam_trap` suppressions can never be delisted. Zero-Body-Retention streams (e.g., `tx-otp`) never store message bodies and cannot be resent. Active PSE Komdigi legal holds block DSAR erasure.
- **Open / Undecided Product Facts:** Official legal entity name (PT / corporate issuer details for tax invoices), custom logo / brand mark files, and public launch date remain undecided.

## Brand Commitments

- **Product Name:** `Send-It` (locked).
- **Bilingual Parity:** Full **English (`EN`) and Bahasa Indonesia (`ID`)** parity is binding across all consoles (Customer Console, Admin Panel, Hosted Preference Center) and product documentation.
- **Visual Assets:** No custom logo mark, wordmark, or brand guidelines file exists yet (open).

## Evidence on Hand

- **Official Public Pricing (`docs/BUSINESS.md`):**
  - Free (Sandbox): `$0` / `Rp 0` — 3,000 emails/mo (150/day cap), 500 contacts, 1 domain, 50 Guard checks, 100 verifications.
  - Starter: `$15/mo` / `Rp 229,000/mo` (20% annual discount) — 50,000 emails/mo, 5,000 contacts, 5 domains, 500 Guard checks, 1,000 verifications.
  - Growth (Pro): `$49/mo` / `Rp 749,000/mo` (20% annual discount) — 200,000 emails/mo, 25,000 contacts, 25 domains, 5,000 Guard checks, 10,000 verifications, 5 sub-accounts.
  - Scale: `$149/mo` / `Rp 2,299,000/mo` (20% annual discount) — 1,000,000 emails/mo, 100,000 contacts, unlimited domains, 1 Dedicated IP included (auto-warmup), 25,000 Guard checks, 50,000 verifications, 25 sub-accounts, 99.95% SLA.
  - Enterprise: Custom (`$499+` / `Rp 7.9jt+`) — 3M–500M+ emails/mo, unlimited contacts/sub-accounts, BYOIP/dedicated pool, 365-day logs, 99.99% SLA.
  - Add-ons: Dedicated IPv4 (`$29/mo` / `Rp 449,000/mo`), Verification Credit Packs (10k `$35`/`Rp 540k`, 100k `$190`/`Rp 2.95jt`, 1M `$950`/`Rp 14.9jt`), Standalone Guard API (`$19/mo` / `Rp 299,000/mo`), 365-Day Archive (`$49/mo` / `Rp 749,000/mo`), Extra 10k Contacts (`$10` / `Rp 150,000`). *(IDR prices exclude applicable 11% effective PPN; USD prices exclude local VAT/GST.)*
- **Official Performance & Compliance Targets (`docs/PRD.md`, `docs/STACK.md`):** `< 45ms` p95 4-Layer Guard pipeline latency; `< 1.5s` p95 transactional ingestion-to-ISP-handoff; `< 0.3%` spam complaint rate compliance ceiling.
- **Working Product & Specifications:** Public Marketing Pages (`apps/web/src/app/(marketing)/`), Multi-Page Customer Console (`apps/web/src/app/console/`), 3-Pane Webmail Client (`apps/web/src/app/mail/`), Multi-Page Admin Panel (`apps/web/src/app/admin/`), Hosted Preference Center (`apps/web/src/app/preferences/[token]/page.tsx`), OpenAPI 3.1 (`docs/openapi.yaml`), Usage Guide (`docs/USAGE.md`), and Architecture docs (`docs/ARCHITECTURE.md`, `docs/PRD.md`, `docs/BUSINESS.md`, `docs/FLOW.md`, `docs/ERD.md`, `docs/ADMIN_PANEL.md`).
- **Explicit Absences (Do Not Fabricate):** No real customer logos, testimonials, case studies, press mentions, or production delivery-volume proof exist on hand yet. Future surfaces must never invent social proof, customer quotes, or unverified live metrics.

## Product Principles

1. **Protect Before Sending:** Catch bad recipients, spam triggers, and phishing lures before a single message touches an egress IP—protecting both the marketer's domain and shared pool reputation.
2. **Explain, Never Silently Ban:** Every Guard quarantine, block, deliverability penalty, or circuit-breaker freeze surfaces clear, actionable causes and fixes in both English and Bahasa Indonesia.
3. **Marketer Clarity Without Sacrificing Developer Power:** Lead with approachable campaign, audience, template, and deliverability workflows while keeping REST API, SMTP, webhooks, sandbox, and SDK workflows first-class and friction-free.
4. **Compliance Built Into the Workflow:** RFC 8058 unsubscribe headers, UU PDP consent tracking, PKP NPWP tax invoicing, and hard safety floors operate automatically by default rather than as bolt-on checklists.
5. **Bilingual Parity by Default:** English and Bahasa Indonesia are equal first-class languages across interfaces, alerts, diagnostics, and subscriber-facing pages.

## Accessibility & Inclusion

- Maintain full bilingual `EN` and `ID` language support across customer, admin, and subscriber-facing surfaces without clipped labels or truncated Indonesian copy (Bahasa Indonesia strings frequently expand 15–30% longer than English).
- Keep the public Hosted Preference Center (`/preferences/[token]`) accessible without login, clear on mobile and desktop, and usable with keyboard navigation and screen readers.
