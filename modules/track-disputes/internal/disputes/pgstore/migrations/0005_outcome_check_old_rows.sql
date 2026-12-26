-- Now the old rows, while everybody goes on working. All of them fit: they passed
-- narrower rules.
ALTER TABLE disputes
    VALIDATE CONSTRAINT disputes_status_known,
    VALIDATE CONSTRAINT disputes_evidence_fits_status,
    VALIDATE CONSTRAINT disputes_closed_fits_status;
