-- name: InsertDispute :one
INSERT INTO disputes (
    merchant_id, payment_id, amount_cents, currency, reason, status,
    opened_at, case_opened_at, rules_from, answer_by, evidence_due_at, evidence,
    second_opened_at, first_due_at, first_evidence, first_closed_at, case_ref
) VALUES (
    @merchant_id, @payment_id, @amount_cents, @currency, @reason, @status,
    @opened_at, @case_opened_at, @rules_from, @answer_by, @evidence_due_at, @evidence,
    @second_opened_at, @first_due_at, @first_evidence, @first_closed_at, @case_ref
)
RETURNING *;

-- name: GetDispute :many
-- The caller is part of the question. When both parts are left empty, no row fits.
--
-- One row for each early credit, or a single one when there are none. Each has the
-- whole dispute in it: for sqlc, embed means disputes.* in a field of its own. One
-- query sees one moment, so the dispute and its credits fit together.
SELECT sqlc.embed(disputes),
    c.id           AS credit_id,
    c.amount_cents AS credit_amount_cents,
    c.currency     AS credit_currency,
    c.given_at     AS credit_given_at
FROM disputes LEFT JOIN early_credits AS c ON c.dispute_id = disputes.id
WHERE disputes.id = @id AND (merchant_id = @merchant_id OR @staff::boolean)
ORDER BY c.place;

-- name: GetDisputeByCaseRef :many
-- Looks up a dispute by the card network's case number, respecting caller visibility.
SELECT sqlc.embed(disputes),
    c.id           AS credit_id,
    c.amount_cents AS credit_amount_cents,
    c.currency     AS credit_currency,
    c.given_at     AS credit_given_at
FROM disputes LEFT JOIN early_credits AS c ON c.dispute_id = disputes.id
WHERE disputes.case_ref = @case_ref AND (merchant_id = @merchant_id OR @staff::boolean)
ORDER BY c.place;

-- name: LockDispute :one
-- The row is ours until the transaction ends. Whoever wants to change it in the
-- meantime has to wait. The lock on this row stands for its early credits too.
SELECT * FROM disputes
WHERE id = @id AND (merchant_id = @merchant_id OR @staff::boolean)
FOR UPDATE;

-- name: UpdateDispute :one
-- Only for a row that LockDispute has found for this caller.
UPDATE disputes SET
    merchant_id      = @merchant_id,
    payment_id       = @payment_id,
    amount_cents     = @amount_cents,
    currency         = @currency,
    reason           = @reason,
    status           = @status,
    opened_at        = @opened_at,
    case_opened_at   = @case_opened_at,
    rules_from       = @rules_from,
    answer_by        = @answer_by,
    evidence_due_at  = @evidence_due_at,
    evidence         = @evidence,
    closed_at        = @closed_at,
    second_opened_at = @second_opened_at,
    first_due_at     = @first_due_at,
    first_evidence   = @first_evidence,
    first_closed_at  = @first_closed_at,
    case_ref         = @case_ref,
    version          = version + 1
WHERE id = @id
RETURNING *;

-- name: ListEarlyCredits :many
-- Only when LockDispute has the dispute already. A query that waits for the lock and
-- reads the credits as well would return the credits from before the wait.
SELECT * FROM early_credits
WHERE dispute_id = @dispute_id
ORDER BY place;

-- name: InsertEarlyCredit :one
-- Only for a dispute that LockDispute has found for this caller.
INSERT INTO early_credits (dispute_id, id, amount_cents, currency, given_at)
VALUES (@dispute_id, @id, @amount_cents, @currency, @given_at)
RETURNING *;
