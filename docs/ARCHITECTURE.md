# Send-It Service Architecture (Clean Architecture + DTO + Modular)

All backend microservices in Send-It follow **Clean Architecture**, explicit **Data Transfer Objects (DTOs)**, and **Modular Bounded Contexts** with proper domain-driven file and folder naming.

## Core Architectural Principles

1. **Dependency Rule:** Outer delivery/infrastructure layers depend inward on application use cases, DTOs, and pure domain modules. Domain entities and ports never depend on HTTP routers, SMTP sockets, or external clients.
2. **Explicit DTO Layer:** Every transport boundary (HTTP JSON, SMTP submission, Rust Axum, Python FastAPI) maps incoming payloads into explicit Request/Response DTOs with validation and domain mappers — keeping wire schemas decoupled from internal domain models.
3. **Modular Bounded Contexts:** Every service and package is organized and named strictly by its business domain responsibility (e.g., `messaging`, `domainonboarding`, `governance`, `compliance`, `customerportal`, `engagement`, `finopsstudio`) rather than roadmap phases or waves.
4. **Thin Composition Roots:** Service entrypoints (`cmd/ingest-api/main.go`, `cmd/smtp-ingress/main.go`, `src/main.rs`, `app.py`) only load typed configuration, wire dependency injection, and start listeners.

---

## 1. Go Services (`services/go`)

Shared zero-dependency Go 1.25 module producing two static native Linux `amd64` binaries (`sendit-ingest-api` and `sendit-smtp-ingress`):

```text
services/go/
├── cmd/
│   ├── ingest-api/main.go                  # Thin HTTP API composition root
│   └── smtp-ingress/main.go                # Thin SMTP RFC 5321/3207 composition root
└── internal/
    ├── application/
    │   ├── dto/                            # Explicit Request & Response DTOs by domain
    │   │   ├── messaging_dto.go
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
    │   └── usecase/                        # Application use cases
    │       └── smtp_submission_usecase.go
    ├── modules/                            # 21 Modular Bounded Contexts
    │   ├── adminauth/                      # Admin credentials, MFA sessions, IP allowlist, impersonation
    │   ├── apikey/                         # Scoped API keys, salted SHA-256 hashing, CIDR allowlists
    │   ├── audience/                       # Contact lists, CSV hygiene, UU PDP consent ledger, segments
    │   ├── automation/                     # Event-triggered drip workflows
    │   ├── billing/                        # Dual-currency plans (IDR 11% PPN / USD), Midtrans & Stripe webhooks
    │   ├── campaign/                       # Broadcast campaigns, legacy templates & A/B experiments
    │   ├── compliance/                     # Tenant KYC, lookalike detector, KumoMTA shaping/radar, UU PDP breaches, DSAR, legal hold, status incidents
    │   ├── customerportal/                 # Customer auth/MFA, workspace team RBAC, onboarding, sandbox inbox, versioned multi-locale template studio, streams & scheduling
    │   ├── deliverability/                 # RBL watchdog, DMARC RUA XML parser, FBL circuit breaker
    │   ├── domainonboarding/               # Sender domain onboarding, 2048-bit DKIM generation, DNS verification & admin approval
    │   ├── engagement/                     # Branded preference center, contact 360 engagement scoring, auto-sunset, proactive alerts & health coach
    │   ├── enterprise/                     # SHA-256 hash-chained audit ledger, SSO/SAML, residency, BYOIP & Coretax e-Faktur
    │   ├── finopsstudio/                   # Visual block email builder, AI send-time optimization, self-serve billing forecast/spend-cap/NPWP, SIEM export & MCP manifest
    │   ├── governance/                     # Maker-checker four-eyes approvals, kill switches, feature flags, quota overrides & guard policy studio
    │   ├── inbound/                        # Inbound MIME & attachment parser
    │   ├── ippool/                         # Dedicated IP pools, 30-day warmup & failover
    │   ├── messaging/                      # Message logs, idempotency, quarantine queue, trust circuit breaker & suppressions
    │   ├── rbac/                           # Dynamic Explicit-Deny RBAC & server-driven navigation menus
    │   ├── verifier/                       # Real-time & bulk email verification engine
    │   ├── webhooks/                       # Signed outbound webhooks, retries & DLQ replay
    │   └── workspace/                      # Agency parent/sub-account workspaces
    ├── infrastructure/                     # Technical adapters & shared plumbing
    │   ├── config/                         # Typed env configuration (IngestConfig, SMTPConfig)
    │   ├── crypto/
    │   │   ├── dkim/                       # 2048-bit RSA DKIM signer
    │   │   ├── totp/                       # RFC 6238 TOTP generator & verifier
    │   │   └── tracking/                   # HMAC-SHA256 tracking & RFC 8058 unsubscribe signer
    │   ├── dns/                            # SPF/DKIM/DMARC/MX DNS auditor
    │   ├── guard/                          # Guard Engine Evaluator port & HTTP client
    │   ├── mta/                            # Native Linux 3-driver MTA relay (KumoMTA, Sendmail/Postfix, Direct-MX)
    │   └── ratelimit/                      # GCRA token-bucket rate limiter
    └── interfaces/                         # Delivery adapters (outer ring)
        ├── httpapi/                        # Modular HTTP REST handlers & E2E integration tests
        └── smtpapi/                        # RFC 5321/3207 STARTTLS/SMTPS server & integration tests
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

## 4. Web Console API Clients (`apps/web/src/lib`)

All frontend API clients use explicit domain names aligned with backend bounded contexts:
- `api.ts` — Core messaging, Guard pre-send check, domains, broadcasts, verifier, deliverability, automations & enterprise APIs
- `adminApi.ts` — Internal Admin Panel (RBAC, SDUI menus, abuse desk, MTA fleet, governance, compliance & privacy)
- `customerPortalApi.ts` — Customer Auth/MFA, team RBAC, onboarding, virtual sandbox, versioned template studio, streams & scheduling
- `engagementDeliverabilityApi.ts` — Hosted preference center, contact 360° engagement & auto-sunset, proactive alerts & deliverability coach
- `studioFinopsApi.ts` — Visual block email builder, AI send-time optimization, self-serve billing/spend-cap/NPWP/e-Faktur, SIEM export & MCP manifest
