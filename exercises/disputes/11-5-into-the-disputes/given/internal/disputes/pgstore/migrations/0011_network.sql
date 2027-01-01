-- A dispute that the card network opened keeps the network's case number, so the
-- same CHARGEBACK notice arriving twice never opens a second dispute.
-- A withdrawn dispute is won without evidence from the merchant, so won no longer
-- requires evidence; lost and evidence_sent still do.
ALTER TABLE disputes
    ADD COLUMN case_ref text,

    DROP CONSTRAINT disputes_evidence_fits_status,
    ADD CONSTRAINT disputes_evidence_fits_status
        CHECK (
            (status NOT IN ('evidence_sent', 'lost') OR evidence IS NOT NULL) AND
            (status NOT IN ('needs_evidence', 'accepted') OR evidence IS NULL)
        ) NOT VALID;

CREATE UNIQUE INDEX disputes_case_ref_unique ON disputes (case_ref) WHERE case_ref IS NOT NULL;
