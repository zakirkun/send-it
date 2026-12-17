package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/send-it/sendit-core/internal/auth"
	"github.com/send-it/sendit-core/internal/guardclient"
	"github.com/send-it/sendit-core/internal/relay"
	"github.com/send-it/sendit-core/internal/store"
)

type stubGuard struct {
	verdict guardclient.GuardVerdict
}

func (s *stubGuard) Evaluate(_ context.Context, _ guardclient.EvaluateRequest) (guardclient.GuardVerdict, error) {
	return s.verdict, nil
}
func (s *stubGuard) Health(_ context.Context) error { return nil }

func TestSendEmailPassAndIdempotency(t *testing.T) {
	srv := NewServer(
		auth.NewFromEnv(),
		&stubGuard{verdict: guardclient.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 98}},
		store.NewMemoryStore(50),
		relay.New(relay.Config{Driver: relay.DriverNoop}),
		slog.New(slog.NewTextHandler(os.Stdout, nil)),
	)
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

func TestSendEmailBlockedReturns422(t *testing.T) {
	srv := NewServer(
		auth.NewFromEnv(),
		&stubGuard{verdict: guardclient.GuardVerdict{
			Verdict:          "block",
			TriggerLayer:     "L4_ai_phish",
			AIPhishScore:     0.94,
			AIThreatCategory: "brand_impersonation",
		}},
		store.NewMemoryStore(50),
		relay.New(relay.Config{Driver: relay.DriverNoop}),
		slog.New(slog.NewTextHandler(os.Stdout, nil)),
	)

	body := `{"from":"Fake <alert@scam.xyz>","to":["victim@gmail.com"],"subject":"Urgent","text":"Verify now"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 Unprocessable Entity on Guard block, got %d", rec.Code)
	}
}
