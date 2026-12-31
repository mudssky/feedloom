-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE sources (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('builtin_rss', 'worker')),
    display_name TEXT NOT NULL,
    auth_mode TEXT NOT NULL DEFAULT 'none' CHECK (auth_mode IN ('none', 'optional', 'required')),
    worker_status TEXT NOT NULL DEFAULT 'builtin' CHECK (worker_status IN ('builtin', 'online', 'offline')),
    capabilities_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    config_schema_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    display_hints_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_seen_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE accounts (
    id UUID PRIMARY KEY,
    source_id TEXT NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    label TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'valid' CHECK (status IN ('valid', 'expired', 'challenge', 'disabled')),
    encrypted_secret BYTEA NOT NULL,
    balances_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    checkin_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    checkin_cron TEXT NOT NULL DEFAULT '',
    last_checkin_at TIMESTAMPTZ,
    next_checkin_at TIMESTAMPTZ,
    status_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_accounts_source ON accounts (source_id, status);

CREATE TABLE subscriptions (
    id UUID PRIMARY KEY,
    source_id TEXT NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    group_name TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    config_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    schedule_cron TEXT NOT NULL DEFAULT '*/30 * * * *',
    default_view TEXT NOT NULL DEFAULT 'list' CHECK (default_view IN ('list', 'masonry', 'stream', 'split')),
    fetch_detail_mode TEXT NOT NULL DEFAULT 'auto' CHECK (fetch_detail_mode IN ('auto', 'on_demand', 'none')),
    unlock_policy_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    watermark_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    paused BOOLEAN NOT NULL DEFAULT FALSE,
    pause_reason TEXT NOT NULL DEFAULT '',
    last_synced_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_subscriptions_source ON subscriptions (source_id, paused);
CREATE INDEX idx_subscriptions_account ON subscriptions (account_id) WHERE account_id IS NOT NULL;

CREATE TABLE media_blobs (
    id UUID PRIMARY KEY,
    sha256 TEXT NOT NULL UNIQUE,
    object_key TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    width INTEGER NOT NULL DEFAULT 0 CHECK (width >= 0),
    height INTEGER NOT NULL DEFAULT 0 CHECK (height >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE entries (
    id UUID PRIMARY KEY,
    source_id TEXT NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    subscription_id UUID NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    url TEXT NOT NULL,
    title TEXT NOT NULL,
    author TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    body_html TEXT NOT NULL DEFAULT '',
    body_text TEXT NOT NULL DEFAULT '',
    comments_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    cover_media_id UUID REFERENCES media_blobs(id) ON DELETE SET NULL,
    cover_width INTEGER NOT NULL DEFAULT 0 CHECK (cover_width >= 0),
    cover_height INTEGER NOT NULL DEFAULT 0 CHECK (cover_height >= 0),
    image_count INTEGER NOT NULL DEFAULT 0 CHECK (image_count >= 0),
    resource_count INTEGER NOT NULL DEFAULT 0 CHECK (resource_count >= 0),
    comment_count INTEGER NOT NULL DEFAULT 0 CHECK (comment_count >= 0),
    published_at TIMESTAMPTZ NOT NULL,
    last_reply_at TIMESTAMPTZ,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    heat_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    metrics_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    detail_state TEXT NOT NULL DEFAULT 'list_only' CHECK (detail_state IN ('list_only', 'fetched', 'failed')),
    tags TEXT[] NOT NULL DEFAULT '{}'::text[],
    extra_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    lock_kind TEXT NOT NULL DEFAULT 'none' CHECK (lock_kind IN ('none', 'login', 'reply', 'purchase', 'permission')),
    lock_unlocked BOOLEAN NOT NULL DEFAULT FALSE,
    lock_cost INTEGER NOT NULL DEFAULT 0 CHECK (lock_cost >= 0),
    lock_currency TEXT NOT NULL DEFAULT '',
    lock_currency_label TEXT NOT NULL DEFAULT '',
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    read_at TIMESTAMPTZ,
    is_starred BOOLEAN NOT NULL DEFAULT FALSE,
    is_ignored BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_entries_source_external UNIQUE (source_id, external_id)
);

CREATE INDEX idx_entries_feed_time ON entries (is_ignored, is_read, published_at DESC, id DESC);
CREATE INDEX idx_entries_sub_time ON entries (subscription_id, published_at DESC, id DESC);
CREATE INDEX idx_entries_heat_time ON entries (is_ignored, published_at DESC, heat_score DESC, id DESC);
CREATE INDEX idx_entries_lock ON entries (lock_kind, lock_unlocked) WHERE lock_kind <> 'none';
CREATE INDEX idx_entries_tags_gin ON entries USING GIN (tags);
CREATE INDEX idx_entries_title_trgm ON entries USING GIN (title gin_trgm_ops);
CREATE INDEX idx_entries_author_trgm ON entries USING GIN (author gin_trgm_ops);

CREATE TABLE entry_images (
    id UUID PRIMARY KEY,
    entry_id UUID NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    media_blob_id UUID REFERENCES media_blobs(id) ON DELETE SET NULL,
    origin_url TEXT NOT NULL,
    referer TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL DEFAULT 0 CHECK (position >= 0),
    is_cover BOOLEAN NOT NULL DEFAULT FALSE,
    width INTEGER NOT NULL DEFAULT 0 CHECK (width >= 0),
    height INTEGER NOT NULL DEFAULT 0 CHECK (height >= 0),
    fetch_status TEXT NOT NULL DEFAULT 'pending' CHECK (fetch_status IN ('pending', 'ready', 'failed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_entry_images_entry_origin UNIQUE (entry_id, origin_url)
);

CREATE INDEX idx_entry_images_entry_pos ON entry_images (entry_id, position);
CREATE INDEX idx_entry_images_pending ON entry_images (fetch_status) WHERE fetch_status = 'pending';

CREATE TABLE entry_resources (
    id UUID PRIMARY KEY,
    entry_id UUID NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('magnet', 'torrent', 'pan', 'direct_media', 'link')),
    label TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL,
    access_code TEXT NOT NULL DEFAULT '',
    size_bytes BIGINT,
    source_location TEXT NOT NULL DEFAULT 'post' CHECK (source_location IN ('post', 'comment', 'unlocked')),
    handled BOOLEAN NOT NULL DEFAULT FALSE,
    extra_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_entry_resources_entry_url UNIQUE (entry_id, url)
);

CREATE INDEX idx_entry_resources_entry ON entry_resources (entry_id, id);

CREATE TABLE unlock_ledger (
    id UUID PRIMARY KEY,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    entry_id UUID NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
    currency TEXT NOT NULL,
    cost INTEGER NOT NULL DEFAULT 0 CHECK (cost >= 0),
    trigger_kind TEXT NOT NULL CHECK (trigger_kind IN ('manual', 'rule')),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'succeeded', 'failed')),
    job_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_unlock_ledger_daily ON unlock_ledger (account_id, currency, created_at DESC) WHERE status <> 'failed';

-- +goose Down
DROP TABLE IF EXISTS unlock_ledger;
DROP TABLE IF EXISTS entry_resources;
DROP TABLE IF EXISTS entry_images;
DROP TABLE IF EXISTS entries;
DROP TABLE IF EXISTS media_blobs;
DROP TABLE IF EXISTS subscriptions;
DROP TABLE IF EXISTS accounts;
DROP TABLE IF EXISTS sources;
