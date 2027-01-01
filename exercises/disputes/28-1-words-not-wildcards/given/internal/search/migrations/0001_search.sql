CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;

CREATE TABLE search_disputes (
    id           text        PRIMARY KEY,
    merchant_id  text        NOT NULL CHECK (merchant_id <> ''),
    payment_id   text        NOT NULL CHECK (payment_id <> ''),
    status       text        NOT NULL CHECK (status <> ''),
    reason       text        NOT NULL CHECK (reason <> ''),
    summary      text        NOT NULL DEFAULT '',
    evidence     text        NOT NULL DEFAULT '',
    amount_minor bigint      NOT NULL CHECK (amount_minor > 0),
    currency     text        NOT NULL CHECK (currency <> ''),
    opened_at    timestamptz NOT NULL,
    archived_at  timestamptz,

    -- Summary and reason carry weight A; exact tokens/IDs/non-English words carry B;
    -- longer evidence text carries C so a summary match ranks above a passing mention.
    search_vec   tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english', coalesce(summary, '') || ' ' || coalesce(reason, '')), 'A') ||
        setweight(to_tsvector('simple', coalesce(id, '') || ' ' || coalesce(payment_id, '') || ' ' || coalesce(summary, '')), 'B') ||
        setweight(to_tsvector('english', coalesce(evidence, '')), 'C')
    ) STORED,

    -- Combined text for trigram typo fallback.
    trgm_text    text GENERATED ALWAYS AS (
        coalesce(summary, '') || ' ' || coalesce(reason, '') || ' ' || coalesce(evidence, '')
    ) STORED
);

-- Inverted index for word search.
CREATE INDEX search_disputes_fts_idx
    ON search_disputes USING GIN (search_vec);

-- Trigram index for typo-tolerant fallback.
CREATE INDEX search_disputes_trgm_idx
    ON search_disputes USING GIN (trgm_text public.gin_trgm_ops);

-- Partial B-tree indexes for live browsing and keyset pagination.
CREATE INDEX search_disputes_live_opened_idx
    ON search_disputes (merchant_id, opened_at DESC, id COLLATE "C" DESC)
    WHERE archived_at IS NULL;

CREATE INDEX search_disputes_live_amount_idx
    ON search_disputes (merchant_id, amount_minor DESC, id COLLATE "C" DESC)
    WHERE archived_at IS NULL;

CREATE INDEX search_disputes_all_live_opened_idx
    ON search_disputes (opened_at DESC, id COLLATE "C" DESC)
    WHERE archived_at IS NULL;

CREATE INDEX search_disputes_all_live_amount_idx
    ON search_disputes (amount_minor DESC, id COLLATE "C" DESC)
    WHERE archived_at IS NULL;

CREATE INDEX search_disputes_live_status_idx
    ON search_disputes (merchant_id, status)
    WHERE archived_at IS NULL;
