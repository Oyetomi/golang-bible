-- One row for each round that we follow. It holds what we know about the round, and the
-- moment when we have to look at it again.
CREATE TABLE chases (
    dispute   text        NOT NULL,
    round     int         NOT NULL CHECK (round > 0),
    merchant  text        NOT NULL,
    due_at    timestamptz NOT NULL,
    answer_by timestamptz NOT NULL,
    state     text        NOT NULL CHECK (state IN ('waiting', 'reminded', 'closing', 'passing', 'stuck', 'done')),
    since     timestamptz NOT NULL, -- when this state began

    -- NULL when only news can change something.
    wake_at timestamptz CHECK ((wake_at IS NULL) = (state IN ('stuck', 'done'))),

    -- What went wrong when we wanted to wake it.
    failed     int  NOT NULL DEFAULT 0,
    last_error text,

    PRIMARY KEY (dispute, round)
);

-- Only rounds with a time are in here. The next one is always at the front.
CREATE INDEX chases_next ON chases (wake_at) WHERE wake_at IS NOT NULL;
