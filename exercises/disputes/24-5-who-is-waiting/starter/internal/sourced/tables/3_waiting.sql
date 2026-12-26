-- The worklist: disputes that wait for the merchant's evidence. It's worked out
-- from the events, so it can be thrown away and made again.
CREATE TABLE IF NOT EXISTS disputes_waiting (
    dispute_id   text        PRIMARY KEY,
    merchant_id  text        NOT NULL,
    amount_cents bigint      NOT NULL,
    currency     text        NOT NULL,
    until        timestamptz -- NULL while nobody waits for the merchant
);

CREATE INDEX IF NOT EXISTS disputes_waiting_until ON disputes_waiting (until) WHERE until IS NOT NULL;
