// Show prints the transcripts that the chapter quotes.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/money"
	"meridian/internal/sourced"
	"meridian/measure/made"
)

func main() {
	parts := map[string]func(context.Context, *pgxpool.Pool) error{
		"rebuild": rebuild, "conflict": conflict, "table": table, "unique": unique, "global": global, "old": old, "stale": stale,
	}
	if len(os.Args) != 2 || parts[os.Args[1]] == nil {
		log.Fatal("say which part to show")
	}
	ctx := context.Background()
	pool, remove, err := made.Database(ctx)
	if err != nil {
		log.Fatal(err)
	}
	err = parts[os.Args[1]](ctx, pool)
	remove()
	if err != nil {
		log.Fatal(err)
	}
}

func usd(cents int64) money.Money {
	m, err := money.New(cents, "USD")
	if err != nil {
		panic(err)
	}
	return m
}

// at is a store whose clock stands still.
func at(pool *pgxpool.Pool, now time.Time) *sourced.Store {
	return sourced.New(pool, func() time.Time { return now })
}

// tell puts the first n events of D-17 into the table.
func tell(ctx context.Context, pool *pgxpool.Pool, n int) error {
	for i, m := range made.Story(17)[:n] {
		if err := at(pool, m.At).Append(ctx, "D-17", i, m.Who, m.Event); err != nil {
			return err
		}
	}
	return nil
}

func rebuild(ctx context.Context, pool *pgxpool.Pool) error {
	if err := tell(ctx, pool, 7); err != nil {
		return err
	}
	history, err := at(pool, made.Today).History(ctx, "D-17")
	if err != nil {
		return err
	}
	var d sourced.Dispute
	for _, r := range history {
		d = sourced.Apply(d, r.Event)
		event := strings.TrimPrefix(fmt.Sprintf("%T", r.Event), "sourced.")
		fmt.Printf("%d  %-17s  %-14s  round %d  credit %d\n", d.Version, event, d.Status, d.Round, d.Credited)
	}
	return nil
}

func conflict(ctx context.Context, pool *pgxpool.Pool) error {
	if err := tell(ctx, pool, 1); err != nil {
		return err
	}
	s := at(pool, made.D17.Add(5*time.Hour))
	ana, err := s.Load(ctx, "D-17")
	if err != nil {
		return err
	}
	ben, err := s.Load(ctx, "D-17")
	if err != nil {
		return err
	}
	fmt.Printf("ana loads version %d, ben loads version %d\n", ana.Version, ben.Version)
	fmt.Println("ana appends, expecting 1:", said(s.Append(ctx, "D-17", ana.Version, "ana", sourced.EvidenceSent{Text: "courier record"})))
	fmt.Println("ben appends, expecting 1:", said(s.Append(ctx, "D-17", ben.Version, "ben", sourced.EvidenceSent{Text: "a photo"})))
	ben, err = s.Load(ctx, "D-17")
	if err != nil {
		return err
	}
	_, refused := sourced.Decide(ben, sourced.SendEvidence{Text: "a photo"}, made.D17.Add(5*time.Hour))
	fmt.Printf("ben loads version %d and decides again: %v\n", ben.Version, refused)
	return nil
}

func said(err error) string {
	if err == nil {
		return "done"
	}
	return err.Error()
}

func table(ctx context.Context, pool *pgxpool.Pool) error {
	if err := tell(ctx, pool, 2); err != nil {
		return err
	}
	for _, try := range []struct{ what, sql string }{
		{"a second event in place 2", insert(2, "dispute_won")},
		{"place 4, when 3 is free", insert(4, "dispute_won")},
		{"opened again, in place 3", insert(3, "dispute_opened")},
		{"another time for event 2", `UPDATE dispute_events SET at = now() WHERE version = 2`},
		{"event 1 taken away", `DELETE FROM dispute_events WHERE version = 1`},
	} {
		_, err := pool.Exec(ctx, try.sql)
		fmt.Printf("%s:\n  %s\n", try.what, message(err))
	}
	return nil
}

func insert(version int, name string) string {
	return fmt.Sprintf(`INSERT INTO dispute_events (dispute_id, version, name, form, data, who, at)
		VALUES ('D-17', %d, '%s', 1, '{}', 'psql', now())`, version, name)
}

func message(err error) string {
	if e, ok := errors.AsType[*pgconn.PgError](err); ok {
		return "ERROR: " + e.Message
	}
	return said(err)
}

// unique shows a rule that no single list can keep: one dispute for each payment.
func unique(ctx context.Context, pool *pgxpool.Pool) error {
	open := func(id disputes.ID) error {
		_, err := at(pool, made.D17).Handle(ctx, id, "network", sourced.OpenDispute{
			Merchant: "M-4", Payment: "P-88", Amount: usd(4250), Reason: "goods_not_received",
		})
		return err
	}
	fmt.Println("open D-17 for payment P-88:", said(open("D-17")))
	fmt.Println("open D-18 for payment P-88:", said(open("D-18")))
	if _, err := pool.Exec(ctx, `ALTER TABLE dispute_events DISABLE TRIGGER ALL; DELETE FROM dispute_events; DELETE FROM disputes_waiting; ALTER TABLE dispute_events ENABLE TRIGGER ALL`); err != nil {
		return err
	}
	const index = `CREATE UNIQUE INDEX one_dispute_for_each_payment
    ON dispute_events ((data->>'payment_id'))
    WHERE name = 'dispute_opened'`
	if _, err := pool.Exec(ctx, index); err != nil {
		return err
	}
	fmt.Printf("\n%s;\n\n", index)
	fmt.Println("open D-17 for payment P-88:", said(open("D-17")))
	_, err := pool.Exec(ctx, `INSERT INTO dispute_events (dispute_id, version, name, form, data, who, at)
		SELECT 'D-18', version, name, form, data, who, at FROM dispute_events WHERE dispute_id = 'D-17'`)
	fmt.Println("open D-18 for payment P-88:", message(err))
	return nil
}

// global shows why a number over all lists can hide an event from a careful reader.
func global(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `CREATE TABLE numbered (position bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, what text NOT NULL)`); err != nil {
		return err
	}
	put := func(tx pgx.Tx, what string) (n int64, err error) {
		err = tx.QueryRow(ctx, `INSERT INTO numbered (what) VALUES ($1) RETURNING position`, what).Scan(&n)
		return n, err
	}
	var last int64
	read := func() error {
		rows, _ := pool.Query(ctx, `SELECT position, what FROM numbered WHERE position > $1 ORDER BY position`, last)
		type numbered struct {
			Position int64
			What     string
		}
		found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[numbered])
		if err != nil {
			return err
		}
		fmt.Printf("the reader asks for everything after %d:", last)
		for _, r := range found {
			fmt.Printf(" %d (%s)", r.Position, r.What)
			last = r.Position
		}
		if len(found) == 0 {
			fmt.Print(" nothing")
		}
		fmt.Println()
		return nil
	}
	first, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	n, err := put(first, "D-17 won")
	if err != nil {
		return err
	}
	fmt.Printf("ana's transaction gets number %d, and isn't finished yet\n", n)
	second, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	if n, err = put(second, "D-40 opened"); err != nil {
		return err
	}
	if err := second.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("ben's transaction gets number %d, and commits\n", n)
	if err := read(); err != nil {
		return err
	}
	if err := first.Commit(ctx); err != nil {
		return err
	}
	fmt.Println("ana's transaction commits")
	return read()
}

// old shows a row in form 1, and what the program makes of it.
func old(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `
		INSERT INTO dispute_events (dispute_id, version, name, form, data, who, at) VALUES ('D-3', 1, 'dispute_opened', 1,
		'{"merchant_id": "M-4", "payment_id": "P-12", "amount_cents": 900, "currency": "USD", "reason": "charged_twice"}', 'network', '2027-01-11 09:00Z')`); err != nil {
		return err
	}
	if err := tell(ctx, pool, 1); err != nil {
		return err
	}
	rows, _ := pool.Query(ctx, `SELECT dispute_id, form, jsonb_pretty(data) FROM dispute_events ORDER BY form`)
	type row struct {
		ID   disputes.ID
		Form int
		Data string
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return err
	}
	for _, r := range all {
		d, err := at(pool, made.Today).Load(ctx, r.ID)
		if err != nil {
			return err
		}
		fmt.Printf("%s, form %d: %s\n=> evidence was due on %s\n\n", r.ID, r.Form, r.Data, d.EvidenceDueAt.Format("2 January 2006, 15:04"))
	}
	return nil
}

// stale shows a snapshot that older code made, when nobody raised snapshotForm.
func stale(ctx context.Context, pool *pgxpool.Pool) error {
	s := at(pool, made.D17)
	events := []sourced.Event{made.Story(17)[0].Event}
	for len(events) < 100 {
		events = append(events, sourced.EarlyCreditGiven{Amount: usd(10)})
	}
	if err := s.Append(ctx, "D-17", 0, "farah", events...); err != nil {
		return err
	}
	if _, err := s.Load(ctx, "D-17"); err != nil {
		return err
	}
	// The older Apply had a mistake: it counted only the last credit.
	if _, err := pool.Exec(ctx, `UPDATE dispute_snapshots SET state = state || '{"credited_cents": 10}'`); err != nil {
		return err
	}
	show := func(when string) error {
		d, err := s.Load(ctx, "D-17")
		if err != nil {
			return err
		}
		_, refused := sourced.Decide(d, sourced.GiveEarlyCredit{Amount: usd(4000)}, made.D17)
		fmt.Printf("%s: credited %d of 4250; another 4000: %s\n", when, d.Credited, said(refused))
		return nil
	}
	if err := show("with the old snapshot"); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `DELETE FROM dispute_snapshots`); err != nil {
		return err
	}
	return show("without it           ")
}
