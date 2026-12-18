package httpapi

import (
	"context"

	"github.com/send-it/sendit-core/internal/infrastructure/guard"
)

// evaluateOutboundGuard enforces the complete Send-It outbound safety pipeline:
//  1. Deterministic in-process Hard Safety Floor (runs even if Guard Engine is slow/offline).
//  2. External 4-Layer Guard Engine (fails CLOSED on error — never sends unchecked).
//  3. Live Admin Guard Policy Studio thresholds and custom rules.
//  4. Post-merge Hard Safety Floor re-enforcement (cannot be downgraded by monitor_only or overrides).
func (s *Server) evaluateOutboundGuard(ctx context.Context, req guard.EvaluateRequest) (guard.GuardVerdict, error) {
	if floorVerdict, blocked := guard.EvaluateHardSafetyFloor(req); blocked {
		return floorVerdict, nil
	}

	verdict, err := s.guard.Evaluate(ctx, req)
	if err != nil {
		return guard.GuardVerdict{}, err
	}

	verdict = s.applyGovernancePolicyStudio(req, verdict)
	verdict = guard.EnforceSafetyFloor(req, verdict)
	return verdict, nil
}

// evaluateInboundGuard enforces Send-It safety on ALL received / inbound emails (Mailbox & Inbound Parse):
//  1. Deterministic in-process Hard Safety Floor (malware attachments, active scripts, EN/ID phishing).
//  2. External 4-Layer Guard Engine — if unreachable/degraded, FAILS SAFE to "quarantine" (routes to Spam),
//     NEVER failing open to "pass" / Inbox.
//  3. Live Admin Guard Policy Studio thresholds and custom rules.
//  4. Post-merge Hard Safety Floor re-enforcement.
func (s *Server) evaluateInboundGuard(ctx context.Context, req guard.EvaluateRequest) (verdict guard.GuardVerdict, engineDegraded bool) {
	req.DryRun = true
	floorVerdict, floorTriggered := guard.EvaluateHardSafetyFloor(req)

	engineVerdict, err := s.guard.Evaluate(ctx, req)
	if err != nil {
		engineDegraded = true
		if floorTriggered {
			verdict = floorVerdict
		} else {
			verdict = guard.GuardVerdict{
				Verdict:             "quarantine",
				EffectiveMode:       "fail_safe_inbound",
				TriggerLayer:        "L3_guard_degraded_fail_safe",
				DeliverabilityScore: 35,
				Grade:               "D",
				SpamScore:           6.0,
				SpamThreshold:       5.0,
				AIThreatCategory:    "unverified_guard_degraded",
				TriggeredSymbols: []guard.GuardSymbol{
					{
						Layer: "L3",
						Name:  "GUARD_ENGINE_DEGRADED_QUARANTINE",
						Score: 6.0,
						Fix:   "Guard engine was temporarily unreachable during inbound delivery; held safely in Spam until reviewed.",
					},
				},
			}
		}
	} else {
		verdict = engineVerdict
	}

	verdict = s.applyGovernancePolicyStudio(req, verdict)
	verdict = guard.EnforceSafetyFloor(req, verdict)
	return verdict, engineDegraded
}

func (s *Server) applyGovernancePolicyStudio(req guard.EvaluateRequest, verdict guard.GuardVerdict) guard.GuardVerdict {
	if s.governance == nil {
		return verdict
	}
	thresholds := s.governance.GetThresholds()
	if verdict.Verdict == "pass" || verdict.Verdict == "" {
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
	ruleEval := s.governance.EvaluateCustomRules(req.WorkspaceID, req.From, req.Subject, req.Text, req.HTML)
	if ruleEval.MatchedEnforce {
		verdict.SpamScore += ruleEval.ScoreBoost
		verdict.TriggeredSymbols = append(verdict.TriggeredSymbols, guard.GuardSymbol{
			Layer: "L3",
			Name:  "POLICY_STUDIO_" + ruleEval.RuleName,
			Score: ruleEval.ScoreBoost,
			Fix:   "Matched active Admin Guard Policy Studio rule: " + ruleEval.RuleName,
		})
		if ruleEval.Action == "block" {
			verdict.Verdict = "block"
			verdict.Grade = "F"
			verdict.TriggerLayer = "L3_policy_studio:" + ruleEval.RuleName
		} else if verdict.Verdict == "pass" || verdict.Verdict == "" {
			verdict.Verdict = "quarantine"
			verdict.Grade = "D"
			verdict.TriggerLayer = "L3_policy_studio:" + ruleEval.RuleName
		}
	}
	return verdict
}
