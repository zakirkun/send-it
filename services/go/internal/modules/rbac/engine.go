package rbac

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

type PermissionDef struct {
	Code        string `json:"code"`
	Module      string `json:"module"`
	Description string `json:"description"`
	StepUpMFA   bool   `json:"step_up_mfa"`
}

// Canonical granular permissions for Send-It's Internal Admin Panel.
var AllPermissions = []PermissionDef{
	{Code: "admin:overview:read", Module: "Overview", Description: "View executive platform operations KPIs"},
	{Code: "admin:domains:read", Module: "Domains", Description: "Inspect customer domain onboarding queue"},
	{Code: "admin:domains:approve", Module: "Domains", Description: "Approve, reject, or override DNS on customer domains"},
	{Code: "admin:domains:suspend", Module: "Domains", Description: "Emergency suspend active sending domains", StepUpMFA: true},
	{Code: "admin:mailboxes:read", Module: "Mailboxes", Description: "Inspect hosted customer mailboxes, storage quotas, and inbound spam metrics"},
	{Code: "admin:mailboxes:manage", Module: "Mailboxes", Description: "Suspend/reactivate hosted mailboxes and adjust storage quotas", StepUpMFA: true},
	{Code: "admin:kyc:read", Module: "Trust & Safety", Description: "View Tenant KYC applications, signup fraud scores, and brand lookalikes"},
	{Code: "admin:kyc:decide", Module: "Trust & Safety", Description: "Approve/graduate Trust Tiers or reject & ban fraudulent KYC signups", StepUpMFA: true},
	{Code: "admin:guard:read", Module: "Trust & Safety", Description: "Inspect global quarantine and abuse signals"},
	{Code: "admin:guard:adjudicate", Module: "Trust & Safety", Description: "Run AI adjudication, release or block quarantine"},
	{Code: "admin:guard:unfreeze", Module: "Trust & Safety", Description: "Unfreeze circuit-breaker locked workspaces", StepUpMFA: true},
	{Code: "admin:guard_rules:read", Module: "Trust & Safety", Description: "Inspect Guard Policy Studio rules, shadow hits, and global suppressions"},
	{Code: "admin:guard_rules:manage", Module: "Trust & Safety", Description: "Edit Guard rules, flip shadow->enforce, and delist non-trap suppressions", StepUpMFA: true},
	{Code: "admin:tenants:read", Module: "Tenants", Description: "View tenant workspaces and Trust Scores"},
	{Code: "admin:tenants:write", Module: "Tenants", Description: "Adjust tenant Trust Tiers and daily caps"},
	{Code: "admin:tenants:impersonate", Module: "Tenants", Description: "Launch time-boxed JIT tenant impersonation", StepUpMFA: true},
	{Code: "admin:trace:read", Module: "Support", Description: "Search global message trace, SMTP diagnostics, and webhook DLQ"},
	{Code: "admin:webhooks:replay", Module: "Support", Description: "Replay failed customer webhooks or pause broken endpoints"},
	{Code: "admin:mta:read", Module: "Infrastructure", Description: "Inspect KumoMTA IP pools, warmup, and RBL status"},
	{Code: "admin:mta:manage", Module: "Infrastructure", Description: "Provision IPs, advance warmup, drain to SES", StepUpMFA: true},
	{Code: "admin:queues:read", Module: "Infrastructure", Description: "Inspect live KumoMTA queues, traffic shaping, Postmaster & SNDS radar"},
	{Code: "admin:queues:mutate", Module: "Infrastructure", Description: "Suspend/flush/drop KumoMTA queues and live-edit MX traffic shaping", StepUpMFA: true},
	{Code: "admin:killswitch:read", Module: "SRE", Description: "Inspect emergency kill switches, feature flags, and quota overrides"},
	{Code: "admin:killswitch:execute", Module: "SRE", Description: "Execute emergency kill switches and manage feature flags or quotas", StepUpMFA: true},
	{Code: "admin:billing:read", Module: "Finance", Description: "View revenue, usage meters, and invoices"},
	{Code: "admin:billing:manage", Module: "Finance", Description: "Override subscriptions and export Coretax e-Faktur", StepUpMFA: true},
	{Code: "admin:audit:read", Module: "Security", Description: "Inspect immutable SHA-256 audit chain"},
	{Code: "admin:audit:verify", Module: "Security", Description: "Verify cryptographic SHA-256 audit chain integrity"},
	{Code: "admin:rbac:read", Module: "Governance", Description: "View dynamic roles, menus, and admin accounts"},
	{Code: "admin:rbac:manage", Module: "Governance", Description: "Create/edit roles, dynamic menus, and assign permissions", StepUpMFA: true},
	{Code: "admin:approvals:read", Module: "Governance", Description: "View Maker-Checker Four-Eyes approval queue"},
	{Code: "admin:approvals:approve", Module: "Governance", Description: "Approve or reject second-person Four-Eyes high-risk mutations", StepUpMFA: true},
	{Code: "admin:security:read", Module: "Security", Description: "Inspect active admin sessions and security policies"},
	{Code: "admin:security:manage", Module: "Security", Description: "Revoke sessions and update global IP CIDR allowlist", StepUpMFA: true},
	{Code: "admin:privacy:read", Module: "Compliance", Description: "View UU PDP 3x24h breaches, DSAR requests, Legal Holds, and status incidents"},
	{Code: "admin:privacy:manage", Module: "Compliance", Description: "Declare UU PDP breaches, issue DSAR erasure certificates, and manage Legal Holds", StepUpMFA: true},
	{Code: "admin:incidents:publish", Module: "SRE", Description: "Publish or resolve public status page and in-app incident banners"},
}

type Role struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Permissions []string  `json:"permissions"` // Supports "*", "admin:domains:*", or exact codes
	IsSystem    bool      `json:"is_system"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// MenuItem represents a server-driven navigation entry filtered dynamically via RBAC.
type MenuItem struct {
	ID                 string `json:"id"`
	ParentID           string `json:"parent_id,omitempty"`
	Key                string `json:"key"`
	Label              string `json:"label"`
	GroupLabel         string `json:"group_label"`
	Icon               string `json:"icon"`
	Route              string `json:"route"`
	SortOrder          int    `json:"sort_order"`
	RequiredPermission string `json:"required_permission"`
	StepUpMFA          bool   `json:"step_up_mfa"`
	Enabled            bool   `json:"enabled"`
	BadgeCount         int    `json:"badge_count,omitempty"`
}

type Engine struct {
	mu    sync.RWMutex
	roles map[string]*Role     // keyed by ID
	menus map[string]*MenuItem // keyed by ID
}

func NewEngine() *Engine {
	e := &Engine{
		roles: make(map[string]*Role),
		menus: make(map[string]*MenuItem),
	}
	e.seedDefaults()
	return e
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (e *Engine) seedDefaults() {
	now := time.Now().UTC()
	seedRoles := []Role{
		{
			ID: "role_super_admin", Slug: "super_admin", Name: "Super Admin",
			Description: "Unrestricted platform governance & emergency break-glass access",
			Permissions: []string{"*"}, IsSystem: true, UpdatedAt: now,
		},
		{
			ID: "role_trust_safety", Slug: "trust_safety_lead", Name: "Trust & Safety Lead",
			Description: "Domain onboarding approvals, abuse desk, quarantine AI adjudication, and JIT impersonation",
			Permissions: []string{
				"admin:overview:read", "admin:domains:*", "admin:mailboxes:*", "admin:kyc:*", "admin:guard:*", "admin:guard_rules:*",
				"admin:tenants:read", "admin:tenants:write", "admin:tenants:impersonate",
				"admin:trace:read", "admin:webhooks:replay", "admin:killswitch:read",
				"admin:approvals:read", "admin:approvals:approve", "admin:audit:read", "admin:audit:verify",
			},
			IsSystem: true, UpdatedAt: now,
		},
		{
			ID: "role_deliverability", Slug: "deliverability_ops", Name: "Deliverability & MTA Ops",
			Description: "KumoMTA IP pools, 30-day warmup, RBL watchdog, and DMARC monitoring",
			Permissions: []string{
				"admin:overview:read", "admin:mta:*", "admin:queues:*", "admin:killswitch:*", "admin:guard_rules:read",
				"admin:domains:read", "admin:trace:read", "admin:webhooks:replay", "admin:incidents:publish",
				"admin:approvals:read", "admin:approvals:approve", "admin:audit:read",
			},
			IsSystem: true, UpdatedAt: now,
		},
		{
			ID: "role_billing", Slug: "billing_finance", Name: "Finance & PKP Tax Ops",
			Description: "Dual-currency IDR/USD billing oversight and Indonesia Coretax e-Faktur exports",
			Permissions: []string{
				"admin:overview:read", "admin:billing:*", "admin:tenants:read", "admin:audit:read",
			},
			IsSystem: true, UpdatedAt: now,
		},
		{
			ID: "role_dpo_compliance", Slug: "dpo_compliance", Name: "DPO & Legal Compliance (UU PDP)",
			Description: "Indonesia UU PDP 3x24h breach response, DSAR erasure certificates, PSE Komdigi Legal Holds & audit chains",
			Permissions: []string{
				"admin:overview:read", "admin:privacy:*", "admin:audit:*", "admin:tenants:read", "admin:kyc:read", "admin:incidents:publish",
			},
			IsSystem: true, UpdatedAt: now,
		},
		{
			ID: "role_support_ro", Slug: "support_readonly", Name: "Support Analyst (Read-Only)",
			Description: "Read-only diagnostics for customer tickets without destructive mutations",
			Permissions: []string{
				"admin:overview:read", "admin:tenants:read", "admin:domains:read", "admin:mailboxes:read", "admin:guard:read", "admin:trace:read", "admin:audit:read",
			},
			IsSystem: true, UpdatedAt: now,
		},
	}
	for i := range seedRoles {
		r := seedRoles[i]
		e.roles[r.ID] = &r
	}

	seedMenus := []MenuItem{
		{ID: "menu_overview", Key: "overview", Label: "Executive Ops", GroupLabel: "Overview", Icon: "activity", Route: "/admin", SortOrder: 10, RequiredPermission: "admin:overview:read", Enabled: true},
		{ID: "menu_domains", Key: "domains", Label: "Domain Approvals", GroupLabel: "Trust & Safety", Icon: "globe-check", Route: "/admin/domains", SortOrder: 20, RequiredPermission: "admin:domains:read", Enabled: true},
		{ID: "menu_kyc", Key: "kyc", Label: "KYC & Fraud Vetting", GroupLabel: "Trust & Safety", Icon: "user-check", Route: "/admin/kyc", SortOrder: 25, RequiredPermission: "admin:kyc:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_abuse", Key: "abuse", Label: "Abuse & Quarantine", GroupLabel: "Trust & Safety", Icon: "shield-alert", Route: "/admin/abuse", SortOrder: 30, RequiredPermission: "admin:guard:read", Enabled: true},
		{ID: "menu_guard_studio", Key: "guard_studio", Label: "Guard Policy Studio", GroupLabel: "Trust & Safety", Icon: "sliders", Route: "/admin/guard-studio", SortOrder: 35, RequiredPermission: "admin:guard_rules:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_tenants", Key: "tenants", Label: "Tenants & Impersonation", GroupLabel: "Operations", Icon: "users", Route: "/admin/tenants", SortOrder: 40, RequiredPermission: "admin:tenants:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_mailboxes", Key: "mailboxes", Label: "Hosted Mailboxes", GroupLabel: "Operations", Icon: "mail", Route: "/admin/mailboxes", SortOrder: 42, RequiredPermission: "admin:mailboxes:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_trace", Key: "trace", Label: "Message Trace & DLQ", GroupLabel: "Operations", Icon: "search", Route: "/admin/trace", SortOrder: 45, RequiredPermission: "admin:trace:read", Enabled: true},
		{ID: "menu_mta", Key: "mta", Label: "MTA Fleet & IP Pools", GroupLabel: "Infrastructure", Icon: "server", Route: "/admin/mta", SortOrder: 50, RequiredPermission: "admin:mta:read", Enabled: true},
		{ID: "menu_queues", Key: "queues", Label: "KumoMTA & Postmaster", GroupLabel: "Infrastructure", Icon: "radar", Route: "/admin/queues", SortOrder: 52, RequiredPermission: "admin:queues:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_killswitches", Key: "killswitches", Label: "Kill Switches & Flags", GroupLabel: "Infrastructure", Icon: "zap-off", Route: "/admin/killswitches", SortOrder: 55, RequiredPermission: "admin:killswitch:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_billing", Key: "billing", Label: "Revenue & e-Faktur", GroupLabel: "Finance", Icon: "receipt", Route: "/admin/billing", SortOrder: 60, RequiredPermission: "admin:billing:read", Enabled: true},
		{ID: "menu_approvals", Key: "approvals", Label: "Four-Eyes Approvals", GroupLabel: "Governance", Icon: "check-circle", Route: "/admin/approvals", SortOrder: 65, RequiredPermission: "admin:approvals:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_rbac", Key: "rbac", Label: "Dynamic RBAC & Roles", GroupLabel: "Governance", Icon: "key-round", Route: "/admin/rbac", SortOrder: 70, RequiredPermission: "admin:rbac:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_menus", Key: "menus", Label: "Dynamic Menu Builder", GroupLabel: "Governance", Icon: "layout-list", Route: "/admin/menus", SortOrder: 80, RequiredPermission: "admin:rbac:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_security", Key: "security", Label: "Security & Sessions", GroupLabel: "Security", Icon: "lock", Route: "/admin/security", SortOrder: 90, RequiredPermission: "admin:security:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_privacy", Key: "privacy", Label: "UU PDP, DSAR & Status", GroupLabel: "Security", Icon: "scale", Route: "/admin/privacy", SortOrder: 95, RequiredPermission: "admin:privacy:read", StepUpMFA: true, Enabled: true},
		{ID: "menu_audit", Key: "audit", Label: "SHA-256 Audit Chain", GroupLabel: "Security", Icon: "file-check", Route: "/admin/audit", SortOrder: 100, RequiredPermission: "admin:audit:read", Enabled: true},
	}
	for i := range seedMenus {
		m := seedMenus[i]
		e.menus[m.ID] = &m
	}
}

// Check evaluates dynamic RBAC with Explicit Deny > Explicit Allow > Default Deny semantics.
// Fails closed on empty required permission.
func (e *Engine) Check(roleIDs, explicitDeny []string, required string) bool {
	req := strings.TrimSpace(required)
	if req == "" {
		return false
	}
	// 1. Explicit Deny ALWAYS overrides any role allow (even super_admin *)
	for _, deny := range explicitDeny {
		if permMatches(deny, req) {
			return false
		}
	}
	// 2. Check union of assigned dynamic roles
	e.mu.RLock()
	defer e.mu.RUnlock()
	for _, rid := range roleIDs {
		role, ok := e.roles[rid]
		if !ok {
			// Also allow matching by slug for convenience
			for _, candidate := range e.roles {
				if candidate.Slug == rid {
					role = candidate
					ok = true
					break
				}
			}
		}
		if !ok {
			continue
		}
		for _, grant := range role.Permissions {
			if permMatches(grant, req) {
				return true
			}
		}
	}
	// 3. Default Deny
	return false
}

// ResolveEffectivePermissions expands all granted permissions minus explicit denies.
func (e *Engine) ResolveEffectivePermissions(roleIDs, explicitDeny []string) []string {
	out := make([]string, 0, len(AllPermissions))
	for _, def := range AllPermissions {
		if e.Check(roleIDs, explicitDeny, def.Code) {
			out = append(out, def.Code)
		}
	}
	return out
}

func permMatches(pattern, target string) bool {
	p := strings.TrimSpace(pattern)
	if p == "*" || p == target {
		return true
	}
	if strings.HasSuffix(p, ":*") {
		prefix := strings.TrimSuffix(p, "*")
		return strings.HasPrefix(target, prefix)
	}
	return false
}

// --- Dynamic Role CRUD ---

func cloneRole(r *Role) Role {
	if r == nil {
		return Role{}
	}
	cp := *r
	if r.Permissions != nil {
		cp.Permissions = append([]string(nil), r.Permissions...)
	}
	return cp
}

func isValidRolePermission(p string) bool {
	if p == "*" {
		// Global superadmin wildcard "*" is reserved exclusively for built-in role_super_admin.
		return false
	}
	for _, def := range AllPermissions {
		if def.Code == p {
			return true
		}
	}
	if strings.HasSuffix(p, ":*") && strings.HasPrefix(p, "admin:") {
		prefix := strings.TrimSuffix(p, "*")
		for _, def := range AllPermissions {
			if strings.HasPrefix(def.Code, prefix) {
				return true
			}
		}
	}
	return false
}

func validateRolePermissions(perms []string) ([]string, error) {
	cleaned := dedupeStrings(perms)
	for _, p := range cleaned {
		if !isValidRolePermission(p) {
			return nil, errors.New("invalid or disallowed permission code: " + p)
		}
	}
	return cleaned, nil
}

func (e *Engine) ListRoles() []Role {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Role, 0, len(e.roles))
	for _, r := range e.roles {
		out = append(out, cloneRole(r))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out
}

func (e *Engine) CreateRole(slug, name, description string, permissions []string) (Role, error) {
	cleanSlug := strings.ToLower(strings.TrimSpace(slug))
	if cleanSlug == "" || strings.TrimSpace(name) == "" {
		return Role{}, errors.New("role slug and name are required")
	}
	validPerms, err := validateRolePermissions(permissions)
	if err != nil {
		return Role{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, existing := range e.roles {
		if existing.Slug == cleanSlug {
			return Role{}, errors.New("role slug already exists")
		}
	}
	r := &Role{
		ID:          newID("role"),
		Slug:        cleanSlug,
		Name:        strings.TrimSpace(name),
		Description: strings.TrimSpace(description),
		Permissions: validPerms,
		IsSystem:    false,
		UpdatedAt:   time.Now().UTC(),
	}
	e.roles[r.ID] = r
	return cloneRole(r), nil
}

func (e *Engine) UpdateRole(roleID, name, description string, permissions []string) (Role, error) {
	var validPerms []string
	if permissions != nil {
		var err error
		validPerms, err = validateRolePermissions(permissions)
		if err != nil {
			return Role{}, err
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	r, ok := e.roles[roleID]
	if !ok {
		return Role{}, errors.New("role not found")
	}
	if r.Slug == "super_admin" {
		return Role{}, errors.New("super_admin system role cannot be restricted (use per-user deny overrides if needed)")
	}
	if strings.TrimSpace(name) != "" {
		r.Name = strings.TrimSpace(name)
	}
	if description != "" {
		r.Description = strings.TrimSpace(description)
	}
	if permissions != nil {
		r.Permissions = validPerms
	}
	r.UpdatedAt = time.Now().UTC()
	return cloneRole(r), nil
}

func (e *Engine) DeleteRole(roleID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, ok := e.roles[roleID]
	if !ok {
		return errors.New("role not found")
	}
	if r.IsSystem {
		return errors.New("built-in system roles cannot be deleted")
	}
	delete(e.roles, roleID)
	return nil
}

// --- Server-Driven Dynamic Menu CRUD & Filtering ---

func (e *Engine) ListAllMenus() []MenuItem {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]MenuItem, 0, len(e.menus))
	for _, m := range e.menus {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func (e *Engine) UpsertMenu(item MenuItem) (MenuItem, error) {
	item.Key = strings.TrimSpace(item.Key)
	item.Label = strings.TrimSpace(item.Label)
	if item.Key == "" || item.Label == "" {
		return MenuItem{}, errors.New("menu key and label are required")
	}
	if item.ID == "" {
		item.ID = newID("menu")
	}
	if item.GroupLabel == "" {
		item.GroupLabel = "Custom"
	}
	item.Route = strings.TrimSpace(item.Route)
	if item.Route == "" {
		if item.Key == "overview" {
			item.Route = "/admin"
		} else {
			item.Route = "/admin/" + strings.ReplaceAll(item.Key, "_", "-")
		}
	}
	// Prevent javascript:/external URL injection in SDUI menu routes.
	if !strings.HasPrefix(item.Route, "/admin") || strings.ContainsAny(item.Route, " \t\r\n<>\"'") {
		return MenuItem{}, errors.New("menu route must be a relative /admin path")
	}
	if strings.TrimSpace(item.RequiredPermission) == "" {
		item.RequiredPermission = "admin:overview:read"
	}
	if item.Icon == "" {
		item.Icon = "box"
	}
	cp := item
	e.mu.Lock()
	e.menus[cp.ID] = &cp
	e.mu.Unlock()
	return cp, nil
}

func (e *Engine) DeleteMenu(menuID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.menus[menuID]; !ok {
		return errors.New("menu item not found")
	}
	delete(e.menus, menuID)
	return nil
}

// BuildNavigationForUser compiles the exact authorized SDUI menu array for an admin user.
func (e *Engine) BuildNavigationForUser(roleIDs, explicitDeny []string, badges map[string]int) []MenuItem {
	all := e.ListAllMenus()
	visible := make([]MenuItem, 0, len(all))
	for _, item := range all {
		if !item.Enabled {
			continue
		}
		if !e.Check(roleIDs, explicitDeny, item.RequiredPermission) {
			continue
		}
		if badges != nil {
			item.BadgeCount = badges[item.Key]
		}
		visible = append(visible, item)
	}
	return visible
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		s := strings.TrimSpace(v)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
