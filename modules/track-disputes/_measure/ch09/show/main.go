// Show prints the transcripts of Postgres that chapter 9 quotes. Its argument says which
// one. D-1 is a dispute about 42.50.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes/pgstore"
	"meridian/internal/pgtest"
)

func main() {
	log.SetFlags(0)
	shows := map[string]func(context.Context, *pgxpool.Pool) error{"alone": alone, "trap": trap, "check": check}
	if len(os.Args) != 2 || shows[os.Args[1]] == nil {
		log.Fatal("name one of alone, trap, check")
	}
	ctx := context.Background()
	address, remove, err := pgtest.Open(ctx)
	must(err)
	pool, err := pgxpool.New(ctx, address)
	must(err)
	must(pgstore.Migrate(ctx, pool))
	_, err = pool.Exec(ctx, `
		INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at)
		VALUES ('M-4', 'P-88', 4250, 'USD', 'goods_not_received', 'needs_evidence', now(), now() + interval '7 days')`)
	must(err)
	err = shows[os.Args[1]](ctx, pool)
	pool.Close()
	must(errors.Join(err, remove()))
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

const (
	sum    = `SELECT coalesce(sum(amount_cents), 0)::bigint FROM early_credits WHERE dispute_id = 'D-1'`
	insert = `INSERT INTO early_credits (dispute_id, id, amount_cents, currency, given_at) VALUES ('D-1', $1, $2, 'USD', now())`
)

// alone lets two transactions look at the credits before either of them writes.
func alone(ctx context.Context, pool *pgxpool.Pool) error {
	farah, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	tove, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	look := func(who string, tx pgx.Tx, wants int64) error {
		var given int64
		err := tx.QueryRow(ctx, sum).Scan(&given)
		fmt.Printf("%-6s looks:  %d cents given, so %d more fit into 4250\n", who, given, wants)
		return err
	}
	give := func(who string, tx pgx.Tx, number string, cents int64) error {
		_, err := tx.Exec(ctx, insert, number, cents)
		if err == nil {
			err = tx.Commit(ctx)
		}
		fmt.Printf("%-6s writes: %s, %d cents, and commits: %s\n", who, number, cents, said(err))
		return nil
	}
	if err := errors.Join(look("Farah", farah, 2000), look("Tove", tove, 3000), give("Farah", farah, "F-301", 2000), give("Tove", tove, "F-302", 3000)); err != nil {
		return err
	}
	var given int64
	err = pool.QueryRow(ctx, sum).Scan(&given)
	fmt.Printf("\nD-1 is about 4250 cents, and %d cents are given\n", given)
	return err
}

// trap asks for the lock and for the credits in one query, and then in two.
func trap(ctx context.Context, pool *pgxpool.Pool) error {
	const (
		together = `SELECT d.version, c.id
			FROM disputes d LEFT JOIN early_credits c ON c.dispute_id = d.id
			WHERE d.id = 'D-1' FOR UPDATE OF d`
		lock = `SELECT version FROM disputes WHERE id = 'D-1' FOR UPDATE`
		list = `SELECT count(*), coalesce(min(id), '') FROM early_credits WHERE dispute_id = 'D-1'`
	)
	for _, twoQueries := range []bool{false, true} {
		if _, err := pool.Exec(ctx, `DELETE FROM early_credits; UPDATE disputes SET version = 1`); err != nil {
			return err
		}
		farah, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := farah.Exec(ctx, lock); err != nil {
			return err
		}
		type view struct {
			version int64
			credits string
			err     error
		}
		seen := make(chan view)
		go func() {
			seen <- func() (v view) {
				v.err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
					if twoQueries {
						var n int
						if err := tx.QueryRow(ctx, lock).Scan(&v.version); err != nil {
							return err
						}
						err := tx.QueryRow(ctx, list).Scan(&n, &v.credits)
						v.credits = fmt.Sprintf("%d early credit, %s", n, v.credits)
						return err
					}
					var id *string
					err := tx.QueryRow(ctx, together).Scan(&v.version, &id)
					if v.credits = "no early credit"; id != nil {
						v.credits = *id
					}
					return err
				})
				return v
			}()
		}()
		if err := waiting(ctx, pool); err != nil {
			return err
		}
		if _, err := farah.Exec(ctx, insert, "F-301", 2000); err != nil {
			return err
		}
		if _, err := farah.Exec(ctx, `UPDATE disputes SET version = 2 WHERE id = 'D-1'`); err != nil {
			return err
		}
		if err := farah.Commit(ctx); err != nil {
			return err
		}
		v := <-seen
		if v.err != nil {
			return v.err
		}
		what := "one query that locks and joins"
		if twoQueries {
			what = "one query that locks, and then one that reads"
		}
		fmt.Printf("%s:\n  Farah has the lock, and gives F-301.\n  Tove waited, and now sees version %d with %s.\n\n", what, v.version, v.credits)
	}
	return nil
}

// waiting returns when somebody waits for a lock.
func waiting(ctx context.Context, pool *pgxpool.Pool) error {
	for range 1000 {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return errors.New("nobody waited for the lock")
}

// check tries to give rule 5 to the database.
func check(ctx context.Context, pool *pgxpool.Pool) error {
	for _, sql := range []string{
		`ALTER TABLE early_credits ADD CHECK (
  (SELECT sum(amount_cents) FROM early_credits) <= 4250)`,
		`ALTER TABLE disputes
  ADD COLUMN credited_cents bigint NOT NULL DEFAULT 0,
  ADD CONSTRAINT disputes_credits_fit
    CHECK (credited_cents <= amount_cents)`,
		`UPDATE disputes SET credited_cents = credited_cents + 2000
  WHERE id = 'D-1'`,
		`UPDATE disputes SET credited_cents = credited_cents + 3000
  WHERE id = 'D-1'`,
	} {
		_, err := pool.Exec(ctx, sql)
		fmt.Printf("%s;\n%s\n\n", sql, said(err))
	}
	return nil
}

func said(err error) string {
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		return "ERROR " + pg.Code + ": " + pg.Message
	}
	if err != nil {
		return err.Error()
	}
	return "ok"
}
