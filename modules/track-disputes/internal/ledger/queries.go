package ledger

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"meridian/internal/money"
)

// String is for our log.
func (r Round) String() string { return fmt.Sprintf("round %d of %s", r.Number, r.Dispute) }

// whileHeld books something that only makes sense while money is held for the round. Lines
// gets what is open. When the round is over, only a repeat is fine.
func whileHeld(ctx context.Context, tx pgx.Tx, r Round, reason string, lines func(merchant string, open openAmounts) []line) error {
	open, currency, err := stillOpen(ctx, tx, r)
	if err != nil {
		return err
	}
	if open.held == 0 {
		before, _, err := booked(ctx, tx, r, reason)
		if err == nil && len(before) == 0 {
			err = fmt.Errorf("book %q for %v: %w", reason, r, ErrNothingHeld)
		}
		return err // nil when this was booked before the end
	}
	return book(ctx, tx, r, reason, currency, lines(r.Merchant, open))
}

// stillOpen adds up what is held for a round, and what was given early.
//
// It locks the hold until the transaction ends. "Won" and "lost" have different keys, so
// without the lock, two callers could both find the round open and both end it.
func stillOpen(ctx context.Context, tx pgx.Tx, r Round) (open openAmounts, currency string, err error) {
	err = tx.QueryRow(ctx, `
		SELECT currency FROM ledger_entries
		WHERE dispute = $1 AND round = $2 AND reason = 'hold' FOR UPDATE`, r.Dispute, r.Number).Scan(&currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return openAmounts{}, "", nil
	}
	if err != nil {
		return openAmounts{}, "", fmt.Errorf("lock %v: %w", r, err)
	}
	err = tx.QueryRow(ctx, `
		SELECT coalesce(-sum(minor) FILTER (WHERE account = $3), 0)::bigint,
		       coalesce(sum(minor) FILTER (WHERE account = $4), 0)::bigint
		FROM ledger_entries JOIN ledger_lines ON entry = id
		WHERE dispute = $1 AND round = $2`,
		r.Dispute, r.Number, string(heldOf(r.Merchant)), string(earlyOf(r.Merchant))).Scan(&open.held, &open.early)
	if err != nil {
		return openAmounts{}, "", fmt.Errorf("add up %v: %w", r, err)
	}
	return open, currency, nil
}

// lossOf finds out how much a round has cost.
func lossOf(ctx context.Context, tx pgx.Tx, r Round) (amount int64, currency string, err error) {
	err = tx.QueryRow(ctx, `
		SELECT -minor, currency
		FROM ledger_entries JOIN ledger_lines ON entry = id
		WHERE dispute = $1 AND round = $2 AND account = $3`, r.Dispute, r.Number, string(network)).Scan(&amount, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNoLoss
	}
	if err != nil {
		return 0, "", fmt.Errorf("look for the loss of %v: %w", r, err)
	}
	return amount, currency, nil
}

// booked returns the lines of one entry, or none when there is no such entry.
func booked(ctx context.Context, tx pgx.Tx, r Round, reason string) (lines []line, currency string, err error) {
	rows, err := tx.Query(ctx, `
		SELECT account, minor, currency
		FROM ledger_entries JOIN ledger_lines ON entry = id
		WHERE dispute = $1 AND round = $2 AND reason = $3`, r.Dispute, r.Number, reason)
	if err != nil {
		return nil, "", fmt.Errorf("look for %q for %v: %w", reason, r, err)
	}
	var l line
	_, err = pgx.ForEachRow(rows, []any{&l.account, &l.minor, &currency}, func() error {
		lines = append(lines, l)
		return nil
	})
	if err != nil {
		return nil, "", fmt.Errorf("look for %q for %v: %w", reason, r, err)
	}
	return sorted(lines), currency, nil
}

func sorted(lines []line) []line {
	return slices.SortedFunc(slices.Values(lines), func(a, b line) int { return cmp.Compare(a.account, b.account) })
}

// A Balance is what stands on one account, in one currency.
type Balance struct {
	Account string
	Amount  money.Money
}

// Balances adds up every account. In one currency, they add up to zero together.
//
// This is for people and for checks. No part of the program may decide anything by the
// names of our accounts.
func Balances(ctx context.Context, db interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}) ([]Balance, error) {
	rows, err := db.Query(ctx, `
		SELECT account, currency, sum(minor)::bigint
		FROM ledger_entries JOIN ledger_lines ON entry = id
		GROUP BY account, currency ORDER BY account, currency`)
	if err != nil {
		return nil, fmt.Errorf("add up the accounts: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Balance, error) {
		var b Balance
		var currency string
		var minor int64
		err := row.Scan(&b.Account, &currency, &minor)
		if err != nil {
			return b, err
		}
		b.Amount, err = money.Restore(minor, currency)
		return b, err
	})
}
