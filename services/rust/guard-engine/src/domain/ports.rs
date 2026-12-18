use crate::domain::entities::{
    EmailEvaluationTarget, PhishingAnalysis, RecipientHygiene, SpamScanResult, TrustTier,
};
use std::future::Future;
use std::pin::Pin;

pub type BoxFuture<'a, T> = Pin<Box<dyn Future<Output = T> + Send + 'a>>;

/// Port for Layer 1 per-workspace velocity rate limiting (weighted by recipient count).
pub trait VelocityLimiter: Send + Sync {
    fn is_velocity_exceeded(&self, workspace_id: &str, tier: TrustTier, cost: u32) -> bool;
}

/// Port for Layer 2 suppression persistence & recipient hygiene evaluation.
pub trait SuppressionRepository: Send + Sync {
    fn add_suppression(&self, workspace_id: &str, email: &str);
    fn remove_suppression(&self, workspace_id: &str, email: &str) -> bool;
    fn list_suppressions(&self, workspace_id: &str) -> Vec<String>;
    fn check_recipient(&self, workspace_id: &str, raw_email: &str) -> RecipientHygiene;
}

/// Port for Layer 3 spam, URL intelligence, compliance, and malware attachment scanning.
pub trait SpamScanner: Send + Sync {
    fn scan<'a>(&'a self, target: &'a EmailEvaluationTarget) -> BoxFuture<'a, SpamScanResult>;
}

/// Port for Layer 4 AI/ML phishing classification.
pub trait PhishingClassifier: Send + Sync {
    fn classify(&self, target: &EmailEvaluationTarget) -> PhishingAnalysis;
}
