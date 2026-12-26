-- What a dispute's events added up to at some version. Only a head start: every
-- row can be deleted at any time, and nothing is lost.
CREATE TABLE IF NOT EXISTS dispute_snapshots (
    dispute_id text    PRIMARY KEY,
    version    integer NOT NULL,
    form       integer NOT NULL, -- which code made it; see snapshot.go
    state      jsonb   NOT NULL,

    FOREIGN KEY (dispute_id, version) REFERENCES dispute_events (dispute_id, version)
);
