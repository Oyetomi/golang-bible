-- One row for each document that has left the house. A document is read as a whole and
-- never changed, so its lines are kept inside it.
CREATE TABLE statement_documents (
    number      text        PRIMARY KEY,
    first       text        NOT NULL REFERENCES statement_documents (number),
    revision    int         NOT NULL CHECK (revision > 0),
    reason      text        NOT NULL,
    merchant    text        NOT NULL,
    month       text        NOT NULL CHECK (month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
    currency    text        NOT NULL,

    -- Copies from the day of issue, and not links to where they came from.
    legal_name  text        NOT NULL CHECK (legal_name <> ''),
    address     text[]      NOT NULL CHECK (cardinality(address) > 0),
    lines       jsonb       NOT NULL,

    -- The sums as they were worked out that day. The rule for them may change later.
    rates       jsonb       NOT NULL,
    net_minor   bigint      NOT NULL,
    tax_minor   bigint      NOT NULL,
    total_minor bigint      NOT NULL CHECK (total_minor = net_minor + tax_minor),
    due_minor   bigint      NOT NULL,
    issued_at   timestamptz NOT NULL,

    UNIQUE (first, revision),
    -- The first document stands for itself, and a correction gives a reason.
    CHECK ((revision = 1) = (number = first)),
    CHECK ((revision = 1) = (reason = ''))
);

-- A merchant has one statement for a month in one currency, however often it's asked for.
CREATE UNIQUE INDEX statement_documents_once
    ON statement_documents (merchant, month, currency)
    WHERE revision = 1;

CREATE FUNCTION statement_stays() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'an issued document never changes: % on % is not allowed', TG_OP, TG_TABLE_NAME;
END $$;

CREATE TRIGGER statement_documents_stay
    BEFORE UPDATE OR DELETE OR TRUNCATE ON statement_documents
    FOR EACH STATEMENT EXECUTE FUNCTION statement_stays();
