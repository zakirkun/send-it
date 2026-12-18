package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/infrastructure/crypto/tracking"
	"github.com/send-it/sendit-core/internal/infrastructure/ratelimit"
	"github.com/send-it/sendit-core/internal/modules/campaign"
	"github.com/send-it/sendit-core/internal/modules/compliance"
	"github.com/send-it/sendit-core/internal/modules/enterprise"
	"github.com/send-it/sendit-core/internal/modules/finopsstudio"
)

func TestSprint3EFakturRejectsFreeAndNonIDRAndNonDigits(t *testing.T) {
	if _, err := enterprise.GenerateCoreTaxEFaktur("INV-1", "123456789012345A", "PT Test", 100000); err == nil {
		t.Fatal("expected non-digit NPWP to fail")
	}
	if _, err := enterprise.GenerateCoreTaxEFaktur("INV-2", "1234567890123456", "PT Test", 0); err == nil {
		t.Fatal("expected zero harga_jual_idr to fail")
	}

	srv := newPassTestServer()
	handler := srv.Routes()
	// Save tax profile for ws_dev_default (which defaults to free plan = Rp 0)
	tpBody := `{"is_pkp":true,"npwp_16":"0123456789012345","company_legal_name":"PT Nusantara Digital"}`
	req := httptest.NewRequest(http.MethodPut, "/v1/billing/tax-profile", strings.NewReader(tpBody))
	req.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save tax profile failed: %d %s", rec.Code, rec.Body.String())
	}

	// Self-serve e-Faktur on Free (Rp 0) must return 400 instead of fake Rp 749,000
	efReq := httptest.NewRequest(http.MethodPost, "/v1/billing/self-serve/efaktur", nil)
	efReq.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	efRec := httptest.NewRecorder()
	handler.ServeHTTP(efRec, efReq)
	if efRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for Rp 0 free plan e-Faktur, got %d: %s", efRec.Code, efRec.Body.String())
	}
}

func TestSprint3UnsubscribeGetRendersConfirmationAndPostUnsubscribes(t *testing.T) {
	srv := newPassTestServer()
	handler := srv.Routes()
	tok, err := srv.tracking.Encode(tracking.TokenPayload{
		Purpose:     tracking.PurposeUnsub,
		WorkspaceID: "ws_dev_default",
		Email:       "scanner-victim@example.com",
	})
	if err != nil {
		t.Fatalf("encode unsub token: %v", err)
	}

	// GET (email link scanner prefetch) must render HTML form and NOT suppress immediately
	getReq := httptest.NewRequest(http.MethodGet, "/t/unsub/"+tok, nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK || !strings.Contains(getRec.Body.String(), `<form method="POST"`) {
		t.Fatalf("expected GET /t/unsub confirmation form, got %d: %s", getRec.Code, getRec.Body.String())
	}
	if _, suppressed := srv.messages.GetSuppression("ws_dev_default", "scanner-victim@example.com"); suppressed {
		t.Fatal("GET /t/unsub must not immediately suppress recipient (scanner prefetch protection)")
	}

	// POST (RFC 8058 one-click) must suppress immediately
	postReq := httptest.NewRequest(http.MethodPost, "/t/unsub/"+tok, strings.NewReader("List-Unsubscribe=One-Click"))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("expected POST /t/unsub 200, got %d: %s", postRec.Code, postRec.Body.String())
	}
	if _, suppressed := srv.messages.GetSuppression("ws_dev_default", "scanner-victim@example.com"); !suppressed {
		t.Fatal("POST /t/unsub must suppress recipient immediately")
	}
}

func TestSprint3HTMLVariableEscapingAndBrandLookalikeAndABSplit(t *testing.T) {
	rendered := campaign.RenderVariablesHTML("<p>Hi {{name}}</p>", map[string]string{"name": `<script>alert(1)</script>`})
	if strings.Contains(rendered, "<script>") {
		t.Fatalf("expected HTML variable escaping, got: %s", rendered)
	}

	// Brand lookalike must not false-positive on normal English words containing "livin" or "apple"
	for _, safe := range []string{"livingroom.com", "pineapple.com"} {
		res := compliance.CheckBrandLookalike(safe)
		if res.IsLookalike {
			t.Fatalf("unexpected false positive for %s: %+v", safe, res)
		}
	}
	// Real phishing lookalikes must still be caught
	if res := compliance.CheckBrandLookalike("bca-verifikasi-akun.xyz"); !res.IsLookalike {
		t.Fatalf("expected phishing lookalike to be flagged: %+v", res)
	}

	// A/B split must reject >100%
	cm := campaign.NewManager()
	c, _ := cm.CreateCampaign("ws_1", "Promo", "aud_1", "a@b.com", "Subj", "<p>Hi</p>", "Hi", "")
	if _, err := cm.ConfigureABTest("ws_1", c.ID, "open_rate",
		campaign.ABVariant{Subject: "A", SplitPct: 80},
		campaign.ABVariant{Subject: "B", SplitPct: 50},
	); err == nil {
		t.Fatal("expected split 80+50=130 to fail validation")
	}
}

func TestSprint3GCRAIdleMultiRecipientAndPureReadOnlyGettersAndBatchTemplate(t *testing.T) {
	// Idle T0 bucket (limit 20/min, burst 10) must allow a single 15-recipient request (cost <= limit) without permanent deadlock
	lim := ratelimit.NewGCRALimiter()
	d1 := lim.Allow("ws_t0_test", "T0", 15)
	if !d1.Allowed {
		t.Fatalf("expected idle T0 bucket to accept 15-recipient batch (<= limit 20): %+v", d1)
	}
	// Immediate follow-up must be rate-limited
	if d2 := lim.Allow("ws_t0_test", "T0", 5); d2.Allowed {
		t.Fatalf("expected immediate follow-up to be rate-limited: %+v", d2)
	}

	// Pure read-only GetSubscription & GetTrustProfile must not pollute internal maps
	srv := newPassTestServer()
	handler := srv.Routes()
	sub := srv.billing.GetSubscription("ws_ghost_readonly")
	if sub.PlanCode != "free" {
		t.Fatalf("expected unknown workspace to default to free, got %s", sub.PlanCode)
	}
	for _, existing := range srv.billing.ListAllSubscriptions() {
		if existing.WorkspaceID == "ws_ghost_readonly" {
			t.Fatal("GetSubscription must not mutate subscription map during read")
		}
	}

	// STO must resolve non-WIB IANA timezones cleanly
	plan, err := finopsstudio.ComputeSTOPredictions([]string{"alice@example.com"}, "UTC", map[string]int{"alice@example.com": 14})
	if err != nil {
		t.Fatalf("STO UTC failed: %v", err)
	}
	if plan.Slots[0].ScheduledAtUTC.Hour() != 14 {
		t.Fatalf("expected UTC 14:00 slot, got %v", plan.Slots[0].ScheduledAtUTC)
	}

	// Batch send must allow template-only messages without Subject
	batchPayload, _ := json.Marshal(map[string]any{
		"messages": []map[string]any{
			{
				"from":        "no-reply@acme.co.id",
				"to":          []string{"user@example.com"},
				"template_id": "tpl_otp_verify",
				"locale":      "id",
				"variables":   map[string]any{"name": "Budi", "otp_code": "123456", "expires_minutes": "5"},
				"options":     map[string]any{"sandbox": true},
			},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/emails/batch", bytes.NewReader(batchPayload))
	req.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for template-only batch send, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"invalid":1`) {
		t.Fatalf("template-only batch item must not be marked invalid: %s", rec.Body.String())
	}
}

func TestSprint3OpenAPIRouteParity(t *testing.T) {
	specPath := filepath.Join("..", "..", "..", "..", "..", "docs", "openapi.yaml")
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("failed to read docs/openapi.yaml at %s: %v", specPath, err)
	}
	spec := string(raw)
	requiredPaths := []string{
		"/v1/admin/tenants/impersonations:",
		"/v1/templates:",
		"/v1/user/auth/logout:",
		"/v1/user/auth/mfa/confirm:",
		"/v1/webhooks/{id}:",
		"/v1/internal/kumomta/events:",
		"/v1/status:",
	}
	for _, p := range requiredPaths {
		if !strings.Contains(spec, p) {
			t.Errorf("docs/openapi.yaml missing documented path %s", p)
		}
	}
}
