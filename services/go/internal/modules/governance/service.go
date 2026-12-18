package governance

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/persistence"
)

// --- 1. Emergency Kill Switches ---

type KillSwitch struct {
	Key             string    `json:"key"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	Category        string    `json:"category"` // traffic | failover | mx_scope
	Active          bool      `json:"active"`
	TargetDomains   []string  `json:"target_domains,omitempty"`
	RequireFourEyes bool      `json:"require_four_eyes"`
	Reason          string    `json:"reason,omitempty"`
	TicketRef       string    `json:"ticket_ref,omitempty"`
	UpdatedBy       string    `json:"updated_by,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// --- 2. Feature Flags & Per-Tenant Quota Overrides ---

type FeatureFlag struct {
	Key              string    `json:"key"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	Enabled          bool      `json:"enabled"`
	GlobalRollout    bool      `json:"global_rollout"`
	TargetWorkspaces []string  `json:"target_workspaces,omitempty"`
	TargetTiers      []string  `json:"target_tiers,omitempty"`
	TargetPlans      []string  `json:"target_plans,omitempty"`
	PrerequisiteKey  string    `json:"prerequisite_key,omitempty"`
	TicketRef        string    `json:"ticket_ref"`
	UpdatedBy        string    `json:"updated_by,omitempty"`
	UpdatedAt        time.Time `json:"updated_at"`
	IsStale          bool      `json:"is_stale"`
}

type QuotaOverride struct {
	WorkspaceID    string    `json:"workspace_id"`
	DailySendCap   int       `json:"daily_send_cap"`
	BurstPerSecond int       `json:"burst_per_second"`
	MaxBatchSize   int       `json:"max_batch_size"`
	TicketRef      string    `json:"ticket_ref"`
	Reason         string    `json:"reason"`
	CreatedBy      string    `json:"created_by"`
	ExpiresAt      time.Time `json:"expires_at"`
	CreatedAt      time.Time `json:"created_at"`
}

// --- 3. Send-It Guard Policy Studio (Live Rules + Shadow Dry-Run Mode) ---

type GuardThresholds struct {
	QuarantineSpamScore float64   `json:"quarantine_spam_score"`
	BlockSpamScore      float64   `json:"block_spam_score"`
	QuarantineAIPhish   float64   `json:"quarantine_ai_phish"`
	BlockAIPhish        float64   `json:"block_ai_phish"`
	UpdatedBy           string    `json:"updated_by,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type GuardRule struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	MatchField     string         `json:"match_field"` // subject | body | from_domain | any
	Pattern        string         `json:"pattern"`
	Action         string         `json:"action"` // quarantine | block
	Mode           string         `json:"mode"`   // shadow | enforce
	ScoreBoost     float64        `json:"score_boost"`
	Enabled        bool           `json:"enabled"`
	HitCount       int64          `json:"hit_count"`
	ShadowHitCount int64          `json:"shadow_hit_count"`
	CreatedBy      string         `json:"created_by"`
	UpdatedAt      time.Time      `json:"updated_at"`
	compiled       *regexp.Regexp `json:"-"`
}

type ShadowHit struct {
	ID          string    `json:"id"`
	RuleID      string    `json:"rule_id"`
	RuleName    string    `json:"rule_name"`
	WorkspaceID string    `json:"workspace_id"`
	From        string    `json:"from"`
	Subject     string    `json:"subject"`
	WouldAction string    `json:"would_action"`
	RecordedAt  time.Time `json:"recorded_at"`
}

type RuleEvaluation struct {
	MatchedEnforce bool
	Action         string
	RuleName       string
	ScoreBoost     float64
	ShadowMatched  []string
}

// --- 4. Maker-Checker (Four-Eyes Approval Queue) ---

type ApprovalRequest struct {
	ID                 string         `json:"id"`
	ActionType         string         `json:"action_type"` // killswitch.toggle | guard_rule.enforce | suppression.delist | billing.override | workspace.unfreeze | rbac.elevate
	TargetResource     string         `json:"target_resource"`
	Summary            string         `json:"summary"`
	TicketRef          string         `json:"ticket_ref"`
	Reason             string         `json:"reason"`
	BeforeSnapshot     map[string]any `json:"before_snapshot,omitempty"`
	AfterPayload       map[string]any `json:"after_payload"`
	MakerEmail         string         `json:"maker_email"`
	CheckerEmail       string         `json:"checker_email,omitempty"`
	CheckerNote        string         `json:"checker_note,omitempty"`
	Status             string         `json:"status"` // pending_approval | approved_executed | rejected | expired
	CreatedAt          time.Time      `json:"created_at"`
	ExpiresAt          time.Time      `json:"expires_at"`
	ResolvedAt         *time.Time     `json:"resolved_at,omitempty"`
}

// Manager coordinates Wave 2 SRE Kill Switches, Feature Flags/Quotas, Guard Policy Studio, and Four-Eyes Approvals.
type Manager struct {
	mu           sync.RWMutex
	killSwitches map[string]*KillSwitch
	flags        map[string]*FeatureFlag
	quotas       map[string]*QuotaOverride
	thresholds   GuardThresholds
	rules        map[string]*GuardRule
	shadowHits   []ShadowHit
	approvals    map[string]*ApprovalRequest
	backend      persistence.StateBackend
	saver        *persistence.DebouncedSaver
}

func NewManager() *Manager {
	m := &Manager{
		killSwitches: make(map[string]*KillSwitch),
		flags:        make(map[string]*FeatureFlag),
		quotas:       make(map[string]*QuotaOverride),
		rules:        make(map[string]*GuardRule),
		shadowHits:   make([]ShadowHit, 0, 100),
		approvals:    make(map[string]*ApprovalRequest),
	}
	m.seedDefaults()
	return m
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (m *Manager) seedDefaults() {
	now := time.Now().UTC()

	// Permanent Operational Kill Switches (all safely OFF by default; exempt from stale cleanup)
	ksSeed := []KillSwitch{
		{
			Key: "pause_all_broadcast", Name: "Pause All Broadcast / Marketing Traffic",
			Description: "Instantly halts marketing/broadcast campaigns while keeping transactional OTP & receipt mail flowing.",
			Category: "traffic", Active: false, RequireFourEyes: false, UpdatedAt: now,
		},
		{
			Key: "force_global_ses_failover", Name: "Force Global AWS SES Failover",
			Description: "Reroutes all outbound Native Linux KumoMTA egress to AWS SES failover during IP/network incidents.",
			Category: "failover", Active: false, RequireFourEyes: true, UpdatedAt: now,
		},
		{
			Key: "pause_all_outbound", Name: "Global Outbound Emergency Brake",
			Description: "Hard-stops ALL outbound API & SMTP delivery globally across every workspace (requires Four-Eyes).",
			Category: "traffic", Active: false, RequireFourEyes: true, UpdatedAt: now,
		},
		{
			Key: "pause_target_mx", Name: "Scoped Target MX Pause",
			Description: "Defers outbound messages destined to specific recipient domains (e.g. outlook.com) during SNDS/RBL triage.",
			Category: "mx_scope", Active: false, TargetDomains: []string{}, RequireFourEyes: false, UpdatedAt: now,
		},
	}
	for i := range ksSeed {
		cp := ksSeed[i]
		m.killSwitches[cp.Key] = &cp
	}

	// Seeded Feature Flags
	flagSeed := []FeatureFlag{
		{
			Key: "ai_phishing_adjudicator_v2", Name: "AI Phishing Adjudicator v2 (Bilingual ID/EN)",
			Description: "Enables contextual LLM quarantine triage for Indonesian & English phishing lures.",
			Enabled: true, GlobalRollout: true, TicketRef: "OPS-101", UpdatedBy: "system", UpdatedAt: now,
		},
		{
			Key: "dedicated_ip_auto_warmup", Name: "Automated 30-Day IP Warmup Overflow",
			Description: "Automatically overflows dedicated IP traffic to shared warm pool when daily ISP cap is reached.",
			Enabled: true, GlobalRollout: false, TargetPlans: []string{"growth", "scale"}, TargetTiers: []string{"T3", "T4"},
			TicketRef: "OPS-102", UpdatedBy: "system", UpdatedAt: now,
		},
		{
			Key: "inbound_mime_routing", Name: "Inbound MIME Parser & Webhook Routing",
			Description: "Allows workspaces to ingest reply-to inbound emails as parsed JSON webhooks.",
			Enabled: true, GlobalRollout: false, TargetWorkspaces: []string{"ws_demo_01"},
			TicketRef: "OPS-103", UpdatedBy: "system", UpdatedAt: now,
		},
		{
			Key: "bimi_vmc_enforcement", Name: "BIMI & VMC Certificate Verification",
			Description: "Validates SVG Tiny PS logos and Verified Mark Certificates during domain onboarding.",
			Enabled: false, GlobalRollout: false, PrerequisiteKey: "ai_phishing_adjudicator_v2",
			TicketRef: "OPS-104", UpdatedBy: "system", UpdatedAt: now.AddDate(0, 0, -95), // Illustrates stale-flag warning
		},
	}
	for i := range flagSeed {
		cp := flagSeed[i]
		m.flags[cp.Key] = &cp
	}

	// Default Guard Policy Studio Thresholds & Seeded Shadow/Enforce Rules
	m.thresholds = GuardThresholds{
		QuarantineSpamScore: 5.5,
		BlockSpamScore:      8.5,
		QuarantineAIPhish:   0.55,
		BlockAIPhish:        0.85,
		UpdatedBy:           "system",
		UpdatedAt:           now,
	}

	_, _ = m.CreateGuardRule(GuardRule{
		ID: "rule_id_pinjol_lure", Name: "ID Illegal Loan / Pinjol Lure (Shadow)",
		MatchField: "any", Pattern: `(?i)(dana\s+cair\s+tanpa\s+syarat|pinjol\s+langsung\s+cair|slot\s+gacor\s+maxwin)`,
		Action: "block", Mode: "shadow", ScoreBoost: 4.5, Enabled: true, CreatedBy: "system",
	})
	_, _ = m.CreateGuardRule(GuardRule{
		ID: "rule_id_bank_spoof", Name: "ID Urgent Bank Block Phish (Shadow)",
		MatchField: "subject", Pattern: `(?i)(rekening\s+anda\s+diblokir|tarif\s+transfer\s+baru\s+rp\s*150\.000)`,
		Action: "quarantine", Mode: "shadow", ScoreBoost: 3.5, Enabled: true, CreatedBy: "system",
	})
}

// --- Kill Switch Methods ---

func cloneKillSwitch(ks *KillSwitch) KillSwitch {
	if ks == nil {
		return KillSwitch{}
	}
	cp := *ks
	if ks.TargetDomains != nil {
		cp.TargetDomains = append([]string(nil), ks.TargetDomains...)
	}
	return cp
}

func cloneFlag(f *FeatureFlag) FeatureFlag {
	if f == nil {
		return FeatureFlag{}
	}
	cp := *f
	if f.TargetWorkspaces != nil {
		cp.TargetWorkspaces = append([]string(nil), f.TargetWorkspaces...)
	}
	if f.TargetTiers != nil {
		cp.TargetTiers = append([]string(nil), f.TargetTiers...)
	}
	if f.TargetPlans != nil {
		cp.TargetPlans = append([]string(nil), f.TargetPlans...)
	}
	return cp
}

func cloneAnyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		switch tv := v.(type) {
		case []string:
			dst[k] = append([]string(nil), tv...)
		case []any:
			cp := make([]any, len(tv))
			copy(cp, tv)
			dst[k] = cp
		case map[string]any:
			dst[k] = cloneAnyMap(tv)
		default:
			dst[k] = v
		}
	}
	return dst
}

func cloneApproval(a *ApprovalRequest) ApprovalRequest {
	if a == nil {
		return ApprovalRequest{}
	}
	cp := *a
	cp.BeforeSnapshot = cloneAnyMap(a.BeforeSnapshot)
	cp.AfterPayload = cloneAnyMap(a.AfterPayload)
	if a.ResolvedAt != nil {
		t := *a.ResolvedAt
		cp.ResolvedAt = &t
	}
	return cp
}

func (m *Manager) ListKillSwitches() []KillSwitch {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]KillSwitch, 0, len(m.killSwitches))
	for _, ks := range m.killSwitches {
		out = append(out, cloneKillSwitch(ks))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func (m *Manager) GetKillSwitch(key string) (KillSwitch, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ks, ok := m.killSwitches[strings.TrimSpace(key)]
	if !ok {
		return KillSwitch{}, false
	}
	return cloneKillSwitch(ks), true
}

func (m *Manager) ActiveKillSwitchCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := 0
	for _, ks := range m.killSwitches {
		if ks.Active {
			n++
		}
	}
	return n
}

func (m *Manager) SetKillSwitch(key string, active bool, targetDomains []string, reason, ticketRef, actor string) (KillSwitch, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ks, ok := m.killSwitches[strings.TrimSpace(key)]
	if !ok {
		return KillSwitch{}, errors.New("unknown kill switch key")
	}
	ks.Active = active
	if targetDomains != nil {
		cleaned := make([]string, 0, len(targetDomains))
		for _, d := range targetDomains {
			dom := strings.ToLower(strings.TrimSpace(d))
			if dom != "" {
				cleaned = append(cleaned, dom)
			}
		}
		ks.TargetDomains = cleaned
	}
	ks.Reason = strings.TrimSpace(reason)
	ks.TicketRef = strings.TrimSpace(ticketRef)
	ks.UpdatedBy = actor
	ks.UpdatedAt = time.Now().UTC()
	m.markDirtyLocked()
	return cloneKillSwitch(ks), nil
}

// CheckSendAllowed evaluates live emergency kill switches on every outbound message.
func (m *Manager) CheckSendAllowed(streamType string, recipients []string) (blocked bool, switchKey, reason string, forceSES bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if ks := m.killSwitches["force_global_ses_failover"]; ks != nil && ks.Active {
		forceSES = true
	}
	if ks := m.killSwitches["pause_all_outbound"]; ks != nil && ks.Active {
		return true, ks.Key, nonEmpty(ks.Reason, "Global outbound emergency brake is active"), forceSES
	}
	if strings.EqualFold(streamType, "broadcast") {
		if ks := m.killSwitches["pause_all_broadcast"]; ks != nil && ks.Active {
			return true, ks.Key, nonEmpty(ks.Reason, "All broadcast/marketing traffic is temporarily paused by SRE"), forceSES
		}
	}
	if ks := m.killSwitches["pause_target_mx"]; ks != nil && ks.Active && len(ks.TargetDomains) > 0 {
		for _, recip := range recipients {
			parts := strings.Split(strings.ToLower(strings.TrimSpace(recip)), "@")
			if len(parts) != 2 {
				continue
			}
			dom := parts[1]
			for _, blockedDom := range ks.TargetDomains {
				if dom == blockedDom || strings.HasSuffix(dom, "."+blockedDom) {
					return true, ks.Key, nonEmpty(ks.Reason, "Delivery to destination MX '"+dom+"' is paused by Deliverability Ops"), forceSES
				}
			}
		}
	}
	return false, "", "", forceSES
}

// --- Feature Flags & Quota Overrides ---

func (m *Manager) ListFlags() []FeatureFlag {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cutoff := time.Now().UTC().AddDate(0, 0, -90)
	out := make([]FeatureFlag, 0, len(m.flags))
	for _, f := range m.flags {
		cp := cloneFlag(f)
		cp.IsStale = cp.UpdatedAt.Before(cutoff)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func (m *Manager) UpsertFlag(flag FeatureFlag, actor string) (FeatureFlag, error) {
	flag.Key = strings.ToLower(strings.TrimSpace(flag.Key))
	if flag.Key == "" || strings.TrimSpace(flag.Name) == "" {
		return FeatureFlag{}, errors.New("flag key and name are required")
	}
	if strings.TrimSpace(flag.TicketRef) == "" {
		return FeatureFlag{}, errors.New("ticket_ref is required for feature flag governance")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if flag.PrerequisiteKey != "" && flag.Enabled {
		prereq, ok := m.flags[flag.PrerequisiteKey]
		if !ok || !prereq.Enabled {
			return FeatureFlag{}, errors.New("prerequisite flag '" + flag.PrerequisiteKey + "' must be enabled first")
		}
	}
	flag.UpdatedBy = actor
	flag.UpdatedAt = time.Now().UTC()
	flag.IsStale = false
	cp := flag
	m.flags[cp.Key] = &cp
	m.markDirtyLocked()
	return cp, nil
}

func (m *Manager) EvaluateFlag(key, workspaceID, trustTier, planCode string) (bool, string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	f, ok := m.flags[strings.ToLower(strings.TrimSpace(key))]
	if !ok {
		return false, "flag_not_found"
	}
	if !f.Enabled {
		return false, "flag_disabled"
	}
	if f.PrerequisiteKey != "" {
		if prereq, ok := m.flags[f.PrerequisiteKey]; !ok || !prereq.Enabled {
			return false, "prerequisite_disabled:" + f.PrerequisiteKey
		}
	}
	if f.GlobalRollout {
		return true, "global_rollout"
	}
	for _, ws := range f.TargetWorkspaces {
		if strings.EqualFold(ws, workspaceID) {
			return true, "workspace_targeted"
		}
	}
	for _, tier := range f.TargetTiers {
		if strings.EqualFold(tier, trustTier) {
			return true, "trust_tier_targeted"
		}
	}
	for _, plan := range f.TargetPlans {
		if strings.EqualFold(plan, planCode) {
			return true, "plan_targeted"
		}
	}
	return false, "not_in_target_cohort"
}

func (m *Manager) ListQuotaOverrides() []QuotaOverride {
	m.mu.RLock()
	defer m.mu.RUnlock()
	now := time.Now().UTC()
	out := make([]QuotaOverride, 0, len(m.quotas))
	for _, q := range m.quotas {
		if q.ExpiresAt.After(now) {
			out = append(out, *q)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].WorkspaceID < out[j].WorkspaceID })
	return out
}

func (m *Manager) SetQuotaOverride(q QuotaOverride, actor string) (QuotaOverride, error) {
	q.WorkspaceID = strings.TrimSpace(q.WorkspaceID)
	if q.WorkspaceID == "" || strings.TrimSpace(q.TicketRef) == "" {
		return QuotaOverride{}, errors.New("workspace_id and ticket_ref are required")
	}
	if q.DailySendCap <= 0 && q.BurstPerSecond <= 0 && q.MaxBatchSize <= 0 {
		return QuotaOverride{}, errors.New("at least one positive quota cap must be provided")
	}
	now := time.Now().UTC()
	if q.ExpiresAt.IsZero() || q.ExpiresAt.Before(now) {
		q.ExpiresAt = now.Add(7 * 24 * time.Hour)
	}
	q.CreatedBy = actor
	q.CreatedAt = now
	cp := q
	m.mu.Lock()
	m.quotas[cp.WorkspaceID] = &cp
	m.markDirtyLocked()
	m.mu.Unlock()
	return cp, nil
}

func (m *Manager) DeleteQuotaOverride(workspaceID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	ws := strings.TrimSpace(workspaceID)
	if _, ok := m.quotas[ws]; !ok {
		return false
	}
	delete(m.quotas, ws)
	m.markDirtyLocked()
	return true
}

func (m *Manager) GetActiveQuotaOverride(workspaceID string) (QuotaOverride, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	q, ok := m.quotas[strings.TrimSpace(workspaceID)]
	if !ok || time.Now().UTC().After(q.ExpiresAt) {
		return QuotaOverride{}, false
	}
	return *q, true
}

// --- Guard Policy Studio Methods ---

func (m *Manager) GetThresholds() GuardThresholds {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.thresholds
}

func (m *Manager) UpdateThresholds(t GuardThresholds, actor string) (GuardThresholds, error) {
	if t.QuarantineSpamScore <= 0 || t.BlockSpamScore <= t.QuarantineSpamScore {
		return GuardThresholds{}, errors.New("block_spam_score must be greater than quarantine_spam_score")
	}
	if t.QuarantineAIPhish <= 0 || t.BlockAIPhish <= t.QuarantineAIPhish || t.BlockAIPhish > 1.0 {
		return GuardThresholds{}, errors.New("AI phish thresholds must satisfy 0 < quarantine < block <= 1.0")
	}
	t.UpdatedBy = actor
	t.UpdatedAt = time.Now().UTC()
	m.mu.Lock()
	m.thresholds = t
	m.markDirtyLocked()
	m.mu.Unlock()
	return t, nil
}

func (m *Manager) ListGuardRules() []GuardRule {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]GuardRule, 0, len(m.rules))
	for _, r := range m.rules {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (m *Manager) CreateGuardRule(rule GuardRule) (GuardRule, error) {
	if strings.TrimSpace(rule.Name) == "" || strings.TrimSpace(rule.Pattern) == "" {
		return GuardRule{}, errors.New("rule name and regex pattern are required")
	}
	re, err := regexp.Compile(rule.Pattern)
	if err != nil {
		return GuardRule{}, errors.New("invalid regex pattern: " + err.Error())
	}
	if rule.ID == "" {
		rule.ID = newID("rule")
	}
	switch strings.ToLower(strings.TrimSpace(rule.MatchField)) {
	case "subject", "body", "from_domain", "any":
		rule.MatchField = strings.ToLower(strings.TrimSpace(rule.MatchField))
	default:
		rule.MatchField = "any"
	}
	if strings.ToLower(strings.TrimSpace(rule.Action)) == "block" {
		rule.Action = "block"
	} else {
		rule.Action = "quarantine"
	}
	if strings.ToLower(strings.TrimSpace(rule.Mode)) == "enforce" {
		rule.Mode = "enforce"
	} else {
		rule.Mode = "shadow"
	}
	rule.UpdatedAt = time.Now().UTC()
	rule.compiled = re

	cp := rule
	m.mu.Lock()
	if cp.ID == "" {
		cp.ID = newID("rule")
	} else if _, exists := m.rules[cp.ID]; exists {
		cp.ID = newID("rule")
	}
	m.rules[cp.ID] = &cp
	m.mu.Unlock()
	return cp, nil
}

func (m *Manager) UpdateGuardRuleMode(ruleID, mode string, enabled *bool) (GuardRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rules[strings.TrimSpace(ruleID)]
	if !ok {
		return GuardRule{}, errors.New("guard rule not found")
	}
	if mode != "" {
		cleanMode := strings.ToLower(strings.TrimSpace(mode))
		if cleanMode != "shadow" && cleanMode != "enforce" {
			return GuardRule{}, errors.New("mode must be shadow or enforce")
		}
		r.Mode = cleanMode
	}
	if enabled != nil {
		r.Enabled = *enabled
	}
	r.UpdatedAt = time.Now().UTC()
	return *r, nil
}

func (m *Manager) DeleteGuardRule(ruleID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rules[strings.TrimSpace(ruleID)]; !ok {
		return false
	}
	delete(m.rules, strings.TrimSpace(ruleID))
	return true
}

func (m *Manager) ListShadowHits(limit int) []ShadowHit {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	n := len(m.shadowHits)
	if n > limit {
		n = limit
	}
	out := make([]ShadowHit, n)
	copy(out, m.shadowHits[:n])
	return out
}

func (m *Manager) TotalShadowHits() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.shadowHits)
}

// EvaluateCustomRules runs all enabled Guard Policy Studio rules against an outbound email.
// Shadow rules log dry-run matches without altering delivery; Enforce rules escalate verdict.
func (m *Manager) EvaluateCustomRules(workspaceID, from, subject, textBody, htmlBody string) RuleEvaluation {
	m.mu.Lock()
	defer m.mu.Unlock()

	fromDom := ""
	if at := strings.LastIndex(from, "@"); at >= 0 {
		fromDom = strings.TrimRight(strings.ToLower(strings.TrimSpace(from[at+1:])), ">")
	}
	combinedBody := textBody + "\n" + htmlBody
	combinedAll := from + "\n" + subject + "\n" + combinedBody

	ruleIDs := make([]string, 0, len(m.rules))
	for id := range m.rules {
		ruleIDs = append(ruleIDs, id)
	}
	sort.Strings(ruleIDs)

	var res RuleEvaluation
	for _, id := range ruleIDs {
		r := m.rules[id]
		if !r.Enabled || r.compiled == nil {
			continue
		}
		var target string
		switch r.MatchField {
		case "subject":
			target = subject
		case "body":
			target = combinedBody
		case "from_domain":
			target = fromDom
		default:
			target = combinedAll
		}
		if !r.compiled.MatchString(target) {
			continue
		}
		if r.Mode == "shadow" {
			r.ShadowHitCount++
			res.ShadowMatched = append(res.ShadowMatched, r.Name)
			hit := ShadowHit{
				ID:          newID("shw"),
				RuleID:      r.ID,
				RuleName:    r.Name,
				WorkspaceID: workspaceID,
				From:        from,
				Subject:     subject,
				WouldAction: r.Action,
				RecordedAt:  time.Now().UTC(),
			}
			m.shadowHits = append([]ShadowHit{hit}, m.shadowHits...)
			if len(m.shadowHits) > 100 {
				m.shadowHits = m.shadowHits[:100]
			}
			continue
		}
		// Enforce mode
		r.HitCount++
		if !res.MatchedEnforce || r.Action == "block" {
			res.MatchedEnforce = true
			res.Action = r.Action
			res.RuleName = r.Name
			res.ScoreBoost = r.ScoreBoost
		}
	}
	return res
}

// --- Maker-Checker (Four-Eyes Approval Queue) ---

func (m *Manager) CreateApproval(req ApprovalRequest) (ApprovalRequest, error) {
	if strings.TrimSpace(req.ActionType) == "" || strings.TrimSpace(req.MakerEmail) == "" {
		return ApprovalRequest{}, errors.New("action_type and maker_email are required")
	}
	if strings.TrimSpace(req.Reason) == "" {
		return ApprovalRequest{}, errors.New("justification reason is required for Four-Eyes approval")
	}
	now := time.Now().UTC()
	req.ID = newID("apr")
	req.Status = "pending_approval"
	req.CreatedAt = now
	if req.ExpiresAt.IsZero() {
		req.ExpiresAt = now.Add(24 * time.Hour)
	}
	cp := cloneApproval(&req)
	m.mu.Lock()
	m.approvals[cp.ID] = &cp
	m.mu.Unlock()
	return cloneApproval(&cp), nil
}

// GetApproval returns a deep copy of a single Four-Eyes approval request.
func (m *Manager) GetApproval(approvalID string) (ApprovalRequest, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.approvals[strings.TrimSpace(approvalID)]
	if !ok {
		return ApprovalRequest{}, false
	}
	return cloneApproval(a), true
}

func (m *Manager) ListApprovals(statusFilter string) []ApprovalRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	st := strings.ToLower(strings.TrimSpace(statusFilter))
	out := make([]ApprovalRequest, 0, len(m.approvals))
	for _, a := range m.approvals {
		if a.Status == "pending_approval" && now.After(a.ExpiresAt) {
			a.Status = "expired"
		}
		if st != "" && st != "all" && strings.ToLower(a.Status) != st {
			continue
		}
		out = append(out, cloneApproval(a))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (m *Manager) PendingApprovalCount() int {
	return len(m.ListApprovals("pending_approval"))
}

// Approve validates strict Segregation of Duties (checker != maker) and 24h TTL before marking executed.
func (m *Manager) Approve(approvalID, checkerEmail, note string) (ApprovalRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.approvals[strings.TrimSpace(approvalID)]
	if !ok {
		return ApprovalRequest{}, errors.New("approval request not found")
	}
	now := time.Now().UTC()
	if a.Status != "pending_approval" {
		return ApprovalRequest{}, errors.New("approval request is already " + a.Status)
	}
	if now.After(a.ExpiresAt) {
		a.Status = "expired"
		return ApprovalRequest{}, errors.New("approval_expired: request exceeded 24h TTL")
	}
	if strings.EqualFold(strings.TrimSpace(a.MakerEmail), strings.TrimSpace(checkerEmail)) {
		return ApprovalRequest{}, errors.New("self_approval_forbidden: Maker cannot approve their own Four-Eyes request")
	}
	a.Status = "approved_executed"
	a.CheckerEmail = strings.TrimSpace(checkerEmail)
	a.CheckerNote = strings.TrimSpace(note)
	a.ResolvedAt = &now
	return cloneApproval(a), nil
}

func (m *Manager) Reject(approvalID, checkerEmail, note string) (ApprovalRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.approvals[strings.TrimSpace(approvalID)]
	if !ok {
		return ApprovalRequest{}, errors.New("approval request not found")
	}
	if a.Status != "pending_approval" {
		return ApprovalRequest{}, errors.New("approval request is already " + a.Status)
	}
	now := time.Now().UTC()
	a.Status = "rejected"
	a.CheckerEmail = strings.TrimSpace(checkerEmail)
	a.CheckerNote = strings.TrimSpace(note)
	a.ResolvedAt = &now
	return cloneApproval(a), nil
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}
