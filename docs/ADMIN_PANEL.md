# Internal / Admin Panel Architecture, Dynamic RBAC, Menus & Security — Send-It

**Scope:** Internal Operations, Trust & Safety, Deliverability Fleet, Dynamic RBAC, Server-Driven Menus (SDUI), and Zero-Trust Admin Security  
**Route:** `/admin` (separated auth boundary from customer workspace API keys)  
**Compliance Alignment:** ISO 27001, SOC 2 Type II, Indonesia UU PDP (Law No. 27/2022), GDPR  

---

## 1. Why an ESP Internal Admin Panel Needs Zero-Trust Governance

An Email Service Provider (ESP) internal admin panel holds the keys to **shared IP reputation**, **customer DKIM keys**, **quarantined PII**, and **billing ledgers**. Compromised internal credentials or over-privileged support staff are among the highest-severity risks in email SaaS.

Send-It's Internal Admin Panel is engineered around **4 non-negotiable pillars**:
1. **Strict Auth Separation:** Internal staff authenticate with dedicated Admin Accounts (`PBKDF2-HMAC-SHA256` 100k iterations + **RFC 6238 TOTP MFA** + server-side revocable HMAC-signed sessions) — never sharing customer API keys.
2. **Real Dynamic RBAC with Explicit Deny Overrides:** Roles and permissions are managed dynamically at runtime with AWS IAM / Casbin semantics: **`Explicit Deny > Explicit Allow > Default Deny`**.
3. **Server-Driven Menu Architecture (SDUI):** The frontend sidebar contains **zero hardcoded permission maps**. Every login or role update fetches `GET /v1/admin/me/navigation`, which compiles the exact menu tree, group hierarchy, live badges, and Step-Up MFA indicators authorized for that admin.
4. **Step-Up MFA & Tamper-Evident Dual Auditing:** Destructive or high-impact actions (RBAC mutations, menu edits, domain suspension, session revocation, JIT tenant impersonation) require a fresh MFA proof (`<= 15 minutes`, otherwise API responds `403` + `X-Auth-Required-Action: STEP_UP_MFA`) and append cryptographically chained **SHA-256 Audit Logs**.

---

## 2. Complete Internal Admin Feature Matrix (18 Dedicated Multi-Page Modules)

Every module has its own dedicated Next.js App Router page under `/admin/*` (plus dynamic `/admin/[...slug]` fallback for runtime SDUI custom menus) and shares one persistent Zero-Trust `AdminShell`:

| Group | Route & Module | Key Capabilities | Required Permission(s) | Step-Up MFA? |
| :--- | :--- | :--- | :--- | :---: |
| **Overview** | **`/admin` — Executive Ops Command** | Platform health, live pending domains, quarantine depth, active admin sessions, SHA-256 audit chain status | `admin:overview:read` | No |
| **SRE & Safety** | **`/admin/killswitches` — Emergency Kill Switches & Quotas** | Sub-second broadcast pause, global AWS SES failover, target-MX pause, scoped feature flags & ticket-bound quota overrides | `admin:killswitches:read`, `admin:killswitches:manage` | **Yes (Toggle)** |
| **Governance** | **`/admin/approvals` — Four-Eyes Maker-Checker** | Pending dual-control approval queue for high-impact mutations (kill switches, RBAC elevation, delists) with Maker != Checker enforcement | `admin:approvals:read`, `admin:approvals:decide` | **Yes (Approve)** |
| **Trust & Safety** | **`/admin/kyc` — Tenant KYC & Brand Lookalike Queue** | Automated signup fraud scoring, Indonesian NIB/NPWP & global KYB vetting, Levenshtein/homoglyph brand impersonation check | `admin:kyc:read`, `admin:kyc:manage` | Reject/Ban |
| **Trust & Safety** | **`/admin/domains` — Domain Onboarding Queue** | Cross-workspace customer domains, live SPF/DKIM/DMARC/MX checklist, staging DNS override, pool assignment, `T0->T1` promotion, reject, emergency suspend | `admin:domains:read`, `admin:domains:approve`, `admin:domains:suspend` | Suspend / Override |
| **Trust & Safety** | **`/admin/abuse` — Abuse Desk & Quarantine** | Global quarantine review, Python AI/LLM bilingual adjudication, workspace circuit-breaker freeze/unfreeze (`AdminFrozen`), global suppression sync | `admin:guard:read`, `admin:guard:adjudicate`, `admin:guard:unfreeze` | Freeze / Unfreeze |
| **Trust & Safety** | **`/admin/guard-studio` — Guard Policy Studio & Suppressions** | Live spam/AI phishing threshold tuning, custom shadow/enforce regex/keyword rules (backed by unbypassable Hard Safety Floor), global suppression lookup & audited delist | `admin:guard:read`, `admin:guard:manage` | **Yes (Enforce / Delist)** |
| **Mailboxes** | **`/admin/mailboxes` — Hosted Mailbox Oversight** | Platform-wide custom-domain mailbox inventory, Maildir++ quota usage, spam/quarantine counts, emergency mailbox suspend/reactivate & quota resize | `admin:mailboxes:read`, `admin:mailboxes:manage` | **Yes (Suspend / Quota)** |
| **Operations** | **`/admin/tenants` — Tenants & JIT Impersonation** | Search workspaces, inspect Trust Score (`T0–T4`), adjust tiers, launch time-boxed (15m TTL) ticket-justified Tenant Impersonation | `admin:tenants:read`, `admin:tenants:write`, `admin:tenants:impersonate` | **Yes (Impersonate)** |
| **Operations** | **`/admin/trace` — Global Message Trace & Webhook DLQ** | End-to-end message timeline search (`Ingest -> Guard -> DKIM -> MTA`), webhook endpoint toggle & DLQ bulk replay | `admin:trace:read`, `admin:webhooks:manage` | No |
| **Infrastructure** | **`/admin/mta` — MTA Fleet, IP Pools & RBL Radar** | Shared/dedicated IPv4 fleet, 30-day warmup schedules, instant drain to AWS SES, live DNSBL/RBL scanner, Postmaster/SNDS feeds, KumoMTA Lua config export | `admin:mta:read`, `admin:mta:manage` | Drain / Blacklist |
| **Infrastructure** | **`/admin/queues` — KumoMTA Live Queues & Shaping** | Live queue inspection by destination ISP/tenant, suspend/resume/flush/drop queue actions, and dynamic Lua traffic-shaping controls | `admin:mta:read`, `admin:mta:manage` | **Yes (Drop / Shape)** |
| **Finance** | **`/admin/billing` — Billing, Revenue & e-Faktur** | Workspace plans (IDR/USD), overage inspection, Midtrans/Xendit/Stripe status, Indonesia Coretax e-Faktur (PMK 131/2024 11% PPN) | `admin:billing:read`, `admin:billing:manage` | Plan Override |
| **Compliance** | **`/admin/privacy` — UU PDP Breach, DSAR & Legal Holds** | 3×24h UU PDP breach SLA tracker, cascading DSAR erasure fulfillment, PSE Komdigi legal holds (blocking DSAR deletion), platform status incidents | `admin:privacy:read`, `admin:privacy:manage` | **Yes (Legal Hold / DSAR)** |
| **Governance** | **`/admin/rbac` — Dynamic RBAC Matrix** | Create/edit/delete custom roles, toggle granular permissions live, manage Admin Users, assign multiple roles & Explicit Deny overrides | `admin:rbac:read`, `admin:rbac:manage` | **Yes (Manage)** |
| **Governance** | **`/admin/menus` — Dynamic Menu Manager** | Create/edit/reorder/toggle server-driven navigation items, bind `required_permission` & `step_up_mfa` metadata without redeploying frontend | `admin:rbac:read`, `admin:rbac:manage` | **Yes (Manage)** |
| **Security** | **`/admin/security` — Admin Security, Sessions & Passkeys** | View all active admin sessions (IP, UA, MFA freshness), 1-click force-revoke, enroll/rotate TOTP MFA, Passkey registry, Global Admin IP CIDR Allowlist | `admin:security:read`, `admin:security:manage` | **Yes (Manage)** |
| **Security** | **`/admin/audit` — Compliance Audit Chain** | Inspect immutable SHA-256 hash-chained platform & impersonation logs, run 1-click cryptographic chain verification | `admin:audit:read`, `admin:audit:verify` | No |

---

## 3. Real Dynamic RBAC Evaluation Model

```mermaid
flowchart TD
    REQ(["Admin API Request / Navigation Fetch"]) --> AUTH{"1. Valid Signed Session\n& Not Revoked/Expired?"}
    AUTH -->|"No"| E401["401 Unauthorized"]
    AUTH -->|"Yes"| IP{"2. Source IP Matches\nAdmin Global CIDR Allowlist?"}
    IP -->|"No"| E403_IP["403 admin_ip_blocked"]
    IP -->|"Yes"| RESOLVE["3. Aggregate Permissions from All Assigned Roles\n+ Explicit Deny Overrides"]
    RESOLVE --> DENY{"4. Required Permission in\nUser Explicit Deny Set?"}
    DENY -->|"Yes (Deny Always Wins)"| E403_RBAC["403 rbac_permission_denied"]
    DENY -->|"No"| ALLOW{"5. Required Permission in\nAllowed Set (or Wildcard *)?"}
    ALLOW -->|"No"| E403_RBAC
    ALLOW -->|"Yes"| STEP{"6. Action Requires\nFresh Step-Up MFA (<=15m)?"}
    STEP -->|"Yes & MFA Stale"| E403_MFA["403 step_up_mfa_required\nHeader: X-Auth-Required-Action: STEP_UP_MFA"]
    STEP -->|"No or Fresh MFA"| OK["200 Execute Action\n+ Append SHA-256 Audit Log"]
```

### Seeded System Roles (Customizable & Extensible at Runtime)
| Role Slug | System Protected? | Effective Permissions | Intended Staff |
| :--- | :---: | :--- | :--- |
| `super_admin` | Yes | `*` (All permissions) | CTO / Principal SRE / Founder |
| `trust_safety_lead` | Yes | `admin:overview:read`, `admin:domains:*`, `admin:guard:*`, `admin:tenants:read`, `admin:tenants:impersonate`, `admin:audit:read` | Trust & Safety / Abuse Desk |
| `deliverability_ops` | Yes | `admin:overview:read`, `admin:mta:*`, `admin:domains:read`, `admin:audit:read` | Deliverability & KumoMTA Engineers |
| `billing_finance` | Yes | `admin:overview:read`, `admin:billing:*`, `admin:tenants:read`, `admin:audit:read` | Finance / Tax / Coretax PKP Ops |
| `support_readonly` | Yes | `admin:overview:read`, `admin:tenants:read`, `admin:domains:read`, `admin:guard:read`, `admin:audit:read` | L1 Customer Support |

---

## 4. Server-Driven Dynamic Menu Schema

Menus are persisted as structured records and compiled per admin by `GET /v1/admin/me/navigation`:
- **Database / Record Fields:** `id`, `parent_id`, `key`, `label`, `group_label`, `icon`, `route`, `sort_order`, `required_permission`, `step_up_mfa`, `enabled`.
- **Filtering Rule:** A menu item is included ONLY IF `item.enabled == true` AND `rbac.HasPermission(admin, item.required_permission) == true`.
- **Zero Drift Guarantee:** Because both the sidebar compiler AND the HTTP API middleware evaluate the exact same `rbac.Engine.Check(adminUser, permission)` function, hiding a menu and denying its underlying API endpoint can never drift out of sync.

---

## 5. Threat Model & Defense-in-Depth Security Controls

| Threat Vector | Concrete Mitigation Implemented in Send-It |
| :--- | :--- |
| **Credential Stuffing / Brute Force on `/admin`** | `PBKDF2-HMAC-SHA256` (100,000 iterations, random 16-byte salt) + automatic **15-minute lockout after 5 consecutive failed logins** + constant-time comparisons (`crypto/subtle`). |
| **Stolen Admin Password / Phishing** | **RFC 6238 TOTP 6-digit MFA** (30s window, ±1 skew) + mandatory **Step-Up MFA** (`<= 15m` freshness) for RBAC changes, domain suspends, IP allowlist edits, and tenant impersonation. |
| **Compromised Session Token / Laptop Theft** | Tokens are HMAC-SHA256 signed AND backed by a **server-side revocable session registry** — Security Admins can kill any active session immediately (`DELETE /v1/admin/security/sessions/{id}`). |
| **Privilege Escalation / Insider Tampering** | Explicit Deny overrides beat role grants (`Deny > Allow`); `super_admin` cannot accidentally lock out all RBAC managers; every mutation writes to the **SHA-256 hash-chained Audit Log**. |
| **Abuse of Tenant Impersonation ("Ghosting")** | Requires `admin:tenants:impersonate` + fresh Step-Up MFA + mandatory `ticket_ref` & `reason`; issues strictly **15-minute TTL** scoped token; dual-logged in both platform and tenant audit chains. |
| **Unauthorized Network Access** | Global **Admin IP CIDR Allowlist** evaluated on every admin request (`PUT /v1/admin/security/policy`), compatible with corporate VPN / Tailscale / Zero-Trust bastion IPs. |
