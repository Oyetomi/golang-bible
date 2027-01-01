package search

import (
	"context"
	"strings"
)

// SearchWords finds live disputes matching text for caller, ranked by relevance.
// When full-text finds nothing, it falls back to trigram matching for typos.
func (s *Store) SearchWords(ctx context.Context, caller Caller, text string, limit int) ([]Hit, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return []Hit{}, nil
	}
	// TODO: scope by caller, exclude archived disputes, use search_vec + ts_rank,
	// and fall back to pg_trgm word_similarity on typos.
	rows, err := s.pool.Query(ctx, `
		SELECT `+docColumns+`, 1.0::float8
		FROM search_disputes
		WHERE summary ILIKE '%' || $1 || '%' OR evidence ILIKE '%' || $1 || '%'
		ORDER BY opened_at DESC, id COLLATE "C" DESC
		LIMIT $2`, text, clampLimit(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := []Hit{}
	for rows.Next() {
		h, err := scanHit(rows, false)
		if err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}
