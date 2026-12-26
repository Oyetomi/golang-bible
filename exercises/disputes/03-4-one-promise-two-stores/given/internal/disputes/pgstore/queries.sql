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

-- name: UpdateDispute :execrows
UPDATE disputes SET
    merchant_id     = @merchant_id,
    payment_id      = @payment_id,
    amount_cents    = @amount_cents,
    currency        = @currency,
    reason          = @reason,
    status          = @status,
    opened_at       = @opened_at,
    evidence_due_at = @evidence_due_at,
    evidence        = @evidence
WHERE id = @id;
