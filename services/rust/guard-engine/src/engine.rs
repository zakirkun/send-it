use crate::hygiene::HygieneGuard;
use crate::models::{
    EvaluateRequest, GuardMode, GuardSymbol, GuardVerdict, StreamType, TrustTier, Verdict,
};
use crate::phishing::{MultilingualPhishingClassifier, PhishingClassifier};
use crate::spam::SpamChecker;
use std::collections::HashMap;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

struct VelocityBucket {
    window_start: Instant,
    count: u32,
}

pub struct GuardEngine {
    velocity: Mutex<HashMap<String, VelocityBucket>>,
    pub hygiene: HygieneGuard,
    spam_checker: SpamChecker,
    phish_classifier: Arc<dyn PhishingClassifier>,
}

impl GuardEngine {
    pub fn new(rspamd_url: Option<String>) -> Self {
        Self {
            velocity: Mutex::new(HashMap::new()),
            hygiene: HygieneGuard::new(),
            spam_checker: SpamChecker::new(rspamd_url),
            phish_classifier: Arc::new(MultilingualPhishingClassifier),
        }
    }

    pub async fn evaluate(&self, req: &EvaluateRequest) -> GuardVerdict {
        let started = Instant::now();
        let effective_mode = resolve_guard_mode(req.trust_tier, req.guard_mode);
        let mut symbols: Vec<GuardSymbol> = Vec::new();

        // Layer 1: Identity & Velocity Guard (Sequential, <3ms)
        if !req.dry_run && self.check_velocity_exceeded(&req.workspace_id, req.trust_tier) {
            symbols.push(GuardSymbol {
                layer: "L1_velocity".to_string(),
                name: "VELOCITY_LIMIT_EXCEEDED".to_string(),
                score: 10.0,
                fix: "Slow down request rate or upgrade Trust Tier / KYB verification.".to_string(),
            });
            return GuardVerdict {
                verdict: Verdict::Block,
                effective_mode,
                trigger_layer: Some("L1_velocity".to_string()),
                deliverability_score: 0,
                grade: "F".to_string(),
                spam_score: 0.0,
                spam_threshold: spam_block_threshold(effective_mode),
                ai_phish_score: 0.0,
                ai_threat_category: "velocity_abuse".to_string(),
                malware_detected: false,
                threat_url_hits: 0,
                triggered_symbols: symbols,
                recipients: vec![],
                latency_ms: started.elapsed().as_millis() as u64,
            };
        }

        // Layers 2, 3, 4 Execute Concurrently (tokio::join!)
        let l2_fut = async {
            req.to
                .iter()
                .map(|r| self.hygiene.check_recipient(&req.workspace_id, r))
                .collect::<Vec<_>>()
        };
        let l3_fut = self.spam_checker.scan(req);
        let l4_fut = async { self.phish_classifier.classify(req) };

        let (recipients, spam_res, phish_res) = tokio::join!(l2_fut, l3_fut, l4_fut);

        symbols.extend(spam_res.symbols);
        symbols.extend(phish_res.symbols);

        // Evaluate Layer 2 Hygiene Signals
        let all_suppressed = !recipients.is_empty() && recipients.iter().all(|r| r.is_suppressed);
        let any_invalid_syntax = recipients.iter().any(|r| !r.syntax_valid);
        let any_disposable = recipients.iter().any(|r| r.is_disposable);

        if any_invalid_syntax {
            symbols.push(GuardSymbol {
                layer: "L2_hygiene".to_string(),
                name: "INVALID_RECIPIENT_SYNTAX".to_string(),
                score: 5.0,
                fix: "Fix malformed recipient email syntax before sending.".to_string(),
            });
        }
        if any_disposable {
            symbols.push(GuardSymbol {
                layer: "L2_hygiene".to_string(),
                name: "DISPOSABLE_RECIPIENT_DETECTED".to_string(),
                score: 3.0,
                fix: "Block throwaway/disposable email domains to protect bounce reputation.".to_string(),
            });
        }

        // Decision Matrix (Aligned with docs/FLOW.md)
        let spam_block = spam_block_threshold(effective_mode);
        let spam_quar = spam_quarantine_threshold(effective_mode);
        let ai_block = ai_block_threshold(effective_mode);
        let ai_quar = ai_quarantine_threshold(effective_mode);

        let (verdict, trigger_layer) = if all_suppressed {
            (Verdict::Suppressed, Some("L2_hygiene".to_string()))
        } else if spam_res.malware_detected
            || spam_res.threat_url_hits > 0
            || phish_res.score >= 0.92
            || spam_res.score >= 12.0
        {
            // Non-bypassable Hard Safety Floor (applies even in monitor_only mode!)
            let layer = if spam_res.malware_detected || spam_res.threat_url_hits > 0 {
                "L3_threat_floor"
            } else if phish_res.score >= 0.92 {
                "L4_ai_phish"
            } else {
                "L3_spam"
            };
            (Verdict::Block, Some(layer.to_string()))
        } else if any_invalid_syntax {
            (Verdict::Block, Some("L2_hygiene".to_string()))
        } else if any_disposable
            && req.stream_type == StreamType::Broadcast
            && effective_mode != GuardMode::MonitorOnly
        {
            (Verdict::Block, Some("L2_hygiene".to_string()))
        } else if phish_res.score >= ai_block {
            (Verdict::Block, Some("L4_ai_phish".to_string()))
        } else if spam_res.score >= spam_block {
            (Verdict::Block, Some("L3_spam".to_string()))
        } else if effective_mode != GuardMode::MonitorOnly
            && (phish_res.score >= ai_quar || spam_res.score >= spam_quar)
            && matches!(req.trust_tier, TrustTier::T0 | TrustTier::T1 | TrustTier::T2)
        {
            let layer = if phish_res.score >= ai_quar {
                "L4_ai_phish"
            } else {
                "L3_spam"
            };
            (Verdict::Quarantine, Some(layer.to_string()))
        } else {
            (Verdict::Pass, None)
        };

        // Compute 0..100 Deliverability Score & Letter Grade
        let penalty = (spam_res.score * 6.5)
            + (phish_res.score * 55.0)
            + if any_disposable { 12.0 } else { 0.0 }
            + if any_invalid_syntax { 40.0 } else { 0.0 };
        let deliverability_score = (100.0 - penalty).clamp(0.0, 100.0).round() as u8;
        let grade = match deliverability_score {
            90..=100 => "A",
            75..=89 => "B",
            60..=74 => "C",
            40..=59 => "D",
            _ => "F",
        }
        .to_string();

        GuardVerdict {
            verdict,
            effective_mode,
            trigger_layer,
            deliverability_score,
            grade,
            spam_score: spam_res.score,
            spam_threshold: spam_block,
            ai_phish_score: phish_res.score,
            ai_threat_category: phish_res.threat_category,
            malware_detected: spam_res.malware_detected,
            threat_url_hits: spam_res.threat_url_hits,
            triggered_symbols: symbols,
            recipients,
            latency_ms: started.elapsed().as_millis() as u64,
        }
    }

    fn check_velocity_exceeded(&self, workspace_id: &str, tier: TrustTier) -> bool {
        let per_minute_cap = match tier {
            TrustTier::T0 => 20,
            TrustTier::T1 => 100,
            TrustTier::T2 => 600,
            TrustTier::T3 => 3000,
            TrustTier::T4 => 20000,
        };
        let mut map = match self.velocity.lock() {
            Ok(g) => g,
            Err(_) => return false,
        };
        let now = Instant::now();
        let entry = map
            .entry(workspace_id.to_string())
            .or_insert_with(|| VelocityBucket {
                window_start: now,
                count: 0,
            });
        if now.duration_since(entry.window_start) >= Duration::from_secs(60) {
            entry.window_start = now;
            entry.count = 0;
        }
        entry.count += 1;
        entry.count > per_minute_cap
    }
}

fn resolve_guard_mode(tier: TrustTier, requested: Option<GuardMode>) -> GuardMode {
    match tier {
        // T0 & T1 can never downgrade below Strict
        TrustTier::T0 | TrustTier::T1 => GuardMode::Strict,
        TrustTier::T2 | TrustTier::T3 => match requested {
            Some(GuardMode::Strict) => GuardMode::Strict,
            _ => GuardMode::Balanced,
        },
        TrustTier::T4 => requested.unwrap_or(GuardMode::Balanced),
    }
}

fn spam_block_threshold(mode: GuardMode) -> f32 {
    match mode {
        GuardMode::Strict => 6.0,
        GuardMode::Balanced => 8.0,
        GuardMode::MonitorOnly => 12.0,
    }
}

fn spam_quarantine_threshold(mode: GuardMode) -> f32 {
    match mode {
        GuardMode::Strict => 4.5,
        GuardMode::Balanced => 5.5,
        GuardMode::MonitorOnly => 12.0,
    }
}

fn ai_block_threshold(mode: GuardMode) -> f32 {
    match mode {
        GuardMode::Strict => 0.70,
        GuardMode::Balanced => 0.80,
        GuardMode::MonitorOnly => 0.92,
    }
}

fn ai_quarantine_threshold(mode: GuardMode) -> f32 {
    match mode {
        GuardMode::Strict => 0.50,
        GuardMode::Balanced => 0.55,
        GuardMode::MonitorOnly => 0.92,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::models::AttachmentMeta;
    use std::collections::HashMap;

    fn base_req() -> EvaluateRequest {
        EvaluateRequest {
            workspace_id: "ws_test".to_string(),
            trust_tier: TrustTier::T2,
            stream_type: StreamType::Transactional,
            guard_mode: Some(GuardMode::Balanced),
            from: "Acme <no-reply@mail.acme.co.id>".to_string(),
            to: vec!["budi@gmail.com".to_string()],
            subject: "Your verification code is 492810".to_string(),
            html: "<p>Your OTP is <strong>492810</strong>.</p>".to_string(),
            text: "Your OTP is 492810.".to_string(),
            headers: HashMap::new(),
            attachments: vec![],
            dry_run: true,
        }
    }

    #[tokio::test]
    async fn clean_transactional_otp_passes_with_grade_a() {
        let engine = GuardEngine::new(None);
        let verdict = engine.evaluate(&base_req()).await;
        assert_eq!(verdict.verdict, Verdict::Pass);
        assert_eq!(verdict.grade, "A");
        assert!(verdict.deliverability_score >= 90);
    }

    #[tokio::test]
    async fn indonesian_bca_apk_phishing_is_hard_blocked() {
        let engine = GuardEngine::new(None);
        let mut req = base_req();
        req.from = "CS BCA <alert@bca-verifikasi-tarif.xyz>".to_string();
        req.subject = "URGENT!!! Verifikasi Perubahan Tarif BCA".to_string();
        req.html = "<p>Rekening anda terblokir, lihat foto paket atau klik https://bca-verifikasi-tarif.xyz untuk membatalkan.</p>".to_string();
        req.attachments.push(AttachmentMeta {
            filename: "cek_tarif.apk".to_string(),
            content_type: "application/vnd.android.package-archive".to_string(),
            size_bytes: 120_000,
        });

        let verdict = engine.evaluate(&req).await;
        assert_eq!(verdict.verdict, Verdict::Block);
        assert!(verdict.malware_detected);
        assert_eq!(verdict.threat_url_hits, 1);
        assert!(verdict.ai_phish_score >= 0.80);
    }

    #[tokio::test]
    async fn monitor_only_still_blocks_malware_hard_floor() {
        let engine = GuardEngine::new(None);
        let mut req = base_req();
        req.trust_tier = TrustTier::T4;
        req.guard_mode = Some(GuardMode::MonitorOnly);
        req.attachments.push(AttachmentMeta {
            filename: "invoice_payload.exe".to_string(),
            content_type: "application/octet-stream".to_string(),
            size_bytes: 5000,
        });

        let verdict = engine.evaluate(&req).await;
        assert_eq!(verdict.effective_mode, GuardMode::MonitorOnly);
        assert_eq!(verdict.verdict, Verdict::Block);
    }

    #[tokio::test]
    async fn broadcast_disposable_recipient_is_blocked() {
        let engine = GuardEngine::new(None);
        let mut req = base_req();
        req.stream_type = StreamType::Broadcast;
        req.to = vec!["throwaway@mailinator.com".to_string()];
        req.headers.insert(
            "List-Unsubscribe".to_string(),
            "<https://trk.send-it.io/unsub>".to_string(),
        );
        req.text = "Newsletter content. Click unsubscribe anytime.".to_string();

        let verdict = engine.evaluate(&req).await;
        assert_eq!(verdict.verdict, Verdict::Block);
        assert_eq!(verdict.trigger_layer.as_deref(), Some("L2_hygiene"));
    }

    #[tokio::test]
    async fn suppressed_recipient_short_circuits() {
        let engine = GuardEngine::new(None);
        engine.hygiene.add_suppression("ws_test", "bounced@customer.id");
        let mut req = base_req();
        req.to = vec!["bounced@customer.id".to_string()];

        let verdict = engine.evaluate(&req).await;
        assert_eq!(verdict.verdict, Verdict::Suppressed);
    }
}
