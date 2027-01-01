package ledger

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// A Standing is what the books say about a dispute at one moment, over all its rounds.
type Standing struct {
	Held, Early int64 // in the smallest unit: kept from the merchant, and given early
	Currency    string
	LastEntry   int64 // the number of the newest entry, or 0. A later one is higher.
}

// StandingOf adds up what is open for a dispute.
func StandingOf(ctx context.Context, tx pgx.Tx, dispute string) (Standing, error) {
	var s Standing
	err := tx.QueryRow(ctx, `
		SELECT coalesce(-sum(minor) FILTER (WHERE account = 'held/' || merchant), 0)::bigint,
		       coalesce(sum(minor) FILTER (WHERE account = 'early/' || merchant), 0)::bigint,
		       coalesce(max(currency), ''), coalesce(max(id), 0)
		FROM ledger_entries JOIN ledger_lines ON entry = id
		WHERE dispute = $1`, dispute).Scan(&s.Held, &s.Early, &s.Currency, &s.LastEntry)
	if err != nil {
		return Standing{}, fmt.Errorf("add up %s: %w", dispute, err)
	}
	return s, nil
}
