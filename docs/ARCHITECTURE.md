# Send-It Service Architecture (Clean Architecture + DTO + Modular)

All backend microservices in Send-It follow **Clean Architecture**, explicit **Data Transfer Objects (DTOs)**, and **Modular Bounded Contexts** with proper domain-driven file and folder naming.

## Core Architectural Principles

1. **Dependency Rule:** Outer delivery/infrastructure layers depend inward on application use cases, DTOs, and pure domain modules. Domain entities and ports never depend on HTTP routers, SMTP sockets, or external clients.
2. **Explicit DTO Layer:** Every transport boundary (HTTP JSON, SMTP submission, Rust Axum, Python FastAPI) maps incoming payloads into explicit Request/Response DTOs with validation and domain mappers — keeping wire schemas decoupled from internal domain models.
3. **Modular Bounded Contexts:** Every service and package is organized and named strictly by its business domain responsibility (e.g., `messaging`, `domainonboarding`, `governance`, `compliance`, `customerportal`, `engagement`, `finopsstudio`) rather than roadmap phases or waves.
4. **Thin Composition Roots:** Service entrypoints (`cmd/ingest-api/main.go`, `cmd/smtp-ingress/main.go`, `src/main.rs`, `app.py`) only load typed configuration, wire dependency injection, and start listeners.

---

## 1. Go Services (`services/go`)

Go 1.25 modular backend (`pgx/v5`, `go-redis/v9`, `nats.go`) cross-compiled as static `CGO_ENABLED=0` binaries across **6 OS/arch targets** (`linux`/`darwin`/`windows` × `amd64`/`arm64`) for `sendit-ingest-api` and `sendit-smtp-ingress`:

```text
services/go/
├── cmd/
│   ├── ingest-api/main.go                  # Thin HTTP API composition root + background workers + graceful shutdown
│   └── smtp-ingress/main.go                # Thin SMTP RFC 5321/3207 STARTTLS/SMTPS composition root + TLS hot-reload
└── internal/
    ├── application/
    │   ├── dto/                            # Explicit Request & Response DTOs by domain
    │   │   ├── messaging_dto.go
    │   │   ├── mailbox_dto.go
    │   │   ├── domain_onboarding_dto.go
    │   │   ├── webhook_apikey_dto.go
    │   │   ├── marketing_billing_dto.go
    │   │   ├── deliverability_inbound_dto.go
    │   │   ├── automation_enterprise_dto.go
    │   │   ├── admin_security_rbac_dto.go
    │   │   ├── admin_operations_dto.go
    │   │   ├── admin_governance_dto.go
    │   │   ├── admin_compliance_dto.go
    │   │   ├── customer_portal_dto.go
    │   │   ├── engagement_alerts_dto.go
    │   │   └── studio_finops_dto.go
    │   ├── usecase/                        # Cross-module application use cases
    │   │   └── smtp_submission_usecase.go  # Full Guard + Hard Safety Floor + Domain/Billing/Kill-Switch SMTP submission
    │   └── worker/                         # Background scheduler (send_at, drip steps, alerts, warmup resets, sunset)
    ├── modules/                            # 22 Modular Bounded Contexts
    │   ├── adminauth/                      # Admin credentials (PBKDF2), RFC 6238 TOTP/Step-Up MFA, IP allowlist, 15m JIT impersonation
    │   ├── apikey/                         # Scoped API keys, salted SHA-256 hashing, CIDR allowlists, expiry enforcement
    │   ├── audience/                       # Contact lists, CSV hygiene, UU PDP consent ledger, dynamic segments
    │   ├── automation/                     # Event-triggered multi-step drip workflows
    │   ├── billing/                        # Dual-currency plans (IDR PMK 131/2024 11% PPN / USD), idempotent Midtrans & Stripe settlement
    │   ├── campaign/                       # Broadcast campaigns, preflight gate, A/B experiments & link rewriting
    │   ├── compliance/                     # Tenant KYC, lookalike detector, KumoMTA shaping/radar, UU PDP breaches, DSAR, legal hold, status incidents
    │   ├── customerportal/                 # Customer auth/MFA, workspace team RBAC, onboarding, sandbox inbox, versioned multi-locale template studio, streams & scheduling
    │   ├── deliverability/                 # RBL watchdog, DMARC RUA XML parser, FBL circuit breaker & auto-freeze
    │   ├── domainonboarding/               # Sender domain onboarding, 2048-bit DKIM (`s1`+`s2`), exact DNS verification & admin approval
    │   ├── engagement/                     # Branded preference center, contact 360 engagement scoring, auto-sunset, proactive alerts & health coach
    │   ├── enterprise/                     # SHA-256 hash-chained audit ledger, SSO/SAML, residency, BYOIP & Coretax e-Faktur
    │   ├── finopsstudio/                   # Visual block email builder, AI send-time optimization, self-serve billing forecast/spend-cap/NPWP, SIEM export & MCP manifest
    │   ├── governance/                     # Maker-checker four-eyes approvals, kill switches, feature flags, quota overrides & guard policy studio
    │   ├── inbound/                        # Guard-protected inbound MIME & attachment parser
    │   ├── ippool/                         # Dedicated IP pools, 30-day warmup, KumoMTA Lua allocation & failover
    │   ├── mailbox/                        # Hosted custom-domain mailboxes, Maildir++ storage, aliases, threads, drafts, HTML sanitization, Hard-Floor Spam Lock, Dovecot/Postfix export
    │   ├── messaging/                      # Message logs, idempotency, quarantine queue, trust circuit breaker (`AdminFrozen`) & suppressions
    │   ├── rbac/                           # Dynamic Explicit-Deny RBAC (`Deny > Allow > Default Deny`) & server-driven navigation menus
    │   ├── verifier/                       # Real-time & bulk email verification engine (SSRF-protected, Null MX aware)
    │   ├── webhooks/                       # Bounded-pool signed outbound webhooks (SSRF-safe), retries & DLQ replay
    │   └── workspace/                      # Agency parent/sub-account workspaces
    ├── infrastructure/                     # Technical adapters & shared plumbing
    │   ├── config/                         # Typed env configuration (`IngestConfig`, `SMTPConfig`, fail-closed `ValidateProduction`)
    │   ├── crypto/
    │   │   ├── dkim/                       # RFC 6376 2048-bit RSA DKIM signer (per-domain key resolver)
    │   │   ├── totp/                       # RFC 6238 TOTP generator, verifier & replay tracker
    │   │   └── tracking/                   # Purpose- & expiry-bound HMAC-SHA256 tracking & RFC 8058 unsubscribe signer
    │   ├── dns/                            # SPF/DKIM/DMARC (`p=` vs `sp=`)/MX DNS auditor
    │   ├── guard/                          # Guard Engine HTTP client + unbypassable in-process `safety_floor.go`
    │   ├── mta/                            # Native Linux 3-driver MTA relay (KumoMTA, Sendmail/Postfix, Direct-MX) + MIME/attachment builder
    │   ├── netguard/                       # Shared SSRF-blocking `net.Dialer` & HTTP client (blocks loopback/RFC1918/metadata/CGNAT)
    │   ├── persistence/                    # PostgreSQL `pgx/v5` + migrations, Valkey GCRA/PubSub, NATS JetStream, ClickHouse batch writer, atomic file snapshot
    │   └── ratelimit/                      # Distributed Valkey / in-memory GCRA token-bucket rate limiter
    └── interfaces/                         # Delivery adapters (outer ring)
        ├── httpapi/                        # Modular HTTP REST handlers, `guard_policy.go` (fail-closed outbound / fail-safe inbound), `mailbox_handler.go`, E2E & Guard Safety regression tests
        └── smtpapi/                        # RFC 5321/3207 STARTTLS/SMTPS server (bounded lines/DATA, smuggling protection) & integration tests
```

---

## 2. Rust Guard Engine (`services/rust/guard-engine`)

4-Layer Anti-Fraud, Recipient Hygiene, Spam & AI Phishing Guard Engine structured in 4 strict Clean Architecture layers:

```text
services/rust/guard-engine/src/
├── main.rs                                 # Composition root (env config, DI wiring, Axum server)
├── lib.rs                                  # Library root
├── domain/
│   ├── entities.rs                         # Pure domain entities & value objects
│   ├── policy.rs                           # Verdict decision matrix, thresholds & deliverability scoring
│   └── ports.rs                            # Trait ports (VelocityLimiter, SuppressionRepository, SpamScanner, PhishingClassifier)
├── application/
│   ├── dto/                                # Evaluation, Suppression & Health DTOs + From/Into mappers
│   └── usecases/                           # EvaluateEmailUseCase, ManageSuppressionsUseCase
├── infrastructure/
│   ├── memory_suppression_repository.rs    # L2 suppression repository & recipient hygiene checks
│   ├── memory_velocity_limiter.rs          # L1 sliding-window velocity limiter
│   ├── rspamd_spam_scanner.rs              # L3 Rspamd HTTP client + MIME/URL/malware scanner
│   └── multilingual_phishing_classifier.rs # L4 EN + ID brand/credential/APK/BEC/crypto phishing classifier
└── interfaces/http/
    ├── router.rs                           # Axum router & AppState
    ├── health_handler.rs
    ├── evaluation_handler.rs
    └── suppression_handler.rs
```

---

## 3. Python AI Quarantine Adjudicator (`services/python/ai-adjudicator`)

Async bilingual (EN + ID) gray-zone quarantine adjudicator following identical Clean Architecture boundaries:

```text
services/python/ai-adjudicator/
├── app.py                                  # Thin ASGI entrypoint (`uvicorn app:app`)
├── src/
│   ├── domain/
│   │   ├── entities.py                     # QuarantineMessage, AdjudicationVerdict, Recommendation
│   │   ├── ports.py                        # RemoteAdjudicatorPort protocol
│   │   └── deterministic_evaluator.py      # Offline bilingual contextual evaluator
│   ├── application/
│   │   ├── dto/adjudication_dto.py         # Request/Response/Health DTOs + domain mappers
│   │   └── usecases/adjudicate_quarantine_usecase.py
│   ├── infrastructure/
│   │   ├── config.py                       # Typed AdjudicatorConfig
│   │   └── openai_compatible_adjudicator.py # OpenAI/Ollama/Gemini HTTP adapter
│   └── interfaces/http/
│       ├── schemas.py                      # FastAPI Pydantic HTTP schemas
│       ├── container.py                    # Dependency injection factory
│       └── fastapi_app.py                  # FastAPI routes
└── tests/
    └── test_adjudicate_quarantine_usecase.py
```

---

## 4. Next.js 15 Standalone Web Application (`apps/web`)

Built with `output: "standalone"` (with `outputFileTracingRoot` pinned to `apps/web`), bilingual **EN / ID** i18n (`src/lib/i18n/`), and separated surface architectures (`DESIGN.md`):

- **App Router Surfaces (`apps/web/src/app/`):**
  - `(marketing)/` — Daylight Editorial public landing pages (`/`, `/pricing`, `/guard-engine`, `/compliance`)
  - `console/` — 18 dedicated multi-page Customer Console routes (`/console`, `/console/domains`, `/console/mailboxes`, `/console/broadcasts`, `/console/templates`, `/console/visual-builder`, `/console/contacts`, `/console/streams`, `/console/sandbox-inbox`, `/console/guard`, `/console/deliverability`, `/console/coach`, `/console/webhooks`, `/console/team`, `/console/agency`, `/console/billing`, `/console/finops`, `/console/enterprise`)
  - `mail/` — 3-pane Hosted Webmail client (`/mail`, `/mail/[folder]`) with sandboxed HTML viewer & Hard-Floor Spam Lock banners
  - `admin/` — 18 dedicated Zero-Trust Admin Panel routes (`/admin` + 17 dedicated module pages including `/admin/mailboxes` + dynamic `/admin/[...slug]`)
  - `preferences/[token]/` — Zero-login HMAC-SHA256 Hosted Preference Center
- **Domain API Clients (`apps/web/src/lib/`):**
  - `httpClient.ts` — Shared resilient HTTP client with typed errors & session/API-key headers
  - `api.ts` — Core messaging, Guard pre-send check, domains, broadcasts, verifier, deliverability, automations & enterprise APIs
  - `mailboxApi.ts` — Hosted mailboxes, aliases, Dovecot/Postfix Linux config export, Webmail messages/threads/drafts/send/receive, and Admin Mailbox oversight
  - `adminApi.ts` — Internal Admin Panel (RBAC, SDUI menus, abuse desk, MTA fleet, governance, compliance & privacy)
  - `customerPortalApi.ts` — Customer Auth/MFA (`GET /v1/user/auth/me`), team RBAC, onboarding, virtual sandbox, versioned template studio, streams & scheduling
  - `engagementDeliverabilityApi.ts` — Hosted preference center, contact 360° engagement & auto-sunset, proactive alerts & deliverability coach
  - `studioFinopsApi.ts` — Visual block email builder, AI send-time optimization, self-serve billing/spend-cap/NPWP/e-Faktur, SIEM export & MCP manifest

---

## 5. Cross-Platform Packaging, CI/CD & Universal Installer

- **Single Polyglot Installer (`install.sh`):** One executable file parsed natively by both POSIX `sh` and Windows PowerShell 5.1/7+, performing OS/arch detection, `SHA256SUMS.txt` verification, source-build fallback, cryptographic `.env` bootstrapping, `sendit` CLI generation, optional `--with-web` standalone Next.js bundle, and optional `--linux-native` MTA/Dovecot handoff.
- **Cross-Platform CI (`.github/workflows/ci.yml`):** Verifies Go race tests, 6-target Go cross-compilation, polyglot `install.sh` across Ubuntu/macOS/Windows (PowerShell 7 + 5.1 + Git Bash), Rust Guard tests + Clippy, Python Adjudicator tests, Go & TypeScript SDKs, and Next.js standalone build.
- **Cross-Platform Release CD (`.github/workflows/release.yml`):** Produces native release bundles for `linux-amd64`, `linux-arm64`, `darwin-arm64`, `darwin-amd64`, `windows-amd64`, and `windows-arm64`, standalone Web archives, `SHA256SUMS.txt`, `release-manifest.json`, GitHub Release, and multi-arch (`linux/amd64,linux/arm64`) GHCR OCI containers.
