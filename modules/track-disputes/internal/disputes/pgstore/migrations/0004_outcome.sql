-- The program of chapter 5 is still running while this runs, and for a while after
-- it. It doesn't know these two words. Each rule is wider than before, so whatever
-- that program writes for a dispute it does know still fits.
ALTER TABLE disputes
    DROP CONSTRAINT disputes_status_known,
    ADD CONSTRAINT disputes_status_known
        CHECK (status IN ('needs_evidence', 'evidence_sent', 'accepted', 'won', 'lost')) NOT VALID,

    -- The card network decides about what the merchant sent. So the evidence stays.
    DROP CONSTRAINT disputes_evidence_fits_status,
    ADD CONSTRAINT disputes_evidence_fits_status
        CHECK ((status IN ('evidence_sent', 'won', 'lost')) = (evidence IS NOT NULL)) NOT VALID,

    DROP CONSTRAINT disputes_closed_fits_status,
    ADD CONSTRAINT disputes_closed_fits_status
        CHECK ((status IN ('accepted', 'won', 'lost')) = (closed_at IS NOT NULL)) NOT VALID;
