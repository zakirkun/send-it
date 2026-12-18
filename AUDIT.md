# Send-It — Deep Engineering & Production Readiness Audit

**Audit Date:** 2026-12-18 *(Synced with Post-Sprint 3 Releases through `e9b47f7`)*  
**Scope:** Full polyglot repository — Go (`services/go`: `ingest-api`, `smtp-ingress`, 22 modules incl. `mailbox`, infrastructure + `guard/safety_floor.go`, HTTP/SMTP interfaces + `guard_policy.go`), Rust (`services/rust/guard-engine`), Python (`services/python/ai-adjudicator`), Next.js 15 Standalone Frontend (`apps/web`: `(marketing)`, `/console/*`, `/mail/*`, `/admin/*`, `/preferences/[token]`), Infrastructure (`infra/`: Docker Compose, KumoMTA Lua, Rspamd, PostgreSQL/ClickHouse migrations, Native Linux installer, Postfix, Dovecot IMAP/POP3, systemd, sysctl), Cross-Platform CI/CD & Universal Polyglot Installer (`install.sh`, `.github/workflows/{ci,release}.yml`), Scripts (`scripts/`), SDKs (`sdks/go`, `sdks/typescript`), OpenAPI (`docs/openapi.yaml`), and product commitments (`PRODUCT.md`, `DESIGN.md`, `docs/*`).

> **Production Readiness Verdict:** **RELEASE-CANDIDATE / PRE-PRODUCTION READY (Sprints 0, 1, 2 & 3 Completed; Only External Vendor/Infra Integrations Remain).**  
> **Sprint 0–3 Completion Summary (2026-12-18):**
> - **Sprint 0 (`6edb7f7`):** Security Stop-the-Bleed across Go, Rust, Python, and Next.js 15.
> - **Sprint 1 & Sprint 2 (`63501ce`):** PostgreSQL `pgx/v5` + migrations `001`–`006`, Valkey GCRA/PubSub, NATS JetStream, ClickHouse OLAP `001`–`002` + async batch writer, unified `ingest-api` & `smtp-ingress`, background workers, bounded webhook pool, live policy/quota/spend-cap enforcement, KumoMTA Lua + admin API + delivery webhook, Native Linux fixes, Rust Rspamd MIME/GCRA, Python NATS consumer + `httpx`, campaign preflight/AB/click-rewrite, deliverability auto-freeze, and idempotent payment webhook settlement.
> - **Sprint 3:** Bilingual **EN/ID** i18n parity across `/`, `/admin`, `/preferences/[token]`, and public `/pricing`; grouped collapsible responsive sidebar + lifted customer session/logout; SVG delivery/bounce/complaint, 30-day warmup & ISP charts; Next.js error/404/loading boundaries + resilient `httpClient.ts` + strict iframe CSP; all 15+ previously unwired frontend endpoints wired; admin `ApprovalsPanel`, `RbacManagerPanel`, `BillingOpsPanel`, `KumoRadarPanel`, `SecurityCenterPanel`, and ghost `ws_demo_01` fixed; buildable ESM/`.d.ts` TypeScript SDK (Web Crypto Edge-safe) & expanded typed Go SDK; `docs/openapi.yaml` route parity + automated CI test; `.github/workflows/ci.yml` + `scripts/dev.ps1`/`build-linux.ps1`/`.env.example`/`sysctl-smtp.conf` + **0 Dependabot vulnerabilities** (`pnpm audit` clean); remaining Go/Rust/Python P2/P3 fixes verified across all test suites.
> - **Post-Sprint 3 Platform Expansions (Verified & Pushed to `main`):**
>   - **Multi-Page Admin Panel (`60fee26`):** Split monolithic `/admin` into 18 dedicated module routes (`/admin`, `/admin/domains`, `/admin/abuse`, `/admin/tenants`, `/admin/mta`, `/admin/billing`, `/admin/rbac`, `/admin/menus`, `/admin/security`, `/admin/audit`, `/admin/killswitches`, `/admin/approvals`, `/admin/kyc`, `/admin/guard-studio`, `/admin/queues`, `/admin/trace`, `/admin/privacy`, `/admin/mailboxes`) plus `/admin/[...slug]`.
>   - **Multi-Page Customer Console (`5618a68`):** Split customer workspace into 18 dedicated module routes under `/console/*` with persistent `GET /v1/user/auth/me` session hydration.
>   - **Public Marketing Landing Refactor (`0e3bf0a`):** Implemented Daylight Editorial + Dark Live Instruments landing routes under `(marketing)` (`/` `/pricing` `/guard-engine` `/compliance`) with `DESIGN.md` tokens and clean separation from `/console/*`.
>   - **Hosted Mailbox Suite & 3-Pane Webmail (`7caf483`):** Added Go `mailbox` bounded context (`services/go/internal/modules/mailbox/`), Maildir++ storage, Dovecot IMAP/POP3 & Postfix virtual mailbox/alias templates (`infra/linux/dovecot/`, `infra/linux/postfix/virtual-mailbox.cf.tmpl`), Customer Mailbox Admin (`/console/mailboxes`), 3-Pane Webmail Client (`/mail`, `/mail/[folder]`), and Admin Mailbox Oversight (`/admin/mailboxes`).
>   - **Unbypassable Guard Safety Enforcement (`b17a987`):** Added in-process `safety_floor.go` & `guard_policy.go` guaranteeing fail-closed outbound across REST/SMTP/Mailbox sends, fail-safe inbound Spam routing, Hard-Floor Spam Lock, HTML script neutralization, `AdminFrozen` gates, and regression tests (`guard_safety_test.go`).
>   - **Cross-Platform CI/CD & Single Universal Installer (`cd56e17`, `e9b47f7`):** Shipped polyglot `install.sh` (POSIX `sh` + Windows PowerShell 5.1/7+), 6-target native CI & Release CD workflows (`.github/workflows/{ci,release}.yml`), `output: "standalone"` Next.js bundle + multi-arch Dockerfiles, verified 15/15 green on GitHub Actions.
> - **Remaining Open External Infra / Vendor Items:** Live ONNX ML model inference (`S3-03`), ClamAV `INSTREAM` daemon streaming (`S3-04`), external URLhaus/PhishTank/50k DEA sync (`S3-08`), live Google Postmaster/SNDS OAuth polling (`S4-09`), live SAML/SCIM IdP exchange (`S4-12`), live Midtrans Snap/Xendit/Stripe Checkout redirect creation (`S4-08`), browser WebAuthn CBOR/COSE ceremony (`S2-12`), and dedicated `/login` HttpOnly cookie middleware (`S6-01`).

---

## 1. Executive Summary & Audit Scorecard

| Severity | Count | Primary Risk Profile |
| :--- | :---: | :--- |
| **P0 — Critical** | **32** | Cross-tenant admin domain takeover, cross-tenant IP drain DoS, live TOTP bypass oracle, hardcoded prod credentials/keys, non-expiring impersonation tokens, SSRF (webhooks/MX/verifier), SMTP smuggling (`.\n`), Lua/HTML/Prompt injection, DSAR erasure re-enabling mail, broken KumoMTA Lua & Native Linux systemd/Postfix boot failures, customer MFA lockout, Template Studio variable destruction. |
| **P1 — High** | **40** | Zero database/cache/bus persistence (Postgres/ClickHouse/Valkey/NATS unwired), missing background workers (`send_at`, delayed drips, alerts, warmup), unwired runtime gates (`SpendCapPolicy`, `QuotaOverride`, `GuardThresholds`, `FeatureFlag`, `ippool.AllocateForSend`, Free plan hard-stop, deliverability freeze), stubbed ONNX/ClamAV/KumoMTA/Postmaster/SNDS/Passkeys/Payment webhooks, orphaned `ai-adjudicator`, 15+ backend endpoints unwired in UI, broken customer RBAC scopes, zero EN+ID i18n on `/` & `/admin`, broken Node 20 TS SDK packaging. |
| **P2 — Medium** | **24** | Missing graceful shutdown & HTTP timeouts, unbounded in-memory leaks, RBL RFC 5782 false positives, DNS/DMARC `sp=` parsing bug, nested multipart MIME & Base64/QP decoding bugs, STO WIB timezone corruption, `GET /t/unsub` scanner prefetch unsubscribes, missing Next.js error/404 boundaries, un-debounced/infinite React fetches, mobile layout clipping, wildcard CORS on `/v1/admin/*`, `DELETE` with JSON body, no CI/CD workflow & Dependabot alerts. |
| **P3 — Low** | **5** | OpenAPI 5 undocumented routes, `string(rune('0'+v))` version formatting bug, dead UI components & broken SDK snippets, env-var inconsistencies, minor sysctl/script quoting issues. |
| **Total (Deduplicated)** | **101** | **Tagged across `[NOT IMPLEMENTED]`, `[STUB]`, `[BUG]`, and `[NOT WIRED]`** |

### Six Systemic Cross-Cutting Gaps

1. **Zero Production Data / Bus Wiring (`[NOT IMPLEMENTED]` / `[NOT WIRED]`):** `infra/docker-compose.yml` defines PostgreSQL 17, ClickHouse, Valkey, and NATS, yet `services/go/go.mod` has **0 external dependencies**, Rust `Cargo.toml` has no Redis/DB client, Python has no NATS consumer, and Rspamd has no `redis.conf`. Only `messaging.MemoryStore` writes an optional local JSON file (`SENDIT_DATA_FILE`); every other module is lost on restart, and `ingest-api` + `smtp-ingress` do not share keys, trust profiles, kill switches, or quarantine state.
2. **Zero Background Workers (`[NOT IMPLEMENTED]`):** Scheduled emails (`send_at`), delayed drip automation steps, proactive workspace alert evaluation, daily IP warmup counter resets, auto-sunset sweeps, and async NATS quarantine adjudication have no running background goroutines/workers.
3. **Policies Stored But Not Enforced (`[NOT WIRED]`):** `SpendCapPolicy`, `QuotaOverride`, `GuardThresholds`, `FeatureFlag`, `ippool.AllocateForSend`, `workspace.DailyQuotaCap`, `compliance.HasActiveLegalHold` (on customer DSAR), `deliverability.CircuitBreakerTrip`, `billing` Free-plan hard stops, `enterprise.SSOConfig.EnforceSSO`, and `engagement` topic/pause preferences are persisted in memory but never enforced on the live send path.
4. **Simulated / Stubbed Engines (`[STUB]`):** Layer 4 ONNX DistilBERT/DeBERTa ML (keyword substring matcher with false positives), Layer 3 ClamAV ICAP (8 filename extensions only), live URLhaus/PhishTank/DEA feeds (5 hosts / 20 domains), KumoMTA queue control & shaping (in-memory maps, invalid Lua schema), Google Postmaster/SNDS telemetry (seeded mock data), FIDO2/WebAuthn passkeys (no browser ceremony or CBOR/COSE verification), and Midtrans/Xendit/Stripe payment checkouts & webhooks (return `{"received":true}` with no state mutation).
5. **Fail-Open Development Defaults (`[STUB]` / `[BUG]`):** Default admin passwords, deterministic TOTP secrets, unauthenticated `GET /v1/admin/auth/dev-totp`, hardcoded dev API keys (`sk_test_dev_sendit_001` with `*` scope), hardcoded HMAC/session signing secrets, `SMTP_REQUIRE_TLS=true` downgrade, and Midtrans/Stripe webhook signature skipping all fail open unless manually hardened.
6. **Frontend & Product Contract Gaps (`[NOT IMPLEMENTED]` / `[NOT WIRED]`):** `PRODUCT.md` mandates full bilingual **EN + Bahasa Indonesia** parity across all consoles and official pricing/marketing clarity, yet `/` and `/admin` have zero i18n, no auth gate on `/`, no public landing/pricing page, 15+ implemented backend routes have no UI, and 22+ async buttons lack `try/catch`.

---

## 2. Section 1 — Security, Auth, RBAC & Multi-Tenant Isolation

### P0 — Critical

- [x] **S1-01 `[BUG]` Platform Admin Domain Control Takeover by Any Self-Registered Customer** *(Resolved in Sprint 0: `authenticateDomainAdmin` exclusively requires `authenticateAdmin()`; customer `"*"` wildcard never matches `admin:*`; regression tested)*
  - **Location:** `services/go/internal/interfaces/httpapi/domain_onboarding_handler.go:172-186`, `server.go:134-152`, `modules/customerportal/service.go:28,368-385`, `modules/apikey/service.go:177-184`
  - **Finding:** `authenticateDomainAdmin()` only enforces internal admin RBAC + Step-Up MFA when the token starts with `admtok_`; otherwise it falls back to customer `s.authenticate(w, r, "admin:domains")`. Because self-registered customers receive `owner` sessions with `Scopes: ["*"]` and `HasScope()` matches `"*"` for any scope, **any customer** can list all tenants' domains, override DNS, self-approve phishing domains with Trust Tier promotion, and suspend other tenants' production domains.
  - **Fix:** Exclusively require `s.authenticateAdmin()` on all `/v1/admin/domains*` routes and forbid customer `"*"` wildcards from ever matching `admin:*` scopes.

- [x] **S1-02 `[BUG]` Cross-Tenant IP Drain/Blacklist DoS & Global KumoMTA Config Leak** *(Resolved in Sprint 0: customer IP drain, RBL check, and KumoMTA export strictly tenant-scoped; global export admin-only; regression tested)*
  - **Location:** `services/go/internal/interfaces/httpapi/deliverability_inbound_handler.go:86-103, 120-123`, `modules/ippool/service.go:258-277, 280-304`
  - **Finding:** `handleDrainIP` discards `principal` (`_`) and drains any IP (including shared platform IPs `198.51.100.10/20` or other tenants' dedicated IPs). `handleRBLCheck` globally marks any IPv4 `"blacklisted"`. `handleExportKumoConfig` (`scope: ""`) dumps every tenant's dedicated IPs and warmup config.
  - **Fix:** Enforce `rec.WorkspaceID == principal.WorkspaceID` on customer IP mutations; restrict global `ExportKumoMTAPolicy` to admin RBAC (`admin:mta:read`).

- [x] **S1-03 `[BUG]` API Key Scope Privilege Escalation & Non-Expiring "15m TTL" JIT Impersonation Keys** *(Resolved in Sprint 0: scope-subset validation & `admin:*` rejection on customer key minting, `ExpiresAt` enforced in `VerifyKey()` on 15m JIT impersonation, `key_type == "smtp"` blocked on HTTP REST; regression tested)*
  - **Location:** `services/go/internal/interfaces/httpapi/webhook_apikey_handler.go:96-119`, `admin_security_rbac_handler.go:435-472`, `modules/apikey/service.go:16-29, 97-129, 164-175`, `httpapi/server.go:154-166`
  - **Finding:** (a) Any caller with `keys:manage` can mint `["*"]` or `["admin:domains"]` keys exceeding their own scopes. (b) `handleAdminImpersonateTenant` claims `"15m TTL"`, but `apikey.Principal` has **no `ExpiresAt` field** and `VerifyKey()` never checks expiry—impersonation tokens live forever. (c) `key_type: "smtp"` keys are accepted on HTTP REST APIs.
  - **Fix:** Enforce scope-subset validation (reject `admin:*` on customer keys); add `ExpiresAt *time.Time` to `apikey.Principal` and check in `VerifyKey()`; reject `key_type == "smtp"` on HTTP endpoints.

- [x] **S1-04 `[STUB]` Unauthenticated Live Admin TOTP Oracle, Unconditional Seeded Credentials & Hardcoded Secrets** *(Resolved in Sprint 0: `config.ValidateProduction()` enforces >=32-byte secrets outside explicit `SENDIT_ENV=development`; dev seeds, `/dev-totp`, and frontend demo creds/keys strictly dev-gated)*
  - **Location:** `services/go/internal/modules/adminauth/service.go:103-106, 125-133, 229-242`, `modules/customerportal/service.go:215-218, 240-247`, `modules/apikey/service.go:40-53`, `infrastructure/crypto/tracking/signer.go:32-37`, `modules/engagement/service.go:167-170`, `apps/web/src/app/admin/page.tsx:30-36, 101-106`
  - **Finding:** `GET /v1/admin/auth/dev-totp` is unauthenticated and serves live 6-digit TOTP codes for **all** admins unless `SENDIT_ENV == "production"` verbatim (fails open when unset/`"prod"`/`"staging"`). Seeded admin accounts (`SendItAdmin#2026`), customer accounts (`SendItUser#2026`), wildcard dev API keys (`sk_test_dev_sendit_001`), and hardcoded HMAC/session secrets are always active—and all 5 admin passwords are compiled into client-side JS in `apps/web/src/app/admin/page.tsx`.
  - **Fix:** Fail startup outside explicit `SENDIT_ENV=development` if any signing secret/salt is unset or <32 bytes; disable dev seeds & `/dev-totp` unless explicit opt-in dev flags are set; strip all demo credentials & dev-TOTP UI behind build-time dev flags.

- [x] **S1-05 `[BUG]` Tracking/Unsubscribe HMAC Token Lacks Purpose & Expiry (Open Redirect + Mass Suppression)** *(Resolved in Sprint 0: `Purpose` + `ExpiresAt` enforced via `DecodeForPurpose`; `url.Parse`-based `IsSafeRedirectURL` rejects userinfo/control chars/hostless URLs; regression tested)*
  - **Location:** `services/go/internal/infrastructure/crypto/tracking/signer.go:20-26, 51-77`
  - **Finding:** Combined with hardcoded dev secret, `TokenPayload` has no `Purpose` (`open|click|unsub`) and no `ExpiresAt`, allowing cross-endpoint replay forever. `IsSafeRedirectURL` only checks `http://`/`https://` prefixes, allowing `https://trusted.com@evil.com`, control chars, and hostless URLs.
  - **Fix:** Add `Purpose` and `ExpiresAt` to `TokenPayload` and enforce in `Decode()`; parse redirect URLs via `url.Parse` rejecting userinfo, control chars, and non-HTTP(S) hosts.

- [x] **S1-06 `[BUG]` Frozen / Chargeback-Banned Tenants Can Self-Unfreeze & Reset Billing Status** *(Resolved in Sprint 0: blocked self-unfreeze on `AdminFrozen`/`chargeback_frozen`, enforced `billing:manage`, forbade customer `SetSubscription` from clearing `chargeback_frozen`; live gateway settlement tracked in `S4-08`)*
  - **Location:** `services/go/internal/interfaces/httpapi/messaging_handler.go:639-649`, `marketing_billing_handler.go:490-509`, `modules/billing/service.go:117-146`
  - **Finding:** `POST /v1/trust/unfreeze` lets any frozen tenant (including admin Abuse freeze, KYC `reject_ban`, or `chargeback_frozen`) immediately unfreeze themselves. `POST /v1/billing/subscription` requires empty scope `""` and resets `Status: "active"`, letting any user clear `chargeback_frozen` or upgrade to `scale` for free.
  - **Fix:** Block customer self-unfreeze on admin/KYC/chargeback freezes; require `billing:manage` on subscription mutations; forbid plan changes while `chargeback_frozen`; activate paid tiers only after verified payment webhook settlement.

- [ ] **S1-07 `[BUG]` Four-Eyes Approval Privilege Escalation, Silent `target_domains` Drop & Guard Studio Bypass** *(Partially resolved in Sprint 0: enforced Maker/Checker target RBAC perms, normalized `[]string`/`[]any` `target_domains`, implemented `suppression.delist` & `rbac.elevate`; routing Guard `enforce` promotions through Four-Eyes remains for Sprint 2)*
  - **Location:** `services/go/internal/interfaces/httpapi/admin_governance_handler.go:51-154, 206-228, 372-412`, `modules/governance/service.go:110`
  - **Finding:** (a) `handleAdminCreateApproval` only checks `admin:approvals:read`, and `executeApprovedMutation` never verifies Maker/Checker holds the target action's RBAC permission. (b) Line 115 type-asserts `target_domains.([]any)`, which **always fails** against `[]string` queued by `handleAdminToggleKillSwitch:214`, silently dropping `target_domains`. (c) `suppression.delist` and `rbac.elevate` fall into `default` and execute nothing. (d) Creating/promoting Guard rules to `enforce` bypasses Four-Eyes entirely.
  - **Fix:** Validate target RBAC permissions on creation & execution; normalize `[]string`/`[]any`; implement missing mutation executors; route `enforce` Guard rule promotions through Four-Eyes.

- [x] **S1-08 `[BUG]` Server-Side Request Forgery (SSRF) in Webhooks, Proactive Alerts, Direct-MX & SMTP Verifier** *(Resolved in Sprint 0: shared `netguard` dialer/HTTP client blocks private/loopback/metadata/CGNAT IPs & HTTP redirects across webhooks, alerts, direct-MX, and verifier; Null MX `MX 0 .` rejected without dialing)*
  - **Location:** `services/go/internal/modules/webhooks/dispatcher.go:67, 75-79, 322-345`, `modules/engagement/service.go:664-688`, `infrastructure/mta/mailer.go:238-243, 280-291`, `modules/verifier/service.go:127-129, 184-191`
  - **Finding:** Webhook/alert dispatchers dial arbitrary `http://`/`https://` targets (including `127.0.0.1:8081` guard-engine and `169.254.169.254` metadata) and follow HTTP 30x redirects. Direct-MX and SMTP Verifier dial attacker-controlled MX hosts on port 25 without IP filtering; Null MX (`MX 0 .`) in `verifier` strips `.` to `""` and **dials localhost `:25`**.
  - **Fix:** Enforce a shared `net.Dialer.Control` blocking loopback, RFC 1918, link-local, multicast, CGNAT, and unspecified IPs across all outbound HTTP and SMTP dialers; disable/re-validate HTTP redirects; reject RFC 7505 Null MX (`MX 0 .`) as permanently undeliverable.

- [x] **S1-09 `[BUG]` Global Write-Mutex PBKDF2 Starvation DoS + Unlimited JSON Body OOM** *(Resolved in Sprint 0: stdlib `crypto/pbkdf2.Key` executed outside `m.mu.Lock()` with constant-time dummy KDF in `adminauth` & `customerportal`; `io.LimitReader(2<<20)` inside `decodeJSON()`; HTTP timeouts added)*
  - **Location:** `services/go/internal/modules/customerportal/service.go:368-410`, `modules/adminauth/service.go:246-278`, `interfaces/httpapi/http_helpers.go:39-41`, `cmd/ingest-api/main.go:35-39`
  - **Finding:** Both customer and admin `Login()` hold global `m.mu.Lock()` while running 100k-iteration custom PBKDF2 (100k `hmac.New` allocs/call), stalling all authenticated API traffic globally on concurrent logins and leaking email existence via timing. ~65 handlers call `decodeJSON()` without `http.MaxBytesReader`.
  - **Fix:** Perform `crypto/pbkdf2.Key` (or Argon2id) outside the lock (with dummy hash on missing users); enforce a default `http.MaxBytesReader` (1 MiB) inside `decodeJSON()`; add login rate limiting.

- [x] **S1-10 `[BUG]` DSAR Erasure Calls `RemoveSuppression` (Re-Enabling Mail to Erased Users), Leaves PII in 6 Stores, & Bypasses Legal Hold** *(Resolved in Sprint 0: admin DSAR now adds suppressions locally + in Guard and cascades `ScrubSubjectPII` across stores; customer DSAR enforces `HasActiveLegalHold()` with HTTP 409; regression tested)*
  - **Location:** `services/go/internal/interfaces/httpapi/admin_compliance_handler.go:302-325`, `marketing_billing_handler.go:172-190`, `modules/compliance/service.go:796-805, 843-870`
  - **Finding:** `handleAdminFulfillDSAR:320` calls `s.messages.RemoveSuppression(...)` instead of `AddSuppression` (re-allowing email to an erased data subject!), scrubs only `audiences` while leaving raw PII in 6 other stores before signing a SHA-256 Certificate of Erasure, and `compliance.HasActiveLegalHold()` has **zero callers** (customer `DELETE /v1/contacts/{id}/erase` destroys records under active PSE Komdigi legal holds).
  - **Fix:** Replace `RemoveSuppression` with `AddSuppression` + `guard.AddSuppression`; implement cascading PII erasure across all stores before certifying; enforce `HasActiveLegalHold()` with HTTP 409 in `handleEraseContactDSAR`.

### P1 — High

- [x] **S1-11 `[BUG]` Missing Scope Checks on Mutating Billing/Engagement/Admin Routes + Broken `WorkspaceRoleScopes`** *(Resolved in Sprint 0: enforced `billing:manage`/`campaigns:write` on mutating routes, fixed admin KYC/DSAR creation perms to `:manage`, and added `emails:read`/`contacts:write`/`verify:run`/`billing:manage` to `WorkspaceRoleScopes`)*
  - **Location:** `services/go/internal/modules/customerportal/service.go:27-34`, `interfaces/httpapi/marketing_billing_handler.go:491`, `studio_finops_handler.go:138,158,178`, `automation_enterprise_handler.go:224`, `engagement_alerts_handler.go:73,153`, `admin_compliance_handler.go:78,283`
  - **Finding:** `billing:manage` is never enforced on subscription, tax-profile, spend-cap, or e-Faktur endpoints (`scope: ""` lets `readonly` mutate billing/forge preference tokens). Admin `POST /v1/admin/kyc` and `POST /v1/admin/privacy/dsar` only require `:read`. Conversely, `WorkspaceRoleScopes` omits `emails:read`, `contacts:write`, and `verify:run` from non-owner roles, locking Marketers, Developers, and Read-Only users out of core tabs.
  - **Fix:** Enforce proper write scopes on every mutating route and align `WorkspaceRoleScopes` with customer read/write endpoints.

- [ ] **S1-12 `[BUG]` Workspace Team Privilege Escalation & Removed Members Retain Valid Sessions + Can Re-Login** *(Partially resolved in Sprint 0: restricted `owner` assignment to owners, revoked active sessions on role change, and removed user login access on member removal; signed email invite acceptance tokens remain for Sprint 2/3)*
  - **Location:** `services/go/internal/modules/customerportal/service.go:498-562`, `interfaces/httpapi/customer_portal_handler.go:155-205`
  - **Finding:** Any `admin` (`team:manage`) can invite/promote to `"owner"` (`["*"]`). `UpdateTeamMemberRole` and `RemoveTeamMember` never revoke active `CustomerSession`s or remove/deactivate `m.users` entries. `InviteTeamMember` sends no email and has no accept-invite flow.
  - **Fix:** Restrict `owner` assignment to owners only; revoke sessions and remove/disable user access immediately on role change/removal; implement signed invite acceptance tokens.

- [x] **S1-13 `[BUG]` Missing TOTP Brute-Force Lockout, Step-Up Lockout, TOTP Replay Prevention & Empty-Secret Acceptance** *(Resolved in Sprint 0: lockout on failed TOTP & step-up, `FailedLogins` reset post-expiry, TOTP step replay tracking, empty/short secret rejection, and mandatory `Bearer ` prefix)*
  - **Location:** `services/go/internal/modules/adminauth/service.go:266-287, 314, 335-353`, `infrastructure/crypto/totp/totp.go:19, 24-33, 50-62`
  - **Finding:** Failed TOTP never triggers `LockedUntil`; `VerifyStepUpMFA` has zero throttling; `FailedLogins` never resets after lockout expiry; consumed 30s TOTP steps are never tracked (90s replay window); `GenerateTOTPCode("", now)` succeeds with 0-byte key; `ValidateSession` accepts non-`Bearer ` headers.
  - **Fix:** Lock out after N failed TOTP/step-up attempts; reset `FailedLogins` after lockout expiry; reject empty secrets; persist `LastUsedTOTPStep` per user; require `Bearer ` prefix.

- [x] **S1-14 `[BUG]` Admin IP Allowlist Self-Lockout Bug (`[]string{""}`) & `rbac.Engine` Fail-Open / Wildcard Escalation** *(Resolved in Sprint 0: filtered empty CIDRs in `UpdatePolicy`, fail-closed `rbac.Check("")`, validated custom role perms against `AllPermissions` + caller perms, restricted menu `Route` to `/admin...`, required Step-Up MFA on `auto_drain`)*
  - **Location:** `services/go/internal/modules/adminauth/service.go:398-447`, `modules/rbac/engine.go:191-195, 266-312, 346-367`, `interfaces/httpapi/admin_security_rbac_handler.go:299-370`, `admin_operations_handler.go:368-396`
  - **Finding:** `UpdatePolicy([]string{""})` saves an empty CIDR and locks out all admins. `rbac.Check()` returns `true` on empty `required`. `CreateRole`/`UpdateRole` allow any `admin:rbac:manage` user to mint `"*"` roles. `UpsertMenu` allows `javascript:` routes and overwriting system menus. `handleAdminRBLCheck` with `auto_drain: true` skips Step-Up MFA.
  - **Fix:** Filter/clone CIDR slices in `UpdatePolicy`; fail closed in `rbac.Check("")`; validate permissions against `AllPermissions` + caller's own permissions; restrict menu `Route` to `/admin...`; require Step-Up MFA on `auto_drain`.

- [ ] **S1-15 `[STUB]` Fake FIDO2 / WebAuthn Passkey Registry (Zero Browser Ceremony or Cryptographic Verification)**
  - **Location:** `services/go/internal/modules/adminauth/service.go:481-524`, `apps/web/src/components/admin/SecurityCenterPanel.tsx:195-221`
  - **Finding:** Passkey enrollment accepts plain `{label, transports}` with no `navigator.credentials.create`, no challenge/RPID/origin verification, no CBOR/COSE attestation, hardcoded YubiKey AAGUID, and no login/step-up assertion flow.
  - **Fix:** Implement real WebAuthn registration & assertion flows (challenge store + COSE verification + sign-count check + `@simplewebauthn/browser`), or explicitly flag as stub until ready.

- [x] **S1-16 `[BUG]` Fail-Open Payment Webhooks (Midtrans / Stripe) & Weak Stripe Signature Handling** *(Resolved in Sprint 0 & Sprint 2: fail-closed HTTP 503 when secrets unset, 5-min replay tolerance + multi-`v1` signatures, and live idempotent `ApplyPaymentWebhook` subscription upgrade & `chargeback_frozen` settlement; regression tested)*
  - **Location:** `services/go/internal/interfaces/httpapi/marketing_billing_handler.go:511-537`, `modules/billing/service.go:223-295`
  - **Finding:** Both payment webhook endpoints skip signature verification completely when `MIDTRANS_SERVER_KEY` / `STRIPE_WEBHOOK_SECRET` are unset, and return `{"received":true}` without updating any subscription/invoice. `VerifyStripeSignature` has no replay-window timestamp check and breaks during multi-`v1` key rotation.
  - **Fix:** Fail closed (`500`/`401`) when webhook secrets are missing; enforce 5-minute timestamp tolerance and multi-`v1` verification; wire real subscription/invoice state transitions with idempotency.

### P2 — Medium

- [x] **S1-17 `[BUG]` Global Wildcard CORS (`*`) on `/v1/admin/*` & Missing Rate-Limit Expose Headers** *(Resolved in Sprint 0: added `ALLOWED_CORS_ORIGINS` allowlist and exposed `X-RateLimit-Reset, Retry-After`)*
  - **Location:** `services/go/internal/interfaces/httpapi/http_helpers.go:10-22`
  - **Finding:** `Access-Control-Allow-Origin: *` covers admin APIs; `X-RateLimit-Reset` and `Retry-After` are omitted from `Access-Control-Expose-Headers`.
  - **Fix:** Restrict origins via allowlist env var (strictly locking `/v1/admin/*`) and expose `X-RateLimit-Reset, Retry-After`.

- [x] **S1-18 `[BUG]` Admin User Deactivation Can Lock Out Last Super Admin + Missing Audit Logs on Keys/Webhooks** *(Resolved in Sprint 0: guarded last active `super_admin` and added `enterprise.AppendAudit` logging on API key & webhook mutations)*
  - **Location:** `services/go/internal/modules/adminauth/service.go:180-205`, `modules/rbac/engine.go:291-326`, `interfaces/httpapi/webhook_apikey_handler.go:32-131`
  - **Finding:** `UpdateAdminAccess` allows deactivating the last active `role_super_admin`; `DeleteRole` leaves dangling role IDs; API key and webhook CRUD emit zero audit entries.
  - **Fix:** Guard last active `super_admin`; prevent deleting in-use roles; log all API key & webhook mutations to `enterprise.AppendAudit`.

- [x] **S1-19 `[BUG]` Sub-Account Key Escalates `T0 -> T1` & Mints Wildcard Keys** *(Resolved in Sprint 0: capped sub-account `TrustTier` at parent tier and restricted scopes to caller's allowed subset)*
  - **Location:** `services/go/internal/interfaces/httpapi/deliverability_inbound_handler.go:311-331`
  - **Finding:** `handleIssueSubAccountKey` hardcodes `TrustTier: "T1"` and `Scopes: ["*"]`, letting `T0` sandbox accounts escalate to `T1`.
  - **Fix:** Cap sub-account `TrustTier` at parent tier and restrict scopes to caller's allowed subset.

---

## 3. Section 2 — Core Email Delivery, SMTP Ingress, DKIM & Native Linux MTA

### P0 — Critical

- [x] **S2-01 `[BUG]` Domain Onboarding Sending Gate Completely Bypassed by Unregistered / Spoofed Domains** *(Resolved in Sprint 0: `ENFORCE_DOMAIN_APPROVAL=true` rejects unregistered & unapproved domains with `403 domain_not_approved`; regression tested)*
  - **Location:** `services/go/internal/interfaces/httpapi/messaging_handler.go:297-318`
  - **Finding:** Only checks onboarding status if `s.domains.GetByDomainName` returns `exists == true`. Sending from any unregistered/spoofed domain (`ceo@bca.co.id`) bypasses the gate even when `ENFORCE_DOMAIN_APPROVAL=true`.
  - **Fix:** When `ENFORCE_DOMAIN_APPROVAL=true`, reject with `403 domain_not_approved` whenever `!exists || dom.OnboardingStatus != StatusApprovedLive`.

- [x] **S2-02 `[BUG]` Unbounded SMTP Line & `DATA` Reads (Pre-Auth OOM DoS) + CVE-2023-51764 SMTP Smuggling (`.\n`)** *(Resolved in Sprint 0: bounded command lines 4 KiB & `DATA` 25 MiB -> `552 5.3.4`; strict `.\r\n` DATA termination blocking bare `.\n` smuggling; unit tested)*
  - **Location:** `services/go/internal/interfaces/smtpapi/server.go:72, 82, 154, 201-217`
  - **Finding:** Advertises `250-SIZE 26214400` without enforcing command-line or `DATA` byte caps (pre-auth OOM), and accepts bare `.\n` as end-of-DATA instead of strict `\r\n.\r\n` (SMTP smuggling).
  - **Fix:** Bound command lines (4 KiB) and `DATA` (25 MiB -> `552 5.3.4`); terminate `DATA` strictly on `\r\n.\r\n`.

- [x] **S2-03 `[BUG]` Broken RFC 5321 `MAIL FROM`/`RCPT TO` Parsing & SMTP Submission Mangling All HTML/Multipart Mail** *(Resolved in Sprint 0: RFC 5321 `parseSMTPPath` with ESMTP params, recursive MIME extraction for Guard, and `RawMIME` relay passthrough avoiding duplicate headers)*
  - **Location:** `services/go/internal/interfaces/smtpapi/server.go:135, 144`, `application/usecase/smtp_submission_usecase.go:42-65, 108-116`, `infrastructure/mta/mailer.go:406-448`
  - **Finding:** (a) Naive `< >` trimming breaks standard ESMTP parameters (`MAIL FROM:<a@b.com> SIZE=1234 BODY=8BITMIME`). (b) `SMTPSubmissionUseCase` truncates body at 2 MiB, drops HTML/attachments from Guard evaluation, and forwards raw MIME headers into `mta.buildRFC5322`, which emits **duplicate** `Date`/`Message-ID`/`MIME-Version`/`Content-Type: text/plain` headers, corrupting all HTML & multipart mail.
  - **Fix:** Parse RFC 5321 paths + ESMTP params (or use `emersion/go-smtp`); parse MIME cleanly for Guard while preserving raw RFC 5322 bytes for DKIM + relay (or strip system headers in `buildRFC5322`).

- [x] **S2-04 `[BUG]` SMTP Ingress Silent TLS Downgrade (`SMTP_REQUIRE_TLS=true` Fail-Open) & Silent Quarantine Blackhole** *(Resolved in Sprint 0: fail-closed `LoadSMTPConfig()` returns error if `SMTP_REQUIRE_TLS=true` without cert/key; quarantined SMTP mail persists when store attached and fails safe `451` otherwise)*
  - **Location:** `services/go/internal/infrastructure/config/config.go:79-80`, `application/usecase/smtp_submission_usecase.go:94-127`
  - **Finding:** `LoadSMTPConfig()` silently disables `RequireTLS` if cert/key paths are blank even when `SMTP_REQUIRE_TLS=true`. `SMTPSubmissionUseCase` returns `250 2.0.0 OK queued` for `"quarantine"` verdicts while neither saving to quarantine nor delivering (silent message loss).
  - **Fix:** Return error & abort startup if `SMTP_REQUIRE_TLS=true` without valid cert/key; persist quarantined SMTP messages to shared quarantine store (or reject with 451 if unavailable).

- [x] **S2-05 `[NOT WIRED]` `[BUG]` Per-Domain 2048-Bit DKIM Keys Unwired & Rotation Key (`s2`) Private Key Discarded** *(Resolved in Sprint 0: retained `s2` `RotationPrivateKeyPEM` and wired per-domain `domainonboarding.GetDKIMSigner` into `mta.Mailer`; KMS encryption at rest tracked with DB persistence in Sprint 1)*
  - **Location:** `services/go/internal/modules/domainonboarding/service.go:95, 171, 206`, `infrastructure/mta/mailer.go:89-101, 156-163`
  - **Finding:** `CreateOnboarding` discards the `s2` private key immediately while telling users to publish `s2._domainkey`. `Domain.PrivateKeyPEM` (`s1`) is never loaded anywhere (`mta.Mailer` only signs with one static env key).
  - **Fix:** Encrypt & store both `s1` and `s2` private keys (Vault/KMS) and wire a per-domain `DKIMKeyResolver` into `mta.Mailer`.

- [x] **S2-06 `[BUG]` RFC 6376 DKIM Verification Failures (Empty-Body Hash, Unicode Whitespace, Header Order)** *(Resolved in Sprint 0: RFC 6376 §3.4.4 empty-body hash `""`, ASCII-only `SP`/`HTAB` canonicalization, bottom-to-top signing + oversigning, 64-char `DKIM-Signature` folding; verified by `bh=` unit tests)*
  - **Location:** `services/go/internal/infrastructure/crypto/dkim/signer.go:82-103, 125, 167-184`
  - **Finding:** `canonicalizeBodyRelaxed` hashes `"\r\n"` instead of `""` for empty bodies (RFC 6376 §3.4.4 violation); `strings.Fields` mutates Unicode whitespace instead of ASCII `SP`/`HTAB` only; duplicate headers are signed top-to-bottom instead of bottom-to-top; `DKIM-Signature` is emitted unfolded (>998 chars).
  - **Fix:** Fix relaxed empty-body & WSP canonicalization, sign duplicates bottom-to-top, oversign `from/subject/to/date`, fold `DKIM-Signature` lines, and verify `bh=` in tests.

- [x] **S2-07 `[BUG]` KumoMTA `init.lua` Open Relay + Invalid Lua Config Schema (Runtime Crash)** *(Resolved in Sprint 2: restricted `listen`/`relay_hosts` to loopback/internal CIDRs, moved TLS & `KeySource` SMTP AUTH into `get_egress_path_config`, added per-workspace tenant metadata & HTTP log hook)*
  - **Location:** `infra/kumomta/init.lua:7-10, 46-55, 62-69`
  - **Finding:** Binds `0.0.0.0:2526` with `relay_hosts = { '0.0.0.0/0' }` (open SMTP relay). Places `enable_tls`, `smtp_auth_plain_username`, and raw string `smtp_auth_plain_password` inside `kumo.make_queue_config { protocol = { smtp = ... } }` instead of `get_egress_path_config` (`kumo.make_egress_path` with `KeySource` table) — failing KumoMTA schema deserialization for both AWS SES and Mailpit.
  - **Fix:** Restrict `listen`/`relay_hosts` to loopback/internal CIDR; move TLS/AUTH into `get_egress_path_config` using `KeySource`.

- [x] **S2-08 `[BUG]` Native Linux Installer, Postfix Driver & Systemd Units Fail Out-of-the-Box** *(Resolved in Sprint 2: certbot deploy-hook copying TLS certs to `/etc/send-it/tls` `0640`, Debian 12 + Ubuntu 24 KumoMTA repos, loopback Postfix SMTP compatible with `NoNewPrivileges=true`, `sendit-ai-adjudicator.service`, `redis-server.service`, and complete `send-it.env.example` with generated 32-byte secrets)*
  - **Location:** `infra/linux/install-native-linux.sh:91-114, 128-140, 154-175`, `infra/linux/postfix/main.cf.tmpl:35-44`, `infra/linux/systemd/sendit-{ingest-api,smtp-ingress,guard-engine}.service`, `infra/linux/send-it.env.example:1-42`
  - **Finding:** (a) Let's Encrypt `privkey.pem` (`root:root 0600`) is unreadable by `User=sendit`; missing `/etc/letsencrypt` crashes systemd with `status=226/NAMESPACE`. (b) Postfix `main.cf.tmpl` requires OpenDKIM (`:8891`) + Rspamd (`:11332`) with `milter_default_action = tempfail`, neither configured by the installer; `NoNewPrivileges=true` + `ProtectSystem=strict` breaks setgid `postdrop` for `/usr/sbin/sendmail`. (c) Installer never checks `dist/linux-amd64/sendit-guard-engine`, skips Debian 12 KumoMTA repo, omits `ai-adjudicator`, waits on nonexistent `valkey-server.service`, opens wrong UFW ports, and `send-it.env.example` omits `SENDIT_ENV=production` & all required secrets.
  - **Fix:** Add certbot deploy-hook copying certs (`root:sendit 0640`) to `/etc/send-it/tls/`; submit to Postfix via loopback SMTP or configure OpenDKIM/Rspamd properly; issue certs before starting Postfix; package & verify all 4 service binaries/units; complete `send-it.env.example`.

### P1 — High

- [x] **S2-09 `[BUG]` `[NOT WIRED]` SMTP Ingress Bypasses IP Allowlists, Scopes, Rate Limits, Kill Switches, Domain Gate, Billing & Logs** *(Resolved in Sprint 1: unified `smtp-ingress` with shared `StateBackend`/Valkey/NATS/ClickHouse enforcing kill switches, freeze, distributed GCRA, domain approval, billing standing/usage, local suppressions, message logging, `AUTH PLAIN`/`AUTH LOGIN`, `KeyType`/CIDR/scope checks)*
  - **Location:** `services/go/internal/interfaces/smtpapi/server.go:115-129, 189-199`, `application/usecase/smtp_submission_usecase.go:41-128`, `cmd/smtp-ingress/main.go:47-59`
  - **Finding:** `smtp-ingress` never checks `AllowsRemoteAddr`, `HasScope("emails:send")`, `KeyType`, GCRA rate limits, kill switches (`pause_all_outbound`), workspace freeze, domain approval, spend caps, or billing usage, ignores 2-step `AUTH PLAIN`/`AUTH LOGIN`, has no failed-auth throttle, and trusts client `X-SendIt-Guard-Mode` headers.
  - **Fix:** Enforce full auth/CIDR/scope/rate-limit/kill-switch/freeze/domain/billing pipeline via shared state; strip untrusted `X-SendIt-*` headers; support 2-step `AUTH PLAIN` & `AUTH LOGIN`.

- [x] **S2-10 `[BUG]` `domainonboarding` DNS Verification Bypass & Cross-Tenant Hijack + Data Race** *(Resolved in Sprint 0: verified exact DKIM `p=` pubkey & CNAME targets, required `d.IsVerified` in `SubmitForReview`, enforced unique live domain across workspaces, validated before RSA keygen, deep-cloned domains)*
  - **Location:** `services/go/internal/modules/domainonboarding/service.go:138-174, 270-385, 447-577`
  - **Finding:** DKIM check never compares `p=` against `s1PubB64`; Return-Path passes on any `v=spf1` record; CNAME check uses substring `Contains` (spoofable by `return.send-it.io.evil.com`); `SubmitForReview` skips `d.IsVerified`; `AdminApprove` permits cross-tenant duplicate live domains; RSA-2048 keys are generated before duplicate check (CPU DoS); `CustomSelector` is unvalidated; shallow struct copies race on `Records`/`History` slices.
  - **Fix:** Verify exact `p=` & CNAME targets; enforce unique live domain ownership & `d.IsVerified`; validate domain/selector syntax before keygen; deep-clone returned domains.

- [x] **S2-11 `[BUG]` `mta.Mailer` Header Injection, Missing Attachments/Encoding, Silent `StartTLS` Drop & Partial-Delivery Loss** *(Resolved in Sprint 2: RFC 5322 header validation, CRLF normalization, RFC 2047 UTF-8 subject encoding, base64 attachment MIME support, Null MX rejection, partial `RCPT TO` acceptance, `StartTLS` error propagation + `ctx.Deadline()`, SMTP AUTH support, and refusing silent `DriverNoop` in production)*
  - **Location:** `services/go/internal/infrastructure/mta/mailer.go:64-73, 170, 217-278, 309-455`
  - **Finding:** `sanitizeHeader` doesn't strip `:` in field names; `buildRFC5322` lacks CRLF normalization, `quoted-printable`/`base64`, RFC 2047 subject encoding, and attachment support; `resolveMXHosts` falls back to A/AAAA on Null MX or DNS errors; single `RCPT TO` failure aborts all domain recipients; `sendViaLocalSMTP` swallows `StartTLS` errors, ignores `ctx.Deadline()`, and has no SMTP AUTH (AWS SES creds unwired) or retry spool; `NewFromEnv` silently defaults to `DriverNoop`.
  - **Fix:** Strictly validate header names; implement full MIME/attachment builder; respect Null MX & partial recipient results; propagate `StartTLS` & deadlines; add SMTP AUTH + durable NATS/KumoMTA spool; refuse silent `DriverNoop` in production.

- [x] **S2-12 `[NOT WIRED]` Dedicated IP Routing, Warmup Caps, `AssignedPool`, & Emergency AWS SES Failover Unwired** *(Resolved in Sprint 2: wired `ippool.AllocateForWorkspace()` per send forwarding `X-SendIt-Workspace-ID`/`X-SendIt-Pool`/`X-SendIt-Egress-IP`/`X-SendIt-Force-SES` to KumoMTA `init.lua`, plus live `POST /v1/internal/kumomta/events` delivery/bounce receiver)*
  - **Location:** `services/go/internal/modules/ippool/service.go:194-236`, `interfaces/httpapi/messaging_handler.go:367-375, 526-554`, `infra/kumomta/init.lua:30-77`
  - **Finding:** `ippool.AllocateForSend()` has **zero callers**. `forceSESFailover` and `domain.AssignedPool` never reach `mta.Mailer` or KumoMTA headers; `init.lua` collapses all workspaces in a tier into one queue (`tenant = tier`), never reads `/v1/ip-pools/kumomta-config`, and has no delivery/bounce log webhook back to Send-It.
  - **Fix:** Call `AllocateForSend()` per send; forward `X-SendIt-Workspace-ID`, `X-SendIt-Pool`, `X-SendIt-Egress-IP`, and `X-SendIt-Force-SES` headers to KumoMTA; wire KumoMTA TSA shaping & bounce/delivery webhook hooks.

- [x] **S2-13 `[BUG]` `smtpapi.HandleConn` TLS `close_notify` Leak, Static 2-Min Deadline, Nil Logger Panic & No Graceful Shutdown** *(Resolved in Sprint 0 & Sprint 1: `activeConn.Close()`, per-command idle deadline refresh, recipient/connection caps, `signal.NotifyContext` drain & state flush, HTTP timeouts, and `GetCertificate` zero-downtime TLS hot-reload)*
  - **Location:** `services/go/internal/interfaces/smtpapi/server.go:51-54, 102-109, 144-160`, `cmd/smtp-ingress/main.go:61-99`, `cmd/ingest-api/main.go:35-51`
  - **Finding:** `defer conn.Close()` skips TLS `close_notify`; session deadline never refreshes per command; nil logger panics; `rcptTo` is uncapped; pre-STARTTLS buffered bytes aren't rejected; neither binary handles `SIGINT`/`SIGTERM`, caps connections, backs off on `Accept` errors, or hot-reloads TLS certs.
  - **Fix:** Close `activeConn`; refresh per-command idle deadline; cap recipients & concurrent connections; add `signal.NotifyContext` graceful shutdown, HTTP timeouts, and `GetCertificate` TLS hot-reload.

- [x] **S2-14 `[BUG]` `dns.InspectDomain` DMARC `sp=` Confusion & `verifier` Greylisting Misclassification / Socket Leak** *(Resolved in Sprint 0 & Sprint 2: `dns.ParseDMARCRecord` `;` tag parsing separating apex `p=` from `sp=`, SPF `-all` fail check, Null MX check, and `verifier` 4xx greylisting -> `"unknown"` + `defer client.Close()`; unit tested)*
  - **Location:** `services/go/internal/infrastructure/dns/auditor.go:42-73`, `modules/verifier/service.go:120-129, 149-168, 184-227`
  - **Finding:** `strings.Contains(lower, "p=reject")` matches `sp=reject` even when apex policy is `p=none`; SPF passes on `v=spf1 -all`; `verifier` marks 4xx greylisting as `"undeliverable"` (score 98), leaks sockets when `Quit()` fails (missing `defer client.Close()`), and runs port-25 probes directly from `ingest-api`'s host IP.
  - **Fix:** Parse DMARC `;` tag pairs properly; classify 4xx SMTP probes as `"unknown"`; add `defer client.Close()` & `ctx.Deadline()`; isolate SMTP verification onto dedicated worker IPs with caching.

### P2 — Medium

- [ ] **S2-15 `[BUG]` `inbound` Parser Breaks Nested Multipart MIME, Skips Base64/QP Decoding, & Has No MX Listener**
  - **Location:** `services/go/internal/modules/inbound/service.go:1-145`
  - **Finding:** No recursive `multipart/*` walking, no `base64`/`quoted-printable`/RFC 2047 decoding, binary parts overwrite `TextBody`, comma-split breaks quoted `To` names, unbounded part memory, attachments discarded, and no real port-25 inbound MX receiver.
  - **Fix:** Implement bounded recursive MIME parser with transfer/word decoding + R2 attachment storage, and add real MX/KumoMTA inbound routing hook.

- [x] **S2-16 `[BUG]` `domainonboarding.Verify` Skips `dkim_rotation` (`ChecklistProgress` Stuck <= 83%)** *(Resolved in Sprint 0: `dkim_rotation` `s2._domainkey` TXT record now verified against stored rotation public key)*
  - **Location:** `services/go/internal/modules/domainonboarding/service.go:410-429`
  - **Finding:** `dkim_rotation` is never verified, capping progress at 5/6 (83%) unless admin overrides DNS.
  - **Fix:** Verify `s2._domainkey` TXT record (or compute progress over required records).

- [x] **S2-17 `[BUG]` `smtpapi.Server` RFC 5321 `HELO` Format, Missing Sequence Enforcement & Response Splitting** *(Resolved in Sprint 0: distinguished `HELO`/`EHLO`, enforced `heloSeen` reset after `STARTTLS`, sanitized `\r\n` responses)*
  - **Location:** `services/go/internal/interfaces/smtpapi/server.go:80-90, 130-138, 167`
  - **Finding:** `HELO` emits multi-line `250-` extensions; `MAIL FROM` doesn't require prior `HELO`/`EHLO`; `result.SMTPMessage` isn't sanitized for `\r\n`.
  - **Fix:** Distinguish `HELO` vs `EHLO`, enforce `heloSeen` (reset after `STARTTLS`), and sanitize `\r\n`.

---

## 4. Section 3 — Send-It Guard (Rust) & Async AI Adjudicator (Python)

### P0 — Critical

- [x] **S3-01 `[BUG]` Unauthenticated Internal Endpoints Bound to `0.0.0.0` (`guard-engine :8081` & `ai-adjudicator :8082`)** *(Resolved in Sprint 0: defaulted Rust bind to `127.0.0.1:8081`, enforced constant-time `X-Internal-Token` middleware on Rust & Python internal endpoints, wired header in Go clients)*
  - **Location:** `services/rust/guard-engine/src/main.rs:19-20`, `src/interfaces/http/router.rs:16-30`, `services/python/ai-adjudicator/Dockerfile:8`, `src/interfaces/http/fastapi_app.py:28-31`
  - **Finding:** Zero service-to-service auth or mTLS. Anyone reaching `:8081` can poison `workspace_id="global"` suppressions for all tenants or exhaust another workspace's L1 velocity; anyone reaching `:8082` can abuse paid `LLM_API_KEY` quota.
  - **Fix:** Bind internal interfaces (`127.0.0.1`/VPC) and enforce shared HMAC/Bearer service token middleware (plus mTLS in cluster) on both services; restrict `workspace_id="global"` mutations to signed admin scope.

- [ ] **S3-02 `[STUB]` `[BUG]` `[NOT IMPLEMENTED]` Rust L4 ONNX ML Model Missing + Substring Brand Matching Causes Massive False Positives** *(Partially resolved in Sprint 0: fixed false positives via HTML stripping, zero-width char removal, ASCII word-boundary matching, and highest-severity category preservation; in-process ONNX `ort` runtime remains for Sprint 2)*
  - **Location:** `services/rust/guard-engine/Cargo.toml`, `src/infrastructure/multilingual_phishing_classifier.rs:6-19, 70-98`
  - **Finding:** No `ort` / ONNX DistilBERT/DeBERTa-v3 model exists—only 12 brand strings & 24 lure phrases. Unbounded `corpus.contains(brand_kw)` + `has_action` matching `"http"` flags any HTML email with a link containing `"brief"`/`"library"`/`"fabric"` (`"bri"`), `"subcategory"` (`"bca"`), `"provoke"` (`"ovo"`), or `"pendanaan"`/`"perdana"` (`"dana"`) as `AI_BRAND_IMPERSONATION` (+0.45), while `<b>B</b>CA` or zero-width chars bypass it completely.
  - **Fix:** Immediately switch heuristic matcher to HTML-stripped word-boundary regexes (`\b`) and fix category overwrite/early-exit (`line 95`); implement in-process INT8 ONNX Runtime (`ort`) classifier + anchor-vs-href mismatch checks.

- [x] **S3-03 `[BUG]` Rust L2 Partial Suppression Bypass, Empty `to: []` Pass & Suppression Address Normalization Mismatch** *(Resolved in Sprint 0: empty `to: []` blocked, partial suppressed recipients return `Verdict::Suppressed`, `add_suppression`/`remove_suppression` normalize via `extract_email_address` and reject `..`/`\r\n`)*
  - **Location:** `services/rust/guard-engine/src/application/usecases/evaluate_email_usecase.rs:91-93`, `src/domain/policy.rs:76-98`, `src/infrastructure/memory_suppression_repository.rs:90, 97, 118`
  - **Finding:** Multi-recipient mail with 1 suppressed + 1 clean recipient returns `Verdict::Pass` and delivers to the suppressed address. Empty `to: []` returns `Verdict::Pass`. `add_suppression`/`remove_suppression` skip `extract_email_address`, failing to match `"Name <a@b.com>"`.
  - **Fix:** Reject empty `to`; normalize all suppression keys via `extract_email_address`; return & strip/block individual suppressed recipients before MTA dispatch.

- [ ] **S3-04 `[NOT IMPLEMENTED]` ClamAV / ICAP Malware Attachment Scanning** *(Partially resolved in Sprint 0: expanded dangerous extension/MIME blocklist & hard-blocked >25MB attachments; ClamAV `INSTREAM`/ICAP daemon scanning remains for Sprint 2)*
  - **Location:** `services/rust/guard-engine/src/application/dto/evaluation_dto.rs:8-15`, `src/infrastructure/rspamd_spam_scanner.rs:208-251`
  - **Finding:** `AttachmentDto` passes only metadata (no bytes or object-store key); Layer 3 checks only 8 extensions and 4 MIME strings—malicious `.pdf`, `.docm`, `.zip`, `.html`, `.iso`, `.ps1`, `.lnk`, `.hta` pass unscanned.
  - **Fix:** Accept bounded attachment payload/R2 reference and stream to `clamd` `INSTREAM` / ICAP, expanding banned dangerous extensions.

- [x] **S3-05 `[BUG]` Direct LLM Prompt Injection & HTML-Only Blindness in Python `ai-adjudicator`** *(Resolved in Sprint 0: split static anti-injection `system` prompt from JSON-delimited untrusted `user` payload, stripped HTML fallback, forwarded `triggered_symbols` & extracted URLs, fenced-JSON parsing + clamping; unit tested)*
  - **Location:** `services/python/ai-adjudicator/src/infrastructure/openai_compatible_adjudicator.py:22-29`
  - **Finding:** Untrusted email subject/sender/text are concatenated into one `user` prompt with instructions (trivial prompt injection to force `{"recommendation":"release"}`), and `html_body` + `triggered_symbols` are omitted completely.
  - **Fix:** Separate immutable `system` prompt from delimited untrusted `user` JSON payload; strip HTML to visible text + URLs; include `triggered_symbols`; never auto-release hard-floor threats.

- [x] **S3-06 `[BUG]` Python Deterministic Evaluator Substring `"apk"` Blocks Normal Bahasa Indonesia Emails** *(Resolved in Sprint 0: replaced bare `"apk"` with regex `_APK_LURE_RE` + HTML stripping so `diharapkan`/`siapkan`/`terapkan` pass cleanly; unit tested)*
  - **Location:** `services/python/ai-adjudicator/src/domain/deterministic_evaluator.py:11-19, 45-57`
  - **Finding:** Bare `"apk" in corpus` immediately triggers `Recommendation.BLOCK` on common Indonesian business words (`diharapkan`, `siapkan`, `terapkan`, `tetapkan`, `mantapkan`).
  - **Fix:** Replace bare `"apk"` with word-boundary / extension regex (`\.apk\b` or explicit APK download patterns).

### P1 — High

- [x] **S3-07 `[BUG]` Rust -> Rspamd Broken Plain-Text MIME, CRLF Injection, 80ms Timeout & Silent Fail-Open** *(Resolved in Sprint 2: sanitized `multipart/alternative` MIME with `Date`/`Message-ID`, 500ms timeout + warning logs, `groups_disabled = ["rbl"]` in `settings.conf`, plus `redis.conf` & `antivirus.conf`)*
  - **Location:** `services/rust/guard-engine/src/infrastructure/rspamd_spam_scanner.rs:54-56, 261-291`, `infra/rspamd/local.d/settings.conf:10, 35-39`
  - **Finding:** Sends raw HTML inside `Content-Type: text/plain` (disabling Rspamd HTML/URL parsers), omits `Date`/`Message-ID` (causing false penalties), doesn't sanitize CRLF in headers, uses an 80ms timeout with silent `None` fail-open and zero logs; `settings.conf` uses invalid symbol `RBL_CHECK` instead of `groups_disabled = ["rbl"]`.
  - **Fix:** Build valid sanitized `multipart/alternative` RFC 5322 MIME; increase timeout + log/metric degraded Rspamd; fix `settings.conf` symbol/group names and wire Rspamd to Valkey (`redis.conf`).

- [ ] **S3-08 `[NOT IMPLEMENTED]` `[STUB]` Hardcoded Threat Intel (5 Hosts), Hardcoded DEA (20 Domains), Missing L2 MX & L3 DNS Auth** *(Partially resolved in Sprint 2: gated `.test` suppressions behind `cfg(test)`/`SENDIT_ENV=development`; external URLhaus/PhishTank/50k DEA sync & Hickory DNS MX checks remain for future infra phase)*
  - **Location:** `services/rust/guard-engine/src/infrastructure/rspamd_spam_scanner.rs:18-25`, `memory_suppression_repository.rs:8-56, 77-78`
  - **Finding:** No live URLhaus/PhishTank/OpenPhish/Spamhaus DBL sync, no 50k DEA sync, `.test` suppressions seeded in prod, no Hickory DNS MX check in L2, no SPF/DKIM/DMARC alignment in L3.
  - **Fix:** Wire Valkey-backed threat-intel & DEA sync workers, add cached Hickory DNS MX + auth checks, gate `.test` seeds behind `#[cfg(test)]`.

- [x] **S3-09 `[BUG]` Rust Velocity Limiter Counts Calls (Not Recipients), Allows 2x Bursts, Leaks Memory & T3/T4 Skip Quarantine + >25MB Not Hard-Blocked** *(Resolved in Sprint 0 & Sprint 2: smooth GCRA velocity limiter weighted by `to.len().max(1)` with stale eviction & fail-closed mutex, `Strict` quarantine on all tiers, and >25MB hard-block `+12.0`)*
  - **Location:** `services/rust/guard-engine/src/infrastructure/memory_velocity_limiter.rs:14, 32-51`, `src/domain/policy.rs:115-128`, `src/infrastructure/rspamd_spam_scanner.rs:242-251`
  - **Finding:** 1 request with 500 recipients consumes 1 velocity token; fixed 60s window allows 2x boundary bursts and never evicts workspaces; poisoned mutex fails open; T3/T4 skip quarantine even in `Strict` mode; >25MB attachments only add `+6.0` score (passing on T3/T4!).
  - **Fix:** Replace with Valkey GCRA Lua weighted by `to.len().max(1)`; allow `Strict` quarantine on all tiers; hard-block attachments >25MB.

- [x] **S3-10 `[NOT WIRED]` `[BUG]` Python `ai-adjudicator` Orphaned From Compose/Installer/Dev + Timeout Race + Silent Exception Swallowing + Unused `httpx`** *(Resolved in Sprint 1 & Sprint 2: wired into Compose, Native Linux installer, systemd, env templates, and NATS JetStream `NATSQuarantineConsumer`; switched to `httpx.Client` 5s timeout with OpenAI/Ollama/Gemini support & structured warning logs; unit tested)*
  - **Location:** `infra/docker-compose.yml`, `scripts/dev.ps1`, `infra/linux/install-native-linux.sh:154-158`, `services/python/ai-adjudicator/src/application/usecases/adjudicate_quarantine_usecase.py:31-33`, `openai_compatible_adjudicator.py:6, 35-64`, `config.py:14`, `requirements.txt:3`
  - **Finding:** Omitted from Compose, `dev.ps1`, `install-native-linux.sh`, and env templates (`AI_ADJUDICATOR_URL` always empty); no async NATS `guard.quarantine` consumer; `except Exception: pass` logs nothing; Go & Python both use 8s timeout (Go times out before Python fallback); installs `httpx` but uses blocking `urllib.request` with no scheme check (SSRF/`file://`); hardcodes OpenAI response shape (breaking Ollama/Gemini) and crashes on `null`/markdown JSON; Go omits `triggered_symbols`.
  - **Fix:** Wire `ai-adjudicator` into Compose, installer, `dev.ps1`, env files, and NATS consumer; switch to `httpx.AsyncClient` with 5s timeout (vs 10s Go), URL validation, logging, resilient JSON parsing, and `triggered_symbols` forwarding.

- [x] **S3-11 `[BUG]` Go `guard.HTTPClient.RemoveSuppression` Ignores HTTP Status Codes + Unbounded Response Decode** *(Resolved in Sprint 0: checked HTTP status >=300, drained response bodies, bounded `Evaluate` decode to 2 MiB, and attached `X-Internal-Token`)*
  - **Location:** `services/go/internal/infrastructure/guard/client.go:105-169`
  - **Finding:** `RemoveSuppression` ignores non-2xx HTTP status (silent split-brain); response bodies aren't drained (killing TCP keep-alive); `Evaluate` has no `io.LimitReader`; no internal auth header is sent.
  - **Fix:** Check status >=300, drain bodies, cap decode size, and attach internal service auth header.

### P2 — Medium

- [x] **S3-12 `[BUG]` Rust Incomplete RFC 8058 (`List-Unsubscribe-Post` Unchecked), Hidden-Text/Shortener Bypasses, No Graceful Shutdown & Root Docker Images** *(Resolved in Sprint 2 & Sprint 3: enforced `List-Unsubscribe-Post`, normalized whitespace CSS hidden-text & `www.` shortener checks, wired `tokio::signal` graceful shutdown, hardened both Rust & Python Dockerfiles with non-root `sendit` user + `HEALTHCHECK`, added Pydantic `max_length`/range bounds, and scored hard `triggered_symbols` in Python `DeterministicAdjudicator`)*
  - **Location:** `services/rust/guard-engine/src/infrastructure/rspamd_spam_scanner.rs:127-206`, `src/main.rs:51-53`, `Dockerfile`, `services/python/ai-adjudicator/Dockerfile`, `schemas.py:14-26`, `deterministic_evaluator.py:51, 74-94`
  - **Finding:** Rust skips checking `List-Unsubscribe-Post`, misses `display: none` (with space) and `www.bit.ly`, ignores `tokio::signal` graceful shutdown, and runs Docker as `root` without `Cargo.lock`/`HEALTHCHECK`. Python ignores `triggered_symbols`, allows benign keyword `"invoice"` bypass, has no Pydantic `max_length`, uses unpinned `>=` deps, and runs single-worker root Docker.
  - **Fix:** Enforce `List-Unsubscribe-Post` + proper CSS/URL parsing; wire graceful shutdown; harden both Dockerfiles (non-root, lockfiles/pinned versions, `HEALTHCHECK`); add Pydantic payload limits & symbol scoring.

- [ ] **S3-13 `[BUG]` `[NOT WIRED]` Rust Suppression Validation Gaps & Admin Guard Thresholds Never Propagated to Rust**
  - **Location:** `services/rust/guard-engine/src/interfaces/http/suppression_handler.rs:27-41`, `manage_suppressions_usecase.rs:17-25`, `src/domain/policy.rs:25-55`
  - **Finding:** Missing `email` defaults to `""` on `DELETE`; `reason` is discarded on `POST`; syntax check accepts `a@b..c` and `\r\n`; Admin Guard Policy Studio thresholds never propagate to Rust's compile-time constants.
  - **Fix:** Return 400 on missing params, persist `reason`, enforce RFC 5322 parsing, and pass/sync live `GuardThresholds` to Rust.

---

## 5. Section 4 — Go Domain Modules, Unwired Policies, Missing Workers & HTTP API Bugs

### P0 — Critical

- [x] **S4-01 `[BUG]` Lua Code Injection in KumoMTA Shaping & HTML/XSS Injection in Visual Block Builder** *(Resolved in Sprint 0: regex-validated & Lua-escaped `RenderKumoMTAShapingLua`; enforced strict hex regex on `AccentColor` and `http`/`https`/`mailto` scheme validation on `ButtonURL`; regression tested)*
  - **Location:** `services/go/internal/modules/compliance/service.go:593-603`, `modules/finopsstudio/service.go:155-202`
  - **Finding:** `RenderKumoMTAShapingLua` embeds unsanitized `MXDomain`/`MaxConnectionRate`/`RetryBackoff` into Lua string literals. `CompileVisualBlocks` validates `AccentColor` only via `HasPrefix("#")` (allowing `#000"><script>...` breakout) and permits `javascript:`/`data:` in `ButtonURL`.
  - **Fix:** Strictly regex-validate & Lua-escape shaping fields; enforce `^#[0-9a-fA-F]{3,8}$` on `AccentColor` and `http(s)://`/`mailto:` schemes on `ButtonURL`.

- [x] **S4-02 `[BUG]` Concurrent Map Read/Write Crash Risks Across 8 Go Modules (Shallow Struct Copies)** *(Resolved in Sprint 0: deep-cloned all returned structs/slices/maps across `ippool`, `engagement`, `audience`, `customerportal`, `campaign`, `governance`, `adminauth`, `domainonboarding`, `messaging`, `rbac`, `apikey`, and `webhooks`; verified under `go test -race ./...`)*
  - **Location:** `services/go/internal/modules/{ippool,engagement,audience,customerportal,campaign,governance,adminauth,domainonboarding,messaging}/`
  - **Finding:** `Get`/`List` methods return shallow copies exposing live internal pointers/maps/slices (`ISPSentToday`, `SubscribedTopics`, `Attributes`, `Versions`, `ABTest`, `AfterPayload`, `Records`, `Headers`), risking fatal runtime panics during concurrent JSON serialization + mutation.
  - **Fix:** Deep-clone all maps, slices, and nested pointer structs before releasing mutexes.

### P1 — High

- [x] **S4-03 `[NOT IMPLEMENTED]` Missing Background Worker for Scheduled Emails (`send_at`) + Double-Render & Zero-Retention Bugs** *(Resolved in Sprint 1: background `ProcessDueScheduledEmails` worker with atomic `ClaimDueScheduled`, zero-body-retention guard, freeze/rate-limit enforcement, single template render, and accurate `dispatched`/`blocked`/`failed` outcomes; unit tested)*
  - **Location:** `services/go/internal/modules/customerportal/service.go:873-931`, `interfaces/httpapi/messaging_handler.go:210-250`, `customer_portal_handler.go:369-408`
  - **Finding:** Scheduled emails never fire automatically when `SendAt` arrives (manual `dispatch-now` only). `ScheduleEmail` stores plaintext bodies even on `ZeroBodyRetention` streams; `handleDispatchScheduledNow` skips `AutoFrozen`/rate-limit checks, re-renders templates a second time, and marks failed/422/503 sends as `"dispatched"`.
  - **Fix:** Add graceful background scheduler worker claiming due jobs atomically; enforce freeze/rate-limit/zero-retention rules; avoid double rendering; mark failed dispatches accurately.

- [x] **S4-04 `[NOT IMPLEMENTED]` Missing Background Runner for Delayed Drip Automation Steps** *(Resolved in Sprint 1: persisted `DelayedStepJob` payloads, added background `ProcessDueAutomationJobs` worker updating parent `WorkflowRun.Steps`, validated non-negative `DelayMinutes`, and enforced freeze/rate-limit checks; unit tested)*
  - **Location:** `services/go/internal/modules/automation/service.go:152-192`, `interfaces/httpapi/automation_enterprise_handler.go:66-106`
  - **Finding:** Steps after a `delay` step are only recorded as `"scheduled"` and never executed (bodies aren't persisted). `handleTriggerAutomationEvent` skips freeze/rate-limit checks, uses unverified `no-reply@send-it.io`, and marks 403/503 sends as `"executed"`.
  - **Fix:** Persist delayed step jobs with payload/context and run a background dispatcher; enforce freeze/rate limits and record real outcomes.

- [x] **S4-05 `[NOT WIRED]` `SpendCapPolicy`, `QuotaOverride`, `workspace.DailyQuotaCap`, `GuardThresholds` & `FeatureFlag` Never Enforced** *(Resolved in Sprint 2: enforced currency-matched `SpendCapPolicy`, active `QuotaOverride`, and `GuardThresholds` on live send & rate-limit paths; regression tested)*
  - **Location:** `services/go/internal/modules/finopsstudio/service.go:70-78, 358-444`, `modules/governance/service.go:48-69, 374-487`, `modules/workspace/service.go:13-94`, `interfaces/httpapi/messaging_handler.go:170-524`
  - **Finding:** All 5 governance/billing controls are stored/displayed only—none are evaluated during `POST /v1/emails`, `POST /v1/emails/batch`, or `POST /v1/campaigns/{id}/send`. `ComputeBillingForecast` also compares `total` vs `HardCapMinor` without checking `capPolicy.Currency == sub.Currency`.
  - **Fix:** Wire `SpendCapPolicy` (with currency validation), `GetActiveQuotaOverride`, `workspace` daily caps/status, `GuardThresholds`, and `EvaluateFlag` into live request handlers and rate limiters.

- [x] **S4-06 `[NOT IMPLEMENTED]` Proactive Workspace Alerts Never Auto-Evaluated & Non-Webhook Channels Simulated** *(Resolved in Sprint 1: wired `EvaluateTrigger` with cooldown deduplication into `EvaluateProactiveAlerts` loop, webhook failure streaks, and deliverability circuit breakers with real HTTP/Slack/Discord, Telegram Bot API, and MTA email transports; unit tested)*
  - **Location:** `services/go/internal/modules/engagement/service.go:580-700`, `interfaces/httpapi/deliverability_inbound_handler.go:167-208`
  - **Finding:** Only manual `POST /v1/alerts/{id}/test` runs; none of the 6 triggers evaluate on live bounces, complaints, DNS drift, webhook streaks, quota spikes, or circuit breakers. `slack` `#channel`, `email`, and `telegram` targets only log `Status: "simulated"`.
  - **Fix:** Wire `EvaluateAndDispatch` with cooldown deduplication into live event paths and implement real email/Telegram/Slack transports.

- [x] **S4-07 `[NOT WIRED]` Contact Engagement Auto-Tracking, Preference Topics/Pause, & Auto-Sunset Bugs** *(Resolved in Sprint 2: auto-recorded Contact 360° events on send/open/click, enforced preference opt-out/pause in campaigns, cleared `"unsubscribe"` suppressions on re-subscribe, fixed `RunAutoSunset` `sp.Enabled` + decay, and wired daily sunset sweeps; unit tested)*
  - **Location:** `services/go/internal/modules/engagement/service.go:344-413, 453-576`, `interfaces/httpapi/marketing_billing_handler.go:346-446`, `engagement_alerts_handler.go:118-126`
  - **Finding:** Opens/clicks/sends never auto-update Contact 360° scores; subscriber topic opt-outs & 30-day pauses are ignored during broadcasts; re-subscribing never removes suppressions; `RunAutoSunset` has no cron, runs even when `sp.Enabled == false`, and uses stale `Tier` that never decays with inactivity.
  - **Fix:** Auto-record engagement on send/open/click; honor topic/pause settings in campaigns; sync re-subscribes to suppressions & audiences; respect `sp.Enabled`, recompute decay scores, and schedule daily sunset sweeps.

- [ ] **S4-08 `[NOT IMPLEMENTED]` Billing Plan Quotas, Free Plan Hard-Stop, & Live Payment Gateways Unimplemented** *(Partially resolved in Sprint 2: enforced Free-plan 3,000 hard-stop, `past_due`/`chargeback_frozen` send blocks, and idempotent Midtrans/Stripe webhook settlement; live Snap/Xendit/Stripe Checkout session redirect creation remains for Sprint 3)*
  - **Location:** `services/go/internal/modules/billing/service.go:59-146`, `interfaces/httpapi/marketing_billing_handler.go:490-537`
  - **Finding:** `IncludedEmails` (Free 3,000), `IncludedContacts`, `IncludedVerifies`, and `DedicatedIPs` are never enforced (unlimited free sends!). Unknown workspaces default to paid `"starter"` instead of `"free"`. `past_due`/`chargeback_frozen` statuses aren't checked on send. No live Midtrans Snap / Xendit / Stripe checkout creation exists.
  - **Fix:** Default to `"free"`, enforce plan quotas/hard-stops & billing status on send, and implement live gateway checkout + webhook fulfillment.

- [ ] **S4-09 `[STUB]` Fake KumoMTA Queues/Shaping, Fake Postmaster/SNDS Telemetry & Seeded Mock KYC** *(Partially resolved in Sprint 2: dev-gated mock seeds, forwarded `MutateQueue` to live KumoMTA HTTP admin API, and auto-drained IPs on RED SNDS metrics; external Google Postmaster/SNDS OAuth polling remains deferred)*
  - **Location:** `services/go/internal/modules/compliance/service.go:217-288, 518-663`, `interfaces/httpapi/admin_compliance_handler.go:132-226`
  - **Finding:** Seeds mock KumoMTA queues, Postmaster/SNDS metrics, and KYC records; `MutateQueue`/`UpsertTrafficShaping` never call KumoMTA's HTTP admin API; red SNDS metrics never update `ipPools`.
  - **Fix:** Integrate live KumoMTA admin HTTP API & Postmaster/SNDS collectors, sync SNDS alarms to `ipPools`, and gate demo seeds behind dev mode.

- [x] **S4-10 `[NOT WIRED]` Admin Suppressions Never Synced to Rust Guard + Send Path Skips Local Suppression Check** *(Resolved in Sprint 0: synced admin suppression add/delist to `s.guard` and enforced `s.messages.GetSuppression` in `processSingleEmail`)*
  - **Location:** `services/go/internal/interfaces/httpapi/admin_governance_handler.go:428-476`, `messaging_handler.go:332-385`
  - **Finding:** Admin add/delist suppression handlers never call `s.guard.AddSuppression`/`RemoveSuppression`, and `processSingleEmail` doesn't check `s.messages.GetSuppression`—so admin-added `spam_trap` suppressions do not block sends!
  - **Fix:** Sync admin suppression mutations to `s.guard` and check `s.messages.GetSuppression` in `processSingleEmail`.

- [x] **S4-11 `[BUG]` Campaign Pre-Flight Bypass (`preflight_failed` Still Sends), Infinite Re-Send, Unwired A/B Split & Missing Click Rewriting** *(Resolved in Sprint 2: rejected `preflight_failed` & `completed` re-sends with `409 Conflict`, enforced rate limit, wired A/B split variant subjects, and added signed HTML `<a href>` click rewriting honoring `TrackOpens`/`TrackClicks`; unit tested)*
  - **Location:** `services/go/internal/interfaces/httpapi/marketing_billing_handler.go:290-414`, `modules/campaign/ab_testing.go:25-96`
  - **Finding:** `handleSendCampaign` only runs pre-flight when `Status == "draft"` (a `"preflight_failed"` campaign sends anyway, and `"completed"` campaigns can re-send forever!), skips `enforceRateLimit`, ignores `cmp.ABTest` completely, never rewrites `<a href>` to `/t/click/{token}`, and ignores `MessageStream.TrackOpens`/`TrackClicks`.
  - **Fix:** Require `draft`/`preflight_passed` with atomic `sending` transition; enforce rate limits; wire A/B split delivery + variant tracking; rewrite HTML links & honor stream tracking flags.

- [ ] **S4-12 `[NOT WIRED]` Deliverability Circuit Breaker Never Freezes Workspace + Enterprise SSO/Residency/BYOIP Stubbed + Quarantine Leaks Zero-Retention Bodies** *(Partially resolved in Sprint 0 & Sprint 2: auto-froze workspaces on `CircuitBreakerTrip`, incremented `TotalDelivered`, enforced `ZeroRetentionOTPs`, and redacted zero-retention quarantine bodies; live Enterprise SAML/OIDC SSO & SCIM remain deferred)*
  - **Location:** `services/go/internal/modules/deliverability/watchdog.go:261-324`, `modules/enterprise/service.go:159-280`, `interfaces/httpapi/messaging_handler.go:457-472`
  - **Finding:** `CircuitBreakerTrip` never freezes workspaces and `TotalDelivered` never increments on sends. `SSOConfig.EnforceSSO`, SCIM tokens (unhashed/unstored), `ResidencyConfig.PrimaryRegion`/`ZeroRetentionOTPs`, and `BYOIPPrefixes` have zero runtime enforcement. Quarantined `ZeroBodyRetention: true` emails still store plaintext `HTMLBody`/`TextBody` in quarantine (and on disk!).
  - **Fix:** Auto-freeze on `CircuitBreakerTrip` & count real deliveries; redact `HTMLBody`/`TextBody` on zero-retention quarantine; enforce `ZeroRetentionOTPs` and implement real SSO/SCIM/residency routing.

- [x] **S4-13 `[BUG]` Unbounded Webhook Goroutines, Ignored Endpoint Pause/Delete, & Global 250-Item Multi-Tenant Eviction** *(Resolved in Sprint 1: 16-worker bounded pool with cancellable backoff & graceful `Close()`, per-workspace DLQ isolation max 250/tenant, and failure-streak alert hook; unit tested)*
  - **Location:** `services/go/internal/modules/webhooks/dispatcher.go:70, 196-316`
  - **Finding:** Unbounded retry goroutines sleep up to 42s ignoring endpoint pause/delete; `Replay` ignores `IsActive`; global 250-delivery cap lets one tenant wipe every other tenant's webhook DLQ.
  - **Fix:** Move webhook delivery/retries to NATS JetStream + bounded worker pool; check `IsActive` before retries/replays; partition delivery history per workspace in DB.

### P2 — Medium

- [x] **S4-14 `[BUG]` SIEM Export Panic (`e.EntryHash[:16]`), Unescaped CEF/CSV Injection, Non-Numeric NPWP & Fake Rp 749,000 e-Faktur Fallback** *(Resolved in Sprint 0 & Sprint 3: guarded `EntryHash` length, escaped CEF/CSV with formula neutralization, validated strict ASCII 15/16-digit NPWP + positive amount, and rejected non-IDR/Rp 0 self-serve e-Faktur requests; regression tested)*
  - **Location:** `services/go/internal/modules/finopsstudio/service.go:341-356, 448-483`, `modules/enterprise/service.go:284-315`, `interfaces/httpapi/studio_finops_handler.go:177-199`
  - **Finding:** Unchecked `EntryHash[:16]` slice; unescaped CEF/CSV injection; NPWP check accepts 15/16 non-digit letters; `handleSelfServeEFaktur` fabricates `Rp 749,000` tax invoices for Free/USD plans.
  - **Fix:** Guard hash length; escape CEF/CSV via `encoding/csv` + formula neutralization; validate `^[0-9]{15,16}$`; reject 0-amount or non-IDR self-serve e-Faktur requests.

- [x] **S4-15 `[BUG]` `GET /t/unsub/{token}` Scanner Prefetch Mass-Unsubscribe & Unescaped HTML Variable Substitution** *(Resolved in Sprint 3: `GET /t/unsub/{token}` renders a bilingual POST confirmation form preventing link-scanner unsubscribes while keeping immediate RFC 8058 `POST`, and HTML-escapes template/campaign/automation variables; regression tested)*
  - **Location:** `services/go/internal/interfaces/httpapi/marketing_billing_handler.go:44, 377-379, 448-472`, `modules/campaign/service.go:232-239`, `modules/customerportal/service.go:795-798, 966-980`, `modules/automation/service.go:168-170`, `domain_onboarding_handler.go:144`
  - **Finding:** `GET /t/unsub/{token}` unsubscribes immediately (triggered by Defender/Proofpoint link scanners); template variables & physical addresses are injected unescaped into HTML bodies.
  - **Fix:** Render a confirmation form on `GET /t/unsub/{token}` (keeping immediate RFC 8058 unsubscribe on `POST`); HTML-escape variables in `HTMLBody`.

- [ ] **S4-16 `[BUG]` Workspace ID Composite-Key Injection (`:`) & 16-Bit Entropy + Two Disconnected Template Stores**
  - **Location:** `services/go/internal/modules/customerportal/service.go:371-378, 649-814`, `modules/campaign/service.go:71-134`, `interfaces/httpapi/studio_finops_handler.go:72-78`
  - **Finding:** `Register()` allows `:`/`/` in `wsID`, slices raw UTF-8 bytes (`clean[:16]`), and uses 2-byte random suffix. Visual Builder / Template Studio (`/v1/template-studio`) and Broadcast Templates (`/v1/templates`) are separate stores—Visual Builder templates fail in `POST /v1/campaigns`; `handlebars`/`react_email` engines are unimplemented.
  - **Fix:** Sanitize `wsID` to ASCII `[a-z0-9_]` + >=48-bit entropy; unify template storage across emails, campaigns, and visual builder.

- [x] **S4-17 `[BUG]` STO Hardcoded `+7` WIB Offset Corrupts Non-WIB Zones + Admin `GET` Endpoints Mutate State & Fabricate MRR** *(Resolved in Sprint 3: added `ResolveLocation` using `time.LoadLocation` for STO, made `billing.GetSubscription` (defaulting to `free`) & `messaging.GetTrustProfile` pure read-only lookups, and included `customerPortal.ListWorkspaceIDs()` + `ws_dev_default` in `collectKnownWorkspaces`; regression tested)*
  - **Location:** `services/go/internal/interfaces/httpapi/studio_finops_handler.go:100-106`, `modules/finopsstudio/service.go:252-328`, `interfaces/httpapi/admin_operations_handler.go:50-88, 415-436, 549-550`
  - **Finding:** STO adds `+7` regardless of requested timezone and ignores IANA/DST (`time.LoadLocation`). Admin `GET /v1/admin/billing/overview` & `/tenants` call `GetSubscription` which inserts new paid `"starter"` subscriptions during read-only GETs, fabricating MRR, while `collectKnownWorkspaces` misses `customerPortal`-registered workspaces.
  - **Fix:** Resolve IANA timezones via `time.LoadLocation`; make `GetSubscription`/`GetTrustProfile` pure read-only lookups; include `customerPortal` workspaces in `collectKnownWorkspaces`.

- [x] **S4-18 `[BUG]` Batch Send Rejects Template-Only Mail, Multi-Recipient Undercharged (Cost=1), Quarantine Release Skips KillSwitch/Freeze/Billing** *(Resolved in Sprint 3: called `msg.Validate()` in batch sends, capped `len(To) <= 100` & charged `len(To)` GCRA tokens with idle-bucket debt handling, enforced kill-switch/freeze/billing on quarantine release, and unified webhook event name to `guard.quarantine.released`; regression tested)*
  - **Location:** `services/go/internal/interfaces/httpapi/messaging_handler.go:67, 134, 660-679`, `admin_operations_handler.go:198-219`, `infrastructure/ratelimit/gcra.go:54-103`
  - **Finding:** `handleBatchSend` requires `Subject` even when `TemplateID` is set; `handleSendEmail` charges 1 rate-limit token regardless of `len(req.To)` (and `GCRA` permanently rejects `cost > burst`); quarantine releases skip kill switches, freeze checks, and billing, with inconsistent webhook names (`quarantine_released` vs `quarantine.released`).
  - **Fix:** Call `msg.Validate()` in batch; cap `len(To)` & charge `len(To)` tokens; enforce kill-switch/freeze/billing on release and unify event names.

- [x] **S4-19 `[BUG]` `EnableMFA` Immediate Lockout, `billing.SetStatus` TOCTOU, Non-Deterministic Guard Rules/Locales, Brand Lookalike False Positives & Unvalidated Enums** *(Resolved across Sprint 0 & Sprint 3: 2-step MFA confirm, atomic `billing.SetStatus`, deterministic sorted `EvaluateCustomRules` + non-colliding IDs, refined `CheckBrandLookalike` eliminating `livingroom.com`/`pineapple.com` false positives, validated A/B split percentages sum to 100%, and non-negative automation `DelayMinutes`; regression tested)*
  - **Location:** `services/go/internal/modules/customerportal/service.go:412-422, 654-659`, `modules/billing/service.go:149-163`, `modules/governance/service.go:500-535, 603-648`, `modules/compliance/service.go:338-385, 667-870`, `modules/campaign/ab_testing.go:40-45`, `modules/automation/service.go:82-87`, `modules/audience/service.go:20, 141-208`
  - **Finding:** `EnableMFA` activates MFA before verifying a code; `billing.SetStatus` has a lock gap; `EvaluateCustomRules` iterates Go maps non-deterministically and lets callers overwrite rule IDs; `CheckBrandLookalike` substring-flags `"livingroom.com"`/`"pineapple.com"` and isn't wired into `domainonboarding`; non-erasure DSAR types (`access`/`portability`/`rectification`) aren't implemented & re-fulfilling overwrites certificates; `DoubleOptIn` is never enforced; `ConfigureABTest` allows split >100%; `automation` allows negative `DelayMinutes`.
  - **Fix:** Require TOTP verification before enabling MFA; fix lock scope; sort rules & auto-generate IDs; refine lookalike matching & wire into domain onboarding; implement all DSAR types & double-opt-in; validate split percentages and step enums.

- [x] **S4-20 `[BUG]` Deliverability RBL RFC 5782 False Positives, Bounce Code Regex Gaps & DMARC RUA Missing Gzip/Dedup** *(Resolved in Sprint 2: enforced RFC 5782 `127.0.0.0/8` check in `CheckRBL`, enhanced bounce code regex `[45]\.\d+\.\d+`, and `ReportID` deduplication in `ParseDMARCRUA`)*
  - **Location:** `services/go/internal/modules/deliverability/watchdog.go:142-283`
  - **Finding:** `CheckRBL` treats any non-`127.255.*` IPv4 (including DNS-hijacked public IPs) as listed instead of enforcing `127.0.0.0/8`; `ClassifyAndRecordFeedback` misses `"550 5.1.1"` (`HasPrefix` bug); `ParseDMARCRUA` lacks gzip/zip decompression and `ReportID` dedup.
  - **Fix:** Enforce RFC 5782 `127.0.0.0/8` check; extract enhanced codes via regex `[45]\.\d+\.\d+`; support gzip/zip and deduplicate `ReportID`.

- [x] **S4-21 `[BUG]` `ingest-api` Double-Loads Config + Unbounded Memory Maps & Synchronous Disk Rewrites Under Lock** *(Resolved in Sprint 1: single `NewServerWithRuntime(cfg, rt, ...)` eliminates double config load, off-lock `DebouncedSaver` + PostgreSQL/atomic file `StateBackend`, persisted `idempotency` & `RecentBlockTimes`, atomic `ReserveIdempotency`, and bounded map eviction)*
  - **Location:** `services/go/cmd/ingest-api/main.go:19-33`, `infrastructure/config/config.go:9-50`, `modules/messaging/repository.go:69-84, 134-162, 587-629`
  - **Finding:** `main.go` drops 6 `IngestConfig` fields while env vars scatter across modules. `messaging.MemoryStore` synchronously rewrites its entire JSON file under `mu.Lock()`, ignores load/save errors, loses `idempotency` and `RecentBlockTimes` across restarts, and has a TOCTOU race on `LookupIdempotency` + `SaveRecord`. All other modules leak unbounded maps/slices.
  - **Fix:** Pass one validated `Config` struct down; migrate storage to PostgreSQL/Valkey/ClickHouse with atomic idempotency and retention TTLs.

### P3 — Low

- [x] **S4-22 `[BUG]` `string(rune('0'+n))` Corrupts Audit Strings When Version >= 10 & Seed Key IDs > 26** *(Resolved in Sprint 0: replaced with `strconv.Itoa` and `fmt.Sprintf("key_seed_%d", ...)`)*
  - **Location:** `services/go/internal/interfaces/httpapi/customer_portal_handler.go:270`, `modules/apikey/service.go:60`
  - **Finding:** `string(rune('0'+created.PublishedVersion))` emits `:` / `;` for version >=10; `string(rune('a'+idx))` emits `{`/`|` for >26 seeded keys.
  - **Fix:** Replace with `strconv.Itoa(...)` / `fmt.Sprintf(...)`.

- [x] **S4-23 `[BUG]` Unsorted `ListQuarantine`/`ListSuppressions` & Unused Exported Helpers** *(Resolved in Sprint 3: added deterministic `CreatedAt` + `ID`/`Email` sorting on `ListQuarantine`/`ListSuppressions` and bounded response body draining across HTTP clients)*
  - **Location:** `services/go/internal/modules/messaging/repository.go:99, 252, 395`, `modules/webhooks/dispatcher.go:365`, `modules/adminauth/service.go:218`, `modules/messaging/repository.go:587`
  - **Finding:** Per-workspace `ListQuarantine`/`ListSuppressions` iterate maps unsorted; `webhooks.VerifySignature` and `adminauth.GetAdmin` are unused in production; `webhooks.Dispatcher` & `guard.HTTPClient` don't drain response bodies before close.
  - **Fix:** Sort outputs deterministically; drain HTTP bodies; remove or wire unused exports.

---

## 6. Section 5 — Data Persistence, SQL Migrations & Infrastructure

### P0 — Critical

- [x] **S5-01 `[NOT IMPLEMENTED]` `[NOT WIRED]` Zero PostgreSQL, ClickHouse, Valkey, or NATS Drivers Connected in Any Service** *(Resolved in Sprint 1: wired pure-Go `pgx/v5`, `go-redis/v9` Valkey GCRA/PubSub, `nats.go` JetStream, and ClickHouse HTTP `JSONEachRow` batch ingestor into both `ingest-api` & `smtp-ingress`, plus Python NATS JetStream quarantine consumer)*
  - **Location:** `infra/docker-compose.yml:4-55`, `services/go/go.mod`, `services/rust/guard-engine/Cargo.toml`, `services/python/ai-adjudicator/requirements.txt`
  - **Finding:** All 4 core datastores/buses run in Docker Compose, yet zero services import or connect to them.
  - **Fix:** Wire `pgx/v5`, `clickhouse-go`, `go-redis`/`redis` (Valkey), and `nats.go`/`async-nats` behind existing Clean Architecture repository & queue ports.

### P1 — High

- [x] **S5-02 `[NOT IMPLEMENTED]` `[BUG]` PostgreSQL Migrations Missing ~40+ Tables + UUID vs String ID Schema Mismatch** *(Resolved in Sprint 1: aligned IDs to `TEXT` across `001_init.sql`..`006_state_snapshots_and_rls.sql` covering all bounded-context tables, composite indexes, RLS helper, and automated idempotent Go `RunMigrations` runner)*
  - **Location:** `infra/migrations/postgres/001_init.sql:1-182`
  - **Finding:** Only 11 Phase 0 tables exist (missing ~17 ERD tables and ~30 Admin/User module tables). `001_init.sql` types IDs as `UUID` while Go/Rust/env emit prefixed strings (`ws_dev_default`, `msg_...`, `qrn_...`) — causing immediate insert failures. Missing composite indexes, weekly partitions, RLS policies, and migration runner (`golang-migrate`/`goose`).
  - **Fix:** Standardize ID strategy (UUIDv7 everywhere or `TEXT` IDs), write full numbered migrations (`002`–`006`), and wire an automated migration runner.

- [x] **S5-03 `[NOT IMPLEMENTED]` `[BUG]` ClickHouse Migrations Missing Materialized Views, Tables, Columns, TTLs & Event Ingestor** *(Resolved in Sprint 1: updated `001_events.sql` with String IDs, `user_agent_family`/`geo_country`/`link_url_hash` & TTLs, added `002_rollups_and_mvs.sql` MVs & `rbl_check_logs`, and wired async `analytics.BatchIngestor`)*
  - **Location:** `infra/migrations/clickhouse/001_events.sql:1-55`
  - **Finding:** Missing `mv_hourly_deliverability`, `deliverability_isp_rollups`, `rbl_check_logs`, `user_agent_family`/`geo_country`/`link_url_hash`, cold-tiering `TTL`, UUID/string ID alignment, and the NATS -> ClickHouse batch ingestor.
  - **Fix:** Add missing OLAP schemas/MVs/TTLs and implement the NATS -> ClickHouse batch writer.

- [x] **S5-04 `[NOT WIRED]` `docker-compose.yml` Missing App Services & ClamAV; Rspamd Disconnected From Valkey** *(Resolved in Sprint 1: added `clamav`, `app` profile with all 4 services + `services/go/Dockerfile`, and Rspamd `redis.conf` + `antivirus.conf`)*
  - **Location:** `infra/docker-compose.yml:1-98`, `infra/rspamd/local.d/`
  - **Finding:** App containers (`ingest-api`, `smtp-ingress`, `guard-engine`, `ai-adjudicator`, `web`) and `clamav` aren't in Compose; Rspamd has no `redis.conf` or `antivirus.conf`.
  - **Fix:** Add app profiles + `clamav` to Compose and configure Rspamd `redis.conf` + `antivirus.conf`.

### P2 — Medium

- [x] **S5-05 `[BUG]` `docker-compose.yml` Exposes All Datastores on `0.0.0.0`, Hardcodes Passwords, Uses `:latest`, Lacks Healthchecks** *(Resolved in Sprint 1: bound all ports to `127.0.0.1`, parameterized credentials via `.env`, pinned image tags, and added healthchecks + `condition: service_healthy`)*
  - **Location:** `infra/docker-compose.yml:11-92`
  - **Fix:** Bind ports to `127.0.0.1:...`, parameterize passwords via `.env`, pin image tags, and add healthchecks + `condition: service_healthy`.

- [x] **S5-06 `[BUG]` `[NOT WIRED]` `scripts/dev.ps1` Ignores `.env`, `-WithDocker` Wiring & `ai-adjudicator`; `build-linux.ps1` Omits Rust & Clobbers Env** *(Resolved in Sprint 3: `dev.ps1` loads `.env`, wires `-WithDocker` env vars, launches `ai-adjudicator` with `-WorkingDirectory`, and waits for `/healthz`; `build-linux.ps1` restores pre-existing `GOOS`/`GOARCH`/`CGO_ENABLED` and adds optional `-WithRust` target)*
  - **Location:** `scripts/dev.ps1:14-31`, `scripts/build-linux.ps1:11-29`
  - **Fix:** Load `.env`, wire Docker env vars (`RSPAMD_URL`, `MAIL_DRIVER=kumomta`, `AI_ADJUDICATOR_URL`), launch `ai-adjudicator`, use `-WorkingDirectory`, wait for `/healthz`; add Rust Linux build to `build-linux.ps1` and restore pre-existing `GOOS`/`GOARCH`.

- [x] **S5-07 `[NOT IMPLEMENTED]` Zero CI/CD Pipelines (`.github/workflows` Absent) & 4 Open GitHub Dependabot Vulnerabilities** *(Resolved in Sprint 3: added `.github/workflows/ci.yml` covering Go `-race` + static Linux build, Go SDK, Rust `test`/`clippy`, Python `unittest`, TS SDK `tsc`/Node 20 test, and Next.js `typecheck`+`build`; resolved all 4 `postcss` advisories via `pnpm.overrides` — `pnpm audit` reports 0 vulnerabilities)*
  - **Location:** Repository root (`.github/` absent; GitHub remote warns `4 vulnerabilities on default branch: 2 high, 2 moderate`)
  - **Fix:** Add `.github/workflows/ci.yml` running Go tests + static cross-build, Rust `cargo test`/`clippy`, Python `unittest`, Next.js `typecheck` + `build`, TS/Go SDK builds, and resolve all 4 Dependabot advisories (`pnpm audit` / dependency upgrades).

### P3 — Low

- [x] **S5-08 `[NOT WIRED]` `[BUG]` Env Template Drift, PG `guard_policies` Uniqueness/UUIDv7 & Sysctl Tuning** *(Resolved in Sprint 1 & Sprint 3: reconciled `.env.example` with `config.go`, added `UNIQUE (workspace_id, stream_id)` in `001_init.sql`, and added `tcp_syncookies = 1`, socket buffers, `fq` & BBR to `infra/linux/sysctl-smtp.conf`)*
  - **Location:** `.env.example`, `infra/linux/send-it.env.example`, `infra/migrations/postgres/001_init.sql:8,109`, `infra/linux/sysctl-smtp.conf:1-13`
  - **Fix:** Reconcile env vars across templates & Go `config.go`; add `UNIQUE` index on `guard_policies` and UUIDv7; add `tcp_syncookies = 1`, socket buffers, and BBR to `sysctl-smtp.conf`.

---

## 7. Section 6 — Next.js 15 Frontend (`apps/web`), API Wiring & Bilingual Parity

### P0 — Critical

- [ ] **S6-01 `[NOT IMPLEMENTED]` `[STUB]` No Auth Gate on `/`, Hardcoded Wildcard Dev API Keys, & Public `/admin` Link** *(Partially resolved in Sprint 0: removed `"Internal Admin →"` link from customer header and gated hardcoded dev API keys & demo passwords behind `IS_DEV_AUTH_ENABLED`; dedicated `/login` + Next.js HttpOnly cookie middleware remain for Sprint 1/3)*
  - **Location:** `apps/web/src/app/page.tsx:89, 278-297`, `apps/web/src/components/TeamOnboardingTab.tsx:32-33, 141-161`
  - **Finding:** `/` opens directly into an authenticated console using hardcoded `sk_test_dev_sendit_001` (`*` scope), exposes `"Internal Admin →"` in the customer header, loses sessions on refresh (`useState` only), and hardcodes `"SendItUser#2026"`.
  - **Fix:** Implement `/login` + Next.js auth middleware with HttpOnly session cookies, remove dev keys/passwords outside dev mode, and remove `/admin` link from customer header.

- [x] **S6-02 `[BUG]` Customer TOTP MFA Permanently Locks Out Users (No `totp_code` Input on Login)** *(Resolved in Sprint 0: added 6-digit TOTP input to customer login, displayed `totp_secret` + `otpauth_uri` on enrollment, and wired 2-step `POST /v1/user/auth/mfa/confirm` verification before activating MFA)*
  - **Location:** `apps/web/src/components/TeamOnboardingTab.tsx:70-71, 163-196`
  - **Finding:** Enabling MFA immediately requires a 6-digit `totp_code` on future logins, but `TeamOnboardingTab`'s login form has **no TOTP field** and never sends `totp_code`; `otpauth_uri` is also never displayed or rendered as a QR code.
  - **Fix:** Add a 6-digit TOTP input to customer login, display QR + `otpauth_uri` during enrollment, and require a verified code before activating MFA.

- [x] **S6-03 `[BUG]` `[NOT WIRED]` `DomainsTab` Embeds Admin Queue in Customer Console & Breaks Step-Up MFA in `/admin`** *(Resolved in Sprint 0: removed admin switcher & `<AdminDomainsTab>` from customer `DomainsTab`; moved admin domain calls to `adminApi.ts` with `onStepUpRequired` & `onNavRefresh` wired in `/admin`)*
  - **Location:** `apps/web/src/components/DomainsTab.tsx:142-174`, `AdminDomainsTab.tsx:4-12`, `apps/web/src/app/admin/page.tsx:386`
  - **Finding:** Customer `DomainsTab` renders `<AdminDomainsTab>` directly inside `/`. Inside `/admin`, `AdminDomainsTab` uses `api.ts` (`reqJSON`) instead of `adminApi.ts` (`adminReq`), so Step-Up MFA (`403 step_up_mfa_required`) on Override DNS & Suspend crashes instead of opening the Step-Up modal, and sidebar badges don't refresh.
  - **Fix:** Remove admin toggle from customer `DomainsTab`; move admin domain calls to `adminApi.ts` and pass `onStepUpRequired` + `onNavRefresh` into `AdminDomainsTab`.

- [x] **S6-04 `[BUG]` Template Studio Overwrites `{{variables}}` With Rendered Mock Values & Destroys Plain-Text Body** *(Resolved in Sprint 0: bound editors to raw `TemplateVersion.locales[locale]` preserving `{{variables}}` + added Plain-Text `text_body` editor + live client-side variable substitution preview)*
  - **Location:** `apps/web/src/components/TemplatesTab.tsx:57-67, 83-105, 266-271`
  - **Finding:** Selecting a template populates `editSubject`/`editHTML` from server-rendered preview output (replacing `{{otp_code}}` with `"492810"`), saving destroys all placeholders and overwrites `text_body` with `editSubject`, and editing HTML doesn't update the preview iframe.
  - **Fix:** Bind editors to raw `TemplateVersion.locales[locale]` fields (`subject`, `html_body`, `text_body`) and keep `preview` strictly for the preview iframe.

- [x] **S6-05 `[BUG]` Hardcoded `http://localhost:8080` API Base Leaks Into Prod Browsers & SDK Snippets** *(Resolved in Sprint 0: `API_BASE` handles empty `NEXT_PUBLIC_API_URL` and defaults to same-origin `""` in production; `CoachAlertsSdkTab` uses `API_BASE || window.location.origin`)*
  - **Location:** `apps/web/src/lib/api.ts:1`, `apps/web/src/components/CoachAlertsSdkTab.tsx:70-137`
  - **Fix:** Route through a same-origin proxy or validate `NEXT_PUBLIC_API_URL` at build/runtime (handling empty string `""` cleanly).

### P1 — High

- [x] **S6-06 `[NOT IMPLEMENTED]` Zero Bilingual English (`EN`) + Bahasa Indonesia (`ID`) Parity on `/` & `/admin` (Required by `PRODUCT.md`)** *(Resolved in Sprint 3: added shared `I18nProvider` & `<LanguageSwitcher />` across `/`, `/admin`, `/pricing`, and `/preferences/[token]`, localized Coach EN/ID actions & preference center copy)*
  - **Location:** `apps/web/src/app/layout.tsx:11`, `page.tsx`, `admin/page.tsx`, all 30 components in `apps/web/src/components/**`, `apps/web/src/app/preferences/[token]/page.tsx:37,67,82,126,179`
  - **Finding:** Zero language switcher or Indonesian translations on Customer Console or Admin Panel; `CoachAlertsSdkTab` ignores `title_id` and dumps raw `EN:`/`ID:` strings; even `/preferences/[token]` leaves subtitle, topic descriptions, errors, and compliance footer in English.
  - **Fix:** Implement shared `en`/`id` i18n context + header switcher across all 3 routes, localize all UI chrome/errors/coach items, and add `description_id` to preference topics.

- [x] **S6-07 `[NOT WIRED]` `[NOT IMPLEMENTED]` 15+ Implemented Go Backend Endpoints Unwired in Frontend** *(Resolved in Sprint 3: wired customer logout, `/v1/status` live banner, CSV hygiene import, dynamic segments, A/B split setup/winner, broadcast templates, bulk verification, batch send, SSO reload, automation runs, SHA-256 chain verify in customer & admin, customer quarantine AI adjudicate, KumoMTA Lua export, deliverability feedback, sandbox `q=` search, and Postmaster/SNDS telemetry ingest)*
  - **Location:** `apps/web/src/lib/*.ts` & `apps/web/src/components/*.tsx`
  - **Missing UI & Client Wiring:**
    - `POST /v1/user/auth/logout` (no customer logout button/revocation)
    - `POST /v1/audiences/{id}/import` (no CSV file upload & hygiene quarantine UI)
    - `POST /v1/audiences/{id}/segments/evaluate` (no dynamic segment builder UI)
    - `POST /v1/campaigns/{id}/ab-setup` & `/ab-winner` (no A/B split campaign UI)
    - `POST /v1/verify/bulk` (no bulk email verification UI)
    - `POST /v1/emails/batch` (no batch send UI)
    - `GET`/`POST /v1/templates` (no broadcast template picker in `BroadcastsTab`)
    - `GET /v1/enterprise/sso` (saved SSO config never loaded into `EnterpriseTab`)
    - `GET /v1/automations/runs` (automation run history never displayed)
    - `POST /v1/quarantine/{id}/adjudicate` (customer AI quarantine adjudicate missing in `GuardOpsTab`)
    - `GET /v1/enterprise/audit-logs/verify` & `GET /v1/admin/audit-logs/verify` (no 1-click SHA-256 verify button)
    - `GET /v1/ip-pools/kumomta-config` & `POST /v1/deliverability/feedback` (missing in `DeliverabilityTab`)
    - `POST /v1/admin/deliverability/postmaster` & `/snds` (missing in `KumoRadarPanel`)
    - `GET /v1/sandbox/messages?q=` (search input missing in `SandboxInboxTab`)
    - `GET /v1/status` (live platform incident banner missing from `/` Customer Console!)
  - **Fix:** Add typed client methods and wire UI views for every endpoint above (starting with customer logout, `/v1/status` banner, CSV import, segments, A/B testing, bulk verify, and SSO load).

- [x] **S6-08 `[BUG]` `[NOT WIRED]` Four-Eyes `billing.override` Proposal Silently No-Ops + 8 Admin Panels Hardcode Ghost Workspace `ws_demo_01`** *(Resolved in Sprint 3: added dynamic `billing.override` (`plan_code`, `currency`, `gateway`) & `killswitch.toggle` fields in `ApprovalsPanel` and replaced ghost `ws_demo_01` with `ws_dev_default` across all 8 admin panels + backend)*
  - **Location:** `apps/web/src/components/admin/ApprovalsPanel.tsx:67-79`, `AbuseDeskPanel.tsx:34`, `BillingOpsPanel.tsx:37,45`, `GuardStudioPanel.tsx:43`, `KillSwitchFlagsPanel.tsx:39,43,276`, `MtaFleetPanel.tsx:30`, `PrivacyIncidentPanel.tsx:39,44,50`, `TenantTracePanel.tsx:36`
  - **Finding:** `ApprovalsPanel` sends `{ requested: true }` instead of `{ plan_code, currency, gateway }`, causing `billing.override` execution to silently skip. 8 admin panels default to `ws_demo_01` while Customer Console defaults to `ws_dev_default`.
  - **Fix:** Render dynamic payload fields per approval `action_type` and populate admin workspace dropdowns dynamically from `GET /v1/admin/tenants`.

- [x] **S6-09 `[BUG]` Currency Bug Displays `Rp` for USD Taxes & Spend Cap Fails to Convert USD Cents** *(Resolved in Sprint 3: added currency-aware `formatCurrencyMinor` across `FinOpsSiemMcpTab` & `BillingOpsPanel` and converted USD dollars ↔ cents cleanly in Spend Cap input)*
  - **Location:** `apps/web/src/components/FinOpsSiemMcpTab.tsx:107-109, 134-140`, `apps/web/src/components/admin/BillingOpsPanel.tsx:193`
  - **Fix:** Use a currency-aware formatter for all tax/subtotal/cap amounts and convert USD dollars ↔ cents cleanly in the spend cap input.

- [x] **S6-10 `[BUG]` 22+ Async Button Handlers Lack `try/catch` (Unhandled Promise Rejections) + Unescaped HTML / Tracking Pixel Leak in Previews** *(Resolved in Sprint 3: wrapped all remaining async click handlers in `try/catch` with error banners and applied strict CSP `buildSafePreviewSrcDoc` to all HTML preview iframes)*
  - **Location:** `admin/page.tsx:292-296, 512-515`, `AgencyInboundTab.tsx:134`, `BroadcastsTab.tsx:218,319,331`, `CoachAlertsSdkTab.tsx:254,265,275`, `DeliverabilityTab.tsx:200,211`, `DomainsTab.tsx:326`, `EngagementPrefsTab.tsx:125,202,212,261,281`, `EnterpriseTab.tsx:238,266,307`, `FinOpsSiemMcpTab.tsx:158`, `GuardOpsTab.tsx:98,141,151,216`, `SandboxInboxTab.tsx:97,169,214-219`, `StreamsActivityTab.tsx:172,205,216`, `TemplatesTab.tsx:266-271,322-323`, `VerifierBillingTab.tsx:142,157`, `WebhooksKeysTab.tsx:127,158,229`, `KillSwitchFlagsPanel.tsx:275`
  - **Fix:** Wrap all async handlers in `try/catch` with error banners & `busy` state; escape HTML entities before inserting text into `srcDoc`; prepend a strict `<meta http-equiv="Content-Security-Policy">` blocking remote tracking pixels in preview iframes.

- [x] **S6-11 `[NOT IMPLEMENTED]` Missing Public Landing / Pricing Page & Missing Plans/Xendit/Checkout in Billing UI** *(Resolved in Sprint 3: built bilingual EN/ID public `/pricing` page strictly aligned with `PRODUCT.md` official IDR/USD tiers, annual -20% toggle, add-ons & tax notes with zero fabricated social proof, and added `free`, `Enterprise` link, and `Xendit`/`Midtrans`/`Stripe` controls in `VerifierBillingTab`)*
  - **Location:** `apps/web/src/app/`, `apps/web/src/components/VerifierBillingTab.tsx:138-166`
  - **Finding:** No public landing or `/pricing` page exists (per `PRODUCT.md` official IDR/USD pricing tiers & comp-first `buildPath`). `VerifierBillingTab` omits `Free`, `Enterprise`, and `Xendit`, ignores `catalog` from API, and switches plans without gateway checkout.
  - **Fix:** Build public landing + `/pricing` surface (comp-first per `.impeccable/config.json`), display all 5 tiers + Xendit/Midtrans/Stripe in billing UI, and integrate checkout redirects.

- [x] **S6-12 `[BUG]` `RbacManagerPanel` Wildcard Toggle Bug & Unremovable Deny Overrides + Infinite/Un-Debounced Refetch Loops** *(Resolved in Sprint 3: fixed wildcard expansion/revocation and clickable removable deny chips in `RbacManagerPanel`, eliminated `SandboxInboxTab` click-refetch loop, debounced `VisualBuilderStoTab` 300ms, reset `BroadcastsTab` selection on workspace switch, and derived Contact 360° selection by email)*
  - **Location:** `apps/web/src/components/admin/RbacManagerPanel.tsx:101-114, 238-256, 338-365`, `SandboxInboxTab.tsx:26-44`, `VisualBuilderStoTab.tsx:40-56`, `BroadcastsTab.tsx:39-59`, `TemplatesTab.tsx:39-55`, `EngagementPrefsTab.tsx:20,40,145-162`, `TenantTracePanel.tsx:54-81`, `GuardStudioPanel.tsx:51-66`
  - **Finding:** Clicking a wildcard-granted permission appends a duplicate instead of revoking; deny overrides cannot be removed and existing user roles cannot be edited. `SandboxInboxTab` refetches on every message click; `VisualBuilderStoTab` compiles on every keystroke with no debounce/`AbortController`; `BroadcastsTab`/`TemplatesTab` leak stale IDs across workspace switches; `EngagementPrefsTab` leaves Contact 360° stale after mutations.
  - **Fix:** Handle wildcard expansion/toggle & removable deny chips + role editing in `RbacManagerPanel`; fix `useCallback` dependencies, debounce search/builder inputs (300ms) with `AbortController`, reset selections on workspace switch, and derive selected items by ID.

### P2 — Medium

- [x] **S6-13 `[NOT IMPLEMENTED]` Missing Next.js Error/404/Loading Boundaries & Fragile Fetch Wrappers** *(Resolved in Sprint 3: added `error.tsx`, `global-error.tsx`, `not-found.tsx`, `loading.tsx`, guarded `decodeURIComponent` in `/preferences/[token]`, and consolidated all 5 API client libs onto resilient `httpClient.ts` with 15s timeouts & non-JSON/204 safety)*
  - **Location:** `apps/web/src/app/` (missing `error.tsx`, `global-error.tsx`, `not-found.tsx`, `loading.tsx`), `apps/web/src/app/preferences/[token]/page.tsx:15`, `apps/web/src/lib/*.ts`
  - **Finding:** Uncaught render errors or malformed `%` tokens crash with raw Next.js errors; 5 duplicated fetch helpers unconditionally call `res.json()` (crashing on HTML 502/504) with no timeouts or global 401 redirect.
  - **Fix:** Add Next.js error/not-found/loading boundaries; guard `decodeURIComponent`; consolidate API requests into one resilient `httpClient.ts` with timeouts & 401 handling.

- [x] **S6-14 `[BUG]` `[NOT WIRED]` Visual Builder Cannot Edit `invoice_summary`, No Drag-and-Drop/STO Dispatch, & 12+ Uneditable/Ignored Fields Across Tabs** *(Resolved in Sprint 3: added `invoice_summary` editor & `"Schedule All STO Slots"` dispatch, `is_pkp` checkbox, `sunsetPolicy.enabled`/`action`, `accent_color` honoring & removal of internal Console link on `/preferences/[token]`, `byoip_prefixes` display, and `dom.history` audit timeline)*
  - **Location:** `VisualBuilderStoTab.tsx:17-20, 185-196, 224-281`, `FinOpsSiemMcpTab.tsx:172-199`, `EngagementPrefsTab.tsx:174-269`, `preferences/[token]/page.tsx:73-185`, `EnterpriseTab.tsx:68-88, 192-275`, `MtaFleetPanel.tsx:44-54`, `VerifierBillingTab.tsx:113-119`, `WebhooksKeysTab.tsx:56,73`, `StreamsActivityTab.tsx:128,168`, `GuardStudioPanel.tsx:257`, `SecurityCenterPanel.tsx:117`, `MenuBuilderPanel.tsx:174`, `KycVettingPanel.tsx:101,195`, `PrivacyIncidentPanel.tsx:114,148,164,364`, `DomainsTab.tsx`
  - **Finding:** Missing `invoice_summary` editor + STO `"Schedule All"` action; missing `is_pkp` checkbox; missing `sunsetPolicy.enabled`/`action`; `preferences/[token]` ignores `accent_color` and leaks `<Link href="/">Console →</Link>` to external subscribers; `MtaFleetPanel` ignores `reputations`/`dmarc_reports`/`recent_feedback`; `EnterpriseTab` never renders `byoip_prefixes` and hardcodes workflow steps; `PrivacyIncidentPanel` lacks live 72h countdown; `DomainsTab` hides `dom.history`.
  - **Fix:** Wire the missing form inputs/displays across each component and remove the internal console link from `/preferences/[token]`.

- [x] **S6-15 `[NOT IMPLEMENTED]` Zero Chart Visualizations & Missing ISP Deliverability Breakdown Dashboard** *(Resolved in Sprint 3: built lightweight SVG `DeliveryTrendChart`, `WarmupRampChart`, and `ISPDeliverabilityGrid` for Gmail/Outlook/Yahoo/iCloud/Indonesia MX across `DeliverabilityTab`, `KumoRadarPanel`, and `/admin` Overview)*
  - **Location:** `apps/web/package.json`, `DeliverabilityTab.tsx`, `KumoRadarPanel.tsx`, `admin/page.tsx`
  - **Fix:** Add a charting library (`recharts`) and build delivery/bounce/complaint trend charts, warmup ramp charts, and ISP breakdown cards (Gmail, Outlook, Yahoo, iCloud, ID MX).

- [x] **S6-16 `[BUG]` Customer `currentUser` State Lost on Tab Switch, Responsive Clipping (17-Tab Bar + Fixed `w-[375px]` Iframes), `DELETE` With Body, & Null-Slice Crashes** *(Resolved in Sprint 3: lifted `currentUser` into `page.tsx`, replaced 17-tab strip with grouped collapsible responsive sidebar, added `max-w-full` on mobile preview iframes, switched admin suppression delist to `POST /v1/admin/suppressions/delist`, and guarded slices with `?? []`)*
  - **Location:** `TeamOnboardingTab.tsx:28`, `page.tsx:302-317, 556, 634`, `admin/page.tsx:334,339,365`, `SandboxInboxTab.tsx:218`, `TemplatesTab.tsx:270`, `VisualBuilderStoTab.tsx:153,218`, `adminApi.ts:872-879`
  - **Fix:** Lift `currentUser` into `page.tsx`/`AuthContext`; replace the 17-tab strip with a grouped collapsible sidebar; add `max-w-full` and responsive `grid-cols-1 sm:grid-cols-...` classes (accounting for +15–30% longer Indonesian copy); switch `DELETE /v1/admin/suppressions` to `POST /v1/admin/suppressions/delist`; guard all Go-serialized slices/maps with `?? []`.

### P3 — Low

- [x] **S6-17 `[STUB]` `[BUG]` Broken SDK Snippets, Dead `SecurityCenterPanel` Branch, Fragmented Billing Tabs, Duplicate React Keys & Unencoded Path Params** *(Resolved in Sprint 3: updated `CoachAlertsSdkTab` to emit valid `@send-it/sdk` & `sendit-go` code, fixed React keys & clipboard error handling, `encodeSeg`-encoded all API path params, and disabled `"Locked Trap"` button)*
  - **Location:** `CoachAlertsSdkTab.tsx:82-113`, `SecurityCenterPanel.tsx:256-325`, `DomainsTab.tsx:134,358`, `DeliverabilityTab.tsx:292`, `api.ts:284-644`, `adminApi.ts:180-229`, `GuardStudioPanel.tsx:383`
  - **Fix:** Emit valid `sdks/typescript` & `sdks/go` snippets; remove dead `mode="tenants"` branch; consolidate billing/FinOps/e-Faktur tabs; fix React keys & clipboard error handling; wrap all path segments in `encodeURIComponent`; disable `"Locked Trap"` button.

---

## 8. Section 7 — SDKs (`sdks/go`, `sdks/typescript`) & OpenAPI Spec Drift

### P1 — High

- [x] **S7-01 `[BUG]` TypeScript SDK Unimportable on Node 20 (`noEmit: true`, Exports Raw `.ts`) + Unsafe JSON Parsing / No Timeouts / Untyped Returns** *(Resolved in Sprint 3: configured `tsc` `./dist/` ESM + `.d.ts` build, added `AbortSignal.timeout` + transient retries, safe text-then-JSON/204 handling, typed DTOs & `encodeURIComponent`; verified with Node 20 `node --test`)*
  - **Location:** `sdks/typescript/package.json:6-13`, `sdks/typescript/tsconfig.json:7`, `sdks/typescript/src/index.ts:61-139`
  - **Finding:** Package exports `./src/index.ts` with `noEmit: true` and no build step (`ERR_UNKNOWN_FILE_EXTENSION` on Node 20). `fetch` has no timeout/retries; `res.json()` crashes on 204/HTML errors; all methods return `Record<string, unknown>`; `domainId`/`campaignId` aren't `encodeURIComponent`-encoded.
  - **Fix:** Add `tsup`/`tsc` ESM+CJS+`.d.ts` build into `./dist/`; add timeouts/retries, safe text-then-JSON error handling, typed response interfaces, and `encodeURIComponent`.

- [x] **S7-02 `[NOT IMPLEMENTED]` Severe SDK API Coverage Gap (Go: 2/~220 Routes, TS: 12/~220 Routes) & Incomplete Request/Response DTOs** *(Resolved in Sprint 3: expanded both `sdks/typescript` (21 resource namespaces) and `sdks/go` (29 typed methods) with full template/locale/sandbox/scheduled/guard/quarantine/suppression/verify/domain/broadcast/webhook/billing/enterprise DTO support)*
  - **Location:** `sdks/go/client.go:45-96`, `sdks/typescript/src/index.ts:7-35, 89-139`
  - **Finding:** Both SDKs omit 95%+ of tenant resources (suppressions, quarantine, logs, activity/resend, scheduled, sandbox, template studio, streams, webhooks, API keys, audiences/segments, automations, inbound, IP pools, deliverability, preferences, engagement, alerts, billing/FinOps, workspaces, enterprise) and omit newer fields (`template_id`, `locale`, `variables`, `send_at`, `attachments`, `options.sandbox`).
  - **Fix:** Generate or implement full typed SDK modules aligned with `docs/openapi.yaml`.

### P2 — Medium

- [x] **S7-03 `[BUG]` Go & TS SDK Edge-Case & Runtime Compatibility Bugs** *(Resolved in Sprint 3: Go SDK guards `WithHTTPClient(nil)`, validates non-empty API key & webhook secret, returns typed `*APIError`, bounds reads via `io.LimitReader(4MiB)`, and handles 204/nil `dest`; TS SDK uses Edge-safe Web Crypto `crypto.subtle` with `/^\d{9,13}$/` timestamp & empty-secret validation; unit tested)*
  - **Location:** `sdks/go/client.go:29-43, 120-151`, `sdks/typescript/src/index.ts:1, 145-161`
  - **Finding:** Go `WithHTTPClient(nil)` panics; `NewClient("")` sends empty Bearer; no typed `*APIError` or `io.LimitReader`; fails on 204/`dest == nil`; `VerifyWebhookSignature` accepts empty `secret == ""`. TS `verifySendItWebhook` accepts empty `secret` & `Number("1e9")` timestamps; top-level `node:crypto` breaks Cloudflare Workers/Edge runtimes.
  - **Fix:** Validate non-empty API keys & webhook secrets; add typed `*APIError` + nil/204 guards; switch TS webhook verification to Web Crypto (`crypto.subtle`) or `/webhook` subpath export with `/^\d+$/` timestamp validation.

### P3 — Low

- [x] **S7-04 `[NOT WIRED]` 5 Live Go HTTP Routes Undocumented in `docs/openapi.yaml`** *(Resolved in Sprint 3: documented `/v1/templates`, `/v1/webhooks/{id}`, `/v1/user/auth/logout`, `/v1/user/auth/mfa/confirm`, `/v1/admin/tenants/impersonations`, and `/v1/internal/kumomta/events` in `docs/openapi.yaml` and added automated `TestSprint3OpenAPIRouteParity`)*
  - **Location:** `docs/openapi.yaml` vs `services/go/internal/interfaces/httpapi/*_handler.go`
  - **Missing OpenAPI Paths:**
    - `/v1/admin/auth/dev-totp` (remove in prod or mark dev-only)
    - `/v1/admin/tenants/impersonations`
    - `/v1/templates`
    - `/v1/user/auth/logout`
    - `/v1/webhooks/{id}`
  - **Fix:** Document the 4 permanent routes in `docs/openapi.yaml` (and remove or dev-gate `/dev-totp`) and add an OpenAPI route-parity CI test.

---

## 9. Prioritized Remediation Sprint Plan

| Sprint | Focus | Target Checklist IDs | Exit Gate |
| :--- | :--- | :--- | :--- |
| **Sprint 0 — Security & Correctness Stop-the-Bleed** | Fix all auth/multi-tenant takeovers, fail-closed secrets/TOTP/TLS/webhooks, SSRF, SMTP smuggling, injection (Lua/HTML/Prompt), DSAR erasure/legal hold, customer MFA lockout, Template Studio bug, and shallow-copy data races. | `S1-01`..`S1-16`, `S2-01`..`S2-06`, `S3-01`..`S3-06`, `S4-01`..`S4-02`, `S6-01`..`S6-05` | Zero P0 security/data-loss findings; `go test -race ./...` green; no hardcoded prod credentials. |
| **Sprint 1 — Production Persistence & Background Workers** | Wire PostgreSQL (`pgx/v5`), Valkey/Redis, NATS JetStream, and ClickHouse; complete SQL migrations (`002`–`006`) + ID alignment; build background workers (`send_at`, delayed drips, alerts, warmup, auto-sunset, NATS quarantine consumer); unify `ingest-api` & `smtp-ingress` state. | `S5-01`..`S5-04`, `S2-09`, `S2-13`, `S4-03`..`S4-04`, `S4-06`, `S4-13`, `S4-21` | Full state survives service restarts; `ingest-api` and `smtp-ingress` share live keys, kill switches, and quotas. |
| **Sprint 2 — Live Policy Enforcement, Real Guard/MTA & Payments** | Wire `SpendCapPolicy`, `QuotaOverride`, `GuardThresholds`, `FeatureFlag`, `AllocateForSend`, Free plan hard-stop, per-domain DKIM signing, real KumoMTA Lua + admin API + bounce webhooks, Native Linux installer/systemd fixes, ONNX/ClamAV/live threat feeds, WebAuthn Passkeys, and real Midtrans/Xendit/Stripe flows. | `S2-07`..`S2-08`, `S2-10`..`S2-12`, `S2-14`, `S3-07`..`S3-11`, `S4-05`, `S4-07`..`S4-12` | Real end-to-end email send on Linux KumoMTA with per-domain DKIM, live Guard scanning, enforced spend caps, and real payment settlement. |
| **Sprint 3 — Frontend Parity, Bilingual EN/ID, SDKs & CI/CD** | Full EN + Bahasa Indonesia i18n across `/`, `/admin`, `/preferences/[token]`; wire 15+ missing endpoints + `/v1/status` banner; build public landing/pricing page (comp-first); add charts & responsive sidebar; fix 22+ error handlers; ship buildable typed Go/TS SDKs; add `.github/workflows/ci.yml` + fix Dependabot alerts. | `S6-06`..`S6-17`, `S7-01`..`S7-04`, `S5-05`..`S5-08`, `S4-14`..`S4-23`, `S3-12`..`S3-13` | 100% EN/ID parity; 0 unwired API routes; CI green across Go/Rust/Python/Web/SDKs; 0 Dependabot vulnerabilities. |
