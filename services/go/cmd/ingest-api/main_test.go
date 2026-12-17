package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/auth"
	"github.com/send-it/sendit-core/internal/guardclient"
	"github.com/send-it/sendit-core/internal/relay"
	"github.com/send-it/sendit-core/internal/store"
)

type stubGuard struct {
	verdictFn func(req guardclient.EvaluateRequest) guardclient.GuardVerdict
}

func (s *stubGuard) Evaluate(_ context.Context, req guardclient.EvaluateRequest) (guardclient.GuardVerdict, error) {
	return s.verdictFn(req), nil
}
func (s *stubGuard) Health(_ context.Context) error                              { return nil }
func (s *stubGuard) AddSuppression(_ context.Context, _, _, _ string) error      { return nil }
func (s *stubGuard) RemoveSuppression(_ context.Context, _, _ string) error      { return nil }

func newTestServer(verdictFn func(guardclient.EvaluateRequest) guardclient.GuardVerdict) *Server {
	return NewServer(
		auth.NewFromEnv(),
		&stubGuard{verdictFn: verdictFn},
		store.NewMemoryStore(100),
		relay.New(relay.Config{Driver: relay.DriverNoop}),
		slog.New(slog.NewTextHandler(os.Stdout, nil)),
	)
}

func TestSendEmailPassIdempotencyAndRateLimitHeaders(t *testing.T) {
	srv := newTestServer(func(_ guardclient.EvaluateRequest) guardclient.GuardVerdict {
		return guardclient.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 98}
	})
	handler := srv.Routes()

	body := `{"stream":"tx-default","from":"Acme <no-reply@acme.co.id>","to":["budi@gmail.com"],"subject":"OTP 123456","text":"Code 123456"}`
	req1 := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewBufferString(body))
	req1.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	req1.Header.Set("Idempotency-Key", "otp-test-001")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d: %s", rec1.Code, rec1.Body.String())
	}
	if rec1.Header().Get("X-RateLimit-Limit") == "" {
		t.Fatalf("expected X-RateLimit-Limit header to be set")
	}

	var resp1 map[string]any
	_ = json.Unmarshal(rec1.Body.Bytes(), &resp1)

	req2 := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewBufferString(body))
	req2.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	req2.Header.Set("Idempotency-Key", "otp-test-001")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on idempotency replay, got %d", rec2.Code)
	}
	var resp2 map[string]any
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
	if resp1["id"] != resp2["id"] {
		t.Fatalf("expected identical message id, got %v vs %v", resp1["id"], resp2["id"])
	}
}

func TestBatchSendHandlesMixedPassAndBlock(t *testing.T) {
	srv := newTestServer(func(req guardclient.EvaluateRequest) guardclient.GuardVerdict {
		if strings.Contains(req.Subject, "PHISH") {
			return guardclient.GuardVerdict{Verdict: "block", TriggerLayer: "L4_ai_phish", AIPhishScore: 0.93}
		}
		return guardclient.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 95}
	})

	payload := `{"messages":[
		{"from":"a@acme.co.id","to":["ok@gmail.com"],"subject":"Receipt #1","text":"Paid"},
		{"from":"a@acme.co.id","to":["victim@gmail.com"],"subject":"PHISH Alert","text":"Verify"}
	]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/emails/batch", bytes.NewBufferString(payload))
	req.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for batch, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Total   int            `json:"total"`
		Summary map[string]int `json:"summary"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Total != 2 || resp.Summary["queued"] != 1 || resp.Summary["blocked"] != 1 {
		t.Fatalf("unexpected batch summary: %+v", resp)
	}
}

func TestQuarantineWorkflowAndCircuitBreakerAutoFreeze(t *testing.T) {
	mode := "quarantine"
	srv := newTestServer(func(_ guardclient.EvaluateRequest) guardclient.GuardVerdict {
		if mode == "quarantine" {
			return guardclient.GuardVerdict{Verdict: "quarantine", TriggerLayer: "L3_spam", SpamScore: 6.2}
		}
		return guardclient.GuardVerdict{Verdict: "block", TriggerLayer: "L4_ai_phish", AIPhishScore: 0.95}
	})
	h := srv.Routes()

	// 1. Trigger Quarantine
	reqQ := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewBufferString(`{"from":"a@b.id","to":["u@gmail.com"],"subject":"Gray","text":"Hi"}`))
	reqQ.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recQ := httptest.NewRecorder()
	h.ServeHTTP(recQ, reqQ)
	if recQ.Code != http.StatusAccepted {
		t.Fatalf("expected 202 quarantined, got %d", recQ.Code)
	}
	var qResp map[string]any
	_ = json.Unmarshal(recQ.Body.Bytes(), &qResp)
	qID, _ := qResp["quarantine_id"].(string)
	if qID == "" {
		t.Fatalf("expected quarantine_id in response")
	}

	// 2. Release Quarantine
	reqRel := httptest.NewRequest(http.MethodPost, "/v1/quarantine/"+qID+"/release", nil)
	reqRel.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recRel := httptest.NewRecorder()
	h.ServeHTTP(recRel, reqRel)
	if recRel.Code != http.StatusOK {
		t.Fatalf("expected 200 on quarantine release, got %d: %s", recRel.Code, recRel.Body.String())
	}

	// 3. Trigger 3 Hard Blocks -> 4th call must return 422 workspace_frozen
	mode = "block"
	for i := 0; i < 3; i++ {
		reqB := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewBufferString(`{"from":"a@b.id","to":["u@gmail.com"],"subject":"Scam","text":"Scam"}`))
		reqB.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
		recB := httptest.NewRecorder()
		h.ServeHTTP(recB, reqB)
		if recB.Code != http.StatusUnprocessableEntity {
			t.Fatalf("block %d expected 422, got %d", i+1, recB.Code)
		}
	}

	reqFrozen := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewBufferString(`{"from":"a@b.id","to":["u@gmail.com"],"subject":"Clean","text":"Clean"}`))
	reqFrozen.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recFrozen := httptest.NewRecorder()
	h.ServeHTTP(recFrozen, reqFrozen)
	if !strings.Contains(recFrozen.Body.String(), "workspace_frozen") {
		t.Fatalf("expected workspace_frozen after 3 blocks, got: %s", recFrozen.Body.String())
	}

	// 4. Unfreeze via admin endpoint
	reqUnf := httptest.NewRequest(http.MethodPost, "/v1/trust/unfreeze", nil)
	reqUnf.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recUnf := httptest.NewRecorder()
	h.ServeHTTP(recUnf, reqUnf)
	if recUnf.Code != http.StatusOK {
		t.Fatalf("expected 200 on unfreeze, got %d", recUnf.Code)
	}
}

func TestScopedAPIKeyAndDomainWizardEndpoints(t *testing.T) {
	srv := newTestServer(func(_ guardclient.EvaluateRequest) guardclient.GuardVerdict {
		return guardclient.GuardVerdict{Verdict: "pass"}
	})
	h := srv.Routes()

	// Create a restricted key with ONLY guard:check scope
	reqKey := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewBufferString(`{"name":"Read-Only Guard","scopes":["guard:check"],"env":"test"}`))
	reqKey.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recKey := httptest.NewRecorder()
	h.ServeHTTP(recKey, reqKey)
	if recKey.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating scoped key, got %d: %s", recKey.Code, recKey.Body.String())
	}
	var keyResp struct {
		Plaintext string `json:"plaintext"`
	}
	_ = json.Unmarshal(recKey.Body.Bytes(), &keyResp)

	// Calling /v1/domains with a guard:check-only key must return 403 insufficient_scope
	reqDomDenied := httptest.NewRequest(http.MethodPost, "/v1/domains", bytes.NewBufferString(`{"domain_name":"mail.acme.co.id"}`))
	reqDomDenied.Header.Set("Authorization", "Bearer "+keyResp.Plaintext)
	recDomDenied := httptest.NewRecorder()
	h.ServeHTTP(recDomDenied, reqDomDenied)
	if recDomDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 insufficient_scope, got %d", recDomDenied.Code)
	}

	// Calling /v1/domains with full key succeeds & returns 5 DNS records
	reqDom := httptest.NewRequest(http.MethodPost, "/v1/domains", bytes.NewBufferString(`{"domain_name":"mail.acme.co.id"}`))
	reqDom.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recDom := httptest.NewRecorder()
	h.ServeHTTP(recDom, reqDom)
	if recDom.Code != http.StatusCreated || !strings.Contains(recDom.Body.String(), "s1._domainkey.mail.acme.co.id") {
		t.Fatalf("expected 201 with 2048-bit DKIM DNS record, got %d: %s", recDom.Code, recDom.Body.String())
	}
}
