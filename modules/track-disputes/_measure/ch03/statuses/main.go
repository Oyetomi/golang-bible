// Statuses measures what it costs to change the list of allowed statuses in a table
// that is in use: with an enum, and with a CHECK constraint.
//
// While each change runs, another connection updates one row again and again. The
// longest of those updates says how long the change made everybody wait.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes/pgstore"
	"meridian/measure/pgserver"
)

const (
	two   = `'needs_evidence', 'evidence_sent'`
	three = two + `, 'accepted'`
	fits  = `CONSTRAINT with_enum_fits CHECK ((status = 'evidence_sent') = (evidence IS NOT NULL))`
)

// A change is one or more transactions, and undo brings the old list back.
type change struct {
	name string
	do   []string
	undo string
}

var (
	enumAdd  = `ALTER TYPE dispute_status ADD VALUE 'accepted'`
	enumDrop = `BEGIN;
		CREATE TYPE new_status AS ENUM (` + two + `);
		ALTER TABLE with_enum DROP CONSTRAINT with_enum_fits;
		ALTER TABLE with_enum ALTER COLUMN status TYPE new_status USING status::text::new_status;
		ALTER TABLE with_enum ADD ` + fits + `;
		DROP TYPE dispute_status;
		ALTER TYPE new_status RENAME TO dispute_status;
		COMMIT`
	check = func(list, how string) string {
		return `ALTER TABLE disputes DROP CONSTRAINT disputes_status_known,
			ADD CONSTRAINT disputes_status_known CHECK (status IN (` + list + `))` + how
	}
	validate = `ALTER TABLE disputes VALIDATE CONSTRAINT disputes_status_known`
	changes  = []change{
		{"enum: add a value", []string{enumAdd}, enumDrop},
		{"enum: drop a value", []string{enumDrop}, enumAdd},
		{"CHECK: add or drop, in one go", []string{check(three, "")}, check(two, "")},
		{"CHECK: add or drop, in two steps", []string{check(three, " NOT VALID"), validate}, check(two, "")},
	}
)

func main() {
	rows := flag.Int("rows", 1_000_000, "how many disputes the table holds")
	runs := flag.Int("runs", 5, "how often to make each change")
	flag.Parse()
	if err := measure(*rows, *runs); err != nil {
		log.Fatal(err)
	}
}

func measure(rows, runs int) (err error) {
	ctx := context.Background()
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	address, err := server.Database("statuses")
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		return err
	}
	for _, sql := range []string{
		fmt.Sprintf(`INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at, evidence)
			SELECT 'M-' || n %% 5000, 'P-' || n, 4250, 'USD', 'goods_not_received', s, t, t + interval '7 days', CASE s WHEN 'evidence_sent' THEN 'courier record' END
			FROM generate_series(1, %d) n, LATERAL (SELECT CASE n %% 2 WHEN 0 THEN 'evidence_sent' ELSE 'needs_evidence' END, now()) x (s, t)`, rows),
		`CREATE TYPE dispute_status AS ENUM (` + two + `)`,
		`CREATE TABLE with_enum AS SELECT id, merchant_id, payment_id, amount_cents, currency, reason, status::dispute_status, opened_at, evidence_due_at, evidence FROM disputes`,
		`ALTER TABLE with_enum ADD PRIMARY KEY (id), ADD ` + fits,
		`VACUUM ANALYZE`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			return err
		}
	}
	var withCheck, withEnum int64
	if err := pool.QueryRow(ctx, `SELECT pg_table_size('disputes'), pg_table_size('with_enum')`).Scan(&withCheck, &withEnum); err != nil {
		return err
	}
	fmt.Printf("%d disputes: %d MB with text and CHECK, %d MB with an enum\n\n", rows, withCheck/1e6, withEnum/1e6)
	for _, where := range []string{"id = $1", "trim(id) = $1"} {
		if err := lookup(ctx, pool, where); err != nil {
			return err
		}
	}
	fmt.Printf("\n%-34s %24s   %s\n", "", "the change took", "others waited at most")
	for _, c := range changes {
		var took, waited []time.Duration
		for range runs {
			t, w, err := during(ctx, address, c.do)
			if err != nil {
				return fmt.Errorf("%s: %w", c.name, err)
			}
			took, waited = append(took, t), append(waited, w)
			for _, sql := range []string{c.undo, "VACUUM disputes", "VACUUM with_enum"} {
				if _, err := pool.Exec(ctx, sql, pgx.QueryExecModeSimpleProtocol); err != nil {
					return err
				}
			}
		}
		fmt.Printf("%-34s %24s   %s\n", c.name, show(took), show(waited))
	}
	return nil
}

// lookup reads one dispute, and says what Postgres had to do for it.
func lookup(ctx context.Context, pool *pgxpool.Pool, where string) error {
	var plan string
	if err := pool.QueryRow(ctx, "EXPLAIN (COSTS OFF) SELECT status FROM disputes WHERE "+strings.Replace(where, "$1", "'D-500000'", 1)).Scan(&plan); err != nil {
		return err
	}
	var all []time.Duration
	for range 21 {
		var status string
		begin := time.Now()
		if err := pool.QueryRow(ctx, "SELECT status FROM disputes WHERE "+where, "D-500000").Scan(&status); err != nil {
			return err
		}
		all = append(all, time.Since(begin))
	}
	fmt.Printf("WHERE %-28s %24s   %s\n", where, show(all), plan)
	return nil
}

func show(times []time.Duration) string {
	slices.Sort(times)
	ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
	return fmt.Sprintf("%.1f ms (%.1f to %.1f)", ms(times[len(times)/2]), ms(times[0]), ms(times[len(times)-1]))
}

// during runs a change and returns how long it took, and the longest time that one
// small update took meanwhile.
func during(ctx context.Context, address string, steps []string) (took, waited time.Duration, err error) {
	busy, err := pgx.Connect(ctx, address)
	if err != nil {
		return 0, 0, err
	}
	defer busy.Close(ctx)
	changer, err := pgx.Connect(ctx, address)
	if err != nil {
		return 0, 0, err
	}
	defer changer.Close(ctx)
	warm, stop, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		for n := 0; ; n++ {
			if n == 200 {
				close(warm)
				waited = 0
			}
			select {
			case <-stop:
				done <- nil
				return
			default:
			}
			begin := time.Now()
			for _, table := range []string{"disputes", "with_enum"} {
				if _, err := busy.Exec(ctx, `UPDATE `+table+` SET amount_cents = amount_cents WHERE id = 'D-17'`); err != nil {
					done <- err
					return
				}
			}
			waited = max(waited, time.Since(begin))
		}
	}()
	select {
	case <-warm:
	case err := <-done:
		return 0, 0, err
	}
	begin := time.Now()
	for _, sql := range steps {
		if _, err := changer.Exec(ctx, sql, pgx.QueryExecModeSimpleProtocol); err != nil {
			return 0, 0, err
		}
	}
	took = time.Since(begin)
	close(stop)
	return took, waited, <-done
}
