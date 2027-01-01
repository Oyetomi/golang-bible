package search

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrNotFound means this caller has no visible dispute with that ID.
var ErrNotFound = errors.New("dispute not found")

// tableFor picks the live view by default and the full base table only when the caller
// explicitly asks for archived disputes.
func tableFor(includeArchived bool) string {
	if includeArchived {
		return "search_disputes"
	}
	return "search_disputes_live"
}

// Archive marks a dispute as archived at the given time without deleting its row.
// Calling Archive twice keeps the original timestamp. Missing and foreign IDs both return ErrNotFound.
func (s *Store) Archive(ctx context.Context, caller Caller, id string, at time.Time) error {
	if !caller.valid() || id == "" {
		return ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE search_disputes
		SET archived_at = coalesce(archived_at, $4)
		WHERE id = $1 AND (merchant_id = $2 OR $3::boolean)`,
		id, caller.MerchantID, caller.Staff, whole(at))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Restore returns an archived dispute to live visibility.
func (s *Store) Restore(ctx context.Context, caller Caller, id string) error {
	if !caller.valid() || id == "" {
		return ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE search_disputes
		SET archived_at = NULL
		WHERE id = $1 AND (merchant_id = $2 OR $3::boolean)`,
		id, caller.MerchantID, caller.Staff)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Get returns one dispute visible to caller. Archived disputes are hidden unless includeArchived is true.
func (s *Store) Get(ctx context.Context, caller Caller, id string, includeArchived bool) (Document, error) {
	if !caller.valid() || id == "" {
		return Document{}, ErrNotFound
	}
	d, err := scanDoc(s.pool.QueryRow(ctx, `
		SELECT `+docColumns+`
		FROM `+tableFor(includeArchived)+`
		WHERE id = $1 AND (merchant_id = $2 OR $3::boolean)`,
		id, caller.MerchantID, caller.Staff))
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	return d, err
}
