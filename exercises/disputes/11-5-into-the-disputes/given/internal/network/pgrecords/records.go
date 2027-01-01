// Package pgrecords stores network.PassedOn receipts in PostgreSQL so restarting
// disputesd never loses track of which rounds have already been sent to the card network.
package pgrecords

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/network"
)

// Store implements network.Records backed by the network_passed_on table.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a Store using pool. Call Migrate first.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Keep records that the network has the evidence for p.Ref. A second call for the
// same round changes nothing.
func (s *Store) Keep(ctx context.Context, p network.PassedOn) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO network_passed_on (case_ref, round, at, receipt)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (case_ref, round) DO NOTHING`,
		p.Case, p.Round, p.At.UTC(), p.Receipt,
	)
	if err != nil {
		return fmt.Errorf("keep passed-on record for %s round %d: %w", p.Case, p.Round, err)
	}
	return nil
}

// Find reports whether evidence for ref has already been passed on.
func (s *Store) Find(ctx context.Context, ref network.Ref) (network.PassedOn, bool, error) {
	var (
		at      time.Time
		receipt string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT at, receipt
		FROM network_passed_on
		WHERE case_ref = $1 AND round = $2`,
		ref.Case, ref.Round,
	).Scan(&at, &receipt)
	if errors.Is(err, pgx.ErrNoRows) {
		return network.PassedOn{}, false, nil
	}
	if err != nil {
		return network.PassedOn{}, false, fmt.Errorf("find passed-on record for %s round %d: %w", ref.Case, ref.Round, err)
	}
	return network.PassedOn{Ref: ref, At: at.UTC(), Receipt: receipt}, true, nil
}
