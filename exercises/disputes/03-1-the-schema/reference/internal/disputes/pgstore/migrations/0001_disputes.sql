-- The number in "D-17". An insert that is refused still uses one up, so there
-- can be gaps.
CREATE SEQUENCE dispute_numbers;

CREATE TABLE disputes (
    id              text        PRIMARY KEY DEFAULT 'D-' || nextval('dispute_numbers'),
    merchant_id     text        NOT NULL,
    payment_id      text        NOT NULL,
    amount_cents    bigint      NOT NULL,
    currency        text        NOT NULL,
    reason          text        NOT NULL,
    status          text        NOT NULL,
    opened_at       timestamptz NOT NULL,
    evidence_due_at timestamptz NOT NULL,
    evidence        text, -- NULL until it is sent

    -- \S is any character that isn't a space.
    CONSTRAINT disputes_details_present
        CHECK (merchant_id ~ '\S' AND payment_id ~ '\S' AND currency ~ '\S' AND reason ~ '\S'),
    CONSTRAINT disputes_amount_above_zero CHECK (amount_cents > 0),
    CONSTRAINT disputes_due_after_opened CHECK (evidence_due_at > opened_at),
    CONSTRAINT disputes_status_known CHECK (status IN ('needs_evidence', 'evidence_sent')),
    CONSTRAINT disputes_evidence_fits_status CHECK ((status = 'evidence_sent') = (evidence IS NOT NULL)),
    CONSTRAINT disputes_evidence_not_blank CHECK (evidence ~ '\S')
);
