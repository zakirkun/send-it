package httpapi

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/infrastructure/crypto/tracking"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/modules/billing"
	"github.com/send-it/sendit-core/internal/modules/campaign"
	"github.com/send-it/sendit-core/internal/modules/verifier"
)

var htmlHrefRe = regexp.MustCompile(`(?i)(href\s*=\s*")((?:https?)://[^"]+)(")`)

func (s *Server) registerMarketingAndBillingRoutes(mux *http.ServeMux) {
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

	// Public Tracking Edge & RFC 8058 One-Click Unsubscribe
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

func (s *Server) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "verify:run")
	if !ok {
		return
	}
	var req dto.VerifyEmailRequest
	if err := decodeJSONWithLimit(w, r, 1<<20, &req); err != nil || strings.TrimSpace(req.Email) == "" {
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
	var req dto.BulkVerifyEmailsRequest
	if err := decodeJSONWithLimit(w, r, 2<<20, &req); err != nil || len(req.Emails) == 0 || len(req.Emails) > 100 {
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
	var req dto.CreateAudienceRequest
	if err := decodeJSON(r, &req); err != nil {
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
	var req dto.UpsertContactRequest
	if err := decodeJSON(r, &req); err != nil {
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
	var req dto.ImportContactsCSVRequest
	if err := decodeJSONWithLimit(w, r, 5<<20, &req); err != nil {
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
	if hold, active := s.compliance.HasActiveLegalHold(principal.WorkspaceID); active {
		writeError(w, http.StatusConflict, "legal_hold_active",
			"DSAR erasure blocked by active regulatory Legal Hold ("+hold.Authority+" ref "+hold.ReferenceCode+").")
		return
	}
	origEmail, erasedContact, err := s.audiences.EraseDSAR(principal.WorkspaceID, r.PathValue("id"), r.RemoteAddr)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	if origEmail != "" {
		_ = s.messages.ScrubSubjectPII(principal.WorkspaceID, origEmail)
		_ = s.customerPortal.ScrubSubjectPII(principal.WorkspaceID, origEmail)
		_ = s.engagement.ScrubSubjectPII(principal.WorkspaceID, origEmail)
		s.messages.AddSuppression(principal.WorkspaceID, origEmail, "dsar_erasure", "")
		_ = s.guard.AddSuppression(r.Context(), principal.WorkspaceID, origEmail, "dsar_erasure")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "erased_uupdp_gdpr",
		"contact": erasedContact,
	})
}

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
	var req dto.CreateBroadcastTemplateRequest
	if err := decodeJSON(r, &req); err != nil {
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
	var req dto.CreateCampaignRequest
	if err := decodeJSON(r, &req); err != nil {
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

	verdict, err := s.evaluateOutboundGuard(r.Context(), guard.EvaluateRequest{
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
	if !s.enforceRateLimit(w, principal, 1) {
		return
	}
	tp := s.messages.GetTrustProfile(principal.WorkspaceID, principal.TrustTier)
	if tp.AutoFrozen || tp.AdminFrozen {
		writeError(w, http.StatusUnprocessableEntity, "workspace_frozen", tp.FreezeReason)
		return
	}

	cmp, found := s.campaigns.GetCampaign(principal.WorkspaceID, r.PathValue("id"))
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "Campaign not found.")
		return
	}
	// Block launching preflight_failed campaigns or re-sending already completed campaigns (S4-11).
	if cmp.Status != "draft" && cmp.Status != "preflight_passed" {
		writeError(w, http.StatusConflict, "invalid_campaign_state", "Campaign in status '"+cmp.Status+"' cannot be sent (must be draft or preflight_passed).")
		return
	}
	aud, _ := s.audiences.GetAudience(principal.WorkspaceID, cmp.AudienceID)
	contacts := s.audiences.ListContacts(principal.WorkspaceID, cmp.AudienceID)

	if cmp.Status == "draft" {
		preVerdict, err := s.evaluateOutboundGuard(r.Context(), guard.EvaluateRequest{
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

	stats := campaign.CampaignStats{}
	var sampleUnsubToken string
	mktStream, hasMktStream := s.customerPortal.GetStream(principal.WorkspaceID, "mkt-default")
	trackOpens := !hasMktStream || mktStream.TrackOpens
	trackClicks := !hasMktStream || mktStream.TrackClicks

	for idx, c := range contacts {
		if c.ConsentStatus != "subscribed" || c.ErasedAt != nil {
			stats.SkippedSuppressed++
			continue
		}
		// Honor Hosted Preference Center topic opt-outs & 30-day pause (S4-07).
		if blocked, _ := s.engagement.IsSubscriberBlocked(principal.WorkspaceID, c.Email, "marketing"); blocked {
			stats.SkippedSuppressed++
			continue
		}
		stats.TotalTargeted++

		unsubTok, _ := s.tracking.Encode(tracking.TokenPayload{
			Purpose:     tracking.PurposeUnsub,
			WorkspaceID: principal.WorkspaceID,
			CampaignID:  cmp.ID,
			MessageID:   cmp.ID + "_" + c.ID,
			Email:       c.Email,
		})
		openTok, _ := s.tracking.Encode(tracking.TokenPayload{
			Purpose:     tracking.PurposeOpen,
			WorkspaceID: principal.WorkspaceID,
			CampaignID:  cmp.ID,
			MessageID:   cmp.ID + "_" + c.ID,
			Email:       c.Email,
		})
		if sampleUnsubToken == "" {
			sampleUnsubToken = unsubTok
		}

		unsubURL := fmt.Sprintf("%s/t/unsub/%s", s.publicBaseURL, unsubTok)
		openPixelURL := fmt.Sprintf("%s/t/open/%s", s.publicBaseURL, openTok)

		vars := map[string]string{
			"email":           c.Email,
			"first_name":      c.FirstName,
			"last_name":       c.LastName,
			"unsubscribe_url": unsubURL,
		}
		for k, v := range c.Attributes {
			vars[k] = v
		}

		// Apply A/B Split Testing subject & variant tracking when enabled (S4-11).
		rawSubj := cmp.Subject
		if cmp.ABTest != nil && cmp.ABTest.Enabled && len(cmp.ABTest.Variants) >= 2 {
			splitA := cmp.ABTest.Variants[0].SplitPct
			if splitA <= 0 || splitA >= 100 {
				splitA = 50
			}
			varIdx := 0
			if (idx*100)/max(1, len(contacts)) >= splitA {
				varIdx = 1
			}
			if strings.TrimSpace(cmp.ABTest.Variants[varIdx].Subject) != "" {
				rawSubj = cmp.ABTest.Variants[varIdx].Subject
			}
		}

		renderedSubj := campaign.RenderVariables(rawSubj, vars)
		renderedHTML := campaign.RenderVariablesHTML(cmp.HTMLBody, vars)
		// Rewrite HTTP(S) anchor links to signed click tracking links when TrackClicks enabled (S4-11).
		if trackClicks {
			renderedHTML = htmlHrefRe.ReplaceAllStringFunc(renderedHTML, func(match string) string {
				parts := htmlHrefRe.FindStringSubmatch(match)
				if len(parts) < 4 || strings.Contains(parts[2], "/t/unsub/") {
					return match
				}
				clkTok, err := s.tracking.Encode(tracking.TokenPayload{
					Purpose:     tracking.PurposeClick,
					WorkspaceID: principal.WorkspaceID,
					CampaignID:  cmp.ID,
					MessageID:   cmp.ID + "_" + c.ID,
					Email:       c.Email,
					TargetURL:   parts[2],
				})
				if err != nil {
					return match
				}
				return fmt.Sprintf(`%s%s/t/click/%s%s`, parts[1], s.publicBaseURL, clkTok, parts[3])
			})
		}
		pixelTag := ""
		if trackOpens {
			pixelTag = fmt.Sprintf(`<img src="%s" width="1" height="1" alt="" />`, openPixelURL)
		}
		renderedHTML += fmt.Sprintf(`<br><p style="font-size:11px;color:#71717a;">%s · <a href="%s">Unsubscribe</a></p>%s`,
			html.EscapeString(aud.PhysicalAddress), html.EscapeString(unsubURL), pixelTag)
		renderedText := campaign.RenderVariables(cmp.TextBody, vars) +
			fmt.Sprintf("\n\n%s\nUnsubscribe: %s", aud.PhysicalAddress, unsubURL)

		sendReq := dto.SendEmailRequest{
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

func (s *Server) handleTrackOpen(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSuffix(r.PathValue("token"), ".gif")
	if payload, err := s.tracking.DecodeForPurpose(token, tracking.PurposeOpen); err == nil {
		s.campaigns.IncrementEngagement(payload.CampaignID, "open")
		_, _ = s.engagement.RecordEngagementEvent(payload.WorkspaceID, payload.Email, "", "opened", "Campaign "+payload.CampaignID)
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
	payload, err := s.tracking.DecodeForPurpose(r.PathValue("token"), tracking.PurposeClick)
	if err != nil || !tracking.IsSafeRedirectURL(payload.TargetURL) {
		writeError(w, http.StatusBadRequest, "invalid_link", "Invalid or unsafe tracking link.")
		return
	}
	s.campaigns.IncrementEngagement(payload.CampaignID, "click")
	_, _ = s.engagement.RecordEngagementEvent(payload.WorkspaceID, payload.Email, "", "clicked", payload.TargetURL)
	s.webhooks.Emit(payload.WorkspaceID, "email.clicked", map[string]any{
		"campaign_id": payload.CampaignID,
		"message_id":  payload.MessageID,
		"email":       payload.Email,
		"url":         payload.TargetURL,
	})
	http.Redirect(w, r, payload.TargetURL, http.StatusFound)
}

func (s *Server) handleRFC8058Unsubscribe(w http.ResponseWriter, r *http.Request) {
	rawToken := r.PathValue("token")
	payload, err := s.tracking.DecodeForPurpose(rawToken, tracking.PurposeUnsub)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_token", "Invalid unsubscribe token.")
		return
	}

	// Prevent email security scanners (Defender/Proofpoint/Mimecast) from mass-unsubscribing on GET prefetch (S4-15).
	// Keep RFC 8058 immediate one-click unsubscribe on POST!
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		safeEmail := html.EscapeString(payload.Email)
		safeAction := html.EscapeString("/t/unsub/" + rawToken)
		_, _ = w.Write([]byte(fmt.Sprintf(
			`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Confirm Unsubscribe · Send-It</title></head><body style="font-family:system-ui,-apple-system,sans-serif;padding:40px 20px;background:#09090b;color:#f4f4f5;display:flex;justify-content:center;"><div style="max-width:480px;width:100%%;background:#18181b;border:1px solid #27272a;border-radius:16px;padding:28px;"><h2 style="margin:0 0 8px 0;font-size:20px;">Confirm Unsubscribe / Konfirmasi Berhenti Berlangganan</h2><p style="color:#a1a1aa;font-size:14px;line-height:1.5;">Click below to unsubscribe <strong>%s</strong> from future marketing emails (RFC 8058 &amp; UU PDP Law No. 27/2022).</p><form method="POST" action="%s" style="margin-top:20px;"><input type="hidden" name="List-Unsubscribe" value="One-Click" /><button type="submit" style="background:#10b981;color:#09090b;border:none;border-radius:8px;padding:12px 20px;font-weight:600;font-size:14px;cursor:pointer;width:100%%;">Confirm Unsubscribe / Konfirmasi Berhenti</button></form></div></body></html>`,
			safeEmail, safeAction,
		)))
		return
	}

	s.audiences.MarkUnsubscribed(payload.WorkspaceID, payload.Email, "rfc8058_one_click", r.RemoteAddr)
	s.messages.AddSuppression(payload.WorkspaceID, payload.Email, "unsubscribe", "")
	_ = s.guard.AddSuppression(r.Context(), payload.WorkspaceID, payload.Email, "unsubscribe")
	s.campaigns.IncrementEngagement(payload.CampaignID, "unsub")
	s.webhooks.Emit(payload.WorkspaceID, "email.unsubscribed", map[string]any{
		"campaign_id": payload.CampaignID,
		"message_id":  payload.MessageID,
		"email":       payload.Email,
		"rfc8058":     true,
	})

	if strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><body style="font-family:system-ui,sans-serif;padding:40px;background:#09090b;color:#f4f4f5"><h2>You have been unsubscribed / Anda telah berhenti berlangganan</h2><p>Your preference was recorded immediately under RFC 8058 &amp; UU PDP/GDPR compliance.</p></body></html>`))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "unsubscribed", "rfc8058": true})
}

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
	principal, ok := s.authenticate(w, r, "billing:manage")
	if !ok {
		return
	}
	var req dto.SetSubscriptionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed JSON body.")
		return
	}
	sub, err := s.billing.SetSubscription(principal.WorkspaceID, req.PlanCode, req.Currency, req.Gateway)
	if err != nil {
		code := http.StatusBadRequest
		if strings.Contains(err.Error(), "subscription_frozen") {
			code = http.StatusForbidden
		}
		writeError(w, code, "billing_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"subscription":    sub,
		"invoice_preview": s.billing.CalculateInvoice(principal.WorkspaceID),
	})
}

func (s *Server) handleMidtransWebhook(w http.ResponseWriter, r *http.Request) {
	serverKey := strings.TrimSpace(os.Getenv("MIDTRANS_SERVER_KEY"))
	if serverKey == "" {
		writeError(w, http.StatusServiceUnavailable, "webhook_not_configured", "MIDTRANS_SERVER_KEY is not configured; refusing unverified webhook.")
		return
	}
	var payload dto.MidtransWebhookPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed Midtrans webhook.")
		return
	}
	if !billing.VerifyMidtransSignature(payload.OrderID, payload.StatusCode, payload.GrossAmount, serverKey, payload.SignatureKey) {
		writeError(w, http.StatusUnauthorized, "invalid_signature", "Midtrans SHA-512 signature mismatch.")
		return
	}
	// Parse optional workspace_id & plan_code from order_id convention ("sub:<wsID>:<plan>:<nonce>")
	var appliedSub *billing.Subscription
	duplicate := false
	if parts := strings.Split(payload.OrderID, ":"); len(parts) >= 3 && parts[0] == "sub" {
		if sub, dup, err := s.billing.ApplyPaymentWebhook("midtrans", payload.OrderID+":"+payload.TransactionStatus, parts[1], parts[2], "IDR", payload.TransactionStatus); err == nil {
			appliedSub = &sub
			duplicate = dup
			if sub.Status == "chargeback_frozen" {
				frozen := true
				s.messages.SetTrustProfileAdmin(parts[1], "", &frozen, "Midtrans chargeback/dispute on order "+payload.OrderID)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"received":     true,
		"order_id":     payload.OrderID,
		"status":       payload.TransactionStatus,
		"duplicate":    duplicate,
		"subscription": appliedSub,
	})
}

func (s *Server) handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	secret := strings.TrimSpace(os.Getenv("STRIPE_WEBHOOK_SECRET"))
	if secret == "" {
		writeError(w, http.StatusServiceUnavailable, "webhook_not_configured", "STRIPE_WEBHOOK_SECRET is not configured; refusing unverified webhook.")
		return
	}
	rawBytes, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Failed to read Stripe payload.")
		return
	}
	if !billing.VerifyStripeSignature(string(rawBytes), r.Header.Get("Stripe-Signature"), secret) {
		writeError(w, http.StatusUnauthorized, "invalid_signature", "Stripe webhook signature mismatch.")
		return
	}
	var stripeEvt struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object struct {
				Metadata map[string]string `json:"metadata"`
			} `json:"object"`
		} `json:"data"`
	}
	var appliedSub *billing.Subscription
	duplicate := false
	if err := json.Unmarshal(rawBytes, &stripeEvt); err == nil {
		wsID := strings.TrimSpace(stripeEvt.Data.Object.Metadata["workspace_id"])
		planCode := strings.TrimSpace(stripeEvt.Data.Object.Metadata["plan_code"])
		if wsID != "" {
			if sub, dup, appErr := s.billing.ApplyPaymentWebhook("stripe", stripeEvt.ID, wsID, planCode, "USD", stripeEvt.Type); appErr == nil {
				appliedSub = &sub
				duplicate = dup
				if sub.Status == "chargeback_frozen" {
					frozen := true
					s.messages.SetTrustProfileAdmin(wsID, "", &frozen, "Stripe dispute "+stripeEvt.ID)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"received":     true,
		"event_id":     stripeEvt.ID,
		"event_type":   stripeEvt.Type,
		"duplicate":    duplicate,
		"subscription": appliedSub,
	})
}
