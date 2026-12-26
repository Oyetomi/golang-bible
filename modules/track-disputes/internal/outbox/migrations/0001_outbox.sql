-- Messages that have to leave. Each is written in the same transaction as the change
-- that it tells about.
CREATE TABLE outbox (
    position bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    -- What the message is about, such as D-17.
    about text NOT NULL CHECK (about <> ''),

    -- The message, finished. json keeps every byte of it, and jsonb wouldn't.
    id text NOT NULL,
    subject text NOT NULL,
    happened_at timestamptz NOT NULL,
    correlation_id text NOT NULL,
    causation_id text NOT NULL,
    data json NOT NULL,

    -- What the forwarder notes. sent_at is NULL until there's a receipt, and refused
    -- is how often there was none.
    sent_at timestamptz,
    refused int NOT NULL DEFAULT 0,
    last_error text,
    next_try_at timestamptz NOT NULL DEFAULT now()
);

-- Only messages that still wait are in these two, so they stay short, however many
-- have left. The first is for the oldest ones, the second for all about one thing.
CREATE INDEX outbox_waiting ON outbox (position) WHERE sent_at IS NULL;
CREATE INDEX outbox_waiting_about ON outbox (about, position) WHERE sent_at IS NULL;

-- PostgreSQL plans a query by what it last counted, and removes old versions of rows
-- when there are enough of them. By default, "enough" is a share of the whole table.
-- That's too late for one where every row changes and a line can grow in a minute.
ALTER TABLE outbox SET (
    autovacuum_analyze_scale_factor = 0,
    autovacuum_analyze_threshold = 1000,
    autovacuum_vacuum_scale_factor = 0,
    autovacuum_vacuum_threshold = 1000
);
