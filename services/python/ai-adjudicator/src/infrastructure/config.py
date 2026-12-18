"""Typed environment configuration for the AI Adjudicator service."""

from __future__ import annotations

import os
from dataclasses import dataclass


@dataclass(frozen=True)
class AdjudicatorConfig:
    llm_api_url: str = ""
    llm_api_key: str = ""
    llm_model: str = "gpt-4o-mini"
    request_timeout_seconds: float = 5.0
    internal_token: str = ""
    nats_url: str = ""
    nats_quarantine_subject: str = "sendit.guard.quarantine"

    @classmethod
    def from_env(cls) -> "AdjudicatorConfig":
        timeout_raw = os.getenv("LLM_TIMEOUT_SECONDS", "5").strip()
        try:
            timeout = float(timeout_raw) if timeout_raw else 5.0
        except ValueError:
            timeout = 5.0
        if timeout <= 0 or timeout > 30:
            timeout = 5.0

        raw_url = os.getenv("LLM_API_URL", "").strip()
        if raw_url and not (raw_url.startswith("https://") or raw_url.startswith("http://")):
            raw_url = ""

        return cls(
            llm_api_url=raw_url,
            llm_api_key=os.getenv("LLM_API_KEY", "").strip(),
            llm_model=os.getenv("LLM_MODEL", "gpt-4o-mini").strip() or "gpt-4o-mini",
            request_timeout_seconds=timeout,
            internal_token=os.getenv("INTERNAL_ADJUDICATOR_TOKEN", "").strip(),
            nats_url=os.getenv("NATS_URL", "").strip(),
            nats_quarantine_subject=os.getenv("NATS_QUARANTINE_SUBJECT", "sendit.guard.quarantine").strip()
            or "sendit.guard.quarantine",
        )
