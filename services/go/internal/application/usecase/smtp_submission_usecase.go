package usecase

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/infrastructure/analytics"
	"github.com/send-it/sendit-core/internal/infrastructure/bus"
	"github.com/send-it/sendit-core/internal/infrastructure/cache"
	"github.com/send-it/sendit-core/internal/infrastructure/guard"
	"github.com/send-it/sendit-core/internal/infrastructure/mta"
	"github.com/send-it/sendit-core/internal/modules/billing"
	"github.com/send-it/sendit-core/internal/modules/domainonboarding"
	"github.com/send-it/sendit-core/internal/modules/governance"
	"github.com/send-it/sendit-core/internal/modules/messaging"
)

// QuarantineRecorder persists quarantined SMTP submissions so they are never silently blackholed.
type QuarantineRecorder interface {
	AddQuarantine(item messaging.QuarantineItem) messaging.QuarantineItem
}

// SMTPSubmissionUseCase orchestrates full policy enforcement (kill switches, freeze, rate limit,
// domain approval, billing, suppression), MIME extraction, Send-It Guard evaluation,
// and dispatch to the Native Linux MTA driver for SMTP submissions.
type SMTPSubmissionUseCase struct {
	guard                 guard.Evaluator
	mailer                *mta.Mailer
	quarantine            QuarantineRecorder
	messages              *messaging.MemoryStore
	governance            *governance.Manager
	limiter               *cache.HybridLimiter
	domains               *domainonboarding.Manager
	enforceDomainApproval bool
	billing               *billing.Manager
	eventBus              *bus.EventBus
	analytics             *analytics.BatchIngestor
	logger                *slog.Logger
}

func NewSMTPSubmissionUseCase(
	guardEvaluator guard.Evaluator,
	mailer *mta.Mailer,
	logger *slog.Logger,
) *SMTPSubmissionUseCase {
	if mailer == nil {
		mailer = mta.New(mta.Config{Driver: mta.DriverNoop})
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &SMTPSubmissionUseCase{
		guard:  guardEvaluator,
		mailer: mailer,
		logger: logger,
	}
}

// WithQuarantineStore attaches a durable/shared quarantine recorder for held SMTP messages.
func (u *SMTPSubmissionUseCase) WithQuarantineStore(q QuarantineRecorder) *SMTPSubmissionUseCase {
	u.quarantine = q
	return u
}

// WithMessageStore attaches the shared messaging store for freeze checks, local suppressions, logs, and quarantine.
func (u *SMTPSubmissionUseCase) WithMessageStore(store *messaging.MemoryStore) *SMTPSubmissionUseCase {
	u.messages = store
	if store != nil {
		u.quarantine = store
	}
	return u
}

// WithGovernance attaches live emergency kill switches & custom guard rules shared with ingest-api.
func (u *SMTPSubmissionUseCase) WithGovernance(gov *governance.Manager) *SMTPSubmissionUseCase {
	u.governance = gov
	return u
}

// WithLimiter attaches the distributed Valkey/local GCRA rate limiter shared with ingest-api.
func (u *SMTPSubmissionUseCase) WithLimiter(l *cache.HybridLimiter) *SMTPSubmissionUseCase {
	u.limiter = l
	return u
}

// WithDomains attaches the domain onboarding manager to enforce approved sender domains on SMTP ingress.
func (u *SMTPSubmissionUseCase) WithDomains(mgr *domainonboarding.Manager, enforceApproval bool) *SMTPSubmissionUseCase {
	u.domains = mgr
	u.enforceDomainApproval = enforceApproval
	return u
}

// WithBilling attaches billing standing & usage metering shared with ingest-api.
func (u *SMTPSubmissionUseCase) WithBilling(mgr *billing.Manager) *SMTPSubmissionUseCase {
	u.billing = mgr
	return u
}

// WithEventBus attaches NATS JetStream for async quarantine adjudication & event streaming.
func (u *SMTPSubmissionUseCase) WithEventBus(eb *bus.EventBus) *SMTPSubmissionUseCase {
	u.eventBus = eb
	return u
}

// WithAnalytics attaches the ClickHouse OLAP batch ingestor.
func (u *SMTPSubmissionUseCase) WithAnalytics(ing *analytics.BatchIngestor) *SMTPSubmissionUseCase {
	u.analytics = ing
	return u
}

func (u *SMTPSubmissionUseCase) Execute(ctx context.Context, req dto.SMTPSubmissionRequest) dto.SMTPSubmissionResult {
	parsed, err := mail.ReadMessage(strings.NewReader(req.RawData))
	subject := "(no subject)"
	bodyText := ""
	bodyHTML := ""
	headers := make(map[string]string)
	var attachments []guard.AttachmentMeta
	stream := "tx-default"

	if err == nil {
		if subj := parsed.Header.Get("Subject"); subj != "" {
			subject = subj
		}
		if st := strings.TrimSpace(parsed.Header.Get("X-SendIt-Stream")); st != "" {
			stream = st
		}
		// Never trust client-supplied X-SendIt-Guard-Mode or internal routing headers.
		for k, vals := range parsed.Header {
			lower := strings.ToLower(k)
			if strings.HasPrefix(lower, "x-sendit-guard") || strings.HasPrefix(lower, "x-sendit-trust") {
				continue
			}
			if len(vals) > 0 {
				headers[k] = vals[0]
			}
		}
		bodyText, bodyHTML, attachments = extractSMTPParts(parsed.Header.Get("Content-Type"), parsed.Body, 0)
	} else {
		bodyText = req.RawData
	}

	streamType := "transactional"
	if strings.HasPrefix(strings.ToLower(stream), "mkt") {
		streamType = "broadcast"
	}

	// 1. Live Emergency Kill Switch enforcement (shared with ingest-api)
	if u.governance != nil {
		blocked, _, reason, _ := u.governance.CheckSendAllowed(streamType, req.Recipients)
		if blocked {
			return dto.SMTPSubmissionResult{
				SMTPCode:    421,
				SMTPMessage: "4.3.2 Outbound delivery paused by platform kill switch: " + reason,
			}
		}
	}

	// 2. Workspace Freeze & Billing Standing checks
	effectiveTier := req.TrustTier
	if u.messages != nil {
		tp := u.messages.GetTrustProfile(req.WorkspaceID, req.TrustTier)
		if tp.TrustTier != "" {
			effectiveTier = tp.TrustTier
		}
		if tp.AutoFrozen || tp.AdminFrozen {
			return dto.SMTPSubmissionResult{
				SMTPCode:    421,
				SMTPMessage: "4.7.0 Workspace sending is temporarily frozen: " + tp.FreezeReason,
			}
		}
	}
	if u.billing != nil {
		sub := u.billing.GetSubscription(req.WorkspaceID)
		if sub.Status == "chargeback_frozen" || sub.Status == "past_due" {
			return dto.SMTPSubmissionResult{
				SMTPCode:    550,
				SMTPMessage: "5.7.1 Workspace billing standing (" + sub.Status + ") blocks outbound sending",
			}
		}
	}

	// 3. Distributed Valkey / Local GCRA Rate Limiter (weighted by recipient count)
	if u.limiter != nil {
		cost := len(req.Recipients)
		if cost < 1 {
			cost = 1
		}
		dec := u.limiter.Allow(ctx, req.WorkspaceID, effectiveTier, cost)
		if !dec.Allowed {
			return dto.SMTPSubmissionResult{
				SMTPCode:    451,
				SMTPMessage: fmt.Sprintf("4.7.1 Rate limit exceeded for workspace (retry after %ds)", dec.RetryAfterSec),
			}
		}
	}

	// 4. Domain Onboarding Approval Gate
	senderDomain := extractDomainFromAddr(req.MailFrom)
	if u.domains != nil && senderDomain != "" {
		dom, exists := u.domains.GetByDomainName(req.WorkspaceID, senderDomain)
		if exists && (dom.OnboardingStatus == domainonboarding.StatusSuspended || dom.OnboardingStatus == domainonboarding.StatusRejected) {
			return dto.SMTPSubmissionResult{
				SMTPCode:    550,
				SMTPMessage: "5.7.1 Sender domain " + senderDomain + " is " + dom.OnboardingStatus,
			}
		}
		if u.enforceDomainApproval && (!exists || dom.OnboardingStatus != domainonboarding.StatusApprovedLive) {
			return dto.SMTPSubmissionResult{
				SMTPCode:    550,
				SMTPMessage: "5.7.1 Sender domain " + senderDomain + " is not approved_live",
			}
		}
	}

	// 5. Local Suppression Check (shared with admin/DSAR suppressions)
	if u.messages != nil {
		for _, rcpt := range req.Recipients {
			if _, suppressed := u.messages.GetSuppression(req.WorkspaceID, rcpt); suppressed {
				return dto.SMTPSubmissionResult{
					SMTPCode:    550,
					SMTPMessage: "5.1.1 Recipient address is suppressed",
					Verdict:     "suppressed",
				}
			}
		}
	}

	evalReq := guard.EvaluateRequest{
		WorkspaceID: req.WorkspaceID,
		TrustTier:   effectiveTier,
		StreamType:  streamType,
		GuardMode:   "", // Server policy only; never client-overridable via SMTP headers
		From:        req.MailFrom,
		To:          req.Recipients,
		Subject:     subject,
		HTML:        bodyHTML,
		Text:        bodyText,
		Headers:     headers,
		Attachments: attachments,
		DryRun:      false,
	}

	// 6. Unbypassable in-process Hard Safety Floor (runs even before external Guard Engine)
	verdict, floorTriggered := guard.EvaluateHardSafetyFloor(evalReq)
	if !floorTriggered {
		evalCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()

		var evalErr error
		verdict, evalErr = u.guard.Evaluate(evalCtx, evalReq)
		if evalErr != nil {
			return dto.SMTPSubmissionResult{
				SMTPCode:    451,
				SMTPMessage: "4.3.0 Send-It Guard temporarily unavailable, please retry",
			}
		}

		// Apply live Admin Guard Policy Studio thresholds & custom rules on SMTP submissions too.
		if u.governance != nil {
			thresholds := u.governance.GetThresholds()
			if verdict.Verdict == "pass" {
				if thresholds.BlockSpamScore > 0 && verdict.SpamScore >= thresholds.BlockSpamScore {
					verdict.Verdict = "block"
					verdict.Grade = "F"
					verdict.TriggerLayer = "L3_policy_threshold"
				} else if thresholds.BlockAIPhish > 0 && verdict.AIPhishScore >= thresholds.BlockAIPhish {
					verdict.Verdict = "block"
					verdict.Grade = "F"
					verdict.TriggerLayer = "L4_policy_threshold"
				} else if thresholds.QuarantineSpamScore > 0 && verdict.SpamScore >= thresholds.QuarantineSpamScore {
					verdict.Verdict = "quarantine"
					verdict.Grade = "D"
					verdict.TriggerLayer = "L3_policy_threshold"
				} else if thresholds.QuarantineAIPhish > 0 && verdict.AIPhishScore >= thresholds.QuarantineAIPhish {
					verdict.Verdict = "quarantine"
					verdict.Grade = "D"
					verdict.TriggerLayer = "L4_policy_threshold"
				}
			}
			ruleEval := u.governance.EvaluateCustomRules(req.WorkspaceID, req.MailFrom, subject, bodyText, bodyHTML)
			if ruleEval.MatchedEnforce {
				verdict.SpamScore += ruleEval.ScoreBoost
				if ruleEval.Action == "block" {
					verdict.Verdict = "block"
					verdict.Grade = "F"
					verdict.TriggerLayer = "L3_policy_studio:" + ruleEval.RuleName
				} else if verdict.Verdict == "pass" {
					verdict.Verdict = "quarantine"
					verdict.Grade = "D"
					verdict.TriggerLayer = "L3_policy_studio:" + ruleEval.RuleName
				}
			}
		}

		// Re-enforce Hard Safety Floor post-merge.
		verdict = guard.EnforceSafetyFloor(evalReq, verdict)
	}

	msgID := messaging.NewMessageID()
	now := time.Now().UTC()

	// Emit async ClickHouse Guard audit row when enabled
	if u.analytics != nil && u.analytics.Enabled() {
		syms := make([]string, 0, len(verdict.TriggeredSymbols))
		for _, s := range verdict.TriggeredSymbols {
			syms = append(syms, s.Name)
		}
		var malware uint8
		if verdict.MalwareDetected {
			malware = 1
		}
		u.analytics.EnqueueGuardAudit(analytics.GuardAuditRow{
			AuditID:          "aud_" + msgID,
			MessageID:        msgID,
			WorkspaceID:      req.WorkspaceID,
			StreamType:       streamType,
			TrustTier:        effectiveTier,
			GuardMode:        verdict.EffectiveMode,
			Verdict:          verdict.Verdict,
			L3RspamdScore:    float32(verdict.SpamScore),
			L3ThreatURLHits:  uint16(verdict.ThreatURLHits),
			L3MalwareHit:     malware,
			L4AIPhishScore:   float32(verdict.AIPhishScore),
			L4ThreatCategory: verdict.AIThreatCategory,
			TriggeredSymbols: syms,
			TotalLatencyMs:   uint16(verdict.LatencyMS),
		})
	}

	if verdict.Verdict == "block" {
		if u.messages != nil {
			u.messages.SaveRecord(messaging.MessageRecord{
				ID: msgID, WorkspaceID: req.WorkspaceID, Stream: stream,
				From: req.MailFrom, To: append([]string(nil), req.Recipients...), Subject: subject,
				Status: "blocked", GuardVerdict: "block", SpamScore: verdict.SpamScore,
				AIPhishScore: verdict.AIPhishScore, AIThreatCategory: verdict.AIThreatCategory,
				DeliveryBackend: "smtp-ingress", CreatedAt: now,
			}, "")
			u.messages.RecordGuardHardBlock(req.WorkspaceID, effectiveTier, verdict.TriggerLayer)
		}
		return dto.SMTPSubmissionResult{
			SMTPCode: 550,
			SMTPMessage: fmt.Sprintf("5.7.1 Blocked by Send-It Guard (layer=%s, spam=%.1f, ai=%.2f)",
				verdict.TriggerLayer, verdict.SpamScore, verdict.AIPhishScore),
			MessageID: msgID,
			Verdict:   verdict.Verdict,
		}
	}

	if verdict.Verdict == "suppressed" {
		if u.messages != nil {
			u.messages.SaveRecord(messaging.MessageRecord{
				ID: msgID, WorkspaceID: req.WorkspaceID, Stream: stream,
				From: req.MailFrom, To: append([]string(nil), req.Recipients...), Subject: subject,
				Status: "suppressed", GuardVerdict: "suppressed", DeliveryBackend: "smtp-ingress", CreatedAt: now,
			}, "")
		}
		return dto.SMTPSubmissionResult{
			SMTPCode:    550,
			SMTPMessage: "5.1.1 Recipient address is suppressed by Send-It Guard",
			MessageID:   msgID,
			Verdict:     verdict.Verdict,
		}
	}

	if verdict.Verdict == "quarantine" {
		if u.quarantine == nil {
			// Fail safe instead of returning 250 OK and silently dropping the email.
			return dto.SMTPSubmissionResult{
				SMTPCode:    451,
				SMTPMessage: "4.7.1 Message held for review; quarantine storage unavailable, please retry",
				Verdict:     verdict.Verdict,
			}
		}
		qItem := u.quarantine.AddQuarantine(messaging.QuarantineItem{
			ID:               messaging.NewQuarantineID(),
			MessageID:        msgID,
			WorkspaceID:      req.WorkspaceID,
			Stream:           stream,
			TrustTier:        effectiveTier,
			From:             req.MailFrom,
			To:               append([]string(nil), req.Recipients...),
			Subject:          subject,
			HTMLBody:         bodyHTML,
			TextBody:         bodyText,
			Status:           "pending_review",
			TriggerLayer:     verdict.TriggerLayer,
			SpamScore:        verdict.SpamScore,
			AIPhishScore:     verdict.AIPhishScore,
			AIThreatCategory: verdict.AIThreatCategory,
			CreatedAt:        now,
		})
		if u.messages != nil {
			u.messages.SaveRecord(messaging.MessageRecord{
				ID: msgID, WorkspaceID: req.WorkspaceID, Stream: stream,
				From: req.MailFrom, To: append([]string(nil), req.Recipients...), Subject: subject,
				Status: "quarantined", GuardVerdict: "quarantine", SpamScore: verdict.SpamScore,
				AIPhishScore: verdict.AIPhishScore, AIThreatCategory: verdict.AIThreatCategory,
				DeliveryBackend: "smtp-ingress", CreatedAt: now,
			}, "")
		}
		if u.eventBus != nil && u.eventBus.Enabled() {
			syms := make([]string, 0, len(verdict.TriggeredSymbols))
			for _, s := range verdict.TriggeredSymbols {
				syms = append(syms, s.Name)
			}
			_ = u.eventBus.PublishQuarantine(ctx, bus.QuarantineEvent{
				QuarantineID: qItem.ID, MessageID: msgID, WorkspaceID: req.WorkspaceID,
				TrustTier: effectiveTier, From: req.MailFrom, To: req.Recipients,
				Subject: subject, TextBody: bodyText, HTMLBody: bodyHTML,
				SpamScore: verdict.SpamScore, AIPhishScore: verdict.AIPhishScore,
				ThreatCategory: verdict.AIThreatCategory, TriggeredSymbols: syms,
			})
		}
		return dto.SMTPSubmissionResult{
			SMTPCode:    250,
			SMTPMessage: fmt.Sprintf("2.0.0 OK quarantined as %s (guard=quarantine)", msgID),
			MessageID:   msgID,
			Verdict:     verdict.Verdict,
		}
	}

	if u.messages != nil {
		u.messages.SaveRecord(messaging.MessageRecord{
			ID: msgID, WorkspaceID: req.WorkspaceID, Stream: stream,
			From: req.MailFrom, To: append([]string(nil), req.Recipients...), Subject: subject,
			Status: "accepted", GuardVerdict: "pass", SpamScore: verdict.SpamScore,
			AIPhishScore: verdict.AIPhishScore, AIThreatCategory: verdict.AIThreatCategory,
			DeliveryBackend: u.mailer.Driver(), CreatedAt: now,
		}, "")
	}
	if u.billing != nil {
		metric := "tx"
		if streamType == "broadcast" {
			metric = "mkt"
		}
		u.billing.RecordUsage(req.WorkspaceID, metric, int64(len(req.Recipients)))
	}
	if u.analytics != nil && u.analytics.Enabled() {
		for _, rcpt := range req.Recipients {
			rcptDom := extractDomainFromAddr(rcpt)
			u.analytics.EnqueueEmailEvent(analytics.EmailEventRow{
				EventID:         "evt_" + msgID,
				MessageID:       msgID,
				WorkspaceID:     req.WorkspaceID,
				StreamType:      streamType,
				DomainName:      senderDomain,
				RecipientHash:   analytics.HashEmailSHA256(rcpt),
				RecipientDomain: rcptDom,
				RecipientISP:    analytics.ClassifyISP(rcptDom),
				EventType:       "accepted",
				DeliveryBackend: u.mailer.Driver(),
			})
		}
	}

	if verdict.Verdict == "pass" && u.mailer.Driver() != mta.DriverNoop {
		rawCopy := []byte(req.RawData)
		rcptCopy := append([]string(nil), req.Recipients...)
		go func() {
			sendCtx, sendCancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer sendCancel()
			if _, sendErr := u.mailer.Send(sendCtx, mta.Message{
				From:      req.MailFrom,
				To:        rcptCopy,
				Subject:   subject,
				TextBody:  bodyText,
				HTMLBody:  bodyHTML,
				RawMIME:   rawCopy, // Preserve submitted MIME/HTML/attachments verbatim without header duplication
				Stream:    stream,
				TrustTier: effectiveTier,
				Headers:   headers,
			}); sendErr != nil {
				u.logger.Warn("smtp-ingress native delivery failed", "message_id", msgID, "driver", u.mailer.Driver(), "error", sendErr)
			}
		}()
	}

	return dto.SMTPSubmissionResult{
		SMTPCode:    250,
		SMTPMessage: fmt.Sprintf("2.0.0 OK queued as %s (guard=%s, driver=%s)", msgID, verdict.Verdict, u.mailer.Driver()),
		MessageID:   msgID,
		Verdict:     verdict.Verdict,
	}
}

func extractDomainFromAddr(addr string) string {
	trimmed := strings.TrimSpace(addr)
	if idx := strings.LastIndex(trimmed, "@"); idx >= 0 && idx < len(trimmed)-1 {
		return strings.ToLower(strings.Trim(trimmed[idx+1:], "> "))
	}
	return ""
}

func extractSMTPParts(contentType string, body io.Reader, depth int) (string, string, []guard.AttachmentMeta) {
	if depth > 4 {
		return "", "", nil
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		b, _ := io.ReadAll(io.LimitReader(body, 2<<20))
		return string(b), "", nil
	}
	lowerType := strings.ToLower(mediaType)
	if strings.HasPrefix(lowerType, "multipart/") && params["boundary"] != "" {
		mr := multipart.NewReader(body, params["boundary"])
		var textBuf, htmlBuf strings.Builder
		var atts []guard.AttachmentMeta
		for i := 0; i < 64; i++ {
			part, pErr := mr.NextPart()
			if pErr != nil {
				break
			}
			partCT := part.Header.Get("Content-Type")
			filename := part.FileName()
			if filename != "" {
				n, _ := io.Copy(io.Discard, io.LimitReader(part, 26<<20))
				atts = append(atts, guard.AttachmentMeta{
					Filename:    filename,
					ContentType: partCT,
					SizeBytes:   int(n),
				})
				_ = part.Close()
				continue
			}
			t, h, subAtts := extractSMTPParts(partCT, part, depth+1)
			_ = part.Close()
			if t != "" {
				if textBuf.Len() > 0 {
					textBuf.WriteString("\n")
				}
				textBuf.WriteString(t)
			}
			if h != "" {
				if htmlBuf.Len() > 0 {
					htmlBuf.WriteString("\n")
				}
				htmlBuf.WriteString(h)
			}
			atts = append(atts, subAtts...)
		}
		return textBuf.String(), htmlBuf.String(), atts
	}

	b, _ := io.ReadAll(io.LimitReader(body, 2<<20))
	if lowerType == "text/html" {
		return "", string(b), nil
	}
	if strings.HasPrefix(lowerType, "text/") || lowerType == "" {
		return string(b), "", nil
	}
	return "", "", []guard.AttachmentMeta{{
		Filename:    params["name"],
		ContentType: lowerType,
		SizeBytes:   len(b),
	}}
}
