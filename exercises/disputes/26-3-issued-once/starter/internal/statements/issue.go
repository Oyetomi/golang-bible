package statements

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Issue turns a draft into a document. From then on, nothing in it changes, also when
// the merchant moves or gets another name.
//
// Asking again for the same month returns the document that is there. When the lines
// aren't the same any more, that's ErrIssued.
//
// TODO: this draft takes a number and writes a document each time it's called. It
// doesn't notice when write says false, so that number belongs to nothing. And it
// writes the merchant's ID where the legal name and the address belong.
func Issue(ctx context.Context, pool *pgxpool.Pool, merchants Directory, draft Draft, now time.Time) (Document, error) {
	sums, err := Add(draft.Lines)
	if err != nil {
		return Document{}, err
	}
	d := Document{
		Revision: 1, Merchant: draft.Merchant, Month: draft.Month,
		To:    Party{LegalName: draft.Merchant, Address: []string{"see the list of merchants"}},
		Lines: draft.Lines, Sums: sums, Due: sums.Total, IssuedAt: now.UTC().Truncate(time.Microsecond),
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if d.Number, err = Next(ctx, tx, series(now)); err != nil {
			return err
		}
		d.First = d.Number
		_, err := write(ctx, tx, d)
		return err
	})
	if err != nil {
		return Document{}, err
	}
	return d, nil
}

// series is the series that a document issued now gets its number from.
func series(now time.Time) string { return fmt.Sprintf("MS-%d", now.UTC().Year()) }
