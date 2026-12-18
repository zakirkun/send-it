use crate::domain::entities::{
    EmailEvaluationTarget, GuardSymbol, SpamScanResult, StreamType,
};
use crate::domain::ports::{BoxFuture, SpamScanner};
use serde::Deserialize;
use std::time::{Duration, SystemTime, UNIX_EPOCH};
use tracing::warn;

const URL_SHORTENERS: &[&str] = &[
    "bit.ly",
    "tinyurl.com",
    "t.co",
    "s.id",
    "cutt.ly",
    "rb.gy",
    "shorturl.at",
];

/// Sample known-malicious indicator hosts (production syncs URLhaus / PhishTank / Spamhaus DBL).
const THREAT_INTEL_HOSTS: &[&str] = &[
    "phish-login-verify.example",
    "bca-verifikasi-tarif.xyz",
    "kurir-paket-resi.top",
    "malware-drop.invalid",
    "claim-wallet-airdrop.ru",
];

const DANGEROUS_EXTENSIONS: &[&str] = &[
    ".apk", ".exe", ".scr", ".bat", ".cmd", ".js", ".vbs", ".msi", ".ps1", ".hta", ".iso", ".img",
    ".lnk", ".jar", ".dll", ".docm", ".xlsm", ".pptm", ".svg", ".html", ".htm", ".com", ".pif",
    ".reg", ".wsf",
];

pub struct RspamdSpamScanner {
    rspamd_url: Option<String>,
    http: reqwest::Client,
}

#[derive(Deserialize)]
struct RspamdResponse {
    #[serde(default)]
    score: f32,
    #[serde(default)]
    symbols: std::collections::HashMap<String, RspamdSymbol>,
}

#[derive(Deserialize)]
struct RspamdSymbol {
    #[serde(default)]
    score: f32,
    #[serde(default)]
    description: Option<String>,
}

impl RspamdSpamScanner {
    pub fn new(rspamd_url: Option<String>) -> Self {
        let http = reqwest::Client::builder()
            .timeout(Duration::from_millis(500))
            .build()
            .unwrap_or_else(|_| reqwest::Client::new());
        Self { rspamd_url, http }
    }

    async fn evaluate_internal(&self, target: &EmailEvaluationTarget) -> SpamScanResult {
        let mut score: f32 = 0.0;
        let mut malware_detected = false;
        let mut threat_url_hits = 0usize;
        let mut symbols = Vec::new();

        // 1. Optional live Rspamd outbound check (/checkv2) with fast timeout & graceful fallback
        if let Some(ref base_url) = self.rspamd_url {
            if let Some(rspamd_res) = self.query_rspamd(base_url, target).await {
                score += rspamd_res.score.max(0.0);
                for (name, sym) in rspamd_res.symbols {
                    if sym.score >= 1.0 {
                        symbols.push(GuardSymbol {
                            layer: "L3_rspamd".to_string(),
                            name,
                            score: sym.score,
                            fix: sym.description.unwrap_or_else(|| {
                                "Review Rspamd outbound rule trigger.".to_string()
                            }),
                        });
                    }
                }
            }
        }

        // 2. MIME & Formatting Heuristics
        let html_lower = target.html.to_lowercase();
        if !target.html.trim().is_empty() && target.text.trim().is_empty() {
            score += 1.2;
            symbols.push(GuardSymbol {
                layer: "L3_spam".to_string(),
                name: "MISSING_TEXT_PART".to_string(),
                score: 1.2,
                fix: "Include a plain-text body alongside HTML to improve inbox placement."
                    .to_string(),
            });
        }

        // 3. Subject Spam Patterns (Excessive CAPS or repeated exclamation marks)
        let alpha_chars: Vec<char> = target
            .subject
            .chars()
            .filter(|c| c.is_alphabetic())
            .collect();
        let upper_chars = alpha_chars.iter().filter(|c| c.is_uppercase()).count();
        if alpha_chars.len() >= 10 && (upper_chars as f32 / alpha_chars.len() as f32) > 0.65 {
            score += 1.8;
            symbols.push(GuardSymbol {
                layer: "L3_spam".to_string(),
                name: "SUBJ_EXCESS_CAPS".to_string(),
                score: 1.8,
                fix: "Avoid writing the majority of the subject line in ALL CAPS.".to_string(),
            });
        }
        if target.subject.contains("!!!") || target.subject.contains("$$$") {
            score += 1.5;
            symbols.push(GuardSymbol {
                layer: "L3_spam".to_string(),
                name: "SUBJ_SPAM_PUNCTUATION".to_string(),
                score: 1.5,
                fix: "Remove repeated exclamation or currency symbols from the subject."
                    .to_string(),
            });
        }

        // 4. Broadcast RFC 8058 One-Click Unsubscribe Compliance Check
        if target.stream_type == StreamType::Broadcast {
            let has_list_unsub = target
                .headers
                .keys()
                .any(|k| k.eq_ignore_ascii_case("List-Unsubscribe"));
            let has_list_unsub_post = target.headers.iter().any(|(k, v)| {
                k.eq_ignore_ascii_case("List-Unsubscribe-Post")
                    && v.to_lowercase().contains("list-unsubscribe=one-click")
            });
            let has_body_unsub = html_lower.contains("unsubscribe")
                || html_lower.contains("berhenti berlangganan")
                || target.text.to_lowercase().contains("unsubscribe");

            if !has_list_unsub || !has_list_unsub_post {
                score += 2.8;
                symbols.push(GuardSymbol {
                    layer: "L3_compliance".to_string(),
                    name: "MISSING_RFC8058_UNSUBSCRIBE".to_string(),
                    score: 2.8,
                    fix: "Add List-Unsubscribe and List-Unsubscribe-Post: List-Unsubscribe=One-Click headers (required by Gmail/Yahoo/Outlook for bulk mail)."
                        .to_string(),
                });
            }
            if !has_body_unsub {
                score += 1.5;
                symbols.push(GuardSymbol {
                    layer: "L3_compliance".to_string(),
                    name: "MISSING_UNSUBSCRIBE_LINK".to_string(),
                    score: 1.5,
                    fix: "Include a clear unsubscribe link in the broadcast email footer."
                        .to_string(),
                });
            }
        }

        // 5. URL Reputation, Shorteners & Hidden Text
        let combined_body = format!("{} {}", target.html, target.text).to_lowercase();
        for shortener in URL_SHORTENERS {
            if combined_body.contains(&format!("http://{}", shortener))
                || combined_body.contains(&format!("https://{}", shortener))
                || combined_body.contains(&format!("http://www.{}", shortener))
                || combined_body.contains(&format!("https://www.{}", shortener))
            {
                score += 2.5;
                symbols.push(GuardSymbol {
                    layer: "L3_url_intel".to_string(),
                    name: "URL_SHORTENER_ABUSE".to_string(),
                    score: 2.5,
                    fix: format!(
                        "Replace public shortener ({}) with your own verified tracking domain.",
                        shortener
                    ),
                });
                break;
            }
        }

        for bad_host in THREAT_INTEL_HOSTS {
            if combined_body.contains(bad_host) {
                threat_url_hits += 1;
                score += 10.0;
                symbols.push(GuardSymbol {
                    layer: "L3_url_intel".to_string(),
                    name: "THREAT_INTEL_MALICIOUS_URL".to_string(),
                    score: 10.0,
                    fix: format!(
                        "Remove malicious URL host '{}' flagged by threat intelligence.",
                        bad_host
                    ),
                });
            }
        }

        let compact_html: String = html_lower
            .chars()
            .filter(|c| !c.is_ascii_whitespace())
            .collect();
        if compact_html.contains("font-size:0")
            || compact_html.contains("display:none")
            || compact_html.contains("visibility:hidden")
            || compact_html.contains("opacity:0;")
            || compact_html.contains("opacity:0\"")
        {
            score += 2.0;
            symbols.push(GuardSymbol {
                layer: "L3_spam".to_string(),
                name: "HTML_HIDDEN_TEXT".to_string(),
                score: 2.0,
                fix: "Remove hidden zero-size, display:none, visibility:hidden, or zero-opacity text blocks used by spam obfuscators."
                    .to_string(),
            });
        }

        // 6. Attachment Malware / Executable Extension, MIME & 25MB Size Check
        const MAX_TOTAL_ATTACHMENT_BYTES: usize = 25 * 1024 * 1024;
        let mut total_attachment_bytes: usize = 0;
        for att in &target.attachments {
            total_attachment_bytes = total_attachment_bytes.saturating_add(att.size_bytes);
            let fname_lower = att.filename.to_lowercase();
            let ct_lower = att.content_type.to_lowercase();
            let dangerous_mime = ct_lower.contains("android.package-archive")
                || ct_lower.contains("x-msdownload")
                || ct_lower.contains("x-dosexec")
                || ct_lower.contains("x-sh")
                || ct_lower.contains("x-ms-shortcut")
                || ct_lower.contains("java-archive")
                || ct_lower.contains("text/html")
                || ct_lower.contains("image/svg+xml");
            if DANGEROUS_EXTENSIONS
                .iter()
                .any(|ext| fname_lower.ends_with(ext))
                || dangerous_mime
            {
                malware_detected = true;
                score += 12.0;
                symbols.push(GuardSymbol {
                    layer: "L3_malware".to_string(),
                    name: "DANGEROUS_ATTACHMENT_BLOCKED".to_string(),
                    score: 12.0,
                    fix: format!(
                        "Remove executable/APK attachment '{}' ({}); banned by Send-It security policy.",
                        att.filename,
                        if att.content_type.is_empty() {
                            "unknown MIME"
                        } else {
                            &att.content_type
                        }
                    ),
                });
            }
        }
        if total_attachment_bytes > MAX_TOTAL_ATTACHMENT_BYTES {
            score += 12.0;
            symbols.push(GuardSymbol {
                layer: "L3_spam".to_string(),
                name: "ATTACHMENT_SIZE_LIMIT_EXCEEDED".to_string(),
                score: 12.0,
                fix: "Total attachment payload exceeds the 25 MB limit; host large files externally."
                    .to_string(),
            });
        }

        SpamScanResult {
            score: (score * 10.0).round() / 10.0,
            malware_detected,
            threat_url_hits,
            symbols,
        }
    }

    async fn query_rspamd(
        &self,
        base_url: &str,
        target: &EmailEvaluationTarget,
    ) -> Option<RspamdResponse> {
        let settings_id = match target.stream_type {
            StreamType::Transactional => "tx_outbound",
            StreamType::Broadcast => "mkt_outbound",
        };
        let sanitize = |s: &str| s.replace(['\r', '\n'], " ");
        let ts = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map(|d| d.as_secs())
            .unwrap_or(0);
        let boundary = format!("sendit-guard-{}", ts);
        let mut mime = format!(
            "From: {}\r\nTo: {}\r\nSubject: {}\r\nDate: Thu, 01 Jan 1970 00:00:00 +0000\r\nMessage-ID: <guard-{}@send-it.internal>\r\nMIME-Version: 1.0\r\n",
            sanitize(&target.from),
            sanitize(&target.to.join(", ")),
            sanitize(&target.subject),
            ts
        );
        if !target.html.trim().is_empty() && !target.text.trim().is_empty() {
            mime.push_str(&format!(
                "Content-Type: multipart/alternative; boundary=\"{}\"\r\n\r\n--{}\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n{}\r\n--{}\r\nContent-Type: text/html; charset=utf-8\r\n\r\n{}\r\n--{}--\r\n",
                boundary, boundary, target.text, boundary, target.html, boundary
            ));
        } else if !target.html.trim().is_empty() {
            mime.push_str(&format!(
                "Content-Type: text/html; charset=utf-8\r\n\r\n{}\r\n",
                target.html
            ));
        } else {
            mime.push_str(&format!(
                "Content-Type: text/plain; charset=utf-8\r\n\r\n{}\r\n",
                target.text
            ));
        }
        let url = format!("{}/checkv2", base_url.trim_end_matches('/'));
        let resp = match self
            .http
            .post(&url)
            .header("Settings-ID", settings_id)
            .body(mime)
            .send()
            .await
        {
            Ok(r) => r,
            Err(err) => {
                warn!(%url, %err, "rspamd L3 outbound check failed; degrading to local heuristics");
                return None;
            }
        };
        if !resp.status().is_success() {
            warn!(%url, status = %resp.status(), "rspamd returned non-2xx; degrading to local heuristics");
            return None;
        }
        match resp.json::<RspamdResponse>().await {
            Ok(parsed) => Some(parsed),
            Err(err) => {
                warn!(%url, %err, "failed to parse rspamd JSON response");
                None
            }
        }
    }
}

impl SpamScanner for RspamdSpamScanner {
    fn scan<'a>(&'a self, target: &'a EmailEvaluationTarget) -> BoxFuture<'a, SpamScanResult> {
        Box::pin(self.evaluate_internal(target))
    }
}
