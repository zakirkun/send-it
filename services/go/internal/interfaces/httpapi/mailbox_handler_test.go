package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/send-it/sendit-core/internal/infrastructure/guard"
)

func TestMailboxProvisioningWebmailComposeInboundGuardAndLinuxConfig(t *testing.T) {
	srv := newTestServer(func(req guard.EvaluateRequest) guard.GuardVerdict {
		if strings.Contains(strings.ToLower(req.Subject), "apk") || len(req.Attachments) > 0 {
			return guard.GuardVerdict{Verdict: "block", Grade: "F", DeliverabilityScore: 5, SpamScore: 15.0, AIPhishScore: 0.96}
		}
		return guard.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 98, SpamScore: 0.2, AIPhishScore: 0.01}
	})
	h := srv.Routes()
	auth := "Bearer sk_test_dev_sendit_001"

	// 1. Create a new custom-domain mailbox
	reqCreate := httptest.NewRequest(http.MethodPost, "/v1/mailboxes",
		bytes.NewBufferString(`{"local_part":"sales","domain":"acme.co.id","display_name":"Acme Sales","quota_mb":2048,"is_catch_all":false}`))
	reqCreate.Header.Set("Authorization", auth)
	recCreate := httptest.NewRecorder()
	h.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 create mailbox, got %d %s", recCreate.Code, recCreate.Body.String())
	}
	var createResp struct {
		Mailbox struct {
			ID      string `json:"id"`
			Address string `json:"address"`
		} `json:"mailbox"`
		AppPassword string `json:"app_password"`
	}
	_ = json.Unmarshal(recCreate.Body.Bytes(), &createResp)
	if createResp.Mailbox.Address != "sales@acme.co.id" || !strings.HasPrefix(createResp.AppPassword, "mbpw_") {
		t.Fatalf("unexpected create response: %+v", createResp)
	}

	// 2. Receive clean inbound message + phishing message -> Guard splits them into Inbox vs Spam
	reqRecvClean := httptest.NewRequest(http.MethodPost, "/v1/mailboxes/receive",
		bytes.NewBufferString(`{"from":"Buyer <buyer@example.com>","to":["sales@acme.co.id"],"subject":"Enterprise Plan Quote","text_body":"Can we get 3M/mo pricing?"}`))
	reqRecvClean.Header.Set("Authorization", auth)
	recRecvClean := httptest.NewRecorder()
	h.ServeHTTP(recRecvClean, reqRecvClean)
	if recRecvClean.Code != http.StatusCreated || !strings.Contains(recRecvClean.Body.String(), `"folder":"inbox"`) {
		t.Fatalf("expected clean inbound message in inbox, got %d %s", recRecvClean.Code, recRecvClean.Body.String())
	}

	reqRecvPhish := httptest.NewRequest(http.MethodPost, "/v1/mailboxes/receive",
		bytes.NewBufferString(`{"from":"Fake <bad@tarif.xyz>","to":["sales@acme.co.id"],"subject":"URGENT APK Update","text_body":"Run attachment","attachment":"tarif.apk"}`))
	reqRecvPhish.Header.Set("Authorization", auth)
	recRecvPhish := httptest.NewRecorder()
	h.ServeHTTP(recRecvPhish, reqRecvPhish)
	if recRecvPhish.Code != http.StatusCreated || !strings.Contains(recRecvPhish.Body.String(), `"folder":"spam"`) {
		t.Fatalf("expected phishing inbound message routed to spam, got %d %s", recRecvPhish.Code, recRecvPhish.Body.String())
	}

	// 3. Compose & send reply from sales@acme.co.id -> support@acme.co.id (local hosted mailbox delivery!)
	reqSend := httptest.NewRequest(http.MethodPost, "/v1/mailboxes/"+createResp.Mailbox.ID+"/send",
		bytes.NewBufferString(`{"to":["support@acme.co.id"],"subject":"Re: Enterprise Plan Quote","text_body":"Handing this enterprise lead to support."}`))
	reqSend.Header.Set("Authorization", auth)
	recSend := httptest.NewRecorder()
	h.ServeHTTP(recSend, reqSend)
	if recSend.Code != http.StatusAccepted || !strings.Contains(recSend.Body.String(), `"local_delivered_count":1`) {
		t.Fatalf("expected 202 send with local delivery to support@acme.co.id, got %d %s", recSend.Code, recSend.Body.String())
	}

	// 4. Verify Native Linux Dovecot + Postfix config export includes sales@acme.co.id
	reqLinux := httptest.NewRequest(http.MethodGet, "/v1/mailboxes/linux-config", nil)
	reqLinux.Header.Set("Authorization", auth)
	recLinux := httptest.NewRecorder()
	h.ServeHTTP(recLinux, reqLinux)
	if recLinux.Code != http.StatusOK || !strings.Contains(recLinux.Body.String(), "sales@acme.co.id") {
		t.Fatalf("expected linux config export with sales@acme.co.id, got %d %s", recLinux.Code, recLinux.Body.String())
	}
}
