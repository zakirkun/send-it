use crate::domain::entities::{
    Attachment, EmailEvaluationTarget, GuardMode, GuardSymbol, GuardVerdict, RecipientHygiene,
    StreamType, TrustTier, Verdict,
};
use serde::{Deserialize, Serialize};
use std::collections::HashMap;

#[derive(Debug, Clone, Deserialize)]
pub struct AttachmentDto {
    pub filename: String,
    #[serde(default)]
    pub content_type: String,
    #[serde(default)]
    pub size_bytes: usize,
}

impl From<AttachmentDto> for Attachment {
    fn from(dto: AttachmentDto) -> Self {
        Self {
            filename: dto.filename,
            content_type: dto.content_type,
            size_bytes: dto.size_bytes,
        }
    }
}

#[derive(Debug, Clone, Deserialize)]
pub struct EvaluateEmailRequestDto {
    pub workspace_id: String,
    #[serde(default)]
    pub trust_tier: TrustTier,
    #[serde(default)]
    pub stream_type: StreamType,
    #[serde(default)]
    pub guard_mode: Option<GuardMode>,
    pub from: String,
    pub to: Vec<String>,
    pub subject: String,
    #[serde(default)]
    pub html: String,
    #[serde(default)]
    pub text: String,
    #[serde(default)]
    pub headers: HashMap<String, String>,
    #[serde(default)]
    pub attachments: Vec<AttachmentDto>,
    /// When true (Pre-Send Checker), does not consume L1 velocity counters.
    #[serde(default)]
    pub dry_run: bool,
}

impl EvaluateEmailRequestDto {
    pub fn into_domain(self) -> EmailEvaluationTarget {
        EmailEvaluationTarget {
            workspace_id: self.workspace_id,
            trust_tier: self.trust_tier,
            stream_type: self.stream_type,
            requested_mode: self.guard_mode,
            from: self.from,
            to: self.to,
            subject: self.subject,
            html: self.html,
            text: self.text,
            headers: self.headers,
            attachments: self.attachments.into_iter().map(Into::into).collect(),
            dry_run: self.dry_run,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct GuardSymbolDto {
    pub layer: String,
    pub name: String,
    pub score: f32,
    pub fix: String,
}

impl From<GuardSymbol> for GuardSymbolDto {
    fn from(sym: GuardSymbol) -> Self {
        Self {
            layer: sym.layer,
            name: sym.name,
            score: sym.score,
            fix: sym.fix,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RecipientHygieneDto {
    pub email: String,
    pub syntax_valid: bool,
    pub is_suppressed: bool,
    pub is_disposable: bool,
    pub is_role_account: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub did_you_mean: Option<String>,
}

impl From<RecipientHygiene> for RecipientHygieneDto {
    fn from(res: RecipientHygiene) -> Self {
        Self {
            email: res.email,
            syntax_valid: res.syntax_valid,
            is_suppressed: res.is_suppressed,
            is_disposable: res.is_disposable,
            is_role_account: res.is_role_account,
            did_you_mean: res.did_you_mean,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct EvaluateEmailResponseDto {
    pub verdict: Verdict,
    pub effective_mode: GuardMode,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub trigger_layer: Option<String>,
    pub deliverability_score: u8,
    pub grade: String,
    pub spam_score: f32,
    pub spam_threshold: f32,
    pub ai_phish_score: f32,
    pub ai_threat_category: String,
    pub malware_detected: bool,
    pub threat_url_hits: usize,
    pub triggered_symbols: Vec<GuardSymbolDto>,
    pub recipients: Vec<RecipientHygieneDto>,
    pub latency_ms: u64,
}

impl From<GuardVerdict> for EvaluateEmailResponseDto {
    fn from(verdict: GuardVerdict) -> Self {
        Self {
            verdict: verdict.verdict,
            effective_mode: verdict.effective_mode,
            trigger_layer: verdict.trigger_layer,
            deliverability_score: verdict.deliverability_score,
            grade: verdict.grade,
            spam_score: verdict.spam_score,
            spam_threshold: verdict.spam_threshold,
            ai_phish_score: verdict.ai_phish_score,
            ai_threat_category: verdict.ai_threat_category,
            malware_detected: verdict.malware_detected,
            threat_url_hits: verdict.threat_url_hits,
            triggered_symbols: verdict
                .triggered_symbols
                .into_iter()
                .map(Into::into)
                .collect(),
            recipients: verdict.recipients.into_iter().map(Into::into).collect(),
            latency_ms: verdict.latency_ms,
        }
    }
}
