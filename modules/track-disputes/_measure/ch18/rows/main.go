// Rows measures what it costs to look at versions, and what it saves. A listener keeps
// a row for each dispute with the state that the newest event tells about.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/messaging"
	"meridian/internal/versions"
	"meridian/measure/brokerd"
	"meridian/measure/load"
	"meridian/measure/pgserver"
)

var (
	count = flag.Int("events", 20000, "how many events")
	runs  = flag.Int("runs", 5, "how often to measure each way")
	apart = flag.Int("apart", 20, "so many events of others stand between two of one dispute")

	ctx = context.Background()
)

// A write puts what an event says into the listener's row.
type write func(ctx context.Context, pool *pgxpool.Pool, dispute string, n int64) error

func overwrite(ctx context.Context, pool *pgxpool.Pool, dispute string, n int64) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO worklist (dispute_id, state, version) VALUES ($1, 'state ' || $2::bigint, $2)
		ON CONFLICT (dispute_id) DO UPDATE SET state = excluded.state, version = excluded.version`, dispute, n)
	return err
}

func onlyNewer(ctx context.Context, pool *pgxpool.Pool, dispute string, n int64) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO worklist (dispute_id, state, version) VALUES ($1, 'state ' || $2::bigint, $2)
		ON CONFLICT (dispute_id) DO UPDATE SET state = excluded.state, version = excluded.version
		WHERE worklist.version < excluded.version`, dispute, n)
	return err
}

func inTransaction(note bool) write {
	return func(ctx context.Context, pool *pgxpool.Pool, dispute string, n int64) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if note {
				if newer, err := versions.Newer(ctx, tx, "worklist", dispute, n); err != nil || !newer {
					return err
				}
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO worklist (dispute_id, state, version) VALUES ($1, 'state ' || $2::bigint, $2)
				ON CONFLICT (dispute_id) DO UPDATE SET state = excluded.state, version = excluded.version`, dispute, n)
			return err
		})
	}
}

func main() {
	brokerd.Main()
	flag.Parse()
	dir, err := os.MkdirTemp(os.TempDir(), "ch18-")
	brokerd.Check(err)
	defer os.RemoveAll(dir)
	broker := brokerd.Start(dir, "")
	defer broker.Kill()
	pg, err := pgserver.New()
	brokerd.Check(err)
	defer pg.Close()
	address, err := pg.Database("listener")
	brokerd.Check(err)
	pool, err := pgxpool.New(ctx, address+"&pool_max_conns=8")
	brokerd.Check(err)
	defer pool.Close()
	brokerd.Check(versions.Create(ctx, pool))
	_, err = pool.Exec(ctx, `CREATE TABLE worklist (dispute_id text PRIMARY KEY, state text NOT NULL, version bigint NOT NULL)`)
	brokerd.Check(err)

	load.Publish(broker.URL, load.Mix(*count, *apart, false), func(e load.Event) string { return e.Dispute })
	var version string
	brokerd.Check(pool.QueryRow(ctx, `SELECT split_part(version(), ' on ', 1)`).Scan(&version))
	fmt.Println(version)
	fmt.Printf("%d events about %d disputes, about %d others between two of the same dispute; medians of %d runs\n\n", *count, *count/load.Each, *apart, *runs)
	ways := []struct {
		name    string
		copies  int
		inOrder bool
		write   write
	}{
		{"8 share, the last one writes", 8, false, overwrite},
		{"8 share, the version is in the row", 8, false, onlyNewer},
		{"8 share, a transaction, no version", 8, false, inTransaction(false)},
		{"8 share, a transaction with versions.Newer", 8, false, inTransaction(true)},
		{"8 partitions, the last one writes", 1, true, overwrite},
		{"8 partitions, the version is in the row", 1, true, onlyNewer},
	}
	wrong, speed := make([][]float64, len(ways)), make([][]float64, len(ways))
	for run := range *runs { // in turns, so that a busy minute hits all of them
		for i, w := range ways {
			_, err := pool.Exec(ctx, `TRUNCATE worklist, versions`)
			brokerd.Check(err)
			took := listen(broker.URL, fmt.Sprintf("worklist-%d-%d", i, run), w.copies, w.inOrder, func(ctx context.Context, m messaging.Message) error {
				dispute, n := load.Read(m)
				return w.write(ctx, pool, dispute, n)
			})
			var bad float64
			brokerd.Check(pool.QueryRow(ctx, `SELECT count(*) FROM worklist WHERE version <> $1`, load.Each).Scan(&bad))
			wrong[i], speed[i] = append(wrong[i], bad), append(speed[i], float64(*count)/took.Seconds())
		}
	}
	fmt.Printf("%-44s %-24s %s\n", "", "wrong rows at the end", "events a second")
	for i, w := range ways {
		fmt.Printf("%-44s %-24s %s\n", w.name, load.Show(wrong[i], "%.0f"), load.Show(speed[i], "%.0f"))
	}
}

// listen lets some copies of a listener work until all events are finished.
func listen(url, name string, copies int, inOrder bool, handle messaging.Handler) time.Duration {
	t := load.NewTally(*count)
	failed := make(chan error, 1)
	start := time.Now()
	for range copies {
		b := load.Connect(url)
		defer b.Close()
		subscribe := b.Subscribe
		if inOrder {
			subscribe = b.SubscribeInOrder
		}
		brokerd.Check(subscribe(ctx, name, []string{load.Subject}, func(ctx context.Context, m messaging.Message) error {
			if err := handle(ctx, m); err != nil {
				select {
				case failed <- err:
				default:
				}
				return err
			}
			t.Finished(load.Read(m))
			return nil
		}))
	}
	select {
	case <-t.Done:
	case err := <-failed:
		brokerd.Check(err)
	}
	return time.Since(start)
}
