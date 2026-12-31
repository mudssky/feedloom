"""Offline unit tests for feedloom-sdk models and internal HTTP client."""

from __future__ import annotations

import json

import httpx
import pytest

from feedloom_sdk import (
    CanonicalEntry,
    DisplayHints,
    EntryResource,
    FeedLoomInternalClient,
    IngestPayload,
    RateLimitConfig,
    SourceManifest,
    build_worker_metadata,
)


def test_build_worker_metadata_shape() -> None:
    meta = build_worker_metadata(
        [
            SourceManifest(
                source_id="demo.index",
                display_name="Demo Index",
                auth_mode="none",
                display_hints=DisplayHints(
                    default_view="list",
                    primary_metrics=["seeders", "size_bytes"],
                ),
                default_rate_limit=RateLimitConfig(max_concurrency=2, min_interval_ms=1000),
            )
        ]
    )
    assert len(meta["sources"]) == 1
    src = meta["sources"][0]
    assert src["source_id"] == "demo.index"
    assert src["display_hints"]["default_view"] == "list"
    assert src["default_rate_limit"]["min_interval_ms"] == 1000


def test_ingest_payload_serialization() -> None:
    payload = IngestPayload(
        subscription_id="01942000-0000-7000-8000-000000000001",
        source_id="demo.index",
        entries=[
            CanonicalEntry(
                external_id="1001",
                url="https://example.com/view/1001",
                title="Sample Release",
                detail_state="fetched",
                heat_score=88.5,
                resources=[
                    EntryResource(
                        kind="magnet",
                        label="Magnet",
                        url="magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567",
                    )
                ],
            )
        ],
    )
    dumped = payload.model_dump(mode="json", exclude_none=True)
    assert dumped["entries"][0]["resources"][0]["kind"] == "magnet"


@pytest.mark.asyncio
async def test_internal_client_resolve_and_upload() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.headers.get("X-Feedloom-Worker-Token") == "secret-tok"
        if request.url.path == "/internal/v1/credentials/resolve":
            body = json.loads(request.content)
            assert body["account_id"] == "acc-1"
            return httpx.Response(200, json={"account_id": "acc-1", "secret": {"cookie": "a=b"}})
        if request.url.path == "/internal/v1/media":
            assert request.content == b"png-bytes"
            return httpx.Response(
                200,
                json={
                    "media_id": "media-1",
                    "sha256": "deadbeef",
                    "width": 320,
                    "height": 200,
                    "content_type": "image/png",
                    "size_bytes": 9,
                },
            )
        return httpx.Response(404)

    transport = httpx.MockTransport(handler)
    async with FeedLoomInternalClient("http://feedloom.local", "secret-tok", transport=transport) as client:
        secret = await client.resolve_credentials("acc-1")
        assert secret == {"cookie": "a=b"}
        uploaded = await client.upload_media(b"png-bytes", content_type="image/png")
        assert uploaded.media_id == "media-1"
        assert uploaded.width == 320
        assert uploaded.height == 200
