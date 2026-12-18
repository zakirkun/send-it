use serde::Serialize;

#[derive(Debug, Clone, Serialize)]
pub struct HealthCheckResponseDto {
    pub service: &'static str,
    pub status: &'static str,
    pub layers: Vec<&'static str>,
}

impl Default for HealthCheckResponseDto {
    fn default() -> Self {
        Self {
            service: "guard-engine",
            status: "ok",
            layers: vec![
                "L1_velocity",
                "L2_hygiene",
                "L3_spam_url_malware",
                "L4_ai_phish",
            ],
        }
    }
}
