// Size looks at the outbox as a table that lives fast: how large it gets, how long a
// forwarder looks for work in it, what an old transaction does to that, and how many
// messages one forwarder and four get through.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/outbox"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

var check = brokerd.Check

// nowhere gives a receipt for everything at once.
type nowhere struct{}

func (nowhere) Publish(context.Context, messaging.Message) error { return nil }

var quiet = outbox.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

func main() {
	brokerd.Main()
	ctx := context.Background()
	server, err := pgserver.New()
	check(err)
	defer server.Close()
	database, err := server.Database("size")
	check(err)
	pool, err := pgxpool.New(ctx, database)
	check(err)
	defer pool.Close()
	check(outbox.Migrate(ctx, pool))
	exec := func(sql string, args ...any) {
		_, err := pool.Exec(ctx, sql, args...)
		check(err)
	}
	size := func(name string) (bytes int64) {
		check(pool.QueryRow(ctx, `SELECT pg_relation_size($1::regclass)`, name).Scan(&bytes))
		return bytes
	}
	f := outbox.NewForwarder(pool, nowhere{}, quiet)

	// A million messages that have left.
	m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{
		DisputeID: "D-17", MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
		EvidenceDueAt: time.Date(2027, time.March, 8, 9, 0, 0, 0, time.UTC),
	}, time.Now())
	check(err)
	exec(`INSERT INTO outbox (about, id, subject, happened_at, correlation_id, causation_id, data, sent_at)
		SELECT 'D-' || n, gen_random_uuid(), $1, now(), gen_random_uuid(), '', $2, now() FROM generate_series(1, 1000000) AS n`, m.Subject, m.Data)
	exec(`VACUUM ANALYZE outbox`)
	fmt.Println("1,000,000 messages that have left, and none that waits")
	fmt.Printf("  the table                       %6.0f MB, %d bytes for each message\n", float64(size("outbox"))/1e6, size("outbox")/1e6)
	fmt.Printf("  the index of all positions      %6.0f MB\n", float64(size("outbox_pkey"))/1e6)
	fmt.Printf("  the two indexes of what waits   %6.0f MB\n", float64(size("outbox_waiting")+size("outbox_waiting_about"))/1e6)
	fmt.Printf("  a round that finds nothing      %s\n", look(f, 100))
	exec(`DROP INDEX outbox_waiting, outbox_waiting_about`)
	fmt.Printf("  the same without those two      %s\n", look(f, 5))

	// 100,000 messages come and go while somebody has an old transaction open.
	exec(`DROP TABLE outbox`)
	exec(`DELETE FROM schema_migrations`)
	check(outbox.Migrate(ctx, pool))
	through(ctx, pool, f, m, 100_000)
	fmt.Println("\n100,000 messages have come and gone")
	fmt.Printf("  a round that finds nothing      %s\n", look(f, 100))
	exec(`TRUNCATE outbox`)
	old, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	check(err)
	_, err = old.Exec(ctx, `SELECT count(*) FROM schema_migrations`) // its picture of the database is taken now
	check(err)
	through(ctx, pool, f, m, 100_000)
	exec(`VACUUM outbox`)
	fmt.Println("\nthe same, while one old transaction has been open all the time")
	fmt.Printf("  a round that finds nothing      %s\n", look(f, 100))
	check(old.Commit(ctx))
	exec(`VACUUM outbox`)
	fmt.Printf("  after it ended, and a VACUUM    %s\n", look(f, 100))

	// How much gets through, with a real broker.
	dir, err := os.MkdirTemp("", "ch17-")
	check(err)
	defer os.RemoveAll(dir)
	d := brokerd.Start(filepath.Join(dir, "broker"), "")
	defer d.Kill()
	fmt.Println("\n20,000 messages wait, and the broker is a real one")
	for _, copies := range []int{1, 4} {
		for _, disputes := range []int{20_000, 2_000} {
			var rates []float64
			for range 5 {
				exec(`TRUNCATE outbox`)
				exec(fill, 20_000, disputes, m.Subject, m.Data)
				exec(`ANALYZE outbox`)
				rates = append(rates, 20_000/drain(ctx, database, d.URL, copies).Seconds())
			}
			slices.Sort(rates)
			fmt.Printf("  %d forwarder(s), about %d disputes %8.0f messages a second (%.0f to %.0f)\n", copies, disputes, rates[2], rates[0], rates[4])
		}
	}
}

const fill = `INSERT INTO outbox (about, id, subject, happened_at, correlation_id, causation_id, data)
	SELECT 'D-' || n % $2::int, gen_random_uuid(), $3, now(), gen_random_uuid(), '', $4 FROM generate_series(1, $1::int) AS n`

// through writes messages, 1,000 at a time, and forwards them.
func through(ctx context.Context, pool *pgxpool.Pool, f *outbox.Forwarder, m messaging.Message, messages int) {
	for range messages / 1000 {
		_, err := pool.Exec(ctx, fill, 1000, 1000, m.Subject, m.Data)
		check(err)
		for {
			left, err := f.Forward(ctx)
			check(err)
			if left == 0 {
				break
			}
		}
	}
}

// look times rounds of Forward that find nothing. It does so five times.
func look(f *outbox.Forwarder, rounds int) string {
	var times []time.Duration
	for range 5 {
		start := time.Now()
		for range rounds {
			_, err := f.Forward(context.Background())
			check(err)
		}
		times = append(times, time.Since(start)/time.Duration(rounds))
	}
	slices.Sort(times)
	ms := func(d time.Duration) string { return fmt.Sprintf("%.2f", float64(d)/float64(time.Millisecond)) }
	return fmt.Sprintf("%s ms (%s to %s)", ms(times[2]), ms(times[0]), ms(times[4]))
}

// drain lets copies of the program forward until nothing waits.
func drain(ctx context.Context, database, url string, copies int) time.Duration {
	var forwarders []*outbox.Forwarder
	for range copies {
		pool, err := pgxpool.New(ctx, database)
		check(err)
		defer pool.Close()
		broker, err := messaging.Connect(ctx, url, messaging.Options{})
		check(err)
		defer broker.Close()
		forwarders = append(forwarders, outbox.NewForwarder(pool, broker, quiet))
	}
	pool, err := pgxpool.New(ctx, database)
	check(err)
	defer pool.Close()
	start := time.Now()
	var wg sync.WaitGroup
	for _, f := range forwarders {
		wg.Go(func() {
			for {
				left, err := f.Forward(ctx)
				check(err)
				if left > 0 {
					continue
				}
				var waiting bool
				check(pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM outbox WHERE sent_at IS NULL)`).Scan(&waiting))
				if !waiting {
					return
				}
			}
		})
	}
	wg.Wait()
	return time.Since(start)
}
