-- One row for each price that we have promised to a merchant.
CREATE TABLE quotes (
    id          bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY, -- gaps are fine here
    dispute     text        NOT NULL,
    merchant    text        NOT NULL,
    what        text        NOT NULL,
    price_minor bigint      NOT NULL CHECK (price_minor >= 0),
    currency    text        NOT NULL,
    until       timestamptz NOT NULL, -- the first moment when it's too late
    offered_at  timestamptz NOT NULL,
    accepted_at timestamptz,

    CHECK (until > offered_at),
    CHECK (accepted_at < until)
);
