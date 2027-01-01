package search

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

// typoThreshold sets how close a misspelled word must be in trigram fallback.
const typoThreshold = "0.35"

// SearchWords finds live disputes matching text for caller, ranked by relevance.
// It queries the weighted full-text index first (combining English stemming with exact
// simple tokens) and falls back to pg_trgm word similarity when full-text finds nothing.
func (s *Store) SearchWords(ctx context.Context, caller Caller, text string, limit int) ([]Hit, error) {
	text = strings.TrimSpace(text)
	if !caller.valid() || text == "" {
		return []Hit{}, nil
	}
	limit = clampLimit(limit)

	rows, err := s.pool.Query(ctx, `
		WITH q AS (
			SELECT websearch_to_tsquery('english', $3) || websearch_to_tsquery('simple', $3) AS tsq
		)
		SELECT `+docColumns+`, ts_rank(search_vec, q.tsq)::float8 AS rank
		FROM search_disputes, q
		WHERE (merchant_id = $1 OR $2::boolean)
		  AND archived_at IS NULL
		  AND q.tsq <> ''::tsquery
		  AND search_vec @@ q.tsq
		ORDER BY rank DESC, opened_at DESC, id COLLATE "C" DESC
		LIMIT $4`, caller.MerchantID, caller.Staff, text, limit)
	if err != nil {
		return nil, err
	}
	hits, err := collectHits(rows, false)
	if err != nil || len(hits) > 0 {
		return hits, err
	}

	// Full-text found nothing; try trigram similarity for typos inside a read-only
	// transaction so SET LOCAL stays scoped to this call.
	err = pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('pg_trgm.word_similarity_threshold', $1, true)`, typoThreshold); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT `+docColumns+`, public.word_similarity($3, trgm_text)::float8 AS rank
			FROM search_disputes
			WHERE (merchant_id = $1 OR $2::boolean)
			  AND archived_at IS NULL
			  AND $3 OPERATOR(public.<%) trgm_text
			ORDER BY public.word_similarity($3, summary) DESC, rank DESC, opened_at DESC, id COLLATE "C" DESC
			LIMIT $4`, caller.MerchantID, caller.Staff, text, limit)
		if err != nil {
			return err
		}
		hits, err = collectHits(rows, true)
		return err
	})
	return hits, err
}

func collectHits(rows pgx.Rows, fuzzy bool) ([]Hit, error) {
	defer rows.Close()
	hits := []Hit{}
	for rows.Next() {
		h, err := scanHit(rows, fuzzy)
		if err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}
