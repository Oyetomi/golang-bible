// Package board keeps an overview of all disputes for Meridian's staff. It's a read model:
// a table that is made from the news of other parts, in the shape of one screen.
//
// It decides nothing. Whoever wants to change a dispute, or has to be sure, asks the part
// that owns it.
package board

import (
	"context"
	"embed"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/migrate"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate makes the tables, or brings them up to date.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	return migrate.Run(ctx, pool, "board", files)
}

// A Board is safe for many goroutines.
type Board struct{ pool *pgxpool.Pool }

// New returns the board in this database. Call Migrate first.
func New(pool *pgxpool.Pool) *Board { return &Board{pool} }

// A Round is news from the disputes: a merchant has to answer.
type Round struct {
	Dispute, Merchant string
	AmountCents       int64
	Currency          string
	Number            int // 1 or 2
	DueAt             time.Time
}

// RoundOpened notes a round, in one edition of the board. The newest round wins. All the
// columns that it writes come with every such piece of news, so an old one can be dropped.
func (b *Board) RoundOpened(ctx context.Context, edition int, r Round) error {
	_, err := b.pool.Exec(ctx, `
		INSERT INTO board (edition, dispute, merchant, amount_cents, currency, due_at, round)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (edition, dispute) DO UPDATE
		SET merchant = EXCLUDED.merchant, amount_cents = EXCLUDED.amount_cents,
		    currency = EXCLUDED.currency, due_at = EXCLUDED.due_at, round = EXCLUDED.round
		WHERE board.round < EXCLUDED.round`,
		edition, r.Dispute, r.Merchant, r.AmountCents, r.Currency, r.DueAt, r.Number)
	return err
}

// A Status is news from the disputes: something about this one has changed.
type Status struct {
	Dispute, Name string
	At            time.Time
	Version       int64 // it's one more after each change of the dispute
}

// Money is news from the books: what stands there for a dispute now.
type Money struct {
	Dispute               string
	HeldCents, EarlyCents int64
	Entry                 int64 // the ledger's own number, and a later entry has a higher one
}
