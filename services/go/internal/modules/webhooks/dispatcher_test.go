package webhooks

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestSignedWebhookDeliveryRetryAndReplay(t *testing.T) {
	var failFirst atomic.Bool
	failFirst.Store(true)

	var lastBody, lastTS, lastSig string
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		lastBody = string(b)
		lastTS = r.Header.Get("X-SendIt-Timestamp")
		lastSig = r.Header.Get("X-SendIt-Signature")
		if failFirst.Swap(false) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	disp := NewDispatcher()
	disp.retryDelays = []time.Duration{20 * time.Millisecond}

	_, secret, err := disp.Register("ws_wh", receiver.URL, []string{"guard.blocked"})
	if err != nil {
		t.Fatalf("register webhook: %v", err)
	}

	disp.Emit("ws_wh", "guard.blocked", map[string]any{"message_id": "msg_001"})

	// Wait for initial failure + 20ms retry to succeed
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		dels := disp.ListDeliveries("ws_wh", 10)
		if len(dels) == 1 && dels[0].Status == "delivered" && dels[0].Attempts == 2 {
			if !VerifySignature(lastBody, lastTS, lastSig, secret) {
				t.Fatalf("HMAC-SHA256 webhook signature failed verification")
			}
			// Also verify manual Replay works
			replayed, rErr := disp.Replay(context.Background(), "ws_wh", dels[0].ID)
			if rErr != nil || replayed.Attempts != 3 || replayed.Status != "delivered" {
				t.Fatalf("expected replay to succeed with attempts=3, got %+v err=%v", replayed, rErr)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for webhook retry delivery")
}
