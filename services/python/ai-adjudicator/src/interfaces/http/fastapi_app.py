"""FastAPI HTTP router exposing health and internal adjudication endpoints."""

from __future__ import annotations

from fastapi import FastAPI

from src.application.dto.adjudication_dto import HealthCheckResponseDto
from src.application.usecases.adjudicate_quarantine_usecase import AdjudicateQuarantineUseCase
from src.interfaces.http.container import build_adjudicate_quarantine_usecase
from src.interfaces.http.schemas import (
    AdjudicateEmailHttpRequest,
    AdjudicateEmailHttpResponse,
    HealthCheckHttpResponse,
)


def create_app(usecase: AdjudicateQuarantineUseCase | None = None) -> FastAPI:
    adjudicate_usecase = usecase or build_adjudicate_quarantine_usecase()
    application = FastAPI(
        title="Send-It Async AI Quarantine Adjudicator",
        version="1.0.0",
    )

    @application.get("/healthz", response_model=HealthCheckHttpResponse)
    def healthz() -> HealthCheckHttpResponse:
        return HealthCheckHttpResponse.from_dto(HealthCheckResponseDto())

    @application.post("/internal/v1/adjudicate", response_model=AdjudicateEmailHttpResponse)
    def adjudicate_endpoint(req: AdjudicateEmailHttpRequest) -> AdjudicateEmailHttpResponse:
        result_dto = adjudicate_usecase.execute(req.to_dto())
        return AdjudicateEmailHttpResponse.from_dto(result_dto)

    return application
