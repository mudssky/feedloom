-- name: CreateSubscription :one
INSERT INTO subscriptions (
    id, source_id, account_id, group_name, title,
    config_json, schedule_cron, default_view, fetch_detail_mode,
    unlock_policy_json
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8, $9,
    $10
)
RETURNING *;

-- name: GetSubscription :one
SELECT * FROM subscriptions WHERE id = $1;

-- name: ListSubscriptions :many
SELECT * FROM subscriptions
WHERE (sqlc.narg(source_id)::text IS NULL OR source_id = sqlc.narg(source_id))
  AND (sqlc.narg(group_name)::text IS NULL OR group_name = sqlc.narg(group_name))
ORDER BY group_name ASC, title ASC;

-- name: UpdateSubscription :one
UPDATE subscriptions
SET account_id = $2,
    group_name = $3,
    title = $4,
    config_json = $5,
    schedule_cron = $6,
    default_view = $7,
    fetch_detail_mode = $8,
    unlock_policy_json = $9,
    paused = $10,
    pause_reason = $11,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateSubscriptionWatermark :one
UPDATE subscriptions
SET watermark_json = $2,
    last_synced_at = NOW(),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: PauseSubscriptionsByAccount :execrows
UPDATE subscriptions
SET paused = TRUE,
    pause_reason = $2,
    updated_at = NOW()
WHERE account_id = $1 AND paused = FALSE;

-- name: DeleteSubscription :execrows
DELETE FROM subscriptions WHERE id = $1;
