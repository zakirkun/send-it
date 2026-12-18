package adminauth

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/infrastructure/config"
	"github.com/send-it/sendit-core/internal/infrastructure/crypto/totp"
)

const (
	pbkdf2Iterations   = 100_000
	maxFailedAttempts  = 5
	lockoutDuration    = 15 * time.Minute
	sessionTTL         = 8 * time.Hour
	stepUpFreshnessTTL = 15 * time.Minute
)

type AdminUser struct {
	ID                string     `json:"id"`
	Email             string     `json:"email"`
	FullName          string     `json:"full_name"`
	PasswordHash      string     `json:"-"`
	PasswordSalt      string     `json:"-"`
	RoleIDs           []string   `json:"role_ids"`
	DenyPermissions   []string   `json:"deny_permissions,omitempty"`
	TOTPSecret        string     `json:"-"`
	LastLoginTOTPStep int64      `json:"-"`
	LastStepUpStep    int64      `json:"-"`
	FailedStepUps     int        `json:"-"`
	MFAEnabled        bool       `json:"mfa_enabled"`
	IsActive          bool       `json:"is_active"`
	FailedLogins      int        `json:"failed_logins"`
	LockedUntil       *time.Time `json:"locked_until,omitempty"`
	LastLoginAt       *time.Time `json:"last_login_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

func cloneAdminUser(u *AdminUser) AdminUser {
	if u == nil {
		return AdminUser{}
	}
	cp := *u
	if u.RoleIDs != nil {
		cp.RoleIDs = append([]string(nil), u.RoleIDs...)
	}
	if u.DenyPermissions != nil {
		cp.DenyPermissions = append([]string(nil), u.DenyPermissions...)
	}
	if u.LockedUntil != nil {
		t := *u.LockedUntil
		cp.LockedUntil = &t
	}
	if u.LastLoginAt != nil {
		t := *u.LastLoginAt
		cp.LastLoginAt = &t
	}
	return cp
}

func clonePolicy(p SecurityPolicy) SecurityPolicy {
	cp := p
	if p.AdminIPAllowlistCIDRs != nil {
		cp.AdminIPAllowlistCIDRs = append([]string(nil), p.AdminIPAllowlistCIDRs...)
	} else {
		cp.AdminIPAllowlistCIDRs = []string{}
	}
	return cp
}

func clonePasskey(pk *PasskeyCredential) PasskeyCredential {
	if pk == nil {
		return PasskeyCredential{}
	}
	cp := *pk
	if pk.Transports != nil {
		cp.Transports = append([]string(nil), pk.Transports...)
	}
	return cp
}

type Session struct {
	ID            string    `json:"id"`
	AdminUserID   string    `json:"admin_user_id"`
	AdminEmail    string    `json:"admin_email"`
	IPAddress     string    `json:"ip_address"`
	UserAgent     string    `json:"user_agent"`
	MFAVerified   bool      `json:"mfa_verified"`
	MFAVerifiedAt time.Time `json:"mfa_verified_at"`
	CreatedAt     time.Time `json:"created_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	Revoked       bool      `json:"revoked"`
}

type SecurityPolicy struct {
	RequireMFAForLogin    bool     `json:"require_mfa_for_login"`
	RequireStepUpMFA      bool     `json:"require_step_up_mfa"`
	StepUpWindowMinutes   int      `json:"step_up_window_minutes"`
	AdminIPAllowlistCIDRs []string `json:"admin_ip_allowlist_cidrs"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type ImpersonationRecord struct {
	ID              string    `json:"id"`
	AdminUserID     string    `json:"admin_user_id"`
	AdminEmail      string    `json:"admin_email"`
	TargetWorkspace string    `json:"target_workspace_id"`
	TicketRef       string    `json:"ticket_ref"`
	Reason          string    `json:"reason"`
	ReadOnly        bool      `json:"read_only"`
	ExpiresAt       time.Time `json:"expires_at"`
	CreatedAt       time.Time `json:"created_at"`
}

// PasskeyCredential models a registered FIDO2 / WebAuthn hardware security key (YubiKey / Touch ID).
type PasskeyCredential struct {
	ID          string    `json:"id"`
	AdminEmail  string    `json:"admin_email"`
	Label       string    `json:"label"` // e.g. "YubiKey 5C NFC" or "MacBook Touch ID"
	AAGUID      string    `json:"aaguid"`
	Transports  []string  `json:"transports"` // usb | nfc | internal
	Fingerprint string    `json:"public_key_fingerprint"`
	Revoked     bool      `json:"revoked"`
	CreatedAt   time.Time `json:"created_at"`
}

type Manager struct {
	mu             sync.RWMutex
	signingSecret  []byte
	users          map[string]*AdminUser // keyed by ID
	sessions       map[string]*Session   // keyed by Session ID
	policy         SecurityPolicy
	impersonations []ImpersonationRecord
	passkeys       map[string]*PasskeyCredential
	nowFn          func() time.Time
}

func NewManager() *Manager {
	secret := strings.TrimSpace(os.Getenv("ADMIN_SESSION_SECRET"))
	if secret == "" {
		if config.IsDevMode() {
			secret = "sendit-internal-admin-session-dev-secret-change-in-prod"
		} else {
			secret = randomHex(32)
		}
	}
	m := &Manager{
		signingSecret: []byte(secret),
		users:         make(map[string]*AdminUser),
		sessions:      make(map[string]*Session),
		passkeys:      make(map[string]*PasskeyCredential),
		policy: SecurityPolicy{
			RequireMFAForLogin:    true,
			RequireStepUpMFA:      true,
			StepUpWindowMinutes:   15,
			AdminIPAllowlistCIDRs: []string{},
			UpdatedAt:             time.Now().UTC(),
		},
		nowFn: time.Now,
	}
	if config.DevSeedsEnabled() {
		m.seedDefaultAdmins()
	}
	return m
}

func (m *Manager) seedDefaultAdmins() {
	// Deterministic dev TOTP secrets so internal demos/tests can enroll or compute live codes cleanly.
	_, _ = m.createInternal("adm_super", "superadmin@send-it.io", "Zakir (Super Admin)", "SendItAdmin#2026", []string{"role_super_admin"}, nil, "JBSWY3DPEHPK3PXP")
	_, _ = m.createInternal("adm_trust", "trust@send-it.io", "Ayu (Trust & Safety Lead)", "SendItTrust#2026", []string{"role_trust_safety"}, nil, "KRUGS4ZANFZSAYJA")
	_, _ = m.createInternal("adm_mta", "deliverability@send-it.io", "Raka (Deliverability Ops)", "SendItMta#2026", []string{"role_deliverability"}, nil, "MZXW6YTBOI6WQZLJ")
	_, _ = m.createInternal("adm_dpo", "dpo@send-it.io", "Sinta (DPO / UU PDP Legal)", "SendItDpo#2026", []string{"role_dpo_compliance"}, []string{"admin:mta:manage", "admin:billing:manage"}, "ONSWG4TFOQQHO33S")
	_, _ = m.createInternal("adm_support", "support@send-it.io", "Nadia (Support L1)", "SendItSupport#2026", []string{"role_support_ro"}, nil, "NBSWY3DPEB3W64TM")
	_, _ = m.RegisterPasskey("superadmin@send-it.io", "YubiKey 5C NFC (Primary)", []string{"usb", "nfc"})
}

func (m *Manager) createInternal(id, email, name, password string, roles, denies []string, totpSecret string) (AdminUser, error) {
	salt := randomHex(16)
	hash := pbkdf2SHA256(password, salt, pbkdf2Iterations)
	if totpSecret == "" {
		totpSecret = totp.GenerateTOTPSecret()
	}
	u := &AdminUser{
		ID:              id,
		Email:           strings.ToLower(strings.TrimSpace(email)),
		FullName:        strings.TrimSpace(name),
		PasswordHash:    hash,
		PasswordSalt:    salt,
		RoleIDs:         roles,
		DenyPermissions: denies,
		TOTPSecret:      totpSecret,
		MFAEnabled:      true,
		IsActive:        true,
		CreatedAt:       m.nowFn().UTC(),
	}
	m.users[u.ID] = u
	return *u, nil
}

// CreateAdmin provisions a new internal staff account with PBKDF2 password hash + TOTP MFA secret.
func (m *Manager) CreateAdmin(email, fullName, password string, roleIDs, denyPerms []string) (AdminUser, string, string, error) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(norm, "@") || len(password) < 10 {
		return AdminUser{}, "", "", errors.New("valid email and password (>= 10 characters) are required")
	}
	// Run PBKDF2 outside lock to prevent global write-mutex starvation.
	salt := randomHex(16)
	hash := pbkdf2SHA256(password, salt, pbkdf2Iterations)
	secret := totp.GenerateTOTPSecret()

	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.users {
		if existing.Email == norm {
			return AdminUser{}, "", "", errors.New("admin email already exists")
		}
	}
	u := &AdminUser{
		ID:              "adm_" + randomHex(6),
		Email:           norm,
		FullName:        strings.TrimSpace(fullName),
		PasswordHash:    hash,
		PasswordSalt:    salt,
		RoleIDs:         append([]string(nil), roleIDs...),
		DenyPermissions: append([]string(nil), denyPerms...),
		TOTPSecret:      secret,
		MFAEnabled:      true,
		IsActive:        true,
		CreatedAt:       m.nowFn().UTC(),
	}
	m.users[u.ID] = u
	uri := totp.ProvisioningURI("Send-It Admin", u.Email, secret)
	return cloneAdminUser(u), secret, uri, nil
}

func (m *Manager) UpdateAdminAccess(adminID string, roleIDs, denyPerms []string, isActive *bool) (AdminUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[adminID]
	if !ok {
		return AdminUser{}, errors.New("admin user not found")
	}
	// Guard against deactivating or demoting the last active super_admin account.
	hasSuperNow := containsString(u.RoleIDs, "role_super_admin") || containsString(u.RoleIDs, "super_admin")
	if hasSuperNow && u.IsActive {
		willBeActive := u.IsActive
		if isActive != nil {
			willBeActive = *isActive
		}
		willBeSuper := hasSuperNow
		if roleIDs != nil {
			willBeSuper = containsString(roleIDs, "role_super_admin") || containsString(roleIDs, "super_admin")
		}
		if !willBeActive || !willBeSuper {
			otherActiveSuper := 0
			for _, candidate := range m.users {
				if candidate.ID != u.ID && candidate.IsActive &&
					(containsString(candidate.RoleIDs, "role_super_admin") || containsString(candidate.RoleIDs, "super_admin")) {
					otherActiveSuper++
				}
			}
			if otherActiveSuper == 0 {
				return AdminUser{}, errors.New("cannot deactivate or demote the last active super_admin account")
			}
		}
	}
	if roleIDs != nil {
		u.RoleIDs = append([]string(nil), roleIDs...)
	}
	if denyPerms != nil {
		u.DenyPermissions = append([]string(nil), denyPerms...)
	}
	if isActive != nil {
		u.IsActive = *isActive
		if !*isActive {
			// Immediately kill all sessions when deactivating an admin
			for _, sess := range m.sessions {
				if sess.AdminUserID == adminID {
					sess.Revoked = true
				}
			}
		}
	}
	return cloneAdminUser(u), nil
}

func (m *Manager) ListAdmins() []AdminUser {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]AdminUser, 0, len(m.users))
	for _, u := range m.users {
		out = append(out, cloneAdminUser(u))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Email < out[j].Email })
	return out
}

func (m *Manager) GetAdmin(adminID string) (AdminUser, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[adminID]
	if !ok {
		return AdminUser{}, false
	}
	return cloneAdminUser(u), true
}

// DevCurrentTOTPCode returns the live 6-digit TOTP code ONLY when dev seeds are explicitly enabled.
func (m *Manager) DevCurrentTOTPCode(email string) (string, error) {
	if !config.DevSeedsEnabled() {
		return "", errors.New("totp helper disabled outside SENDIT_ENV=development")
	}
	norm := strings.ToLower(strings.TrimSpace(email))
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, u := range m.users {
		if u.Email == norm {
			return totp.GenerateTOTPCode(u.TOTPSecret, m.nowFn())
		}
	}
	return "", errors.New("admin not found")
}

// Login verifies PBKDF2 password (outside global lock), brute-force lockout, IP allowlist, and RFC 6238 TOTP MFA,
// issuing a signed, server-side revocable admin session token.
func (m *Manager) Login(email, password, totpCode, remoteAddr, userAgent string) (AdminUser, Session, string, error) {
	if !m.AllowsIP(remoteAddr) {
		return AdminUser{}, Session{}, "", errors.New("admin_ip_blocked: source IP is not in the global admin CIDR allowlist")
	}
	norm := strings.ToLower(strings.TrimSpace(email))
	now := m.nowFn().UTC()

	// Phase 1: Snapshot salt/hash/lockout state under RLock (never hold lock during PBKDF2!).
	m.mu.RLock()
	var (
		targetID     string
		targetSalt   string
		targetHash   string
		targetActive bool
		lockedUntil  *time.Time
	)
	for _, u := range m.users {
		if u.Email == norm {
			targetID = u.ID
			targetSalt = u.PasswordSalt
			targetHash = u.PasswordHash
			targetActive = u.IsActive
			if u.LockedUntil != nil {
				t := *u.LockedUntil
				lockedUntil = &t
			}
			break
		}
	}
	m.mu.RUnlock()

	if targetID == "" || !targetActive {
		// Equalize timing to resist email enumeration.
		_ = pbkdf2SHA256(password, "dummy-salt-constant-time", pbkdf2Iterations)
		return AdminUser{}, Session{}, "", errors.New("invalid admin credentials")
	}
	if lockedUntil != nil && now.Before(*lockedUntil) {
		return AdminUser{}, Session{}, "", errors.New("account temporarily locked due to repeated failed login attempts")
	}

	// Phase 2: Compute PBKDF2 completely lock-free.
	computed := pbkdf2SHA256(password, targetSalt, pbkdf2Iterations)
	passwordOK := subtle.ConstantTimeCompare([]byte(computed), []byte(targetHash)) == 1

	// Phase 3: Re-acquire write lock for state transition, lockout enforcement, and TOTP verification.
	m.mu.Lock()
	defer m.mu.Unlock()
	target, exists := m.users[targetID]
	if !exists || !target.IsActive {
		return AdminUser{}, Session{}, "", errors.New("invalid admin credentials")
	}
	if target.LockedUntil != nil {
		if now.Before(*target.LockedUntil) {
			return AdminUser{}, Session{}, "", errors.New("account temporarily locked due to repeated failed login attempts")
		}
		// Lockout expired: reset failed counters cleanly.
		target.FailedLogins = 0
		target.LockedUntil = nil
	}

	if !passwordOK {
		target.FailedLogins++
		if target.FailedLogins >= maxFailedAttempts {
			until := now.Add(lockoutDuration)
			target.LockedUntil = &until
		}
		return AdminUser{}, Session{}, "", errors.New("invalid admin credentials")
	}

	mfaVerified := false
	if target.MFAEnabled && m.policy.RequireMFAForLogin {
		step, ok := totp.VerifyTOTPCodeStep(target.TOTPSecret, totpCode, now)
		if !ok || (target.LastLoginTOTPStep > 0 && step <= target.LastLoginTOTPStep) {
			target.FailedLogins++
			if target.FailedLogins >= maxFailedAttempts {
				until := now.Add(lockoutDuration)
				target.LockedUntil = &until
			}
			if ok {
				return AdminUser{}, Session{}, "", errors.New("TOTP code already used; wait for next 30-second code")
			}
			return AdminUser{}, Session{}, "", errors.New("invalid 6-digit TOTP MFA code")
		}
		target.LastLoginTOTPStep = step
		mfaVerified = true
	}

	target.FailedLogins = 0
	target.FailedStepUps = 0
	target.LockedUntil = nil
	target.LastLoginAt = &now

	sess := &Session{
		ID:            "admsess_" + randomHex(12),
		AdminUserID:   target.ID,
		AdminEmail:    target.Email,
		IPAddress:     extractHostIP(remoteAddr),
		UserAgent:     userAgent,
		MFAVerified:   mfaVerified,
		MFAVerifiedAt: now,
		CreatedAt:     now,
		ExpiresAt:     now.Add(sessionTTL),
	}
	m.sessions[sess.ID] = sess
	token := m.signSessionToken(sess.ID)
	return cloneAdminUser(target), *sess, token, nil
}

// ValidateSession verifies Bearer prefix, token signature, server-side revocation, expiry, user active state, and global IP allowlist.
func (m *Manager) ValidateSession(bearerHeader, remoteAddr string) (AdminUser, Session, error) {
	if !m.AllowsIP(remoteAddr) {
		return AdminUser{}, Session{}, errors.New("admin_ip_blocked")
	}
	if !strings.HasPrefix(bearerHeader, "Bearer ") {
		return AdminUser{}, Session{}, errors.New("Authorization header must use Bearer scheme")
	}
	token := strings.TrimSpace(strings.TrimPrefix(bearerHeader, "Bearer "))
	sessID, ok := m.verifySessionToken(token)
	if !ok {
		return AdminUser{}, Session{}, errors.New("invalid admin session token")
	}
	now := m.nowFn().UTC()

	m.mu.RLock()
	defer m.mu.RUnlock()
	sess, exists := m.sessions[sessID]
	if !exists || sess.Revoked || now.After(sess.ExpiresAt) {
		return AdminUser{}, Session{}, errors.New("admin session expired or revoked")
	}
	user, uExists := m.users[sess.AdminUserID]
	if !uExists || !user.IsActive {
		return AdminUser{}, Session{}, errors.New("admin account deactivated")
	}
	return cloneAdminUser(user), *sess, nil
}

// VerifyStepUpMFA validates a fresh 6-digit TOTP code with replay & brute-force lockout protection.
func (m *Manager) VerifyStepUpMFA(sessionID, totpCode string) (Session, error) {
	now := m.nowFn().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, ok := m.sessions[sessionID]
	if !ok || sess.Revoked || now.After(sess.ExpiresAt) {
		return Session{}, errors.New("invalid session")
	}
	user, uOk := m.users[sess.AdminUserID]
	if !uOk || !user.IsActive {
		return Session{}, errors.New("admin user not found")
	}
	if user.LockedUntil != nil && now.Before(*user.LockedUntil) {
		return Session{}, errors.New("admin account temporarily locked due to failed MFA attempts")
	}
	step, valid := totp.VerifyTOTPCodeStep(user.TOTPSecret, totpCode, now)
	if !valid || (user.LastStepUpStep > 0 && step <= user.LastStepUpStep) {
		user.FailedStepUps++
		if user.FailedStepUps >= maxFailedAttempts {
			until := now.Add(lockoutDuration)
			user.LockedUntil = &until
			sess.Revoked = true
		}
		if valid {
			return Session{}, errors.New("step-up TOTP code already used; wait for next 30-second code")
		}
		return Session{}, errors.New("invalid step-up TOTP MFA code")
	}
	user.FailedStepUps = 0
	user.LastStepUpStep = step
	sess.MFAVerified = true
	sess.MFAVerifiedAt = now
	return *sess, nil
}

// IsStepUpFresh checks whether the session satisfies the policy's fresh Step-Up MFA window.
func (m *Manager) IsStepUpFresh(sess Session) bool {
	m.mu.RLock()
	req := m.policy.RequireStepUpMFA
	winMins := m.policy.StepUpWindowMinutes
	m.mu.RUnlock()
	if !req {
		return true
	}
	if winMins <= 0 {
		winMins = int(stepUpFreshnessTTL.Minutes())
	}
	return sess.MFAVerified && m.nowFn().UTC().Sub(sess.MFAVerifiedAt) <= time.Duration(winMins)*time.Minute
}

func (m *Manager) ListSessions() []Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (m *Manager) RevokeSession(sessionID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[sessionID]
	if !ok {
		return false
	}
	s.Revoked = true
	return true
}

func (m *Manager) GetPolicy() SecurityPolicy {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return clonePolicy(m.policy)
}

func (m *Manager) UpdatePolicy(requireMFA, requireStepUp bool, stepUpMins int, cidrs []string) (SecurityPolicy, error) {
	cleanCIDRs := make([]string, 0, len(cidrs))
	for _, entry := range cidrs {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(trimmed); err != nil {
			if net.ParseIP(trimmed) == nil {
				return SecurityPolicy{}, errors.New("invalid IP or CIDR in admin_ip_allowlist_cidrs: " + trimmed)
			}
		}
		cleanCIDRs = append(cleanCIDRs, trimmed)
	}
	if stepUpMins <= 0 {
		stepUpMins = 15
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.policy.RequireMFAForLogin = requireMFA
	m.policy.RequireStepUpMFA = requireStepUp
	m.policy.StepUpWindowMinutes = stepUpMins
	m.policy.AdminIPAllowlistCIDRs = cleanCIDRs
	m.policy.UpdatedAt = m.nowFn().UTC()
	return clonePolicy(m.policy), nil
}

func (m *Manager) AllowsIP(remoteAddr string) bool {
	m.mu.RLock()
	cidrs := append([]string(nil), m.policy.AdminIPAllowlistCIDRs...)
	m.mu.RUnlock()
	if len(cidrs) == 0 {
		return true
	}
	ip := net.ParseIP(extractHostIP(remoteAddr))
	if ip == nil {
		return false
	}
	for _, entry := range cidrs {
		trimmed := strings.TrimSpace(entry)
		if _, network, err := net.ParseCIDR(trimmed); err == nil {
			if network.Contains(ip) {
				return true
			}
			continue
		}
		if exact := net.ParseIP(trimmed); exact != nil && exact.Equal(ip) {
			return true
		}
	}
	return false
}

func (m *Manager) RecordImpersonation(admin AdminUser, targetWorkspace, ticketRef, reason string, readOnly bool) (ImpersonationRecord, error) {
	if strings.TrimSpace(targetWorkspace) == "" || strings.TrimSpace(ticketRef) == "" || strings.TrimSpace(reason) == "" {
		return ImpersonationRecord{}, errors.New("target_workspace_id, ticket_ref, and reason are mandatory for JIT impersonation")
	}
	now := m.nowFn().UTC()
	rec := ImpersonationRecord{
		ID:              "imp_" + randomHex(8),
		AdminUserID:     admin.ID,
		AdminEmail:      admin.Email,
		TargetWorkspace: strings.TrimSpace(targetWorkspace),
		TicketRef:       strings.TrimSpace(ticketRef),
		Reason:          strings.TrimSpace(reason),
		ReadOnly:        readOnly,
		ExpiresAt:       now.Add(15 * time.Minute),
		CreatedAt:       now,
	}
	m.mu.Lock()
	m.impersonations = append([]ImpersonationRecord{rec}, m.impersonations...)
	m.mu.Unlock()
	return rec, nil
}

func (m *Manager) ListImpersonations() []ImpersonationRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ImpersonationRecord, len(m.impersonations))
	copy(out, m.impersonations)
	return out
}

// --- FIDO2 / WebAuthn Passkey Registry ---

func (m *Manager) RegisterPasskey(adminEmail, label string, transports []string) (PasskeyCredential, error) {
	if strings.TrimSpace(adminEmail) == "" || strings.TrimSpace(label) == "" {
		return PasskeyCredential{}, errors.New("admin_email and passkey label are required")
	}
	if len(transports) == 0 {
		transports = []string{"usb", "internal"}
	}
	pk := &PasskeyCredential{
		ID:          "pk_" + randomHex(8),
		AdminEmail:  strings.ToLower(strings.TrimSpace(adminEmail)),
		Label:       strings.TrimSpace(label),
		AAGUID:      "cb69481e-8ff7-4039-93ec-0a2729a154a8",
		Transports:  transports,
		Fingerprint: "sha256:" + randomHex(16),
		Revoked:     false,
		CreatedAt:   m.nowFn().UTC(),
	}
	m.mu.Lock()
	m.passkeys[pk.ID] = pk
	m.mu.Unlock()
	return clonePasskey(pk), nil
}

func (m *Manager) ListPasskeys() []PasskeyCredential {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]PasskeyCredential, 0, len(m.passkeys))
	for _, pk := range m.passkeys {
		out = append(out, clonePasskey(pk))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (m *Manager) RevokePasskey(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	pk, ok := m.passkeys[strings.TrimSpace(id)]
	if !ok {
		return false
	}
	pk.Revoked = true
	return true
}

func (m *Manager) signSessionToken(sessionID string) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(sessionID))
	mac := hmac.New(sha256.New, m.signingSecret)
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return "admtok_" + payload + "." + sig
}

func (m *Manager) verifySessionToken(token string) (string, bool) {
	if !strings.HasPrefix(token, "admtok_") {
		return "", false
	}
	parts := strings.Split(strings.TrimPrefix(token, "admtok_"), ".")
	if len(parts) != 2 {
		return "", false
	}
	mac := hmac.New(sha256.New, m.signingSecret)
	mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(parts[1]), []byte(expectedSig)) != 1 {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", false
	}
	return string(raw), true
}

// pbkdf2SHA256 implements RFC 2898 PBKDF2-HMAC-SHA256 (32-byte dkLen) using Go stdlib crypto/pbkdf2.
func pbkdf2SHA256(password, salt string, iter int) string {
	dk, err := pbkdf2.Key(sha256.New, password, []byte(salt), iter, 32)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(dk)
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if strings.TrimSpace(s) == target {
			return true
		}
	}
	return false
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func extractHostIP(remoteAddr string) string {
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return h
	}
	return strings.TrimSpace(remoteAddr)
}
