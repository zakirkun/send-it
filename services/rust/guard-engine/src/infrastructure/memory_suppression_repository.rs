use crate::domain::entities::{extract_email_address, RecipientHygiene};
use crate::domain::ports::SuppressionRepository;
use std::collections::HashSet;
use std::sync::RwLock;

/// Curated baseline of common Disposable Email Address (DEA) domains.
/// Production syncs 50k+ domains into Valkey `threat:dea:domains`.
const DEA_DOMAINS: &[&str] = &[
    "mailinator.com",
    "guerrillamail.com",
    "guerrillamail.net",
    "10minutemail.com",
    "tempmail.com",
    "temp-mail.org",
    "yopmail.com",
    "throwawaymail.com",
    "sharklasers.com",
    "getnada.com",
    "trashmail.com",
    "maildrop.cc",
    "dispostable.com",
    "fakeinbox.com",
    "moakt.com",
    "emailondeck.com",
    "mintemail.com",
    "burnermail.io",
    "tempmailo.com",
    "mohmal.com",
];

const ROLE_PREFIXES: &[&str] = &[
    "admin",
    "abuse",
    "postmaster",
    "hostmaster",
    "noreply",
    "no-reply",
    "support",
    "info",
    "sales",
    "billing",
    "security",
    "webmaster",
];

const TYPO_DOMAINS: &[(&str, &str)] = &[
    ("gmial.com", "gmail.com"),
    ("gmal.com", "gmail.com"),
    ("gamil.com", "gmail.com"),
    ("gmail.co", "gmail.com"),
    ("yaho.com", "yahoo.com"),
    ("yahooo.com", "yahoo.com"),
    ("hotmial.com", "hotmail.com"),
    ("outlok.com", "outlook.com"),
    ("iclod.com", "icloud.com"),
];

pub struct InMemorySuppressionRepository {
    dea_domains: HashSet<String>,
    role_prefixes: HashSet<String>,
    /// Key format: "{workspace_id}:{lowercase_email}" or "global:{lowercase_email}"
    suppressions: RwLock<HashSet<String>>,
}

impl Default for InMemorySuppressionRepository {
    fn default() -> Self {
        Self::new()
    }
}

impl InMemorySuppressionRepository {
    pub fn new() -> Self {
        let dea_domains = DEA_DOMAINS.iter().map(|s| s.to_string()).collect();
        let role_prefixes = ROLE_PREFIXES.iter().map(|s| s.to_string()).collect();

        let mut initial_suppressions = HashSet::new();
        // Gate synthetic .test suppressions behind cfg(test) or explicit SENDIT_ENV=development (S3-08).
        let seed_dev = cfg!(test)
            || std::env::var("SENDIT_ENV")
                .map(|v| v.eq_ignore_ascii_case("development"))
                .unwrap_or(false);
        if seed_dev {
            initial_suppressions.insert("global:spamtrap@invalid.send-it.test".to_string());
            initial_suppressions.insert("global:bounced@invalid.send-it.test".to_string());
        }

        Self {
            dea_domains,
            role_prefixes,
            suppressions: RwLock::new(initial_suppressions),
        }
    }
}

impl SuppressionRepository for InMemorySuppressionRepository {
    fn add_suppression(&self, workspace_id: &str, email: &str) {
        let normalized = extract_email_address(email).to_lowercase();
        if normalized.is_empty() {
            return;
        }
        let key = format!("{}:{}", workspace_id.trim(), normalized);
        if let Ok(mut guard) = self.suppressions.write() {
            guard.insert(key);
        }
    }

    fn remove_suppression(&self, workspace_id: &str, email: &str) -> bool {
        let normalized = extract_email_address(email).to_lowercase();
        if normalized.is_empty() {
            return false;
        }
        let key = format!("{}:{}", workspace_id.trim(), normalized);
        if let Ok(mut guard) = self.suppressions.write() {
            return guard.remove(&key);
        }
        false
    }

    fn list_suppressions(&self, workspace_id: &str) -> Vec<String> {
        let prefix = format!("{}:", workspace_id);
        self.suppressions
            .read()
            .map(|guard| {
                guard
                    .iter()
                    .filter_map(|k| k.strip_prefix(&prefix).map(|s| s.to_string()))
                    .collect()
            })
            .unwrap_or_default()
    }

    fn check_recipient(&self, workspace_id: &str, raw_email: &str) -> RecipientHygiene {
        let normalized = extract_email_address(raw_email).to_lowercase();
        let parts: Vec<&str> = normalized.split('@').collect();
        let syntax_valid = parts.len() == 2
            && !parts[0].is_empty()
            && !parts[1].is_empty()
            && parts[1].contains('.')
            && !parts[1].starts_with('.')
            && !parts[1].ends_with('.')
            && !parts[1].contains("..")
            && !normalized.contains(' ')
            && !normalized.contains('\r')
            && !normalized.contains('\n');

        if !syntax_valid {
            return RecipientHygiene {
                email: normalized,
                syntax_valid: false,
                is_suppressed: false,
                is_disposable: false,
                is_role_account: false,
                did_you_mean: None,
            };
        }

        let local = parts[0];
        let domain = parts[1];

        let is_suppressed = self
            .suppressions
            .read()
            .map(|s| {
                s.contains(&format!("{}:{}", workspace_id, normalized))
                    || s.contains(&format!("global:{}", normalized))
            })
            .unwrap_or(false);

        let is_disposable = self.dea_domains.contains(domain);
        let is_role_account = self.role_prefixes.contains(local);
        let did_you_mean = TYPO_DOMAINS
            .iter()
            .find(|(typo, _)| *typo == domain)
            .map(|(_, fix)| format!("{}@{}", local, fix));

        RecipientHygiene {
            email: normalized,
            syntax_valid,
            is_suppressed,
            is_disposable,
            is_role_account,
            did_you_mean,
        }
    }
}
