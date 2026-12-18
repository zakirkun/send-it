package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

var (
	// ErrBlockedIP is returned when an outbound connection resolves to a disallowed IP range.
	ErrBlockedIP = errors.New("outbound connection to private, loopback, or restricted IP is blocked")
	// ErrRedirectBlocked is returned when an outbound HTTP client attempts to follow a redirect to a disallowed target.
	ErrRedirectBlocked = errors.New("HTTP redirects are disallowed for outbound webhook/alert requests")

	strictLoopbackInTests atomic.Bool

	cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")
	benchPrefix = netip.MustParsePrefix("198.18.0.0/15")
	zeroPrefix  = netip.MustParsePrefix("0.0.0.0/8")
)

// SetStrictLoopbackInTests toggles blocking loopback addresses during `go test` runs
// so SSRF regression tests can verify loopback blocking end-to-end.
func SetStrictLoopbackInTests(strict bool) {
	strictLoopbackInTests.Store(strict)
}

func allowLoopbackNow() bool {
	if strictLoopbackInTests.Load() {
		return false
	}
	if testing.Testing() {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("SENDIT_ALLOW_LOOPBACK_EGRESS")), "true")
}

// ValidateAddr strictly checks whether a netip.Addr is safe for public outbound connections.
// If allowLoopback is false (the production default), loopback addresses are also rejected.
func ValidateAddr(addr netip.Addr, allowLoopback bool) error {
	if !addr.IsValid() {
		return fmt.Errorf("%w: invalid address", ErrBlockedIP)
	}
	ip := addr.Unmap()
	if ip.IsLoopback() {
		if allowLoopback {
			return nil
		}
		return fmt.Errorf("%w: loopback %s", ErrBlockedIP, ip)
	}
	if ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return fmt.Errorf("%w: restricted %s", ErrBlockedIP, ip)
	}
	if ip.Is4() {
		if cgnatPrefix.Contains(ip) || benchPrefix.Contains(ip) || zeroPrefix.Contains(ip) {
			return fmt.Errorf("%w: reserved IPv4 %s", ErrBlockedIP, ip)
		}
	}
	return nil
}

// ValidateIPString parses an IP string or host:port and validates its IP address.
func ValidateIPString(hostOrAddr string, allowLoopback bool) error {
	host := strings.TrimSpace(hostOrAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("%w: unparseable IP %q", ErrBlockedIP, host)
	}
	return ValidateAddr(addr, allowLoopback)
}

// SafeControl returns a net.Dialer.Control callback that rejects connections to disallowed IPs
// after DNS resolution and before connect(2) executes, preventing DNS rebinding SSRF.
func SafeControl(allowLoopback bool) func(network, address string, c syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		return ValidateIPString(address, allowLoopback)
	}
}

// NewSafeDialer builds a net.Dialer protected against SSRF (blocking private, link-local,
// CGNAT, multicast, unspecified, and—in production—loopback IPs).
func NewSafeDialer(timeout time.Duration) *net.Dialer {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			return ValidateIPString(address, allowLoopbackNow())
		},
	}
}

// NewStrictDialer builds a net.Dialer that ALWAYS blocks loopback and private IPs, even in tests.
func NewStrictDialer(timeout time.Duration) *net.Dialer {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 30 * time.Second,
		Control:   SafeControl(false),
	}
}

// ValidateOutboundURL validates an HTTP/HTTPS URL before issuing an outbound webhook/alert request.
func ValidateOutboundURL(rawURL string) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, errors.New("outbound URL is required")
	}
	if strings.ContainsAny(trimmed, "\r\n\t") {
		return nil, errors.New("outbound URL contains invalid control characters")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid outbound URL: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("unsupported URL scheme %q (only http/https allowed)", parsed.Scheme)
	}
	if parsed.User != nil {
		return nil, errors.New("URL userinfo credentials are not permitted")
	}
	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return nil, errors.New("outbound URL must include a hostname")
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if vErr := ValidateAddr(ip, allowLoopbackNow()); vErr != nil {
			return nil, vErr
		}
	} else if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		if !allowLoopbackNow() {
			return nil, fmt.Errorf("%w: localhost target", ErrBlockedIP)
		}
	}
	return parsed, nil
}

// NewSafeHTTPClient builds an HTTP client that blocks SSRF targets and refuses HTTP 30x redirects.
func NewSafeHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	dialer := NewSafeDialer(timeout)
	transport := &http.Transport{
		Proxy: nil, // Never honor untrusted ambient proxies for tenant webhooks
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return ErrRedirectBlocked
		},
	}
}
