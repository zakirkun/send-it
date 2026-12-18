# Developer & Integration Documentation — Send-It

**Base API URL:** `https://api.send-it.io/v1` *(local dev: `http://localhost:8080/v1`)*  
**SMTP Relay Host:** `smtp.send-it.io` (Ports `587` STARTTLS, `465` Implicit TLS, `2525` Alt STARTTLS)  
**Hosted Mailbox Protocols:** IMAP `993` (TLS), POP3 `995` (TLS), Webmail `/mail`  
**API Spec Format:** JSON over HTTPS (TLS 1.3), OpenAPI 3.1 compliant ([`docs/openapi.yaml`](./openapi.yaml) — 243 endpoints)  
**Operational & CLI Usage:** See [`docs/USAGE.md`](./USAGE.md) for installer, CLI, Console, Webmail, and Linux deployment guides.  

---

## 1. 5-Minute Quickstart

1. **Create Workspace & Verify Domain:** Add your sending domain (e.g., `mail.acme.co.id`) in the Send-It Console and publish the generated SPF, DKIM (2048-bit), DMARC, and Return-Path DNS records.
2. **Generate a Scoped API Key:** Create an API key with `emails:send` and `guard:read` scopes (`sk_live_...`). Never commit keys to Git.
3. **Run a Pre-Send Spam Check (Optional):** Test your template via `POST /v1/guard/check` to verify deliverability score and DNS alignment.
4. **Send Your First Email:**

```bash
curl -X POST https://api.send-it.io/v1/emails \
  -H "Authorization: Bearer sk_live_9f8a7b6c..." \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: otp-user-88412-20261217" \
  -d '{
    "stream": "tx-default",
    "from": "Acme Security <no-reply@mail.acme.co.id>",
    "to": ["budi@example.com"],
    "subject": "Your verification code is 492810",
    "html": "<p>Your one-time code is <strong>492810</strong>. Valid for 5 minutes.</p>",
    "text": "Your one-time code is 492810. Valid for 5 minutes.",
    "tags": { "category": "otp", "locale": "id-ID" },
    "options": {
      "zero_body_retention": true,
      "guard_mode": "balanced"
    }
  }'
```

**Response (`202 Accepted`):**
```json
{
  "id": "0194b8e2-7c41-7f12-9a21-3c88e01f9a01",
  "status": "queued",
  "stream": "tx-default",
  "guard": {
    "verdict": "pass",
    "spam_score": 0.4,
    "ai_phish_score": 0.02,
    "latency_ms": 29
  },
  "created_at": "2026-12-17T07:45:12.402Z"
}
```

---

## 2. Authentication, Scopes, Idempotency & Rate Limits

### 2.1 Bearer Authentication & API Key Scopes
Pass your API key in the `Authorization: Bearer <API_KEY>` header. Keys follow prefixed formats:
- `sk_live_...` — Production workspace key
- `sk_test_...` — Sandbox / staging key (intercepted safely without sending to external recipients)

**Available Scopes:** `emails:send`, `emails:read`, `guard:check`, `guard:manage`, `verify:run`, `domains:manage`, `campaigns:write`, `contacts:write`, `webhooks:manage`.

### 2.2 Idempotency
Supply an `Idempotency-Key` header (max 128 chars) on `POST /v1/emails` and `POST /v1/emails/batch`. Retrying the same key within **24 hours** safely returns the original `message_id` (`200 OK`) without sending duplicate OTPs or receipts.

### 2.3 Rate Limit Headers
Every response returns standard rate-limit headers powered by Redis GCRA:
```http
X-RateLimit-Limit: 100
X-RateLimit-Remaining: 97
X-RateLimit-Reset: 1797493520
X-SendIt-Trust-Tier: T3
```
If exceeded, the API returns `429 Too Many Requests` with a `Retry-After` header.

---

## 3. REST API Reference

### 3.1 Send Transactional or Broadcast Email — `POST /v1/emails`

| Field | Type | Required | Description |
| :--- | :--- | :---: | :--- |
| `stream` | `string` | No | Stream slug (defaults to `tx-default`; use `mkt-default` for promotional mail) |
| `from` | `string` | **Yes** | Verified sender address (`Name <user@domain.com>`) |
| `to` | `string[]` | **Yes** | Up to 50 recipients per single message (use `/v1/emails/batch` for bulk) |
| `cc` / `bcc` / `reply_to` | `string[]` / `string` | No | Standard RFC 5322 addressing headers |
| `subject` | `string` | **Yes*** | Email subject (*optional if `template_id` is supplied*) |
| `html` / `text` | `string` | **Yes*** | HTML and plain-text body (including both improves Guard Spam Score!) |
| `template_id` & `variables` | `string` & `object` | No | Render saved Handlebars or React Email template |
| `attachments` | `array` | No | `{ filename, content_base64, content_type, content_id? }` (max 25 MB total; scanned by ClamAV) |
| `headers` | `object` | No | Custom headers (restricted headers like `DKIM-Signature` are stripped) |
| `tags` | `object` | No | Key-value metadata returned in webhooks and searchable in ClickHouse logs |
| `scheduled_at` | `ISO-8601` | No | Schedule future delivery up to 72 hours ahead |
| `options.zero_body_retention` | `boolean` | No | If `true`, skips R2 body archival immediately after delivery (ideal for OTPs/fintech) |
| `options.guard_mode` | `string` | No | Override stream default (`strict`, `balanced`, `monitor_only` on T4) |

**Blocked by Guard Response (`422 Unprocessable Entity`):**
```json
{
  "error": {
    "code": "guard_blocked",
    "message": "Message blocked by Send-It Guard (Layer 4 AI Phishing Inspector & Layer 3 Threat Intel).",
    "message_id": "0194b8e3-9901-7d31-a014-8a11c02b1140",
    "guard": {
      "verdict": "block",
      "trigger_layer": "L4_ai_phish",
      "spam_score": 11.2,
      "ai_phish_score": 0.94,
      "ai_threat_category": "brand_impersonation",
      "triggered_symbols": [
        "PHISH_ANCHOR_MISMATCH",
        "URLHAUS_MALICIOUS_HOST",
        "AI_BANK_CREDENTIAL_LURE"
      ]
    }
  }
}
```

### 3.2 Batch Personalized Send — `POST /v1/emails/batch`
Accepts up to **1,000** message objects in `{ "messages": [ ... ] }`. Returns per-item status (`queued`, `suppressed`, `quarantined`, `blocked`) so one bad recipient never fails the entire batch.

### 3.3 Pre-Send Spam, DNS & AI Phishing Checker — `POST /v1/guard/check`
Run a full **non-sending simulation** of Send-It's 4-Layer Guard on any email payload before deploying a template or launching a campaign.

**Request:**
```json
{
  "stream_type": "broadcast",
  "from": "Promo <promo@news.acme.co.id>",
  "to": "sample@gmail.com",
  "subject": "URGENT!!! Claim your 90% FREE prize NOW",
  "html": "<a href='http://bit.ly/fake-claim'>Click here</a>",
  "check_dns": true,
  "check_rbl": true
}
```

**Response (`200 OK`):**
```json
{
  "deliverability_score": 38,
  "grade": "D",
  "predicted_verdict": "block",
  "spam_analysis": {
    "score": 8.7,
    "threshold": 8.0,
    "symbols": [
      { "name": "MISSING_TEXT_PART", "score": 1.2, "fix": "Include a plain-text version alongside HTML." },
      { "name": "URL_SHORTENER_ABUSE", "score": 2.5, "fix": "Replace bit.ly with your own verified tracking domain." },
      { "name": "SUBJ_EXCESS_CAPS_EXCL", "score": 1.8, "fix": "Reduce ALL CAPS and repeated exclamation marks." },
      { "name": "MISSING_LIST_UNSUBSCRIBE", "score": 3.2, "fix": "Add RFC 8058 List-Unsubscribe header for broadcast mail." }
    ]
  },
  "ai_phish_analysis": {
    "score": 0.62,
    "threat_category": "promotional_lure_suspicious",
    "confidence": "medium"
  },
  "dns_audit": {
    "domain": "news.acme.co.id",
    "spf": "pass",
    "dkim": "pass",
    "dmarc": "pass (p=quarantine)",
    "dmarc_aligned": true,
    "bimi": "missing",
    "mta_sts": "testing"
  },
  "rbl_audit": {
    "checked_lists": 42,
    "listed_count": 0,
    "status": "clean"
  }
}
```

### 3.4 Deep Email Verification — `POST /v1/verify` & `POST /v1/verify/bulk`
Verifies mailbox deliverability without sending an email (runs via isolated Rust verification IPs).

**Request (`POST /v1/verify`):**
```json
{
  "email": "budi.santoso@gmial.com",
  "smtp_probe": true
}
```

**Response (`200 OK`):**
```json
{
  "email": "budi.santoso@gmial.com",
  "verdict": "undeliverable",
  "risk_score": 96,
  "did_you_mean": "budi.santoso@gmail.com",
  "checks": {
    "syntax_valid": true,
    "mx_valid": false,
    "smtp_deliverable": false,
    "is_disposable": false,
    "is_role_account": false,
    "is_catch_all": false
  },
  "rfc_status_code": "5.1.2"
}
```

### 3.5 Hosted Mailboxes & Webmail API — `/v1/mailboxes/*`

Manage custom-domain Maildir++/Dovecot mailboxes, aliases, threads, drafts, and Guard-protected send/receive flows:

| Method & Endpoint | Description |
| :--- | :--- |
| `GET /v1/mailboxes` / `POST /v1/mailboxes` | List workspace mailboxes & aliases, or provision a new custom-domain mailbox with PBKDF2 app password & Maildir path |
| `GET /v1/mailboxes/{id}` / `PUT /v1/mailboxes/{id}` / `DELETE /v1/mailboxes/{id}` | Inspect IMAP/POP3/SMTP settings & folder counts, update quota/catch-all/auto-reply/signature, or delete mailbox |
| `POST /v1/mailboxes/{id}/rotate-password` | Rotate IMAP/POP3/SMTP app password (returned once) |
| `POST /v1/mailboxes/aliases` / `DELETE /v1/mailboxes/aliases/{id}` | Create or remove custom-domain email aliases |
| `GET /v1/mailboxes/linux-config` | Export Native Linux Dovecot virtual userdb & Postfix `vmailbox`/`valias` config snippets |
| `GET /v1/mailboxes/{id}/messages` / `GET /v1/mailboxes/{id}/threads/{threadId}` | Search/list Webmail messages by folder (`inbox`, `sent`, `drafts`, `archive`, `spam`, `trash`), starred, unread, or thread |
| `POST /v1/mailboxes/{id}/send` / `POST /v1/mailboxes/{id}/drafts` | Compose/reply/forward through the **Fail-Closed 4-Layer Guard + Hard Safety Floor** & MTA, or save drafts |
| `PATCH /v1/mailboxes/{id}/messages/{msgId}` / `DELETE` / `POST .../empty-folder` | Mark read/starred, move folders (blocks rescuing Hard-Floor Spam Lock messages into Inbox with `403 guard_hard_floor_locked`), or empty Trash/Spam |
| `POST /v1/mailboxes/receive` | Deliver raw RFC 5322 MIME or structured inbound mail through **Fail-Safe Guard + HTML Script Neutralization** into matching mailbox or alias |
| `GET /v1/admin/mailboxes` / `PUT /v1/admin/mailboxes/{id}` | Internal Admin platform-wide mailbox oversight, quota resizing, and emergency suspension (Step-Up MFA required) |

### 3.6 Guard Safety Guarantees (Hard Safety Floor, Fail-Closed & Fail-Safe)

Every send, receive, SMTP submission, and mailbox operation enforces invariant safety rules inside Go (`safety_floor.go` + `guard_policy.go`):
- **Unbypassable Hard Safety Floor:** Executable/APK attachments (`.apk`, `.exe`, `.bat`, `.ps1`, `.jar`, `.dll`, etc.), active HTML XSS payloads (`<script>`, `<iframe>`, `javascript:`, inline `on*=` handlers), lookalike banking/phishing URLs, AI phishing `>= 0.92`, and spam `>= 12.0` are **always blocked** — even in `monitor_only` mode or when external Guard services are degraded.
- **Fail-Closed Outbound:** REST API, Batch, Mailbox Send, and SMTP Relay refuse delivery (`503` / `451`) if the Guard Engine is unreachable.
- **Fail-Safe Inbound:** Mailbox Receive and Inbound Parse route to **Spam** (`quarantine`) if the Guard Engine is degraded, strip active scripts from stored HTML, and lock hard-floor threats in Spam (`403 guard_hard_floor_locked`).

### 3.7 Key Management, Campaigns, Suppressions, Deliverability & DSAR Endpoints

| Method & Endpoint | Description |
| :--- | :--- |
| `POST /v1/domains` / `POST /v1/domains/{id}/verify` | Register sending domain, generate 2048-bit DKIM keys (`s1`/`s2`), trigger live DNS verification |
| `GET /v1/quarantine` / `POST /v1/quarantine/{id}/adjudicate` / `.../release` | Inspect quarantined messages, run bilingual AI/LLM adjudication, and release or confirm block |
| `GET /v1/suppressions` / `POST /v1/suppressions` / `DELETE /v1/suppressions/{email}` | Query or manage tenant hard-bounce, complaint, and unsubscribe suppressions |
| `POST /v1/audiences/{id}/contacts` / `POST /v1/audiences/{id}/import` | Upsert contacts or bulk CSV hygiene import with UU PDP/GDPR `consent_status` & `consent_source` audit trail |
| `DELETE /v1/contacts/{id}/erase` | Execute UU PDP Art. 43 / GDPR Art. 17 right-to-erasure across stores (blocked `409` under active legal hold) |
| `POST /v1/campaigns` / `POST /v1/campaigns/{id}/preflight` / `.../send` | Create broadcast campaign, run mandatory Pre-Flight Guard Gate & A/B testing, and launch paced delivery |
| `GET /v1/logs` / `GET /v1/messages/{id}` / `POST /v1/messages/{id}/resend` | Inspect message activity timelines (respecting Zero-Body-Retention) and 1-click resend |
| `GET /v1/deliverability/reputation` / `GET /v1/deliverability/coach` | Query rolling bounce/complaint compliance, RBL/DMARC RUA telemetry, and bilingual 0–100 Health Coach |
| `GET /v1/enterprise/audit-logs/export` / `GET /v1/developer/mcp-manifest` | Export SHA-256 hash-chained audit logs (`csv`/`ndjson`/`cef`) and fetch AI-agent MCP tool definitions |

---

## 4. SMTP Relay Integration Guide

Drop-in replacement for any app, framework, or legacy service using SMTP.

| Parameter | Value |
| :--- | :--- |
| **Host** | `smtp.send-it.io` |
| **Ports** | `587` (STARTTLS — Recommended), `465` (Implicit TLS), `2525` (STARTTLS Cloud Fallback) |
| **TLS Requirement** | Mandatory TLS 1.2+ / TLS 1.3 (plaintext connections rejected) |
| **Username** | `sendit` (or your Workspace SMTP Key ID) |
| **Password** | Your scoped SMTP API Key (`sk_live_...`) |

### Custom SMTP Control Headers
Control Send-It streams, tags, and Guard options over standard SMTP via headers (automatically stripped before reaching the recipient):
- `X-SendIt-Stream: tx-default` (or `mkt-default`)
- `X-SendIt-Tags: {"env":"prod","type":"invoice"}`
- `X-SendIt-Guard-Mode: balanced`
- `X-SendIt-Zero-Retention: true`

### Laravel `.env` Example
```dotenv
MAIL_MAILER=smtp
MAIL_HOST=smtp.send-it.io
MAIL_PORT=587
MAIL_USERNAME=sendit
MAIL_PASSWORD=sk_live_your_smtp_key_here
MAIL_ENCRYPTION=tls
MAIL_FROM_ADDRESS="no-reply@mail.acme.co.id"
MAIL_FROM_NAME="Acme Indonesia"
```

---

## 5. Official SDK Snippets

### TypeScript / Node.js (`sdks/typescript` — `@send-it/sdk`, Edge & Node 20+)
```typescript
import { SendIt, verifySendItWebhook } from "@send-it/sdk";

const sendit = new SendIt(process.env.SENDIT_API_KEY!, {
  baseUrl: process.env.SENDIT_BASE_URL ?? "https://api.send-it.io",
});

const res = await sendit.emails.send(
  {
    stream: "tx-default",
    from: "Acme <no-reply@mail.acme.co.id>",
    to: ["budi@example.com"],
    subject: "Payment Confirmed — Rp 749,000",
    html: "<p>Thank you! Your invoice #INV-2026-0091 is paid.</p>",
    options: { zero_body_retention: false, guard_mode: "balanced" },
  },
  { idempotencyKey: "inv-2026-0091" }
);
console.log(res.id, res.guard?.spam_score);

// Edge-safe Web Crypto webhook verification (Node 20+, Cloudflare Workers, Deno, Bun)
const valid = await verifySendItWebhook(rawBody, timestampHeader, signatureHeader, webhookSecret);
```

### Go (`sdks/go` — `github.com/send-it/sendit-go`)
```go
client := sendit.NewClient(
    os.Getenv("SENDIT_API_KEY"),
    sendit.WithBaseURL("https://api.send-it.io"),
)

resp, err := client.SendEmail(ctx, &sendit.SendEmailRequest{
    Stream:  "tx-default",
    From:    "Acme <no-reply@mail.acme.co.id>",
    To:      []string{"budi@example.com"},
    Subject: "Your OTP Code: 492810",
    Text:    "Your verification code is 492810.",
    Options: &sendit.SendOptions{ZeroBodyRetention: true},
}, "otp-88412")
if err != nil {
    log.Fatal(err)
}
fmt.Println(resp.ID, resp.Status)

// Constant-time HMAC-SHA256 webhook check
ok := sendit.VerifyWebhookSignature(rawBody, tsHeader, sigHeader, webhookSecret)
```

### Python (REST API via `httpx`)
```python
import os, httpx

resp = httpx.post(
    f"{os.environ.get('SENDIT_BASE_URL', 'https://api.send-it.io')}/v1/guard/check",
    headers={"Authorization": f"Bearer {os.environ['SENDIT_API_KEY']}"},
    json={
        "stream_type": "broadcast",
        "from": "promo@news.acme.co.id",
        "subject": "Flash Sale 50% Off Today",
        "html": "<p>Shop our verified catalog at <a href='https://acme.co.id/sale'>acme.co.id</a></p>",
        "check_dns": True,
    },
    timeout=10.0,
)
check = resp.json()
print(f"Deliverability Grade: {check['grade']} ({check['deliverability_score']}/100)")
```

---

## 6. Domain Authentication & DNS Setup Reference

To meet **Google, Yahoo, and Microsoft bulk sender mandates**, publish these 5 records per sending domain (`yourdomain.com`):

| Record Type | Host / Name | Target / Value | Purpose |
| :--- | :--- | :--- | :--- |
| **TXT** | `s1._domainkey.yourdomain.com` | `v=DKIM1; k=rsa; p=MIIBIjANBgkqhkiG9w0B...` *(2048-bit)* | Primary DKIM cryptographic signature |
| **TXT** | `s2._domainkey.yourdomain.com` | `v=DKIM1; k=rsa; p=MIIBIjANBgkqhkiG9w0B...` *(2048-bit)* | Secondary DKIM key for zero-downtime rotation |
| **CNAME** | `bounces.yourdomain.com` | `return.send-it.io` | Custom aligned Return-Path (SPF + Bounce collection) |
| **TXT** | `_dmarc.yourdomain.com` | `v=DMARC1; p=quarantine; rua=mailto:dmarc-abc@rua.send-it.io; adkim=r; aspf=r;` | DMARC alignment policy + Send-It RUA dashboard feed |
| **CNAME** | `track.yourdomain.com` | `trk.send-it.io` | Branded HTTPS open/click tracking & unsubscribe domain |

*(Recommended Best Practice: Use a dedicated subdomain for marketing broadcasts—e.g., `mail.yourdomain.com` for Transactional OTPs and `news.yourdomain.com` for Marketing—so campaign engagement never impacts OTP domain reputation.)*

---

## 7. Webhooks & Cryptographic Signature Verification

### 7.1 Supported Webhook Events
| Category | Event Types |
| :--- | :--- |
| **Delivery Lifecycle** | `email.accepted`, `email.sent`, `email.delivered`, `email.deferred`, `email.hard_bounced`, `email.soft_bounced` |
| **Recipient Engagement** | `email.opened`, `email.clicked`, `email.complained`, `email.unsubscribed` |
| **Send-It Guard & Security** | `guard.blocked`, `guard.quarantined`, `guard.quarantine_released`, `guard.circuit_breaker_triggered`, `guard.rbl_alert` |

### 7.2 Delivery & Retry Policy
- Expected receiver response: HTTP `2xx` within **5 seconds**.
- Failed deliveries retry with exponential backoff over **24 hours** (10 attempts: `30s, 1m, 5m, 15m, 30m, 1h, 2h, 4h, 6h, 10h`), then move to the Dead-Letter Queue (replayable in Console).

### 7.3 Verifying Webhook Signatures (HMAC-SHA256)
Every webhook includes `X-SendIt-Timestamp` (Unix seconds) and `X-SendIt-Signature` (`v1=<hex_hmac>`). Reject timestamps older than **5 minutes** to prevent replay attacks.

```typescript
import crypto from 'crypto';

export function verifySendItWebhook(rawBody: string, timestamp: string, signatureHeader: string, secret: string): boolean {
  const ageSec = Math.abs(Math.floor(Date.now() / 1000) - Number(timestamp));
  if (ageSec > 300) return false; // Replay protection (5 min window)

  const signedPayload = `${timestamp}.${rawBody}`;
  const expected = 'v1=' + crypto.createHmac('sha256', secret).update(signedPayload).digest('hex');

  const sigBuf = Buffer.from(signatureHeader);
  const expBuf = Buffer.from(expected);
  return sigBuf.length === expBuf.length && crypto.timingSafeEqual(sigBuf, expBuf);
}
```

---

## 8. Error Codes & RFC 3463 Bounce Classification Reference

### 8.1 API HTTP Error Codes
| HTTP Status | Error Code | Meaning & Resolution |
| :---: | :--- | :--- |
| `400` | `invalid_payload` | Malformed JSON, missing `from`/`to`, or attachment > 25 MB |
| `401` | `unauthorized` | Invalid, expired, or revoked API key |
| `403` | `domain_not_verified` / `insufficient_scope` | Sending domain lacks verified DKIM/SPF or API key missing scope |
| `422` | `guard_blocked` | Blocked by Send-It Guard (check `guard.triggered_symbols` for fix) |
| `422` | `workspace_frozen` | Workspace auto-frozen due to repeated phishing blocks or >0.3% complaint rate |
| `429` | `rate_limit_exceeded` / `quota_exceeded` | Velocity cap or plan quota reached; honor `Retry-After` or upgrade plan |

### 8.2 Normalized RFC 3463 SMTP Bounce Reference
| RFC 3463 Code | Bounce Type | Send-It Category | Automated Action |
| :--- | :--- | :--- | :--- |
| `5.1.1` / `5.1.2` | **Hard Bounce** | `invalid_mailbox` / `bad_domain` | Permanently added to tenant Suppression List |
| `5.2.1` | **Hard Bounce** | `mailbox_disabled` | Permanently added to tenant Suppression List |
| `5.7.26` | **Policy Bounce** | `dmarc_auth_fail` (Gmail/Yahoo) | Alert tenant DNS dashboard (not added to recipient suppression!) |
| `4.2.2` | **Soft Bounce** | `mailbox_full` | Retry up to 48h via KumoMTA exponential backoff |
| `4.7.0` / `4.7.28` | **Deferral** | `isp_rate_limit` | KumoMTA TSA reduces concurrency & spills to healthy IP/SES failover |
