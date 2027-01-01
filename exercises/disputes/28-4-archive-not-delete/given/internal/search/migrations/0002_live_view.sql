-- Live view: every query that should hide archived disputes reads this view instead
-- of the base table. PostgreSQL merges archived_at IS NULL into the query plan and
-- keeps using the partial indexes.
CREATE VIEW search_disputes_live AS
SELECT *
FROM search_disputes
WHERE archived_at IS NULL;
