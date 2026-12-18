package analytics

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// EmailEventRow maps directly to `sendit.email_events` in ClickHouse.
type EmailEventRow struct {
	EventID           string `json:"event_id"`
	MessageID         string `json:"message_id"`
	WorkspaceID       string `json:"workspace_id"`
	StreamType        string `json:"stream_type"`
	CampaignID        string `json:"campaign_id"`
	DomainName        string `json:"domain_name"`
	RecipientHash     string `json:"recipient_hash"`
	RecipientDomain   string `json:"recipient_domain"`
	RecipientISP      string `json:"recipient_isp"`
	EventType         string `json:"event_type"`
	DeliveryBackend   string `json:"delivery_backend"`
	EgressIP          string `json:"egress_ip"`
	SMTPCode          uint16 `json:"smtp_code"`
	RFCEnhancedCode   string `json:"rfc_enhanced_code"`
	BounceCategory    string `json:"bounce_category"`
	DeliveryLatencyMs uint32 `json:"delivery_latency_ms"`
	UserAgentFamily   string `json:"user_agent_family"`
	GeoCountry        string `json:"geo_country"`
	LinkURLHash       string `json:"link_url_hash"`
	EventTime         string `json:"event_time"`
}

// GuardAuditRow maps directly to `sendit.guard_audit_logs` in ClickHouse.
type GuardAuditRow struct {
	AuditID          string   `json:"audit_id"`
	MessageID        string   `json:"message_id"`
	WorkspaceID      string   `json:"workspace_id"`
	StreamType       string   `json:"stream_type"`
	TrustTier        string   `json:"trust_tier"`
	GuardMode        string   `json:"guard_mode"`
	Verdict          string   `json:"verdict"`
	L1VelocityFlag   uint8    `json:"l1_velocity_flag"`
	L2HygieneReason  string   `json:"l2_hygiene_reason"`
	L3RspamdScore    float32  `json:"l3_rspamd_score"`
	L3ThreatURLHits  uint16   `json:"l3_threat_url_hits"`
	L3MalwareHit     uint8    `json:"l3_malware_hit"`
	L4AIPhishScore   float32  `json:"l4_ai_phish_score"`
	L4ThreatCategory string   `json:"l4_threat_category"`
	TriggeredSymbols []string `json:"triggered_symbols"`
	TotalLatencyMs   uint16   `json:"total_latency_ms"`
	EventTime        string   `json:"event_time"`
}

// ClickHouseConfig holds HTTP ingestion settings for ClickHouse.
type ClickHouseConfig struct {
	BaseURL       string
	User          string
	Password      string
	Database      string
	BatchSize     int
	FlushInterval time.Duration
}

// BatchIngestor buffers email & guard events asynchronously and flushes NDJSON batches to ClickHouse.
// When BaseURL is empty, events are silently dropped without blocking the request path.
type BatchIngestor struct {
	cfg        ClickHouseConfig
	httpClient *http.Client
	logger     *slog.Logger

	emailCh chan EmailEventRow
	guardCh chan GuardAuditRow
	stopCh  chan struct{}
	wg      sync.WaitGroup
	once    sync.Once
}

func NewBatchIngestor(cfg ClickHouseConfig, logger *slog.Logger) *BatchIngestor {
	if cfg.Database == "" {
		cfg.Database = "sendit"
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 200
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = 2 * time.Second
	}
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	ing := &BatchIngestor{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		logger:  logger,
		emailCh: make(chan EmailEventRow, 4096),
		guardCh: make(chan GuardAuditRow, 4096),
		stopCh:  make(chan struct{}),
	}
	if cfg.BaseURL != "" {
		ing.wg.Add(1)
		go ing.runLoop()
	}
	return ing
}

func (b *BatchIngestor) Enabled() bool {
	return b != nil && b.cfg.BaseURL != ""
}

// EnqueueEmailEvent queues an email lifecycle event without blocking callers.
func (b *BatchIngestor) EnqueueEmailEvent(row EmailEventRow) {
	if !b.Enabled() {
		return
	}
	if row.EventTime == "" {
		row.EventTime = time.Now().UTC().Format("2006-01-02 15:04:05.000")
	}
	if row.EgressIP == "" {
		row.EgressIP = "0.0.0.0"
	}
	select {
	case b.emailCh <- row:
	default:
		if b.logger != nil {
			b.logger.Warn("clickhouse email event buffer full, dropping row")
		}
	}
}

// EnqueueGuardAudit queues a Send-It Guard evaluation audit row without blocking callers.
func (b *BatchIngestor) EnqueueGuardAudit(row GuardAuditRow) {
	if !b.Enabled() {
		return
	}
	if row.EventTime == "" {
		row.EventTime = time.Now().UTC().Format("2006-01-02 15:04:05.000")
	}
	if row.TriggeredSymbols == nil {
		row.TriggeredSymbols = []string{}
	}
	select {
	case b.guardCh <- row:
	default:
		if b.logger != nil {
			b.logger.Warn("clickhouse guard audit buffer full, dropping row")
		}
	}
}

// Close flushes all pending rows and stops the background batch writer.
func (b *BatchIngestor) Close() {
	if !b.Enabled() {
		return
	}
	b.once.Do(func() {
		close(b.stopCh)
	})
	b.wg.Wait()
}

func (b *BatchIngestor) runLoop() {
	defer b.wg.Done()
	ticker := time.NewTicker(b.cfg.FlushInterval)
	defer ticker.Stop()

	emailBuf := make([]EmailEventRow, 0, b.cfg.BatchSize)
	guardBuf := make([]GuardAuditRow, 0, b.cfg.BatchSize)

	flushEmails := func() {
		if len(emailBuf) == 0 {
			return
		}
		if err := b.insertJSONEachRow("email_events", emailBuf); err != nil && b.logger != nil {
			b.logger.Warn("clickhouse email_events flush failed", "rows", len(emailBuf), "error", err)
		}
		emailBuf = emailBuf[:0]
	}
	flushGuards := func() {
		if len(guardBuf) == 0 {
			return
		}
		if err := b.insertJSONEachRow("guard_audit_logs", guardBuf); err != nil && b.logger != nil {
			b.logger.Warn("clickhouse guard_audit_logs flush failed", "rows", len(guardBuf), "error", err)
		}
		guardBuf = guardBuf[:0]
	}

	for {
		select {
		case row := <-b.emailCh:
			emailBuf = append(emailBuf, row)
			if len(emailBuf) >= b.cfg.BatchSize {
				flushEmails()
			}
		case row := <-b.guardCh:
			guardBuf = append(guardBuf, row)
			if len(guardBuf) >= b.cfg.BatchSize {
				flushGuards()
			}
		case <-ticker.C:
			flushEmails()
			flushGuards()
		case <-b.stopCh:
			// Drain buffered channels before exiting.
			for {
				select {
				case row := <-b.emailCh:
					emailBuf = append(emailBuf, row)
				case row := <-b.guardCh:
					guardBuf = append(guardBuf, row)
				default:
					flushEmails()
					flushGuards()
					return
				}
			}
		}
	}
}

func (b *BatchIngestor) insertJSONEachRow(table string, rows any) error {
	var buf bytes.Buffer
	switch slice := rows.(type) {
	case []EmailEventRow:
		for _, r := range slice {
			line, err := json.Marshal(r)
			if err != nil {
				return err
			}
			buf.Write(line)
			buf.WriteByte('\n')
		}
	case []GuardAuditRow:
		for _, r := range slice {
			line, err := json.Marshal(r)
			if err != nil {
				return err
			}
			buf.Write(line)
			buf.WriteByte('\n')
		}
	default:
		return fmt.Errorf("unsupported batch type %T", rows)
	}

	query := fmt.Sprintf("INSERT INTO %s.%s FORMAT JSONEachRow", b.cfg.Database, table)
	endpoint := fmt.Sprintf("%s/?query=%s", b.cfg.BaseURL, url.QueryEscape(query))
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, endpoint, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-ndjson")
	if b.cfg.User != "" {
		req.Header.Set("X-ClickHouse-User", b.cfg.User)
	}
	if b.cfg.Password != "" {
		req.Header.Set("X-ClickHouse-Key", b.cfg.Password)
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("clickhouse HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// HashEmailSHA256 computes a privacy-preserving lowercase SHA-256 hex digest for OLAP storage.
func HashEmailSHA256(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(sum[:])
}

// ClassifyISP maps a recipient domain to a standard deliverability ISP bucket.
func ClassifyISP(domain string) string {
	d := strings.ToLower(strings.TrimSpace(domain))
	switch {
	case d == "gmail.com" || d == "googlemail.com":
		return "gmail"
	case d == "outlook.com" || d == "hotmail.com" || d == "live.com" || d == "msn.com":
		return "outlook"
	case d == "yahoo.com" || d == "ymail.com" || d == "yahoo.co.id" || d == "rocketmail.com":
		return "yahoo"
	case d == "icloud.com" || d == "me.com" || d == "mac.com":
		return "icloud"
	case strings.HasSuffix(d, ".co.id") || strings.HasSuffix(d, ".id"):
		return "indonesia_mx"
	default:
		return "other"
	}
}
