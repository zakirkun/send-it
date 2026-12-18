package billing

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
)

type Plan struct {
	Code               string `json:"code"`
	Name               string `json:"name"`
	PriceUSDCents      int64  `json:"price_usd_cents"`
	PriceIDR           int64  `json:"price_idr"`
	IncludedEmails     int64  `json:"included_emails"`
	IncludedContacts   int64  `json:"included_contacts"`
	IncludedVerifies   int64  `json:"included_verifies"`
	OveragePer1kCents  int64  `json:"overage_per_1k_usd_cents"`
	OveragePer1kIDR    int64  `json:"overage_per_1k_idr"`
	DedicatedIPs       int    `json:"dedicated_ips"`
}

type UsageMeter struct {
	WorkspaceID      string    `json:"workspace_id"`
	PeriodMonth      string    `json:"period_month"` // YYYY-MM
	TxEmailsSent     int64     `json:"tx_emails_sent"`
	MktEmailsSent    int64     `json:"mkt_emails_sent"`
	GuardChecksRun   int64     `json:"guard_checks_run"`
	VerificationsRun int64     `json:"verifications_run"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Subscription struct {
	WorkspaceID string    `json:"workspace_id"`
	PlanCode    string    `json:"plan_code"`
	Currency    string    `json:"currency"` // IDR | USD
	Gateway     string    `json:"gateway"`  // midtrans | xendit | stripe
	Status      string    `json:"status"`   // active | grace_period | past_due
	UpdatedAt   time.Time `json:"updated_at"`
}

type InvoicePreview struct {
	PlanCode       string `json:"plan_code"`
	Currency       string `json:"currency"`
	Gateway        string `json:"gateway"`
	SubtotalMinor  int64  `json:"subtotal_minor"`
	OverageMinor   int64  `json:"overage_minor"`
	TaxLabel       string `json:"tax_label"`
	TaxMinor       int64  `json:"tax_minor"`
	TotalMinor     int64  `json:"total_minor"`
	OverageEmails  int64  `json:"overage_emails"`
}

// Catalog matches docs/BUSINESS.md canonical pricing tiers.
var Catalog = map[string]Plan{
	"free": {
		Code: "free", Name: "Free (Sandbox)",
		PriceUSDCents: 0, PriceIDR: 0,
		IncludedEmails: 3000, IncludedContacts: 500, IncludedVerifies: 100,
	},
	"starter": {
		Code: "starter", Name: "Starter",
		PriceUSDCents: 1500, PriceIDR: 229000,
		IncludedEmails: 50000, IncludedContacts: 5000, IncludedVerifies: 1000,
		OveragePer1kCents: 60, OveragePer1kIDR: 9000,
	},
	"growth": {
		Code: "growth", Name: "Growth (Pro)",
		PriceUSDCents: 4900, PriceIDR: 749000,
		IncludedEmails: 200000, IncludedContacts: 25000, IncludedVerifies: 10000,
		OveragePer1kCents: 45, OveragePer1kIDR: 7000,
	},
	"scale": {
		Code: "scale", Name: "Scale",
		PriceUSDCents: 14900, PriceIDR: 2299000,
		IncludedEmails: 1000000, IncludedContacts: 100000, IncludedVerifies: 50000,
		OveragePer1kCents: 30, OveragePer1kIDR: 4500, DedicatedIPs: 1,
	},
}

type Manager struct {
	mu                sync.RWMutex
	subs              map[string]*Subscription
	meters            map[string]*UsageMeter
	processedWebhooks map[string]time.Time
	backend           persistence.StateBackend
	saver             *persistence.DebouncedSaver
}

func NewManager() *Manager {
	return &Manager{
		subs:              make(map[string]*Subscription),
		meters:            make(map[string]*UsageMeter),
		processedWebhooks: make(map[string]time.Time),
	}
}

// GetPlan returns the billing plan definition (falling back to free if unknown).
func (m *Manager) GetPlan(planCode string) Plan {
	if p, ok := Catalog[strings.ToLower(strings.TrimSpace(planCode))]; ok {
		return p
	}
	return Catalog["free"]
}

// CheckSendQuota enforces billing standing (chargeback_frozen/past_due) and Free-plan hard stops (3,000/month).
func (m *Manager) CheckSendQuota(workspaceID string, addEmails int64) (bool, string) {
	sub := m.GetSubscription(workspaceID)
	if sub.Status == "chargeback_frozen" || sub.Status == "past_due" {
		return false, "workspace billing status is " + sub.Status
	}
	plan := m.GetPlan(sub.PlanCode)
	if sub.PlanCode == "free" && plan.IncludedEmails > 0 {
		usage := m.GetUsage(workspaceID)
		if usage.TxEmailsSent+usage.MktEmailsSent+addEmails > plan.IncludedEmails {
			return false, "Free plan monthly hard cap (3,000 emails) reached; upgrade to continue sending"
		}
	}
	return true, ""
}

// ApplyPaymentWebhook processes verified Midtrans or Stripe webhook events idempotently,
// mutating workspace subscription tier & billing standing cleanly.
func (m *Manager) ApplyPaymentWebhook(provider, eventID, workspaceID, planCode, currency, eventStatus string) (Subscription, bool, error) {
	ws := strings.TrimSpace(workspaceID)
	if ws == "" {
		return Subscription{}, false, errors.New("workspace_id is required for payment settlement")
	}
	dedupKey := strings.ToLower(strings.TrimSpace(provider)) + ":" + strings.TrimSpace(eventID)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.processedWebhooks == nil {
		m.processedWebhooks = make(map[string]time.Time)
	}
	if strings.TrimSpace(eventID) != "" {
		if _, dup := m.processedWebhooks[dedupKey]; dup {
			if existing, ok := m.subs[ws]; ok {
				return *existing, true, nil
			}
			return Subscription{WorkspaceID: ws}, true, nil
		}
		m.processedWebhooks[dedupKey] = time.Now().UTC()
	}

	sub, ok := m.subs[ws]
	if !ok {
		sub = &Subscription{
			WorkspaceID: ws,
			PlanCode:    "free",
			Currency:    "IDR",
			Gateway:     strings.ToLower(strings.TrimSpace(provider)),
			Status:      "active",
		}
		m.subs[ws] = sub
	}

	st := strings.ToLower(strings.TrimSpace(eventStatus))
	switch st {
	case "settlement", "capture", "paid", "invoice.paid", "checkout.session.completed":
		if p := strings.ToLower(strings.TrimSpace(planCode)); p != "" {
			if _, valid := Catalog[p]; valid {
				sub.PlanCode = p
			}
		}
		if cur := strings.ToUpper(strings.TrimSpace(currency)); cur == "USD" || cur == "IDR" {
			sub.Currency = cur
		}
		sub.Gateway = strings.ToLower(strings.TrimSpace(provider))
		sub.Status = "active"
	case "chargeback", "charge.dispute.created", "dispute":
		sub.Status = "chargeback_frozen"
	case "deny", "expire", "cancel", "invoice.payment_failed", "past_due":
		if sub.Status != "chargeback_frozen" {
			sub.Status = "past_due"
		}
	}
	sub.UpdatedAt = time.Now().UTC()
	m.markDirtyLocked()
	return *sub, false, nil
}

func (m *Manager) GetSubscription(workspaceID string) Subscription {
	m.mu.Lock()
	defer m.mu.Unlock()
	sub, ok := m.subs[workspaceID]
	if !ok {
		sub = &Subscription{
			WorkspaceID: workspaceID,
			PlanCode:    "starter",
			Currency:    "IDR",
			Gateway:     "midtrans",
			Status:      "active",
			UpdatedAt:   time.Now().UTC(),
		}
		m.subs[workspaceID] = sub
	}
	return *sub
}

func (m *Manager) SetSubscription(workspaceID, planCode, currency, gateway string) (Subscription, error) {
	return m.setSubscriptionInternal(workspaceID, planCode, currency, gateway, false)
}

// AdminSetSubscription allows Finance/Admin RBAC overrides even on chargeback_frozen workspaces.
func (m *Manager) AdminSetSubscription(workspaceID, planCode, currency, gateway string) (Subscription, error) {
	return m.setSubscriptionInternal(workspaceID, planCode, currency, gateway, true)
}

func (m *Manager) setSubscriptionInternal(workspaceID, planCode, currency, gateway string, adminOverride bool) (Subscription, error) {
	planCode = strings.ToLower(strings.TrimSpace(planCode))
	if _, ok := Catalog[planCode]; !ok {
		return Subscription{}, errors.New("unknown plan_code (use free, starter, growth, or scale)")
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency != "USD" {
		currency = "IDR"
	}
	gateway = strings.ToLower(strings.TrimSpace(gateway))
	if gateway == "" {
		if currency == "IDR" {
			gateway = "midtrans"
		} else {
			gateway = "stripe"
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.subs[workspaceID]; ok && existing.Status == "chargeback_frozen" && !adminOverride {
		return Subscription{}, errors.New("subscription_frozen: workspace is chargeback_frozen and cannot self-modify billing plan")
	}
	sub := &Subscription{
		WorkspaceID: workspaceID,
		PlanCode:    planCode,
		Currency:    currency,
		Gateway:     gateway,
		Status:      "active",
		UpdatedAt:   time.Now().UTC(),
	}
	m.subs[workspaceID] = sub
	m.markDirtyLocked()
	return *sub, nil
}

// SetStatus updates billing standing (active | grace_period | past_due | chargeback_frozen) atomically under lock.
func (m *Manager) SetStatus(workspaceID, status string) (Subscription, error) {
	st := strings.ToLower(strings.TrimSpace(status))
	switch st {
	case "active", "grace_period", "past_due", "chargeback_frozen":
	default:
		return Subscription{}, errors.New("invalid billing status (use active, grace_period, past_due, or chargeback_frozen)")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	sub, ok := m.subs[workspaceID]
	if !ok {
		sub = &Subscription{
			WorkspaceID: workspaceID,
			PlanCode:    "starter",
			Currency:    "IDR",
			Gateway:     "midtrans",
			Status:      st,
			UpdatedAt:   time.Now().UTC(),
		}
		m.subs[workspaceID] = sub
	} else {
		sub.Status = st
		sub.UpdatedAt = time.Now().UTC()
	}
	m.markDirtyLocked()
	return *sub, nil
}

func (m *Manager) ListAllSubscriptions() []Subscription {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Subscription, 0, len(m.subs))
	for _, s := range m.subs {
		out = append(out, *s)
	}
	return out
}

func (m *Manager) ListAllUsage() []UsageMeter {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]UsageMeter, 0, len(m.meters))
	for _, u := range m.meters {
		out = append(out, *u)
	}
	return out
}

func (m *Manager) RecordUsage(workspaceID, metric string, delta int64) {
	if delta <= 0 {
		return
	}
	month := time.Now().UTC().Format("2006-01")
	key := workspaceID + ":" + month
	m.mu.Lock()
	defer m.mu.Unlock()
	meter, ok := m.meters[key]
	if !ok {
		meter = &UsageMeter{WorkspaceID: workspaceID, PeriodMonth: month}
		m.meters[key] = meter
	}
	switch metric {
	case "tx":
		meter.TxEmailsSent += delta
	case "mkt":
		meter.MktEmailsSent += delta
	case "guard_check":
		meter.GuardChecksRun += delta
	case "verify":
		meter.VerificationsRun += delta
	}
	meter.UpdatedAt = time.Now().UTC()
	m.markDirtyLocked()
}

func (m *Manager) GetUsage(workspaceID string) UsageMeter {
	month := time.Now().UTC().Format("2006-01")
	key := workspaceID + ":" + month
	m.mu.RLock()
	defer m.mu.RUnlock()
	if meter, ok := m.meters[key]; ok {
		return *meter
	}
	return UsageMeter{WorkspaceID: workspaceID, PeriodMonth: month, UpdatedAt: time.Now().UTC()}
}

// CalculateInvoice computes plan subtotal + overage + Indonesia effective 11% PPN (PMK 131/2024: 12% x 11/12).
func (m *Manager) CalculateInvoice(workspaceID string) InvoicePreview {
	sub := m.GetSubscription(workspaceID)
	usage := m.GetUsage(workspaceID)
	plan := Catalog[sub.PlanCode]

	totalEmails := usage.TxEmailsSent + usage.MktEmailsSent
	var overageEmails int64
	if totalEmails > plan.IncludedEmails {
		overageEmails = totalEmails - plan.IncludedEmails
	}
	overageBlocks := int64(math.Ceil(float64(overageEmails) / 1000.0))

	var subtotal, overage int64
	var taxLabel string
	var tax int64

	if sub.Currency == "IDR" {
		subtotal = plan.PriceIDR
		overage = overageBlocks * plan.OveragePer1kIDR
		taxLabel = "PPN 11% Effective (PMK 131/2024: 12% x 11/12 DPP Nilai Lain)"
		// Exact PMK 131/2024 calculation: 12% * (11/12 * base) = 11%
		base := subtotal + overage
		tax = int64(math.Round(float64(base) * 0.11))
	} else {
		subtotal = plan.PriceUSDCents
		overage = overageBlocks * plan.OveragePer1kCents
		taxLabel = "Stripe Tax (calculated by customer jurisdiction)"
		tax = 0
	}

	return InvoicePreview{
		PlanCode:      sub.PlanCode,
		Currency:      sub.Currency,
		Gateway:       sub.Gateway,
		SubtotalMinor: subtotal,
		OverageMinor:  overage,
		TaxLabel:      taxLabel,
		TaxMinor:      tax,
		TotalMinor:    subtotal + overage + tax,
		OverageEmails: overageEmails,
	}
}

// VerifyMidtransSignature validates Midtrans SHA-512 webhook signature:
// SHA512(order_id + status_code + gross_amount + server_key)
func VerifyMidtransSignature(orderID, statusCode, grossAmount, serverKey, providedSig string) bool {
	if strings.TrimSpace(serverKey) == "" || strings.TrimSpace(providedSig) == "" {
		return false
	}
	sum := sha512.Sum512([]byte(orderID + statusCode + grossAmount + serverKey))
	expected := hex.EncodeToString(sum[:])
	return hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(providedSig))), []byte(expected))
}

// VerifyStripeSignature validates Stripe webhook HMAC-SHA256 header ("t=<ts>,v1=<hex>[,v1=<hex2>]")
// with a 5-minute replay-attack window and multi-v1 key-rotation support.
func VerifyStripeSignature(rawBody, sigHeader, webhookSecret string) bool {
	if strings.TrimSpace(webhookSecret) == "" || strings.TrimSpace(sigHeader) == "" {
		return false
	}
	var ts string
	var v1Sigs []string
	for _, part := range strings.Split(sigHeader, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		if kv[0] == "t" {
			ts = strings.TrimSpace(kv[1])
		} else if kv[0] == "v1" && strings.TrimSpace(kv[1]) != "" {
			v1Sigs = append(v1Sigs, strings.TrimSpace(kv[1]))
		}
	}
	if ts == "" || len(v1Sigs) == 0 {
		return false
	}
	tsInt, err := strconv.ParseInt(ts, 10, 64)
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
	mac := hmac.New(sha256.New, []byte(webhookSecret))
	mac.Write([]byte(ts + "." + rawBody))
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, sig := range v1Sigs {
		if hmac.Equal([]byte(strings.ToLower(sig)), []byte(expected)) {
			return true
		}
	}
	return false
}
