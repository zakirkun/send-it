package sendit

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestGoSDKSendVerifyAndWebhookSignature(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk_test_sdk" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/emails":
			if r.Header.Get("Idempotency-Key") != "idem-42" {
				t.Errorf("missing Idempotency-Key")
			}
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(SendEmailResponse{ID: "msg_123", Status: "queued", Stream: "tx-default"})
		case "/v1/verify":
			_ = json.NewEncoder(w).Encode(VerifyResponse{Email: "budi@gmail.com", Verdict: "deliverable", RiskScore: 5})
		}
	}))
	defer srv.Close()

	client := NewClient("sk_test_sdk", WithBaseURL(srv.URL))

	res, err := client.SendEmail(context.Background(), &SendEmailRequest{
		From:    "no-reply@acme.co.id",
		To:      []string{"budi@gmail.com"},
		Subject: "OTP",
		Text:    "492810",
	}, "idem-42")
	if err != nil || res.ID != "msg_123" {
		t.Fatalf("SendEmail failed: %+v err=%v", res, err)
	}

	ver, err := client.VerifyEmail(context.Background(), "budi@gmail.com", true)
	if err != nil || ver.Verdict != "deliverable" {
		t.Fatalf("VerifyEmail failed: %+v err=%v", ver, err)
	}

	// Verify HMAC-SHA256 webhook helper
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	body := `{"type":"email.delivered"}`
	mac := hmac.New(sha256.New, []byte("whsec_demo"))
	mac.Write([]byte(ts + "." + body))
	sig := "v1=" + hex.EncodeToString(mac.Sum(nil))
	if !VerifyWebhookSignature(body, ts, sig, "whsec_demo") {
		t.Fatalf("expected valid webhook signature")
	}
}
