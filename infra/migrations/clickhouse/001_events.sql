-- Send-It ClickHouse OLAP Schema 001: Core Email & Guard Event Streams
-- Aligned with docs/ERD.md and Go/Rust prefixed/UUIDv7 string IDs (S5-03)

CREATE DATABASE IF NOT EXISTS sendit;

CREATE TABLE IF NOT EXISTS sendit.email_events
(
    event_id            String,
    message_id          String,
    workspace_id        String,
    stream_type         LowCardinality(String),
    campaign_id         LowCardinality(String) DEFAULT '',
    domain_name         LowCardinality(String),
    recipient_hash      String,
    recipient_domain    LowCardinality(String),
    recipient_isp       LowCardinality(String),
    event_type          LowCardinality(String),
    delivery_backend    LowCardinality(String),
    egress_ip           IPv4 DEFAULT toIPv4('0.0.0.0'),
    smtp_code           UInt16 DEFAULT 0,
    rfc_enhanced_code   LowCardinality(String) DEFAULT '',
    bounce_category     LowCardinality(String) DEFAULT '',
    delivery_latency_ms UInt32 DEFAULT 0,
    user_agent_family   LowCardinality(String) DEFAULT '',
    geo_country         LowCardinality(String) DEFAULT '',
    link_url_hash       String DEFAULT '',
    event_date          Date MATERIALIZED toDate(event_time),
    event_time          DateTime64(3, 'UTC')
)
ENGINE = MergeTree()
PARTITION BY toYYYYMM(event_date)
ORDER BY (workspace_id, stream_type, event_date, event_time, message_id)
TTL toDate(event_time) + INTERVAL 90 DAY DELETE
SETTINGS index_granularity = 8192;

CREATE TABLE IF NOT EXISTS sendit.guard_audit_logs
(
    audit_id            String,
    message_id          String,
    workspace_id        String,
    stream_type         LowCardinality(String),
    trust_tier          LowCardinality(String),
    guard_mode          LowCardinality(String),
    verdict             LowCardinality(String),
    l1_velocity_flag    UInt8,
    l2_hygiene_reason   LowCardinality(String),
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
ENGINE = MergeTree()
PARTITION BY toYYYYMM(event_date)
ORDER BY (workspace_id, verdict, event_date, event_time)
TTL toDate(event_time) + INTERVAL 365 DAY DELETE
SETTINGS index_granularity = 8192;
