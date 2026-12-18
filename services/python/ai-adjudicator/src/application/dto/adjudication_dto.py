"""Application DTOs and domain mappers for quarantine adjudication."""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any

from src.domain.entities import AdjudicationVerdict, QuarantineMessage


@dataclass(frozen=True)
class AdjudicateEmailRequestDto:
    quarantine_id: str
    workspace_id: str
    sender: str
    subject: str
    trust_tier: str = "T1"
    text_body: str = ""
    html_body: str = ""
    spam_score: float = 0.0
    ai_phish_score: float = 0.0
    ai_threat_category: str = "benign"
    triggered_symbols: list[str] = field(default_factory=list)

    def to_domain(self) -> QuarantineMessage:
        return QuarantineMessage(
            quarantine_id=self.quarantine_id.strip(),
            workspace_id=self.workspace_id.strip(),
            trust_tier=self.trust_tier.strip() or "T1",
            sender=self.sender.strip(),
            subject=self.subject,
            text_body=self.text_body,
            html_body=self.html_body,
            spam_score=float(self.spam_score),
            ai_phish_score=float(self.ai_phish_score),
            ai_threat_category=self.ai_threat_category.strip() or "benign",
            triggered_symbols=tuple(self.triggered_symbols),
        )


@dataclass(frozen=True)
class AdjudicateEmailResponseDto:
    quarantine_id: str
    recommendation: str
    confidence: float
    provider: str
    explanation_en: str
    explanation_id: str
    risk_factors: list[str]

    @classmethod
    def from_domain(cls, verdict: AdjudicationVerdict) -> "AdjudicateEmailResponseDto":
        return cls(
            quarantine_id=verdict.quarantine_id,
            recommendation=verdict.recommendation.value,
            confidence=round(verdict.confidence, 2),
            provider=verdict.provider,
            explanation_en=verdict.explanation_en,
            explanation_id=verdict.explanation_id,
            risk_factors=list(verdict.risk_factors),
        )

    def to_dict(self) -> dict[str, Any]:
        return {
            "quarantine_id": self.quarantine_id,
            "recommendation": self.recommendation,
            "confidence": self.confidence,
            "provider": self.provider,
            "explanation_en": self.explanation_en,
            "explanation_id": self.explanation_id,
            "risk_factors": self.risk_factors,
        }


@dataclass(frozen=True)
class HealthCheckResponseDto:
    service: str = "ai-adjudicator"
    status: str = "ok"

    def to_dict(self) -> dict[str, str]:
        return {"service": self.service, "status": self.status}
