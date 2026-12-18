# Product & Engineering Roadmap (18 Months) — Send-It

**Planning Horizon:** 18 Months (5 Phases: Phase 0 through Phase 4)  
**Current Sync Date:** 2026-12-18 (Engineering Platform Release-Candidate — Core Phases 0–4, Admin/Customer Waves 1–3, Audit Sprints 0–3, Multi-Page UI, Hosted Mailboxes, Guard Safety Floor & Cross-Platform CI/CD Completed in Repo)  
**Guiding Execution Principle:** Ship a rock-solid, reputation-safe Transactional + Guard MVP first using Hybrid KumoMTA + AWS SES, build viral developer adoption with a free Pre-Send Spam Checker wedge, then layer full Marketing Broadcasts, Hosted Custom-Domain Mailboxes, AI Phishing Inspection, Dedicated IPs, and Enterprise compliance.

---

## 0. Current Implementation Status Snapshot

| Milestone | Scope Delivered in Repository | Status |
| :--- | :--- | :---: |
| **Phases 0–4 Core Platform** | Go `ingest-api` + `smtp-ingress` (22 modules), Rust `guard-engine`, Python `ai-adjudicator`, Hybrid KumoMTA/Postfix/Direct-MX, Postgres/Valkey/NATS/ClickHouse persistence, Go & TypeScript SDKs | **Implemented** |
| **Domain Onboarding & Internal Admin (Waves 1–3)** | 2048-bit DKIM (`s1`+`s2`) onboarding, Dynamic Explicit-Deny RBAC, SDUI Menus, TOTP/Step-Up MFA, Four-Eyes Approvals, Kill Switches, Guard Policy Studio, KYC, KumoMTA Queues, UU PDP Breach/DSAR/Legal Holds | **Implemented** |
| **Customer Console Features (Waves 1–3)** | Customer Auth/MFA (`GET /v1/user/auth/me`), Team RBAC, Virtual Sandbox Inbox, Versioned Template Studio (`en`/`id`/`ms`), Visual Block Builder, AI STO, Hosted Preference Center, Contact 360° & Auto-Sunset, Deliverability Coach, Alerts, Self-Serve Billing/NPWP/e-Faktur, SIEM Export, MCP Manifest | **Implemented** |
| **Clean Architecture & Audit Sprints 0–3** | Full Clean Architecture + DTO refactor, 101-item security/reliability/UX audit remediation (`AUDIT.md`), bilingual EN/ID parity, 0 Dependabot vulnerabilities | **Implemented** |
| **Multi-Page UI & Landing Refactor** | Daylight Editorial landing (`/` `/pricing` `/guard-engine` `/compliance`), 18-page `/console/*`, 18-page `/admin/*` + `/admin/[...slug]` | **Implemented** |
| **Hosted Mailboxes & Guard Safety Floor** | Maildir++/Dovecot/Postfix custom-domain mailboxes (`/console/mailboxes`), 3-pane Webmail (`/mail`), Admin Mailbox Oversight (`/admin/mailboxes`), Unbypassable In-Process Hard Safety Floor + Fail-Closed Outbound / Fail-Safe Inbound (`safety_floor.go`, `guard_policy.go`) | **Implemented** |
| **Cross-Platform CI/CD & Single Installer** | Polyglot `install.sh` (POSIX `sh` + PowerShell 5.1/7+), 6-target native CI/Release CD (`.github/workflows/{ci,release}.yml`, 15/15 green), Next.js `output: "standalone"`, multi-arch GHCR containers | **Implemented** |
| **External Production Go-Live Dependencies** | Live ONNX model weights, ClamAV `INSTREAM` daemon, live URLhaus/PhishTank feeds, Google Postmaster/SNDS OAuth, live Midtrans/Xendit/Stripe Checkout URLs, leased IPv4 `/24` & PSE Komdigi registration | **External Ops** |

---

## 1. Visual Phase Progression

```mermaid
flowchart LR
    P0["Phase 0: Months 1\nFoundation, Legal,\nIPv4 /24 & SES Setup"]
    P1["Phase 1: Months 2-4\nMVP: Transactional API,\nSMTP, Hybrid MTA,\nGuard L1-L3 & Billing"]
    P2["Phase 2: Months 5-8\nPublic Launch: Broadcasts,\nLayer 4 AI Phish Guard,\nEmail Verifier & SDKs"]
    P3["Phase 3: Months 9-12\nGrowth: Dedicated IPs,\nAuto-Warmup, Postmaster,\nVisual Editor & Agencies"]
    P4["Phase 4: Months 13-18\nEnterprise: Automations,\nMulti-Region EU/US/ID,\nBYOIP & ISO 27001"]

    P0 --> P1 --> P2 --> P3 --> P4
```

---

## 2. Detailed Phased Execution Plan

### Phase 0: Foundation, Infrastructure & Compliance Setup (Month 1 / Weeks 1–4)
*Goal: Stand up core infrastructure, clean IP assets, legal entity registrations, and delivery pipelines before writing product features.*

| Workstream | Deliverables | Owner |
| :--- | :--- | :--- |
| **Repo & IaC** | Polyglot monorepo (`services/go/*`, `services/rust/*`, `services/python/*`, `apps/web`, `apps/docs`), Terraform + Helm charts for `ap-southeast-1` (Singapore), CI/CD pipelines. | Platform / DevOps |
| **Data Backbone** | Provision PostgreSQL 17 HA, ClickHouse, Valkey/Redis 8, 3-node NATS JetStream, Cloudflare R2 buckets, HashiCorp Vault (DKIM KMS). | Platform / Backend |
| **IP & MTA Assets** | Lease 1x clean APNIC/RIPE IPv4 `/24` subnet (verify clean history across 40+ RBLs), configure rDNS/PTR (`mta*.send-it.io`), set up 2x bare-metal KumoMTA nodes, obtain AWS SES production access (`ap-southeast-1` & `us-east-1`). | Deliverability / Infra |
| **ISP & FBL Enrollment** | Configure `abuse@send-it.io` & `postmaster@send-it.io`, apply for Microsoft SNDS/JMRP, Yahoo CFL, and Google Postmaster Tools API credentials. | Deliverability Ops |
| **Legal & Indonesia Regulatory** | Draft AUP (strict anti-spam/anti-phishing policy), UU PDP + GDPR Data Processing Agreement (DPA), initiate **PSE Komdigi (TD-PSE)** registration, onboard Midtrans, Xendit, and Stripe merchant accounts. | Founder / Legal |

**Exit Gate:** Internal test email signed with 2048-bit DKIM from Vault routes through KumoMTA (direct + SES failover) and lands in Gmail/Outlook Primary Inbox with `SPF=PASS`, `DKIM=PASS`, `DMARC=PASS`.

---

### Phase 1: MVP — Transactional Core, SMTP Relay, Guard L1–L3 & Free Wedge (Months 2–4)
*Goal: Launch Private Beta for developer transactional emails with real-time Guard protection and dual-currency billing.*

| Epic | Key Deliverables | Priority |
| :--- | :--- | :--- |
| **1.1 Ingestion & SMTP** | Go `ingest-api` (`POST /v1/emails`, `/v1/emails/batch`, `Idempotency-Key`, scoped API keys) + Go `smtp-ingress` (`587`/`465`/`2525` STARTTLS/TLS 1.3 + `X-SendIt-*` headers). | `P0` |
| **1.2 Guard Engine (L1–L3)** | Rust `guard-engine`: L1 Redis GCRA rate limits + Trust Score (`T0–T2`), L2 Tenant/Global Suppression Bloom filter + 50k DEA list + cached MX, L3 Outbound Rspamd cluster + URLhaus/PhishTank/Spamhaus DBL + ClamAV attachment scan. | `P0` |
| **1.3 Hybrid MTA & Warmup** | KumoMTA Lua routing separating `pool_probation_ses` (T0/T1) vs `pool_tx_shared_warm` (T2+), automatic SES failover on 421/RBL alerts, begin warming first 8–16 owned IPv4s. | `P0` |
| **1.4 Domains & Telemetry** | Self-serve Domain Wizard (SPF, 2048-bit DKIM rotation, DMARC, Custom Return-Path), Rust `event-ingestor` -> ClickHouse `email_events`, HMAC-SHA256 `webhook-dispatcher` with retries & replay. | `P0` |
| **1.5 Console & Dual Billing** | Next.js 15 Dashboard (Logs Explorer, Domain Setup, API Keys, Guard Verdict inspector), Midtrans (BCA/Mandiri/BNI VA + QRIS + 11% PPN) & Stripe (USD) subscription billing. | `P0` |
| **1.6 Growth Wedge Tool** | Launch free public **`check.send-it.io`** (Pre-Send Spam & DNS Auth Checker powered by `POST /v1/guard/check`). | `P0` |

**Exit Gate (Month 4 — Private Beta):**
- 20–30 active design-partner startups sending live OTPs/receipts.
- API p95 latency `< 80ms`, Transactional E2E delivery p95 `< 2.0s`.
- Zero unmitigated IP blacklistings; platform complaint rate `< 0.05%`.

---

### Phase 2: Public Launch — Marketing Broadcasts, Layer 4 AI Phishing Guard & Email Verifier (Months 5–8)
*Goal: Complete the dual-stream SendGrid/Brevo feature parity with Send-It's signature AI Anti-Fraud & Hygiene differentiation.*

| Epic | Key Deliverables | Priority |
| :--- | :--- | :--- |
| **2.1 Layer 4 AI Phishing Inspector** | Fine-tune & export quantized INT8 `DistilBERT`/`DeBERTa-v3` ONNX model trained on English + Bahasa Indonesia phishing/scam patterns (bank/e-wallet/OTP/courier/APK lures); deploy in-process in Rust `guard-engine` (`< 20ms` p95). | `P0` |
| **2.2 Quarantine & LLM Adjudicator** | Quarantine Queue UI (Tenant & Security Ops), Python FastAPI async LLM adjudicator for gray-zone scores (`0.55–0.84`), compromised-key anomaly auto-freeze. | `P0` |
| **2.3 Broadcast Stream & Audiences** | Isolated `pool_mkt_shared_warm`, Contact Store + **UU PDP / GDPR Consent Ledger** + DSAR Erasure API, CSV Hygiene pre-scan importer, Tracking Edge (`open`/`click` on custom tracking domains + automatic Let's Encrypt TLS). | `P0` |
| **2.4 Template Studio & Campaigns** | Handlebars + **React Email** editor with live Guard Spam Score badge, Broadcast Campaign Scheduler & Pacing, mandatory Pre-Flight Guard Gate, automatic **RFC 8058 One-Click Unsubscribe** & hosted Preference Center. | `P0` |
| **2.5 Deep Email Verifier** | Rust `verifier-worker` (Reacher-style SMTP `RCPT TO` + catch-all + typo suggestion) on isolated verification IPs; `POST /v1/verify`, bulk CSV list cleaner, and credit packs. | `P1` |
| **2.6 SDKs & SEA E-Wallets** | Official SDKs (Node.js/TS, Go, Python, PHP/Laravel Mail Driver) + Xendit tokenized e-wallet recurring billing (OVO, DANA, ShopeePay). | `P1` |

**Exit Gate (Month 8 — Public V1.0 Launch):**
- Product Hunt + Indonesia/SEA Developer Launch.
- 65+ paying tenants, 12M–25M emails/month, 35–50% traffic served via own warmed KumoMTA IPs.
- Guard AI phishing recall `> 98.5%`, false positive rate `< 0.08%`.

---

### Phase 3: Deliverability Command Center, Dedicated IPs & Agency Scale (Months 9–12)
*Goal: Unlock high-ARPU Scale/Agency customers, maximize KumoMTA gross margins (75%+ own delivery), and cement best-in-class deliverability UX.*

| Epic | Key Deliverables | Priority |
| :--- | :--- | :--- |
| **3.1 Dedicated IPs & Auto-Warmup** | Self-serve Dedicated IP provisioning (`$29/mo` add-on / included in Scale), automated 30-day KumoMTA Lua warmup engine with per-ISP caps & automatic warm-pool/SES overflow. | `P1` |
| **3.2 Deliverability Command Center** | Native **Google Postmaster Tools API v2** sync, **Microsoft SNDS/JMRP** dashboard, **DMARC RUA XML** ingestion & visualization, 40+ **RBL 15-min Watchdog** with Slack/Webhook alerts, BIMI & MTA-STS audit. | `P1` |
| **3.3 Visual Builder, Segments & A/B** | Drag-and-drop visual email editor, dynamic behavioral segmentation engine, A/B split testing with automated winner selection, timezone-optimized delivery. | `P1` |
| **3.4 Agency Multi-Tenancy** | Workspaces / Sub-Accounts with isolated domains, suppressions, Trust Scores, quota caps, and consolidated agency billing. | `P1` |
| **3.5 Inbound Parsing & Jakarta POP** | Inbound email-to-webhook MIME parser (with Guard phishing/virus scanning) + Jakarta (`ap-southeast-3`) edge ingestion POP for ultra-low ID latency. | `P1` |

**Exit Gate (Month 12):**
- 300+ paying tenants, ~$15k+ MRR, ~95M emails/month.
- `>= 75%` volume on own KumoMTA IPs -> blended gross margin `~79%`.
- `T3` Trusted tier automated KYB flow live (NPWP/NIB + Stripe Identity).

---

### Phase 4: Enterprise Trust, Automations & Global Multi-Region (Months 13–18)
*Goal: Capture mid-market fintech/e-commerce & global enterprise contracts with multi-region compliance and sticky lifecycle automation.*

| Epic | Key Deliverables | Priority |
| :--- | :--- | :--- |
| **4.1 Visual Automation Workflows** | Event-triggered drip journeys (Welcome, Onboarding, Abandoned Cart, Re-engagement) triggered via REST API events or segment transitions. | `P2` |
| **4.2 Global Residency & BYOIP** | Full EU (`eu-central-1` Frankfurt) and US (`us-east-1` Virginia) regional data residency pods; Bring-Your-Own-IP (BGP BYOIP) and Private VPC Hybrid KumoMTA connector for banks/enterprises. | `P2` |
| **4.3 Enterprise Security & Compliance** | SSO/SAML 2.0 (Okta, Google Workspace, Entra ID), SCIM provisioning, **ISO 27001** & **SOC 2 Type II** audit completion, automated Indonesian **Coretax e-Faktur** integration. | `P2` |
| **4.4 Standalone Guard-as-a-Service** | High-throughput enterprise Guard API (`POST /v1/guard/check` + Milter/SMTP proxy connector) allowing AWS SES / M365 / Postfix enterprises to subscribe purely to Send-It's Anti-Fraud & AI Phishing engine. | `P2` |

**Exit Gate (Month 18):**
- 950+ paying tenants, ~$65k+ MRR (~$775k ARR), 400M+ emails/month.
- `>= 88%` own KumoMTA delivery share -> gross margin `>= 83%`.

---

## 3. Team Composition & Lean Scaling Plan

| Role | Phase 0–1 (MVP: 4 People) | Phase 2–3 (Growth: 8 People) | Phase 4 (Scale: 14 People) |
| :--- | :---: | :---: | :---: |
| **Backend / Distributed Systems (Go)** | 1 | 2 | 3 |
| **Systems / MTA & Guard Engineer (Rust + KumoMTA + Rspamd)** | 1 | 2 | 3 |
| **Frontend / Full-Stack DX Engineer (Next.js + SDKs)** | 1 | 2 | 3 |
| **Founder / Product + Deliverability & Infra Ops** | 1 | 1 (Dedicated Deliverability Eng joins) | 2 (Deliverability + Trust & Safety) |
| **ML / Anti-Fraud Engineer (ONNX / Phishing / LLM)** | *(Shared w/ Rust Eng)* | 1 | 1 |
| **DevRel / Marketing / Customer Success** | — | *(Founder)* | 2 |

---

## 4. Key Engineering & Operational Risks Matrix

| Risk | Probability | Impact | Concrete Mitigation Strategy |
| :--- | :---: | :---: | :--- |
| **Leased `/24` IPv4 block has hidden dirty history** | Medium | High | Audit candidate `/24` via Spamhaus, Talos, Barracuda, and Microsoft SNDS *before* signing lease; insist on 7-day clean-IP replacement SLA from broker (IPXO/IPbnb). |
| **Guard Latency Spikes under Burst Traffic** | Medium | High | Enforce strict per-layer timeouts (Rspamd 40ms, ONNX 30ms); run L2/L3/L4 concurrently; scale stateless `guard-engine` pods on CPU utilization + NATS consumer lag; allow template-hash result caching for identical broadcast bodies. |
| **Sophisticated Spammers Bypassing T0/T1 Signup** | High | Critical | Never put T0/T1 on own shared IPs; enforce 100% L1–L4 scanning, phone/payment verification before T1, hard 50/day T0 limit, and automatic API key freeze after 3 Guard blocks in 10 minutes. |
| **ClickHouse "Too Many Parts" under Micro-Inserts** | Low | Medium | Never write single events directly to ClickHouse; `event-ingestor` buffers in Rust memory and flushes batches of 5,000 rows or every 1,000ms. |
| **Indonesia Push-Payment (VA/QRIS) Accidental App Outage** | Medium | High | Implement a **3-day Grace Period** where critical **Transactional streams keep running** while Broadcast campaigns pause, paired with D-7/D-3/D-1/D+0 automated VA/QRIS reminders. |

---

## 5. Pre-Launch Deliverability Readiness Checklist (Go-Live Gate)

- [ ] Forward DNS (`A`/`AAAA`) and Reverse DNS (`PTR`) match symmetrically for every KumoMTA egress IP.
- [ ] SPF, 2048-bit DKIM, DMARC (`p=reject` on `send-it.io`), and MTA-STS published on Send-It infrastructure domains.
- [ ] `abuse@send-it.io` and `postmaster@send-it.io` route directly to monitored Trust & Safety ticketing + ARF parser.
- [ ] All leased IPs verified clean on Spamhaus ZEN, Barracuda, SpamCop, SORBS, and Cisco Talos.
- [ ] KumoMTA TSA verified live against Gmail, Microsoft, and Yahoo `421` deferral simulation tests.
- [ ] AWS SES failover verified end-to-end by deliberately draining a test KumoMTA node during load test.
- [ ] Load test confirms `>= 1,000 emails/sec` sustained ingestion with `p95 < 80ms` and zero dropped messages during simulated NATS/KumoMTA pod restart.
- [ ] RFC 8058 one-click unsubscribe verified in real Gmail and Apple Mail clients.
- [ ] Midtrans VA/QRIS + 11% PPN and Stripe USD webhooks verified in production sandbox.
