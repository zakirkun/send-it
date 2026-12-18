"""Async NATS JetStream consumer subscribing to `sendit.guard.quarantine` events (S3-10, S5-01)."""

from __future__ import annotations

import json
import logging
from typing import Any

from src.application.dto.adjudication_dto import (
    AdjudicateEmailRequestDto,
    AdjudicateEmailResponseDto,
)
from src.application.usecases.adjudicate_quarantine_usecase import AdjudicateQuarantineUseCase

logger = logging.getLogger("sendit.ai_adjudicator.nats")


def process_quarantine_event_bytes(
    raw_payload: bytes,
    usecase: AdjudicateQuarantineUseCase,
) -> AdjudicateEmailResponseDto:
    """Decode a NATS JetStream QuarantineEvent JSON payload and execute adjudication."""
    data: dict[str, Any] = json.loads(raw_payload.decode("utf-8"))
    dto = AdjudicateEmailRequestDto(
        quarantine_id=str(data.get("quarantine_id", "")),
        workspace_id=str(data.get("workspace_id", "")),
        trust_tier=str(data.get("trust_tier", "T0")),
        sender=str(data.get("from", data.get("sender", ""))),
        subject=str(data.get("subject", "")),
        text_body=str(data.get("text_body", "")),
        html_body=str(data.get("html_body", "")),
        spam_score=float(data.get("spam_score", 0.0)),
        ai_phish_score=float(data.get("ai_phish_score", 0.0)),
        ai_threat_category=str(data.get("ai_threat_category", "clean")),
        triggered_symbols=list(data.get("triggered_symbols") or []),
    )
    result = usecase.execute(dto)
    logger.info(
        "adjudicated NATS quarantine event id=%s workspace=%s recommendation=%s confidence=%.2f",
        data.get("quarantine_id", ""),
        dto.workspace_id,
        result.recommendation,
        result.confidence,
    )
    return result


class NATSQuarantineConsumer:
    """Lifecycle-managed NATS JetStream consumer wired into FastAPI lifespan."""

    def __init__(
        self,
        nats_url: str,
        subject: str,
        usecase: AdjudicateQuarantineUseCase,
    ) -> None:
        self._nats_url = nats_url.strip()
        self._subject = subject.strip() or "sendit.guard.quarantine"
        self._usecase = usecase
        self._nc: Any = None
        self._sub: Any = None

    async def start(self) -> bool:
        if not self._nats_url:
            return False
        try:
            import nats  # type: ignore
        except ImportError:
            logger.warning("nats-py not installed; async NATS quarantine consumer skipped")
            return False
        try:
            self._nc = await nats.connect(servers=[self._nats_url], connect_timeout=3)
            js = self._nc.jetstream()

            async def _on_msg(msg: Any) -> None:
                try:
                    process_quarantine_event_bytes(msg.data, self._usecase)
                    await msg.ack()
                except Exception as exc:
                    logger.warning("failed processing NATS quarantine message: %s", exc)
                    await msg.nak()

            self._sub = await js.subscribe(
                self._subject,
                durable="sendit_ai_adjudicator",
                cb=_on_msg,
            )
            logger.info("connected to NATS JetStream subject=%s", self._subject)
            return True
        except Exception as exc:
            logger.warning("NATS connection failed (%s); HTTP adjudication remains active", exc)
            return False

    async def stop(self) -> None:
        if self._sub is not None:
            try:
                await self._sub.unsubscribe()
            except Exception:
                pass
        if self._nc is not None:
            try:
                await self._nc.drain()
            except Exception:
                pass
