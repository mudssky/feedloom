# FeedLoom

Self-hosted, polyglot-worker feed and community content aggregator built on Go, React, and [JobLoom](https://github.com/mudssky/jobloom).

## Highlights

- **Single-binary Go control plane + embedded React SPA**: SQLite for single-node zero-ops deployment or PostgreSQL for multi-container shared queues.
- **Built-in RSS / Atom / JSON Feed** plus an **open polyglot Worker protocol** powered by JobLoom (`jobloom_workers` auto-discovery, cross-process `concurrency_key` rate limits, fenced `set_phase` progress, and structured permanent error codes).
- **Dual browsing views**: switch seamlessly between a masonry visual feed (with locally cached cover aspect ratios for zero layout shift) and a sortable/filterable list view (time windows, popularity metrics, lock state, unread watermark).
- **Safe account, check-in, and unlock lifecycle**: encrypted credential vault managed via Web UI (credentials never enter JobLoom payloads), read-only first-pass sync, and guarded one-shot unlocks with budget gates.

## Repository Layout

- `cmd/feedloom/` — Go CLI & HTTP server entrypoint (embeds `web/` build output).
- `internal/` — Domain store, scheduler, ingest pipeline, image cache, credential vault, and HTTP handlers.
- `api/openapi.yaml` — Single source of truth for HTTP contracts.
- `web/` — Embedded React + Vite + TypeScript dual-view SPA.
- `sdk/python/` — Lightweight Python Worker helper SDK on top of JobLoom.
- `examples/demo-worker/` — Public, self-contained demo Worker showcasing list sync, detail enrichment, check-in, and guarded unlock.
- `deploy/` — Multi-stage non-root Dockerfile and `compose.example.yaml`.

## License

[MIT](./LICENSE)
