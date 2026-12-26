// Show prints the transcripts that chapter 3 quotes. Its argument says which one.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/pgtest"
	"meridian/measure/pgserver"
	"meridian/measure/program"
)

func main() {
	shows := map[string]func(context.Context) error{
		"commit": commit, "refusals": refusals, "times": times, "null": null, "restart": restart, "ready": ready,
	}
	if len(os.Args) != 2 || shows[os.Args[1]] == nil {
		log.Fatal("name one of commit, refusals, times, null, restart, ready")
	}
	if err := shows[os.Args[1]](context.Background()); err != nil {
		log.Fatal(err)
	}
}

var d17 = disputes.Dispute{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
	Status: disputes.NeedsEvidence, OpenedAt: time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC), EvidenceDueAt: time.Date(2027, 3, 8, 9, 0, 0, 0, time.UTC)}

// commit looks at the disk right after a commit, then crashes the server.
func commit(ctx context.Context) (err error) {
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	address, err := server.Database("disputes")
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	if err := pgstore.Migrate(ctx, pool); err != nil {
		return err
	}
	store := pgstore.New(pool)
	other := d17
	other.PaymentID = "P-87"
	if _, err := store.Add(ctx, other); err != nil {
		return err
	}
	ask := func(sql string) (answer string, err error) {
		err = pool.QueryRow(ctx, sql).Scan(&answer)
		return answer, err
	}
	if _, err := pool.Exec(ctx, "CHECKPOINT"); err != nil { // everything so far goes to its place
		return err
	}
	if _, err := store.Add(ctx, other); err != nil { // the first change after that is larger
		return err
	}
	table, err := ask("SELECT pg_relation_filepath('disputes')")
	if err != nil {
		return err
	}
	from, err := ask("SELECT pg_current_wal_insert_lsn()::text")
	if err != nil {
		return err
	}
	d, err := store.Add(ctx, d17)
	if err != nil {
		return err
	}
	to, err := ask("SELECT pg_current_wal_insert_lsn()::text")
	if err != nil {
		return err
	}
	segment, err := ask("SELECT 'pg_wal/' || pg_walfile_name('" + to + "')")
	if err != nil {
		return err
	}
	look := func(when string) error {
		fmt.Println(when)
		for _, f := range []struct{ what, name string }{{"the log on the disk", segment}, {"the table on the disk", table}} {
			data, err := server.File(f.name)
			if err != nil {
				return err
			}
			answer := "no"
			if bytes.Contains(data, []byte("P-88")) {
				answer = "yes"
			}
			fmt.Printf("  is P-88 in %-22s %s\n", f.what+"?", answer)
		}
		fmt.Println()
		return nil
	}
	if err := look(fmt.Sprintf("Add has returned %s for payment P-88", d.ID)); err != nil {
		return err
	}
	size, err := ask("SELECT pg_wal_lsn_diff('" + to + "', '" + from + "')::text")
	if err != nil {
		return err
	}
	records, err := server.WAL(from, to)
	if err != nil {
		return err
	}
	fmt.Printf("what was added to the log for it: %s bytes\n", size)
	for l := range strings.Lines(records) {
		kind, rest, _ := strings.Cut(strings.TrimPrefix(l, "rmgr: "), "len (")
		_, what, _ := strings.Cut(rest, "desc: ")
		what, _, _ = strings.Cut(what, ", blkref")
		fmt.Printf("  %-12s %s\n", strings.TrimSpace(kind), strings.TrimSpace(what))
	}
	before, err := server.Said()
	if err != nil {
		return err
	}
	if err := server.Kill(); err != nil {
		return err
	}
	pool.Close()
	fmt.Println("\nkill -9 for every process of Postgres, and a new start. Postgres says:")
	if err := server.Start(); err != nil {
		return err
	}
	after, err := server.Said()
	if err != nil {
		return err
	}
	for l := range strings.Lines(strings.TrimPrefix(after, before)) {
		if _, what, ok := strings.Cut(l, "LOG:  "); ok && (strings.Contains(what, "automatic recovery") || strings.HasPrefix(what, "redo")) {
			fmt.Println("  " + strings.TrimSpace(what))
		}
	}
	fmt.Println()
	if pool, err = pgxpool.New(ctx, address); err != nil {
		return err
	}
	defer pool.Close()
	store = pgstore.New(pool)
	kept, err := store.Get(ctx, d.ID)
	if err != nil {
		return err
	}
	fmt.Printf("Get(%q) returns payment %s, status %s\n\n", d.ID, kept.PaymentID, kept.Status)
	if _, err := pool.Exec(ctx, "CHECKPOINT"); err != nil {
		return err
	}
	if err := look("after the next checkpoint"); err != nil {
		return err
	}
	next, err := store.Add(ctx, d17)
	if err != nil {
		return err
	}
	fmt.Printf("the next id: %s\n", next.ID)
	return nil
}

func tables(ctx context.Context) (*pgxpool.Pool, func() error, error) {
	address, remove, err := pgtest.Open(ctx)
	if err != nil {
		return nil, nil, err
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return nil, nil, errors.Join(err, remove())
	}
	closeAll := func() error { pool.Close(); return remove() }
	if err := pgstore.Migrate(ctx, pool); err != nil {
		return nil, nil, errors.Join(err, closeAll())
	}
	return pool, closeAll, nil
}

// refusals sends SQL that goes around every rule in Go.
func refusals(ctx context.Context) (err error) {
	pool, closeAll, err := tables(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeAll()) }()
	if _, err := pgstore.New(pool).Add(ctx, d17); err != nil {
		return err
	}
	for _, sql := range []string{
		"UPDATE disputes SET amount_cents = 0 WHERE id = 'D-1'",
		"UPDATE disputes SET amount_cents = NULL WHERE id = 'D-1'",
		"UPDATE disputes SET status = 'needs_evidnce' WHERE id = 'D-1'",
		"UPDATE disputes SET status = 'evidence_sent' WHERE id = 'D-1'",
		"UPDATE disputes SET evidence = 'courier record' WHERE id = 'D-1'",
		"UPDATE disputes SET status = 'evidence_sent', evidence = ' ' WHERE id = 'D-1'",
	} {
		fmt.Println(sql + ";")
		if err := said(pool.Exec(ctx, sql)); err != nil {
			return err
		}
	}
	return nil
}

// said prints what Postgres answered to one statement.
func said(done pgconn.CommandTag, err error) error {
	pg, refused := errors.AsType[*pgconn.PgError](err)
	switch {
	case refused:
		fmt.Printf("  ERROR: %s\n", pg.Message)
	case err != nil:
		return err
	default:
		fmt.Printf("  %s\n", done)
	}
	return nil
}

// null shows how a value that isn't there gets past a condition, and what happens
// when Go reads one into a string.
func null(ctx context.Context) (err error) {
	pool, closeAll, err := tables(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeAll()) }()
	for _, sql := range []string{
		"CREATE TABLE prices (cents bigint CHECK (cents > 0))",
		"INSERT INTO prices VALUES (0)",
		"INSERT INTO prices VALUES (NULL)",
	} {
		fmt.Println(sql + ";")
		if err := said(pool.Exec(ctx, sql)); err != nil {
			return err
		}
	}
	fmt.Println()
	if _, err := pgstore.New(pool).Add(ctx, d17); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE disputes ALTER COLUMN reason DROP NOT NULL; UPDATE disputes SET reason = NULL", pgx.QueryExecModeSimpleProtocol); err != nil {
		return err
	}
	var reason string
	err = pool.QueryRow(ctx, "SELECT reason FROM disputes WHERE id = 'D-1'").Scan(&reason)
	fmt.Printf("Scan of a NULL into a string:\n  %v\n", err)
	return nil
}

// times shows what Postgres does with nanoseconds, and with time zones.
func times(ctx context.Context) (err error) {
	time.Local = time.FixedZone("CET", 60*60) // so that the output is the same on every computer
	pool, closeAll, err := tables(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeAll()) }()
	const layout = "15:04:05.999999999 MST"
	in := d17.OpenedAt.Add(123456789 * time.Nanosecond)
	var parameter, text time.Time
	if err := pool.QueryRow(ctx, "SELECT $1::timestamptz", in).Scan(&parameter); err != nil {
		return err
	}
	if err := pool.QueryRow(ctx, "SELECT '"+in.Format(time.RFC3339Nano)+"'::timestamptz").Scan(&text); err != nil {
		return err
	}
	fmt.Printf("%-28s %s\n", "in Go", in.Format(layout))
	fmt.Printf("%-28s %s\n", "back, sent as a parameter", parameter.Format(layout))
	fmt.Printf("%-28s %s\n\n", "back, written in the SQL", text.Format(layout))
	fmt.Printf("%-28s %t\n", "the same moment?", parameter.Equal(in))
	fmt.Printf("%-28s %s\n", "after UTC()", parameter.UTC().Format(layout))
	d := d17
	d.OpenedAt = in
	kept, err := pgstore.New(pool).Add(ctx, d)
	if err != nil {
		return err
	}
	fmt.Printf("%-28s %s\n", "what Add returns", kept.OpenedAt.Format(layout))
	return nil
}

// restart kills disputesd and starts it again, with a real database.
func restart(ctx context.Context) (err error) {
	return withProgram(func(server *pgserver.Server, bin, address string) error {
		p, err := program.Start(bin, address)
		if err != nil {
			return err
		}
		logs := func(p *program.Program) {
			for _, l := range p.Logs() {
				_, what, _ := strings.Cut(l, " ") // without the date
				_, what, _ = strings.Cut(what, " ")
				fmt.Println("  " + what)
			}
			fmt.Println()
		}
		fmt.Println("the first start")
		logs(p)
		if err := call(p, "POST", "/disputes", program.NewDispute); err != nil {
			return err
		}
		if err := p.Kill(); err != nil {
			return err
		}
		fmt.Println("kill -9, and the second start")
		if p, err = program.Start(bin, address); err != nil {
			return err
		}
		logs(p)
		if err := call(p, "GET", "/disputes/D-1", ""); err != nil {
			return err
		}
		conn, err := server.Connect("disputes")
		if err != nil {
			return err
		}
		defer conn.Close(ctx)
		rows, _ := conn.Query(ctx, "SELECT name FROM schema_migrations ORDER BY name")
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		fmt.Printf("schema_migrations holds %q\n", names)
		return p.Stop()
	})
}

// ready takes the database away under a running program and brings it back.
func ready(context.Context) (err error) {
	return withProgram(func(server *pgserver.Server, bin, address string) error {
		p, err := program.Start(bin, address)
		if err != nil {
			return err
		}
		if _, _, err := program.Call(http.DefaultClient, "POST", p.URL+"/disputes", program.NewDispute); err != nil {
			return err
		}
		ask := func(when string) error {
			fmt.Printf("%s\n\n", when)
			for _, path := range []string{"/healthz", "/readyz", "/disputes/D-1"} {
				status, _, err := program.Call(http.DefaultClient, "GET", p.URL+path, "")
				if err != nil {
					return err
				}
				fmt.Printf("  GET %-14s %d %s\n", path, status, http.StatusText(status))
			}
			fmt.Println()
			return nil
		}
		if err := ask("Postgres is there"); err != nil {
			return err
		}
		if err := server.Kill(); err != nil {
			return err
		}
		if err := ask("Postgres was killed"); err != nil {
			return err
		}
		if err := server.Start(); err != nil {
			return err
		}
		if err := ask("Postgres is back, and disputesd was never restarted"); err != nil {
			return err
		}
		fmt.Print("evidence with a zero byte in it, which Postgres can't keep in a text\n\n")
		status, answer, err := program.Call(http.DefaultClient, "POST", p.URL+"/disputes/D-1/evidence", `{"text":"courier\u0000record"}`)
		if err != nil {
			return err
		}
		fmt.Printf("  POST /disputes/D-1/evidence %d %s\n", status, answer)
		fmt.Println("\nthe last line in the log of disputesd")
		logs := p.Logs()
		fmt.Println("  " + logs[len(logs)-1])
		return p.Stop()
	})
}

func withProgram(do func(server *pgserver.Server, bin, address string) error) (err error) {
	dir, err := os.MkdirTemp("", "measure-show-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	bin, err := program.Build(dir)
	if err != nil {
		return err
	}
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	address, err := server.Database("disputes")
	if err != nil {
		return err
	}
	return do(server, bin, address)
}

func call(p *program.Program, method, path, body string) error {
	status, answer, err := program.Call(http.DefaultClient, method, p.URL+path, body)
	if err != nil {
		return err
	}
	program.Print(os.Stdout, method, path, body, status, answer)
	return nil
}
