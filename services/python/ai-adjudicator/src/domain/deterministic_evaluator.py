"""Deterministic bilingual (EN + Bahasa Indonesia) quarantine threat evaluator.

Executes with zero network I/O and serves as both the offline baseline and
the fail-safe fallback when an external LLM gateway is unreachable.
"""

from __future__ import annotations

import re

from src.domain.entities import AdjudicationVerdict, QuarantineMessage, Recommendation

_HTML_TAG_RE = re.compile(r"<[^>]+>")
_APK_LURE_RE = re.compile(
    r"(?:\.apk\b|\b(?:download|instal|install|file|aplikasi)\s+apk\b|\bapk\s+(?:undangan|resi|tilang|faktur)\b)",
    re.IGNORECASE,
)

HIGH_RISK_SIGNALS: tuple[str, ...] = (
    "seed phrase",
    "perubahan tarif",
    "rekening anda terblokir",
    "verify your account immediately",
    "masukkan pin",
    "wire transfer",
)

BENIGN_TRANSACTIONAL_CUES: tuple[str, ...] = (
    "invoice",
    "receipt",
    "faktur",
    "verification code",
    "kode otp",
    "reset password",
    "order confirmation",
)


HARD_THREAT_SYMBOLS: frozenset[str] = frozenset(
    {
        "THREAT_INTEL_MALICIOUS_URL",
        "MALWARE_ATTACHMENT",
        "CLAMAV_VIRUS",
        "ATTACHMENT_SIZE_EXCEEDED",
        "URL_SHORTENER_ABUSE",
        "AI_PHISHING_HIGH",
        "HTML_HIDDEN_TEXT",
    }
)


class DeterministicAdjudicator:
    """Domain service classifying gray-zone quarantined outbound emails."""

    def evaluate(self, message: QuarantineMessage) -> AdjudicationVerdict:
        visible_html = _HTML_TAG_RE.sub(" ", message.html_body or "")
        corpus = f"{message.sender} {message.subject} {message.text_body} {visible_html}".lower()
        risk_factors: list[str] = []

        hard_symbols = [
            sym for sym in (message.triggered_symbols or ()) if sym.upper() in HARD_THREAT_SYMBOLS
        ]
        if hard_symbols:
            risk_factors.append(f"Hard Guard threat symbols triggered: {', '.join(hard_symbols)}")

        if message.ai_phish_score >= 0.75:
            risk_factors.append(
                f"High L4 phishing probability ({message.ai_phish_score:.2f}: {message.ai_threat_category})"
            )
        if message.spam_score >= 7.0:
            risk_factors.append(f"Elevated L3 outbound spam score ({message.spam_score:.1f})")
        if _APK_LURE_RE.search(corpus):
            risk_factors.append("Detected high-risk lure phrase: 'malicious .apk lure'")
        for signal in HIGH_RISK_SIGNALS:
            if signal in corpus:
                risk_factors.append(f"Detected high-risk lure phrase: '{signal}'")
        if message.trust_tier in ("T0", "T1"):
            risk_factors.append(f"Sender workspace is in low-trust tier ({message.trust_tier})")

        benign_matches = sum(1 for cue in BENIGN_TRANSACTIONAL_CUES if cue in corpus)

        if (
            len(risk_factors) >= 2
            or message.ai_phish_score >= 0.78
            or any("lure phrase" in factor for factor in risk_factors)
            or any(sym.upper() in ("THREAT_INTEL_MALICIOUS_URL", "MALWARE_ATTACHMENT", "CLAMAV_VIRUS") for sym in hard_symbols)
        ):
            return AdjudicationVerdict(
                quarantine_id=message.quarantine_id,
                recommendation=Recommendation.BLOCK,
                confidence=min(0.96, max(0.75, message.ai_phish_score + 0.12)),
                provider="contextual_fallback",
                explanation_en=(
                    "High likelihood of outbound phishing/scam abuse. Recommend confirming permanent BLOCK "
                    "to protect Send-It egress IP reputation."
                ),
                explanation_id=(
                    "Indikasi kuat phishing/penipuan keluar. Disarankan konfirmasi BLOKIR permanen "
                    "untuk melindungi reputasi IP egress Send-It."
                ),
                risk_factors=tuple(risk_factors),
            )

        if (
            benign_matches > 0
            and not hard_symbols
            and message.ai_phish_score < 0.55
            and message.spam_score < 6.5
            and message.trust_tier not in ("T0",)
        ):
            return AdjudicationVerdict(
                quarantine_id=message.quarantine_id,
                recommendation=Recommendation.RELEASE,
                confidence=0.84,
                provider="contextual_fallback",
                explanation_en=(
                    "Content matches legitimate transactional context with low phishing risk. "
                    "Safe to release to MTA queue."
                ),
                explanation_id=(
                    "Konten sesuai pola email transaksional sah dengan risiko phishing rendah. "
                    "Aman untuk dilepas ke antrean pengiriman MTA."
                ),
                risk_factors=tuple(risk_factors),
            )

        return AdjudicationVerdict(
            quarantine_id=message.quarantine_id,
            recommendation=Recommendation.ESCALATE,
            confidence=0.62,
            provider="contextual_fallback",
            explanation_en=(
                "Ambiguous gray-zone signals detected. Escalate to Trust & Safety analyst for manual confirmation."
            ),
            explanation_id=(
                "Terdeteksi sinyal abu-abu yang belum konklusif. Eskalasi ke analis Trust & Safety untuk tinjauan manual."
            ),
            risk_factors=tuple(risk_factors or ["Moderate gray-zone Guard threshold crossed"]),
        )
