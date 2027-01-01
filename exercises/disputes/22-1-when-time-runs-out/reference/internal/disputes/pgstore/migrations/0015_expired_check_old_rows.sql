-- Now the old rows, while everybody goes on working.
ALTER TABLE disputes
    VALIDATE CONSTRAINT disputes_status_known,
    VALIDATE CONSTRAINT disputes_evidence_fits_status,
    VALIDATE CONSTRAINT disputes_closed_fits_status;
