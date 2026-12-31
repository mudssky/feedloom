-- name: UpsertSource :one
INSERT INTO sources (
    id, kind, display_name, auth_mode, worker_status,
    capabilities_json, config_schema_json, display_hints_json,
    last_seen_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8,
    $9, NOW()
)
ON CONFLICT (id) DO UPDATE SET
    kind = EXCLUDED.kind,
    display_name = EXCLUDED.display_name,
    auth_mode = EXCLUDED.auth_mode,
    worker_status = EXCLUDED.worker_status,
    capabilities_json = EXCLUDED.capabilities_json,
    config_schema_json = EXCLUDED.config_schema_json,
    display_hints_json = EXCLUDED.display_hints_json,
    last_seen_at = EXCLUDED.last_seen_at,
    updated_at = NOW()
RETURNING *;

-- name: GetSource :one
SELECT * FROM sources WHERE id = $1;

-- name: ListSources :many
SELECT * FROM sources ORDER BY kind ASC, id ASC;

-- name: MarkStaleWorkerSourcesOffline :execrows
UPDATE sources
SET worker_status = 'offline', updated_at = NOW()
WHERE kind = 'worker'
  AND worker_status = 'online'
  AND NOT (id = ANY(sqlc.arg(online_ids)::text[]));
