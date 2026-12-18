"""FastAPI Pydantic HTTP transport schemas mapped to/from application DTOs."""

from __future__ import annotations

from pydantic import BaseModel, Field

from src.application.dto.adjudication_dto import (
    AdjudicateEmailRequestDto,
    AdjudicateEmailResponseDto,
    HealthCheckResponseDto,
)


class AdjudicateEmailHttpRequest(BaseModel):
    quarantine_id: str
    workspace_id: str
    trust_tier: str = "T1"
    sender: str
    subject: str
    text_body: str = ""
    html_body: str = ""
    spam_score: float = 0.0
    ai_phish_score: float = 0.0
    ai_threat_category: str = "benign"
    triggered_symbols: list[str] = Field(default_factory=list)

    def to_dto(self) -> AdjudicateEmailRequestDto:
        return AdjudicateEmailRequestDto(
            quarantine_id=self.quarantine_id,
            workspace_id=self.workspace_id,
            trust_tier=self.trust_tier,
            sender=self.sender,
            subject=self.subject,
            text_body=self.text_body,
            html_body=self.html_body,
            spam_score=self.spam_score,
            ai_phish_score=self.ai_phish_score,
            ai_threat_category=self.ai_threat_category,
            triggered_symbols=list(self.triggered_symbols),
        )


class AdjudicateEmailHttpResponse(BaseModel):
    quarantine_id: str
    recommendation: str
    confidence: float
    provider: str
    explanation_en: str
    explanation_id: str
    risk_factors: list[str]

    @classmethod
    def from_dto(cls, dto: AdjudicateEmailResponseDto) -> "AdjudicateEmailHttpResponse":
        return cls(
            quarantine_id=dto.quarantine_id,
            recommendation=dto.recommendation,
            confidence=dto.confidence,
            provider=dto.provider,
            explanation_en=dto.explanation_en,
            explanation_id=dto.explanation_id,
            risk_factors=dto.risk_factors,
        )


class HealthCheckHttpResponse(BaseModel):
    service: str
    status: str

    @classmethod
    def from_dto(cls, dto: HealthCheckResponseDto) -> "HealthCheckHttpResponse":
        return cls(service=dto.service, status=dto.status)
