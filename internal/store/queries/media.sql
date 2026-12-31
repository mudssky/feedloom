-- name: UpsertMediaBlob :one
INSERT INTO media_blobs (
    id, sha256, object_key, content_type, size_bytes, width, height
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (sha256) DO UPDATE SET
    width = CASE WHEN media_blobs.width = 0 THEN EXCLUDED.width ELSE media_blobs.width END,
    height = CASE WHEN media_blobs.height = 0 THEN EXCLUDED.height ELSE media_blobs.height END
RETURNING *;

-- name: GetMediaBlob :one
SELECT * FROM media_blobs WHERE id = $1;

-- name: GetMediaBlobBySHA256 :one
SELECT * FROM media_blobs WHERE sha256 = $1;

-- name: UpsertEntryImage :one
INSERT INTO entry_images (
    id, entry_id, media_blob_id, origin_url, referer,
    position, is_cover, width, height, fetch_status
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8, $9, $10
)
ON CONFLICT (entry_id, origin_url) DO UPDATE SET
    media_blob_id = COALESCE(EXCLUDED.media_blob_id, entry_images.media_blob_id),
    referer = CASE WHEN EXCLUDED.referer <> '' THEN EXCLUDED.referer ELSE entry_images.referer END,
    position = EXCLUDED.position,
    is_cover = EXCLUDED.is_cover OR entry_images.is_cover,
    width = CASE WHEN EXCLUDED.width > 0 THEN EXCLUDED.width ELSE entry_images.width END,
    height = CASE WHEN EXCLUDED.height > 0 THEN EXCLUDED.height ELSE entry_images.height END,
    fetch_status = CASE
        WHEN entry_images.fetch_status = 'ready' THEN 'ready'
        ELSE EXCLUDED.fetch_status
    END
RETURNING *;

-- name: MarkEntryImageReady :one
UPDATE entry_images
SET media_blob_id = $2,
    width = $3,
    height = $4,
    fetch_status = 'ready'
WHERE id = $1
RETURNING *;

-- name: MarkEntryImageFailed :exec
UPDATE entry_images
SET fetch_status = 'failed'
WHERE id = $1;

-- name: ListEntryImagesByEntryIDs :many
SELECT * FROM entry_images
WHERE entry_id = ANY(sqlc.arg(entry_ids)::uuid[])
  AND position < sqlc.arg(max_position)::integer
ORDER BY entry_id ASC, position ASC;

-- name: ListAllEntryImages :many
SELECT * FROM entry_images
WHERE entry_id = $1
ORDER BY position ASC;

-- name: UpsertEntryResource :one
INSERT INTO entry_resources (
    id, entry_id, kind, label, url, access_code,
    size_bytes, source_location, extra_json
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9
)
ON CONFLICT (entry_id, url) DO UPDATE SET
    label = CASE WHEN EXCLUDED.label <> '' THEN EXCLUDED.label ELSE entry_resources.label END,
    access_code = CASE WHEN EXCLUDED.access_code <> '' THEN EXCLUDED.access_code ELSE entry_resources.access_code END,
    size_bytes = COALESCE(EXCLUDED.size_bytes, entry_resources.size_bytes),
    extra_json = entry_resources.extra_json || EXCLUDED.extra_json
RETURNING *;

-- name: ListEntryResourcesByEntryIDs :many
SELECT * FROM entry_resources
WHERE entry_id = ANY(sqlc.arg(entry_ids)::uuid[])
ORDER BY entry_id ASC, created_at ASC, id ASC;

-- name: MarkEntryResourceHandled :one
UPDATE entry_resources
SET handled = $2
WHERE id = $1
RETURNING *;
