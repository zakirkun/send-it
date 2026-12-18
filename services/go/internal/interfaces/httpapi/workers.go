package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/modules/apikey"
	"github.com/send-it/sendit-core/internal/modules/customerportal"
	"github.com/send-it/sendit-core/internal/modules/domainonboarding"
)

// StartWorkers launches all Sprint 1 background loops under ctx with graceful shutdown:
//  1. Scheduled Email Dispatcher (`send_at`)
//  2. Delayed Drip Automation Dispatcher
//  3. Proactive Workspace Alert Evaluator (quota & bounce thresholds)
//  4. Daily Warmup Day Advance & Auto-Sunset Sweep
func (s *Server) StartWorkers(ctx context.Context) {
	tick := s.workerTick
	if tick <= 0 {
		tick = 5 * time.Second
	}

	var wg sync.WaitGroup
	wg.Add(3)

	// 1 & 2. Scheduled Email + Delayed Drip Automation worker loop
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(tick)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.ProcessDueScheduledEmails(ctx, now.UTC())
				s.ProcessDueAutomationJobs(ctx, now.UTC())
			}
		}
	}()

	// 3. Proactive Workspace Alert evaluator (runs every 30s)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.EvaluateProactiveAlerts(ctx)
			}
		}
	}()

	// 4. Daily Maintenance loop (Dedicated IP warmup daily advance + Auto-Sunset sweep)
	go func() {
		defer wg.Done()
		lastDate := ""
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				today := now.UTC().Format("2006-01-02")
				if today != lastDate {
					lastDate = today
					s.RunDailyMaintenance(today)
				}
			}
		}
	}()

	go func() {
		<-ctx.Done()
		wg.Wait()
	}()
}

// ProcessDueScheduledEmails claims and dispatches all scheduled emails whose SendAt <= now.
func (s *Server) ProcessDueScheduledEmails(ctx context.Context, now time.Time) int {
	due := s.customerPortal.ClaimDueScheduled(now)
	for _, item := range due {
		tp := s.messages.GetTrustProfile(item.WorkspaceID, "T1")
		if tp.AutoFrozen || tp.AdminFrozen {
			_, _ = s.customerPortal.MarkScheduledOutcome(item.WorkspaceID, item.ID, "blocked", "", "workspace frozen: "+tp.FreezeReason)
			continue
		}
		principal := apikey.Principal{
			WorkspaceID: item.WorkspaceID,
			TrustTier:   tp.TrustTier,
			KeyPrefix:   "worker:scheduler",
			Scopes:      []string{"emails:send"},
		}
		_, _, _, _ = s.dispatchClaimedScheduled(ctx, principal, item)
	}
	return len(due)
}

func (s *Server) dispatchClaimedScheduled(
	ctx context.Context,
	principal apikey.Principal,
	found customerportal.ScheduledEmail,
) (customerportal.ScheduledEmail, map[string]any, int, error) {
	// Avoid double-rendering templates if Subject/HTML were already rendered when scheduled.
	tplID := found.TemplateID
	if strings.TrimSpace(found.HTML) != "" || strings.TrimSpace(found.Text) != "" {
		tplID = ""
	}
	res, code, err := s.processSingleEmail(ctx, principal, dto.SendEmailRequest{
		Stream:     found.Stream,
		From:       found.From,
		To:         found.To,
		Subject:    found.Subject,
		HTML:       found.HTML,
		Text:       found.Text,
		TemplateID: tplID,
		Locale:     found.Locale,
		Variables:  found.Variables,
	}, "")
	if err != nil {
		updated, _ := s.customerPortal.MarkScheduledOutcome(principal.WorkspaceID, found.ID, "failed", "", err.Error())
		return updated, nil, http.StatusServiceUnavailable, err
	}
	msgID, _ := res["id"].(string)
	outcome := "dispatched"
	errDetail := ""
	if code == http.StatusUnprocessableEntity || code == http.StatusForbidden {
		outcome = "blocked"
		errDetail = fmt.Sprintf("HTTP %d", code)
	} else if code >= 400 {
		outcome = "failed"
		errDetail = fmt.Sprintf("HTTP %d", code)
	}
	updated, _ := s.customerPortal.MarkScheduledOutcome(principal.WorkspaceID, found.ID, outcome, msgID, errDetail)
	return updated, res, code, nil
}

// ProcessDueAutomationJobs claims and dispatches delayed drip automation emails whose ScheduledAt <= now.
func (s *Server) ProcessDueAutomationJobs(ctx context.Context, now time.Time) int {
	due := s.automations.ClaimDueDelayedJobs(now)
	for _, job := range due {
		tp := s.messages.GetTrustProfile(job.WorkspaceID, "T1")
		if tp.AutoFrozen || tp.AdminFrozen {
			s.automations.CompleteDelayedJob(job.ID, "", "blocked", "workspace frozen: "+tp.FreezeReason)
			continue
		}
		principal := apikey.Principal{
			WorkspaceID: job.WorkspaceID,
			TrustTier:   tp.TrustTier,
			KeyPrefix:   "worker:automation",
			Scopes:      []string{"emails:send"},
		}
		msgID, status, detail := s.dispatchAutomationStep(ctx, principal, job.From, job.Recipient, job.Subject, job.HTMLBody, job.TextBody)
		s.automations.CompleteDelayedJob(job.ID, msgID, status, detail)
	}
	return len(due)
}

func (s *Server) dispatchAutomationStep(
	ctx context.Context,
	principal apikey.Principal,
	from, to, subject, htmlBody, textBody string,
) (string, string, string) {
	sender := strings.TrimSpace(from)
	if sender == "" {
		// Prefer a verified live workspace domain over an unverified fallback sender.
		for _, dom := range s.domains.List(principal.WorkspaceID) {
			if dom.OnboardingStatus == domainonboarding.StatusApprovedLive {
				sender = "no-reply@" + dom.DomainName
				break
			}
		}
		if sender == "" {
			sender = "Send-It Automation <no-reply@send-it.io>"
		}
	}
	res, code, err := s.processSingleEmail(ctx, principal, dto.SendEmailRequest{
		Stream:  "tx-default",
		From:    sender,
		To:      []string{to},
		Subject: subject,
		HTML:    htmlBody,
		Text:    textBody,
	}, "")
	if err != nil {
		return "", "failed", err.Error()
	}
	if code == http.StatusUnprocessableEntity || code == http.StatusForbidden {
		return "", "blocked", fmt.Sprintf("Blocked (HTTP %d)", code)
	}
	if code >= 400 {
		return "", "failed", fmt.Sprintf("Failed (HTTP %d)", code)
	}
	msgID, _ := res["id"].(string)
	st, _ := res["status"].(string)
	return msgID, "executed", st
}

// EvaluateProactiveAlerts inspects workspace billing usage & deliverability metrics against alert rules.
func (s *Server) EvaluateProactiveAlerts(ctx context.Context) {
	for _, sub := range s.billing.ListAllSubscriptions() {
		plan := s.billing.GetPlan(sub.PlanCode)
		if plan.IncludedEmails > 0 {
			usage := s.billing.GetUsage(sub.WorkspaceID)
			total := usage.TxEmailsSent + usage.MktEmailsSent
			pct := float64(total) * 100.0 / float64(plan.IncludedEmails)
			if pct > 0 {
				s.engagement.EvaluateTrigger(ctx, sub.WorkspaceID, "quota_threshold", pct,
					fmt.Sprintf("Monthly usage %d/%d emails (%.1f%%)", total, plan.IncludedEmails, pct))
			}
		}
		rep := s.deliverability.GetReputation(sub.WorkspaceID)
		if rep.BounceRatePct > 0 {
			s.engagement.EvaluateTrigger(ctx, sub.WorkspaceID, "bounce_rate", rep.BounceRatePct,
				fmt.Sprintf("Bounce rate reached %.2f%% (%d hard bounces)", rep.BounceRatePct, rep.HardBounces))
		}
		if rep.ComplaintRatePct > 0 {
			s.engagement.EvaluateTrigger(ctx, sub.WorkspaceID, "complaint_rate", rep.ComplaintRatePct,
				fmt.Sprintf("Spam complaint rate reached %.2f%%", rep.ComplaintRatePct))
		}
	}
}

// RunDailyMaintenance advances dedicated IP warmup days and sweeps inactive contacts under enabled auto-sunset policies.
func (s *Server) RunDailyMaintenance(todayUTC string) (warmupsAdvanced int, sunsettedCount int) {
	warmupsAdvanced = s.ipPools.AdvanceAllActiveWarmupsDaily(todayUTC)
	sunsetByWS := s.engagement.RunAutoSunsetAll()
	for wsID, emails := range sunsetByWS {
		policy := s.engagement.GetSunsetPolicy(wsID)
		sunsettedCount += len(emails)
		if policy.Action == "suppress" {
			for _, em := range emails {
				s.messages.AddSuppression(wsID, em, "auto_sunset", "")
			}
		}
	}
	return warmupsAdvanced, sunsettedCount
}

// Close flushes durable state backends and drains bounded webhook workers during shutdown.
func (s *Server) Close(ctx context.Context) {
	if s.webhooks != nil {
		s.webhooks.Close()
	}
	if s.messages != nil {
		_ = s.messages.Close(ctx)
	}
	if s.apiKeys != nil {
		_ = s.apiKeys.Flush(ctx)
	}
	if s.governance != nil {
		_ = s.governance.Flush(ctx)
	}
	if s.domains != nil {
		_ = s.domains.Flush(ctx)
	}
	if s.billing != nil {
		_ = s.billing.Flush(ctx)
	}
	if s.mailboxes != nil {
		_ = s.mailboxes.Flush(ctx)
	}
}
