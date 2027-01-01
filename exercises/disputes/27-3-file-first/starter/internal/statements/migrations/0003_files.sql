-- Where the file of a document lies. It's a table of its own, because a document never
-- changes, and its file comes a moment later.
CREATE TABLE statement_files (
    number   text        PRIMARY KEY REFERENCES statement_documents (number),
    file     text        NOT NULL UNIQUE,
    size     bigint      NOT NULL CHECK (size > 0),
    filed_at timestamptz NOT NULL
);
