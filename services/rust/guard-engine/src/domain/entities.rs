use serde::{Deserialize, Serialize};
use std::collections::HashMap;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum StreamType {
    #[default]
    Transactional,
    Broadcast,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "snake_case")]
pub enum GuardMode {
    Strict,
    #[default]
    Balanced,
    MonitorOnly,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum TrustTier {
    #[default]
    T0,
    T1,
    T2,
    T3,
    T4,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Verdict {
    Pass,
    Quarantine,
    Block,
    Suppressed,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Attachment {
    pub filename: String,
    pub content_type: String,
    pub size_bytes: usize,
}

#[derive(Debug, Clone)]
pub struct EmailEvaluationTarget {
    pub workspace_id: String,
    pub trust_tier: TrustTier,
    pub stream_type: StreamType,
    pub requested_mode: Option<GuardMode>,
    pub from: String,
    pub to: Vec<String>,
    pub subject: String,
    pub html: String,
    pub text: String,
    pub headers: HashMap<String, String>,
    pub attachments: Vec<Attachment>,
    pub dry_run: bool,
}

#[derive(Debug, Clone, PartialEq)]
pub struct GuardSymbol {
    pub layer: String,
    pub name: String,
    pub score: f32,
    pub fix: String,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RecipientHygiene {
    pub email: String,
    pub syntax_valid: bool,
    pub is_suppressed: bool,
    pub is_disposable: bool,
    pub is_role_account: bool,
    pub did_you_mean: Option<String>,
}

#[derive(Debug, Clone)]
pub struct SpamScanResult {
    pub score: f32,
    pub malware_detected: bool,
    pub threat_url_hits: usize,
    pub symbols: Vec<GuardSymbol>,
}

#[derive(Debug, Clone)]
pub struct PhishingAnalysis {
    pub score: f32,
    pub threat_category: String,
    pub symbols: Vec<GuardSymbol>,
}

#[derive(Debug, Clone)]
pub struct GuardVerdict {
    pub verdict: Verdict,
    pub effective_mode: GuardMode,
    pub trigger_layer: Option<String>,
    pub deliverability_score: u8,
    pub grade: String,
    pub spam_score: f32,
    pub spam_threshold: f32,
    pub ai_phish_score: f32,
    pub ai_threat_category: String,
    pub malware_detected: bool,
    pub threat_url_hits: usize,
    pub triggered_symbols: Vec<GuardSymbol>,
    pub recipients: Vec<RecipientHygiene>,
    pub latency_ms: u64,
}

pub fn extract_email_address(input: &str) -> String {
    let trimmed = input.trim();
    if let (Some(start), Some(end)) = (trimmed.find('<'), trimmed.rfind('>')) {
        if start < end {
            return trimmed[start + 1..end].trim().to_string();
        }
    }
    trimmed.to_string()
}

pub fn extract_email_domain(input: &str) -> String {
    let email = extract_email_address(input).to_lowercase();
    email.split('@').nth(1).unwrap_or("").to_string()
}
