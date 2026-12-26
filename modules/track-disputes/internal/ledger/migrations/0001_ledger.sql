-- One entry for each thing that happened to the money of a dispute. Dispute and merchant
-- are only words in here. There is no REFERENCES to the tables of another part, and what
-- that costs stands in chapter 12.
CREATE TABLE ledger_entries (
    id        bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    dispute   text        NOT NULL,
    round     int         NOT NULL CHECK (round > 0),
    reason    text        NOT NULL,
    merchant  text        NOT NULL,
    currency  text        NOT NULL,
    booked_at timestamptz NOT NULL DEFAULT now(),

    -- The same thing happens once. A second try finds this and books nothing.
    UNIQUE (dispute, round, reason)
);

-- What an entry changes on which account, in the smallest unit of its currency. As in
-- Part 3, plus is a debit and minus is a credit. So money that we owe has a minus.
CREATE TABLE ledger_lines (
    entry   bigint NOT NULL REFERENCES ledger_entries (id),
    account text   NOT NULL,
    minor   bigint NOT NULL CHECK (minor <> 0),

    PRIMARY KEY (entry, account)
);

CREATE INDEX ledger_lines_by_account ON ledger_lines (account) INCLUDE (minor);

-- An entry adds up to zero. It's checked at the commit, when all of its lines are there.
CREATE FUNCTION ledger_adds_up() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    total bigint;
BEGIN
    SELECT sum(minor) INTO total FROM ledger_lines WHERE entry = NEW.entry;
    IF total <> 0 THEN
        RAISE EXCEPTION 'the lines of ledger entry % add up to %, and not to zero', NEW.entry, total;
    END IF;
    RETURN NULL;
END $$;

CREATE CONSTRAINT TRIGGER ledger_lines_add_up
    AFTER INSERT ON ledger_lines
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION ledger_adds_up();

-- Nobody changes the books afterwards. A mistake gets an entry of its own.
CREATE FUNCTION ledger_stays() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'the books only grow: % on % is not allowed', TG_OP, TG_TABLE_NAME;
END $$;

CREATE TRIGGER ledger_entries_stay BEFORE UPDATE OR DELETE OR TRUNCATE ON ledger_entries
    FOR EACH STATEMENT EXECUTE FUNCTION ledger_stays();
CREATE TRIGGER ledger_lines_stay BEFORE UPDATE OR DELETE OR TRUNCATE ON ledger_lines
    FOR EACH STATEMENT EXECUTE FUNCTION ledger_stays();
