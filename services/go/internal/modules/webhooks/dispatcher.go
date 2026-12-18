package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/netguard"
)

type Endpoint struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspace_id"`
	URL              string    `json:"url"`
	SubscribedEvents []string  `json:"subscribed_events"`
	SigningSecret    string    `json:"-"` // Returned only at creation time
	SecretPrefix     string    `json:"secret_prefix"`
	IsActive         bool      `json:"is_active"`
	CreatedAt        time.Time `json:"created_at"`
}

type Event struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	WorkspaceID string         `json:"workspace_id"`
	Timestamp   time.Time      `json:"timestamp"`
	Data        map[string]any `json:"data"`
}

type Delivery struct {
	ID             string    `json:"id"`
	EndpointID     string    `json:"endpoint_id"`
	EndpointURL    string    `json:"endpoint_url"`
	WorkspaceID    string    `json:"workspace_id"`
	EventType      string    `json:"event_type"`
	PayloadJSON    string    `json:"payload_json"`
	Status         string    `json:"status"` // pending | delivered | failed
	HTTPStatusCode int       `json:"http_status_code"`
	Attempts       int       `json:"attempts"`
	LastError      string    `json:"last_error,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type webhookJob struct {
	ep  Endpoint
	del *Delivery
}

// FailureStreakHook notifies proactive workspace alerting when consecutive deliveries fail.
type FailureStreakHook func(workspaceID string, consecutiveFailures int, endpointURL string)

type Dispatcher struct {
	mu              sync.RWMutex
	endpoints       map[string]*Endpoint
	deliveriesByWS  map[string][]*Delivery // Partitioned per workspace so one tenant cannot evict another's DLQ
	failureStreaks  map[string]int         // endpointID -> consecutive failure count
	client          *http.Client
	retryDelays     []time.Duration
	maxHistoryPerWS int
	jobCh           chan webhookJob
	stopCh          chan struct{}
	closeOnce       sync.Once
	wg              sync.WaitGroup
	onFailureStreak FailureStreakHook
}

func cloneEndpoint(ep *Endpoint) Endpoint {
	if ep == nil {
		return Endpoint{}
	}
	cp := *ep
	if ep.SubscribedEvents != nil {
		cp.SubscribedEvents = append([]string(nil), ep.SubscribedEvents...)
	}
	return cp
}

func NewDispatcher() *Dispatcher {
	d := &Dispatcher{
		endpoints:       make(map[string]*Endpoint),
		deliveriesByWS:  make(map[string][]*Delivery),
		failureStreaks:  make(map[string]int),
		client:          netguard.NewSafeHTTPClient(5 * time.Second),
		retryDelays:     []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second},
		maxHistoryPerWS: 250,
		jobCh:           make(chan webhookJob, 1024),
		stopCh:          make(chan struct{}),
	}
	for i := 0; i < 16; i++ {
		d.wg.Add(1)
		go d.workerLoop()
	}
	return d
}

// SetFailureStreakHook wires proactive workspace alerting on repeated webhook delivery failures.
func (d *Dispatcher) SetFailureStreakHook(fn FailureStreakHook) {
	d.mu.Lock()
	d.onFailureStreak = fn
	d.mu.Unlock()
}

// Close gracefully drains the bounded webhook worker pool on service shutdown.
func (d *Dispatcher) Close() {
	d.closeOnce.Do(func() {
		close(d.stopCh)
	})
	d.wg.Wait()
}

func (d *Dispatcher) workerLoop() {
	defer d.wg.Done()
	for {
		select {
		case <-d.stopCh:
			return
		case job := <-d.jobCh:
			d.deliverWithRetry(&job.ep, job.del)
		}
	}
}

// Register creates a webhook endpoint and returns its HMAC-SHA256 signing secret ONCE.
func (d *Dispatcher) Register(workspaceID, targetURL string, events []string) (Endpoint, string, error) {
	trimmed := strings.TrimSpace(targetURL)
	if _, err := netguard.ValidateOutboundURL(trimmed); err != nil {
		return Endpoint{}, "", fmt.Errorf("unsafe webhook url: %w", err)
	}
	if len(events) == 0 {
		events = []string{"*"}
	}
	secBytes := make([]byte, 24)
	_, _ = rand.Read(secBytes)
	secret := "whsec_" + hex.EncodeToString(secBytes)

	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	id := "wh_" + hex.EncodeToString(idBytes)

	ep := &Endpoint{
		ID:               id,
		WorkspaceID:      workspaceID,
		URL:              trimmed,
		SubscribedEvents: append([]string(nil), events...),
		SigningSecret:    secret,
		SecretPrefix:     secret[:14] + "...",
		IsActive:         true,
		CreatedAt:        time.Now().UTC(),
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	d.endpoints[id] = ep
	return cloneEndpoint(ep), secret, nil
}

func (d *Dispatcher) ListEndpoints(workspaceID string) []Endpoint {
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make([]Endpoint, 0)
	for _, ep := range d.endpoints {
		if ep.WorkspaceID == workspaceID {
			out = append(out, cloneEndpoint(ep))
		}
	}
	return out
}

func (d *Dispatcher) ListAllEndpoints() []Endpoint {
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make([]Endpoint, 0, len(d.endpoints))
	for _, ep := range d.endpoints {
		out = append(out, cloneEndpoint(ep))
	}
	return out
}

func (d *Dispatcher) ToggleEndpointActive(endpointID string, active bool) (Endpoint, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	ep, ok := d.endpoints[strings.TrimSpace(endpointID)]
	if !ok {
		return Endpoint{}, errors.New("webhook endpoint not found")
	}
	ep.IsActive = active
	return cloneEndpoint(ep), nil
}

func (d *Dispatcher) DeleteEndpoint(workspaceID, endpointID string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	ep, ok := d.endpoints[endpointID]
	if !ok || ep.WorkspaceID != workspaceID {
		return false
	}
	delete(d.endpoints, endpointID)
	return true
}

func (d *Dispatcher) ListDeliveries(workspaceID string, limit int) []Delivery {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	list := d.deliveriesByWS[workspaceID]
	out := make([]Delivery, 0, min(limit, len(list)))
	for _, del := range list {
		out = append(out, *del)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// ListAllDeliveries returns global webhook deliveries across tenants (for Admin DLQ & debugging).
func (d *Dispatcher) ListAllDeliveries(statusFilter, workspaceFilter string, limit int) []Delivery {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if limit <= 0 || limit > 200 {
		limit = 80
	}
	st := strings.ToLower(strings.TrimSpace(statusFilter))
	ws := strings.TrimSpace(workspaceFilter)
	out := make([]Delivery, 0, limit)
	for wsID, list := range d.deliveriesByWS {
		if ws != "" && wsID != ws {
			continue
		}
		for _, del := range list {
			if st != "" && st != "all" && strings.ToLower(del.Status) != st {
				continue
			}
			out = append(out, *del)
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}

// ReplayAdmin synchronously replays any tenant's recorded webhook delivery from the Admin DLQ console.
func (d *Dispatcher) ReplayAdmin(ctx context.Context, deliveryID string) (Delivery, error) {
	d.mu.RLock()
	var target *Delivery
	for _, list := range d.deliveriesByWS {
		for _, del := range list {
			if del.ID == strings.TrimSpace(deliveryID) {
				target = del
				break
			}
		}
		if target != nil {
			break
		}
	}
	if target == nil {
		d.mu.RUnlock()
		return Delivery{}, errors.New("delivery not found")
	}
	ep := d.endpoints[target.EndpointID]
	d.mu.RUnlock()
	if ep == nil {
		return Delivery{}, errors.New("webhook endpoint no longer exists")
	}
	d.attemptOnce(ctx, ep, target)
	d.mu.RLock()
	defer d.mu.RUnlock()
	return *target, nil
}

// Emit fans out an event asynchronously to all matching active workspace webhooks.
func (d *Dispatcher) Emit(workspaceID, eventType string, data map[string]any) {
	d.mu.RLock()
	matching := make([]*Endpoint, 0)
	for _, ep := range d.endpoints {
		if ep.WorkspaceID == workspaceID && ep.IsActive && matchesEvent(ep.SubscribedEvents, eventType) {
			matching = append(matching, ep)
		}
	}
	d.mu.RUnlock()
	if len(matching) == 0 {
		return
	}

	evtIDBytes := make([]byte, 8)
	_, _ = rand.Read(evtIDBytes)
	evt := Event{
		ID:          "evt_" + hex.EncodeToString(evtIDBytes),
		Type:        eventType,
		WorkspaceID: workspaceID,
		Timestamp:   time.Now().UTC(),
		Data:        data,
	}
	payloadBytes, err := json.Marshal(evt)
	if err != nil {
		return
	}

	for _, ep := range matching {
		delIDBytes := make([]byte, 8)
		_, _ = rand.Read(delIDBytes)
		now := time.Now().UTC()
		del := &Delivery{
			ID:          "whd_" + hex.EncodeToString(delIDBytes),
			EndpointID:  ep.ID,
			EndpointURL: ep.URL,
			WorkspaceID: workspaceID,
			EventType:   eventType,
			PayloadJSON: string(payloadBytes),
			Status:      "pending",
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		d.recordDelivery(del)
		select {
		case d.jobCh <- webhookJob{ep: cloneEndpoint(ep), del: del}:
		default:
			d.updateDelivery(del, 0, "failed", "webhook worker queue saturated")
		}
	}
}

// Replay manually retries a previously recorded webhook delivery synchronously.
func (d *Dispatcher) Replay(ctx context.Context, workspaceID, deliveryID string) (Delivery, error) {
	d.mu.RLock()
	var target *Delivery
	for _, del := range d.deliveriesByWS[workspaceID] {
		if del.ID == deliveryID {
			target = del
			break
		}
	}
	if target == nil {
		d.mu.RUnlock()
		return Delivery{}, errors.New("delivery not found")
	}
	ep := d.endpoints[target.EndpointID]
	d.mu.RUnlock()
	if ep == nil || !ep.IsActive {
		return Delivery{}, errors.New("webhook endpoint is paused or no longer exists")
	}

	d.attemptOnce(ctx, ep, target)
	d.mu.RLock()
	defer d.mu.RUnlock()
	return *target, nil
}

func (d *Dispatcher) recordDelivery(del *Delivery) {
	d.mu.Lock()
	defer d.mu.Unlock()
	list := append([]*Delivery{del}, d.deliveriesByWS[del.WorkspaceID]...)
	if len(list) > d.maxHistoryPerWS {
		list = list[:d.maxHistoryPerWS]
	}
	d.deliveriesByWS[del.WorkspaceID] = list
}

func (d *Dispatcher) deliverWithRetry(ep *Endpoint, del *Delivery) {
	maxAttempts := len(d.retryDelays) + 1
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(d.retryDelays[attempt-1])
			select {
			case <-d.stopCh:
				timer.Stop()
				return
			case <-timer.C:
			}
			d.mu.RLock()
			live, exists := d.endpoints[ep.ID]
			active := exists && live.IsActive
			d.mu.RUnlock()
			if !active {
				return
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		ok := d.attemptOnce(ctx, ep, del)
		cancel()
		if ok {
			d.mu.Lock()
			d.failureStreaks[ep.ID] = 0
			d.mu.Unlock()
			return
		}
	}
	d.mu.Lock()
	d.failureStreaks[ep.ID]++
	streak := d.failureStreaks[ep.ID]
	hook := d.onFailureStreak
	d.mu.Unlock()
	if hook != nil && streak >= 3 {
		hook(ep.WorkspaceID, streak, ep.URL)
	}
}

func (d *Dispatcher) attemptOnce(ctx context.Context, ep *Endpoint, del *Delivery) bool {
	if _, err := netguard.ValidateOutboundURL(ep.URL); err != nil {
		d.updateDelivery(del, 0, "failed", err.Error())
		return false
	}
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	sig := SignPayload(del.PayloadJSON, ts, ep.SigningSecret)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.URL, bytes.NewBufferString(del.PayloadJSON))
	if err != nil {
		d.updateDelivery(del, 0, "failed", err.Error())
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Send-It-Webhooks/1.0")
	req.Header.Set("X-SendIt-Event", del.EventType)
	req.Header.Set("X-SendIt-Timestamp", ts)
	req.Header.Set("X-SendIt-Signature", sig)

	resp, err := d.client.Do(req)
	if err != nil {
		d.updateDelivery(del, 0, "failed", err.Error())
		return false
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		d.updateDelivery(del, resp.StatusCode, "delivered", "")
		return true
	}
	d.updateDelivery(del, resp.StatusCode, "failed", fmt.Sprintf("receiver returned HTTP %d", resp.StatusCode))
	return false
}

func (d *Dispatcher) updateDelivery(del *Delivery, httpCode int, status, lastErr string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	del.Attempts++
	del.HTTPStatusCode = httpCode
	del.Status = status
	del.LastError = lastErr
	del.UpdatedAt = time.Now().UTC()
}

// SignPayload produces the exact HMAC-SHA256 header documented in docs/DOCS.md: "v1=<hex>".
func SignPayload(rawBody, timestamp, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "." + rawBody))
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature validates the HMAC-SHA256 signature and 5-minute replay window.
func VerifySignature(rawBody, timestamp, signatureHeader, secret string) bool {
	tsInt, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	diff := time.Now().UTC().Unix() - tsInt
	if diff < 0 {
		diff = -diff
	}
	if diff > 300 {
		return false
	}
	expected := SignPayload(rawBody, timestamp, secret)
	return hmac.Equal([]byte(signatureHeader), []byte(expected))
}

func matchesEvent(subscribed []string, eventType string) bool {
	for _, s := range subscribed {
		if s == "*" || s == eventType {
			return true
		}
	}
	return false
}
