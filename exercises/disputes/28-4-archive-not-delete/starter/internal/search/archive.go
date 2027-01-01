package search

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound means this caller has no visible dispute with that ID.
var ErrNotFound = errors.New("dispute not found")

// tableFor chooses the live view by default, and the full table only when archived rows are requested.
func tableFor(includeArchived bool) string {
	// TODO: return "search_disputes_live" when includeArchived is false.
	return "search_disputes"
}

// Archive marks a dispute as archived at the given time without deleting its row.
func (s *Store) Archive(ctx context.Context, caller Caller, id string, at time.Time) error {
	// TODO: scope by caller, preserve original archived_at with coalesce, return ErrNotFound on 0 rows.
	_, err := s.pool.Exec(ctx, `UPDATE search_disputes SET archived_at = $2 WHERE id = $1`, id, whole(at))
	return err
}

// Restore returns an archived dispute to live visibility.
func (s *Store) Restore(ctx context.Context, caller Caller, id string) error {
	// TODO: scope by caller and return ErrNotFound when no row matches.
	_, err := s.pool.Exec(ctx, `UPDATE search_disputes SET archived_at = NULL WHERE id = $1`, id)
	return err
}

// Get returns one dispute visible to caller.
func (s *Store) Get(ctx context.Context, caller Caller, id string, includeArchived bool) (Document, error) {
	// TODO: read from tableFor(includeArchived), enforce caller scope, map pgx.ErrNoRows to ErrNotFound.
	return scanDoc(s.pool.QueryRow(ctx, `SELECT `+docColumns+` FROM search_disputes WHERE id = $1`, id))
}
