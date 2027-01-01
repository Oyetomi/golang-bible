package search

import (
	"context"
	"strings"
)

// Counts returns how many live disputes caller has in each status.
func (s *Store) Counts(ctx context.Context, caller Caller) (map[string]int, error) {
	// TODO: refuse empty caller, scope by merchant_id/staff, and exclude archived rows.
	rows, err := s.pool.Query(ctx, `SELECT status, count(*)::int FROM search_disputes GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// Suggest returns distinct dispute summaries starting with prefix for caller's live disputes.
func (s *Store) Suggest(ctx context.Context, caller Caller, prefix string, limit int) ([]string, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return []string{}, nil
	}
	// TODO: scope by caller, exclude archived rows, and escape LIKE wildcards in prefix.
	rows, err := s.pool.Query(ctx, `
		SELECT summary
		FROM search_disputes
		WHERE summary <> '' AND summary ILIKE $1 || '%'
		GROUP BY summary
		ORDER BY summary COLLATE "C"
		LIMIT $2`, prefix, clampLimit(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		out = append(out, text)
	}
	return out, rows.Err()
}
