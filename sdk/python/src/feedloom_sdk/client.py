"""Internal HTTP client and JobLoom ingest enqueue helper for FeedLoom Workers."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any, Self

import httpx

from feedloom_sdk.models import IngestPayload

QUEUE_INGEST = "ingest"
JOB_TYPE_INGEST_ENTRIES = "ingest.entries"
HEADER_WORKER_TOKEN = "X-Feedloom-Worker-Token"


@dataclass(slots=True, frozen=True)
class UploadedMedia:
    """Metadata returned by FeedLoom after deduplicating and storing an uploaded image."""

    media_id: str
    sha256: str
    width: int
    height: int
    content_type: str
    size_bytes: int


class FeedLoomInternalClient:
    """Async client for FeedLoom's protected /internal/v1 Worker endpoints."""

    def __init__(
        self,
        base_url: str,
        worker_token: str,
        *,
        timeout: float = 20.0,
        transport: httpx.AsyncBaseTransport | None = None,
    ) -> None:
        self._base_url = base_url.rstrip("/")
        self._headers = {HEADER_WORKER_TOKEN: worker_token}
        self._client = httpx.AsyncClient(
            base_url=self._base_url,
            headers=self._headers,
            timeout=timeout,
            transport=transport,
        )

    async def __aenter__(self) -> Self:
        return self

    async def __aexit__(self, *_: object) -> None:
        await self.aclose()

    async def aclose(self) -> None:
        """Close the underlying httpx AsyncClient."""
        await self._client.aclose()

    async def resolve_credentials(self, account_id: str) -> dict[str, Any]:
        """Fetch decrypted site credentials for account_id (keep strictly in memory)."""
        resp = await self._client.post(
            "/internal/v1/credentials/resolve",
            json={"account_id": account_id},
        )
        resp.raise_for_status()
        data = resp.json()
        secret = data.get("secret")
        if not isinstance(secret, dict):
            msg = "FeedLoom returned malformed secret payload"
            raise TypeError(msg)
        return secret

    async def upload_media(
        self,
        data: bytes,
        *,
        content_type: str = "application/octet-stream",
    ) -> UploadedMedia:
        """Upload a login/hotlink-protected image to FeedLoom's central blob store."""
        resp = await self._client.post(
            "/internal/v1/media",
            content=data,
            headers={"Content-Type": content_type},
        )
        resp.raise_for_status()
        body = resp.json()
        return UploadedMedia(
            media_id=body["media_id"],
            sha256=body["sha256"],
            width=int(body["width"]),
            height=int(body["height"]),
            content_type=body["content_type"],
            size_bytes=int(body["size_bytes"]),
        )


async def enqueue_ingest(loom: Any, payload: IngestPayload) -> Any:
    """Validate and enqueue a canonical IngestPayload into JobLoom's ingest.entries queue."""
    return await loom.enqueue(
        JOB_TYPE_INGEST_ENTRIES,
        payload.model_dump(mode="json", exclude_none=True),
        queue=QUEUE_INGEST,
    )
