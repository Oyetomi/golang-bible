package statements

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
func Correct(ctx context.Context, pool *pgxpool.Pool, merchants Directory, number, reason string, right []Line, now time.Time) (Document, error) {
	if strings.TrimSpace(reason) == "" {
		return Document{}, ErrNoReason
	}
	sums, err := Add(right)
	if err != nil {
		return Document{}, err
	}
	named, err := Find(ctx, pool, number)
	if err != nil {
		return Document{}, fmt.Errorf("%s: %w", number, err)
	}
	to, err := merchants.Party(ctx, named.Merchant)
	if err != nil {
		return Document{}, fmt.Errorf("who is %s: %w", named.Merchant, err)
	}
	var d Document
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Two people who correct the same month have to take turns. Otherwise both
		// work out the difference to the same document, and the merchant pays twice.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM statement_documents WHERE number = $1 FOR UPDATE`, named.First); err != nil {
			return err
		}
		counts, err := latest(ctx, tx, named.First)
		if err != nil {
			return err
		}
		if sameLines(counts.Lines, right) {
			d = counts
			return nil
		}
		d = Document{
			First: counts.First, Revision: counts.Revision + 1, Reason: reason,
			Merchant: counts.Merchant, Month: counts.Month, To: to,
			Lines: right, Sums: sums, IssuedAt: now.UTC().Truncate(time.Microsecond),
		}
		if d.Due, err = sums.Total.Sub(counts.Sums.Total); err != nil {
			return err
		}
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
