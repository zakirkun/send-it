use crate::domain::entities::{
    extract_email_domain, EmailEvaluationTarget, GuardSymbol, PhishingAnalysis,
};
use crate::domain::ports::PhishingClassifier;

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

/// Removes HTML tags and zero-width obfuscation characters so `<b>B</b>CA` or `B\u{200b}CA`
/// cannot bypass brand detection while HTML attribute names cannot trigger false positives.
fn normalize_visible_text(raw: &str) -> String {
    let mut out = String::with_capacity(raw.len());
    let mut in_tag = false;
    for ch in raw.chars() {
        match ch {
            '<' => {
                in_tag = true;
            }
            '>' => {
                in_tag = false;
            }
            '\u{200B}' | '\u{200C}' | '\u{200D}' | '\u{FEFF}' | '\u{00AD}' => {}
            _ if !in_tag => out.push(ch),
            _ => {}
        }
    }
    out.to_lowercase()
}

/// Enforces ASCII alphanumeric word boundaries around `needle` inside `haystack` so substrings
/// like "brief"/"library" ("bri"), "subcategory" ("bca"), "provoke" ("ovo"), or "pendanaan" ("dana")
/// never trigger false brand impersonation alerts.
fn contains_whole_phrase(haystack: &str, needle: &str) -> bool {
    if needle.is_empty() || haystack.len() < needle.len() {
        return false;
    }
    let bytes = haystack.as_bytes();
    let nlen = needle.len();
    let mut start = 0;
    while let Some(rel) = haystack[start..].find(needle) {
        let idx = start + rel;
        let left_ok = idx == 0 || !bytes[idx - 1].is_ascii_alphanumeric();
        let right_idx = idx + nlen;
        let right_ok = right_idx >= bytes.len() || !bytes[right_idx].is_ascii_alphanumeric();
        if left_ok && right_ok {
            return true;
        }
        start = idx + 1;
    }
    false
}

impl PhishingClassifier for MultilingualPhishingClassifier {
    fn classify(&self, target: &EmailEvaluationTarget) -> PhishingAnalysis {
        let sender_domain = extract_email_domain(&target.from);
        let from_lower = target.from.to_lowercase();
        let visible_html = normalize_visible_text(&target.html);
        let visible_subject = normalize_visible_text(&target.subject);
        let visible_text = normalize_visible_text(&target.text);
        let corpus = format!("{} {} {}", visible_subject, visible_text, visible_html);

        let mut score: f32 = 0.02;
        let mut category = "benign".to_string();
        let mut category_priority: u8 = 0;
        let mut symbols = Vec::new();

        let mut set_category = |new_cat: &str, prio: u8| {
            if prio >= category_priority {
                category_priority = prio;
                category = new_cat.to_string();
            }
        };

        // 1. Brand Impersonation Check (ID + Global financial/logistics brands) with strict word boundaries
        for (brand_kw, official_domain) in PROTECTED_BRANDS {
            let mentions_brand = contains_whole_phrase(&corpus, brand_kw)
                || contains_whole_phrase(&from_lower, brand_kw);
            let is_official = sender_domain == *official_domain
                || sender_domain.ends_with(&format!(".{}", official_domain));
            if mentions_brand && !is_official {
                // Require genuine credential/urgency/lookalike action cues (not any generic "http" link).
                let has_lure_action = corpus.contains("login")
                    || corpus.contains("verif")
                    || corpus.contains("tarif")
                    || corpus.contains("blokir")
                    || corpus.contains("suspend")
                    || corpus.contains("password")
                    || corpus.contains("masukkan pin")
                    || corpus.contains("rekening")
                    || contains_whole_phrase(&sender_domain, brand_kw);
                if has_lure_action {
                    score += 0.45;
                    set_category("brand_impersonation", 3);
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
        let cred_hits = CREDENTIAL_LURES
            .iter()
            .filter(|kw| corpus.contains(*kw))
            .count();
        if cred_hits > 0 {
            score += 0.42 + ((cred_hits.saturating_sub(1) as f32) * 0.15);
            set_category("credential_harvesting", 2);
            symbols.push(GuardSymbol {
                layer: "L4_ai_phish".to_string(),
                name: "AI_CREDENTIAL_HARVEST_LURE".to_string(),
                score: 4.2,
                fix: "Message contains high-risk urgent account/credential phishing language."
                    .to_string(),
            });
        }

        // 3. Malware / APK Social Engineering Lures
        if MALWARE_LURES.iter().any(|kw| corpus.contains(*kw)) {
            score += 0.65;
            set_category("malware_lure", 5);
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
            set_category("bec_wire_fraud", 4);
            symbols.push(GuardSymbol {
                layer: "L4_ai_phish".to_string(),
                name: "AI_BEC_WIRE_FRAUD".to_string(),
                score: 5.5,
                fix: "Detected Business Email Compromise / urgent wire transfer pattern."
                    .to_string(),
            });
        }

        // 5. Crypto Wallet Drainer / Scam
        if CRYPTO_LURES.iter().any(|kw| corpus.contains(*kw)) {
            score += 0.70;
            set_category("crypto_investment_scam", 5);
            symbols.push(GuardSymbol {
                layer: "L4_ai_phish".to_string(),
                name: "AI_CRYPTO_SCAM_LURE".to_string(),
                score: 7.0,
                fix: "Detected cryptocurrency seed-phrase or wallet-drainer scam language."
                    .to_string(),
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
