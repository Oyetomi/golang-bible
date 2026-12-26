// Ranges keeps rules with a first and a last day in a table, and shows what Postgres
// notices by itself and what it doesn't.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"meridian/measure/pgserver"
)

const table = `
CREATE EXTENSION btree_gist; -- for "reason WITH ="

CREATE TABLE network_rules (
    reason text      NOT NULL,
    valid  daterange NOT NULL,
    days   integer   NOT NULL CHECK (days BETWEEN 1 AND 60),
    EXCLUDE USING gist (reason WITH =, valid WITH &&)
)`

const gaps = `
SELECT reason, until::text, next::text
FROM (
    SELECT reason, upper(valid) AS until,
        lead(lower(valid)) OVER (PARTITION BY reason ORDER BY valid) AS next
    FROM network_rules
) AS r
WHERE until < next`

func main() {
	log.SetFlags(0)
	ctx := context.Background()
	server, err := pgserver.New()
	check(err)
	defer func() { check(server.Close()) }()
	pool, err := server.Pool(ctx, 0)
	check(err)
	defer pool.Close()
	_, err = pool.Exec(ctx, table)
	check(err)

	for _, row := range []struct {
		reason, valid string
		days          int
	}{
		{"duplicate", "[2026-01-01,2027-04-01)", 18},
		{"duplicate", "[2027-04-01,)", 18},
		{"processing_error", "[2026-01-01,2027-04-01]", 12},
		{"processing_error", "[2027-04-01,)", 8},
		{"processing_error", "[2027-05-01,)", 8},
	} {
		_, err := pool.Exec(ctx, `INSERT INTO network_rules VALUES ($1, $2::text::daterange, $3)`, row.reason, row.valid, row.days)
		var refused *pgconn.PgError
		switch {
		case err == nil:
			fmt.Printf("%-16s  %-24s  ok\n", row.reason, row.valid)
		case errors.As(err, &refused):
			fmt.Printf("%-16s  %-24s  %s\n", row.reason, row.valid, refused.Message)
		default:
			log.Fatal(err)
		}
	}

	rows, err := pool.Query(ctx, gaps)
	check(err)
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (string, error) {
		var reason, until, next string
		err := row.Scan(&reason, &until, &next)
		return fmt.Sprintf("%s has no rule from %s until just before %s", reason, until, next), err
	})
	check(err)
	fmt.Println()
	for _, line := range found {
		fmt.Println(line)
	}
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
