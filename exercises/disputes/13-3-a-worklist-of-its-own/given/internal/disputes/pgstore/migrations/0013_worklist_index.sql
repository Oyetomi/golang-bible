-- Partial indexes for the disputes worklist. Only open disputes (closed_at IS NULL)
-- enter these indexes, so closed history never slows down the daily worklist.
CREATE INDEX disputes_worklist_open_idx
    ON disputes (merchant_id, opened_at)
    WHERE closed_at IS NULL;

CREATE INDEX disputes_worklist_due_idx
    ON disputes (evidence_due_at, id COLLATE "C")
    WHERE closed_at IS NULL;
