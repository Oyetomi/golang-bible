package statements

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Next takes the next number of a series, such as MS-2027-000001. The number belongs
// to the transaction. When that is rolled back, the number is free again, and the next
// one to ask gets it.
//
// The row of the series stays locked until the transaction ends, so everybody else who
// wants a number of this series waits. Call Next as late as you can.
func Next(ctx context.Context, tx pgx.Tx, series string) (string, error) {
	var n int64
	err := tx.QueryRow(ctx, `
		INSERT INTO statement_numbers AS s (series, last) VALUES ($1, 1)
		ON CONFLICT (series) DO UPDATE SET last = s.last + 1
		RETURNING last`, series).Scan(&n)
	if err != nil {
		return "", fmt.Errorf("the next number of %s: %w", series, err)
	}
	return fmt.Sprintf("%s-%06d", series, n), nil
}
