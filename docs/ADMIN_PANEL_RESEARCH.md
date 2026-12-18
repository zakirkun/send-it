# Deep Feature Research: Enterprise ESP Internal / Admin Panel — Send-It

**Status:** Implemented Across Waves 1–3 + Multi-Page `/admin/*` (18 Dedicated Pages incl. `/admin/mailboxes`)  
**Applies To:** Send-It Internal Operations Portal (`/admin/*`)  
**Companion Architecture Doc:** [`docs/ADMIN_PANEL.md`](./ADMIN_PANEL.md)  
**Target Benchmarks:** Postmark (ActiveCampaign), Twilio SendGrid, Sinch Mailgun, Amazon SES, Brevo, KumoMTA Ops  
**Regulatory Scope:** SOC 2 Type II, ISO 27001, GDPR, Indonesia UU PDP (Law No. 27/2022), PSE Komdigi (PP 71/2019), Coretax PMK 131/2024  

---

## 1. Executive Summary & Industry Benchmark

Running an Email Service Provider (ESP) is fundamentally different from running ordinary B2B SaaS. A single compromised tenant or unvetted spammer can poison **shared IP reputation**, trigger a **Spamhaus ZEN** listing, push **Google/Yahoo spam complaint rates above 0.3%**, and take down delivery for hundreds of paying customers within minutes. Conversely, an over-privileged or careless internal support agent with raw database/MIME access creates a direct **UU PDP / GDPR data breach** vector.

### How Tier-1 ESPs Structure Internal Operations

| Dimension | Postmark | Twilio SendGrid | Sinch Mailgun | **Send-It Target Standard** |
| :--- | :--- | :--- | :--- | :--- |
| **Account Onboarding & Vetting** | Aggressive human + heuristic upfront vetting; strict separation of Transactional vs. Broadcast streams | ML-driven automated risk scoring at massive free-tier scale; progressive sandbox limits | Developer/OEM focus; parent-child subaccount isolation + list hygiene validation at onboarding | **Progressive Trust Tiers (`T0`–`T4`)** + Signup Fraud Scoring + Domain Approval Gate + Stream Separation |
| **Abuse & Quarantine Handling** | Proactive manual review before IPs get dirty; fast suspension | Automated suspension loops + massive ARF/FBL complaint ingestion | Subaccount-level quarantine & dynamic IP pool isolation | **4-Layer Send-It Guard** (Rust real-time + Python AI bilingual `ID`/`EN` adjudicator) + Safe MIME Sandbox + Auto-Freeze Breaker |
| **MTA & Deliverability Ops** | Curated pristine shared IP clusters | Tiered shared/dedicated pools + automated remediation | Programmable IP pools + bounce classification | **Native Linux KumoMTA + AWS SES Hybrid**: live queue control (`kcli`), Lua traffic shaping, 30-day warmup, RBL auto-drain to SES |
| **Internal Access Security** | Strict internal staff gating | Internal RBAC + ticket-bound support access | Scoped ops roles + audit trail | **Dynamic RBAC (`Explicit Deny > Allow > Default Deny`) + SDUI Menus + TOTP/Step-Up MFA + Maker-Checker (Four-Eyes) + SHA-256 Audit Chain** |
| **Regional / Legal Compliance** | US/EU GDPR | Global SOC 2 / GDPR | Global SOC 2 / GDPR | **Indonesia/SEA + Global**: UU PDP 3×24h Breach SLA & DSAR Portal, PSE Komdigi takedowns, Coretax PMK 131/2024 11% PPN e-Faktur |

---

## 2. Current Send-It Implementation Status (Synced with Codebase)

All 3 implementation waves plus multi-page Next.js routing (`60fee26`), Hosted Mailbox Oversight (`7caf483`), and Unbypassable Guard Safety Floor (`b17a987`) are live across `services/go/internal/modules/` and `apps/web/src/app/admin/`:

| Capability Area | Current Status in Repo | Remaining External Infra / Production Hooks |
| :--- | :--- | :--- |
| **Admin Auth, TOTP MFA, Step-Up MFA, Revocable Sessions, Global IP CIDR** | **Live (Backend + `/admin/security`)** (`modules/adminauth`, `SecurityCenterPanel.tsx`) | Browser WebAuthn CBOR/COSE ceremony (`S1-15`) |
| **Dynamic RBAC (`Deny > Allow > Default Deny`), SDUI Menus & Four-Eyes Approvals** | **Live (Backend + `/admin/rbac`, `/admin/menus`, `/admin/approvals`)** (`modules/rbac`, `modules/governance`) | ABAC region scoping (future) |
| **Domain Onboarding Approvals & Brand Lookalike Check** | **Live (Backend + `/admin/domains`, `/admin/kyc`)** (`modules/domainonboarding`, `modules/compliance`) | Live BIMI/VMC external CA fetch |
| **SHA-256 Tamper-Evident Audit Chain & SIEM Export** | **Live (Backend + `/admin/audit`)** (`modules/enterprise`) | External SIEM push connector |
| **Tenant 360° & 15m TTL JIT Impersonation ("Ghosting")** | **Live (Backend + `/admin/tenants`)** (`POST /v1/admin/tenants/{id}/impersonate`) | Automated customer notification email hook |
| **Abuse Desk, Global Quarantine & Python AI Adjudicator** | **Live (Backend + `/admin/abuse`)** (`modules/messaging`, `services/python/ai-adjudicator`) | Live ONNX model weights (`S3-02`) |
| **Guard Policy Studio, Hard Safety Floor & Global Suppression Registry** | **Live (Backend + `/admin/guard-studio`)** (`modules/governance`, `guard/safety_floor.go`, `httpapi/guard_policy.go`) | Live URLhaus/PhishTank/50k DEA sync feeds |
| **Hosted Mailbox Oversight (`/admin/mailboxes`)** | **Live (Backend + `/admin/mailboxes`)** (`modules/mailbox`, Step-Up MFA suspend/quota resize) | Live Dovecot `doveadm` RPC bridge |
| **MTA Fleet, Dedicated IP Pools, Warmup, RBL, KumoMTA Queues & Shaping** | **Live (Backend + `/admin/mta`, `/admin/queues`)** (`modules/ippool`, `modules/deliverability`, `modules/compliance`, `infra/kumomta/init.lua`) | Live Google Postmaster / MS SNDS OAuth polling |
| **Emergency Kill Switches, Feature Flags & Ticket-Bound Quota Overrides** | **Live (Backend + `/admin/killswitches`)** (`modules/governance`) | CLI break-glass binary wrapper |
| **Global Message Trace & Webhook DLQ Replay** | **Live (Backend + `/admin/trace`)** (`modules/messaging`, `modules/webhooks`) | Live remote MX raw SMTP wire transcript capture |
| **Dual-Currency Billing, Dunning, Chargebacks & Coretax e-Faktur** | **Live (Backend + `/admin/billing`)** (`modules/billing`, `modules/enterprise`) | Live Midtrans Snap / Xendit / Stripe Checkout redirect creation |
| **UU PDP 3×24h Breach Tracker, Cascading DSAR & PSE Komdigi Legal Holds** | **Live (Backend + `/admin/privacy`)** (`modules/compliance`) | Automated external regulator export templates |

---

## 3. Complete 16-Module Internal Admin Panel Taxonomy

Organized into **6 Operational Pillars**, designed so every module binds cleanly to Send-It's existing **Server-Driven Menu (SDUI)** engine and **Dynamic RBAC** permission graph.

```mermaid
flowchart LR
    subgraph P1["1. Executive & SRE"]
        M1["Executive Ops KPIs"]
        M2["Emergency Kill Switches"]
        M3["Feature Flags & Quotas"]
    end
    subgraph P2["2. Trust & Safety"]
        M4["KYC & Risk Vetting"]
        M5["Domain Approvals"]
        M6["Abuse & Quarantine Desk"]
        M7["Guard Policy & Suppressions"]
    end
    subgraph P3["3. Deliverability & MTA"]
        M8["KumoMTA Queues & Shaping"]
        M9["IP Pools & Warmup"]
        M10["Postmaster / SNDS / RBL Radar"]
    end
    subgraph P4["4. Support Workbench"]
        M11["Tenant 360 & JIT Ghosting"]
        M12["Message Trace & Webhook DLQ"]
    end
    subgraph P5["5. FinOps & Tax"]
        M13["Billing, Dunning & Chargebacks"]
        M14["Coretax e-Faktur (PMK 131)"]
    end
    subgraph P6["6. Governance & Legal"]
        M15["Maker-Checker, RBAC & Security"]
        M16["UU PDP / DSAR / Incident Comms"]
    end
```

---

### Pillar 1 — Executive Ops, SRE & Emergency Controls

#### Module 1: Executive Ops Command Center *(Live — Expandable)*
- **Live Platform Pulse:** Real-time accepted/delivered/deferred/bounced emails per second, queue backlog depth across KumoMTA nodes, and Guard block/quarantine ratio.
- **ISP Compliance Gauges:** Platform-wide and worst-offender 24h **Spam Complaint Rate** (green `< 0.08%`, amber `0.08–0.15%`, red `> 0.25%` ahead of Google/Yahoo's `0.30%` enforcement cliff) and **Hard Bounce Rate** (threshold `< 2.0%`).
- **Actionable Queues:** Live counter badges for pending Domain Reviews, pending KYC Vettings, open Quarantine Alerts, pending Maker-Checker Approvals, and active RBL Listings.

#### Module 2: Emergency Kill Switches & Traffic Circuit Breakers *(High-Priority New)*
- **Global & Scoped Brakes (Sub-second Propagation `< 5s`):**
  - *Pause All Broadcast / Marketing Traffic* while keeping high-priority Transactional (OTP, password reset, receipts) flowing.
  - *Force Global Egress Failover* (`KumoMTA Native Linux → AWS SES Overflow`) during datacenter network degradation or IP blocklist emergencies.
  - *Emergency Pause by Target MX* (e.g., pause delivery to `*.outlook.com` while investigating a Microsoft SNDS Yellow/Red drop).
  - *Instant Tenant / API Key / Template Burn* — revokes keys, drops queued messages, and locks workspace in one transaction.
- **Safety Invariants:** Exempt from stale-flag cleanup, requires **Step-Up MFA** (and optional Four-Eyes confirmation for global switches), and ships with a documented **CLI break-glass override** in case the web UI is unreachable during an outage.

#### Module 3: Feature Flags, Rate Limits & Per-Tenant Quota Overrides *(New)*
- **Scoped Rollouts:** Enable beta capabilities (e.g., AI Phishing Adjudicator v2, Dedicated IP Auto-Warmup, Inbound MIME Routing, BYOIP) by `workspace_id`, `trust_tier`, `plan`, or `region` (`id-jkt` / `sg-sin` / `eu-fra`).
- **Custom Quota Overrides:** Temporary or contractual overrides for daily sending caps, per-second GCRA burst limits, max batch size, and attachment size limits — with mandatory **Jira/Ticket ID** and **expiration timestamp** so temporary boosts automatically revert.
- **Stale Flag Hygiene:** Automatic warnings for flags untouched at 100% for `> 90 days`.

---

### Pillar 2 — Trust & Safety, KYC & Abuse Desk

#### Module 4: Tenant KYC, Risk Scoring & Account Vetting Queue *(New)*
- **Automated Signup Fraud Score (`0–100`):** Evaluates signup IP reputation (datacenter/VPN/Tor exit node), disposable signup email domain, payment card BIN vs. billing country mismatch, website liveness/domain age (`WHOIS`), and brand keyword similarity.
- **Progressive Trust Tier Lifecycle (`T0` Sandbox → `T1` Probation → `T2` Verified → `T3` Trusted → `T4` Enterprise):**
  - Displays KYC documents (Indonesia NIB / NPWP / Corporate Deed or Global Business Verification), intended use case (transactional vs. marketing), and expected monthly volume.
  - 1-click **Approve & Graduate Tier**, **Request More Info (Hold)**, or **Reject & Ban Fingerprint** (blocks email domain, payment fingerprint, and signup ASN).
- **Agency / OEM Subaccount Cascade:** Visualizes parent-child workspace hierarchies so a rogue subaccount can be quarantined without penalizing healthy sibling subaccounts—while alerting when >20% of a parent's subaccounts show abuse.

#### Module 5: Domain Onboarding & DNS Governance *(Live — Expandable)*
- *Already Live:* Cross-workspace queue, live SPF/DKIM/DMARC/MX checklist, staging DNS override, pool assignment, `T0→T1` promotion, reject, emergency suspend.
- **Next-Level Enhancements:**
  - **Brand Impersonation / Lookalike Detector:** Flags domains visually confusable with protected brands (Indonesian banks like BCA/Mandiri/BRI, marketplaces, Google/Apple) using Levenshtein/homoglyph scoring before approval.
  - **BIMI & VMC Certificate Inspector:** Validates SVG Tiny PS logo + Verified Mark Certificate readiness for enterprise senders.
  - **DKIM Hygiene Monitor:** Flags 1024-bit legacy keys or keys older than 180 days without rotation.

#### Module 6: Abuse Desk, Quarantine & AI Adjudication Workbench *(Backend Ready → Build UI)*
- **Unified Global Quarantine Queue:** Filter across all tenants by Risk Score, Guard Layer trigger (`L1 Velocity`, `L2 Hygiene`, `L3 Spam/DNS`, `L4 AI Phishing`), language (`ID` / `EN`), and age.
- **Safe Sandboxed Forensics Viewer:**
  - Renders stripped HTML preview (CSP-sandboxed, zero remote image/pixel loading, zero JS execution), raw RFC 5322 headers (`Authentication-Results`, `Received`, `X-SendIt-Guard`), extracted URLs cross-checked against Safe Browsing / PhishTank / newly-registered domain age, and SHA-256 hashes of attachments.
- **AI Adjudicator Cockpit:** Trigger or review Python FastAPI LLM verdicts with confidence score, highlighted Indonesian/English phishing phrases (e.g., *undian berhadiah*, *akun diblokir*, fake invoice lures), and analyst override feedback loop to improve future detection.
- **1-Click Mitigation Bar:** `Release Message`, `Confirm Block & Add to Training Set`, `Throttle Workspace (50%)`, `Freeze Workspace`, or `Unfreeze Circuit Breaker` (requires Step-Up MFA + root-cause note).
- **External Abuse & ARF/FBL Ticket Inbox:** Ingests `abuse@send-it.io` emails, ISP ARF (RFC 5965) spam reports, and Spamhaus/Netcraft takedowns, automatically linking each complaint back to `workspace_id`, `campaign_id`, and `api_key_prefix`.

#### Module 7: Send-It Guard Policy Studio & Global Suppression Registry *(New)*
- **Live Guard Policy Studio:**
  - Tune Rust `guard-engine` / Rspamd score thresholds (Pass / Quarantine / Hard Block), edit custom regex/keyword/URL patterns, and maintain global domain/ASN blocklists without recompiling or redeploying binaries.
  - **Shadow / Dry-Run Mode:** Test a new anti-spam rule against live traffic for 24h to measure false-positive rate before flipping it to `ENFORCE`.
- **Global Suppression Registry:**
  - Search any recipient email across the platform to see *why* it is suppressed (Hard Bounce `550 5.1.1`, FBL Spam Complaint, Known Spam Trap, Role-Address Policy, or Tenant Unsubscribe).
  - Audited **Delist / Override** workflow (restricted to T&S Leads with Step-Up MFA; permanently blocks delisting verified spam traps).

---

### Pillar 3 — Deliverability & Native Linux MTA Operations

#### Module 8: KumoMTA Live Queue Inspector & Traffic Shaping Console *(New)*
- **Live `kcli` / `ktop` Web Bridge:** Real-time visibility into Native Linux KumoMTA nodes (`deliveries/sec`, `receptions/sec`, `transient_failures/sec`, `permanent_failures/sec`, spool disk utilization).
- **Dynamic Queue Explorer (`campaign:tenant@routing_domain`):**
  - Inspect ready vs. scheduled queues, group by destination ISP (`gmail.com`, `outlook.com`, `yahoo.com`, `telkom.net`, corporate MX), and drill into exact deferral SMTP responses (`421 4.7.28 Rate limited`).
  - **Queue Operations:** Suspend queue, resume queue, force-flush retry, or safely drop/bounce poisoned spam queues before they damage IP reputation.
- **Live Traffic Shaping & Bounce Reclassification:**
  - Adjust max concurrency, messages/connection, and hourly send caps per ISP/MX pool (writes validated Lua policy snippets & triggers hot-reload).
  - Override ambiguous ISP bounce codes (e.g., reclassify temporary greylist `554` into soft deferral so valid recipients aren't wrongly permanently suppressed).

#### Module 9: IP Pools, 30-Day Warmup & Automated Failover Center *(Backend Ready → Build UI)*
- **Pool Topology Manager:** View all Shared Pools (`transactional-clean`, `probation-t1`, `marketing-standard`), Dedicated IPs, and Enterprise BYOIP (`/24` BGP) blocks with rDNS/PTR & FCrDNS validation badges.
- **Automated Warmup Tracker:** Visual 30-day ramp schedule per IP with daily target vs. actual sent, ISP breakdown, and automatic hold/rollback if soft bounces spike.
- **1-Click IP Quarantine & Drain:** Instantly move traffic off a degraded IP to a clean reserve IP or AWS SES overflow and export updated KumoMTA Lua egress configs.

#### Module 10: Deliverability Intelligence Radar *(Backend Partial → Expand)*
- **Google Postmaster Tools (API v2):** Daily domain reputation (`HIGH`/`MEDIUM`/`LOW`/`BAD`), spam complaint rate via `Feedback-ID` header, SPF/DKIM/DMARC pass rates, and TLS encryption ratio per customer domain.
- **Microsoft SNDS & JMRP Telemetry:** Daily IP color rating (`Green`/`Yellow`/`Red`), filter results, and **Spam Trap Hit** alarms linked directly to the offending tenant's campaign.
- **Blocklist (RBL) Watchdog & Delisting Tracker:** Automated 15-minute scans against Spamhaus ZEN/DBL, Barracuda, SpamCop, SORBS, and Invaluement—auto-draining listed IPs and tracking delisting ticket status until cleared.
- **DMARC RUA/RUF Spoofing Monitor:** Cross-tenant view of unauthorized third-party senders attempting to spoof verified customer domains.

---

### Pillar 4 — Customer Support & Developer Diagnostics Workbench

#### Module 11: Tenant 360° & Controlled JIT Impersonation *(Partial → Expand)*
- **Universal Omnibox Search:** Instant jump by `workspace_id`, customer email, API key prefix (`sk_live_xxxx`), sending domain, dedicated IP, `Message-ID`, or invoice number.
- **Tenant 360° Single Pane:** Plan & billing standing, Trust Tier (`T0–T4`), 7-day volume/bounce/complaint sparkline, verified domains, active API keys (metadata only — never raw secrets), active webhooks, Guard freeze state, and recent audit events.
- **Safe L1 Support Actions:** Resend verification email, clear transient rate-limit bucket, extend sandbox trial by 7 days, or trigger DNS re-check—without giving L1 destructive privileges.
- **Hardened JIT Impersonation ("Ghosting"):**
  - Already enforces `admin:tenants:impersonate` + Step-Up MFA + 15m TTL + `ticket_ref` & `reason`.
  - *Enhancements:* **Read-Only vs. Write Impersonation modes**, automatic PII masking (redact recipient emails/billing card digits unless explicitly elevated), watermarked persistent banner, and optional automated transparency email to the Workspace Owner.

#### Module 12: Global Message Trace, SMTP Transcript & Webhook DLQ Debugger *(New)*
- **End-to-End Message Trace:** Enter a `Message-ID` or recipient email to inspect the exact timeline:
  1. `Ingested` (HTTP API key prefix or SMTP STARTTLS session ID + source IP)
  2. `Guard Evaluated` (L1–L4 latency in ms, spam score, verdict, triggered rules)
  3. `Signed & Queued` (DKIM selector, egress IP pool, KumoMTA queue name)
  4. `MTA Delivery Attempt(s)` (full raw remote MX SMTP transcript: `EHLO`, `STARTTLS`, `MAIL FROM`, `RCPT TO`, remote response `250 2.0.0 OK` or `550 5.7.26 DMARC fail`)
  5. `Post-Delivery Events` (Delivered, Open, Click, Bounce, FBL Complaint, Webhook status)
- **Webhook Dead-Letter Queue (DLQ) Inspector & Replay:**
  - View failing customer webhook endpoints across the platform, inspect HTTP status codes/response bodies/latencies, pause broken endpoints burning worker threads, and **bulk-replay failed events** by workspace and time window once the customer fixes their server.

---

### Pillar 5 — Finance, Billing & Indonesia Tax Ops (FinOps)

#### Module 13: Dual-Currency Billing, Dunning & Chargeback Fraud Desk *(Backend Ready → Build UI)*
- **Revenue & Usage Metering:** Platform MRR/ARR broken down by currency (`IDR` via Midtrans/Xendit and `USD` via Stripe), overage billing meters, and top bandwidth/volume consumers (margin protection against low-plan abusers).
- **Billing Ops Actions (Maker-Checker Protected):** Manual plan upgrades/downgrades, pro-rated credit notes, overage waivers, invoice voiding, and grace-period extensions for enterprise bank transfers (Virtual Account / Wire).
- **Dunning & Chargeback Auto-Freeze:** Tracks failed recurring invoices and **immediately triggers a Trust & Safety hold** whenever a Stripe/Midtrans chargeback or fraud dispute webhook fires (stolen credit cards are a #1 vector for spammer signups).

#### Module 14: Indonesia Coretax e-Faktur & Tax Reconciliation Console *(Backend Ready → Build UI)*
- **PMK 131/2024 Compliance Engine:** Automatically calculates effective **11% PPN** (`DPP Nilai Lain = 11/12 × Subtotal`, `PPN = 12% × DPP Nilai Lain`) for non-luxury digital SaaS services in Indonesia.
- **PKP Customer Tax Profiles:** Validate customer 16-digit NPWP / NIK, company legal name, and tax address; flag incomplete tax profiles prior to month-end closing.
- **Coretax Batch Export & Status Tracker:** Generate Coretax-compatible XML/CSV e-Faktur batches, track uploaded *Nomor Seri Faktur Pajak (NSFP)* status (`Draft` → `Uploaded` → `Approved` → `Cancelled/Replacement`), and issue *Nota Retur* / credit memo adjustments.

---

### Pillar 6 — Governance, Security & Legal Compliance

#### Module 15: Maker-Checker (Four-Eyes Approval), Dynamic RBAC, SDUI Menus & Zero-Trust Security *(Core Live → Add Four-Eyes)*
- *Already Live:* Dynamic RBAC (`Explicit Deny > Explicit Allow > Default Deny`), Runtime Custom Roles & Menu Builder, PBKDF2-HMAC-SHA256 + RFC 6238 TOTP MFA, 5-attempt 15m lockout, Revocable HMAC Sessions, Step-Up MFA (`15m`), Global IP CIDR Allowlist.
- **New — Maker-Checker (Four-Eyes Approval Queue):**
  - High-blast-radius mutations enter a `PENDING_APPROVAL` queue instead of executing immediately:
    - Granting `super_admin` or `admin:rbac:manage` privileges
    - Activating a Global Traffic Kill Switch or Global SES Failover
    - Issuing billing credits/refunds above threshold (e.g., `> Rp 5,000,000` or `> $300`)
    - Unfreezing a Workspace burned for phishing/spam-trap hits
    - Deleting/modifying Global Suppression entries for verified complaints
  - **Strict Segregation of Duties:** Backend enforces `checker_admin_id != maker_admin_id`, displays exact `before → after` diff, requires fresh Step-Up MFA from the Checker, and auto-expires unapproved requests after **24 hours**.
- **Security Hardening Roadmap:** FIDO2 / WebAuthn Hardware Passkeys (YubiKey / Touch ID) alongside TOTP, per-admin IP CIDR overrides, and real-time SIEM webhook streaming (Datadog / Wazuh / Elastic).

#### Module 16: UU PDP / GDPR Privacy Ops, Legal Hold & Incident Comms *(New)*
- **Indonesia UU PDP Article 46 — 3×24 Hour (72h) Breach Response War Room:**
  - When a security incident affecting personal data is declared, starts a live **72-hour statutory countdown clock**, tracks affected workspaces/data categories, and generates pre-approved bilingual (`ID`/`EN`) notification drafts for:
    1. Affected Data Subjects (plain Indonesian)
    2. Indonesia Data Protection Authority / Komdigi & BSSN (PP 71/2019)
    3. Enterprise B2B Customer Data Controllers (per SaaS DPA obligations)
- **DSAR (Data Subject Access & Erasure) Queue:** Tracks inbound Access, Rectification, Portability, and Right-to-be-Forgotten requests across tenants, triggers cryptographic erasure across primary stores + suppression anonymization, and issues a timestamped **Certificate of Erasure**.
- **PSE Komdigi Takedown & Legal Hold Vault:** Logs government/court takedown notices or law enforcement preservation orders; places a **Legal Hold** flag on specific workspaces/messages so retention cron jobs cannot purge forensic evidence.
- **Incident & Status Page Publisher:** Publish real-time maintenance windows or degradation banners (`Operational` / `Degraded` / `Major Outage`) to both the public status page and the customer `/console` top banner directly from `/admin`.

---

## 4. Maker-Checker + Step-Up MFA + Kill Switch Execution Flow

```mermaid
sequenceDiagram
    actor Maker as Admin A (Maker)
    participant API as Go ingest-api (/v1/admin)
    participant Queue as Approval Queue (24h TTL)
    actor Checker as Admin B (Checker)
    participant Audit as SHA-256 Audit Chain

    Maker->>API: POST /v1/admin/killswitches/global-ses-failover
    API->>API: Validate Session + IP CIDR + RBAC + Step-Up MFA
    API->>Queue: Create ApprovalRequest (status=PENDING, maker=AdminA, expires=+24h)
    API->>Audit: Append("approval.created", diff_payload)
    API-->>Maker: 202 Accepted {approval_id, status: "pending_second_approver"}

    Note over Queue,Checker: Admin A CANNOT approve own request (403 self_approval_forbidden)

    Checker->>API: POST /v1/admin/approvals/{id}/approve (with fresh TOTP)
    API->>API: Verify Checker != Maker + Checker RBAC + Step-Up MFA
    API->>API: Execute Target Mutation Atomically (<5s propagation)
    API->>Queue: Mark EXECUTED (checker=AdminB, executed_at=now)
    API->>Audit: Append("approval.executed", maker=AdminA, checker=AdminB)
    API-->>Checker: 200 OK {status: "executed"}
```

---

## 5. Proposed RBAC Permission Catalog Expansion

Building directly onto the base permissions in [`services/go/internal/modules/rbac/engine.go`](../services/go/internal/modules/rbac/engine.go):

| Module | New Permission Slug | Step-Up MFA | Four-Eyes? | Intended Role(s) |
| :--- | :--- | :---: | :---: | :--- |
| **Kill Switches** | `admin:killswitch:read` | No | No | `super_admin`, `deliverability_ops`, `trust_safety_lead` |
| **Kill Switches** | `admin:killswitch:execute` | **Yes** | **Yes** | `super_admin`, `deliverability_ops` (scoped) |
| **Feature Flags** | `admin:flags:read` / `admin:flags:manage` | Manage | No | `super_admin`, `deliverability_ops` |
| **KYC Vetting** | `admin:kyc:read` / `admin:kyc:decide` | Decide | No | `trust_safety_lead`, `support_readonly` (read) |
| **Guard Studio** | `admin:guard_rules:read` / `admin:guard_rules:manage` | **Yes** | Optional | `trust_safety_lead`, `super_admin` |
| **Suppressions** | `admin:suppressions:read` / `admin:suppressions:delist` | **Yes** | Traps=Blocked | `trust_safety_lead`, `deliverability_ops` |
| **KumoMTA Live** | `admin:queues:read` / `admin:queues:mutate` | **Yes** | Drop=Yes | `deliverability_ops`, `super_admin` |
| **Message Trace** | `admin:trace:read` / `admin:webhooks:replay` | No | No | `support_readonly` (trace), `trust_safety_lead`, `deliverability_ops` |
| **Approvals** | `admin:approvals:read` / `admin:approvals:approve` | **Yes** | Enforced | `super_admin`, department leads |
| **Privacy / Legal** | `admin:privacy:read` / `admin:privacy:manage` | **Yes** | Breach=Yes | `dpo_compliance` (new seeded role), `super_admin` |
| **Status / Comms** | `admin:incidents:publish` | No | No | `deliverability_ops`, `super_admin` |

*Recommended New Seeded Role:* **`dpo_compliance` (Data Protection Officer / Legal)** — grants `admin:overview:read`, `admin:privacy:*`, `admin:audit:*`, `admin:tenants:read`, with explicit deny on `admin:mta:manage` and `admin:billing:manage`.

---

## 6. Recommended Phased Implementation Roadmap

### Wave 1 — Complete Existing Operational Panels (**Implemented**)
*Closes the placeholder views already visible in the `/admin` sidebar and adds daily support diagnostics.*
1. **[Done] Abuse & Quarantine Workbench UI + Cross-Tenant Admin APIs** (`AbuseDeskPanel.tsx`, `/v1/admin/abuse/*`: safe zero-script HTML/text forensics preview, Python AI adjudicator trigger, release/block, workspace circuit-breaker freeze/unfreeze with Step-Up MFA).
2. **[Done] MTA Fleet, IP Pools, Warmup & RBL Watchdog Admin Panel** (`MtaFleetPanel.tsx`, `/v1/admin/mta/*`: live IPv4 pool table, dedicated IP provisioning, 30-day warmup step, SES drain, concurrent DNSBL scanner with auto-drain, KumoMTA Lua policy JSON export).
3. **[Done] Revenue, Subscriptions & Indonesia Coretax e-Faktur Admin Panel** (`BillingOpsPanel.tsx`, `/v1/admin/billing/*`: dual-currency IDR/USD MRR, plan/status override with `chargeback_frozen` automatic sending lock, PMK 131/2024 Kode 04 Coretax e-Faktur CSV generator).
4. **[Done] Tenant 360° & Global Message Trace / Webhook DLQ Debugger** (`TenantTracePanel.tsx`, `/v1/admin/tenants`, `/v1/admin/trace/messages`, `/v1/admin/webhooks/*`: omnibox workspace search, Trust Tier `T0–T4` editor, JIT impersonation, cross-tenant message trace, failed webhook DLQ replay & endpoint pause/resume).

### Wave 2 — Enterprise Safety Guardrails & Policy Control (**Implemented**)
*Eliminates single-admin blast radius and unlocks real-time operations without redeployments.*
5. **[Done] Maker-Checker (Four-Eyes Approval Queue)** (`internal/modules/governance`, `ApprovalsPanel.tsx`, `/v1/admin/approvals/*`: strict `checker != maker` enforcing `403 self_approval_forbidden`, 24h auto-expiry TTL, before/after diff viewer, Step-Up MFA atomic execution).
6. **[Done] Emergency Kill Switches & Feature Flags / Quota Overrides** (`KillSwitchFlagsPanel.tsx`, `/v1/admin/killswitches/*`, `/v1/admin/flags*`, `/v1/admin/quotas*`: live broadcast pause, global AWS SES failover via Four-Eyes, target MX pause, prerequisite-validated feature flags with stale `>90d` alerts, time-boxed per-tenant quota overrides).
7. **[Done] Send-It Guard Policy Studio & Global Suppression Manager** (`GuardStudioPanel.tsx`, `/v1/admin/guard-studio/*`, `/v1/admin/suppressions`: live Guard thresholds & Go RE2 rules evaluated in `processSingleEmail` with safe `shadow` dry-run hit stream before flipping to `enforce`, plus audited global suppression delist permanently protecting `spam_trap` entries).

### Wave 3 — Tier-1 Scale, External Telemetry & Regional Compliance (**Implemented**)
*Brings Send-It to full SendGrid/Postmark parity plus Indonesia/SEA regulatory leadership.*
8. **[Done] Tenant KYC & Signup Risk Scoring Queue** (`internal/modules/compliance`, `KycVettingPanel.tsx`, `/v1/admin/kyc/*`: automated `0–100` fraud scoring, Indonesian & global brand homoglyph/Levenshtein lookalike detector, progressive `T0→T2/T3` graduation, reject & domain fingerprint ban).
9. **[Done] KumoMTA Live Queue & Traffic Shaping Studio + Google Postmaster v2 & Microsoft SNDS Radar** (`KumoRadarPanel.tsx`, `/v1/admin/queues*`, `/v1/admin/deliverability/*`: dynamic `campaign:tenant@mx` suspend/resume/flush/drop, per-MX rate/concurrency shaping with live Lua export, Postmaster 0.3% spam ceiling & SNDS spam-trap alarms).
10. **[Done] UU PDP 3×24h Breach War Room, DSAR SHA-256 Certificate Portal, PSE Komdigi Legal Hold, Public Status Publisher & FIDO2 Passkeys** (`PrivacyIncidentPanel.tsx`, `SecurityCenterPanel.tsx`, `/v1/admin/privacy/*`, `GET /v1/status`, `/v1/admin/security/passkeys*`, plus seeded `dpo_compliance` role & `dpo@send-it.io` persona).
