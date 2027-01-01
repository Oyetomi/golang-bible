package board

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// A Row is one line on the board.
type Row struct {
	Dispute       string    `json:"dispute"`
	Merchant      string    `json:"merchant"`
	AmountCents   int64     `json:"amount_cents"`
	Currency      string    `json:"currency"`
	Status        string    `json:"status"`
	StatusAt      time.Time `json:"status_at"`
	Version       int64     `json:"version"`
	Round         int       `json:"round"`
	DueAt         time.Time `json:"due_at"`
	HeldCents     int64     `json:"held_cents"`
	EarlyCents    int64     `json:"early_cents"`
	PassedOnRound int       `json:"passed_on_round"`
	Needs         string    `json:"needs,omitempty"` // what a person should do; mostly nothing
}

// List returns the rows of the edition that is shown, the most urgent first. A dispute of
// which we've heard only from the books or from the network isn't in it yet.
func (b *Board) List(ctx context.Context, now time.Time, limit int) ([]Row, error) {
	rows, err := b.pool.Query(ctx, `
		SELECT dispute, merchant, amount_cents, currency, status, status_at, version, round, due_at,
		       held_cents, early_cents, passed_on_round
		FROM board
		WHERE edition = (SELECT edition FROM board_shown) AND merchant IS NOT NULL AND status_at IS NOT NULL
		ORDER BY due_at, dispute
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Row, error) {
		var r Row
		err := row.Scan(&r.Dispute, &r.Merchant, &r.AmountCents, &r.Currency, &r.Status, &r.StatusAt, &r.Version, &r.Round, &r.DueAt,
			&r.HeldCents, &r.EarlyCents, &r.PassedOnRound)
		r.StatusAt, r.DueAt = r.StatusAt.UTC(), r.DueAt.UTC()
		r.Needs = needs(r, now)
		return r, err
	})
}
