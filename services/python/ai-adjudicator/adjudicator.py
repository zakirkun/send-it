"""Send-It Phase 4 Async LLM Quarantine Adjudicator Core.

Evaluates gray-zone quarantined emails (AI score 0.55-0.84 or Rspamd 5.5-7.9)
off the synchronous hot path. Uses an OpenAI-compatible / Ollama / Gemini endpoint
when LLM_API_URL is configured, and falls back deterministically to contextual
bilingual (EN + Bahasa Indonesia) adjudication when offline.
"""

from __future__ import annotations

import json
import os
import urllib.request
from dataclasses import dataclass, field
from typing import Any


@dataclass
class AdjudicationInput:
    quarantine_id: str
    workspace_id: str
    trust_tier: str
    sender: str
    subject: str
    text_body: str = ""
    html_body: str = ""
    spam_score: float = 0.0
    ai_phish_score: float = 0.0
    ai_threat_category: str = "benign"
    triggered_symbols: list[str] = field(default_factory=list)


@dataclass
class AdjudicationOutput:
    quarantine_id: str
    recommendation: str  # release | block | escalate
    confidence: float
    provider: str  # llm_remote | contextual_fallback
    explanation_en: str
    explanation_id: str
    risk_factors: list[str]

    def to_dict(self) -> dict[str, Any]:
        return {
            "quarantine_id": self.quarantine_id,
            "recommendation": self.recommendation,
            "confidence": round(self.confidence, 2),
            "provider": self.provider,
            "explanation_en": self.explanation_en,
            "explanation_id": self.explanation_id,
            "risk_factors": self.risk_factors,
        }


HIGH_RISK_SIGNALS = (
    "apk",
    "seed phrase",
    "perubahan tarif",
    "rekening anda terblokir",
    "verify your account immediately",
    "masukkan pin",
    "wire transfer",
)

BENIGN_TRANSACTIONAL_CUES = (
    "invoice",
    "receipt",
    "faktur",
    "verification code",
    "kode otp",
    "reset password",
    "order confirmation",
)


def adjudicate_deterministic(req: AdjudicationInput) -> AdjudicationOutput:
    corpus = f"{req.sender} {req.subject} {req.text_body} {req.html_body}".lower()
    risk_factors: list[str] = []

    if req.ai_phish_score >= 0.75:
        risk_factors.append(f"High L4 phishing probability ({req.ai_phish_score:.2f}: {req.ai_threat_category})")
    if req.spam_score >= 7.0:
        risk_factors.append(f"Elevated L3 outbound spam score ({req.spam_score:.1f})")
    for sig in HIGH_RISK_SIGNALS:
        if sig in corpus:
            risk_factors.append(f"Detected high-risk lure phrase: '{sig}'")
    if req.trust_tier in ("T0", "T1"):
        risk_factors.append(f"Sender workspace is in low-trust tier ({req.trust_tier})")

    benign_matches = sum(1 for cue in BENIGN_TRANSACTIONAL_CUES if cue in corpus)

    if len(risk_factors) >= 2 or req.ai_phish_score >= 0.78 or any("lure phrase" in r for r in risk_factors):
        return AdjudicationOutput(
            quarantine_id=req.quarantine_id,
            recommendation="block",
            confidence=min(0.96, max(0.75, req.ai_phish_score + 0.12)),
            provider="contextual_fallback",
            explanation_en=(
                "High likelihood of outbound phishing/scam abuse. Recommend confirming permanent BLOCK "
                "to protect Send-It egress IP reputation."
            ),
            explanation_id=(
                "Indikasi kuat phishing/penipuan keluar. Disarankan konfirmasi BLOKIR permanen "
                "untuk melindungi reputasi IP egress Send-It."
            ),
            risk_factors=risk_factors,
        )

    if benign_matches > 0 and req.ai_phish_score < 0.55 and req.spam_score < 6.5 and req.trust_tier not in ("T0",):
        return AdjudicationOutput(
            quarantine_id=req.quarantine_id,
            recommendation="release",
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
            risk_factors=risk_factors,
        )

    return AdjudicationOutput(
        quarantine_id=req.quarantine_id,
        recommendation="escalate",
        confidence=0.62,
        provider="contextual_fallback",
        explanation_en=(
            "Ambiguous gray-zone signals detected. Escalate to Trust & Safety analyst for manual confirmation."
        ),
        explanation_id=(
            "Terdeteksi sinyal abu-abu yang belum konklusif. Eskalasi ke analis Trust & Safety untuk tinjauan manual."
        ),
        risk_factors=risk_factors or ["Moderate gray-zone Guard threshold crossed"],
    )


def adjudicate(req: AdjudicationInput) -> AdjudicationOutput:
    """Calls an external OpenAI-compatible LLM when LLM_API_URL is set, otherwise runs deterministic fallback."""
    llm_url = os.getenv("LLM_API_URL", "").strip()
    llm_key = os.getenv("LLM_API_KEY", "").strip()
    llm_model = os.getenv("LLM_MODEL", "gpt-4o-mini").strip()

    if not llm_url:
        return adjudicate_deterministic(req)

    prompt = (
        "You are Send-It's Trust & Safety Email Adjudicator. Classify this quarantined outbound email. "
        "Return strict JSON with keys: recommendation (release|block|escalate), confidence (0..1), "
        "explanation_en, explanation_id, risk_factors (array of strings).\n\n"
        f"Tier: {req.trust_tier}\nFrom: {req.sender}\nSubject: {req.subject}\n"
        f"SpamScore: {req.spam_score}\nAIPhishScore: {req.ai_phish_score} ({req.ai_threat_category})\n"
        f"Text: {req.text_body[:1500]}"
    )

    body = json.dumps({
        "model": llm_model,
        "temperature": 0.1,
        "response_format": {"type": "json_object"},
        "messages": [{"role": "user", "content": prompt}],
    }).encode("utf-8")

    headers = {"Content-Type": "application/json"}
    if llm_key:
        headers["Authorization"] = f"Bearer {llm_key}"

    try:
        http_req = urllib.request.Request(llm_url, data=body, headers=headers, method="POST")
        with urllib.request.urlopen(http_req, timeout=8) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
        content = payload["choices"][0]["message"]["content"]
        parsed = json.loads(content)
        rec = str(parsed.get("recommendation", "escalate")).lower()
        if rec not in ("release", "block", "escalate"):
            rec = "escalate"
        return AdjudicationOutput(
            quarantine_id=req.quarantine_id,
            recommendation=rec,
            confidence=float(parsed.get("confidence", 0.7)),
            provider="llm_remote",
            explanation_en=str(parsed.get("explanation_en", "")),
            explanation_id=str(parsed.get("explanation_id", "")),
            risk_factors=list(parsed.get("risk_factors", [])),
        )
    except Exception:
        # Always degrade safely to deterministic adjudication if remote LLM is unreachable
        return adjudicate_deterministic(req)
