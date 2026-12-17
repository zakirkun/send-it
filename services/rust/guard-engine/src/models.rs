use serde::{Deserialize, Serialize};
use std::collections::HashMap;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum StreamType {
    Transactional,
    Broadcast,
}

impl Default for StreamType {
    fn default() -> Self {
        Self::Transactional
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum GuardMode {
    Strict,
    Balanced,
    MonitorOnly,
}

impl Default for GuardMode {
    fn default() -> Self {
        Self::Balanced
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub enum TrustTier {
    T0,
    T1,
    T2,
    T3,
    T4,
}

impl Default for TrustTier {
    fn default() -> Self {
        Self::T0
    }
}

#[derive(Debug, Clone, Deserialize)]
pub struct AttachmentMeta {
    pub filename: String,
    #[serde(default)]
    pub content_type: String,
    #[serde(default)]
    pub size_bytes: usize,
}

#[derive(Debug, Clone, Deserialize)]
pub struct EvaluateRequest {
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
    pub attachments: Vec<AttachmentMeta>,
    /// When true (Pre-Send Checker), does not consume L1 velocity counters.
    #[serde(default)]
    pub dry_run: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct GuardSymbol {
    pub layer: String,
    pub name: String,
    pub score: f32,
    pub fix: String,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Verdict {
    Pass,
    Quarantine,
    Block,
    Suppressed,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RecipientHygieneResult {
    pub email: String,
    pub syntax_valid: bool,
    pub is_suppressed: bool,
    pub is_disposable: bool,
    pub is_role_account: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub did_you_mean: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct GuardVerdict {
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
    pub triggered_symbols: Vec<GuardSymbol>,
    pub recipients: Vec<RecipientHygieneResult>,
    pub latency_ms: u64,
}

#[derive(Debug, Clone, Deserialize)]
pub struct AddSuppressionRequest {
    pub workspace_id: String,
    pub email: String,
    pub reason: String,
}

#[derive(Debug, Clone, Deserialize)]
pub struct SuppressionQuery {
    pub workspace_id: String,
    #[serde(default)]
    pub email: Option<String>,
}
