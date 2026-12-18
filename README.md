# Send-It — SaaS Email Infrastructure & Anti-Fraud Guard Blueprint

**Send-It** is a full-stack **Transactional + Marketing/Broadcast Email SaaS** built on a **Hybrid MTA architecture (KumoMTA + AWS SES)** and differentiated by a real-time **4-Layer Send-It Guard** (Anti-Fraud, Recipient Hygiene, Pre-Send Spam Checker, and AI Phishing Inspector), tailored for **Indonesia / Southeast Asia (IDR, Midtrans/Xendit, UU PDP, PSE Komdigi)** and **Global (USD, Stripe, GDPR/CAN-SPAM)** markets.

---

## Documentation Suite

| Document | Scope & Highlights |
| :--- | :--- |
| **[Product Requirements Document (`docs/PRD.md`)](./docs/PRD.md)** | Vision, target personas, 6 product pillars (Dual-Stream Delivery, 4-Layer Guard, Broadcasts/Audiences, Deliverability Intelligence, Multi-Tenancy, Dual-Currency Billing), NFRs, KPIs, and explicit V1 non-goals. |
| **[Business Strategy & Unit Economics (`docs/BUSINESS.md`)](./docs/BUSINESS.md)** | 2026 competitive matrix (SendGrid, Brevo, Resend, Postmark, Mailgun, SES, Mailtarget, Kirim.email), IDR & USD pricing tiers, hybrid MTA COGS & gross margin model (68% -> 85%), Midtrans/Xendit/Stripe optimization, UU PDP / PSE Komdigi / PPN compliance, and GTM plan. |
| **[Tech Stack & Architecture (`docs/STACK.md`)](./docs/STACK.md)** | Polyglot architecture (Go + Rust + TypeScript + Python), Mermaid system architecture diagram, Hybrid KumoMTA + AWS SES Lua routing, 4-Layer Guard `<45ms` latency design (Redis GCRA + Rspamd + ClamAV + in-process ONNX INT8 DistilBERT/DeBERTa + Reacher-style Rust verifier), PostgreSQL/ClickHouse/NATS/R2/Vault stack, and infra cost estimates. |
| **[ERD & Data Architecture (`docs/ERD.md`)](./docs/ERD.md)** | 3 bounded-context Mermaid ERDs, PostgreSQL 17 OLTP tables & critical indexes, ClickHouse `MergeTree` & Materialized View schemas, Valkey/Redis 8 hot keyspace, and UU PDP / GDPR right-to-erasure design. |
| **[System Flows & Pipelines (`docs/FLOW.md`)](./docs/FLOW.md)** | 8 Mermaid diagrams (`sequenceDiagram`, `flowchart`, `stateDiagram-v2`) covering API/SMTP ingestion, 4-Layer Guard & AI Quarantine escalation, message lifecycle states, Hybrid MTA routing & 30-day automated IP warmup, bounce/FBL circuit breakers, broadcast campaigns, Trust Tier `T0–T4` progression, and IDR/USD billing flows. |
| **[18-Month Roadmap (`docs/ROADMAP.md`)](./docs/ROADMAP.md)** | Phased execution plan (Phase 0 Foundation through Phase 4 Global Enterprise), exit gates, lean team scaling (4 -> 14), technical risk matrix, and pre-launch deliverability readiness checklist. |
| **[Developer & API Docs (`docs/DOCS.md`)](./docs/DOCS.md)** | 5-minute quickstart, Bearer/Idempotency/Rate-Limit reference, full JSON specs for Send, Batch, Pre-Send Spam/AI Checker (`/v1/guard/check`), Deep Email Verification (`/v1/verify`), SMTP Relay (`587`/`465`/`2525`), SDK snippets (TS/Go/Python/Laravel), DNS setup, HMAC-SHA256 webhooks, and RFC 3463 bounce codes. |
| **[OpenAPI 3.1 Specification (`docs/openapi.yaml`)](./docs/openapi.yaml)** | Machine-readable REST API schema covering `/v1/emails`, `/v1/emails/batch`, `/v1/guard/check`, `/v1/domains`, `/v1/quarantine`, `/v1/suppressions`, `/v1/webhooks`, `/v1/api-keys`, `/v1/trust`, and `/v1/admin/*`. |
| **[Service Architecture (`docs/ARCHITECTURE.md`)](./docs/ARCHITECTURE.md)** | Clean Architecture (`domain`, `application/dto`, `application/usecase`, `infrastructure`, `interfaces`), modular bounded contexts, and naming conventions across Go, Rust, Python, and Next.js. |
| **[Internal Admin Panel, RBAC & Security (`docs/ADMIN_PANEL.md`)](./docs/ADMIN_PANEL.md)** | Complete ESP Internal Admin Panel architecture: Dynamic RBAC (`Explicit Deny > Allow > Default Deny`), Server-Driven Menu Trees (SDUI), PBKDF2 + RFC 6238 TOTP MFA, Step-Up Auth, Revocable Sessions, JIT Tenant Impersonation, and threat model. |

---

## Core Architectural Decisions at a Glance

- **Strict Stream Isolation:** Transactional (`pool_tx_shared_warm`) and Broadcast (`pool_mkt_shared_warm`) traffic never share queues or IPs; `T0`/`T1` new tenants are isolated on `pool_probation_ses` (AWS SES) until trust is earned.
- **Hybrid MTA Economics:** KumoMTA (Rust + Tokio + RocksDB + Lua TSA) handles primary delivery on clean leased IPv4 `/24` pools while AWS SES acts as probation shield, IP-warmup spillover, and automatic ISP-throttling failover.
- **Real-Time 4-Layer Guard (`< 45ms` p95):**
  1. **L1 Identity & Velocity:** Valkey/Redis 8 GCRA + Dynamic Trust Score (`T0–T4`) + Compromised-Key Anomaly Detection.
  2. **L2 Hygiene & Bounce Shield:** Bloom-filter Suppression + 50k DEA disposable block + cached MX + standalone Rust SMTP Verifier on isolated IPs.
  3. **L3 Pre-Send Spam & Threat Checker:** Outbound Rspamd (`/checkv2`) + DKIM/SPF/DMARC/RFC 8058 audit + URLhaus/PhishTank/Spamhaus DBL + ClamAV.
  4. **L4 AI Phishing Inspector:** Quantized INT8 ONNX Transformer (`DistilBERT`/`DeBERTa-v3`) for EN + Bahasa Indonesia scams + Async Python LLM Quarantine Adjudicator.

---

## Polyglot Clean Architecture Repository Layout

```text
send-it/
├── install.sh                      # Single universal polyglot installer (POSIX sh + Windows PowerShell 5.1/7+)
├── .github/workflows/
│   ├── ci.yml                      # Cross-platform CI (6-target Go matrix, installer verify on Linux/macOS/Windows, Rust, Python, SDKs, Web)
│   └── release.yml                 # Cross-platform Release CD (native bundles for 6 targets, standalone Web, SHA256SUMS, multi-arch GHCR)
├── docs/                           # PRD, Business, Stack, Architecture, ERD, Flow, Roadmap, OpenAPI
├── infra/
│   ├── linux/                      # Native Ubuntu 24.04 / Debian 12 installer, systemd units, Postfix, sysctl
│   ├── docker-compose.yml          # Optional local dev stack (Postgres, ClickHouse, Valkey, NATS, Rspamd, KumoMTA, Mailpit)
│   ├── migrations/                 # Initial Postgres & ClickHouse schemas
│   ├── rspamd/local.d/             # Outbound-tuned Rspamd settings (tx_outbound / mkt_outbound)
│   └── kumomta/init.lua            # Hybrid KumoMTA + AWS SES / Dev Mailpit routing policy
├── services/
│   ├── rust/guard-engine/          # Rust 4-Layer Guard Engine (:8081) — domain / application+dto / infrastructure / interfaces
│   ├── python/ai-adjudicator/      # Python FastAPI Async AI Adjudicator (:8082) — domain / application+dto / infrastructure / interfaces
│   └── go/
│       ├── cmd/ingest-api/         # Thin HTTP REST API composition root (:8080)
│       ├── cmd/smtp-ingress/       # Thin SMTP Relay composition root (:587 STARTTLS / :465 SMTPS / :2525)
│       └── internal/
│           ├── application/        # Explicit DTOs (dto/) & cross-module use cases (usecase/)
│           ├── modules/            # 21 Modular Bounded Contexts (messaging, apikey, adminauth, rbac, domainonboarding, governance, compliance, customerportal, engagement, finopsstudio, ...)
│           ├── infrastructure/     # config, crypto/{dkim,totp,tracking}, dns, guard, mta, ratelimit
│           └── interfaces/         # Delivery adapters: httpapi/ & smtpapi/
├── apps/web/                       # Next.js 15 + React 19 Customer & Admin Consoles (:3000)
├── sdks/
│   ├── typescript/                 # Official @send-it/sdk (zero-dep Fetch + HMAC-SHA256 webhook helper)
│   └── go/                         # Official github.com/send-it/sendit-go client + tests
└── scripts/
    ├── dev.ps1                     # Local Windows launcher
    └── build-linux.ps1             # Cross-compile static Linux amd64 Go binaries
```

## Universal Cross-Platform Installer (1 Script for Linux · macOS · Windows)

Send-It ships **one single polyglot installer script ([`install.sh`](./install.sh))** that executes natively in **POSIX `sh`/`bash`/`zsh`** (Linux, macOS, WSL, Git Bash) **and** **Windows PowerShell 5.1 / 7+**. It automatically detects OS & CPU architecture, downloads the matching release archive, verifies SHA-256 checksums against `SHA256SUMS.txt` (falling back to `--from-source` if no release tag is published yet), generates unique cryptographic `.env` secrets, and installs a unified `sendit` CLI launcher.

### Linux / macOS / WSL / Git Bash

```sh
# Install Send-It Core (Go API + SMTP Relay + Rust Guard Engine + Python AI Adjudicator)
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh

# Include the standalone Next.js Web Console (--with-web)
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh -s -- --with-web

# Build directly from source or run a dry-run check
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh -s -- --from-source
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh -s -- --check

# Full Native Linux Production Server (KumoMTA / Postfix / direct_mx + Dovecot + Rspamd + systemd)
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sudo sh -s -- \
  --linux-native --driver=kumomta --hostname=mta01.yourdomain.com --domain=yourdomain.com --email=postmaster@yourdomain.com
```

### Windows (PowerShell 5.1 & PowerShell 7+)

```powershell
# Install Send-It Core into %LOCALAPPDATA%\Send-It
irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex

# Include the standalone Next.js Web Console
$env:SENDIT_WITH_WEB="1"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex

# Pin a version, build from source, dry-run check, or uninstall
$env:SENDIT_VERSION="v1.0.0"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex
$env:SENDIT_FROM_SOURCE="1"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex
$env:SENDIT_CHECK="1"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex
$env:SENDIT_UNINSTALL="1"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex
```

### Manage Services with the `sendit` CLI

```sh
sendit start     # Start Guard Engine, AI Adjudicator, REST API (:8080), SMTP (:2525), and Web UI (:3000)
sendit status    # Inspect running service PIDs
sendit stop      # Gracefully stop all Send-It services
sendit version   # Print installed release version
```

---

## Cross-Platform CI/CD & Release Pipeline

| Workflow | Trigger | What It Builds & Verifies |
| :--- | :--- | :--- |
| **[`.github/workflows/ci.yml`](./.github/workflows/ci.yml)** | Push / PR to `main` | Go race tests, **6-target Go cross-compile matrix** (`linux`/`darwin`/`windows` × `amd64`/`arm64`), **polyglot `install.sh` verification on Ubuntu, macOS 14, and Windows (PowerShell 5.1, pwsh 7, Git Bash)**, Rust Guard `test` + `clippy`, Python AI Adjudicator tests, Go & TS SDKs, and Next.js standalone build. |
| **[`.github/workflows/release.yml`](./.github/workflows/release.yml)** | Git tag `v*.*.*` or manual `workflow_dispatch` | Native Go + Rust + Python + Infra release bundles for **`linux-amd64`**, **`linux-arm64`**, **`darwin-arm64`**, **`darwin-amd64`**, **`windows-amd64`**, and **`windows-arm64`**; standalone Next.js web bundles (`.tar.gz` & `.zip`); `SHA256SUMS.txt` + `release-manifest.json` + GitHub Release; and **multi-arch (`linux/amd64,linux/arm64`) GHCR container images** (`ingest-api`, `smtp-ingress`, `guard-engine`, `ai-adjudicator`, `web`). |

To publish a cross-platform release:

```sh
git tag v1.0.0
git push origin v1.0.0
```

---

## Native Linux Deployment (Ubuntu 24.04 / Debian 12 — No Docker)

Send-It supports **3 native Linux mail delivery drivers** controlled via `MAIL_DRIVER`:
- `kumomta` — Native Linux KumoMTA (`127.0.0.1:2526`) with RocksDB spool + Lua hybrid AWS SES routing *(recommended for high volume)*.
- `sendmail` — Native Linux `/usr/sbin/sendmail` backed by Postfix + OpenDKIM + Rspamd milter.
- `direct_mx` — Pure Go native DNS MX lookup + 2048-bit RSA-SHA256 DKIM signing + direct outbound port 25 STARTTLS *(zero external MTA daemon)*.

```bash
# On Ubuntu 24.04 / Debian 12 server (choose --driver=kumomta | postfix | direct_mx):
sudo ./infra/linux/install-native-linux.sh \
  --driver=kumomta \
  --hostname=mta01.yourdomain.com \
  --domain=yourdomain.com \
  --email=postmaster@yourdomain.com
```

To cross-compile static Linux `amd64` Go binaries from Windows first:
```powershell
.\scripts\build-linux.ps1
```

## Local Quickstart (Phase 0)

1. Copy `.env.example` to `.env` (optional; sensible dev defaults are built in).
2. Start local infrastructure (requires Docker):
   ```powershell
   docker compose -f infra/docker-compose.yml up -d
   ```
3. Run tests across Go & Rust services:
   ```powershell
   cd services/go; go test -v ./...
   cd services/rust/guard-engine; cargo test
   ```
4. Launch all services + Next.js Console (or run individually):
   ```powershell
   .\scripts\dev.ps1
   ```
   - **Send-It Console:** `http://localhost:3000`
   - **REST API:** `http://localhost:8080/healthz`
   - **Rust Guard Engine:** `http://localhost:8081/healthz`
   - **SMTP Relay:** `localhost:2525` (`AUTH PLAIN`, password `sk_test_dev_sendit_001`)
   - **Mailpit UI (if Docker Compose is up):** `http://localhost:8025`

