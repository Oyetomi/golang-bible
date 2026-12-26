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
-- The caller is part of the question. When both parts are left empty, no row fits.
SELECT * FROM disputes
WHERE id = @id AND (merchant_id = @merchant_id OR @staff::boolean);

-- name: LockDispute :one
-- Like GetDispute, but the row is ours until the transaction ends. Whoever wants
-- to change it in the meantime has to wait.
SELECT * FROM disputes
WHERE id = @id AND (merchant_id = @merchant_id OR @staff::boolean)
FOR UPDATE;

-- name: UpdateDispute :one
-- Only for a row that LockDispute has found for this caller.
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
