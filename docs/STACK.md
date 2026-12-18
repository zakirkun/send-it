# Technology Stack & System Architecture — Send-It

**Architecture Style:** Event-Driven Polyglot Microservices + Hybrid MTA Egress  
**Primary Runtime Languages:** Go (Edge/API/Control Plane), Rust (Guard Engine, MTA, Verifier, Event Pipeline), TypeScript (Console & Docs), Python (Offline AI/ML & LLM Quarantine Escalation)  
**Primary Cloud Regions:** `ap-southeast-1` (Singapore Primary) + `ap-southeast-3` (Jakarta Edge/Compliance) -> Expanding to `eu-central-1` (Frankfurt) & `us-east-1` (Virginia)  

---

## 1. High-Level System Architecture

```mermaid
flowchart TB
    subgraph Clients["Client Layer"]
        DEV["Developer Apps (REST / SDKs)"]
        SMTP_C["Legacy / App Mailers (SMTP 587/465/2525)"]
        MKT_U["Marketers & Admins (Web Console)"]
    end

    subgraph Edge["Edge & Ingestion Layer (Go 1.24+)"]
        CF["Cloudflare WAF / DDoS / TLS 1.3"]
        API["ingest-api (Go + Chi/net/http)"]
        SMTP_IN["smtp-ingress (Go + emersion/go-smtp)"]
        TRACK["tracking-edge (Go — Open/Click/Unsubscribe)"]
    end

    subgraph Bus["Event & Queue Backbone"]
        NATS["NATS JetStream Cluster\n(Streams: TX, MKT, GUARD, EVENTS, WEBHOOKS)"]
        REDIS["Valkey / Redis 8 Cluster\n(Rate Limits, Trust Score, Suppressions, Rspamd State)"]
    end

    subgraph Guard["Send-It 4-Layer Guard Core (Rust + C)"]
        GE["guard-engine (Rust + Tokio)"]
        RSPAMD["Rspamd Outbound Cluster\n(C + Lua + Bayes + Neural + Phish)"]
        CLAM["ClamAV / ICAP Attachment Scanner"]
        ONNX["In-Process ONNX Runtime (ort)\n(INT8 DistilBERT / DeBERTa-v3)"]
        THREAT["Threat Intel Cache\n(URLhaus, PhishTank, Spamhaus DBL, DEA)"]
        VERIFY["verifier-worker (Rust / Reacher Core)\n(Dedicated Verification IPs)"]
        LLM["ai-adjudicator (Python FastAPI)\n(Async Quarantine LLM Review)"]
    end

    subgraph MTA["Hybrid MTA Egress Layer"]
        KUMO["KumoMTA Cluster (Rust + Tokio + RocksDB + Lua TSA)\nBare-Metal / Clean IPv4 /24 Pools"]
        SES["AWS SES Relay Adapter\n(T0/T1 Probation, Warmup Overflow, Failover)"]
        FBL["Inbound Feedback & Bounce Collector\n(DSN, ARF, JMRP, Yahoo CFL, Postmaster API)"]
    end

    subgraph Control["Control Plane & Analytics"]
        CP["control-plane (Go)\n(Domains, Campaigns, Billing, RBAC, Warmup)"]
        WH["webhook-dispatcher (Go)\n(HMAC-SHA256 + Exponential Retry)"]
        EV_ING["event-ingestor (Rust)\n(Batch Enrichment & ClickHouse Flush)"]
        WEB["Web Console & Docs (Next.js 15 + React 19)"]
    end

    subgraph Storage["Data & Storage Layer"]
        PG["PostgreSQL 17 (HA Primary + Read Replica)\nOLTP System of Record"]
        CH["ClickHouse Cluster\nOLAP Events, Guard Audits, Metrics"]
        R2["Cloudflare R2 / S3\nEncrypted MIME Archive, Attachments, Cold Tier"]
        VAULT["HashiCorp Vault / KMS\nDKIM Private Keys & Envelope Secrets"]
    end

    DEV --> CF --> API
    SMTP_C --> SMTP_IN
    MKT_U --> CF --> WEB --> CP
    API --> REDIS
    SMTP_IN --> REDIS
    API --> GE
    SMTP_IN --> GE

    GE <--> REDIS
    GE <--> RSPAMD
    GE <--> CLAM
    GE <--> ONNX
    GE <--> THREAT
    GE -->|Quarantine Gray-Zone| NATS --> LLM
    GE -->|Approved TX/MKT| NATS

    CP -->|Campaign Fanout| NATS
    NATS --> KUMO
    KUMO -->|Warmed T2-T4 IPs| ISP(("Global ISPs\nGmail / Outlook / Yahoo"))
    KUMO -->|Probation / Overflow / Failover| SES --> ISP
    ISP -->|Bounces / FBL / Opens| FBL
    ISP -->|Click/Open/Unsub| TRACK

    KUMO -->|JSON Delivery Logs| NATS
    SES -->|SNS Webhooks| FBL --> NATS
    TRACK --> NATS
    NATS --> EV_ING --> CH
    NATS --> WH --> DEV
    EV_ING -->|Hard Bounce / Complaint| PG
    EV_ING -->|Auto-Suppress + Trust Update| REDIS

    CP <--> PG
    CP <--> VAULT
    API --> R2
    KUMO <--> VAULT
    WEB <--> CH
```

---

## 2. Polyglot Language & Service Selection Rationale

Why **Go + Rust + TypeScript + Python**? Each runtime is placed strictly where its performance profile and ecosystem yield maximum leverage without unnecessary sprawl:

| Layer / Service | Language & Framework | Why This Choice? |
| :--- | :--- | :--- |
| **`ingest-api`, `smtp-ingress`, `control-plane`, `webhook-dispatcher`, `tracking-edge`, `mailbox`** | **Go 1.25+**, `net/http`, `pgx/v5`, `go-redis/v9`, `nats.go`, `crypto/pbkdf2` | Unbeatable concurrency ergonomics (`goroutines`) for tens of thousands of simultaneous TLS/SMTP/HTTP connections, fast compilation, static `CGO_ENABLED=0` cross-platform binaries (`linux`/`darwin`/`windows` × `amd64`/`arm64`), in-process Hard Safety Floor, and Maildir++ mailbox storage. |
| **`mta-egress` (KumoMTA), `guard-engine`, `verifier-worker`, `event-ingestor`** | **Rust 1.88+**, `tokio`, `axum`, `ort` (ONNX Runtime), `mail-parser`, `hickory-dns`, `clickhouse-rs` | Zero garbage-collection pauses on the hot Guard & MTA path, memory-safe MIME parsing (a classic C/C++ CVE hotspot!), native zero-copy ONNX inference, and KumoMTA itself is written in Rust. |
| **Web Surfaces (`(marketing)`, `/console/*`, `/mail`, `/admin/*`, `/preferences/[token]`)** | **TypeScript 5.8, Next.js 15 (`output: "standalone"`), React 19**, Tailwind CSS v4, offline-safe typography, EN/ID i18n | Single standalone Node 20 runtime serving Daylight Editorial marketing pages, 18-page Customer Console, 3-pane Webmail, and 18-page Zero-Trust Admin Panel. |
| **Native Linux Mailboxes (Optional Server Stack)** | **Dovecot (`993`/`995` IMAP/POP3) + Postfix Virtual Maps + Maildir++** | Industry-standard Native Linux mailbox hosting compatible with Apple Mail, Thunderbird, Outlook, and Send-It Webmail (`/mail`), backed by live config export (`GET /v1/mailboxes/linux-config`). |
| **`ai-adjudicator` & ML Training Pipeline** | **Python 3.12, FastAPI**, PyTorch, HuggingFace `transformers`, `optimum` (ONNX INT8 export) | Python is strictly **off the synchronous hot path**. It handles offline fine-tuning of Bahasa Indonesia + English phishing classifiers and async LLM escalation for quarantined gray-zone emails. |

---

## 3. Core Component Deep-Dive

### 3.1 Hybrid MTA Layer: KumoMTA + AWS SES

#### Why KumoMTA over Postfix / Exim / Haraka / PowerMTA?
- **Open-Source (Apache 2.0) PowerMTA Replacement:** Built in Rust + Tokio by Wez Furlong (former chief architect of Momentum/SparkPost), eliminating $20k–$100k+/yr PowerMTA licensing fees.
- **RocksDB Disk-Backed Spooling:** Zero-loss crash recovery with blazing NVMe throughput (far faster than Postfix's legacy flat-file inode spool).
- **Lua-First Policy & Traffic Shaping Automation (`tsa_daemon`):** Programmable real-time ISP backoff rules (Gmail, Microsoft, Yahoo, Telkom/Indosat corporate MX), tenant-decoupled virtual queues, and live dynamic routing without restarts.
- **Native Telemetry:** Built-in Prometheus metrics exporter + real-time JSON/Webhook delivery event logging into NATS/ClickHouse.

#### Egress Pool Architecture & Hybrid Routing Rules

| Egress Pool ID | Underlying Infra | Assigned Traffic | Warmup / Reputation Policy |
| :--- | :--- | :--- | :--- |
| `pool_probation_ses` | AWS SES (`ap-southeast-1` / `us-east-1`) | All `T0` Sandbox & `T1` Probation tenants | Protects Send-It's own IPs completely from new/unverified accounts; strict Guard L1–L4 mandatory. |
| `pool_tx_shared_warm` | Own KumoMTA + Clean Leased IPv4 `/24` slice | `T2` & `T3` Transactional Stream (OTPs, receipts) | Strict `<0.05%` complaint ceiling; highest queue priority; auto-spills to `pool_failover_ses` on ISP 421 throttling. |
| `pool_mkt_shared_warm` | Own KumoMTA + Separate Clean IPv4 `/24` slice | `T2` & `T3` Broadcast / Marketing Stream | Completely isolated ASN/subnet range from Transactional IPs; RFC 8058 strictly enforced; paced delivery. |
| `pool_warmup_staging` | Own KumoMTA + New Cold IPv4 addresses | Gradual automated warmup fraction (e.g., 2% -> 100%) of clean `T3` traffic | Managed by KumoMTA TSA daily volume caps per ISP; overflow spills automatically to warm pool or SES. |
| `pool_dedicated_<tenant>` | Own KumoMTA + Dedicated IPv4(s) or BYOIP | `Scale` & `Enterprise` Dedicated IP customers | Dedicated rDNS (`mail.<customer>.com`), isolated reputation, optional custom warmup schedule. |
| `pool_failover_ses` | Multi-Region AWS SES Relay | Emergency spillover & RBL-drain backup | Activates automatically via Lua health check if an egress IP triggers RBL or >15% 4xx deferral rate. |

#### Reference KumoMTA Lua Policy Pattern (Hybrid Warmup + SES Overflow)
```lua
-- /opt/kumomta/etc/policy/init.lua (conceptual routing & hybrid overflow logic)
local kumo = require 'kumo'
local shaping = require 'policy-extras.shaping'

kumo.on('get_egress_pool', function(pool_name)
  -- Dynamic pool mapping hydrated from Control Plane / Redis snapshot
  if pool_name == 'pool_tx_shared_warm' then
    return kumo.make_egress_pool {
      name = pool_name,
      entries = {
        { name = 'kumo-sg-tx-01', weight = 50 },
        { name = 'kumo-sg-tx-02', weight = 50 },
        -- Automatic SES spillover only if own IPs hit warmup/ISP cap
        { name = 'ses-ap-southeast-1-relay', weight = 1 },
      },
    }
  end
end)

kumo.on('get_queue_config', function(domain, tenant, campaign, routing_domain)
  -- Hybrid smart-host routing for Probation tenants or SES failover pool
  if tenant == 'tier_t0' or tenant == 'tier_t1' then
    return kumo.make_queue_config {
      protocol = {
        smtp = {
          mx_list = { 'email-smtp.ap-southeast-1.amazonaws.com:587' },
          enable_tls = 'Required',
          smtp_auth_plain_username = { vault_mount = 'secret', vault_path = 'ses/smtp_user' },
          smtp_auth_plain_password = { vault_mount = 'secret', vault_path = 'ses/smtp_pass' },
        },
      },
    }
  end
  return kumo.make_queue_config {
    max_age = '48 hours',
    retry_interval = '5 mins',
    egress_pool = resolve_pool_for_tenant(tenant, campaign),
  }
end)
```

---

### 3.2 Send-It 4-Layer Guard Stack (Latency Budget `< 45ms` p95)

To avoid slowing down transactional OTP API calls, Layer 1 executes sequentially (`< 3ms`), while Layers 2, 3, and 4 execute **concurrently** via Tokio `tokio::join!` inside `guard-engine`:

| Layer | Technology Stack | What It Evaluates | Sync Latency (p95) |
| :--- | :--- | :--- | :--- |
| **Layer 1: Identity & Velocity Guard** | **Rust + Valkey/Redis 8 Lua Scripts (GCRA)** | API key scope, IP allowlist, Tenant Trust Score (`T0–T4`), sliding-window velocity (sec/min/hr/day), ASN/Geo anomaly detection, compromised-key burst heuristics. | `2–3 ms` |
| **Layer 2: Recipient Hygiene & Bounce Shield** | **Rust + Valkey Bloom Filter + Local Hickory DNS Cache** | RFC 5322 syntax, Tenant + Global Suppression List check (Hard Bounce/FBL/Unsub), Disposable Email (DEA) 50k+ domain hash set, Role-account check, cached MX existence check. | `3–6 ms` (parallel) |
| **Layer 3: Pre-Send Spam, Auth & Malware Checker** | **Rspamd Outbound Cluster (`/checkv2`) + ClamAV + Local Threat Intel RocksDB** | Outbound-tuned Rspamd rules (`settings_id = tx_outbound` or `mkt_outbound`), Bayes + Neural + Fuzzy hashes, HTML/MIME hygiene, DKIM/SPF/DMARC alignment pre-flight, URL extraction vs local synced **URLhaus / PhishTank / OpenPhish / Spamhaus DBL / SURBL**, ClamAV attachment scan (when attachments present). | `18–28 ms` (parallel) |
| **Layer 4: AI/ML Phishing & Scam Inspector** | **Rust `ort` (ONNX Runtime) + Quantized INT8 `DistilBERT` / `DeBERTa-v3` (Multilingual ID+EN)** | Semantic classification of `Subject + Display-Name + Clean Body Text + Anchor/URL Mismatch` into `benign`, `credential_phishing`, `brand_impersonation`, `bec_fraud`, `malware_lure`, `crypto_scam`. Runs directly in-process on AVX-512 / ARM NEON CPUs (no Python HTTP hop!). | `12–22 ms` (parallel) |
| **Async Escalation (Quarantine Only)** | **Python FastAPI + LLM API / Self-Hosted Qwen-2.5/Llama-3** | Triggered ONLY for gray-zone scores (`0.55–0.84`) on `T0–T2` tenants. Produces plain-English + Bahasa Indonesia verdict reasoning for Trust & Safety review & auto-release/block. | `Async (1–4s, off hot path)` |

#### Deep Email Verification Stack (Standalone & Bulk Hygiene)
- **`verifier-worker` (Rust):** Built upon the architectural principles of `reacherhq/check-if-email-exists`.
- Runs on **dedicated, strictly isolated verification egress IPs** (separate ASN/subnet from sending IPs!) so aggressive SMTP `RCPT TO` probing never affects KumoMTA sending reputation.
- Performs: Syntax -> Typo suggestion -> DEA/Role check -> MX lookup -> Throttled SMTP `EHLO/MAIL FROM/RCPT TO` -> Randomized probe for Catch-All detection -> RFC 3463 bounce-code mapping -> Result cached in Redis/Postgres (TTL 7 days for deliverable, 30 days for hard invalid).

---

### 3.3 Data, Storage & Messaging Stack

| Store | Technology | Role & Design Strategy |
| :--- | :--- | :--- |
| **OLTP Primary** | **PostgreSQL 17** (Streaming HA + PgBouncer + Read Replica) | Tenants, users, RBAC, API keys, domains, DKIM metadata, contacts, audiences, campaigns, suppression source-of-truth, billing subscriptions, trust score history, quarantine tickets. Strict tenant-scoped composite indexes `(tenant_id, ...)`. |
| **OLAP & Logs** | **ClickHouse** (ReplicatedMergeTree) | High-volume immutable append-only event store: `email_events` (billions of rows), `guard_audit_logs`, `deliverability_isp_rollups`, `rbl_check_logs`. Partitioned monthly `toYYYYMM(event_date)`, sorted by `(tenant_id, stream_type, event_time, message_id)`, with automatic **S3/R2 TTL cold tiering** after 30/90 days. |
| **Hot State & Cache** | **Valkey / Redis 8 Cluster** | Distributed GCRA rate limits, suppression Bloom filters + hot sets, Trust Score cache, idempotency keys (24h TTL), Rspamd Bayesian/Neural/Fuzzy backend, MX & Threat Intel cache. |
| **Event Bus & Queues** | **NATS JetStream** (3-node Raft cluster) | Durable, replicated, sub-millisecond messaging across services: `tx.dispatch` (priority queue), `mkt.dispatch` (paced queue), `guard.quarantine`, `events.raw`, `webhooks.deliver`, `verify.jobs`. *(Scale Path: Introduce Redpanda/Kafka at >500M emails/day for multi-consumer data lake replay if needed.)* |
| **Object Storage** | **Cloudflare R2** (Primary — $0 egress!) + **AWS S3** (Backup/Region) | AES-256 encrypted raw MIME payloads & attachments (for log preview / quarantine release), CSV bulk uploads/exports, ClickHouse cold partitions. Supports zero-retention (`no_store_body: true`) for sensitive OTP traffic. |
| **Secrets & Keys** | **HashiCorp Vault** (or AWS KMS Envelope Encryption) | Stores tenant DKIM 2048-bit RSA/Ed25519 private keys, AWS SES credentials, Midtrans/Xendit/Stripe keys, and webhook signing secrets. Never stored in plaintext in Postgres. |

---

## 4. Security, Privacy & Observability Architecture

### 4.1 Security Controls
- **Zero-Trust Network Segmentation:** KumoMTA egress nodes, `verifier-worker` IPs, and internal DBs sit in isolated VPC subnets. Only `api`, `smtp-ingress`, `tracking-edge`, and `web` are internet-facing.
- **Cryptographic Standards:**
  - Mandatory TLS 1.2/1.3 on SMTP submission (587/465/2525) and Opportunistic/MTA-STS TLS on outbound ISP delivery.
  - API Keys prefixed (`sk_live_...`, `sk_test_...`) and stored exclusively as **Argon2id / SHA-256 salted hashes** (shown once at creation).
  - Webhook payloads signed via **HMAC-SHA256** (`X-SendIt-Signature`, `X-SendIt-Timestamp`) preventing spoofing and replay attacks.
- **PII & UU PDP / GDPR Safeguards:**
  - `otp_zero_retention` stream flag drops email body from R2 immediately upon SMTP `250 OK` (retaining only metadata & delivery audit).
  - Automated crypto-shredding / cascading erasure jobs for DSAR compliance.

### 4.2 Observability & Deliverability Monitoring
- **Metrics:** Prometheus + Grafana scraping native KumoMTA metrics (queue depth per ISP, active MX connections, bounce/deferral ratios, IP warmup daily caps), Go/Rust OpenTelemetry histograms (Guard latency p50/p95/p99), and ClickHouse ingestion lag.
- **Logs & Traces:** OpenTelemetry Collector -> Grafana Tempo (distributed trace from API request -> Guard -> NATS -> KumoMTA -> ISP delivery) + Loki for structured logs.
- **Deliverability Watchdog (Automated Alerting):**
  - Polls **40+ RBLs** (Spamhaus ZEN/DBL, Barracuda, SpamCop, SORBS) every 15 minutes for all Send-It IPs & active customer domains.
  - Syncs **Google Postmaster Tools API v2** daily and **Microsoft SNDS / JMRP** continuously.
  - Auto-triggers KumoMTA Lua drain + PagerDuty/Slack alert if any IP hits an RBL or exceeds `0.2%` complaint rate or `8%` bounce rate.

---

## 5. Deployment Topology & Infrastructure Cost Model

### 5.1 Multi-Region Deployment Blueprint
- **Stage 1 (MVP — Months 1–6):**
  - Core Control Plane, API, Guard, DBs in **Singapore (`ap-southeast-1`)** (~15ms latency to Jakarta, ideal SEA/Global routing).
  - 2x Bare-Metal KumoMTA Egress Nodes (Singapore) + 1x leased clean IPv4 `/24` (APNIC/RIPE) + AWS SES `ap-southeast-1` hybrid fallback.
  - 1x Isolated Verification VPS (`verifier-worker`).
- **Stage 2 (Growth — Months 6–12):**
  - Add **Jakarta Edge (`ap-southeast-3`)** for low-latency Indonesian API/SMTP ingestion & UU PDP local data residency option.
  - Scale KumoMTA to 4x nodes (2x SG + 2x US-East/EU) with 2x leased `/24` subnets (separate TX & MKT subnets).
- **Stage 3 (Global Scale — Months 12–18+):**
  - Full regional data residency pods: `ap-southeast-1` (SEA/ID), `eu-central-1` (GDPR EU), `us-east-1` (Americas), with Anycast DNS routing and BGP BYOIP support.

### 5.2 Monthly Infrastructure Cost Estimate (Baseline Fixed + Compute)

| Stage | Target Volume | Key Infrastructure Footprint | Est. Monthly Infra Cost (Excl. SES Variable) |
| :--- | :--- | :--- | :--- |
| **MVP / Launch** | Up to 25M emails/mo | 1x Managed Postgres HA, 1x ClickHouse node, 1x Valkey/Redis, 3x NATS small nodes, 3x K8s app nodes (Go+Rust+Rspamd+ONNX+Next.js), 2x Bare-metal KumoMTA nodes, 1x `/24` IPv4 lease (~$110), 1x Verifier VPS, Cloudflare R2 | **~$850 – $1,350 / mo** |
| **Growth** | 100M – 250M emails/mo | HA Postgres + Read Replica, 3-node ClickHouse cluster, HA Valkey cluster, 6x K8s app/Guard nodes (dedicated AVX-512 ONNX pool), 4x Bare-metal KumoMTA nodes, 2x `/24` IPv4 leases (~$220), R2 + Observability | **~$3,200 – $4,800 / mo** |
| **Scale** | 1B+ emails/mo | Multi-region SG/EU/US pods, 6-node ClickHouse + S3 cold tier, 10+ Bare-metal KumoMTA nodes, `/22` IPv4 space (4x `/24`), Dedicated GPU/CPU ONNX pool | **~$11,000 – $16,000 / mo** *(~$0.014/1k infra COGS!)* |

---

## 6. Cross-Platform Build, Packaging & Distribution Stack

Send-It ships as both a **Managed Cloud / Container stack** and a **Self-Hostable Cross-Platform Binary Suite**:

| Distribution Channel | Targets / Runtimes | Artifacts & Tooling |
| :--- | :--- | :--- |
| **Single Polyglot Installer (`install.sh`)** | POSIX `sh`/`bash`/`zsh` (Linux, macOS, WSL, Git Bash) **and** Windows PowerShell 5.1 / 7+ | Single executable file detecting OS/arch, verifying `SHA256SUMS.txt`, bootstrapping cryptographic `.env`, generating `sendit` CLI, optional `--with-web` & `--linux-native`. |
| **GitHub Release Native Bundles (`.github/workflows/release.yml`)** | `linux-amd64`, `linux-arm64`, `darwin-arm64`, `darwin-amd64`, `windows-amd64`, `windows-arm64` | Static Go (`sendit-ingest-api`, `sendit-smtp-ingress`), native Rust (`sendit-guard-engine`), Python `ai-adjudicator`, `infra/` templates, standalone Next.js web bundles (`.tar.gz` & `.zip`), `SHA256SUMS.txt`, `release-manifest.json`. |
| **Multi-Arch OCI Containers (GHCR)** | `linux/amd64`, `linux/arm64` | Non-root Alpine/Debian images for `send-it-ingest-api`, `send-it-smtp-ingress`, `send-it-guard-engine`, `send-it-ai-adjudicator`, and `send-it-web`. |
| **Native Linux Server Provisioner (`infra/linux/`)** | Ubuntu 24.04 LTS & Debian 12 | Zero-Docker production installer for `kumomta` / `postfix` / `direct_mx`, Dovecot IMAP/POP3, Let's Encrypt TLS (`0640` certbot hook), sysctl tuning, and 4 hardened systemd units. |
