package sendit

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestGoSDKSendVerifyAndEdgeCases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk_test_sdk" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"bad key"}}`))
			return
		}
		switch {
		case r.URL.Path == "/v1/emails":
			if r.Header.Get("Idempotency-Key") != "idem-42" {
				t.Errorf("missing Idempotency-Key")
			}
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(SendEmailResponse{ID: "msg_123", Status: "queued", Stream: "tx-default"})
		case r.URL.Path == "/v1/verify":
			_ = json.NewEncoder(w).Encode(VerifyResponse{Email: "budi@gmail.com", Verdict: "deliverable", RiskScore: 5})
		case r.URL.Path == "/v1/suppressions/user+1@example.com":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/v1/trust":
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"code":"rate_limited","message":"slow down"}}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer srv.Close()

	// WithHTTPClient(nil) must not panic
	client := NewClient("sk_test_sdk", WithBaseURL(srv.URL), WithHTTPClient(nil))

	res, err := client.SendEmail(context.Background(), &SendEmailRequest{
		From:       "no-reply@acme.co.id",
		To:         []string{"budi@gmail.com"},
		TemplateID: "tpl_otp_verify",
		Locale:     "id",
		Options:    &SendOptions{Sandbox: true},
	}, "idem-42")
	if err != nil || res.ID != "msg_123" {
		t.Fatalf("SendEmail failed: %+v err=%v", res, err)
	}

	ver, err := client.VerifyEmail(context.Background(), "budi@gmail.com", true)
	if err != nil || ver.Verdict != "deliverable" {
		t.Fatalf("VerifyEmail failed: %+v err=%v", ver, err)
	}

	// 204 No Content + nil dest + URL path escaping
	if err := client.RemoveSuppression(context.Background(), "user+1@example.com"); err != nil {
		t.Fatalf("RemoveSuppression failed on 204: %v", err)
	}

	// Typed *APIError
	_, err = client.GetTrust(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusTooManyRequests || apiErr.Code != "rate_limited" {
		t.Fatalf("expected typed APIError 429 rate_limited, got %v", err)
	}

	// Empty API key rejected client-side
	emptyClient := NewClient("", WithBaseURL(srv.URL))
	if _, err := emptyClient.GetTrust(context.Background()); err == nil {
		t.Fatal("expected empty API key to fail")
	}

	// Verify HMAC-SHA256 webhook helper + empty secret rejection
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	body := `{"type":"email.delivered"}`
	mac := hmac.New(sha256.New, []byte("whsec_demo"))
	mac.Write([]byte(ts + "." + body))
	sig := "v1=" + hex.EncodeToString(mac.Sum(nil))
	if !VerifyWebhookSignature(body, ts, sig, "whsec_demo") {
		t.Fatalf("expected valid webhook signature")
	}
	if VerifyWebhookSignature(body, ts, sig, "") {
		t.Fatalf("empty secret must never validate")
	}
}
