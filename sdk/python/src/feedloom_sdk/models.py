"""Canonical Pydantic models for FeedLoom external Workers."""

from __future__ import annotations

from datetime import datetime
from typing import Any, Literal

from pydantic import BaseModel, Field

AuthMode = Literal["none", "optional", "required"]
ViewMode = Literal["list", "masonry", "stream", "split"]
DetailState = Literal["list_only", "fetched", "failed"]
LockKind = Literal["none", "login", "reply", "purchase", "permission"]
ResourceKind = Literal["magnet", "torrent", "pan", "direct_media", "link"]
SourceLocation = Literal["post", "comment", "unlocked"]


class RateLimitConfig(BaseModel):
    """Cross-process rate limit synced by FeedLoom into JobLoom resource_limits."""

    max_concurrency: int | None = Field(default=None, ge=1)
    min_interval_ms: int | None = Field(default=None, ge=0)


class DisplayHints(BaseModel):
    """Declarative frontend rendering hints for a source."""

    default_view: ViewMode = "list"
    primary_metrics: list[str] = Field(default_factory=list)
    highlight_badges: list[str] = Field(default_factory=list)


class SourceManifest(BaseModel):
    """Source capability manifest published via JobLoom worker metadata_json."""

    source_id: str
    display_name: str
    auth_mode: AuthMode = "none"
    capabilities: dict[str, Any] = Field(default_factory=lambda: {"sync_list": True})
    config_schema: dict[str, Any] = Field(default_factory=dict)
    display_hints: DisplayHints = Field(default_factory=DisplayHints)
    default_rate_limit: RateLimitConfig | None = None


class LockInfo(BaseModel):
    """Read-only lock metadata discovered during list/detail sync."""

    kind: LockKind = "none"
    unlocked: bool = True
    cost: int = Field(default=0, ge=0)
    currency: str = ""
    currency_label: str = ""


class EntryImage(BaseModel):
    """Image reference: either a public origin_url or a pre-uploaded media_blob_id."""

    origin_url: str = ""
    referer: str = ""
    media_blob_id: str | None = None
    width: int = Field(default=0, ge=0)
    height: int = Field(default=0, ge=0)
    is_cover: bool = False


class EntryResource(BaseModel):
    """Structured downloadable or copyable resource clue extracted from a post or comment."""

    kind: ResourceKind = "link"
    label: str = ""
    url: str
    access_code: str = ""
    size_bytes: int | None = Field(default=None, ge=0)
    source_location: SourceLocation = "post"
    extra: dict[str, Any] = Field(default_factory=dict)


class CanonicalEntry(BaseModel):
    """Normalized FeedLoom entry accepted by ingest.entries."""

    external_id: str
    url: str
    title: str
    author: str = ""
    summary: str = ""
    body_html: str = ""
    body_text: str = ""
    comments: list[dict[str, Any]] = Field(default_factory=list)
    published_at: datetime | None = None
    last_reply_at: datetime | None = None
    heat_score: float = 0.0
    metrics: dict[str, Any] = Field(default_factory=dict)
    detail_state: DetailState = "list_only"
    tags: list[str] = Field(default_factory=list)
    extra: dict[str, Any] = Field(default_factory=dict)
    lock: LockInfo | None = None
    images: list[EntryImage] = Field(default_factory=list)
    resources: list[EntryResource] = Field(default_factory=list)


class AccountError(BaseModel):
    """Structured auth/risk error reported back to FeedLoom."""

    code: Literal["auth_required", "verification_required"]
    message: str = ""


class FollowupHint(BaseModel):
    """Optional declarative next-step hint for multi-hop crawlers."""

    action: str
    payload: dict[str, Any] = Field(default_factory=dict)
    dedup_key: str = ""


class IngestPayload(BaseModel):
    """Batch message enqueued into JobLoom's ingest.entries queue."""

    subscription_id: str
    source_id: str
    account_id: str | None = None
    entries: list[CanonicalEntry] = Field(default_factory=list)
    watermark: dict[str, Any] | None = None
    balances: dict[str, Any] | None = None
    checked_in_at: datetime | None = None
    next_checkin_at: datetime | None = None
    account_error: AccountError | None = None
    followups: list[FollowupHint] = Field(default_factory=list)


def build_worker_metadata(sources: list[SourceManifest]) -> dict[str, Any]:
    """Serialize one or more SourceManifests into JobLoom worker metadata JSON."""
    return {"sources": [s.model_dump(mode="json", exclude_none=True) for s in sources]}
