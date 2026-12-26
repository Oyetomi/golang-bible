-- What decided about the dates of a dispute. The program of chapter 9 doesn't know these
-- columns, and leaves them empty. So do all old rows: nobody wrote it down back then, and
-- we don't invent it now.
ALTER TABLE disputes
    ADD COLUMN case_opened_at timestamptz, -- the network's moment; opened_at is ours
    ADD COLUMN rules_from     date,        -- the first day of the edition that held then
    ADD COLUMN answer_by      timestamptz, -- until when the network wants our answer

    ADD CONSTRAINT disputes_case_whole
        CHECK (num_nulls(case_opened_at, rules_from, answer_by) IN (0, 3)) NOT VALID,
    -- Empty passes here: a comparison with NULL is neither true nor false.
    ADD CONSTRAINT disputes_due_before_answer
        CHECK (evidence_due_at <= answer_by) NOT VALID;
