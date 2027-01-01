package search

import (
	"context"
	"strings"
)

// Counts returns how many live disputes caller has in each status.
// Another merchant's disputes and archived disputes never contribute to any key or count.
func (s *Store) Counts(ctx context.Context, caller Caller) (map[string]int, error) {
	out := map[string]int{}
	if !caller.valid() {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT status, count(*)::int
		FROM search_disputes
		WHERE (merchant_id = $1 OR $2::boolean)
		  AND archived_at IS NULL
		GROUP BY status`, caller.MerchantID, caller.Staff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			status string
			n      int
		)
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// Suggest returns distinct summaries starting with prefix from caller's live disputes.
// Wildcards inside prefix are escaped so '%' or '_' never turns autocomplete into a dump.
func (s *Store) Suggest(ctx context.Context, caller Caller, prefix string, limit int) ([]string, error) {
	out := []string{}
	prefix = strings.TrimSpace(prefix)
	if !caller.valid() || prefix == "" {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT summary
		FROM search_disputes
		WHERE (merchant_id = $1 OR $2::boolean)
		  AND archived_at IS NULL
		  AND summary <> ''
		  AND summary ILIKE $3 ESCAPE '\'
		GROUP BY summary
		ORDER BY summary COLLATE "C"
		LIMIT $4`, caller.MerchantID, caller.Staff, escapeLike(prefix)+"%", clampLimit(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		out = append(out, text)
	}
	return out, rows.Err()
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func escapeLike(s string) string { return likeEscaper.Replace(s) }
