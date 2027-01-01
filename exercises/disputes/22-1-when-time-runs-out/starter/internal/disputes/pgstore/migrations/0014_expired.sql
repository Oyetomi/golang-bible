-- This is a draft: it teaches the table the new word, and nothing else.
ALTER TABLE disputes
    DROP CONSTRAINT disputes_status_known,
    ADD CONSTRAINT disputes_status_known
        CHECK (status IN ('needs_evidence', 'evidence_sent', 'accepted', 'won', 'lost', 'expired'));
