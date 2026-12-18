use crate::domain::entities::{GuardMode, StreamType, TrustTier, Verdict};

pub fn resolve_guard_mode(tier: TrustTier, requested: Option<GuardMode>) -> GuardMode {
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

pub fn velocity_per_minute_cap(tier: TrustTier) -> u32 {
    match tier {
        TrustTier::T0 => 20,
        TrustTier::T1 => 100,
        TrustTier::T2 => 600,
        TrustTier::T3 => 3000,
        TrustTier::T4 => 20000,
    }
}

pub fn spam_block_threshold(mode: GuardMode) -> f32 {
    match mode {
        GuardMode::Strict => 6.0,
        GuardMode::Balanced => 8.0,
        GuardMode::MonitorOnly => 12.0,
    }
}

pub fn spam_quarantine_threshold(mode: GuardMode) -> f32 {
    match mode {
        GuardMode::Strict => 4.5,
        GuardMode::Balanced => 5.5,
        GuardMode::MonitorOnly => 12.0,
    }
}

pub fn ai_block_threshold(mode: GuardMode) -> f32 {
    match mode {
        GuardMode::Strict => 0.70,
        GuardMode::Balanced => 0.80,
        GuardMode::MonitorOnly => 0.92,
    }
}

pub fn ai_quarantine_threshold(mode: GuardMode) -> f32 {
    match mode {
        GuardMode::Strict => 0.50,
        GuardMode::Balanced => 0.55,
        GuardMode::MonitorOnly => 0.92,
    }
}

pub struct VerdictSignals {
    pub effective_mode: GuardMode,
    pub trust_tier: TrustTier,
    pub stream_type: StreamType,
    pub empty_recipients: bool,
    pub any_suppressed: bool,
    pub any_invalid_syntax: bool,
    pub any_disposable: bool,
    pub malware_detected: bool,
    pub threat_url_hits: usize,
    pub spam_score: f32,
    pub phish_score: f32,
}

pub fn evaluate_verdict_matrix(signals: &VerdictSignals) -> (Verdict, Option<String>) {
    let spam_block = spam_block_threshold(signals.effective_mode);
    let spam_quar = spam_quarantine_threshold(signals.effective_mode);
    let ai_block = ai_block_threshold(signals.effective_mode);
    let ai_quar = ai_quarantine_threshold(signals.effective_mode);

    if signals.empty_recipients {
        return (Verdict::Block, Some("L2_hygiene".to_string()));
    }

    if signals.any_suppressed {
        return (Verdict::Suppressed, Some("L2_hygiene".to_string()));
    }

    // Non-bypassable Hard Safety Floor (applies even in monitor_only mode)
    if signals.malware_detected
        || signals.threat_url_hits > 0
        || signals.phish_score >= 0.92
        || signals.spam_score >= 12.0
    {
        let layer = if signals.malware_detected || signals.threat_url_hits > 0 {
            "L3_threat_floor"
        } else if signals.phish_score >= 0.92 {
            "L4_ai_phish"
        } else {
            "L3_spam"
        };
        return (Verdict::Block, Some(layer.to_string()));
    }

    if signals.any_invalid_syntax {
        return (Verdict::Block, Some("L2_hygiene".to_string()));
    }

    if signals.any_disposable
        && signals.stream_type == StreamType::Broadcast
        && signals.effective_mode != GuardMode::MonitorOnly
    {
        return (Verdict::Block, Some("L2_hygiene".to_string()));
    }

    if signals.phish_score >= ai_block {
        return (Verdict::Block, Some("L4_ai_phish".to_string()));
    }

    if signals.spam_score >= spam_block {
        return (Verdict::Block, Some("L3_spam".to_string()));
    }

    if signals.effective_mode != GuardMode::MonitorOnly
        && (signals.phish_score >= ai_quar || signals.spam_score >= spam_quar)
        && (signals.effective_mode == GuardMode::Strict
            || matches!(
                signals.trust_tier,
                TrustTier::T0 | TrustTier::T1 | TrustTier::T2
            ))
    {
        let layer = if signals.phish_score >= ai_quar {
            "L4_ai_phish"
        } else {
            "L3_spam"
        };
        return (Verdict::Quarantine, Some(layer.to_string()));
    }

    (Verdict::Pass, None)
}

pub fn compute_deliverability_score(
    spam_score: f32,
    phish_score: f32,
    any_disposable: bool,
    any_invalid_syntax: bool,
) -> (u8, String) {
    let penalty = (spam_score * 6.5)
        + (phish_score * 55.0)
        + if any_disposable { 12.0 } else { 0.0 }
        + if any_invalid_syntax { 40.0 } else { 0.0 };
    let score = (100.0 - penalty).clamp(0.0, 100.0).round() as u8;
    let grade = match score {
        90..=100 => "A",
        75..=89 => "B",
        60..=74 => "C",
        40..=59 => "D",
        _ => "F",
    }
    .to_string();
    (score, grade)
}
