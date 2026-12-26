-- name: InsertDispute :one
INSERT INTO disputes (
    merchant_id, payment_id, amount_cents, currency, reason,
    status, opened_at, evidence_due_at, evidence
) VALUES (
    @merchant_id, @payment_id, @amount_cents, @currency, @reason,
    @status, @opened_at, @evidence_due_at, @evidence
)
RETURNING *;

-- name: GetDispute :one
SELECT * FROM disputes WHERE id = @id;

-- name: LockDispute :one
-- Like GetDispute, but the row is ours until the transaction ends. Whoever wants
-- to change it in the meantime has to wait.
SELECT * FROM disputes WHERE id = @id FOR UPDATE;

-- name: UpdateDispute :one
UPDATE disputes SET
    merchant_id     = @merchant_id,
    payment_id      = @payment_id,
    amount_cents    = @amount_cents,
    currency        = @currency,
    reason          = @reason,
    status          = @status,
    opened_at       = @opened_at,
    evidence_due_at = @evidence_due_at,
    evidence        = @evidence,
    closed_at       = @closed_at,
    version         = version + 1
WHERE id = @id
RETURNING *;
