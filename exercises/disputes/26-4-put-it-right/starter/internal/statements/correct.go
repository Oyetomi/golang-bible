package statements

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNoReason means that a correction doesn't say why it was made.
var ErrNoReason = errors.New("a correction needs a reason")

// Correct puts a month right. Right are all the lines that its statement should have
// had, and not only the ones that change. The number can be the statement's or that of
// one of its corrections.
//
// What was issued stays as it is. Correct issues a new document that names the
// statement and asks for the difference to what counted until now. When these lines
// count already, it returns the document that says so.
//
// TODO: this draft always compares with the first statement and always writes revision
// 2, so it can correct a month only once. It asks the merchant for the whole amount
// again, and it takes a correction without a reason.
func Correct(ctx context.Context, pool *pgxpool.Pool, merchants Directory, number, reason string, right []Line, now time.Time) (Document, error) {
	sums, err := Add(right)
	if err != nil {
		return Document{}, err
	}
	was, err := Find(ctx, pool, number)
	if err != nil {
		return Document{}, fmt.Errorf("%s: %w", number, err)
	}
	to, err := merchants.Party(ctx, was.Merchant)
	if err != nil {
		return Document{}, fmt.Errorf("who is %s: %w", was.Merchant, err)
	}
	d := Document{
		First: was.First, Revision: 2, Reason: reason,
		Merchant: was.Merchant, Month: was.Month, To: to,
		Lines: right, Sums: sums, Due: sums.Total, IssuedAt: now.UTC().Truncate(time.Microsecond),
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if d.Number, err = Next(ctx, tx, series(now)); err != nil {
			return err
		}
		written, err := write(ctx, tx, d)
		if err == nil && !written {
			return fmt.Errorf("revision %d of %s is there already", d.Revision, d.First)
		}
		return err
	})
	if err != nil {
		return Document{}, err
	}
	return d, nil
}

// latest returns the document that counts for a month: its last correction, or the
// statement when there is none.
func latest(ctx context.Context, db querier, first string) (Document, error) {
	return read(ctx, db, `first = $1 ORDER BY revision DESC LIMIT 1`, first)
}
