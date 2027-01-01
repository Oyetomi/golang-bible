package statements

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// errOtherFirst ends a transaction whose month somebody else has just issued.
var errOtherFirst = errors.New("somebody else was first")

// Issue turns a draft into a document. From then on, nothing in it changes, also when
// the merchant moves or gets another name.
//
// Asking again for the same month returns the document that is there. When the lines
// aren't the same any more, that's ErrIssued.
func Issue(ctx context.Context, pool *pgxpool.Pool, merchants Directory, draft Draft, now time.Time) (Document, error) {
	sums, err := Add(draft.Lines)
	if err != nil {
		return Document{}, err
	}
	// Most repeats come long after the first time. They don't need a number, so they
	// don't have to wait for one.
	was, err := original(ctx, pool, draft.Merchant, draft.Month, sums.Net.Currency())
	if !errors.Is(err, ErrNotFound) {
		return again(was, draft, err)
	}
	to, err := merchants.Party(ctx, draft.Merchant)
	if err != nil {
		return Document{}, fmt.Errorf("who is %s: %w", draft.Merchant, err)
	}
	d := Document{
		Revision: 1, Merchant: draft.Merchant, Month: draft.Month, To: to,
		Lines: draft.Lines, Sums: sums, Due: sums.Total, IssuedAt: now.UTC().Truncate(time.Microsecond),
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// The number comes last of all, because it makes everybody else wait.
		if d.Number, err = Next(ctx, tx, series(now)); err != nil {
			return err
		}
		d.First = d.Number
		written, err := write(ctx, tx, d)
		if err == nil && !written {
			return errOtherFirst // gives the number back
		}
		return err
	})
	if errors.Is(err, errOtherFirst) {
		was, err := original(ctx, pool, draft.Merchant, draft.Month, sums.Net.Currency())
		return again(was, draft, err)
	}
	if err != nil {
		return Document{}, err
	}
	return d, nil
}

// again answers somebody who asks for a month that has been issued.
func again(was Document, draft Draft, err error) (Document, error) {
	if err != nil {
		return Document{}, err
	}
	if !sameLines(was.Lines, draft.Lines) {
		return was, fmt.Errorf("%s for %s is %s: %w", draft.Month, draft.Merchant, was.Number, ErrIssued)
	}
	return was, nil
}

// series is the series that a document issued now gets its number from.
func series(now time.Time) string { return fmt.Sprintf("MS-%d", now.UTC().Year()) }
