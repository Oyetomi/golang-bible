package ledger

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// book writes one entry in the caller's transaction. When there is one already with this
// dispute, round and reason, it writes nothing, and looks whether that one says the same.
func book(ctx context.Context, tx pgx.Tx, r Round, reason, currency string, lines []line) error {
	accounts, minors := make([]string, len(lines)), make([]int64, len(lines))
	for i, l := range lines {
		accounts[i], minors[i] = string(l.account), l.minor
	}
	// One statement for the entry and its lines. A repeat must not be an error of the
	// database: after one, PostgreSQL takes nothing more in this transaction, and what the
	// caller has changed in it would be lost too.
	written, err := tx.Exec(ctx, `
		WITH entry AS (
			INSERT INTO ledger_entries (dispute, round, reason, merchant, currency)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (dispute, round, reason) DO NOTHING
			RETURNING id
		)
		INSERT INTO ledger_lines (entry, account, minor)
		SELECT entry.id, line.account, line.minor
		FROM entry, unnest($6::text[], $7::bigint[]) AS line (account, minor)`,
		r.Dispute, r.Number, reason, r.Merchant, currency, accounts, minors)
	if err != nil {
		return fmt.Errorf("book %q for %v: %w", reason, r, err)
	}
	if written.RowsAffected() > 0 {
		return nil
	}
	before, in, err := booked(ctx, tx, r, reason)
	if err != nil {
		return err
	}
	if in != currency || !slices.Equal(before, sorted(lines)) {
		return fmt.Errorf("book %q for %v: %w", reason, r, ErrDiffers)
	}
	return nil
}
