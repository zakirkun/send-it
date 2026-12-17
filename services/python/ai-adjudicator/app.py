from __future__ import annotations

from fastapi import FastAPI
from pydantic import BaseModel, Field

from adjudicator import AdjudicationInput, adjudicate

app = FastAPI(
    title="Send-It Async AI Quarantine Adjudicator",
    version="1.0.0",
)


class AdjudicateRequest(BaseModel):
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


@app.get("/healthz")
def healthz() -> dict[str, str]:
    return {"service": "ai-adjudicator", "status": "ok"}


@app.post("/internal/v1/adjudicate")
def adjudicate_endpoint(req: AdjudicateRequest) -> dict[str, object]:
    result = adjudicate(
        AdjudicationInput(
            quarantine_id=req.quarantine_id,
            workspace_id=req.workspace_id,
            trust_tier=req.trust_tier,
            sender=req.sender,
            subject=req.subject,
            text_body=req.text_body,
            html_body=req.html_body,
            spam_score=req.spam_score,
            ai_phish_score=req.ai_phish_score,
            ai_threat_category=req.ai_threat_category,
            triggered_symbols=req.triggered_symbols,
        )
    )
    return result.to_dict()
