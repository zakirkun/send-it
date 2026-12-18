# System Flows & Operational Pipelines — Send-It

This document defines the end-to-end runtime flows, decision trees, state machines, and closed-loop feedback pipelines powering **Send-It**.

---

## 1. End-to-End Transactional Email Flow (API & SMTP -> Guard -> Hybrid MTA)

This flow covers the latency-critical synchronous ingestion path (`< 80ms` API p95) and asynchronous delivery path (`< 2.0s` p95 to ISP).

```mermaid
sequenceDiagram
    autonumber
    participant Client as Client App / SMTP Mailer
    participant Edge as ingest-api / smtp-ingress (Go)
    participant Redis as Valkey / Redis 8
    participant Guard as guard-engine (Rust)
    participant NATS as NATS JetStream
    participant Kumo as KumoMTA Egress (Rust + Lua)
    participant SES as AWS SES Relay (Fallback/Probation)
    participant ISP as Recipient MX (Gmail/Outlook/etc.)

    Client->>Edge: POST /v1/emails (or SMTP STARTTLS DATA)
    Edge->>Redis: Verify API/SMTP key hash + Idempotency-Key + IP allowlist
    alt Invalid Auth or Duplicate Idempotency-Key
        Edge-->>Client: 401 Unauthorized / 200 Existing message_id
    end

    Edge->>Guard: Evaluate Message (gRPC / Internal HTTP)
    Note over Guard,Redis: L1 Sequential (<3ms) -> L2, L3, L4 Parallel (<40ms)
    Guard->>Redis: Check GCRA Rate Limit + Trust Tier + Suppression Bloom
    par Parallel Content & Threat Inspection
        Guard->>Guard: L2: Syntax, DEA 50k list, Cached MX Check
        Guard->>Guard: L3: Rspamd /checkv2 + URLhaus/PhishTank/DBL + ClamAV
        Guard->>Guard: L4: In-process ONNX INT8 DistilBERT/DeBERTa Phishing Score
    end
    Guard-->>Edge: GuardVerdict (PASS | QUARANTINE | BLOCK | SUPPRESSED + scores)

    alt Verdict == BLOCK
        Edge->>NATS: Publish events.raw (guard_block) + Trust Penalty
        Edge-->>Client: 422 Unprocessable (guard_blocked + actionable symbols)
    else Verdict == SUPPRESSED
        Edge->>NATS: Publish events.raw (suppressed)
        Edge-->>Client: 202 Accepted (status: suppressed — skipped wire)
    else Verdict == QUARANTINE
        Edge->>NATS: Publish guard.quarantine (holds MIME in R2 for AI/Ops review)
        Edge-->>Client: 202 Accepted (status: quarantined, message_id)
    else Verdict == PASS
        Edge->>NATS: Publish tx.dispatch (durable replicated jetstream msg)
        Edge-->>Client: 202 Accepted (message_id, guard_score)
    end

    NATS->>Kumo: Consume tx.dispatch + Fetch DKIM key via Vault cache
    Kumo->>Kumo: Sign DKIM (2048-bit RSA) + Evaluate Lua Egress Pool Policy

    alt T0/T1 Probation OR Warmup Cap Reached OR Primary IP Degraded
        Kumo->>SES: Relay via TLS 1.3 Smart-Host (SES SMTP)
        SES->>ISP: Deliver over AWS SES IP
        ISP-->>SES: 250 OK (or 4xx/5xx)
        SES-->>NATS: Delivery/Bounce Event (via SNS Collector)
    else T2-T4 Warmed KumoMTA Pool
        Kumo->>ISP: Direct TLS SMTP Delivery (Clean Leased IPv4)
        ISP-->>Kumo: 250 2.0.0 OK (or 421/550 Bounce)
        Kumo-->>NATS: Real-time JSON Delivery Log
    end
```

---

## 2. Send-It 4-Layer Guard & AI Phishing Decision Pipeline

Every message passes through a deterministic, auditable decision tree before reaching any egress IP.

```mermaid
flowchart TD
    START(["Incoming Message (API / SMTP / Campaign)"]) --> L1{"Layer 1: Identity & Velocity\n(Redis GCRA + Trust Score)"}

    L1 -->|"Account Frozen / Hard Cap Exceeded"| V_BLOCK_L1["BLOCK / 429 Rate Limit\nLog Anomaly Alert"]
    L1 -->|"Compromised Key Spike Detected\n(New ASN + >10x Burst)"| V_QUAR_L1["AUTO-QUARANTINE + Freeze Key\nNotify Tenant Security Admin"]
    L1 -->|"Passed L1"| PAR["Run Layers 2, 3, 4 Concurrently"]

    subgraph ParallelChecks["Concurrent Inspection (< 40ms p95)"]
        direction LR
        L2["Layer 2: Recipient Hygiene\n- Tenant & Global Suppression\n- Syntax & MX Existence\n- DEA (Disposable) & Role Check"]
        L3["Layer 3: Spam, Auth & Malware\n- Rspamd Outbound (/checkv2)\n- DKIM/SPF/DMARC Pre-Flight\n- URLhaus/PhishTank/DBL\n- ClamAV Attachment Scan"]
        L4["Layer 4: AI Phishing Inspector\n- Quantized ONNX Transformer\n- Brand Impersonation & BEC\n- ID + EN Scam Pattern Score"]
    end

    PAR --> L2
    PAR --> L3
    PAR --> L4

    L2 --> AGG["Aggregate Risk & Policy Engine\n(Apply Tenant Guard Mode + Hard Safety Floor)"]
    L3 --> AGG
    L4 --> AGG

    AGG -->|"Recipient on Suppression List"| V_SUPP["SHORT-CIRCUIT: SUPPRESSED\nNo Wire Send, No Reputation Hit"]
    AGG -->|"Malware Hit OR Threat URL Hit\nOR AI Phish >= 0.85\nOR Rspamd >= 10.0 (Hard Floor)"| V_BLOCK["HARD BLOCK\n- Trust Score Penalty (-15)\n- 3 Blocks in 10m -> Auto-Freeze Key"]
    AGG -->|"Exceeds Mode Block Threshold\n(Strict/Balanced)"| V_BLOCK
    AGG -->|"Gray Zone (AI 0.55-0.84 OR\nRspamd 5.5-7.9 on T0-T2)"| V_QUAR["QUARANTINE QUEUE\nStore Encrypted MIME in R2"]
    AGG -->|"Clean (Below Thresholds)"| V_PASS["PASS TO MTA DISPATCH\nAttach Audit Metadata"]

    V_QUAR --> LLM["Async Python LLM Adjudicator\n(Context + Brand + Intent Analysis)"]
    LLM -->|"High Confidence Benign"| AUTO_REL{"Auto-Release Allowed?\n(T2+ & Non-Malware)"}
    AUTO_REL -->|"Yes"| V_PASS
    AUTO_REL -->|"No"| OPS["Trust & Safety / Tenant Review UI"]
    LLM -->|"Confirmed Phishing / Scam"| OPS_BLK["Confirm BLOCK\nUpdate Threat Intel + Retrain Rspamd Neural"]
    OPS -->|"Approved"| V_PASS
    OPS -->|"Rejected"| OPS_BLK
```

### Guard Threshold Matrix by Mode

| Signal | `strict` (T0/T1 Default) | `balanced` (T2/T3 Default) | `monitor_only` (T4 Enterprise) |
| :--- | :--- | :--- | :--- |
| **ClamAV Malware / URLhaus / PhishTank** | Hard Block | Hard Block | **Hard Block (Non-Bypassable)** |
| **AI Phishing Score** | `>= 0.70` Block / `0.50–0.69` Quarantine | `>= 0.80` Block / `0.55–0.79` Quarantine | `>= 0.92` Hard Block / `< 0.92` Log Only |
| **Rspamd Outbound Score** | `>= 6.0` Block / `4.5–5.9` Quarantine | `>= 8.0` Block / `5.5–7.9` Quarantine | `>= 12.0` Hard Block / `< 12.0` Log Only |
| **Disposable Recipient (DEA)** | Block (Mkt) / Flag (Tx) | Block (Mkt) / Allow (Tx) | Log Only |
| **Broken DKIM / DMARC Alignment** | Block on Broadcast | Block on Broadcast (>500) | Warn Only |

---

## 3. Message Lifecycle State Machine

```mermaid
stateDiagram-v2
    [*] --> accepted : API 202 / SMTP DATA Accepted
    accepted --> suppressed : Layer 2 Suppression Hit
    accepted --> blocked : Guard Hard Block (L1/L3/L4)
    accepted --> quarantined : Gray-Zone Risk Hold
    accepted --> queued : Guard Pass -> NATS Dispatch

    quarantined --> queued : LLM / Ops Approved Release
    quarantined --> blocked : Confirmed Phishing/Spam
    quarantined --> expired : Unreviewed > 24h TTL

    queued --> sent : KumoMTA / SES Handshake Started
    sent --> delivered : Remote MX 250 OK
    sent --> deferred : Remote MX 4xx (421/451 Temp Fail)
    deferred --> sent : Exponential Backoff Retry (up to 48h)
    deferred --> soft_bounced : Retry Window Exhausted (48h)
    sent --> hard_bounced : Remote MX 5xx Permanent (5.1.1/5.2.1)

    delivered --> opened : Tracking Pixel Loaded
    delivered --> clicked : Tracked Link Clicked
    delivered --> complained : ISP FBL / JMRP Spam Report
    delivered --> unsubscribed : RFC 8058 One-Click / Footer Click

    suppressed --> [*]
    blocked --> [*]
    expired --> [*]
    hard_bounced --> [*]
    soft_bounced --> [*]
```

---

## 4. Hybrid MTA Routing, Automated IP Warmup & ISP Failover Flow

This flow illustrates how Send-It achieves **Day-1 high deliverability** while seamlessly transitioning volume onto high-margin owned KumoMTA IP pools.

```mermaid
flowchart TD
    IN(["Message Enters KumoMTA Router"]) --> TIER{"Check Tenant Trust Tier"}

    TIER -->|"T0 Sandbox / T1 Probation"| SES_PROB["Route: pool_probation_ses\n(AWS SES Isolated Relay)"]
    TIER -->|"T2 / T3 Shared Plan"| STREAM{"Stream Type?"}
    TIER -->|"Scale / Enterprise Dedicated IP"| DED["Lookup pool_dedicated_tenant"]

    STREAM -->|"Transactional (Priority 1)"| TX_WARM["Evaluate pool_tx_shared_warm"]
    STREAM -->|"Broadcast / Marketing (Priority 2)"| MKT_WARM["Evaluate pool_mkt_shared_warm"]

    TX_WARM --> WARM_SLICE{"Warmup Staging Active?\n(Healthy T3 Traffic Slice)"}
    WARM_SLICE -->|"Yes & Within Daily ISP Cap"| STAGING["Route 2%-20% to pool_warmup_staging\n(Increment Redis warmup:ip:isp counter)"]
    WARM_SLICE -->|"No / Cap Reached"| HEALTH_CHK{"Primary Pool IP Health\n(RBL Clean & 421 Deferral < 15%?)"}

    MKT_WARM --> HEALTH_CHK
    DED --> DED_CAP{"Dedicated IP in Warmup?\nDaily ISP Cap Reached?"}
    DED_CAP -->|"Within Warmup Cap"| HEALTH_CHK
    DED_CAP -->|"Warmup Overflow Enabled"| TX_WARM
    DED_CAP -->|"Overflow Disabled"| REQUEUE["KumoMTA Pacing Queue\n(Wait for Next Hour/Day Window)"]

    HEALTH_CHK -->|"Healthy"| DIRECT["Direct KumoMTA TLS Delivery\n(Lua TSA Per-ISP Pacing)"]
    HEALTH_CHK -->|"RBL Hit OR ISP 421 Spike"| DRAIN["Auto-Drain Affected IP\nFire Alert to Deliverability Ops"]
    DRAIN --> FAILOVER["Instant Spillover to pool_failover_ses\n(Zero Dropped Transactional Emails)"]

    STAGING --> DIRECT
    DIRECT --> ISP(("Recipient ISP MX"))
    SES_PROB --> ISP
    FAILOVER --> ISP
```

### Automated 30-Day IP Warmup Schedule (Per New IPv4)
KumoMTA Lua TSA enforces gradual per-ISP daily ramp-up automatically using `ip_warmup_schedules`:
- **Days 1–5:** 50 -> 100 -> 250 -> 500 -> 1,000 emails/day (strictly highest-engagement T3 transactional & recent openers).
- **Days 6–14:** 2,000 -> 4,000 -> 8,000 -> 15,000 -> 30,000 emails/day (auto-pause if Gmail/Outlook deferral rate > 5% or complaint > 0.08%).
- **Days 15–30:** 50,000 -> 100,000 -> 250,000 -> 500,000+ emails/day -> graduates status from `warming` to `warm`.

---

## 5. Bounce, Feedback Loop (FBL), Auto-Suppression & Circuit Breaker Loop

Protecting shared and dedicated IP reputation requires **closed-loop automation within seconds** of an ISP signal.

```mermaid
sequenceDiagram
    autonumber
    participant ISP as Gmail / Outlook / Yahoo
    participant Collector as FBL & Bounce Collector (Go/Rust)
    participant Ingestor as event-ingestor (Rust)
    participant Redis as Valkey / Redis 8
    participant PG as PostgreSQL 17
    participant CH as ClickHouse
    participant WH as webhook-dispatcher (Go)
    participant Tenant as Tenant App & Dashboard

    alt Real-Time SMTP Bounce (550 5.1.1 / 5.7.26)
        ISP-->>Collector: KumoMTA JSON Log / AWS SES SNS Event
    else Async Feedback Loop (Outlook JMRP / Yahoo CFL ARF)
        ISP-->>Collector: ARF Complaint Email (Header Custom X-SendIt-Msg-ID)
    else Daily Reputation Telemetry
        ISP-->>Collector: Google Postmaster API v2 & Microsoft SNDS Poll
    end

    Collector->>Ingestor: Publish Normalized Event to NATS (events.raw)
    Ingestor->>Ingestor: Classify RFC 3463 Code (Hard vs Soft vs Policy/DMARC Block)

    par Storage & Webhook Fanout
        Ingestor->>CH: Bulk Batch Insert into email_events + mv_hourly_deliverability
        Ingestor->>WH: Enqueue Signed Webhook (email.bounced / email.complained)
        WH->>Tenant: POST Webhook (HMAC-SHA256 Signed)
    and Reputation & Hygiene Defense
        alt Hard Bounce (5.1.1 / 5.1.2 / 5.2.1) OR Spam Complaint (FBL)
            Ingestor->>PG: Insert suppression_entries (workspace + reason)
            Ingestor->>Redis: Update supp:bf & supp:set (Instant Suppression!)
        end
        Ingestor->>Redis: Increment Rolling 1h/7d Bounce & Complaint Counters
    end

    opt Circuit Breaker Triggered
        Note over Redis,PG: Hard Bounce > 5% (Warn) / > 10% (Pause)<br/>Complaint > 0.1% (Warn) / > 0.25% (Quarantine Mkt) / > 0.30% (Suspend Stream)
        Ingestor->>PG: Deduct Trust Score + Pause Active Campaign / Throttle Stream
        Ingestor->>Redis: Set trust:{workspace_id} throttled/frozen
        Ingestor->>WH: Fire guard.circuit_breaker_triggered Webhook + Ops Alert
    end
```

---

## 6. Marketing / Broadcast Campaign Execution Flow

```mermaid
flowchart LR
    DRAFT["1. Campaign Draft\n(Template + Segment + Stream)"] --> PREFLIGHT{"2. Mandatory Pre-Flight Guard Gate\n- SPF/DKIM/DMARC Check\n- Rspamd + AI Phish Scan\n- RFC 8058 Unsub Footer Check\n- Sample List Hygiene Audit"}

    PREFLIGHT -->|"Fail (Broken DKIM / High Spam /\n>15% Invalid List)"| FIX["Block Launch\nShow Actionable Fix Checklist"]
    PREFLIGHT -->|"Pass"| AB{"3. A/B Test Enabled?"}

    AB -->|"Yes"| SAMPLE["Send Variants A & B\nto 20% Sample Audience\nWait N Hours -> Pick Winner"]
    AB -->|"No"| FANOUT
    SAMPLE --> FANOUT

    FANOUT["4. Streaming Batch Fan-Out (Go)\n- Filter Suppression & Unsubscribes\n- Verify UU PDP Consent Status\n- Render Variables + Inject RFC 8058 Headers\n- Rewrite Tracking Links (Custom Domain)"] --> PACE["5. Paced Dispatch Queue\n(NATS mkt.dispatch)\nRespect throttle_per_minute\n& Live Complaint Circuit Breaker"]

    PACE --> GUARD_FAST["6. Fast-Path Guard\n(Cached Template Score +\nPer-Recipient L2 Hygiene)"] --> KUMO_MKT["7. KumoMTA Broadcast Pool\n(pool_mkt_shared_warm or Dedicated IP)"]

    KUMO_MKT --> UNSUB["8. Recipient Interaction\n- Opens/Clicks -> tracking-edge\n- RFC 8058 One-Click POST -> Instant Suppress\n- Preference Center -> Update Consent Ledger"]
```

---

## 7. Tenant Onboarding & Progressive Trust Tier (`T0` -> `T4`) State Machine

```mermaid
stateDiagram-v2
    [*] --> T0_Sandbox : User Signs Up\n(Signup Fraud Check Passed)
    note right of T0_Sandbox
        Score: 0-29
        Cap: 50/day (Verified test emails)
        Pool: pool_probation_ses
        Guard: Strict (100% L1-L4)
    end note

    T0_Sandbox --> T1_Probation : Verify Sending Domain (SPF/DKIM/DMARC)\n+ Verify Phone OR Add Payment Method
    note right of T1_Probation
        Score: 30-54
        Cap: 2,000/day (100/hr)
        Pool: pool_probation_ses
        Guard: Strict (100% L1-L4)
    end note

    T1_Probation --> T2_Standard : >= 7 Days Clean History\n(Bounce < 1.5%, Complaint < 0.08%, 0 Phish Blocks)\n+ Active Paid Plan
    note right of T2_Standard
        Score: 55-74
        Cap: Full Plan Quota
        Pool: KumoMTA Warm Shared Pools
        Guard: Balanced (Smart Sampled AI)
    end note

    T2_Standard --> T3_Trusted : KYB / NPWP Verified\n+ >= 30 Days Clean Metrics\n(Bounce < 0.8%, Complaint < 0.05%)
    note right of T3_Trusted
        Score: 75-89
        Priority TX Pool + Eligible for Dedicated IP
        Template Fast-Path Allowed
    end note

    T3_Trusted --> T4_Enterprise : Enterprise Contract + Security Audit\nDedicated Pool / BYOIP + Monitor Option

    T2_Standard --> T1_Probation : Bounce > 5% OR Complaint > 0.20%
    T3_Trusted --> T2_Standard : Sustained Reputation Drop
    T1_Probation --> Suspended : Confirmed Phishing Blast / AUP Violation
    T2_Standard --> Suspended : Repeated Hard Phishing Blocks
    Suspended --> T1_Probation : Manual Trust & Safety Appeal & Remediation
```

---

## 8. Dual-Currency Billing, Usage Metering & Indonesia VA/QRIS Renewal Flow

```mermaid
sequenceDiagram
    autonumber
    participant Usage as ingest-api / verifier-worker
    participant Redis as Valkey / Redis 8
    participant Billing as billing-worker (Go)
    participant PG as PostgreSQL 17
    participant ID_GW as Midtrans / Xendit (IDR)
    participant US_GW as Stripe Billing (USD)
    participant Org as Customer Organization

    loop Every API Send / Verification
        Usage->>Redis: HINCRBY meter:{workspace}:{YYYYMM} tx_emails_sent 1
        Usage->>Redis: Check Plan Quota (Hard cap Free / Overage allowed Paid)
    end

    loop Every 60 Seconds
        Billing->>Redis: Flush Delta Counters
        Billing->>PG: Upsert usage_meters
    end

    alt Global USD Organization (Stripe Auto-Charge)
        Billing->>US_GW: Report Overage Usage Record before Cycle End
        US_GW->>Org: Auto-Charge Card/ACH + Stripe Tax
        US_GW-->>Billing: Webhook invoice.paid -> Update billing_invoices
    else Indonesia IDR Organization (Midtrans VA/QRIS or Xendit Tokenized E-Wallet)
        alt Tokenized E-Wallet / Card Auto-Debit
            Billing->>ID_GW: Trigger Recurring Charge (Subtotal + Overage + 11% Effective PPN)
            ID_GW-->>Billing: Webhook settlement -> Mark Paid + Queue e-Faktur Data
        else Manual Push-Payment (BCA/Mandiri/BNI VA or QRIS)
            Billing->>ID_GW: Generate Dynamic VA / QRIS Invoice at D-7 before Renewal
            Billing->>Org: Send Invoice Email (via Send-It!) at D-7, D-3, D-1
            Org->>ID_GW: Pay via Mobile Banking VA / QRIS Scan
            ID_GW-->>Billing: Webhook settlement -> Mark Paid + Extend Period
            opt Unpaid at Cycle End
                Billing->>PG: Enter 3-Day Grace Period (Keep TX OTPs alive, pause MKT blasts!)
                Note over Billing,Org: Prevents breaking production apps while prompting renewal
            end
        end
    end
```

---

## 9. Hosted Mailbox Send & Receive Guard Safety Pipeline

Every hosted mailbox send (`/v1/mailboxes/{id}/send`) and receive (`/v1/mailboxes/receive`) passes through the **In-Process Hard Safety Floor (`safety_floor.go`)** and **Fail-Closed / Fail-Safe Policy (`guard_policy.go`)** — guaranteeing zero unchecked outbound traffic and zero dangerous payloads landing in Inbox.

```mermaid
flowchart TD
    subgraph Outbound["Hosted Mailbox Outbound Send (Fail-Closed)"]
        MS["POST /v1/mailboxes/{id}/send"] --> M_CHK{"Mailbox Active &\nWorkspace Not AdminFrozen?"}
        M_CHK -->|"Suspended / Frozen"| M_ERR["403 / 422 Refused"]
        M_CHK -->|"Active"| FLOOR_O["1. In-Process Hard Safety Floor\n(APK/EXE, <script>, Threat URLs, EN/ID Phish)"]
        FLOOR_O -->|"Hard Floor Hit"| M_BLK["422 HARD BLOCK\n(Never bypassable)"]
        FLOOR_O -->|"Clean"| ENG_O["2. External 4-Layer Guard Engine\n+ Admin Policy Studio"]
        ENG_O -->|"Engine Unreachable"| M_503["503 FAIL-CLOSED\n(Refuse Dispatch)"]
        ENG_O -->|"Block / Quarantine"| M_HOLD["Block (422) or Quarantine Queue"]
        ENG_O -->|"Pass"| MTA_O["Sign DKIM & Dispatch via MTA\nSave Copy to Maildir Sent"]
    end

    subgraph Inbound["Hosted Mailbox Inbound Receive (Fail-Safe)"]
        MR["POST /v1/mailboxes/receive"] --> SAN["1. Strip Active HTML Scripts\n(<script>, <iframe>, on*=, javascript:)"]
        SAN --> FLOOR_I["2. In-Process Hard Safety Floor"]
        FLOOR_I --> ENG_I["3. External 4-Layer Guard Engine\n+ Admin Policy Studio"]
        ENG_I -->|"Engine Degraded"| SPAM_SAFE["FAIL-SAFE: Route to Spam\n(GUARD_ENGINE_DEGRADED_QUARANTINE)"]
        ENG_I -->|"Hard Floor Hit"| SPAM_LOCK["Route to Spam + Hard-Floor Lock\n(403 Blocks Moving Spam -> Inbox)"]
        ENG_I -->|"Soft Spam / Quarantine"| SPAM_REV["Route to Spam Folder\n(User Review Allowed)"]
        ENG_I -->|"Pass"| INBOX["Deliver to Maildir++ Inbox\n(Webmail / Dovecot IMAP)"]
    end
```

---

## 10. Cross-Platform Release CD & Universal Polyglot Installer Flow

```mermaid
flowchart LR
    TAG["git tag vX.Y.Z\n(or workflow_dispatch)"] --> PRE["Preflight Tests\n(Go -race, Rust, Python)"]
    PRE --> MAT["6-Target Native Matrix\nlinux/darwin/windows x amd64/arm64"]
    PRE --> WEB_B["Next.js 15 Standalone\n(.tar.gz + .zip)"]
    PRE --> OCI["Multi-Arch GHCR Containers\n(linux/amd64, linux/arm64)"]
    MAT --> REL["GitHub Release\nSHA256SUMS.txt + release-manifest.json + install.sh"]
    WEB_B --> REL
    REL --> INST["Single Polyglot install.sh\n(POSIX sh + PowerShell 5.1/7+)"]
    INST --> VER["Auto-Detect OS/Arch -> Verify SHA-256\n-> Generate .env Secrets -> Install sendit CLI"]
```
