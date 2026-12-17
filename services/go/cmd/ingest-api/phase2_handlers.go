package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/send-it/sendit-core/internal/billing"
	"github.com/send-it/sendit-core/internal/campaigns"
	"github.com/send-it/sendit-core/internal/guardclient"
	"github.com/send-it/sendit-core/internal/tracking"
	"github.com/send-it/sendit-core/internal/verifier"
)

func (s *Server) registerPhase2Routes(mux *http.ServeMux) {
	// Deep Email Verifier
	mux.HandleFunc("POST /v1/verify", s.handleVerifyEmail)
	mux.HandleFunc("POST /v1/verify/bulk", s.handleVerifyBulk)

	// Audiences, Contacts, CSV Hygiene & UU PDP / GDPR DSAR Erasure
	mux.HandleFunc("GET /v1/audiences", s.handleListAudiences)
	mux.HandleFunc("POST /v1/audiences", s.handleCreateAudience)
	mux.HandleFunc("GET /v1/audiences/{id}/contacts", s.handleListContacts)
	mux.HandleFunc("POST /v1/audiences/{id}/contacts", s.handleUpsertContact)
	mux.HandleFunc("POST /v1/audiences/{id}/import", s.handleImportCSV)
	mux.HandleFunc("DELETE /v1/contacts/{id}/erase", s.handleEraseContactDSAR)

	// Templates & Broadcast Campaigns (Pre-Flight Guard + RFC 8058 Auto-Injection)
	mux.HandleFunc("GET /v1/templates", s.handleListTemplates)
	mux.HandleFunc("POST /v1/templates", s.handleCreateTemplate)
	mux.HandleFunc("GET /v1/campaigns", s.handleListCampaigns)
	mux.HandleFunc("POST /v1/campaigns", s.handleCreateCampaign)
	mux.HandleFunc("POST /v1/campaigns/{id}/preflight", s.handlePreflightCampaign)
	mux.HandleFunc("POST /v1/campaigns/{id}/send", s.handleSendCampaign)

	// Public Tracking Edge & RFC 8058 One-Click Unsubscribe (Signed Token Verified)
	mux.HandleFunc("GET /t/open/{token}", s.handleTrackOpen)
	mux.HandleFunc("GET /t/click/{token}", s.handleTrackClick)
	mux.HandleFunc("POST /t/unsub/{token}", s.handleRFC8058Unsubscribe)
	mux.HandleFunc("GET /t/unsub/{token}", s.handleRFC8058Unsubscribe)

	// Dual-Currency Billing (IDR Midtrans/Xendit 11% PPN & USD Stripe)
	mux.HandleFunc("GET /v1/billing/summary", s.handleBillingSummary)
	mux.HandleFunc("POST /v1/billing/subscription", s.handleSetSubscription)
	mux.HandleFunc("POST /v1/billing/webhooks/midtrans", s.handleMidtransWebhook)
	mux.HandleFunc("POST /v1/billing/webhooks/stripe", s.handleStripeWebhook)
}

// --- Deep Email Verifier ---

func (s *Server) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "verify:run")
	if !ok {
		return
	}
	var req struct {
		Email     string `json:"email"`
		SMTPProbe bool   `json:"smtp_probe"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.Email) == "" {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Field 'email' is required.")
		return
	}
	res := s.verifier.Verify(r.Context(), req.Email, req.SMTPProbe)
	s.billing.RecordUsage(principal.WorkspaceID, "verify", 1)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleVerifyBulk(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "verify:run")
	if !ok {
		return
	}
	var req struct {
		Emails    []string `json:"emails"`
		SMTPProbe bool     `json:"smtp_probe"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil || len(req.Emails) == 0 || len(req.Emails) > 100 {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Provide between 1 and 100 emails.")
		return
	}
	results := make([]verifier.Result, 0, len(req.Emails))
	summary := map[string]int{"deliverable": 0, "risky": 0, "undeliverable": 0, "unknown": 0}
	for _, em := range req.Emails {
		res := s.verifier.Verify(r.Context(), em, req.SMTPProbe)
		summary[res.Verdict]++
		results = append(results, res)
	}
	s.billing.RecordUsage(principal.WorkspaceID, "verify", int64(len(req.Emails)))
	writeJSON(w, http.StatusOK, map[string]any{
		"total":   len(results),
		"summary": summary,
		"results": results,
	})
}

// --- Audiences, Contacts & UU PDP / GDPR Consent ---

func (s *Server) handleListAudiences(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "contacts:write")
	if !ok {
		return
	}
	items := s.audiences.ListAudiences(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleCreateAudience(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "contacts:write")
	if !ok {
		return
	}
	var req struct {
		Name            string `json:"name"`
		PhysicalAddress string `json:"physical_address"`
		DoubleOptIn     bool   `json:"double_opt_in"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	aud, err := s.audiences.CreateAudience(principal.WorkspaceID, req.Name, req.PhysicalAddress, req.DoubleOptIn)
	if err != nil {
		writeError(w, http.StatusBadRequest, "audience_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, aud)
}

func (s *Server) handleListContacts(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "contacts:write")
	if !ok {
		return
	}
	items := s.audiences.ListContacts(principal.WorkspaceID, r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleUpsertContact(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "contacts:write")
	if !ok {
		return
	}
	var req struct {
		Email        string            `json:"email"`
		FirstName    string            `json:"first_name"`
		LastName     string            `json:"last_name"`
		Locale       string            `json:"locale"`
		ConsentBasis string            `json:"consent_basis"`
		Source       string            `json:"source"`
		Attributes   map[string]string `json:"attributes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	cnt, err := s.audiences.UpsertContact(
		principal.WorkspaceID, r.PathValue("id"),
		req.Email, req.FirstName, req.LastName, req.Locale, req.ConsentBasis, req.Source, r.RemoteAddr, req.Attributes,
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, "contact_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, cnt)
}

func (s *Server) handleImportCSV(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "contacts:write")
	if !ok {
		return
	}
	var req struct {
		CSV string `json:"csv"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	summary, err := s.audiences.ImportCSV(principal.WorkspaceID, r.PathValue("id"), req.CSV, r.RemoteAddr)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	code := http.StatusOK
	if summary.QuarantinedList {
		code = http.StatusUnprocessableEntity
	}
	writeJSON(w, code, summary)
}

func (s *Server) handleEraseContactDSAR(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "contacts:write")
	if !ok {
		return
	}
	origEmail, erasedContact, err := s.audiences.EraseDSAR(principal.WorkspaceID, r.PathValue("id"), r.RemoteAddr)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	if origEmail != "" {
		s.store.AddSuppression(principal.WorkspaceID, origEmail, "unsubscribe", "")
		_ = s.guard.AddSuppression(r.Context(), principal.WorkspaceID, origEmail, "dsar_erase")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "erased_uupdp_gdpr",
		"contact": erasedContact,
	})
}

// --- Templates & Broadcast Campaigns ---

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	items := s.campaigns.ListTemplates(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	var req struct {
		Name     string `json:"name"`
		Engine   string `json:"engine"`
		Subject  string `json:"subject"`
		HTMLBody string `json:"html_body"`
		TextBody string `json:"text_body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	tpl, err := s.campaigns.CreateTemplate(principal.WorkspaceID, req.Name, req.Engine, req.Subject, req.HTMLBody, req.TextBody)
	if err != nil {
		writeError(w, http.StatusBadRequest, "template_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, tpl)
}

func (s *Server) handleListCampaigns(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	items := s.campaigns.ListCampaigns(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *Server) handleCreateCampaign(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	var req struct {
		Name       string `json:"name"`
		AudienceID string `json:"audience_id"`
		TemplateID string `json:"template_id"`
		From       string `json:"from"`
		Subject    string `json:"subject"`
		HTMLBody   string `json:"html_body"`
		TextBody   string `json:"text_body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	if _, exists := s.audiences.GetAudience(principal.WorkspaceID, req.AudienceID); !exists {
		writeError(w, http.StatusBadRequest, "invalid_audience", "audience_id not found.")
		return
	}
	cmp, err := s.campaigns.CreateCampaign(principal.WorkspaceID, req.Name, req.AudienceID, req.TemplateID, req.From, req.Subject, req.HTMLBody, req.TextBody)
	if err != nil {
		writeError(w, http.StatusBadRequest, "campaign_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, cmp)
}

func (s *Server) handlePreflightCampaign(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	cmp, found := s.campaigns.GetCampaign(principal.WorkspaceID, r.PathValue("id"))
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Campaign not found.")
		return
	}

	// Simulate broadcast payload WITH Send-It's automatic RFC 8058 headers & unsubscribe footer
	verdict, err := s.guard.Evaluate(r.Context(), guardclient.EvaluateRequest{
		WorkspaceID: principal.WorkspaceID,
		TrustTier:   principal.TrustTier,
		StreamType:  "broadcast",
		From:        cmp.From,
		To:          []string{"preflight@gmail.com"},
		Subject:     cmp.Subject,
		HTML:        cmp.HTMLBody + "<p><a href=\"https://trk.send-it.io/t/unsub/preview\">Unsubscribe</a></p>",
		Text:        cmp.TextBody + "\nUnsubscribe: https://trk.send-it.io/t/unsub/preview",
		Headers: map[string]string{
			"List-Unsubscribe":      "<https://trk.send-it.io/t/unsub/preview>",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
		DryRun: true,
	})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "guard_unavailable", "Send-It Guard unreachable.")
		return
	}

	passed := verdict.Verdict != "block"
	updated, _ := s.campaigns.UpdatePreflight(principal.WorkspaceID, cmp.ID, passed, verdict.SpamScore, verdict.Grade)
	writeJSON(w, http.StatusOK, map[string]any{
		"passed":   passed,
		"campaign": updated,
		"guard":    verdict,
	})
}

func (s *Server) handleSendCampaign(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "campaigns:write")
	if !ok {
		return
	}
	tp := s.store.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	if tp.AutoFrozen {
		writeError(w, http.StatusUnprocessableEntity, "workspace_frozen", tp.FreezeReason)
		return
	}

	cmp, found := s.campaigns.GetCampaign(principal.WorkspaceID, r.PathValue("id"))
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Campaign not found.")
		return
	}
	aud, _ := s.audiences.GetAudience(principal.WorkspaceID, cmp.AudienceID)
	contacts := s.audiences.ListContacts(principal.WorkspaceID, cmp.AudienceID)

	// Mandatory Pre-Flight Guard Gate before fanning out
	if cmp.Status == "draft" {
		preVerdict, err := s.guard.Evaluate(r.Context(), guardclient.EvaluateRequest{
			WorkspaceID: principal.WorkspaceID,
			TrustTier:   principal.TrustTier,
			StreamType:  "broadcast",
			From:        cmp.From,
			To:          []string{"preflight@gmail.com"},
			Subject:     cmp.Subject,
			HTML:        cmp.HTMLBody + "<p><a href=\"https://trk.send-it.io/t/unsub/preview\">Unsubscribe</a></p>",
			Text:        cmp.TextBody + "\nUnsubscribe: https://trk.send-it.io/t/unsub/preview",
			Headers: map[string]string{
				"List-Unsubscribe":      "<https://trk.send-it.io/t/unsub/preview>",
				"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
			},
			DryRun: true,
		})
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "guard_unavailable", "Send-It Guard unreachable.")
			return
		}
		if preVerdict.Verdict == "block" {
			_, _ = s.campaigns.UpdatePreflight(principal.WorkspaceID, cmp.ID, false, preVerdict.SpamScore, preVerdict.Grade)
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": map[string]any{
					"code":    "preflight_guard_failed",
					"message": "Campaign blocked by Pre-Flight Guard Gate before launch.",
					"guard":   preVerdict,
				},
			})
			return
		}
		_, _ = s.campaigns.UpdatePreflight(principal.WorkspaceID, cmp.ID, true, preVerdict.SpamScore, preVerdict.Grade)
	}

	stats := campaigns.CampaignStats{}
	var sampleUnsubToken string

	for _, c := range contacts {
		if c.ConsentStatus != "subscribed" || c.ErasedAt != nil {
			stats.SkippedSuppressed++
			continue
		}
		stats.TotalTargeted++

		tok, _ := s.tracking.Encode(tracking.TokenPayload{
			WorkspaceID: principal.WorkspaceID,
			CampaignID:  cmp.ID,
			MessageID:   cmp.ID + "_" + c.ID,
			Email:       c.Email,
		})
		if sampleUnsubToken == "" {
			sampleUnsubToken = tok
		}

		unsubURL := fmt.Sprintf("%s/t/unsub/%s", s.publicBaseURL, tok)
		openPixelURL := fmt.Sprintf("%s/t/open/%s", s.publicBaseURL, tok)

		vars := map[string]string{
			"email":           c.Email,
			"first_name":      c.FirstName,
			"last_name":       c.LastName,
			"unsubscribe_url": unsubURL,
		}
		for k, v := range c.Attributes {
			vars[k] = v
		}

		renderedSubj := campaigns.RenderVariables(cmp.Subject, vars)
		renderedHTML := campaigns.RenderVariables(cmp.HTMLBody, vars) +
			fmt.Sprintf(`<br><p style="font-size:11px;color:#71717a;">%s · <a href="%s">Unsubscribe</a></p><img src="%s" width="1" height="1" alt="" />`,
				aud.PhysicalAddress, unsubURL, openPixelURL)
		renderedText := campaigns.RenderVariables(cmp.TextBody, vars) +
			fmt.Sprintf("\n\n%s\nUnsubscribe: %s", aud.PhysicalAddress, unsubURL)

		sendReq := sendEmailRequest{
			Stream:  "mkt-default",
			From:    cmp.From,
			To:      []string{c.Email},
			Subject: renderedSubj,
			HTML:    renderedHTML,
			Text:    renderedText,
			Headers: map[string]string{
				"List-Unsubscribe":      "<" + unsubURL + ">",
				"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
			},
		}

		res, code, err := s.processSingleEmail(r.Context(), principal, sendReq, "")
		if err != nil {
			continue
		}
		if code == http.StatusUnprocessableEntity {
			stats.Blocked++
		} else if st, _ := res["status"].(string); st == "suppressed" {
			stats.SkippedSuppressed++
		} else {
			stats.Queued++
		}
	}

	completed, _ := s.campaigns.CompleteSend(principal.WorkspaceID, cmp.ID, stats)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"campaign":           completed,
		"sample_track_token": sampleUnsubToken,
	})
}

// --- Public Tracking Edge & RFC 8058 One-Click Unsubscribe ---

func (s *Server) handleTrackOpen(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSuffix(r.PathValue("token"), ".gif")
	if payload, err := s.tracking.Decode(token); err == nil {
		s.campaigns.IncrementEngagement(payload.CampaignID, "open")
		s.webhooks.Emit(payload.WorkspaceID, "email.opened", map[string]any{
			"campaign_id": payload.CampaignID,
			"message_id":  payload.MessageID,
			"email":       payload.Email,
		})
	}
	w.Header().Set("Content-Type", "image/gif")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(tracking.TransparentGIF)
}

func (s *Server) handleTrackClick(w http.ResponseWriter, r *http.Request) {
	payload, err := s.tracking.Decode(r.PathValue("token"))
	if err != nil || !tracking.IsSafeRedirectURL(payload.TargetURL) {
		writeError(w, http.StatusBadRequest, "invalid_link", "Invalid or unsafe tracking link.")
		return
	}
	s.campaigns.IncrementEngagement(payload.CampaignID, "click")
	s.webhooks.Emit(payload.WorkspaceID, "email.clicked", map[string]any{
		"campaign_id": payload.CampaignID,
		"message_id":  payload.MessageID,
		"email":       payload.Email,
		"url":         payload.TargetURL,
	})
	http.Redirect(w, r, payload.TargetURL, http.StatusFound)
}

func (s *Server) handleRFC8058Unsubscribe(w http.ResponseWriter, r *http.Request) {
	payload, err := s.tracking.Decode(r.PathValue("token"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_token", "Invalid unsubscribe token.")
		return
	}
	s.audiences.MarkUnsubscribed(payload.WorkspaceID, payload.Email, "rfc8058_one_click", r.RemoteAddr)
	s.store.AddSuppression(payload.WorkspaceID, payload.Email, "unsubscribe", "")
	_ = s.guard.AddSuppression(r.Context(), payload.WorkspaceID, payload.Email, "unsubscribe")
	s.campaigns.IncrementEngagement(payload.CampaignID, "unsub")
	s.webhooks.Emit(payload.WorkspaceID, "email.unsubscribed", map[string]any{
		"campaign_id": payload.CampaignID,
		"message_id":  payload.MessageID,
		"email":       payload.Email,
		"rfc8058":     r.Method == http.MethodPost,
	})

	if r.Method == http.MethodPost {
		writeJSON(w, http.StatusOK, map[string]any{"status": "unsubscribed", "rfc8058": true})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("<!doctype html><html><body style='font-family:sans-serif;padding:40px;background:#09090b;color:#f4f4f5'><h2>You have been unsubscribed</h2><p>Your preference was recorded immediately under RFC 8058 &amp; UU PDP/GDPR compliance.</p></body></html>"))
}

// --- Dual-Currency Billing (IDR Midtrans/Xendit + USD Stripe) ---

func (s *Server) handleBillingSummary(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	sub := s.billing.GetSubscription(principal.WorkspaceID)
	usage := s.billing.GetUsage(principal.WorkspaceID)
	invoice := s.billing.CalculateInvoice(principal.WorkspaceID)
	writeJSON(w, http.StatusOK, map[string]any{
		"subscription":    sub,
		"usage":           usage,
		"invoice_preview": invoice,
		"catalog":         billing.Catalog,
	})
}

func (s *Server) handleSetSubscription(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	var req struct {
		PlanCode string `json:"plan_code"`
		Currency string `json:"currency"` // IDR | USD
		Gateway  string `json:"gateway"`  // midtrans | xendit | stripe
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	sub, err := s.billing.SetSubscription(principal.WorkspaceID, req.PlanCode, req.Currency, req.Gateway)
	if err != nil {
		writeError(w, http.StatusBadRequest, "billing_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"subscription":    sub,
		"invoice_preview": s.billing.CalculateInvoice(principal.WorkspaceID),
	})
}

func (s *Server) handleMidtransWebhook(w http.ResponseWriter, r *http.Request) {
	serverKey := os.Getenv("MIDTRANS_SERVER_KEY")
	var payload struct {
		OrderID           string `json:"order_id"`
		StatusCode        string `json:"status_code"`
		GrossAmount       string `json:"gross_amount"`
		SignatureKey      string `json:"signature_key"`
		TransactionStatus string `json:"transaction_status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed Midtrans webhook.")
		return
	}
	if serverKey != "" && !billing.VerifyMidtransSignature(payload.OrderID, payload.StatusCode, payload.GrossAmount, serverKey, payload.SignatureKey) {
		writeError(w, http.StatusUnauthorized, "invalid_signature", "Midtrans SHA-512 signature mismatch.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"received": true, "order_id": payload.OrderID, "status": payload.TransactionStatus})
}

func (s *Server) handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	secret := os.Getenv("STRIPE_WEBHOOK_SECRET")
	rawBytes, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Failed to read Stripe payload.")
		return
	}
	if secret != "" && !billing.VerifyStripeSignature(string(rawBytes), r.Header.Get("Stripe-Signature"), secret) {
		writeError(w, http.StatusUnauthorized, "invalid_signature", "Stripe webhook signature mismatch.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"received": true})
}
