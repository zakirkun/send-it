"""Dependency injection composition helper for the AI Adjudicator service."""

from __future__ import annotations

from src.application.usecases.adjudicate_quarantine_usecase import AdjudicateQuarantineUseCase
from src.domain.deterministic_evaluator import DeterministicAdjudicator
from src.infrastructure.config import AdjudicatorConfig
from src.infrastructure.openai_compatible_adjudicator import OpenAICompatibleAdjudicator


def build_adjudicate_quarantine_usecase(
    config: AdjudicatorConfig | None = None,
) -> AdjudicateQuarantineUseCase:
    resolved = config if config is not None else AdjudicatorConfig.from_env()
    deterministic = DeterministicAdjudicator()
    remote = OpenAICompatibleAdjudicator(resolved)
    return AdjudicateQuarantineUseCase(
        deterministic_evaluator=deterministic,
        remote_adjudicator=remote,
    )
