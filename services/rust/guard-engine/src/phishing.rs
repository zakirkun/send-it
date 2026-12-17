use crate::hygiene::extract_domain;
use crate::models::{EvaluateRequest, GuardSymbol};

#[derive(Debug, Clone)]
pub struct PhishingAnalysis {
    pub score: f32,
    pub threat_category: String,
    pub symbols: Vec<GuardSymbol>,
}

/// Extension seam for Layer 4 AI/ML Phishing classification.
/// Phase 0 runs the zero-dependency multilingual (EN + ID) heuristic classifier;
/// Phase 2 swaps in quantized INT8 ONNX Runtime (`ort` + DistilBERT/DeBERTa-v3) behind this trait.
pub trait PhishingClassifier: Send + Sync {
    fn classify(&self, req: &EvaluateRequest) -> PhishingAnalysis;
}

const PROTECTED_BRANDS: &[(&str, &str)] = &[
    ("bca", "bca.co.id"),
    ("bank central asia", "bca.co.id"),
    ("mandiri", "bankmandiri.co.id"),
    ("bri", "bri.co.id"),
    ("gopay", "gojek.com"),
    ("dana", "dana.id"),
    ("ovo", "ovo.id"),
    ("paypal", "paypal.com"),
    ("microsoft", "microsoft.com"),
    ("apple id", "apple.com"),
    ("djp online", "pajak.go.id"),
    ("jne", "jne.co.id"),
];

const CREDENTIAL_LURES: &[&str] = &[
    "verify your account immediately",
    "account will be suspended",
    "confirm your password",
    "update your banking details",
    "akun anda akan diblokir",
    "verifikasi perubahan tarif",
    "klik tautan berikut untuk membatalkan",
    "masukkan pin dan otp",
    "rekening anda terblokir",
];

const MALWARE_LURES: &[&str] = &[
    "undangan pernikahan",
    "lihat foto paket",
    "cek resi paket.apk",
    "surat tilang elektronik",
    "faktur pajak.apk",
    "download invoice.exe",
];

const BEC_WIRE_LURES: &[&str] = &[
    "urgent wire transfer",
    "updated bank account for invoice",
    "buy gift cards urgently",
    "confidential payroll update",
    "segera transfer ke rekening baru",
];

const CRYPTO_LURES: &[&str] = &[
    "enter your seed phrase",
    "connect wallet to claim airdrop",
    "guaranteed 300% crypto",
    "private key verification",
];

pub struct MultilingualPhishingClassifier;

impl PhishingClassifier for MultilingualPhishingClassifier {
    fn classify(&self, req: &EvaluateRequest) -> PhishingAnalysis {
        let sender_domain = extract_domain(&req.from);
        let corpus = format!("{} {} {}", req.subject, req.text, req.html).to_lowercase();

        let mut score: f32 = 0.02;
        let mut category = "benign".to_string();
        let mut symbols = Vec::new();

        // 1. Brand Impersonation Check (ID + Global financial/logistics brands sent from unofficial domain)
        let mut brand_spoofed = false;
        for (brand_kw, official_domain) in PROTECTED_BRANDS {
            let mentions_brand = corpus.contains(brand_kw) || req.from.to_lowercase().contains(brand_kw);
            let is_official = sender_domain == *official_domain
                || sender_domain.ends_with(&format!(".{}", official_domain));
            if mentions_brand && !is_official {
                // Only flag strongly when combined with credential/action language
                let has_action = corpus.contains("login")
                    || corpus.contains("verif")
                    || corpus.contains("tarif")
                    || corpus.contains("blokir")
                    || corpus.contains("suspend")
                    || corpus.contains("http");
                if has_action {
                    brand_spoofed = true;
                    score += 0.45;
                    category = "brand_impersonation".to_string();
                    symbols.push(GuardSymbol {
                        layer: "L4_ai_phish".to_string(),
                        name: "AI_BRAND_IMPERSONATION".to_string(),
                        score: 4.5,
                        fix: format!(
                            "Sender domain '{}' is not authorized to impersonate '{}'.",
                            sender_domain, official_domain
                        ),
                    });
                    break;
                }
            }
        }

        // 2. Credential Harvesting Lures (EN + ID)
        let cred_hits = CREDENTIAL_LURES.iter().filter(|kw| corpus.contains(*kw)).count();
        if cred_hits > 0 {
            score += 0.42 + ((cred_hits.saturating_sub(1) as f32) * 0.15);
            if !brand_spoofed {
                category = "credential_harvesting".to_string();
            }
            symbols.push(GuardSymbol {
                layer: "L4_ai_phish".to_string(),
                name: "AI_CREDENTIAL_HARVEST_LURE".to_string(),
                score: 4.2,
                fix: "Message contains high-risk urgent account/credential phishing language.".to_string(),
            });
        }

        // 3. Malware / APK Social Engineering Lures (High-prevalence Indonesia vector)
        if MALWARE_LURES.iter().any(|kw| corpus.contains(*kw)) {
            score += 0.65;
            category = "malware_lure".to_string();
            symbols.push(GuardSymbol {
                layer: "L4_ai_phish".to_string(),
                name: "AI_MALWARE_SOCIAL_LURE".to_string(),
                score: 6.5,
                fix: "Detected known APK/malware social-engineering lure pattern.".to_string(),
            });
        }

        // 4. BEC / Wire Fraud
        if BEC_WIRE_LURES.iter().any(|kw| corpus.contains(*kw)) {
            score += 0.55;
            category = "bec_wire_fraud".to_string();
            symbols.push(GuardSymbol {
                layer: "L4_ai_phish".to_string(),
                name: "AI_BEC_WIRE_FRAUD".to_string(),
                score: 5.5,
                fix: "Detected Business Email Compromise / urgent wire transfer pattern.".to_string(),
            });
        }

        // 5. Crypto Wallet Drainer / Scam
        if CRYPTO_LURES.iter().any(|kw| corpus.contains(*kw)) {
            score += 0.70;
            category = "crypto_investment_scam".to_string();
            symbols.push(GuardSymbol {
                layer: "L4_ai_phish".to_string(),
                name: "AI_CRYPTO_SCAM_LURE".to_string(),
                score: 7.0,
                fix: "Detected cryptocurrency seed-phrase or wallet-drainer scam language.".to_string(),
            });
        }

        let clamped = (score.min(0.99) * 100.0).round() / 100.0;
        PhishingAnalysis {
            score: clamped,
            threat_category: category,
            symbols,
        }
    }
}
