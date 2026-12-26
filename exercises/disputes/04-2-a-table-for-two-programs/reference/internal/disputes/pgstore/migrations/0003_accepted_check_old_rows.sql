-- NOT VALID in the file before means: check new rows, and leave the old ones for
-- later. This is later. It reads the whole table, and everybody can go on working.
ALTER TABLE disputes
    VALIDATE CONSTRAINT disputes_status_known,
    VALIDATE CONSTRAINT disputes_closed_fits_status;
