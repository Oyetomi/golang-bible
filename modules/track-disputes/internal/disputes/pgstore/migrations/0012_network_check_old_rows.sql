-- Now that new rows follow the widened rule, validate existing rows without blocking writes.
ALTER TABLE disputes
    VALIDATE CONSTRAINT disputes_evidence_fits_status;
