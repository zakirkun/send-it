package sendit

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxResponseBytes = 4 << 20 // 4 MiB safety ceiling

// APIError is a typed error returned when the Send-It API responds with HTTP >= 300.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Raw        map[string]any
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("send-it api error (HTTP %d, %s): %s", e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("send-it api error (HTTP %d): %s", e.StatusCode, e.Message)
}

type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

type Option func(*Client)

func WithBaseURL(rawURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(rawURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

func NewClient(apiKey string, opts ...Option) *Client {
	c := &Client{
		apiKey:     strings.TrimSpace(apiKey),
		baseURL:    "https://api.send-it.io",
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

type AttachmentMeta struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

type SendOptions struct {
	ZeroBodyRetention bool   `json:"zero_body_retention,omitempty"`
	GuardMode         string `json:"guard_mode,omitempty"`
	Sandbox           bool   `json:"sandbox,omitempty"`
}

type SendEmailRequest struct {
	Stream          string            `json:"stream,omitempty"`
	From            string            `json:"from"`
	To              []string          `json:"to"`
	Subject         string            `json:"subject,omitempty"`
	HTML            string            `json:"html,omitempty"`
	Text            string            `json:"text,omitempty"`
	TemplateID      string            `json:"template_id,omitempty"`
	TemplateVersion int               `json:"template_version,omitempty"`
	Locale          string            `json:"locale,omitempty"`
	Variables       map[string]any    `json:"variables,omitempty"`
	SendAt          string            `json:"send_at,omitempty"`
	Headers         map[string]string `json:"headers,omitempty"`
	Tags            map[string]string `json:"tags,omitempty"`
	Attachments     []AttachmentMeta  `json:"attachments,omitempty"`
	Options         *SendOptions      `json:"options,omitempty"`
}

type SendEmailResponse struct {
	ID              string         `json:"id"`
	Status          string         `json:"status"`
	Stream          string         `json:"stream"`
	DeliveryBackend string         `json:"delivery_backend"`
	Idempotent      bool           `json:"idempotent,omitempty"`
	Guard           map[string]any `json:"guard"`
	CreatedAt       string         `json:"created_at,omitempty"`
}

type BatchSendResponse struct {
	Total   int              `json:"total"`
	Summary map[string]int   `json:"summary"`
	Results []map[string]any `json:"results"`
}

type GuardCheckRequest struct {
	StreamType  string            `json:"stream_type,omitempty"`
	From        string            `json:"from"`
	To          string            `json:"to,omitempty"`
	Subject     string            `json:"subject"`
	HTML        string            `json:"html,omitempty"`
	Text        string            `json:"text,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Attachments []AttachmentMeta  `json:"attachments,omitempty"`
	CheckDNS    bool              `json:"check_dns,omitempty"`
}

type VerifyResponse struct {
	Email         string `json:"email"`
	Verdict       string `json:"verdict"`
	RiskScore     int    `json:"risk_score"`
	DidYouMean    string `json:"did_you_mean,omitempty"`
	RFCStatusCode string `json:"rfc_status_code"`
}

type BulkVerifyResponse struct {
	Total   int              `json:"total"`
	Results []VerifyResponse `json:"results"`
}

type DomainRecord struct {
	ID            string `json:"id"`
	DomainName    string `json:"domain_name"`
	Status        string `json:"status"`
	DKIMSelector  string `json:"dkim_selector,omitempty"`
	SPFVerified   bool   `json:"spf_verified"`
	DKIMVerified  bool   `json:"dkim_verified"`
	DMARCVerified bool   `json:"dmarc_verified"`
}

type CampaignRequest struct {
	Name       string `json:"name"`
	AudienceID string `json:"audience_id"`
	From       string `json:"from"`
	Subject    string `json:"subject"`
	HTMLBody   string `json:"html_body,omitempty"`
	TextBody   string `json:"text_body,omitempty"`
	TemplateID string `json:"template_id,omitempty"`
}

func (c *Client) SendEmail(ctx context.Context, req *SendEmailRequest, idempotencyKey string) (*SendEmailResponse, error) {
	headers := map[string]string{}
	if idempotencyKey != "" {
		headers["Idempotency-Key"] = idempotencyKey
	}
	var out SendEmailResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/emails", req, headers, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) SendBatch(ctx context.Context, messages []SendEmailRequest) (*BatchSendResponse, error) {
	var out BatchSendResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/emails/batch", map[string]any{"messages": messages}, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GuardCheck(ctx context.Context, req *GuardCheckRequest) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodPost, "/v1/guard/check", req, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetTrust(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/trust", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ListLogs(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/logs", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ListSandbox(ctx context.Context, toFilter, query string) (map[string]any, error) {
	q := url.Values{}
	if toFilter != "" {
		q.Set("to", toFilter)
	}
	if query != "" {
		q.Set("q", query)
	}
	path := "/v1/sandbox/messages"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, path, nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ClearSandbox(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodDelete, "/v1/sandbox/messages", nil, nil, nil)
}

func (c *Client) ListTemplates(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/template-studio", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ListQuarantine(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/quarantine", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ReleaseQuarantine(ctx context.Context, quarantineID string) (map[string]any, error) {
	var out map[string]any
	path := "/v1/quarantine/" + url.PathEscape(quarantineID) + "/release"
	if err := c.doJSON(ctx, http.MethodPost, path, nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ListSuppressions(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/suppressions", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) AddSuppression(ctx context.Context, email, reason string) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodPost, "/v1/suppressions", map[string]string{"email": email, "reason": reason}, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) RemoveSuppression(ctx context.Context, email string) error {
	return c.doJSON(ctx, http.MethodDelete, "/v1/suppressions/"+url.PathEscape(email), nil, nil, nil)
}

func (c *Client) VerifyEmail(ctx context.Context, email string, smtpProbe bool) (*VerifyResponse, error) {
	var out VerifyResponse
	payload := map[string]any{"email": email, "smtp_probe": smtpProbe}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/verify", payload, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) VerifyBulk(ctx context.Context, emails []string, smtpProbe bool) (*BulkVerifyResponse, error) {
	var out BulkVerifyResponse
	payload := map[string]any{"emails": emails, "smtp_probe": smtpProbe}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/verify/bulk", payload, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) ListDomains(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/domains", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) CreateDomain(ctx context.Context, domainName string) (*DomainRecord, error) {
	var out DomainRecord
	if err := c.doJSON(ctx, http.MethodPost, "/v1/domains", map[string]string{"domain_name": domainName}, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) VerifyDomain(ctx context.Context, domainID string) (*DomainRecord, error) {
	var out DomainRecord
	if err := c.doJSON(ctx, http.MethodPost, "/v1/domains/"+url.PathEscape(domainID)+"/verify", nil, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) ListWebhooks(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/webhooks", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) CreateWebhook(ctx context.Context, webhookURL string, events []string) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodPost, "/v1/webhooks", map[string]any{"url": webhookURL, "events": events}, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) DeleteWebhook(ctx context.Context, webhookID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/v1/webhooks/"+url.PathEscape(webhookID), nil, nil, nil)
}

func (c *Client) CreateCampaign(ctx context.Context, req *CampaignRequest) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodPost, "/v1/campaigns", req, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) SendCampaign(ctx context.Context, campaignID string) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodPost, "/v1/campaigns/"+url.PathEscape(campaignID)+"/send", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetBillingSummary(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/billing/summary", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetDeliverabilityCoach(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/deliverability/coach", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetPlatformStatus(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/status", nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, extraHeaders map[string]string, dest any) error {
	if strings.TrimSpace(c.apiKey) == "" {
		return errors.New("send-it sdk: api key is required")
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
	}()

	rawBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return err
	}

	if resp.StatusCode >= 300 {
		apiErr := &APIError{
			StatusCode: resp.StatusCode,
			Message:    strings.TrimSpace(string(rawBytes)),
		}
		var errBody map[string]any
		if json.Unmarshal(rawBytes, &errBody) == nil {
			apiErr.Raw = errBody
			if inner, ok := errBody["error"].(map[string]any); ok {
				if code, ok := inner["code"].(string); ok {
					apiErr.Code = code
				}
				if msg, ok := inner["message"].(string); ok {
					apiErr.Message = msg
				}
			}
		}
		if apiErr.Message == "" {
			apiErr.Message = http.StatusText(resp.StatusCode)
		}
		return apiErr
	}

	if resp.StatusCode == http.StatusNoContent || dest == nil || len(bytes.TrimSpace(rawBytes)) == 0 {
		return nil
	}
	return json.Unmarshal(rawBytes, dest)
}

// VerifyWebhookSignature validates X-SendIt-Timestamp + X-SendIt-Signature ("v1=<hex>").
func VerifyWebhookSignature(rawBody, timestamp, signatureHeader, secret string) bool {
	if secret == "" || !strings.HasPrefix(signatureHeader, "v1=") {
		return false
	}
	if len(timestamp) < 9 || len(timestamp) > 13 {
		return false
	}
	for i := 0; i < len(timestamp); i++ {
		if timestamp[i] < '0' || timestamp[i] > '9' {
			return false
		}
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	diff := time.Now().UTC().Unix() - ts
	if diff < 0 {
		diff = -diff
	}
	if diff > 300 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "." + rawBody))
	expected := "v1=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(signatureHeader), []byte(expected))
}
