// Show prints the transcripts that chapter 4 quotes. Its argument says which one.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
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
		"deadlock": deadlock, "isolation": isolation, "stranger": stranger, "policy": policy, "session": session, "breaking": breaking,
	}
	if len(os.Args) != 2 || shows[os.Args[1]] == nil {
		log.Fatal("name one of deadlock, isolation, stranger, policy, session, breaking")
	}
	if err := shows[os.Args[1]](context.Background()); err != nil {
		log.Fatal(err)
	}
}

// database returns an empty database with our tables, and with D-1 and D-2 in it.
// D-1 belongs to M-4 and D-2 to M-9.
func database(ctx context.Context) (pool *pgxpool.Pool, address string, done func(), err error) {
	address, remove, err := pgtest.Open(ctx)
	if err != nil {
		return nil, "", nil, err
	}
	pool, err = pgxpool.New(ctx, address)
	if err != nil {
		return nil, "", nil, err
	}
	if err := pgstore.Migrate(ctx, pool); err != nil {
		return nil, "", nil, err
	}
	opened := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	for _, d := range []disputes.Dispute{{MerchantID: "M-4", PaymentID: "P-88"}, {MerchantID: "M-9", PaymentID: "P-90"}} {
		d.AmountCents, d.Currency, d.Reason, d.Status = 4250, "USD", "goods_not_received", disputes.NeedsEvidence
		d.OpenedAt, d.EvidenceDueAt = opened, opened.Add(disputes.EvidenceWindow)
		if _, err := pgstore.New(pool).Add(ctx, d); err != nil {
			return nil, "", nil, err
		}
	}
	return pool, address, func() {
		pool.Close()
		if err := remove(); err != nil {
			log.Print(err)
		}
	}, nil
}

// said shortens an answer of Postgres to what the chapter shows.
func said(err error) string {
	var e *pgconn.PgError
	if errors.As(err, &e) {
		return fmt.Sprintf("ERROR %s: %s", e.Code, e.Message)
	}
	if err != nil {
		return err.Error()
	}
	return "ok"
}

const lock = "SELECT status FROM disputes WHERE id = $1 FOR UPDATE"

// deadlock lets two transactions lock the same two rows, in two orders and in one.
func deadlock(ctx context.Context) error {
	pool, _, done, err := database(ctx)
	if err != nil {
		return err
	}
	defer done()
	for _, c := range []struct {
		title string
		ben   [2]string
	}{
		{"Ana locks D-1 and then D-2. Ben locks D-2 and then D-1.", [2]string{"D-2", "D-1"}},
		{"Both lock D-1 first and D-2 second.", [2]string{"D-1", "D-2"}},
	} {
		fmt.Println(c.title)
		ana, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		ben, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := ana.Exec(ctx, lock, "D-1"); err != nil {
			return err
		}
		ends := make(chan string)
		start := time.Now()
		second := func(name string, tx pgx.Tx, ids ...string) {
			for _, id := range ids {
				if _, err := tx.Exec(ctx, lock, id); err != nil {
					_ = tx.Rollback(ctx)
					ends <- fmt.Sprintf("  %s, asking for %s: %s, after %.1f s", name, id, said(err), time.Since(start).Seconds())
					return
				}
			}
			if err := tx.Commit(ctx); err != nil {
				ends <- fmt.Sprintf("  %s: %s", name, said(err))
				return
			}
			ends <- fmt.Sprintf("  %s has locked both, and commits", name)
		}
		if c.ben[0] == "D-2" {
			if _, err := ben.Exec(ctx, lock, "D-2"); err != nil {
				return err
			}
			go second("Ben", ben, c.ben[1])
		} else {
			go second("Ben", ben, c.ben[:]...)
		}
		time.Sleep(50 * time.Millisecond) // Ben is waiting now
		go second("Ana", ana, "D-2")
		fmt.Println(<-ends)
		fmt.Println(<-ends)
		fmt.Println()
	}
	return nil
}

// isolation tries three meetings of two transactions at each level.
func isolation(ctx context.Context) error {
	levels := []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable}
	meetings := []struct {
		title string
		meet  func(context.Context, pgx.Tx, pgx.Tx) (string, error)
	}{
		{"Both read D-1, decide, and write. Nobody locks.", both},
		{"The same, and both read with FOR UPDATE.", bothLock},
		{"Both see no dispute about P-95, and each of them opens one.", bothOpen},
	}
	for _, m := range meetings {
		fmt.Println(m.title)
		for _, level := range levels {
			pool, _, done, err := database(ctx)
			if err != nil {
				return err
			}
			ana, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: level})
			if err != nil {
				return err
			}
			ben, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: level})
			if err != nil {
				return err
			}
			result, err := m.meet(ctx, ana, ben)
			if err != nil {
				return err
			}
			_ = ana.Rollback(ctx) // after a commit, this does nothing
			_ = ben.Rollback(ctx)
			var opened int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM disputes WHERE payment_id = 'P-95'").Scan(&opened); err != nil {
				return err
			}
			if opened > 0 {
				result += fmt.Sprintf("; disputes about P-95: %d", opened)
			}
			fmt.Printf("  %-16s %s\n", level, result)
			done()
		}
		fmt.Println()
	}
	return nil
}

const send = "UPDATE disputes SET status = 'evidence_sent', evidence = $1 WHERE id = 'D-1'"

func both(ctx context.Context, ana, ben pgx.Tx) (string, error) {
	for _, tx := range []pgx.Tx{ana, ben} {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM disputes WHERE id = 'D-1'").Scan(&status); err != nil {
			return "", err
		}
	}
	if _, err := ana.Exec(ctx, send, "from Ana"); err != nil {
		return "", err
	}
	if err := ana.Commit(ctx); err != nil {
		return "", err
	}
	if _, err := ben.Exec(ctx, send, "from Ben"); err != nil {
		return "Ben is refused: " + said(err), nil
	}
	if err := ben.Commit(ctx); err != nil {
		return "Ben is refused: " + said(err), nil
	}
	return "both commit, and Ana's text is gone", nil
}

func bothLock(ctx context.Context, ana, ben pgx.Tx) (string, error) {
	var status string
	if err := ben.QueryRow(ctx, "SELECT status FROM disputes WHERE id = 'D-2'").Scan(&status); err != nil { // Ben's snapshot is taken now
		return "", err
	}
	if _, err := ana.Exec(ctx, lock, "D-1"); err != nil {
		return "", err
	}
	answer := make(chan string)
	go func() {
		var status string
		if err := ben.QueryRow(ctx, lock, "D-1").Scan(&status); err != nil {
			answer <- "Ben waits, and is refused: " + said(err)
			return
		}
		answer <- "Ben waits, and then reads the new status, " + status
	}()
	time.Sleep(50 * time.Millisecond) // Ben is waiting now
	if _, err := ana.Exec(ctx, send, "from Ana"); err != nil {
		return "", err
	}
	if err := ana.Commit(ctx); err != nil {
		return "", err
	}
	return <-answer, nil
}

func bothOpen(ctx context.Context, ana, ben pgx.Tx) (string, error) {
	for _, tx := range []pgx.Tx{ana, ben} {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM disputes WHERE payment_id = 'P-95'").Scan(&n); err != nil || n != 0 {
			return "", fmt.Errorf("found %d disputes about P-95: %w", n, err)
		}
	}
	for _, p := range []struct {
		name string
		tx   pgx.Tx
	}{{"Ana", ana}, {"Ben", ben}} {
		_, err := p.tx.Exec(ctx, `INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at)
			VALUES ('M-4', 'P-95', 100, 'USD', 'goods_not_received', 'needs_evidence', now(), now() + interval '7 days')`)
		if err == nil {
			err = p.tx.Commit(ctx)
		}
		if err != nil {
			return p.name + " is refused: " + said(err), nil
		}
	}
	return "both commit", nil
}

// stranger asks for M-4's dispute as M-9, with two queries.
func stranger(ctx context.Context) error {
	pool, _, done, err := database(ctx)
	if err != nil {
		return err
	}
	defer done()
	for _, sql := range []string{
		"SELECT id, merchant_id, payment_id\nFROM disputes WHERE id = 'D-1'",
		"SELECT id, merchant_id, payment_id\nFROM disputes WHERE id = 'D-1'\n  AND merchant_id = 'M-9'",
	} {
		fmt.Println(sql)
		rows, err := pool.Query(ctx, sql)
		if err != nil {
			return err
		}
		found, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (string, error) {
			var id, merchant, payment string
			err := r.Scan(&id, &merchant, &payment)
			return id + " | " + merchant + " | " + payment, err
		})
		if err != nil {
			return err
		}
		fmt.Printf("=> rows: %d\n%s\n", len(found), strings.Join(append(found, ""), "\n"))
	}
	return nil
}

// policy lets Postgres itself keep merchants apart, and asks without a WHERE.
func policy(ctx context.Context) (err error) {
	server, err := pgserver.New() // of its own, because roles belong to a whole server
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
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		return err
	}
	for _, merchant := range []string{"M-4", "M-4", "M-9"} {
		if _, err := pgstore.New(pool).Add(ctx, disputes.Dispute{MerchantID: merchant, PaymentID: "P-88", AmountCents: 4250, Currency: "USD",
			Reason: "goods_not_received", Status: disputes.NeedsEvidence, OpenedAt: time.Now(), EvidenceDueAt: time.Now().Add(disputes.EvidenceWindow)}); err != nil {
			return err
		}
	}
	const rules = `CREATE ROLE disputes_app;
GRANT SELECT, INSERT, UPDATE ON disputes TO disputes_app;
ALTER TABLE disputes ENABLE ROW LEVEL SECURITY;
CREATE POLICY own_disputes ON disputes TO disputes_app
  USING (merchant_id =
         current_setting('app.merchant_id'));`
	if _, err := pool.Exec(ctx, rules); err != nil {
		return err
	}
	fmt.Printf("%s\n\nTwo disputes belong to M-4 and one to M-9. Each line asks:\nSELECT count(*) FROM disputes\n\n", rules)
	for _, c := range []struct{ who, role, merchant string }{
		{"disputes_app, for M-4", "disputes_app", "M-4"},
		{"disputes_app, for M-9", "disputes_app", "M-9"},
		{"disputes_app, and somebody forgot to say for whom", "disputes_app", ""},
		{"the role that made the table", "", "M-9"},
	} {
		var n int
		// A new connection for each line, because a setting leaves a trace on it.
		conn, err := pgx.Connect(ctx, address)
		if err != nil {
			return err
		}
		failed := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if c.role != "" {
				if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+c.role); err != nil {
					return err
				}
			}
			if c.merchant != "" {
				if _, err := tx.Exec(ctx, "SELECT set_config('app.merchant_id', $1, true)", c.merchant); err != nil {
					return err
				}
			}
			return tx.QueryRow(ctx, "SELECT count(*) FROM disputes").Scan(&n)
		})
		answer := fmt.Sprint(n)
		if failed != nil {
			answer = said(failed)
		}
		fmt.Printf("%s\n=> %s\n", c.who, answer)
		if err := conn.Close(ctx); err != nil {
			return err
		}
	}
	return nil
}

// session starts the real program, and three callers use it.
func session(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "session-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	bin, err := program.Build(dir)
	if err != nil {
		return err
	}
	pool, address, done, err := database(ctx)
	if err != nil {
		return err
	}
	defer done()
	pool.Close()

	tokens, entries := map[string]string{}, []string{}
	for _, name := range []string{"staff", "M-4", "M-9"} {
		out, err := exec.Command(bin, "token", name).Output()
		if err != nil {
			return err
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		tokens[name] = strings.TrimSpace(lines[1])
		entries = append(entries, strings.TrimSpace(lines[3]))
		if name == "M-4" {
			fmt.Printf("$ disputesd token M-4\n%s\n", out)
		}
	}
	fmt.Print("From here on, the names of the callers stand in the place of their tokens.\nD-1 belongs to M-4.\n\n")
	p, err := program.Start(bin, address, strings.Join(entries, ","))
	if err != nil {
		return err
	}
	const evidence = `{"text":"courier record"}`
	for _, c := range []struct{ who, method, path, body string }{
		{"", "GET", "/disputes/D-1", ""},
		{"somebody", "GET", "/disputes/D-1", ""},
		{"M-9", "GET", "/disputes/D-1", ""},
		{"M-9", "GET", "/disputes/D-99", ""},
		{"M-4", "GET", "/disputes/D-1", ""},
		{"M-4", "POST", "/disputes", program.NewDispute},
		{"M-4", "POST", "/disputes/D-1/accept", ""},
		{"M-4", "POST", "/disputes/D-1/evidence", evidence},
		{"M-4", "POST", "/disputes/D-1/accept", ""},
	} {
		token := tokens[c.who]
		if token == "" {
			token = c.who
		}
		status, answer, err := program.Call(http.DefaultClient, token, c.method, p.URL+c.path, c.body)
		if err != nil {
			return err
		}
		program.Print(os.Stdout, c.who, c.method, c.path, c.body, status, answer)
	}
	return p.Stop()
}

// breaking compares the contract with its two older versions.
func breaking(context.Context) error {
	for _, c := range [][2]string{{"1.0.0", "1.1.0"}, {"1.1.0", "2.0.0"}} {
		older, newer := "measure/breaking/"+c[0]+".yaml", "measure/breaking/"+c[1]+".yaml"
		if c[1] == "2.0.0" {
			newer = "api/openapi.yaml"
		}
		fmt.Printf("from %s to %s\n", c[0], c[1])
		out, err := exec.Command("go", "tool", "-modfile=tools.mod", "oasdiff", "breaking", older, newer).CombinedOutput()
		if err != nil {
			return fmt.Errorf("oasdiff: %w\n%s", err, out)
		}
		if len(strings.TrimSpace(string(out))) == 0 {
			out = []byte("nothing breaks\n")
		}
		fmt.Printf("%s\n", out)
	}
	return nil
}
