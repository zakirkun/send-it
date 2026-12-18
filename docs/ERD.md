# Entity-Relationship Diagram (ERD) & Data Architecture — Send-It

**OLTP Database:** PostgreSQL 17 (UUIDv7 primary keys for time-ordered B-Tree locality)  
**OLAP Analytics Store:** ClickHouse (`ReplicatedMergeTree` + Materialized Views + R2 Cold Tiering)  
**Hot State Cache:** Valkey / Redis 8 Cluster  
**Object Storage:** Cloudflare R2 / AWS S3 (Envelope-Encrypted MIME Bodies & Attachments)  

---

## 1. Domain ERD 1 — Multi-Tenancy, IAM, Domains & Hybrid MTA Pools

```mermaid
erDiagram
    organizations ||--o{ workspaces : "owns"
    organizations ||--o{ billing_subscriptions : "subscribes"
    users ||--o{ workspace_members : "belongs_to"
    workspaces ||--o{ workspace_members : "has"
    workspaces ||--o{ api_keys : "issues"
    workspaces ||--o{ sending_domains : "verifies"
    workspaces ||--o{ message_streams : "configures"
    sending_domains ||--o{ dkim_keys : "signs_with"
    ip_pools ||--o{ ip_addresses : "contains"
    ip_pools ||--o{ message_streams : "routes_for"
    ip_addresses ||--o| ip_warmup_schedules : "warms_via"

    organizations {
        uuid id PK
        string name
        string slug UK
        string country_code "ID, SG, US, etc."
        string tax_id "NPWP / VAT ID"
        string kyb_status "unverified|pending|verified|rejected"
        timestamptz created_at
    }

    workspaces {
        uuid id PK
        uuid organization_id FK
        string name
        string env "production|staging|client"
        string data_region "ap-southeast-1|ap-southeast-3|eu-central-1"
        string status "active|throttled|suspended"
        timestamptz created_at
    }

    users {
        uuid id PK
        string email UK
        string password_hash
        string full_name
        boolean mfa_enabled
        timestamptz email_verified_at
        timestamptz created_at
    }

    workspace_members {
        uuid id PK
        uuid workspace_id FK
        uuid user_id FK
        string role "owner|admin|developer|marketer|security|billing|readonly"
        timestamptz invited_at
    }

    api_keys {
        uuid id PK
        uuid workspace_id FK
        uuid stream_id FK "nullable — scoped to stream"
        string name
        string key_prefix "sk_live_xxxx"
        string key_hash UK "SHA-256 salted"
        string key_type "api|smtp"
        text_array scopes "emails:send, guard:read, etc."
        cidr_array ip_allowlist
        timestamptz last_used_at
        timestamptz expires_at
        timestamptz revoked_at
    }

    sending_domains {
        uuid id PK
        uuid workspace_id FK
        string domain_name
        string return_path_domain "bounces.domain.com"
        string tracking_domain "track.domain.com"
        string spf_status "pending|verified|failed"
        string dkim_status "pending|verified|failed"
        string dmarc_status "missing|none|quarantine|reject"
        string bimi_status "missing|verified"
        string mta_sts_status "missing|testing|enforce"
        boolean is_verified
        timestamptz last_dns_check_at
    }

    dkim_keys {
        uuid id PK
        uuid domain_id FK
        string selector "s1, s2"
        string algorithm "rsa-2048|ed25519"
        text public_key_dns
        string vault_secret_path "secret/dkim/..."
        boolean is_active
        timestamptz rotated_at
    }

    message_streams {
        uuid id PK
        uuid workspace_id FK
        string slug "tx-default|mkt-default"
        string stream_type "transactional|broadcast"
        uuid primary_ip_pool_id FK
        uuid fallback_ip_pool_id FK "AWS SES failover pool"
        boolean zero_body_retention "true for sensitive OTPs"
        boolean track_opens
        boolean track_clicks
        timestamptz created_at
    }

    ip_pools {
        uuid id PK
        string name UK "pool_tx_shared_warm, pool_probation_ses"
        string pool_type "shared_tx|shared_mkt|dedicated|probation_ses|failover_ses"
        string delivery_backend "kumomta|aws_ses"
        uuid dedicated_workspace_id FK "nullable"
        string region "ap-southeast-1|us-east-1|eu-central-1"
        boolean is_active
    }

    ip_addresses {
        uuid id PK
        uuid ip_pool_id FK
        inet ip_address UK
        string ptr_hostname "mta01.send-it.io"
        string status "cold|warming|warm|draining|blacklisted"
        int reputation_score "0-100"
        string snds_color "green|yellow|red"
        timestamptz last_rbl_check_at
    }

    ip_warmup_schedules {
        uuid id PK
        uuid ip_address_id FK
        int current_day "1..45"
        int daily_cap_total
        jsonb isp_daily_caps "gmail, microsoft, yahoo, other"
        int sent_today
        boolean auto_overflow_enabled
        string status "active|paused|completed"
        timestamptz updated_at
    }
```

---

## 2. Domain ERD 2 — Send-It Guard, Anti-Fraud, Hygiene & Quarantine

```mermaid
erDiagram
    workspaces ||--|| tenant_trust_profiles : "scored_by"
    tenant_trust_profiles ||--o{ trust_score_events : "logs"
    workspaces ||--o{ guard_policies : "defines"
    workspaces ||--o{ quarantine_queue : "holds"
    workspaces ||--o{ suppression_entries : "suppresses"
    workspaces ||--o{ email_verifications : "verifies"
    ip_addresses ||--o{ rbl_check_results : "monitored_by"

    tenant_trust_profiles {
        uuid id PK
        uuid workspace_id FK
        int trust_score "0..100"
        string trust_tier "T0|T1|T2|T3|T4"
        int hourly_send_cap
        int daily_send_cap
        numeric rolling_7d_bounce_rate
        numeric rolling_7d_complaint_rate
        int guard_blocks_24h
        boolean auto_frozen
        string freeze_reason
        timestamptz tier_promoted_at
        timestamptz updated_at
    }

    trust_score_events {
        uuid id PK
        uuid workspace_id FK
        int score_delta "-15, +5, etc."
        int score_after
        string reason_code "phishing_block|complaint_spike|kyb_verified|clean_week"
        jsonb evidence
        timestamptz created_at
    }

    guard_policies {
        uuid id PK
        uuid workspace_id FK
        uuid stream_id FK "nullable = workspace default"
        string guard_mode "strict|balanced|monitor_only"
        numeric spam_block_threshold "default 8.0"
        numeric spam_quarantine_threshold "default 5.5"
        numeric ai_phish_block_threshold "default 0.80"
        numeric ai_phish_quarantine_threshold "default 0.55"
        boolean block_disposable_recipients
        boolean block_role_recipients
        boolean require_dmarc_alignment
        jsonb whitelisted_template_ids
        timestamptz updated_at
    }

    quarantine_queue {
        uuid id PK
        uuid workspace_id FK
        uuid message_id FK
        string trigger_layer "L1_velocity|L2_hygiene|L3_rspamd|L4_ai_phish"
        numeric spam_score
        numeric ai_phish_score
        string ai_threat_category "credential_harvesting|brand_impersonation|bec|malware_lure"
        jsonb triggered_symbols
        text llm_adjudication_summary
        string llm_recommendation "release|block|escalate"
        string status "pending_review|released|blocked|expired"
        uuid reviewed_by_user_id FK "nullable"
        timestamptz created_at
        timestamptz resolved_at
    }

    suppression_entries {
        uuid id PK
        uuid workspace_id FK "nullable = global platform suppression"
        string email_hash "SHA-256 normalized lowercase"
        string email_address
        string stream_type "all|transactional|broadcast"
        string reason "hard_bounce|spam_complaint|unsubscribe|manual|spam_trap"
        string rfc_status_code "5.1.1, 5.2.1, etc."
        uuid source_message_id
        timestamptz created_at
    }

    email_verifications {
        uuid id PK
        uuid workspace_id FK
        uuid batch_job_id "nullable"
        string email_address
        string verdict "deliverable|risky|undeliverable|unknown"
        int risk_score "0..100"
        boolean syntax_valid
        boolean mx_valid
        boolean smtp_deliverable
        boolean is_disposable
        boolean is_role_account
        boolean is_catch_all
        string did_you_mean "gmail.com"
        timestamptz checked_at
        timestamptz expires_at
    }

    threat_intel_indicators {
        uuid id PK
        string indicator_type "url|domain|sha256_attachment|sender_ip"
        string indicator_value UK
        string source "urlhaus|phishtank|openphish|spamhaus_dbl|internal"
        string threat_type "phishing|malware|spam|scam"
        int confidence "0..100"
        boolean is_active
        timestamptz first_seen_at
        timestamptz last_seen_at
    }

    rbl_check_results {
        uuid id PK
        uuid ip_address_id FK
        string rbl_provider "zen.spamhaus.org|b.barracudacentral.org|bl.spamcop.net"
        boolean is_listed
        string return_code "127.0.0.2"
        text delisting_notes
        timestamptz checked_at
    }
```

---

## 3. Domain ERD 3 — Messaging, Audiences, Campaigns, Webhooks & Billing

```mermaid
erDiagram
    workspaces ||--o{ templates : "owns"
    templates ||--o{ template_versions : "versions"
    workspaces ||--o{ audiences : "manages"
    audiences ||--o{ contacts : "contains"
    contacts ||--o{ contact_consent_logs : "audits_uupdp_gdpr"
    audiences ||--o{ segments : "filters"
    workspaces ||--o{ campaigns : "sends"
    campaigns ||--o{ campaign_variants : "ab_tests"
    workspaces ||--o{ messages : "dispatches"
    workspaces ||--o{ webhook_endpoints : "receives_events"
    organizations ||--o{ billing_subscriptions : "pays"
    billing_subscriptions ||--o{ billing_invoices : "bills"
    workspaces ||--o{ usage_meters : "tracks"

    templates {
        uuid id PK
        uuid workspace_id FK
        string name
        string slug
        string engine "handlebars|react_email|drag_drop"
        uuid active_version_id
        timestamptz created_at
    }

    template_versions {
        uuid id PK
        uuid template_id FK
        int version_number
        string subject_template
        text html_body
        text text_body
        jsonb react_email_ast
        numeric last_guard_spam_score
        timestamptz created_at
    }

    audiences {
        uuid id PK
        uuid workspace_id FK
        string name
        string default_from_email
        string physical_address "CAN-SPAM / UU PDP footer"
        boolean double_opt_in_enabled
        int active_contact_count
        timestamptz created_at
    }

    contacts {
        uuid id PK
        uuid workspace_id FK
        uuid audience_id FK
        string email
        string first_name
        string last_name
        string locale "id-ID|en-US"
        string consent_status "subscribed|unsubscribed|pending|bounced|complained"
        string consent_basis "explicit_opt_in|contractual|legitimate_interest"
        jsonb attributes "custom typed fields"
        timestamptz subscribed_at
        timestamptz unsubscribed_at
        timestamptz erased_at "UU PDP / GDPR soft-erasure marker"
    }

    contact_consent_logs {
        uuid id PK
        uuid workspace_id FK
        uuid contact_id FK
        string action "opt_in|double_opt_in_confirm|opt_out|dsar_erase"
        string source "signup_form|api|rfc8058_one_click|csv_import"
        inet actor_ip
        text user_agent
        text consent_text_snapshot
        timestamptz recorded_at
    }

    segments {
        uuid id PK
        uuid workspace_id FK
        uuid audience_id FK
        string name
        jsonb filter_ast "structured query rules"
        int estimated_count
        timestamptz updated_at
    }

    campaigns {
        uuid id PK
        uuid workspace_id FK
        uuid stream_id FK
        uuid audience_id FK
        uuid segment_id FK "nullable"
        string name
        string status "draft|preflight_failed|scheduled|sending|paused|completed|aborted"
        int throttle_per_minute
        boolean ab_test_enabled
        numeric preflight_spam_score
        int total_recipients
        timestamptz scheduled_at
        timestamptz started_at
        timestamptz completed_at
    }

    campaign_variants {
        uuid id PK
        uuid campaign_id FK
        string variant_label "A|B"
        string subject
        string from_name
        uuid template_version_id FK
        int split_percentage
        boolean is_winner
    }

    messages {
        uuid id PK "UUIDv7"
        uuid workspace_id FK
        uuid stream_id FK
        uuid campaign_id FK "nullable"
        uuid domain_id FK
        string idempotency_key "unique per workspace 24h"
        string from_address
        string to_address
        string subject
        string r2_mime_key "nullable if zero_body_retention"
        string guard_verdict "pass|quarantine|block|suppressed"
        numeric guard_spam_score
        numeric guard_ai_phish_score
        string delivery_backend "kumomta|aws_ses"
        inet egress_ip
        string current_status "accepted|quarantined|queued|sent|delivered|deferred|bounced|blocked"
        jsonb tags
        timestamptz scheduled_at
        timestamptz created_at
    }

    webhook_endpoints {
        uuid id PK
        uuid workspace_id FK
        string url
        string signing_secret_vault_path
        text_array subscribed_events
        boolean is_active
        int consecutive_failures
        timestamptz created_at
    }

    billing_subscriptions {
        uuid id PK
        uuid organization_id FK
        string plan_code "free|starter|growth|scale|enterprise"
        string currency "IDR|USD"
        string gateway "midtrans|xendit|stripe"
        string external_subscription_id
        string billing_interval "monthly|annual"
        string status "active|past_due|grace_period|canceled"
        timestamptz current_period_start
        timestamptz current_period_end
    }

    billing_invoices {
        uuid id PK
        uuid organization_id FK
        uuid subscription_id FK
        string invoice_number UK
        string currency "IDR|USD"
        bigint subtotal_minor "cents or rupiah"
        bigint tax_minor "11% effective PPN or Stripe Tax"
        bigint total_minor
        string payment_method "bca_va|qris|gopay|card|ach"
        string gateway_ref
        string efaktur_number "Indonesia tax invoice ref"
        string status "draft|open|paid|void|uncollectible"
        timestamptz due_at
        timestamptz paid_at
    }

    usage_meters {
        uuid id PK
        uuid workspace_id FK
        date period_month "YYYY-MM-01"
        bigint tx_emails_sent
        bigint mkt_emails_sent
        bigint guard_checks_run
        bigint verifications_run
        bigint overage_emails
        timestamptz updated_at
    }
```

---

## 4. Core PostgreSQL 17 Schema Specifications & Indexing Rules

### 4.1 Multi-Tenancy & Partitioning Guidelines
- **UUIDv7 Primary Keys:** Every table uses time-sortable UUIDv7 (`gen_uuid_v7()`), eliminating B-tree index fragmentation on high-insert tables (`messages`, `contact_consent_logs`).
- **Tenant Isolation:** Every tenant-owned table includes `workspace_id UUID NOT NULL` as the **leading column** of composite indexes (`(workspace_id, ...)`), ensuring fast index scans and enabling optional PostgreSQL Row-Level Security (RLS) defense-in-depth.
- **Hot Table Partitioning:** The OLTP `messages` table is declaratively range-partitioned by `created_at` (weekly partitions) and automatically pruned/archived after plan retention (7–90 days), keeping the active OLTP working set compact in RAM while **ClickHouse** serves long-term analytical queries.

### 4.2 Critical Indexes (PostgreSQL)
```sql
-- Fast API Key authentication (hot path fallback behind Redis)
CREATE UNIQUE INDEX idx_api_keys_hash_active
    ON api_keys (key_hash) WHERE revoked_at IS NULL;

-- Sub-millisecond suppression lookup (tenant + global)
CREATE UNIQUE INDEX idx_suppression_workspace_email_stream
    ON suppression_entries (COALESCE(workspace_id, '00000000-0000-0000-0000-000000000000'), email_hash, stream_type);

-- Idempotency enforcement per workspace
CREATE UNIQUE INDEX idx_messages_idempotency
    ON messages (workspace_id, idempotency_key) WHERE idempotency_key IS NOT NULL;

-- Contact uniqueness per audience & UU PDP fast lookup
CREATE UNIQUE INDEX idx_contacts_audience_email
    ON contacts (workspace_id, audience_id, lower(email)) WHERE erased_at IS NULL;

-- Fast Quarantine Ops queue
CREATE INDEX idx_quarantine_pending
    ON quarantine_queue (status, created_at ASC) WHERE status = 'pending_review';
```

---

## 5. ClickHouse OLAP Schema (High-Volume Events & Guard Audits)

PostgreSQL NEVER serves analytical dashboards or stores raw open/click/deferral firehoses. **ClickHouse** absorbs millions of events per minute via Rust bulk-batching (`event-ingestor`, flushing every 5,000 rows or 1 second).

### 5.1 `email_events` Table
```sql
CREATE TABLE sendit.email_events
(
    event_id            UUID,
    message_id          UUID,
    workspace_id        UUID,
    stream_type         LowCardinality(String),   -- 'transactional' | 'broadcast'
    campaign_id         Nullable(UUID),
    domain_name         LowCardinality(String),
    recipient_hash      FixedString(32),          -- SHA-256 for fast privacy-safe joins
    recipient_domain    LowCardinality(String),   -- 'gmail.com', 'outlook.com', etc.
    recipient_isp       LowCardinality(String),   -- 'google', 'microsoft', 'yahoo', 'apple', 'other'
    event_type          LowCardinality(String),   -- 'accepted','guard_pass','guard_block','queued','sent','delivered','deferred','hard_bounce','soft_bounce','opened','clicked','complained','unsubscribed'
    delivery_backend    LowCardinality(String),   -- 'kumomta' | 'aws_ses'
    egress_ip           IPv4,
    smtp_code           UInt16,                   -- 250, 421, 550
    rfc_enhanced_code   LowCardinality(String),   -- '2.0.0', '5.1.1', '5.7.26'
    bounce_category     LowCardinality(String),   -- 'invalid_mailbox','reputation_block','dmarc_fail','mailbox_full',''
    delivery_latency_ms UInt32,                   -- accepted -> delivered ms
    user_agent_family   LowCardinality(String),
    geo_country         LowCardinality(FixedString(2)),
    link_url_hash       UInt64,
    event_date          Date MATERIALIZED toDate(event_time),
    event_time          DateTime64(3, 'UTC')
)
ENGINE = ReplicatedMergeTree('/clickhouse/tables/{shard}/email_events', '{replica}')
PARTITION BY toYYYYMM(event_date)
ORDER BY (workspace_id, stream_type, event_date, event_time, message_id)
TTL event_date + INTERVAL 30 DAY TO VOLUME 'cold_r2_s3',
    event_date + INTERVAL 365 DAY DELETE
SETTINGS index_granularity = 8192;
```

### 5.2 `guard_audit_logs` Table
```sql
CREATE TABLE sendit.guard_audit_logs
(
    audit_id            UUID,
    message_id          UUID,
    workspace_id        UUID,
    stream_type         LowCardinality(String),
    trust_tier          LowCardinality(String),   -- 'T0'..'T4'
    guard_mode          LowCardinality(String),   -- 'strict'|'balanced'|'monitor_only'
    verdict             LowCardinality(String),   -- 'pass'|'flag'|'quarantine'|'block'|'suppressed'
    l1_velocity_flag    UInt8,
    l2_hygiene_reason   LowCardinality(String),   -- 'ok'|'suppressed'|'disposable'|'invalid_mx'
    l3_rspamd_score     Float32,
    l3_threat_url_hits  UInt16,
    l3_malware_hit      UInt8,
    l4_ai_phish_score   Float32,
    l4_threat_category  LowCardinality(String),
    triggered_symbols   Array(LowCardinality(String)),
    total_latency_ms    UInt16,
    event_date          Date MATERIALIZED toDate(event_time),
    event_time          DateTime64(3, 'UTC')
)
ENGINE = ReplicatedMergeTree('/clickhouse/tables/{shard}/guard_audit_logs', '{replica}')
PARTITION BY toYYYYMM(event_date)
ORDER BY (workspace_id, verdict, event_date, event_time)
TTL event_date + INTERVAL 90 DAY TO VOLUME 'cold_r2_s3',
    event_date + INTERVAL 365 DAY DELETE;
```

### 5.3 Materialized View for Instant Dashboard Rollups
```sql
CREATE MATERIALIZED VIEW sendit.mv_hourly_deliverability
ENGINE = SummingMergeTree()
PARTITION BY toYYYYMM(hour_bucket)
ORDER BY (workspace_id, stream_type, recipient_isp, hour_bucket)
AS SELECT
    workspace_id,
    stream_type,
    recipient_isp,
    toStartOfHour(event_time) AS hour_bucket,
    countIf(event_type = 'accepted')     AS accepted_cnt,
    countIf(event_type = 'delivered')    AS delivered_cnt,
    countIf(event_type = 'hard_bounce')  AS hard_bounce_cnt,
    countIf(event_type = 'soft_bounce')  AS soft_bounce_cnt,
    countIf(event_type = 'complained')   AS complaint_cnt,
    countIf(event_type = 'guard_block')  AS guard_block_cnt,
    countIf(event_type = 'opened')       AS open_cnt,
    countIf(event_type = 'clicked')      AS click_cnt
FROM sendit.email_events
GROUP BY workspace_id, stream_type, recipient_isp, hour_bucket;
```

---

## 6. Valkey / Redis 8 Hot Keyspace Design

| Key Pattern | Redis Type | TTL | Purpose |
| :--- | :--- | :--- | :--- |
| `auth:key:{sha256_key}` | Hash | 5 min | Cached API/SMTP key metadata, workspace_id, scopes, allowlist |
| `rl:gcra:{workspace_id}:{window}` | String (Lua GCRA) | Window size | Exact distributed rate limiting (req/sec, msgs/hr, msgs/day) |
| `trust:{workspace_id}` | Hash | 2 min | Hot Trust Score, Tier (`T0–T4`), freeze flag, active Guard mode |
| `supp:bf:{workspace_id}` | Bloom Filter (`BF.EXISTS`) | Persistent (rebuilt nightly) | Zero-false-negative O(1) fast check before exact hash lookup |
| `supp:set:{workspace_id}` | Hash / Set | Synced on write | Exact suppressed `email_hash -> reason` map |
| `supp:global` | Set | Synced on write | Platform-wide known spam traps & hard-dead domains |
| `idem:{workspace_id}:{key}` | String (`message_id`) | 24 hours | Atomic API send deduplication (`SET NX EX 86400`) |
| `threat:dea:domains` | Set | 6h refresh | 50,000+ disposable email domains in RAM |
| `threat:url:{sha256_host}` | String (JSON) | 15 min | Cached URLhaus / PhishTank / Spamhaus DBL lookup result |
| `warmup:{ip}:{isp}:{YYYYMMDD}` | Counter (`INCR`) | 48 hours | Real-time KumoMTA daily IP warmup pacing counter |
| `meter:{workspace_id}:{YYYYMM}` | Hash (`HINCRBY`) | 45 days | Real-time usage counters flushed to Postgres `usage_meters` every 60s |

---

## 7. UU PDP & GDPR Data Retention & Erasure Strategy

1. **Zero-Body-Retention Mode (`zero_body_retention = true`):** For fintech OTP/auth streams, raw MIME payloads are **never written to R2** after delivery; only metadata (`from`, hashed/masked `to`, timestamps, SMTP status, Guard score) is stored.
2. **Right to Erasure (DSAR Workflow):**
   - When a data subject or tenant invokes `DELETE /v1/contacts/{id}/erase` (UU PDP Art. 43 / GDPR Art. 17):
     1. PostgreSQL scrubs `first_name`, `last_name`, `attributes`, sets `email = 'erased_<uuid>@redacted.local'`, `erased_at = NOW()`, and appends an immutable `dsar_erase` record to `contact_consent_logs` (preserving proof of compliance without personal data).
     2. Cloudflare R2 deletes any stored MIME artifacts referencing that recipient.
     3. Note on Suppressions: Per GDPR Art. 17(3)(b) & UU PDP legal obligation exceptions, **a one-way salted SHA-256 hash (`email_hash`) is retained in `suppression_entries`** (with plaintext `email_address` wiped) so the erased user is *never accidentally emailed again* if re-imported!

---

## 8. Domain ERD 4 — Hosted Mailboxes, Aliases, Webmail & Zero-Trust Admin RBAC

Added to model the Hosted Custom-Domain Mailbox suite (`services/go/internal/modules/mailbox`) and Zero-Trust Dynamic RBAC / Governance control plane (`adminauth`, `rbac`, `governance`, `enterprise`):

```mermaid
erDiagram
    workspaces ||--o{ hosted_mailboxes : "provisions"
    hosted_mailboxes ||--o{ mailbox_aliases : "routes_from"
    hosted_mailboxes ||--o{ mailbox_messages : "stores_in_maildir"
    admin_users ||--o{ admin_sessions : "authenticates"
    admin_users }o--o{ admin_roles : "assigned_to"
    admin_roles ||--o{ admin_menus : "authorizes_sdui"
    admin_users ||--o{ approval_requests : "maker_checker"
    admin_users ||--o{ audit_log_entries : "chains_sha256"

    hosted_mailboxes {
        uuid id PK
        uuid workspace_id FK
        string address UK "support@yourdomain.com"
        string domain
        string display_name
        string password_hash "PBKDF2-HMAC-SHA256"
        string maildir_path "Maildir++ filesystem root"
        bigint quota_mb
        bigint used_bytes
        boolean catch_all
        boolean auto_reply_enabled
        string status "active|suspended"
        timestamptz created_at
    }

    mailbox_aliases {
        uuid id PK
        uuid workspace_id FK
        uuid target_mailbox_id FK
        string alias_address UK
        timestamptz created_at
    }

    mailbox_messages {
        uuid id PK
        uuid mailbox_id FK
        string thread_id
        string folder "inbox|sent|drafts|archive|spam|trash"
        string direction "inbound|outbound|draft"
        string from_address
        text_array to_addresses
        string subject
        text sanitized_html_body "Active scripts neutralized"
        text text_body
        string guard_verdict "pass|quarantine|block"
        boolean hard_floor_locked "Cannot move Spam -> Inbox"
        boolean is_read
        boolean is_starred
        text_array labels
        timestamptz created_at
    }

    admin_users {
        uuid id PK
        string email UK
        string password_hash "PBKDF2-100k"
        string totp_secret_enc
        text_array explicit_deny_perms
        int failed_logins
        timestamptz locked_until
        boolean is_active
    }

    admin_roles {
        uuid id PK
        string slug UK
        boolean is_system
        text_array permissions
    }

    admin_menus {
        uuid id PK
        string key UK
        string label
        string group_label
        string route "/admin/..."
        string required_permission
        boolean step_up_mfa
        boolean enabled
    }

    admin_sessions {
        uuid id PK
        uuid admin_user_id FK
        string ip_address
        timestamptz mfa_verified_at "Step-Up <= 15m"
        timestamptz expires_at
        timestamptz revoked_at
    }

    approval_requests {
        uuid id PK
        string action_type
        uuid maker_admin_id FK
        uuid checker_admin_id FK "Must differ from maker"
        jsonb payload
        string status "pending|approved|rejected"
    }

    audit_log_entries {
        uuid id PK
        string actor_id
        string action
        string resource
        string prev_hash "SHA-256 chain link"
        string entry_hash "SHA-256 tamper-evident digest"
        timestamptz created_at
    }
```
