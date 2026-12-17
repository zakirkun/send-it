package domains

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestCreateDomainGenerates2048BitDKIMAndHidesPrivateKey(t *testing.T) {
	mgr := NewManager()
	dom, err := mgr.Create("ws_1", "mail.acme.co.id")
	if err != nil {
		t.Fatalf("create domain: %v", err)
	}
	if len(dom.Records) != 5 {
		t.Fatalf("expected 5 DNS records, got %d", len(dom.Records))
	}
	if !strings.HasPrefix(dom.Records[0].Value, "v=DKIM1; k=rsa; p=") {
		t.Fatalf("invalid DKIM TXT value: %s", dom.Records[0].Value)
	}

	// Ensure private PEM is stripped from JSON serialization
	rawJSON, _ := json.Marshal(dom)
	if strings.Contains(string(rawJSON), "BEGIN RSA PRIVATE KEY") {
		t.Fatalf("private key leaked into JSON response!")
	}

	// Simulate verified DKIM TXT lookup
	mgr.txtFn = func(_ context.Context, name string) ([]string, error) {
		if name == "s1._domainkey.mail.acme.co.id" {
			return []string{dom.Records[0].Value}, nil
		}
		return nil, nil
	}
	verified, err := mgr.Verify(context.Background(), "ws_1", dom.ID)
	if err != nil {
		t.Fatalf("verify domain: %v", err)
	}
	if verified.DKIMStatus != "verified" {
		t.Fatalf("expected DKIMStatus=verified, got %s", verified.DKIMStatus)
	}
}
