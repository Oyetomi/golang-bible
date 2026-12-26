-- One row for each early credit. The program of chapter 8 doesn't know this table, and
-- that does no harm: it can't give a credit, and it can't lose one either.
CREATE TABLE early_credits (
    -- Counts up over all disputes. Within one of them, that's the order in which the
    -- credits were given. A time wouldn't do, because clocks are set back now and then.
    place        bigint      NOT NULL GENERATED ALWAYS AS IDENTITY,
    dispute_id   text        NOT NULL REFERENCES disputes (id),
    id           text        NOT NULL, -- finance's number, such as F-301
    amount_cents bigint      NOT NULL,
    currency     text        NOT NULL,
    given_at     timestamptz NOT NULL,

    PRIMARY KEY (dispute_id, id),
    CONSTRAINT early_credits_details_present CHECK (id ~ '\S' AND currency ~ '\S'),
    CONSTRAINT early_credits_amount_above_zero CHECK (amount_cents > 0)
    -- "Together no more than the disputed amount" can't stand here: a CHECK only sees
    -- the one row that is being written. The program guards that rule.
);
