package sendit

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

type Option func(*Client)

func WithBaseURL(url string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(url, "/") }
}

func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) { c.httpClient = hc }
}

func NewClient(apiKey string, opts ...Option) *Client {
	c := &Client{
		apiKey:     apiKey,
		baseURL:    "https://api.send-it.io",
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

type SendOptions struct {
	ZeroBodyRetention bool   `json:"zero_body_retention,omitempty"`
	GuardMode         string `json:"guard_mode,omitempty"`
}

type SendEmailRequest struct {
	Stream  string            `json:"stream,omitempty"`
	From    string            `json:"from"`
	To      []string          `json:"to"`
	Subject string            `json:"subject"`
	HTML    string            `json:"html,omitempty"`
	Text    string            `json:"text,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Options *SendOptions      `json:"options,omitempty"`
}

type SendEmailResponse struct {
	ID              string         `json:"id"`
	Status          string         `json:"status"`
	Stream          string         `json:"stream"`
	DeliveryBackend string         `json:"delivery_backend"`
	Guard           map[string]any `json:"guard"`
}

type VerifyResponse struct {
	Email         string `json:"email"`
	Verdict       string `json:"verdict"`
	RiskScore     int    `json:"risk_score"`
	DidYouMean    string `json:"did_you_mean,omitempty"`
	RFCStatusCode string `json:"rfc_status_code"`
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

func (c *Client) VerifyEmail(ctx context.Context, email string, smtpProbe bool) (*VerifyResponse, error) {
	var out VerifyResponse
	payload := map[string]any{"email": email, "smtp_probe": smtpProbe}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/verify", payload, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, extraHeaders map[string]string, dest any) error {
	var rdr *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		var errBody map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&errBody)
		return fmt.Errorf("send-it api error (HTTP %d): %v", resp.StatusCode, errBody)
	}
	return json.NewDecoder(resp.Body).Decode(dest)
}

// VerifyWebhookSignature validates X-SendIt-Timestamp + X-SendIt-Signature ("v1=<hex>").
func VerifyWebhookSignature(rawBody, timestamp, signatureHeader, secret string) bool {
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
