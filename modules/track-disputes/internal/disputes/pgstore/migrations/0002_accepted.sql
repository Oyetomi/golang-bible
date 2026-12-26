-- The program of chapter 3 is still running while this runs, and for a while
-- after it. It doesn't mention the new columns, so each of them must have a value
-- without its help.
ALTER TABLE disputes
    ADD COLUMN version   bigint NOT NULL DEFAULT 1, -- goes up by one with every change
    ADD COLUMN closed_at timestamptz,               -- NULL while the dispute is open

    DROP CONSTRAINT disputes_status_known,
    ADD CONSTRAINT disputes_status_known
        CHECK (status IN ('needs_evidence', 'evidence_sent', 'accepted')) NOT VALID,

    -- This also protects an accepted dispute from the program of chapter 3, which
    -- doesn't know the word. It can write another status, but it leaves closed_at.
    ADD CONSTRAINT disputes_closed_fits_status
        CHECK ((status = 'accepted') = (closed_at IS NOT NULL)) NOT VALID;
