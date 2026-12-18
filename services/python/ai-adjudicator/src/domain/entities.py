"""Pure domain entities and value objects for quarantine adjudication."""

from __future__ import annotations

from dataclasses import dataclass, field
from enum import Enum


class Recommendation(str, Enum):
    RELEASE = "release"
    BLOCK = "block"
    ESCALATE = "escalate"

    @classmethod
    def parse(cls, value: str) -> "Recommendation":
        normalized = str(value).strip().lower()
        for member in cls:
            if member.value == normalized:
                return member
        return cls.ESCALATE


@dataclass(frozen=True)
class QuarantineMessage:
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
    triggered_symbols: tuple[str, ...] = field(default_factory=tuple)


@dataclass(frozen=True)
class AdjudicationVerdict:
    quarantine_id: str
    recommendation: Recommendation
    confidence: float
    provider: str  # llm_remote | contextual_fallback
    explanation_en: str
    explanation_id: str
    risk_factors: tuple[str, ...] = field(default_factory=tuple)
