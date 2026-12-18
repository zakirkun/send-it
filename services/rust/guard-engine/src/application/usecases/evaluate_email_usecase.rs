use crate::application::dto::evaluation_dto::{EvaluateEmailRequestDto, EvaluateEmailResponseDto};
use crate::domain::entities::{GuardSymbol, GuardVerdict, Verdict};
use crate::domain::policy::{
    compute_deliverability_score, evaluate_verdict_matrix, resolve_guard_mode,
    spam_block_threshold, VerdictSignals,
};
use crate::domain::ports::{
    PhishingClassifier, SpamScanner, SuppressionRepository, VelocityLimiter,
};
use std::sync::Arc;
use std::time::Instant;

pub struct EvaluateEmailUseCase {
    velocity_limiter: Arc<dyn VelocityLimiter>,
    suppression_repository: Arc<dyn SuppressionRepository>,
    spam_scanner: Arc<dyn SpamScanner>,
    phishing_classifier: Arc<dyn PhishingClassifier>,
}

impl EvaluateEmailUseCase {
    pub fn new(
        velocity_limiter: Arc<dyn VelocityLimiter>,
        suppression_repository: Arc<dyn SuppressionRepository>,
        spam_scanner: Arc<dyn SpamScanner>,
        phishing_classifier: Arc<dyn PhishingClassifier>,
    ) -> Self {
        Self {
            velocity_limiter,
            suppression_repository,
            spam_scanner,
            phishing_classifier,
        }
    }

    pub async fn execute(&self, request: EvaluateEmailRequestDto) -> EvaluateEmailResponseDto {
        let started = Instant::now();
        let target = request.into_domain();
        let effective_mode = resolve_guard_mode(target.trust_tier, target.requested_mode);
        let mut symbols: Vec<GuardSymbol> = Vec::new();

        // Layer 1: Identity & Velocity Guard (weighted by recipient count, <3ms)
        let rcpt_cost = target.to.len().max(1) as u32;
        if !target.dry_run
            && self
                .velocity_limiter
                .is_velocity_exceeded(&target.workspace_id, target.trust_tier, rcpt_cost)
        {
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
            }
            .into();
        }

        // Layers 2, 3, 4 execute concurrently via tokio::join!
        let l2_future = async {
            target
                .to
                .iter()
                .map(|recipient| {
                    self.suppression_repository
                        .check_recipient(&target.workspace_id, recipient)
                })
                .collect::<Vec<_>>()
        };
        let l3_future = self.spam_scanner.scan(&target);
        let l4_future = async { self.phishing_classifier.classify(&target) };

        let (recipients, spam_res, phish_res) = tokio::join!(l2_future, l3_future, l4_future);

        symbols.extend(spam_res.symbols);
        symbols.extend(phish_res.symbols);

        let empty_recipients = recipients.is_empty();
        let any_suppressed = recipients.iter().any(|r| r.is_suppressed);
        let any_invalid_syntax = recipients.iter().any(|r| !r.syntax_valid);
        let any_disposable = recipients.iter().any(|r| r.is_disposable);

        if empty_recipients {
            symbols.push(GuardSymbol {
                layer: "L2_hygiene".to_string(),
                name: "EMPTY_RECIPIENTS".to_string(),
                score: 10.0,
                fix: "Provide at least one valid recipient address in 'to'.".to_string(),
            });
        }
        if any_suppressed {
            symbols.push(GuardSymbol {
                layer: "L2_hygiene".to_string(),
                name: "SUPPRESSED_RECIPIENT_DETECTED".to_string(),
                score: 8.0,
                fix: "Remove suppressed recipients before sending to protect deliverability."
                    .to_string(),
            });
        }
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
                fix: "Block throwaway/disposable email domains to protect bounce reputation."
                    .to_string(),
            });
        }

        let (verdict, trigger_layer) = evaluate_verdict_matrix(&VerdictSignals {
            effective_mode,
            trust_tier: target.trust_tier,
            stream_type: target.stream_type,
            empty_recipients,
            any_suppressed,
            any_invalid_syntax,
            any_disposable,
            malware_detected: spam_res.malware_detected,
            threat_url_hits: spam_res.threat_url_hits,
            spam_score: spam_res.score,
            phish_score: phish_res.score,
        });

        let (deliverability_score, grade) = compute_deliverability_score(
            spam_res.score,
            phish_res.score,
            any_disposable,
            any_invalid_syntax,
        );

        GuardVerdict {
            verdict,
            effective_mode,
            trigger_layer,
            deliverability_score,
            grade,
            spam_score: spam_res.score,
            spam_threshold: spam_block_threshold(effective_mode),
            ai_phish_score: phish_res.score,
            ai_threat_category: phish_res.threat_category,
            malware_detected: spam_res.malware_detected,
            threat_url_hits: spam_res.threat_url_hits,
            triggered_symbols: symbols,
            recipients,
            latency_ms: started.elapsed().as_millis() as u64,
        }
        .into()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::application::dto::evaluation_dto::AttachmentDto;
    use crate::domain::entities::{GuardMode, StreamType, TrustTier};
    use crate::infrastructure::memory_suppression_repository::InMemorySuppressionRepository;
    use crate::infrastructure::memory_velocity_limiter::InMemoryVelocityLimiter;
    use crate::infrastructure::multilingual_phishing_classifier::MultilingualPhishingClassifier;
    use crate::infrastructure::rspamd_spam_scanner::RspamdSpamScanner;
    use std::collections::HashMap;

    fn build_usecase() -> (EvaluateEmailUseCase, Arc<InMemorySuppressionRepository>) {
        let suppressions = Arc::new(InMemorySuppressionRepository::new());
        let usecase = EvaluateEmailUseCase::new(
            Arc::new(InMemoryVelocityLimiter::new()),
            suppressions.clone(),
            Arc::new(RspamdSpamScanner::new(None)),
            Arc::new(MultilingualPhishingClassifier),
        );
        (usecase, suppressions)
    }

    fn base_request() -> EvaluateEmailRequestDto {
        EvaluateEmailRequestDto {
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
        let (usecase, _) = build_usecase();
        let verdict = usecase.execute(base_request()).await;
        assert_eq!(verdict.verdict, Verdict::Pass);
        assert_eq!(verdict.grade, "A");
        assert!(verdict.deliverability_score >= 90);
    }

    #[tokio::test]
    async fn indonesian_bca_apk_phishing_is_hard_blocked() {
        let (usecase, _) = build_usecase();
        let mut req = base_request();
        req.from = "CS BCA <alert@bca-verifikasi-tarif.xyz>".to_string();
        req.subject = "URGENT!!! Verifikasi Perubahan Tarif BCA".to_string();
        req.html = "<p>Rekening anda terblokir, lihat foto paket atau klik https://bca-verifikasi-tarif.xyz untuk membatalkan.</p>".to_string();
        req.attachments.push(AttachmentDto {
            filename: "cek_tarif.apk".to_string(),
            content_type: "application/vnd.android.package-archive".to_string(),
            size_bytes: 120_000,
        });

        let verdict = usecase.execute(req).await;
        assert_eq!(verdict.verdict, Verdict::Block);
        assert!(verdict.malware_detected);
        assert_eq!(verdict.threat_url_hits, 1);
        assert!(verdict.ai_phish_score >= 0.80);
    }

    #[tokio::test]
    async fn monitor_only_still_blocks_malware_hard_floor() {
        let (usecase, _) = build_usecase();
        let mut req = base_request();
        req.trust_tier = TrustTier::T4;
        req.guard_mode = Some(GuardMode::MonitorOnly);
        req.attachments.push(AttachmentDto {
            filename: "invoice_payload.exe".to_string(),
            content_type: "application/octet-stream".to_string(),
            size_bytes: 5000,
        });

        let verdict = usecase.execute(req).await;
        assert_eq!(verdict.effective_mode, GuardMode::MonitorOnly);
        assert_eq!(verdict.verdict, Verdict::Block);
    }

    #[tokio::test]
    async fn broadcast_disposable_recipient_is_blocked() {
        let (usecase, _) = build_usecase();
        let mut req = base_request();
        req.stream_type = StreamType::Broadcast;
        req.to = vec!["throwaway@mailinator.com".to_string()];
        req.headers.insert(
            "List-Unsubscribe".to_string(),
            "<https://trk.send-it.io/unsub>".to_string(),
        );
        req.text = "Newsletter content. Click unsubscribe anytime.".to_string();

        let verdict = usecase.execute(req).await;
        assert_eq!(verdict.verdict, Verdict::Block);
        assert_eq!(verdict.trigger_layer.as_deref(), Some("L2_hygiene"));
    }

    #[tokio::test]
    async fn suppressed_recipient_short_circuits() {
        let (usecase, suppressions) = build_usecase();
        suppressions.add_suppression("ws_test", "Budi <bounced@customer.id>");
        let mut req = base_request();
        req.to = vec!["bounced@customer.id".to_string()];

        let verdict = usecase.execute(req).await;
        assert_eq!(verdict.verdict, Verdict::Suppressed);
    }

    #[tokio::test]
    async fn partial_suppressed_and_empty_recipients_never_pass() {
        let (usecase, suppressions) = build_usecase();
        suppressions.add_suppression("ws_test", "bounced@customer.id");

        let mut mixed = base_request();
        mixed.to = vec![
            "clean@gmail.com".to_string(),
            "bounced@customer.id".to_string(),
        ];
        assert_eq!(usecase.execute(mixed).await.verdict, Verdict::Suppressed);

        let mut empty = base_request();
        empty.to = vec![];
        assert_eq!(usecase.execute(empty).await.verdict, Verdict::Block);
    }

    #[tokio::test]
    async fn normal_words_containing_brand_substrings_do_not_false_positive() {
        let (usecase, _) = build_usecase();
        let mut req = base_request();
        req.subject = "Project brief & library update untuk pendanaan perdana".to_string();
        req.text = "Please review the subcategory fabric report without provoke. Visit https://acme.co.id/docs".to_string();
        req.html = "<p>Read our <a href=\"https://acme.co.id/brief\">library brief</a> for pendanaan perdana.</p>".to_string();

        let verdict = usecase.execute(req).await;
        assert_eq!(verdict.verdict, Verdict::Pass);
        assert!(verdict.ai_phish_score < 0.2);
    }
}
