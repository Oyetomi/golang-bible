-- Dele's draft. It works on an empty table.
ALTER TABLE disputes
    ADD COLUMN version   bigint,      -- goes up by one with every change
    ADD COLUMN closed_at timestamptz, -- NULL while the dispute is open

    DROP CONSTRAINT disputes_status_known,
    ADD CONSTRAINT disputes_status_known
        CHECK (status IN ('needs_evidence', 'evidence_sent', 'accepted'));
