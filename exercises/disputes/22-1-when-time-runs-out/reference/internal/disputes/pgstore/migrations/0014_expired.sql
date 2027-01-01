-- The program from before is still running while this runs. It doesn't know this word,
-- and never writes it. Each rule is wider than before, so its own rows still fit.
ALTER TABLE disputes
    DROP CONSTRAINT disputes_status_known,
    ADD CONSTRAINT disputes_status_known
        CHECK (status IN ('needs_evidence', 'evidence_sent', 'accepted', 'won', 'lost', 'expired')) NOT VALID,

    -- Nobody answered, so there is no evidence.
    DROP CONSTRAINT disputes_evidence_fits_status,
    ADD CONSTRAINT disputes_evidence_fits_status
        CHECK (
            (status NOT IN ('evidence_sent', 'lost') OR evidence IS NOT NULL) AND
            (status NOT IN ('needs_evidence', 'accepted', 'expired') OR evidence IS NULL)
        ) NOT VALID,

    DROP CONSTRAINT disputes_closed_fits_status,
    ADD CONSTRAINT disputes_closed_fits_status
        CHECK ((status IN ('accepted', 'won', 'lost', 'expired')) = (closed_at IS NOT NULL)) NOT VALID;
