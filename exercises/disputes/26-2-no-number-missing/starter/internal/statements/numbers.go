package statements

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Next takes the next number of a series, such as MS-2027-000001. The number belongs
// to the transaction. When that is rolled back, the number is free again, and the next
// one to ask gets it.
//
// TODO: this draft reads the last number and writes the next one. Two programs can read
// the same number before either of them writes. Find a way in which the second one has
// to wait.
func Next(ctx context.Context, tx pgx.Tx, series string) (string, error) {
	var n int64
	err := tx.QueryRow(ctx, `SELECT last FROM statement_numbers WHERE series = $1`, series).Scan(&n)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	n++
	_, err = tx.Exec(ctx, `
		INSERT INTO statement_numbers (series, last) VALUES ($1, $2)
		ON CONFLICT (series) DO UPDATE SET last = $2`, series, n)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%06d", series, n), nil
}
