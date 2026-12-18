package guard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type AttachmentMeta struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type,omitempty"`
	SizeBytes   int    `json:"size_bytes,omitempty"`
}

type EvaluateRequest struct {
	WorkspaceID string            `json:"workspace_id"`
	TrustTier   string            `json:"trust_tier"`
	StreamType  string            `json:"stream_type"`
	GuardMode   string            `json:"guard_mode,omitempty"`
	From        string            `json:"from"`
	To          []string          `json:"to"`
	Subject     string            `json:"subject"`
	HTML        string            `json:"html"`
	Text        string            `json:"text"`
	Headers     map[string]string `json:"headers,omitempty"`
	Attachments []AttachmentMeta  `json:"attachments,omitempty"`
	DryRun      bool              `json:"dry_run"`
}

type GuardSymbol struct {
	Layer string  `json:"layer"`
	Name  string  `json:"name"`
	Score float64 `json:"score"`
	Fix   string  `json:"fix"`
}

type RecipientHygiene struct {
	Email         string `json:"email"`
	SyntaxValid   bool   `json:"syntax_valid"`
	IsSuppressed  bool   `json:"is_suppressed"`
	IsDisposable  bool   `json:"is_disposable"`
	IsRoleAccount bool   `json:"is_role_account"`
	DidYouMean    string `json:"did_you_mean,omitempty"`
}

type GuardVerdict struct {
	Verdict             string             `json:"verdict"`
	EffectiveMode       string             `json:"effective_mode"`
	TriggerLayer        string             `json:"trigger_layer,omitempty"`
	DeliverabilityScore int                `json:"deliverability_score"`
	Grade               string             `json:"grade"`
	SpamScore           float64            `json:"spam_score"`
	SpamThreshold       float64            `json:"spam_threshold"`
	AIPhishScore        float64            `json:"ai_phish_score"`
	AIThreatCategory    string             `json:"ai_threat_category"`
	MalwareDetected     bool               `json:"malware_detected"`
	ThreatURLHits       int                `json:"threat_url_hits"`
	TriggeredSymbols    []GuardSymbol      `json:"triggered_symbols"`
	Recipients          []RecipientHygiene `json:"recipients"`
	LatencyMS           int64              `json:"latency_ms"`
}

// Evaluator decouples HTTP transport from callers for clean testing and future gRPC swap.
type Evaluator interface {
	Evaluate(ctx context.Context, req EvaluateRequest) (GuardVerdict, error)
	Health(ctx context.Context) error
	AddSuppression(ctx context.Context, workspaceID, email, reason string) error
	RemoveSuppression(ctx context.Context, workspaceID, email string) error
}

type HTTPClient struct {
	baseURL       string
	internalToken string
	client        *http.Client
}

func NewHTTPClient(baseURL string) *HTTPClient {
	return &HTTPClient{
		baseURL:       strings.TrimRight(baseURL, "/"),
		internalToken: strings.TrimSpace(os.Getenv("INTERNAL_GUARD_TOKEN")),
		client: &http.Client{
			Timeout: 3 * time.Second,
		},
	}
}

func (c *HTTPClient) attachAuth(req *http.Request) {
	if c.internalToken != "" {
		req.Header.Set("X-Internal-Token", c.internalToken)
	}
}

func drainAndClose(body io.ReadCloser) {
	if body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 64<<10))
	_ = body.Close()
}

func (c *HTTPClient) Evaluate(ctx context.Context, req EvaluateRequest) (GuardVerdict, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return GuardVerdict{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/v1/evaluate", bytes.NewReader(body))
	if err != nil {
		return GuardVerdict{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	c.attachAuth(httpReq)

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return GuardVerdict{}, fmt.Errorf("guard-engine request failed: %w", err)
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return GuardVerdict{}, fmt.Errorf("guard-engine returned status %d", resp.StatusCode)
	}
	var verdict GuardVerdict
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&verdict); err != nil {
		return GuardVerdict{}, fmt.Errorf("decode guard verdict: %w", err)
	}
	return verdict, nil
}

func (c *HTTPClient) Health(ctx context.Context) error {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := c.client.Do(httpReq)
	if err != nil {
		return err
	}
	defer drainAndClose(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy status %d", resp.StatusCode)
	}
	return nil
}

func (c *HTTPClient) AddSuppression(ctx context.Context, workspaceID, email, reason string) error {
	payload, err := json.Marshal(map[string]string{
		"workspace_id": workspaceID,
		"email":        email,
		"reason":       reason,
	})
	if err != nil {
		return fmt.Errorf("marshal suppression request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/v1/suppressions", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	c.attachAuth(req)
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer drainAndClose(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("add suppression failed with status %d", resp.StatusCode)
	}
	return nil
}

func (c *HTTPClient) RemoveSuppression(ctx context.Context, workspaceID, email string) error {
	q := url.Values{}
	q.Set("workspace_id", workspaceID)
	q.Set("email", email)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+"/internal/v1/suppressions?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	c.attachAuth(req)
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer drainAndClose(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("remove suppression failed with status %d", resp.StatusCode)
	}
	return nil
}
