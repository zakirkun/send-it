# Send-It Usage & Operations Guide

Practical day-to-day guide for installing, running, configuring, and operating **Send-It** across **Linux, macOS, and Windows** — covering the universal one-line installer, `sendit` CLI, Customer Console (`/console/*`), Hosted Mailboxes & 3-Pane Webmail (`/mail`), Internal Admin Panel (`/admin/*`), Guard Safety controls, Native Linux MTA/Dovecot deployment, and Cross-Platform Release CD.

> For REST API payload schemas, SDK snippets, SMTP headers, and HMAC-SHA256 webhooks, see [`docs/DOCS.md`](./DOCS.md) and [`docs/openapi.yaml`](./openapi.yaml).

---

## 1. Universal One-Line Cross-Platform Installation

One single polyglot script ([`install.sh`](../install.sh)) executes natively in **POSIX `sh`/`bash`/`zsh`** and **Windows PowerShell 5.1 / 7+**.

### Linux / macOS / WSL / Git Bash

```sh
# Install Send-It Core (Go ingest-api + smtp-ingress + Rust guard-engine + Python ai-adjudicator)
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh

# Include the standalone Next.js 15 Web Console & Webmail UI
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh -s -- --with-web

# Dry-run check (detects OS/arch, resolves release URLs, exits 0 without writing)
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh -s -- --check

# Pin a specific release tag or build directly from source
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh -s -- --version v1.0.0 --with-web
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh -s -- --from-source

# Remove installation cleanly
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sh -s -- --uninstall
```

### Windows (PowerShell 5.1 & PowerShell 7+)

```powershell
# Install Send-It Core into %LOCALAPPDATA%\Send-It
irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex

# Include standalone Next.js Web Console & Webmail
$env:SENDIT_WITH_WEB="1"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex

# Dry-run check, pin release, build from source, or uninstall
$env:SENDIT_CHECK="1"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex
$env:SENDIT_VERSION="v1.0.0"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex
$env:SENDIT_FROM_SOURCE="1"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex
$env:SENDIT_UNINSTALL="1"; irm https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | iex
```

**What the installer configures automatically:**
- Detects `linux`/`darwin`/`windows` and `amd64`/`arm64`, downloads the matching bundle, and verifies SHA-256 against `SHA256SUMS.txt` (falling back to local source build if no GitHub Release tag exists yet).
- Generates unique 32-byte cryptographic random secrets in `.env` (`SENDIT_KEY_SALT`, `ADMIN_SESSION_SECRET`, `USER_SESSION_SECRET`, `TRACKING_HMAC_SECRET`, `PREFERENCE_HMAC_SECRET`, `INTERNAL_GUARD_TOKEN`, `INTERNAL_ADJUDICATOR_TOKEN`) without ever overwriting an existing `.env`.
- Sets up Python `ai-adjudicator` virtualenv when `python3` is installed.
- Installs the unified `sendit` CLI launcher into `~/.send-it/bin` (`/opt/send-it/bin` as root) or `%LOCALAPPDATA%\Send-It\bin`.

---

## 2. Managing Services with the `sendit` CLI

```sh
sendit start     # Starts guard-engine (:8081), ai-adjudicator (:8082), ingest-api (:8080), smtp-ingress (:2525), and web (:3000)
sendit status    # Displays RUNNING / STOPPED state and PIDs for each service
sendit stop      # Gracefully stops all Send-It services
sendit version   # Prints installed release version
```

Service logs are stored under `<INSTALL_DIR>/logs/` (`ingest-api.log`, `smtp-ingress.log`, `guard-engine.log`, `ai-adjudicator.log`, `web.log`).

---

## 3. Local Development Workflow (From Source)

1. Copy `.env.example` to `.env` (defaults work out of the box when `SENDIT_ENV=development`).
2. *(Optional)* Start local PostgreSQL 17, ClickHouse, Valkey, NATS JetStream, Rspamd, KumoMTA, and Mailpit:
   ```powershell
   docker compose -f infra/docker-compose.yml up -d
   ```
3. Launch all backend services + Next.js dev server:
   ```powershell
   .\scripts\dev.ps1
   ```
4. **Live Local URLs:**

| Surface | Local URL | Purpose |
| :--- | :--- | :--- |
| **Marketing & Pricing** | `http://localhost:3000` | Public landing (`/`), pricing calculator (`/pricing`), Guard engine (`/guard-engine`), Indonesia/Global compliance (`/compliance`) |
| **Customer Console** | `http://localhost:3000/console` | 18 dedicated workspace modules (overview, domains, broadcasts, templates, visual builder, sandbox, mailboxes, guard, deliverability, billing, enterprise) |
| **Hosted Webmail Client** | `http://localhost:3000/mail` | 3-pane Webmail client (`Inbox`, `Sent`, `Drafts`, `Starred`, `Archive`, `Spam`, `Trash`, composer, threaded reader) |
| **Internal Admin Panel** | `http://localhost:3000/admin` | 18 dedicated Zero-Trust ESP ops modules with PBKDF2 + RFC 6238 TOTP MFA & Step-Up Auth |
| **Preference Center** | `http://localhost:3000/preferences/<token>` | Zero-login HMAC-SHA256 signed subscriber topic & RFC 8058 unsubscribe portal |
| **REST Ingest API** | `http://localhost:8080/healthz` | Primary HTTP API & webhook/tracking edge |
| **Rust Guard Engine** | `http://localhost:8081/healthz` | 4-Layer real-time Anti-Fraud, Hygiene, Rspamd & AI Phishing engine |
| **Python AI Adjudicator** | `http://localhost:8082/healthz` | Async bilingual (`EN`/`ID`) gray-zone quarantine adjudicator |
| **SMTP Submission Relay** | `localhost:2525` | RFC 5321/3207 SMTP relay (`AUTH PLAIN` / `AUTH LOGIN`, dev key `sk_test_dev_sendit_001`) |
| **Mailpit Dev Catcher** | `http://localhost:8025` | Local SMTP capture UI (when Docker Compose is running) |

---

## 4. Using the Customer Console (`/console/*`)

Sign in or register at `/console` (in `SENDIT_ENV=development`, seeded workspace keys like `sk_test_dev_sendit_001` are also available).

| Route | Daily Workflow |
| :--- | :--- |
| `/console` | Overview KPIs, Trust Tier (`T0–T4`), 4-step onboarding checklist, quick send test |
| `/console/domains` | Add custom domains, publish 2048-bit DKIM (`s1`/`s2`), SPF Return-Path, DMARC, tracking CNAME, run live DNS check & submit for admin approval |
| `/console/mailboxes` | Provision custom-domain mailboxes (`support@domain.com`), aliases, catch-all, auto-reply, rotate IMAP/SMTP app passwords, export Dovecot/Postfix Linux configs |
| `/console/streams` | Manage isolated Message Streams (`tx-default`, `tx-otp` Zero-Body-Retention, `mkt-default`) and `send_at` scheduled sends |
| `/console/sandbox-inbox` | Inspect captured staging/dev emails (Desktop/Mobile HTML, raw MIME, 102KB Gmail clip check, Guard score) without hitting real recipients |
| `/console/templates` & `/console/visual-builder` | Versioned multi-locale (`en`/`id`/`ms`) templates with rollback + drag-and-drop block compiler |
| `/console/contacts` & `/console/broadcasts` | UU PDP/GDPR consent ledger, CSV hygiene import, dynamic segments, A/B split campaigns, AI Send-Time Optimization (STO) |
| `/console/guard` | Live pre-send Spam/DNS/AI Phishing checker (`POST /v1/guard/check`), Quarantine queue review, Suppression list manager |
| `/console/deliverability` & `/console/coach` | Dedicated IP pools, 30-day auto-warmup, RBL watchdog, DMARC RUA XML reports, bilingual 0–100 Health Coach & Slack/Discord/Telegram alerts |
| `/console/webhooks` | Create/revoke scoped API keys (`sk_live_...`, `sk_test_...`) and HMAC-SHA256 webhooks with DLQ replay |
| `/console/team` & `/console/agency` | Workspace RBAC (`owner`/`admin`/`developer`/`marketer`/`billing`/`readonly`), TOTP MFA, client sub-accounts, inbound MIME parser |
| `/console/billing` & `/console/finops` | IDR (Midtrans/Xendit) & USD (Stripe) subscriptions, usage forecast, hard monthly spend caps, 16-digit PKP NPWP, self-serve Coretax e-Faktur (PMK 131/2024 11% PPN) |
| `/console/enterprise` | SAML/SSO config, data residency (`id-jkt`/`sg-sin`/`eu-fra`), BYOIP, SHA-256 audit log verification & CSV/NDJSON/CEF SIEM export, MCP AI-agent manifest |

---

## 5. Using Hosted Mailboxes & Webmail (`/mail` & IMAP/POP3/SMTP)

### Provisioning a Mailbox
1. Open `/console/mailboxes` and create a mailbox (e.g., `billing@yourdomain.com`) with storage quota, optional catch-all, auto-reply, and signature.
2. Copy the generated PBKDF2 app password (shown once; rotatable anytime via `POST /v1/mailboxes/{id}/rotate-password`).
3. Create forwarding aliases (e.g., `hello@yourdomain.com` -> `billing@yourdomain.com`) under the Aliases tab.
4. Click **Open Webmail** (`/mail`) to read threads, compose/reply/forward, save drafts, star, label, archive, or manage Spam/Trash.

### Connecting Apple Mail, Thunderbird, Outlook, or Mobile Clients
Use the exact IMAP/POP3/SMTP settings displayed in `/console/mailboxes` (or `GET /v1/mailboxes/{id}`):

| Protocol | Host | Port | Security | Auth |
| :--- | :--- | :---: | :--- | :--- |
| **IMAP (Receive)** | `mail.<your-domain>` | `993` | Implicit TLS (`SSL/TLS`) | Mailbox address + App Password |
| **POP3 (Receive)** | `mail.<your-domain>` | `995` | Implicit TLS (`SSL/TLS`) | Mailbox address + App Password |
| **SMTP (Send)** | `smtp.<your-domain>` | `587` / `465` | `STARTTLS` (`587`) / Implicit TLS (`465`) | Mailbox address + App Password |

### Native Linux Dovecot + Postfix Export
Download ready-to-apply virtual mailbox maps from `/console/mailboxes` or `GET /v1/mailboxes/linux-config` for `/etc/dovecot/users`, `/etc/postfix/vmailbox`, and `/etc/postfix/valias` backed by Maildir++ (`SENDIT_MAILDIR_ROOT=/var/mail/vhosts`).

---

## 6. Guard Safety Guarantees (Always Enforced)

Send-It enforces an **unbypassable in-process Hard Safety Floor** (`services/go/internal/infrastructure/guard/safety_floor.go` + `httpapi/guard_policy.go`) across **REST API sends, SMTP relay, Mailbox outbound sends, Mailbox inbound receives, and Inbound MIME parse**:

1. **In-Process Hard Safety Floor (Zero-Network Fallback):** Always blocks executable/APK/malware attachments (`.apk`, `.exe`, `.bat`, `.ps1`, `.jar`, `.dll`, double-extension spoofing, executable MIME types), active HTML XSS payloads (`<script>`, `<iframe>`, `javascript:`, inline `on*=` handlers), known lookalike banking/phishing URLs, EN/ID high-confidence phishing (`>= 0.92`), and extreme spam (`>= 12.0`) — even if `monitor_only` is requested or the external Rust Guard Engine is unreachable.
2. **Fail-Closed Outbound:** If the Rust Guard Engine is unreachable during `POST /v1/emails`, `POST /v1/emails/batch`, `POST /v1/mailboxes/{id}/send`, or SMTP `DATA`, Send-It **refuses outbound dispatch** (`503` / `451`) rather than sending unchecked mail.
3. **Fail-Safe Inbound:** If the Rust Guard Engine is unreachable during `POST /v1/mailboxes/receive` or `POST /v1/inbound/parse`, Send-It **never fails open to Inbox** — it routes the message safely to **Spam** (`quarantine`) with `GUARD_ENGINE_DEGRADED_QUARANTINE`.
4. **Hard-Floor Spam Lock & HTML Script Neutralization:** Messages quarantined in Spam due to Hard Safety Floor triggers (`malware`, `phishing`, `active_script`) **cannot be moved to Inbox** (`403 guard_hard_floor_locked` — only deleted/trashed), and all received HTML bodies have active scripts/event handlers stripped server-side before storage and rendering.
5. **Admin Freeze & Verified Spam-Trap Locks:** Workspaces frozen by Trust & Safety (`AdminFrozen`) cannot self-unfreeze or send via API, SMTP, or Mailbox until cleared by an admin with Step-Up MFA.

---

## 7. Operating the Internal Admin Panel (`/admin/*`)

Internal operators authenticate separately from customer accounts at `/admin` using **PBKDF2-HMAC-SHA256 + RFC 6238 TOTP MFA**. Navigation is 100% **Server-Driven (SDUI)** via `GET /v1/admin/me/navigation` compiled from Dynamic RBAC (`Explicit Deny > Explicit Allow > Default Deny`).

High-impact actions (RBAC/Menu edits, domain suspend/override, IP drain, Kill Switches, JIT tenant impersonation, Admin Mailbox suspend/resize, and suppression delist) require fresh **Step-Up MFA (`<= 15m`)** and append to the **SHA-256 hash-chained Audit Log** (`/admin/audit`). See [`docs/ADMIN_PANEL.md`](./ADMIN_PANEL.md) for all 18 admin routes and role matrices.

---

## 8. Native Linux Production Deployment (Ubuntu 24.04 / Debian 12)

Deploy without Docker using one of three native delivery drivers (`kumomta`, `postfix`, or `direct_mx`) plus Dovecot Maildir++ mailboxes, Let's Encrypt TLS (with `0640` certbot deploy-hook), and systemd units:

```sh
curl -fsSL https://raw.githubusercontent.com/zakirkun/send-it/main/install.sh | sudo sh -s -- \
  --linux-native \
  --driver=kumomta \
  --hostname=mta01.yourdomain.com \
  --domain=yourdomain.com \
  --email=postmaster@yourdomain.com
```

Or run the bundled Linux provisioner directly from a cloned repo:
```sh
sudo ./infra/linux/install-native-linux.sh \
  --driver=kumomta \
  --hostname=mta01.yourdomain.com \
  --domain=yourdomain.com \
  --email=postmaster@yourdomain.com
```

### Critical Production Environment Variables
Outside `SENDIT_ENV=development`, `ingest-api` fails closed on startup unless every signing secret is set to `>= 32` bytes:
- `ADMIN_SESSION_SECRET`, `USER_SESSION_SECRET`, `TRACKING_HMAC_SECRET`, `PREFERENCE_HMAC_SECRET`, `SENDIT_KEY_SALT`
- `INTERNAL_GUARD_TOKEN`, `INTERNAL_ADJUDICATOR_TOKEN`, `INTERNAL_KUMOMTA_TOKEN`
- `ENFORCE_DOMAIN_APPROVAL=true`, `SMTP_REQUIRE_TLS=true` (requires `SMTP_TLS_CERT` + `SMTP_TLS_KEY`), `ALLOWED_CORS_ORIGINS`
- `DATABASE_URL`, `VALKEY_URL`, `NATS_URL`, `CLICKHOUSE_URL`, `SENDIT_MAILDIR_ROOT`

See [`.env.example`](../.env.example) and [`infra/linux/send-it.env.example`](../infra/linux/send-it.env.example) for the complete reference.

---

## 9. Cutting a Cross-Platform Release (CI/CD)

Push a semantic version tag (or run **Send-It Cross-Platform Release CD** via GitHub Actions `workflow_dispatch`):

```sh
git tag v1.0.0
git push origin v1.0.0
```

[`.github/workflows/release.yml`](../.github/workflows/release.yml) automatically:
1. Runs Go race tests, Rust Guard tests, and Python AI Adjudicator tests.
2. Builds native Go + Rust + Python + Infra archives across **6 targets** (`linux-amd64`, `linux-arm64`, `darwin-arm64`, `darwin-amd64`, `windows-amd64`, `windows-arm64`).
3. Packages standalone Next.js 15 web bundles (`.tar.gz` and `.zip`).
4. Publishes `SHA256SUMS.txt`, `release-manifest.json`, `install.sh`, and all archives to the GitHub Release.
5. Builds and pushes multi-arch (`linux/amd64,linux/arm64`) OCI images to GHCR (`send-it-ingest-api`, `send-it-smtp-ingress`, `send-it-guard-engine`, `send-it-ai-adjudicator`, `send-it-web`).
