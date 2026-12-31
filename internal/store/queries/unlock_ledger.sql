-- name: CreateUnlockLedger :one
INSERT INTO unlock_ledger (
    id, account_id, entry_id, currency, cost, trigger_kind, status, job_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: UpdateUnlockLedgerStatus :one
UPDATE unlock_ledger
SET status = $2
WHERE id = $1
RETURNING *;

-- name: SumDailyUnlockSpend :one
SELECT COALESCE(SUM(cost), 0)::bigint AS total_cost
FROM unlock_ledger
WHERE account_id = $1
  AND currency = $2
  AND status <> 'failed'
  AND created_at >= date_trunc('day', NOW() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';
