-- Send-It ClickHouse OLAP Schema 002: Hourly Deliverability Materialized Views & RBL Logs (S5-03)

CREATE TABLE IF NOT EXISTS sendit.deliverability_isp_rollups
(
    workspace_id     String,
    stream_type      LowCardinality(String),
    recipient_isp    LowCardinality(String),
    hour_bucket      DateTime('UTC'),
    accepted_count   UInt64,
    delivered_count  UInt64,
    bounce_count     UInt64,
    complaint_count  UInt64,
    open_count       UInt64,
    click_count      UInt64,
    latency_sum_ms   UInt64
)
ENGINE = SummingMergeTree()
PARTITION BY toYYYYMM(hour_bucket)
ORDER BY (workspace_id, stream_type, recipient_isp, hour_bucket)
TTL hour_bucket + INTERVAL 365 DAY DELETE;

CREATE MATERIALIZED VIEW IF NOT EXISTS sendit.mv_hourly_deliverability
TO sendit.deliverability_isp_rollups
AS
SELECT
    workspace_id,
    stream_type,
    recipient_isp,
    toStartOfHour(event_time) AS hour_bucket,
    countIf(event_type = 'accepted') AS accepted_count,
    countIf(event_type = 'delivered') AS delivered_count,
    countIf(event_type IN ('bounce', 'hard_bounce', 'soft_bounce')) AS bounce_count,
    countIf(event_type = 'complaint') AS complaint_count,
    countIf(event_type = 'open') AS open_count,
    countIf(event_type = 'click') AS click_count,
    sum(toUInt64(delivery_latency_ms)) AS latency_sum_ms
FROM sendit.email_events
GROUP BY workspace_id, stream_type, recipient_isp, hour_bucket;

CREATE TABLE IF NOT EXISTS sendit.rbl_check_logs
(
    check_id        String,
    workspace_id    String,
    ip_address      IPv4,
    rbl_zone        LowCardinality(String),
    listed          UInt8,
    response_code   LowCardinality(String) DEFAULT '',
    auto_drained    UInt8 DEFAULT 0,
    checked_at      DateTime64(3, 'UTC')
)
ENGINE = MergeTree()
PARTITION BY toYYYYMM(checked_at)
ORDER BY (ip_address, rbl_zone, checked_at)
TTL toDate(checked_at) + INTERVAL 180 DAY DELETE;

CREATE TABLE IF NOT EXISTS sendit.guard_verdict_hourly_rollups
(
    workspace_id    String,
    trust_tier      LowCardinality(String),
    verdict         LowCardinality(String),
    hour_bucket     DateTime('UTC'),
    total_count     UInt64,
    malware_count   UInt64,
    threat_url_sum  UInt64
)
ENGINE = SummingMergeTree()
PARTITION BY toYYYYMM(hour_bucket)
ORDER BY (workspace_id, trust_tier, verdict, hour_bucket)
TTL hour_bucket + INTERVAL 365 DAY DELETE;

CREATE MATERIALIZED VIEW IF NOT EXISTS sendit.mv_guard_verdict_hourly
TO sendit.guard_verdict_hourly_rollups
AS
SELECT
    workspace_id,
    trust_tier,
    verdict,
    toStartOfHour(event_time) AS hour_bucket,
    count() AS total_count,
    sum(toUInt64(l3_malware_hit)) AS malware_count,
    sum(toUInt64(l3_threat_url_hits)) AS threat_url_sum
FROM sendit.guard_audit_logs
GROUP BY workspace_id, trust_tier, verdict, hour_bucket;
