"""OpenAI-compatible / Ollama / Gemini HTTP adapter implementing RemoteAdjudicatorPort."""

from __future__ import annotations

import json
import urllib.request

from src.domain.entities import AdjudicationVerdict, QuarantineMessage, Recommendation
from src.infrastructure.config import AdjudicatorConfig


class OpenAICompatibleAdjudicator:
    """Infrastructure adapter communicating with an external LLM endpoint."""

    def __init__(self, config: AdjudicatorConfig) -> None:
        self._config = config

    def is_enabled(self) -> bool:
        return bool(self._config.llm_api_url)

    def evaluate(self, message: QuarantineMessage) -> AdjudicationVerdict:
        prompt = (
            "You are Send-It's Trust & Safety Email Adjudicator. Classify this quarantined outbound email. "
            "Return strict JSON with keys: recommendation (release|block|escalate), confidence (0..1), "
            "explanation_en, explanation_id, risk_factors (array of strings).\n\n"
            f"Tier: {message.trust_tier}\nFrom: {message.sender}\nSubject: {message.subject}\n"
            f"SpamScore: {message.spam_score}\nAIPhishScore: {message.ai_phish_score} ({message.ai_threat_category})\n"
            f"Text: {message.text_body[:1500]}"
        )

        body = json.dumps(
            {
                "model": self._config.llm_model,
                "temperature": 0.1,
                "response_format": {"type": "json_object"},
                "messages": [{"role": "user", "content": prompt}],
            }
        ).encode("utf-8")

        headers = {"Content-Type": "application/json"}
        if self._config.llm_api_key:
            headers["Authorization"] = f"Bearer {self._config.llm_api_key}"

        http_req = urllib.request.Request(
            self._config.llm_api_url,
            data=body,
            headers=headers,
            method="POST",
        )
        with urllib.request.urlopen(http_req, timeout=self._config.request_timeout_seconds) as resp:
            payload = json.loads(resp.read().decode("utf-8"))

        content = payload["choices"][0]["message"]["content"]
        parsed = json.loads(content)

        return AdjudicationVerdict(
            quarantine_id=message.quarantine_id,
            recommendation=Recommendation.parse(parsed.get("recommendation", "escalate")),
            confidence=float(parsed.get("confidence", 0.7)),
            provider="llm_remote",
            explanation_en=str(parsed.get("explanation_en", "")),
            explanation_id=str(parsed.get("explanation_id", "")),
            risk_factors=tuple(str(item) for item in parsed.get("risk_factors", [])),
        )
