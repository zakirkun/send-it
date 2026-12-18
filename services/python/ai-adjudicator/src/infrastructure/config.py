"""Typed environment configuration for the AI Adjudicator service."""

from __future__ import annotations

import os
from dataclasses import dataclass


@dataclass(frozen=True)
class AdjudicatorConfig:
    llm_api_url: str = ""
    llm_api_key: str = ""
    llm_model: str = "gpt-4o-mini"
    request_timeout_seconds: float = 8.0

    @classmethod
    def from_env(cls) -> "AdjudicatorConfig":
        timeout_raw = os.getenv("LLM_TIMEOUT_SECONDS", "8").strip()
        try:
            timeout = float(timeout_raw) if timeout_raw else 8.0
        except ValueError:
            timeout = 8.0
        return cls(
            llm_api_url=os.getenv("LLM_API_URL", "").strip(),
            llm_api_key=os.getenv("LLM_API_KEY", "").strip(),
            llm_model=os.getenv("LLM_MODEL", "gpt-4o-mini").strip() or "gpt-4o-mini",
            request_timeout_seconds=timeout,
        )
