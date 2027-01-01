-- What our staff see about each dispute. Nothing in here is the truth. It's a copy, made
-- from the news of three parts, and it can be made again.
CREATE TABLE board (
    edition         int         NOT NULL, -- which copy; see chapter 20, stop 4
    dispute         text        NOT NULL,

    -- From the news that a round was opened. Round says which one these belong to.
    merchant        text,                 -- NULL until we've heard that the dispute exists
    amount_cents    bigint,
    currency        text,
    due_at          timestamptz,
    round           int         NOT NULL DEFAULT 0,

    -- From the disputes, and version is theirs.
    status          text        NOT NULL DEFAULT '',
    status_at       timestamptz,
    version         bigint      NOT NULL DEFAULT 0,

    -- From the books, and entry is the ledger's number for it.
    held_cents      bigint      NOT NULL DEFAULT 0,
    early_cents     bigint      NOT NULL DEFAULT 0,
    entry           bigint      NOT NULL DEFAULT 0,

    -- From the part that talks to the card network: for which round it has the evidence.
    passed_on_round int         NOT NULL DEFAULT 0,

    PRIMARY KEY (edition, dispute)
);

-- Which edition everybody sees. There's one row, or none before the first edition is ready.
CREATE TABLE board_shown (
    only_one boolean PRIMARY KEY DEFAULT true CHECK (only_one),
    edition  int     NOT NULL
);
