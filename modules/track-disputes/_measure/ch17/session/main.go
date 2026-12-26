// Session prints short scenes with the outbox:  go run ./measure/session <scene>
//
//	bookmark  why "everything after the last number" loses a message
//	trusted   a bookmark that waits for everybody who came earlier
//	window    what the broker does with a second copy, soon and later
//	refused   a message that the broker never takes, and the ones beside it
//	vanished  a copy whose computer is gone, with a message in its hands
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/outbox"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

var check = brokerd.Check

func main() {
	brokerd.Main()
	server, err := pgserver.New()
	check(err)
	defer server.Close()
	database, err := server.Database("session")
	check(err)
	config, err := pgxpool.ParseConfig(database)
	check(err)
	config.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "10s" // as in cmd/disputesd
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	check(err)
	defer pool.Close()
	check(outbox.Migrate(context.Background(), pool))
	dir, err := os.MkdirTemp("", "ch17-")
	check(err)
	defer os.RemoveAll(dir)
	d := brokerd.Start(filepath.Join(dir, "broker"), "")
	defer d.Kill()
	scenes := map[string]func(context.Context, *pgxpool.Pool, string){"bookmark": bookmark, "trusted": trusted, "window": window, "refused": refused, "vanished": vanished, "version": version}
	scenes[os.Args[1]](context.Background(), pool, d.URL)
}

func version(ctx context.Context, pool *pgxpool.Pool, _ string) {
	var number string
	check(pool.QueryRow(ctx, `SELECT split_part(current_setting('server_version'), ' ', 1)`).Scan(&number))
	fmt.Println(number)
}

func sent(ctx context.Context, about string) messaging.Message {
	m, err := messaging.NewEvent(ctx, contracts.EvidenceSent{DisputeID: about, MerchantID: "M-4"}, time.Now())
	check(err)
	return m
}

func write(ctx context.Context, pool *pgxpool.Pool, about string, m messaging.Message) {
	check(pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return outbox.Write(ctx, tx, about, m) }))
}

func bookmark(ctx context.Context, pool *pgxpool.Pool, _ string) {
	ana, err := pool.Begin(ctx)
	check(err)
	defer ana.Rollback(ctx)
	ben, err := pool.Begin(ctx)
	check(err)
	defer ben.Rollback(ctx)
	last := int64(0)
	ask := func() {
		rows, err := pool.Query(ctx, `SELECT position, about FROM outbox WHERE position > $1 ORDER BY position`, last)
		check(err)
		var found []string
		var position int64
		var about string
		_, err = pgx.ForEachRow(rows, []any{&position, &about}, func() error {
			found, last = append(found, about), position
			return nil
		})
		check(err)
		if found == nil {
			found = []string{"nothing"}
		}
		fmt.Printf("reader  finds %s, bookmark: %d\n", strings.Join(found, ", "), last)
	}
	number := func(tx pgx.Tx, about string) (position int64) {
		check(outbox.Write(ctx, tx, about, sent(ctx, about)))
		check(tx.QueryRow(ctx, `SELECT max(position) FROM outbox WHERE about = $1`, about).Scan(&position))
		return position
	}
	fmt.Printf("Ana     writes D-17, number %d\n", number(ana, "D-17"))
	fmt.Printf("Ben     writes D-22, number %d\n", number(ben, "D-22"))
	check(ben.Commit(ctx))
	fmt.Println("Ben     commits")
	ask()
	check(ana.Commit(ctx))
	fmt.Println("Ana     commits")
	ask()
	var waiting int
	check(pool.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE sent_at IS NULL AND about = 'D-17'`).Scan(&waiting))
	fmt.Printf("table   %d waits, and nobody will ask for it\n", waiting)
}

func trusted(ctx context.Context, pool *pgxpool.Pool, _ string) {
	_, err := pool.Exec(ctx, `CREATE TABLE news (
		position bigint GENERATED ALWAYS AS IDENTITY,
		written_by xid8 NOT NULL DEFAULT pg_current_xact_id(),
		about text NOT NULL)`)
	check(err)
	ana, err := pool.Begin(ctx)
	check(err)
	defer ana.Rollback(ctx)
	ben, err := pool.Begin(ctx)
	check(err)
	defer ben.Rollback(ctx)
	add := func(tx pgx.Tx, about string) {
		_, err := tx.Exec(ctx, `INSERT INTO news (about) VALUES ($1)`, about)
		check(err)
	}
	ask := func() {
		rows, err := pool.Query(ctx, `SELECT about FROM news
			WHERE written_by < pg_snapshot_xmin(pg_current_snapshot())
			ORDER BY written_by, position`)
		check(err)
		found, err := pgx.CollectRows(rows, pgx.RowTo[string])
		check(err)
		if len(found) == 0 {
			found = []string{"nothing"}
		}
		fmt.Printf("reader  finds %s\n", strings.Join(found, ", then "))
	}
	add(ana, "D-17")
	fmt.Println("Ana     writes about D-17")
	add(ben, "D-22")
	fmt.Println("Ben     writes about D-22")
	check(ben.Commit(ctx))
	fmt.Println("Ben     commits")
	ask()
	check(ana.Commit(ctx))
	fmt.Println("Ana     commits")
	ask()
}

func window(ctx context.Context, _ *pgxpool.Pool, url string) {
	broker, err := messaging.Connect(ctx, url, messaging.Options{})
	check(err)
	defer broker.Close()
	nc, err := nats.Connect(url)
	check(err)
	defer nc.Close()
	js, err := jetstream.New(nc)
	check(err)
	s, err := js.Stream(ctx, "EVENTS")
	check(err)
	config := s.CachedInfo().Config
	fmt.Printf("the broker remembers ids for %v; for this test for 1s\n", config.Duplicates)
	config.Duplicates = time.Second
	s, err = js.UpdateStream(ctx, config)
	check(err)
	m := sent(ctx, "D-17")
	for _, pause := range []time.Duration{0, 100 * time.Millisecond, 3 * time.Second} {
		time.Sleep(pause)
		check(broker.Publish(ctx, m))
		info, err := s.Info(ctx)
		check(err)
		fmt.Printf("%-9s the same message is sent, the stream has %d\n", "+"+pause.String(), info.State.Msgs)
	}
}

func refused(ctx context.Context, pool *pgxpool.Pool, url string) {
	broker, err := messaging.Connect(ctx, url, messaging.Options{})
	check(err)
	defer broker.Close()
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		switch a.Key {
		case slog.TimeKey:
			return slog.Attr{}
		case "id":
			return slog.String("id", a.Value.String()[:8])
		case "again after":
			return slog.Duration("again after", a.Value.Duration().Round(time.Millisecond))
		case "err":
			_, cause, _ := strings.Cut(a.Value.String(), ": ")
			return slog.String("err", cause)
		}
		return a
	}}))
	f := outbox.NewForwarder(pool, broker, outbox.Options{RetryAfter: 50 * time.Millisecond, Log: log})
	large := sent(ctx, "D-17")
	large.Data = []byte(`{"dispute_id":"D-17","merchant_id":"` + strings.Repeat("x", 1_100_000) + `"}`)
	write(ctx, pool, "D-17", large)
	write(ctx, pool, "D-17", sent(ctx, "D-17"))
	for _, about := range []string{"D-22", "D-23", "D-24"} {
		write(ctx, pool, about, sent(ctx, about))
	}
	for refusals := 0; refusals < 6; time.Sleep(5 * time.Millisecond) {
		_, err := f.Forward(ctx)
		check(err)
		check(pool.QueryRow(ctx, `SELECT max(refused) FROM outbox`).Scan(&refusals))
	}
	rows, err := pool.Query(ctx, `SELECT position, about, sent_at IS NOT NULL, refused FROM outbox ORDER BY position`)
	check(err)
	var position, times int
	var about string
	var left bool
	fmt.Println("\nposition  about  left   refused")
	_, err = pgx.ForEachRow(rows, []any{&position, &about, &left, &times}, func() error {
		fmt.Printf("%-9d %-6s %-6t %d\n", position, about, left, times)
		return nil
	})
	check(err)
}

func vanished(ctx context.Context, pool *pgxpool.Pool, url string) {
	broker, err := messaging.Connect(ctx, url, messaging.Options{})
	check(err)
	defer broker.Close()
	write(ctx, pool, "D-17", sent(ctx, "D-17"))
	inHand := make(chan struct{})
	gone := make(chan struct{}) // a connection that says nothing more, and isn't closed
	defer close(gone)
	go func() {
		_, _ = outbox.NewForwarder(pool, silent(func() { close(inHand); <-gone }), outbox.Options{}).Forward(ctx)
	}()
	<-inHand
	start := time.Now()
	fmt.Println("copy 1 has the message in its hands, and its computer is gone")
	f := outbox.NewForwarder(pool, broker, outbox.Options{})
	next := time.Duration(0)
	for {
		left, err := f.Forward(ctx)
		check(err)
		since := time.Since(start)
		if left > 0 {
			fmt.Printf("after %4.1f s  copy 2 has sent it\n", since.Seconds())
			return
		}
		if since >= next {
			fmt.Printf("after %4.1f s  copy 2 looks, and finds nothing that it can take\n", since.Seconds())
			next += 3 * time.Second
		}
		time.Sleep(50 * time.Millisecond)
	}
}

type silent func()

func (s silent) Publish(context.Context, messaging.Message) error { s(); return nil }
