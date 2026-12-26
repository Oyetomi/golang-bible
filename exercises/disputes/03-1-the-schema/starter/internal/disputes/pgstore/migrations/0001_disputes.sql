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

    -- TODO: this table accepts an amount of -4250, a merchant without a name and a
    -- status of 'banana'. Add a constraint for each rule. Here is the first one:
    CONSTRAINT disputes_due_after_opened CHECK (evidence_due_at > opened_at)
);
