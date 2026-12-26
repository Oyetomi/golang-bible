-- No old row has a second round, so all of them pass.
ALTER TABLE disputes
    VALIDATE CONSTRAINT disputes_first_round_whole,
    VALIDATE CONSTRAINT disputes_first_evidence_not_blank;
