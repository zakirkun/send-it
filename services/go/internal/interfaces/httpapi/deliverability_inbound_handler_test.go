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

func TestDeliverabilityDedicatedIPDMARCSegmentsABAgencyAndInbound(t *testing.T) {
	srv := newTestServer(func(_ guard.EvaluateRequest) guard.GuardVerdict {
		return guard.GuardVerdict{Verdict: "pass", Grade: "A", DeliverabilityScore: 95, SpamScore: 0.3}
	})
	h := srv.Routes()

	// 1. Provision Dedicated IP & Advance Warmup Day + Export KumoMTA Config
	reqIP := httptest.NewRequest(http.MethodPost, "/v1/ip-pools/dedicated", bytes.NewBufferString(`{"ip_address":"203.0.113.77","ptr_hostname":"mail.client.co.id","auto_overflow":true}`))
	reqIP.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recIP := httptest.NewRecorder()
	h.ServeHTTP(recIP, reqIP)
	if recIP.Code != http.StatusCreated {
		t.Fatalf("provision dedicated ip failed: %d %s", recIP.Code, recIP.Body.String())
	}

	reqAdv := httptest.NewRequest(http.MethodPost, "/v1/ip-pools/203.0.113.77/warmup/advance", nil)
	reqAdv.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recAdv := httptest.NewRecorder()
	h.ServeHTTP(recAdv, reqAdv)
	if recAdv.Code != http.StatusOK || !strings.Contains(recAdv.Body.String(), `"current_day":2`) {
		t.Fatalf("advance warmup failed: %d %s", recAdv.Code, recAdv.Body.String())
	}

	// 2. Ingest DMARC RUA XML Report
	dmarcXML := `<feedback><report_metadata><org_name>google.com</org_name><report_id>r1</report_id></report_metadata><policy_published><domain>acme.co.id</domain><p>reject</p></policy_published><record><row><source_ip>203.0.113.77</source_ip><count>200</count><policy_evaluated><disposition>none</disposition><dkim>pass</dkim><spf>pass</spf></policy_evaluated></row></record></feedback>`
	reqDM := httptest.NewRequest(http.MethodPost, "/v1/deliverability/dmarc-rua", strings.NewReader(dmarcXML))
	reqDM.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recDM := httptest.NewRecorder()
	h.ServeHTTP(recDM, reqDM)
	if recDM.Code != http.StatusCreated || !strings.Contains(recDM.Body.String(), `"aligned_pass_rate_pct":100`) {
		t.Fatalf("dmarc rua ingest failed: %d %s", recDM.Code, recDM.Body.String())
	}

	// 3. Dynamic Segment Evaluation & A/B Winner Pick
	reqAud := httptest.NewRequest(http.MethodPost, "/v1/audiences", bytes.NewBufferString(`{"name":"VIP List"}`))
	reqAud.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recAud := httptest.NewRecorder()
	h.ServeHTTP(recAud, reqAud)
	var aud struct{ ID string `json:"id"` }
	_ = json.Unmarshal(recAud.Body.Bytes(), &aud)

	for _, body := range []string{
		`{"email":"vip@acme.co.id","first_name":"Andi","locale":"id-ID","attributes":{"plan":"pro"}}`,
		`{"email":"free@gmail.com","first_name":"Budi","locale":"en-US","attributes":{"plan":"free"}}`,
	} {
		rc := httptest.NewRequest(http.MethodPost, "/v1/audiences/"+aud.ID+"/contacts", bytes.NewBufferString(body))
		rc.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
		h.ServeHTTP(httptest.NewRecorder(), rc)
	}

	reqSeg := httptest.NewRequest(http.MethodPost, "/v1/audiences/"+aud.ID+"/segments/evaluate",
		bytes.NewBufferString(`{"name":"Pro ID Users","rules":[{"field":"locale","operator":"equals","value":"id-ID"},{"field":"attr:plan","operator":"equals","value":"pro"}]}`))
	reqSeg.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recSeg := httptest.NewRecorder()
	h.ServeHTTP(recSeg, reqSeg)
	if recSeg.Code != http.StatusOK || !strings.Contains(recSeg.Body.String(), `"matched_count":1`) {
		t.Fatalf("segment evaluation failed: %d %s", recSeg.Code, recSeg.Body.String())
	}

	// A/B Campaign Setup & Winner Selection
	reqCmp := httptest.NewRequest(http.MethodPost, "/v1/campaigns", bytes.NewBufferString(`{"name":"AB Test","audience_id":"`+aud.ID+`","from":"news@acme.co.id","subject":"Base"}`))
	reqCmp.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recCmp := httptest.NewRecorder()
	h.ServeHTTP(recCmp, reqCmp)
	var cmp struct{ ID string `json:"id"` }
	_ = json.Unmarshal(recCmp.Body.Bytes(), &cmp)

	reqAB := httptest.NewRequest(http.MethodPost, "/v1/campaigns/"+cmp.ID+"/ab-setup",
		bytes.NewBufferString(`{"winning_metric":"open_rate","variant_a":{"subject":"Subject A"},"variant_b":{"subject":"Subject B (Better)"}}`))
	reqAB.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recAB := httptest.NewRecorder()
	h.ServeHTTP(recAB, reqAB)
	if recAB.Code != http.StatusOK {
		t.Fatalf("ab setup failed: %d", recAB.Code)
	}

	reqWin := httptest.NewRequest(http.MethodPost, "/v1/campaigns/"+cmp.ID+"/ab-winner",
		bytes.NewBufferString(`{"sent_a":100,"opens_a":20,"sent_b":100,"opens_b":42}`))
	reqWin.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recWin := httptest.NewRecorder()
	h.ServeHTTP(recWin, reqWin)
	if recWin.Code != http.StatusOK || !strings.Contains(recWin.Body.String(), `"winner_label":"B"`) {
		t.Fatalf("expected Variant B to win, got %d %s", recWin.Code, recWin.Body.String())
	}

	// 4. Agency Sub-Account Creation + Isolated Key Issuance
	reqSub := httptest.NewRequest(http.MethodPost, "/v1/workspaces", bytes.NewBufferString(`{"name":"Client Tokopedia Agency","env":"client","data_region":"ap-southeast-3","daily_quota_cap":25000}`))
	reqSub.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recSub := httptest.NewRecorder()
	h.ServeHTTP(recSub, reqSub)
	if recSub.Code != http.StatusCreated {
		t.Fatalf("create sub-account failed: %d", recSub.Code)
	}
	var sub struct{ ID string `json:"id"` }
	_ = json.Unmarshal(recSub.Body.Bytes(), &sub)

	reqSubKey := httptest.NewRequest(http.MethodPost, "/v1/workspaces/"+sub.ID+"/issue-key", nil)
	reqSubKey.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recSubKey := httptest.NewRecorder()
	h.ServeHTTP(recSubKey, reqSubKey)
	if recSubKey.Code != http.StatusCreated || !strings.Contains(recSubKey.Body.String(), "sk_live_") {
		t.Fatalf("issue sub-account key failed: %d %s", recSubKey.Code, recSubKey.Body.String())
	}

	// 5. Inbound Email-to-Webhook MIME Parse
	inbPayload := `{"raw_mime":"From: Buyer <buyer@gmail.com>\r\nTo: support@acme.co.id\r\nSubject: Order Help\r\n\r\nNeed invoice copy."}`
	reqInb := httptest.NewRequest(http.MethodPost, "/v1/inbound/parse", bytes.NewBufferString(inbPayload))
	reqInb.Header.Set("Authorization", "Bearer sk_test_dev_sendit_001")
	recInb := httptest.NewRecorder()
	h.ServeHTTP(recInb, reqInb)
	if recInb.Code != http.StatusCreated || !strings.Contains(recInb.Body.String(), `"guard_verdict":"pass"`) {
		t.Fatalf("inbound parse failed: %d %s", recInb.Code, recInb.Body.String())
	}
}
