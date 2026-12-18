package billing

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func TestIndonesiaPPN11PercentAndOverageCalculation(t *testing.T) {
	mgr := NewManager()
	_, err := mgr.SetSubscription("ws_id", "starter", "IDR", "midtrans")
	if err != nil {
		t.Fatalf("set subscription: %v", err)
	}
	// Starter includes 50,000 emails; send 52,500 -> 3 overage 1k blocks (3 * Rp 9,000 = Rp 27,000)
	mgr.RecordUsage("ws_id", "tx", 52500)
	inv := mgr.CalculateInvoice("ws_id")

	if inv.SubtotalMinor != 229000 || inv.OverageMinor != 27000 {
		t.Fatalf("unexpected IDR subtotal/overage: %+v", inv)
	}
	// Base = 256,000 -> 11% effective PPN = 28,160 -> Total = 284,160
	if inv.TaxMinor != 28160 || inv.TotalMinor != 284160 {
		t.Fatalf("expected 11%% PPN 28160 & total 284160, got %+v", inv)
	}
}

func TestMidtransAndStripeWebhookSignatures(t *testing.T) {
	// Midtrans SHA-512
	sum := sha512.Sum512([]byte("ORD-001200256000.00SB-Mid-server-secret"))
	sig := hex.EncodeToString(sum[:])
	if !VerifyMidtransSignature("ORD-001", "200", "256000.00", "SB-Mid-server-secret", sig) {
		t.Fatalf("expected valid Midtrans SHA-512 signature")
	}

	// Stripe HMAC-SHA256 with fresh timestamp and multi-v1 key rotation
	body := `{"type":"invoice.paid"}`
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	mac := hmac.New(sha256.New, []byte("whsec_stripe_test"))
	mac.Write([]byte(ts + "." + body))
	header := "t=" + ts + ",v1=deadbeef,v1=" + hex.EncodeToString(mac.Sum(nil))
	if !VerifyStripeSignature(body, header, "whsec_stripe_test") {
		t.Fatalf("expected valid Stripe HMAC-SHA256 signature")
	}
	// Expired replay timestamp (>5m old) MUST be rejected
	staleTS := strconv.FormatInt(time.Now().UTC().Add(-10*time.Minute).Unix(), 10)
	staleMac := hmac.New(sha256.New, []byte("whsec_stripe_test"))
	staleMac.Write([]byte(staleTS + "." + body))
	staleHeader := "t=" + staleTS + ",v1=" + hex.EncodeToString(staleMac.Sum(nil))
	if VerifyStripeSignature(body, staleHeader, "whsec_stripe_test") {
		t.Fatalf("expected expired Stripe webhook timestamp to be rejected")
	}
}
