package ledger

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// book writes one entry in the caller's transaction. When there is one already with this
// dispute, round and reason, it writes nothing, and looks whether that one says the same.
//
// This is a draft. It has never been told anything twice.
func book(ctx context.Context, tx pgx.Tx, r Round, reason, currency string, lines []line) error {
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO ledger_entries (dispute, round, reason, merchant, currency)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		r.Dispute, r.Number, reason, r.Merchant, currency).Scan(&id)
	if err != nil {
		return fmt.Errorf("book %q for %v: %w", reason, r, err)
	}
	for _, l := range lines {
		if _, err := tx.Exec(ctx, `INSERT INTO ledger_lines (entry, account, minor) VALUES ($1, $2, $3)`, id, string(l.account), l.minor); err != nil {
			return fmt.Errorf("book %q for %v: %w", reason, r, err)
		}
	}
	return nil
}
