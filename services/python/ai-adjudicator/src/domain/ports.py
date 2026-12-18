"""Domain port contracts for external LLM adjudication adapters."""

from __future__ import annotations

from typing import Protocol

from src.domain.entities import AdjudicationVerdict, QuarantineMessage


class RemoteAdjudicatorPort(Protocol):
    """Port implemented by external LLM gateways (OpenAI-compatible, Ollama, Gemini)."""

    def is_enabled(self) -> bool: ...

    def evaluate(self, message: QuarantineMessage) -> AdjudicationVerdict: ...
