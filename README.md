# Send-It — SaaS Email Infrastructure, Hosted Mailboxes & Anti-Fraud Guard

**Send-It** is a full-stack **Transactional + Marketing/Broadcast Email & Hosted Mailbox SaaS** built on a **Native Linux Hybrid MTA (`KumoMTA` / `Postfix` / `Direct-MX` + AWS SES)** and **Maildir++/Dovecot IMAP/POP3**, protected end-to-end by an unbypassable **4-Layer Send-It Guard + In-Process Hard Safety Floor** (Anti-Fraud, Recipient Hygiene, Pre-Send Spam Checker, and EN/ID AI Phishing Inspector), tailored for **Indonesia / Southeast Asia (IDR, Midtrans/Xendit, PMK 131/2024 11% PPN, Coretax e-Faktur, UU PDP, PSE Komdigi)** and **Global (USD, Stripe, GDPR/CAN-SPAM)** markets.

---

## Documentation Suite

| Document | Scope & Highlights |
| :--- | :--- |
| **[Usage & Operations Guide (`docs/USAGE.md`)](./docs/USAGE.md)** | Day-to-day usage guide: 1-line cross-platform installer (`install.sh`), `sendit` CLI lifecycle, environment variables, Customer Console (`/console/*`), Hosted Mailboxes & Webmail (`/mail` + IMAP/POP3/SMTP), Admin Panel (`/admin/*`), Guard Safety Floor controls, Native Linux MTA & Docker workflows. |
| **[Developer & API Docs (`docs/DOCS.md`)](./docs/DOCS.md)** | 5-minute quickstart, Bearer/Idempotency/Rate-Limit reference, REST API reference (`/v1/emails`, `/v1/guard/check`, `/v1/verify`, `/v1/mailboxes/*`), Guard Safety Guarantees, SMTP Relay (`587`/`465`/`2525`), real `@send-it/sdk` & `sendit-go` SDK snippets, DNS setup, HMAC-SHA256 webhooks, and RFC 3463 bounce codes. |
| **[OpenAPI 3.1 Specification (`docs/openapi.yaml`)](./docs/openapi.yaml)** | Machine-readable REST API schema covering 100% of live endpoints across Messaging, Guard, Domains, Mailboxes, Broadcasts, Deliverability, FinOps, Enterprise, Customer Portal, and Internal Admin. |
| **[Service Architecture (`docs/ARCHITECTURE.md`)](./docs/ARCHITECTURE.md)** | Clean Architecture (`domain`, `application/dto`, `application/usecase`, `application/worker`, `infrastructure`, `interfaces`), 22 Go bounded-context modules, In-Process Guard Hard Safety Floor, Rust Guard, Python AI Adjudicator, multi-page Next.js 15 App Router layout, and Cross-Platform CI/CD architecture. |
| **[Product Requirements Document (`docs/PRD.md`)](./docs/PRD.md)** | Vision, personas, 7 product pillars (Dual-Stream Delivery, 4-Layer Guard + Safety Floor, Broadcasts/Audiences, Deliverability Intelligence, Multi-Tenancy, Dual-Currency Billing, Hosted Mailboxes & Webmail), NFRs, and KPIs. |
| **[Business Strategy & Unit Economics (`docs/BUSINESS.md`)](./docs/BUSINESS.md)** | 2026 competitive matrix, IDR & USD pricing tiers, hybrid MTA COGS & gross margin model (68% -> 85%), Midtrans/Xendit/Stripe optimization, UU PDP / PSE Komdigi / PPN compliance, and GTM plan. |
| **[Tech Stack & Architecture (`docs/STACK.md`)](./docs/STACK.md)** | Polyglot architecture (Go 1.25 + Rust + TypeScript/Next.js 15 + Python 3.12), Hybrid KumoMTA + AWS SES Lua routing, Maildir++/Dovecot/Postfix mailboxes, 4-Layer Guard `<45ms` latency design, PostgreSQL/ClickHouse/Valkey/NATS/R2/Vault stack, and cross-platform build/packaging pipeline. |
| **[ERD & Data Architecture (`docs/ERD.md`)](./docs/ERD.md)** | 4 bounded-context Mermaid ERDs (Multi-Tenancy/MTA, Guard/Hygiene, Messaging/Billing, Hosted Mailboxes/Admin RBAC), PostgreSQL 17 OLTP tables, ClickHouse OLAP schemas, Valkey keyspace, and UU PDP / GDPR erasure design. |
| **[System Flows & Pipelines (`docs/FLOW.md`)](./docs/FLOW.md)** | 10 Mermaid diagrams covering API/SMTP ingestion, 4-Layer Guard & AI Quarantine escalation, message lifecycle, Hybrid MTA routing & warmup, bounce/FBL circuit breakers, broadcast campaigns, Trust Tiers `T0–T4`, IDR/USD billing, Hosted Mailbox Guard Safety Send/Receive, and Cross-Platform Release/Install. |
| **[Internal Admin Panel, RBAC & Security (`docs/ADMIN_PANEL.md`)](./docs/ADMIN_PANEL.md)** | Complete 18-module ESP Internal Admin Panel (`/admin/*`): Dynamic RBAC (`Explicit Deny > Allow > Default Deny`), Server-Driven Menu Trees (SDUI), PBKDF2 + RFC 6238 TOTP MFA, Step-Up Auth, Four-Eyes Maker-Checker, Kill Switches, Mailbox Oversight, and threat model. |
| **[Feature Research (`docs/ADMIN_PANEL_RESEARCH.md` · `docs/USER_FEATURES_RESEARCH.md`)](./docs/USER_FEATURES_RESEARCH.md)** | Competitive ESP benchmarks and wave-by-wave delivery tracking across all 18 Internal Admin and 18 Customer Console modules. |
| **[18-Month Roadmap (`docs/ROADMAP.md`)](./docs/ROADMAP.md)** | Phased execution plan (Phases 0–4) with live current implementation completion status, team scaling, risk matrix, and pre-launch deliverability readiness checklist. |
| **[Product Charter (`PRODUCT.md`)](./PRODUCT.md) · [Design System (`DESIGN.md`)](./DESIGN.md) · [Engineering Audit (`AUDIT.md`)](./AUDIT.md)** | Locked product principles & pricing facts, Daylight Editorial + Obsidian Operational Chrome tokens, and full Sprints 0–3 + post-Sprint 3 verification audit ledger. |

---

## Core Architectural Decisions at a Glance

- **Strict Stream Isolation:** Transactional (`pool_tx_shared_warm`) and Broadcast (`pool_mkt_shared_warm`) traffic never share queues or IPs; `T0`/`T1` new tenants are isolated on `pool_probation_ses` (AWS SES) until trust is earned.
- **Hybrid MTA Economics:** Native Linux KumoMTA (Rust + Tokio + RocksDB + Lua TSA), Postfix/Sendmail, or Pure-Go Direct-MX handles primary delivery while AWS SES acts as probation shield, IP-warmup spillover, and automatic ISP-throttling failover.
- **Unbypassable 4-Layer Guard + In-Process Hard Safety Floor (`< 45ms` p95):**
  1. **In-Process Hard Safety Floor (`safety_floor.go`):** Always blocks executable/APK/malware attachments, active HTML scripts (`<script>`/`<iframe>`/inline events/`javascript:`), lookalike bank/phishing URLs, AI phishing `>= 0.92`, and spam `>= 12.0`—even if the external Guard Engine is offline or `monitor_only` is requested.
  2. **Fail-Closed Outbound & Fail-Safe Inbound (`guard_policy.go`):** Outbound API, SMTP, and Mailbox sends fail **CLOSED** (refuse delivery) if Guard is unreachable; inbound Mailbox & Parse receives fail **SAFE** into Spam quarantine with **Hard-Floor Spam Lock** and neutralized HTML scripts.
  3. **L1–L4 Full Pipeline:** Valkey/Redis 8 GCRA + Dynamic Trust Score (`T0–T4`), Suppression Bloom + 50k DEA + MX hygiene, Outbound Rspamd (`/checkv2`) + URL threat intel + ClamAV, and EN + Bahasa Indonesia AI Phishing Inspector + Async Python LLM Quarantine Adjudicator.
- **Full Hosted Mailboxes & 3-Pane Webmail (`/mail` & `/console/mailboxes`):** Custom-domain Maildir++ storage, Dovecot IMAP (`993`)/POP3 (`995`) & Postfix virtual map exporters, aliases, catch-all, auto-reply, conversation threading, and Admin Mailbox Oversight (`/admin/mailboxes`).
- **Multi-Surface Next.js 15 Standalone Web App:** Daylight Editorial marketing site (`/` `/pricing` `/guard-engine` `/compliance`), 18-page Customer Console (`/console/*`), 3-Pane Webmail (`/mail`), 18-page Internal Admin Panel (`/admin/*`), and zero-login Hosted Preference Center (`/preferences/[token]`) with full **EN / ID** bilingual parity.

---

## Polyglot Clean Architecture Repository Layout

```text
send-it/
├── install.sh                      # Single universal polyglot installer (POSIX sh + Windows PowerShell 5.1/7+)
├── .github/workflows/
│   ├── ci.yml                      # Cross-platform CI (6-target Go matrix, installer verify on Linux/macOS/Windows, Rust, Python, SDKs, Web)
│   └── release.yml                 # Cross-platform Release CD (native bundles for 6 targets, standalone Web, SHA256SUMS, multi-arch GHCR)
├── docs/                           # USAGE, DOCS, OpenAPI 3.1, Architecture, PRD, Business, Stack, ERD, Flow, Roadmap, Admin Panel
├── infra/
│   ├── linux/                      # Native Ubuntu 24.04 / Debian 12 installer, systemd units, Postfix, Dovecot IMAP/POP3, sysctl
│   ├── docker-compose.yml          # Optional local dev stack (Postgres, ClickHouse, Valkey, NATS, Rspamd, KumoMTA, Mailpit)
│   ├── migrations/                 # Postgres (001–006) & ClickHouse (001–002) schemas
│   ├── rspamd/local.d/             # Outbound-tuned Rspamd settings (tx_outbound / mkt_outbound)
│   └── kumomta/init.lua            # Hybrid KumoMTA + AWS SES / Dev Mailpit routing policy
├── services/
│   ├── rust/guard-engine/          # Rust 4-Layer Guard Engine (:8081) — domain / application+dto / infrastructure / interfaces
│   ├── python/ai-adjudicator/      # Python FastAPI Async AI Adjudicator (:8082) — domain / application+dto / infrastructure / interfaces
│   └── go/
│       ├── cmd/ingest-api/         # Thin HTTP REST API composition root (:8080)
│       ├── cmd/smtp-ingress/       # Thin SMTP Relay composition root (:587 STARTTLS / :465 SMTPS / :2525)
│       └── internal/
│           ├── application/        # Explicit DTOs (dto/), cross-module use cases (usecase/) & background workers (worker/)
│           ├── modules/            # 22 Modular Bounded Contexts (messaging, mailbox, apikey, adminauth, rbac, domainonboarding, governance, compliance, customerportal, engagement, finopsstudio, ...)
│           ├── infrastructure/     # config, persistence (pgx/valkey/nats/clickhouse), netguard, crypto/{dkim,totp,tracking}, dns, guard/{client,safety_floor}, mta, ratelimit
│           └── interfaces/         # Delivery adapters: httpapi/ (incl. guard_policy.go) & smtpapi/
├── apps/web/                       # Next.js 15 standalone + React 19: (marketing), /console/* (18p), /mail, /admin/* (18p), /preferences/[token]
├── sdks/
│   ├── typescript/                 # Official @send-it/sdk (zero-dep Fetch + Edge-safe Web Crypto HMAC-SHA256 helper)
│   └── go/                         # Official github.com/send-it/sendit-go typed client + tests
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
| **[`.github/workflows/ci.yml`](./.github/workflows/ci.yml)** | Push / PR to `main` | Go race tests, **6-target Go cross-compile matrix** (`linux`/`darwin`/`windows` × `amd64`/`arm64`), **polyglot `install.sh` verification on Ubuntu, macOS, and Windows (PowerShell 5.1, pwsh 7, Git Bash)**, Rust Guard `test` + `clippy`, Python AI Adjudicator tests, Go & TS SDKs, and Next.js standalone build. |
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

## Local Development Quickstart

1. Copy `.env.example` to `.env` (optional; `SENDIT_ENV=development` defaults are built in for local runs).
2. Start local infrastructure (optional — required for Postgres/ClickHouse/Valkey/NATS/Rspamd/KumoMTA/Mailpit):
   ```powershell
   docker compose -f infra/docker-compose.yml up -d
   ```
3. Run tests across Go, Rust, Python, and SDKs:
   ```powershell
   cd services/go; go test -race ./...
   cd services/rust/guard-engine; cargo test
   cd services/python/ai-adjudicator; python -m unittest discover -s tests -v
   cd sdks/go; go test -race -v ./...
   cd sdks/typescript; npm run build; npm test
   ```
4. Launch all services + Next.js Web App (or run individually):
   ```powershell
   .\scripts\dev.ps1
   ```
   - **Public Landing / Pricing / Guard Engine / Compliance:** `http://localhost:3000` (`/` · `/pricing` · `/guard-engine` · `/compliance`)
   - **Customer Console (18 dedicated modules):** `http://localhost:3000/console`
   - **Hosted 3-Pane Webmail Client:** `http://localhost:3000/mail`
   - **Internal Admin Panel (18 dedicated modules + TOTP MFA):** `http://localhost:3000/admin`
   - **REST API:** `http://localhost:8080/healthz`
   - **Rust Guard Engine:** `http://localhost:8081/healthz`
   - **Python AI Adjudicator:** `http://localhost:8082/healthz`
   - **SMTP Relay:** `localhost:2525` (`AUTH PLAIN`, dev key `sk_test_dev_sendit_001`)
   - **Mailpit UI (if Docker Compose is up):** `http://localhost:8025`

See **[`docs/USAGE.md`](./docs/USAGE.md)** for full step-by-step operational usage across all consoles, Hosted Mailboxes, IMAP/POP3/SMTP clients, and production deployments.

