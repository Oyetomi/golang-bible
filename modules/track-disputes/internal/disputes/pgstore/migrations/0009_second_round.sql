-- The columns that were here before belong to the round that runs now. So the program of
-- chapter 9 can work with a dispute in its second round, and needs to know nothing of it.
-- What the first round came to moves into columns of its own.
ALTER TABLE disputes
    ADD COLUMN second_opened_at timestamptz, -- the network's moment; NULL without a second round
    ADD COLUMN first_due_at     timestamptz,
    ADD COLUMN first_evidence   text,
    ADD COLUMN first_closed_at  timestamptz,

    ADD CONSTRAINT disputes_first_round_whole
        CHECK (num_nulls(second_opened_at, first_due_at, first_evidence, first_closed_at) IN (0, 4)) NOT VALID,
    ADD CONSTRAINT disputes_first_evidence_not_blank
        CHECK (first_evidence ~ '\S') NOT VALID;
