package analytics

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestClickHouseBatchIngestorFlushesNDJSON(t *testing.T) {
	var mu sync.Mutex
	var receivedQueries []string
	var receivedBodies []string

	mockCH := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		receivedQueries = append(receivedQueries, r.URL.Query().Get("query"))
		receivedBodies = append(receivedBodies, string(body))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer mockCH.Close()

	ing := NewBatchIngestor(ClickHouseConfig{
		BaseURL:       mockCH.URL,
		User:          "sendit",
		Password:      "secret",
		Database:      "sendit",
		BatchSize:     2,
		FlushInterval: 50 * time.Millisecond,
	}, nil)

	ing.EnqueueEmailEvent(EmailEventRow{
		EventID:         "evt_1",
		MessageID:       "msg_1",
		WorkspaceID:     "ws_dev_default",
		StreamType:      "transactional",
		DomainName:      "acme.co.id",
		RecipientHash:   HashEmailSHA256("Budi@Gmail.com"),
		RecipientDomain: "gmail.com",
		RecipientISP:    ClassifyISP("gmail.com"),
		EventType:       "accepted",
		DeliveryBackend: "kumomta",
	})
	ing.EnqueueGuardAudit(GuardAuditRow{
		AuditID:          "aud_1",
		MessageID:        "msg_1",
		WorkspaceID:      "ws_dev_default",
		StreamType:       "transactional",
		TrustTier:        "T2",
		GuardMode:        "balanced",
		Verdict:          "pass",
		TriggeredSymbols: []string{"CLEAN"},
	})
	// Close synchronously flushes both channels.
	ing.Close()

	mu.Lock()
	defer mu.Unlock()
	if len(receivedQueries) != 2 {
		t.Fatalf("expected 2 ClickHouse INSERT batches (email_events + guard_audit_logs), got %d", len(receivedQueries))
	}
	joinedQueries := strings.Join(receivedQueries, "\n")
	if !strings.Contains(joinedQueries, "INSERT INTO sendit.email_events FORMAT JSONEachRow") {
		t.Fatalf("missing email_events INSERT query: %s", joinedQueries)
	}
	if !strings.Contains(joinedQueries, "INSERT INTO sendit.guard_audit_logs FORMAT JSONEachRow") {
		t.Fatalf("missing guard_audit_logs INSERT query: %s", joinedQueries)
	}
	joinedBodies := strings.Join(receivedBodies, "\n")
	if !strings.Contains(joinedBodies, `"recipient_isp":"gmail"`) || !strings.Contains(joinedBodies, `"verdict":"pass"`) {
		t.Fatalf("unexpected ClickHouse NDJSON payload: %s", joinedBodies)
	}
}
