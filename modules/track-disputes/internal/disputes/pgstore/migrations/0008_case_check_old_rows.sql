-- The old rows have none of the three, so they pass. Everybody goes on working meanwhile.
ALTER TABLE disputes
    VALIDATE CONSTRAINT disputes_case_whole,
    VALIDATE CONSTRAINT disputes_due_before_answer;
