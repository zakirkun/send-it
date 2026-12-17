package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/guardclient"
)

func loginAdminHelper(t *testing.T, h http.Handler, email, password string) (string, int) {
	t.Helper()
	reqTOTP := httptest.NewRequest(http.MethodGet, "/v1/admin/auth/dev-totp?email="+email, nil)
	recTOTP := httptest.NewRecorder()
	h.ServeHTTP(recTOTP, reqTOTP)
	var totpResp struct {
		Code string `json:"totp_code"`
	}
	_ = json.Unmarshal(recTOTP.Body.Bytes(), &totpResp)

	payload, _ := json.Marshal(map[string]string{
		"email": email, "password": password, "totp_code": totpResp.Code,
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/admin/auth/login", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin login for %s failed: %d %s", email, rec.Code, rec.Body.String())
	}
	var resp struct {
		Token      string           `json:"token"`
		Navigation []map[string]any `json:"navigation"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return resp.Token, len(resp.Navigation)
}

func TestAdminPanelDynamicRBACMenusSecurityAndJITImpersonation(t *testing.T) {
	srv := newTestServer(func(_ guardclient.EvaluateRequest) guardclient.GuardVerdict {
		return guardclient.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 95}
	})
	h := srv.Routes()

	// 1. Compare Server-Driven Navigation between Super Admin (11 menus) vs Read-Only Support (6 menus)
	superToken, superMenuCount := loginAdminHelper(t, h, "superadmin@send-it.io", "SendItAdmin#2026")
	supportToken, supportMenuCount := loginAdminHelper(t, h, "support@send-it.io", "SendItSupport#2026")

	if superMenuCount != 11 || supportMenuCount != 6 {
		t.Fatalf("expected dynamic SDUI menu counts super=11 support=6, got super=%d support=%d", superMenuCount, supportMenuCount)
	}

	// 2. Support admin MUST get 403 rbac_permission_denied when attempting RBAC mutation
	reqForbidden := httptest.NewRequest(http.MethodPost, "/v1/admin/rbac/roles",
		bytes.NewBufferString(`{"slug":"hacker","name":"Escalated","permissions":["*"]}`))
	reqForbidden.Header.Set("Authorization", "Bearer "+supportToken)
	recForbidden := httptest.NewRecorder()
	h.ServeHTTP(recForbidden, reqForbidden)
	if recForbidden.Code != http.StatusForbidden || !strings.Contains(recForbidden.Body.String(), "rbac_permission_denied") {
		t.Fatalf("expected 403 rbac_permission_denied for support role, got %d %s", recForbidden.Code, recForbidden.Body.String())
	}

	// 3. Super Admin dynamically adds a custom Role + custom Menu -> Support user sees nothing until assigned
	reqRole := httptest.NewRequest(http.MethodPost, "/v1/admin/rbac/roles",
		bytes.NewBufferString(`{"slug":"id_compliance","name":"Indonesia UU PDP Officer","permissions":["admin:overview:read","admin:audit:read"]}`))
	reqRole.Header.Set("Authorization", "Bearer "+superToken)
	recRole := httptest.NewRecorder()
	h.ServeHTTP(recRole, reqRole)
	if recRole.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating custom dynamic role, got %d %s", recRole.Code, recRole.Body.String())
	}

	reqMenu := httptest.NewRequest(http.MethodPost, "/v1/admin/menus",
		bytes.NewBufferString(`{"key":"uupdp_desk","label":"UU PDP Compliance","group_label":"Governance","sort_order":105,"required_permission":"admin:audit:read","enabled":true}`))
	reqMenu.Header.Set("Authorization", "Bearer "+superToken)
	recMenu := httptest.NewRecorder()
	h.ServeHTTP(recMenu, reqMenu)
	if recMenu.Code != http.StatusOK {
		t.Fatalf("expected 200 creating dynamic menu, got %d %s", recMenu.Code, recMenu.Body.String())
	}

	// Support admin now automatically sees the newly created dynamic menu (6 menus total) because support has admin:audit:read!
	reqNav := httptest.NewRequest(http.MethodGet, "/v1/admin/me/navigation", nil)
	reqNav.Header.Set("Authorization", "Bearer "+supportToken)
	recNav := httptest.NewRecorder()
	h.ServeHTTP(recNav, reqNav)
	if !strings.Contains(recNav.Body.String(), "uupdp_desk") {
		t.Fatalf("expected dynamic menu 'uupdp_desk' to appear live for authorized user, got: %s", recNav.Body.String())
	}

	// 4. Explicit Deny Override: deny admin:audit:read for support user -> uupdp_desk & audit menus immediately vanish!
	reqDeny := httptest.NewRequest(http.MethodPut, "/v1/admin/rbac/users/adm_support",
		bytes.NewBufferString(`{"deny_permissions":["admin:audit:read"]}`))
	reqDeny.Header.Set("Authorization", "Bearer "+superToken)
	recDeny := httptest.NewRecorder()
	h.ServeHTTP(recDeny, reqDeny)
	if recDeny.Code != http.StatusOK {
		t.Fatalf("expected 200 applying explicit deny override, got %d %s", recDeny.Code, recDeny.Body.String())
	}

	reqNavAfterDeny := httptest.NewRequest(http.MethodGet, "/v1/admin/me/navigation", nil)
	reqNavAfterDeny.Header.Set("Authorization", "Bearer "+supportToken)
	recNavAfterDeny := httptest.NewRecorder()
	h.ServeHTTP(recNavAfterDeny, reqNavAfterDeny)
	if strings.Contains(recNavAfterDeny.Body.String(), "uupdp_desk") {
		t.Fatalf("expected explicit deny to immediately hide 'uupdp_desk' menu")
	}

	// 5. JIT Tenant Impersonation writes dual SHA-256 audit entries & issues working temporary key
	reqImp := httptest.NewRequest(http.MethodPost, "/v1/admin/tenants/ws_dev_default/impersonate",
		bytes.NewBufferString(`{"ticket_ref":"ZD-9042","reason":"Investigate DMARC alignment failure","read_only":true}`))
	reqImp.Header.Set("Authorization", "Bearer "+superToken)
	recImp := httptest.NewRecorder()
	h.ServeHTTP(recImp, reqImp)
	if recImp.Code != http.StatusCreated || !strings.Contains(recImp.Body.String(), "temporary_api_key") {
		t.Fatalf("expected 201 JIT impersonation token, got %d %s", recImp.Code, recImp.Body.String())
	}

	// Verify platform SHA-256 audit chain integrity
	reqAudit := httptest.NewRequest(http.MethodGet, "/v1/admin/audit-logs/verify", nil)
	reqAudit.Header.Set("Authorization", "Bearer "+superToken)
	recAudit := httptest.NewRecorder()
	h.ServeHTTP(recAudit, reqAudit)
	if recAudit.Code != http.StatusOK || !strings.Contains(recAudit.Body.String(), `"chain_valid":true`) {
		t.Fatalf("expected valid platform SHA-256 audit chain, got %d %s", recAudit.Code, recAudit.Body.String())
	}
}
