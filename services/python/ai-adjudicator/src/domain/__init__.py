"""Domain layer for quarantine email adjudication."""

from src.domain.deterministic_evaluator import DeterministicAdjudicator
from src.domain.entities import AdjudicationVerdict, QuarantineMessage, Recommendation
from src.domain.ports import RemoteAdjudicatorPort

__all__ = [
    "AdjudicationVerdict",
    "DeterministicAdjudicator",
    "QuarantineMessage",
    "Recommendation",
    "RemoteAdjudicatorPort",
]
