# FeedLoom Python Worker SDK (`feedloom-sdk`)

Lightweight open-source helper SDK for building external FeedLoom crawler, enricher, and delivery Workers in Python on top of [JobLoom](https://github.com/mudssky/jobloom).

## Responsibilities

- Declare `SourceManifest` (`display_hints`, `config_schema`, `default_rate_limit`) and serialize into JobLoom `worker_metadata`.
- Fetch decrypted account credentials on demand from FeedLoom's protected `POST /internal/v1/credentials/resolve` endpoint (kept strictly in memory).
- Upload login/hotlink-protected attachment images via `POST /internal/v1/media` (FeedLoom deduplicates, stores via `gocloud.dev/blob`, and returns `media_id` + true `width`/`height`).
- Validate canonical `CanonicalEntry` payloads with Pydantic and enqueue them into JobLoom's `ingest.entries` queue.
