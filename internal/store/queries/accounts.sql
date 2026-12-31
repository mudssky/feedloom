-- name: CreateAccount :one
INSERT INTO accounts (
    id, source_id, label, status, encrypted_secret,
    balances_json, checkin_enabled, checkin_cron
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8
)
RETURNING *;

-- name: GetAccount :one
SELECT * FROM accounts WHERE id = $1;

-- name: ListAccounts :many
SELECT * FROM accounts
WHERE (sqlc.narg(source_id)::text IS NULL OR source_id = sqlc.narg(source_id))
ORDER BY created_at DESC;

-- name: UpdateAccountSecret :one
UPDATE accounts
SET encrypted_secret = $2,
    status = 'valid',
    status_message = '',
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateAccountMeta :one
UPDATE accounts
SET label = $2,
    checkin_enabled = $3,
    checkin_cron = $4,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateAccountStatus :one
UPDATE accounts
SET status = $2,
    status_message = $3,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateAccountBalances :one
UPDATE accounts
SET balances_json = $2,
    last_checkin_at = COALESCE(sqlc.narg(last_checkin_at)::timestamptz, last_checkin_at),
    next_checkin_at = COALESCE(sqlc.narg(next_checkin_at)::timestamptz, next_checkin_at),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteAccount :execrows
DELETE FROM accounts WHERE id = $1;
