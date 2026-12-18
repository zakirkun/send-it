package netguard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestValidateIPBlocksPrivateMetadataAndLoopback(t *testing.T) {
	blocked := []string{
		"127.0.0.1:8081",
		"[::1]:8081",
		"169.254.169.254:80",
		"10.0.0.1:25",
		"172.16.0.5:443",
		"192.168.1.10:80",
		"100.64.0.1:80",
		"0.0.0.0:25",
		"[fe80::1]:80",
		"[fc00::1]:80",
		"[::ffff:127.0.0.1]:8081",
		"[::ffff:169.254.169.254]:80",
	}
	for _, addr := range blocked {
		if err := ValidateIPString(addr, false); err == nil {
			t.Fatalf("expected %s to be blocked by SSRF guard", addr)
		}
	}

	allowed := []string{
		"93.184.216.34:443",
		"8.8.8.8:25",
		"[2606:2800:220:1:248:1893:25c8:1946]:443",
	}
	for _, addr := range allowed {
		if err := ValidateIPString(addr, false); err != nil {
			t.Fatalf("expected public IP %s to be allowed, got: %v", addr, err)
		}
	}
}

func TestSafeHTTPClientBlocksLoopbackWhenStrictAndBlocksRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer srv.Close()

	// 1. Even with test loopback enabled, redirects must be blocked.
	client := NewSafeHTTPClient(3 * time.Second)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if _, err := client.Do(req); err == nil {
		t.Fatalf("expected HTTP redirect to be blocked")
	}

	// 2. With strict loopback enforcement enabled, dialing 127.0.0.1 must fail.
	SetStrictLoopbackInTests(true)
	defer SetStrictLoopbackInTests(false)

	req2, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if _, err := client.Do(req2); err == nil {
		t.Fatalf("expected loopback dial to be blocked in strict mode")
	}
}
