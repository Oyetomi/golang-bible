-- Everything that has happened to each dispute. Nothing in here ever changes.
CREATE TABLE IF NOT EXISTS dispute_events (
    dispute_id text        NOT NULL,
    version    integer     NOT NULL, -- the event's place in its dispute's list: 1, 2, 3
    name       text        NOT NULL, -- such as evidence_sent
    form       integer     NOT NULL, -- which shape data has; see codec.go
    data       jsonb       NOT NULL,
    who        text        NOT NULL, -- who caused it
    at         timestamptz NOT NULL,

    -- The place before this one. It's NULL for the first event.
    previous   integer GENERATED ALWAYS AS (NULLIF(version - 1, 0)) STORED,

    -- One event in each place. Of two writers who want the same place, one loses.
    CONSTRAINT dispute_events_one_in_each_place PRIMARY KEY (dispute_id, version),
    -- No gaps, and nobody can take an event out of the middle.
    CONSTRAINT dispute_events_no_gaps
        FOREIGN KEY (dispute_id, previous) REFERENCES dispute_events (dispute_id, version),
    CONSTRAINT dispute_events_start_at_one CHECK (version >= 1),
    CONSTRAINT dispute_events_opened_comes_first CHECK ((version = 1) = (name = 'dispute_opened'))
);

-- As in the ledger of Part 3: what is written stays as it is.
CREATE OR REPLACE FUNCTION dispute_events_stay() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'an event has happened: % is not allowed', TG_OP;
END $$;

CREATE OR REPLACE TRIGGER dispute_events_stay BEFORE UPDATE OR DELETE OR TRUNCATE ON dispute_events
    FOR EACH STATEMENT EXECUTE FUNCTION dispute_events_stay();
