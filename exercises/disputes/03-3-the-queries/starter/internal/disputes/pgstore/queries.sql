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
-- TODO: the whole row of the dispute with the id @id.

-- name: UpdateDispute :execrows
-- TODO: give the dispute with the id @id new values in all its other columns.
