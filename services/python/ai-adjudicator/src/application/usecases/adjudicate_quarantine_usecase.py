"""Use case: Adjudicate a gray-zone quarantined outbound email."""

from __future__ import annotations

import logging

from src.application.dto.adjudication_dto import (
    AdjudicateEmailRequestDto,
    AdjudicateEmailResponseDto,
)
from src.domain.deterministic_evaluator import DeterministicAdjudicator
from src.domain.ports import RemoteAdjudicatorPort

logger = logging.getLogger("sendit.ai_adjudicator")


class AdjudicateQuarantineUseCase:
    """Coordinates remote LLM adjudication with deterministic fail-safe fallback."""

    def __init__(
        self,
        deterministic_evaluator: DeterministicAdjudicator,
        remote_adjudicator: RemoteAdjudicatorPort | None = None,
    ) -> None:
        self._deterministic = deterministic_evaluator
        self._remote = remote_adjudicator

    def execute(self, request: AdjudicateEmailRequestDto) -> AdjudicateEmailResponseDto:
        message = request.to_domain()

        if self._remote is not None and self._remote.is_enabled():
            try:
                verdict = self._remote.evaluate(message)
                return AdjudicateEmailResponseDto.from_domain(verdict)
            except Exception as exc:
                logger.warning(
                    "remote LLM adjudication failed; falling back to deterministic evaluator: %s",
                    exc,
                )

        verdict = self._deterministic.evaluate(message)
        return AdjudicateEmailResponseDto.from_domain(verdict)
