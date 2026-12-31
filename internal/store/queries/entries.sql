-- name: UpsertEntry :one
INSERT INTO entries (
    id, source_id, subscription_id, external_id, url,
    title, author, summary, body_html, body_text, comments_json,
    cover_media_id, cover_width, cover_height,
    image_count, resource_count, comment_count,
    published_at, last_reply_at, fetched_at,
    heat_score, metrics_json, detail_state, tags, extra_json,
    lock_kind, lock_unlocked, lock_cost, lock_currency, lock_currency_label
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8, $9, $10, $11,
    $12, $13, $14,
    $15, $16, $17,
    $18, $19, NOW(),
    $20, $21, $22, $23, $24,
    $25, $26, $27, $28, $29
)
ON CONFLICT (source_id, external_id) DO UPDATE SET
    url = EXCLUDED.url,
    title = EXCLUDED.title,
    author = CASE WHEN EXCLUDED.author <> '' THEN EXCLUDED.author ELSE entries.author END,
    summary = CASE WHEN EXCLUDED.summary <> '' THEN EXCLUDED.summary ELSE entries.summary END,
    body_html = CASE WHEN EXCLUDED.body_html <> '' THEN EXCLUDED.body_html ELSE entries.body_html END,
    body_text = CASE WHEN EXCLUDED.body_text <> '' THEN EXCLUDED.body_text ELSE entries.body_text END,
    comments_json = CASE WHEN jsonb_array_length(EXCLUDED.comments_json) > 0 THEN EXCLUDED.comments_json ELSE entries.comments_json END,
    cover_media_id = COALESCE(EXCLUDED.cover_media_id, entries.cover_media_id),
    cover_width = CASE WHEN EXCLUDED.cover_width > 0 THEN EXCLUDED.cover_width ELSE entries.cover_width END,
    cover_height = CASE WHEN EXCLUDED.cover_height > 0 THEN EXCLUDED.cover_height ELSE entries.cover_height END,
    image_count = GREATEST(entries.image_count, EXCLUDED.image_count),
    resource_count = GREATEST(entries.resource_count, EXCLUDED.resource_count),
    comment_count = GREATEST(entries.comment_count, EXCLUDED.comment_count),
    last_reply_at = COALESCE(EXCLUDED.last_reply_at, entries.last_reply_at),
    fetched_at = NOW(),
    heat_score = GREATEST(entries.heat_score, EXCLUDED.heat_score),
    metrics_json = entries.metrics_json || EXCLUDED.metrics_json,
    detail_state = CASE
        WHEN entries.detail_state = 'fetched' THEN 'fetched'
        ELSE EXCLUDED.detail_state
    END,
    tags = CASE WHEN cardinality(EXCLUDED.tags) > 0 THEN EXCLUDED.tags ELSE entries.tags END,
    extra_json = entries.extra_json || EXCLUDED.extra_json,
    lock_kind = EXCLUDED.lock_kind,
    lock_unlocked = entries.lock_unlocked OR EXCLUDED.lock_unlocked,
    lock_cost = EXCLUDED.lock_cost,
    lock_currency = CASE WHEN EXCLUDED.lock_currency <> '' THEN EXCLUDED.lock_currency ELSE entries.lock_currency END,
    lock_currency_label = CASE WHEN EXCLUDED.lock_currency_label <> '' THEN EXCLUDED.lock_currency_label ELSE entries.lock_currency_label END,
    updated_at = NOW()
RETURNING *;

-- name: GetEntry :one
SELECT * FROM entries WHERE id = $1;

-- name: GetEntryByExternalID :one
SELECT * FROM entries WHERE source_id = $1 AND external_id = $2;

-- name: UpdateEntryCoverAndCounts :exec
UPDATE entries
SET cover_media_id = COALESCE(sqlc.narg(cover_media_id)::uuid, cover_media_id),
    cover_width = CASE WHEN sqlc.arg(cover_width)::integer > 0 THEN sqlc.arg(cover_width)::integer ELSE cover_width END,
    cover_height = CASE WHEN sqlc.arg(cover_height)::integer > 0 THEN sqlc.arg(cover_height)::integer ELSE cover_height END,
    image_count = (SELECT COUNT(*)::integer FROM entry_images WHERE entry_images.entry_id = $1),
    resource_count = (SELECT COUNT(*)::integer FROM entry_resources WHERE entry_resources.entry_id = $1),
    updated_at = NOW()
WHERE id = $1;

-- name: UpdateEntryState :one
UPDATE entries
SET is_read = COALESCE(sqlc.narg(is_read)::boolean, is_read),
    read_at = CASE
        WHEN sqlc.narg(is_read)::boolean IS TRUE THEN COALESCE(read_at, NOW())
        WHEN sqlc.narg(is_read)::boolean IS FALSE THEN NULL
        ELSE read_at
    END,
    is_starred = COALESCE(sqlc.narg(is_starred)::boolean, is_starred),
    is_ignored = COALESCE(sqlc.narg(is_ignored)::boolean, is_ignored),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: BulkMarkEntriesRead :execrows
UPDATE entries
SET is_read = TRUE,
    read_at = COALESCE(read_at, NOW()),
    updated_at = NOW()
WHERE is_read = FALSE
  AND is_ignored = FALSE
  AND (sqlc.narg(subscription_id)::uuid IS NULL OR subscription_id = sqlc.narg(subscription_id))
  AND (sqlc.narg(source_id)::text IS NULL OR source_id = sqlc.narg(source_id))
  AND (sqlc.narg(before_published_at)::timestamptz IS NULL OR published_at <= sqlc.narg(before_published_at));

-- name: ListEntriesByTime :many
SELECT
    e.id, e.source_id, e.subscription_id, e.external_id, e.url,
    e.title, e.author, e.summary,
    e.cover_media_id, e.cover_width, e.cover_height,
    e.image_count, e.resource_count, e.comment_count,
    e.published_at, e.last_reply_at, e.fetched_at,
    e.heat_score, e.metrics_json, e.detail_state, e.tags, e.extra_json,
    e.lock_kind, e.lock_unlocked, e.lock_cost, e.lock_currency, e.lock_currency_label,
    e.is_read, e.read_at, e.is_starred, e.is_ignored,
    e.created_at, e.updated_at
FROM entries e
JOIN subscriptions s ON s.id = e.subscription_id
WHERE e.is_ignored = FALSE
  AND (sqlc.narg(source_id)::text IS NULL OR e.source_id = sqlc.narg(source_id))
  AND (sqlc.narg(subscription_id)::uuid IS NULL OR e.subscription_id = sqlc.narg(subscription_id))
  AND (sqlc.narg(group_name)::text IS NULL OR s.group_name = sqlc.narg(group_name))
  AND (sqlc.narg(unread_only)::boolean IS NOT TRUE OR e.is_read = FALSE)
  AND (sqlc.narg(starred_only)::boolean IS NOT TRUE OR e.is_starred = TRUE)
  AND (sqlc.narg(since)::timestamptz IS NULL OR e.published_at >= sqlc.narg(since))
  AND (sqlc.narg(lock_kind)::text IS NULL OR e.lock_kind = sqlc.narg(lock_kind))
  AND (sqlc.narg(lock_unlocked)::boolean IS NULL OR e.lock_unlocked = sqlc.narg(lock_unlocked))
  AND (sqlc.narg(query)::text IS NULL OR e.title ILIKE '%' || sqlc.narg(query) || '%' OR e.author ILIKE '%' || sqlc.narg(query) || '%')
  AND (
      sqlc.narg(cursor_time)::timestamptz IS NULL
      OR (e.published_at, e.id) < (sqlc.narg(cursor_time)::timestamptz, sqlc.narg(cursor_id)::uuid)
  )
ORDER BY e.published_at DESC, e.id DESC
LIMIT sqlc.arg(page_limit)::integer;

-- name: ListEntriesByHeat :many
SELECT
    e.id, e.source_id, e.subscription_id, e.external_id, e.url,
    e.title, e.author, e.summary,
    e.cover_media_id, e.cover_width, e.cover_height,
    e.image_count, e.resource_count, e.comment_count,
    e.published_at, e.last_reply_at, e.fetched_at,
    e.heat_score, e.metrics_json, e.detail_state, e.tags, e.extra_json,
    e.lock_kind, e.lock_unlocked, e.lock_cost, e.lock_currency, e.lock_currency_label,
    e.is_read, e.read_at, e.is_starred, e.is_ignored,
    e.created_at, e.updated_at
FROM entries e
JOIN subscriptions s ON s.id = e.subscription_id
WHERE e.is_ignored = FALSE
  AND (sqlc.narg(source_id)::text IS NULL OR e.source_id = sqlc.narg(source_id))
  AND (sqlc.narg(subscription_id)::uuid IS NULL OR e.subscription_id = sqlc.narg(subscription_id))
  AND (sqlc.narg(group_name)::text IS NULL OR s.group_name = sqlc.narg(group_name))
  AND (sqlc.narg(unread_only)::boolean IS NOT TRUE OR e.is_read = FALSE)
  AND (sqlc.narg(starred_only)::boolean IS NOT TRUE OR e.is_starred = TRUE)
  AND (sqlc.narg(since)::timestamptz IS NULL OR e.published_at >= sqlc.narg(since))
  AND (sqlc.narg(lock_kind)::text IS NULL OR e.lock_kind = sqlc.narg(lock_kind))
  AND (sqlc.narg(lock_unlocked)::boolean IS NULL OR e.lock_unlocked = sqlc.narg(lock_unlocked))
  AND (sqlc.narg(query)::text IS NULL OR e.title ILIKE '%' || sqlc.narg(query) || '%' OR e.author ILIKE '%' || sqlc.narg(query) || '%')
  AND (
      sqlc.narg(cursor_heat)::double precision IS NULL
      OR (e.heat_score, e.published_at, e.id) < (sqlc.narg(cursor_heat)::double precision, sqlc.narg(cursor_time)::timestamptz, sqlc.narg(cursor_id)::uuid)
  )
ORDER BY e.heat_score DESC, e.published_at DESC, e.id DESC
LIMIT sqlc.arg(page_limit)::integer;
