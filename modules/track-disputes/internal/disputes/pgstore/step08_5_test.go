package pgstore

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/pgtest"
)

// This is what the program of chapter 5 sends when it changes a dispute. It writes
// every column, and it knows neither won nor lost.
const (
	oldSend   = `UPDATE disputes SET status = 'evidence_sent', evidence = 'a second letter', closed_at = $1, version = version + 1 WHERE id = $2`
	oldAccept = `UPDATE disputes SET status = 'accepted', evidence = $1, closed_at = now(), version = version + 1 WHERE id = $2`
)

func TestOutcomeMigration(t *testing.T) {
	// won and lost end the disputes D-2 and D-3, which both have evidence.
	decide := func(t *testing.T, pool *pgxpool.Pool) {
		t.Helper()
		for id, status := range map[string]string{"D-2": "won", "D-3": "lost"} {
			if _, err := pool.Exec(t.Context(), `UPDATE disputes SET status = $1, closed_at = now() WHERE id = $2`, status, id); err != nil {
				t.Fatalf("a dispute with evidence and a time when it ended can't be %s: %v", status, err)
			}
		}
	}
	t.Run("a dispute with evidence can be won or lost, and keeps its evidence", func(t *testing.T) {
		decide(t, lived(t))
	})
	t.Run("a withdrawn dispute can be won without evidence, while lost still requires evidence and both need closed_at", func(t *testing.T) {
		pool := lived(t)
		if _, err := pool.Exec(t.Context(), `UPDATE disputes SET status = 'won', closed_at = now() WHERE id = 'D-1'`); err != nil {
			t.Errorf("withdrawn dispute (status = 'won' without evidence) was refused: %v", err)
		}
		refused(t, pool, "status = 'won' without a closed_at", `UPDATE disputes SET status = 'won' WHERE id = 'D-2'`)
		refused(t, pool, "status = 'lost' without evidence", `UPDATE disputes SET status = 'lost', closed_at = now() WHERE id = 'D-5'`)
		refused(t, pool, "status = 'lost' without a closed_at", `UPDATE disputes SET status = 'lost' WHERE id = 'D-2'`)
	})
	t.Run("the rules for the other statuses are as strict as before", func(t *testing.T) {
		pool := lived(t)
		refused(t, pool, "evidence while we still wait for it", `UPDATE disputes SET evidence = 'courier record' WHERE id = 'D-1'`)
		refused(t, pool, "evidence_sent without evidence", `UPDATE disputes SET evidence = NULL WHERE id = 'D-2'`)
		refused(t, pool, "a closed_at on a dispute with evidence and no outcome", `UPDATE disputes SET closed_at = now() WHERE id = 'D-2'`)
		refused(t, pool, "accepted, with evidence", `UPDATE disputes SET status = 'accepted', closed_at = now() WHERE id = 'D-2'`)
		refused(t, pool, "a status that no rule knows", `UPDATE disputes SET status = 'wno' WHERE id = 'D-2'`)
	})
	t.Run("the program of chapter 5 can go on opening, sending and accepting", func(t *testing.T) {
		pool := lived(t)
		if _, err := pool.Exec(t.Context(), oldInsert, opened, due); err != nil {
			t.Errorf("opening a dispute fails now: %v", err)
		}
		if _, err := pool.Exec(t.Context(), oldSend, nil, "D-1"); err != nil {
			t.Errorf("sending evidence fails now: %v", err)
		}
		if _, err := pool.Exec(t.Context(), oldAccept, nil, "D-5"); err != nil {
			t.Errorf("accepting fails now: %v", err)
		}
	})
	t.Run("the program of chapter 5 can't undo an outcome, because it doesn't know what it would undo", func(t *testing.T) {
		pool := lived(t)
		decide(t, pool)
		var ended any
		if err := pool.QueryRow(t.Context(), `SELECT closed_at FROM disputes WHERE id = 'D-2'`).Scan(&ended); err != nil {
			t.Fatal(err)
		}
		refused(t, pool, "a second letter for a dispute that was won", oldSend, ended, "D-2")
		refused(t, pool, "giving up a dispute that was won", oldAccept, "courier record", "D-2")
	})
	t.Run("nobody waits while the old rows are checked", func(t *testing.T) {
		names, err := fs.Glob(migrations, "migrations/*.sql")
		if err != nil {
			t.Fatal(err)
		}
		pool := pgtest.Pool(t)
		for i := range names {
			if err := migrate(t.Context(), pool, only(t, names[:i+1])); err != nil {
				t.Fatal(err)
			}
			// convalidated is false for a rule that hasn't seen the old rows yet.
			rows, _ := pool.Query(t.Context(), `SELECT conname::text, convalidated, pg_get_constraintdef(oid) AS says
				FROM pg_constraint WHERE conrelid = 'disputes'::regclass AND contype = 'c'`)
			rules, err := pgx.CollectRows(rows, pgx.RowToMap)
			if err != nil {
				t.Fatal(err)
			}
			first := false
			for _, rule := range rules {
				if says := rule["says"].(string); strings.Contains(says, "won") {
					first = true
					if rule["convalidated"].(bool) {
						t.Errorf("%s changes %v and checks every old row at once, and until that's done nobody can use the table; add the rule with NOT VALID", names[i], rule["conname"])
					}
				}
			}
			if first {
				return // the next file may check them, and step04_2_test.go wants none left over
			}
		}
		t.Error("no migration tells the table about won")
	})
}

// lived returns a database that the program of chapter 5 has used, and that was
// migrated afterwards. D-1 and D-5 wait for evidence, D-2 and D-3 have some, and D-4
// was accepted.
func lived(t *testing.T) *pgxpool.Pool {
	t.Helper()
	names, err := fs.Glob(migrations, "migrations/000[123]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	pool := pgtest.Pool(t)
	if err := migrate(t.Context(), pool, only(t, names)); err != nil {
		t.Fatal(err)
	}
	do := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	for range 5 {
		do(oldInsert, opened, due)
	}
	do(oldSend, nil, "D-2")
	do(oldSend, nil, "D-3")
	do(oldAccept, nil, "D-4")
	if err := Migrate(t.Context(), pool); err != nil {
		t.Fatalf("on a table with five disputes, Migrate returned the error %v", err)
	}
	return pool
}
