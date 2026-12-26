package pgstore

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/pgtest"
)

// This is what the program of chapter 9 sends. It writes every column that it knows, and
// it knows nothing of rounds and of the network's rules.
const (
	nineSend = `UPDATE disputes SET status = 'evidence_sent', evidence = 'a letter from the courier', evidence_due_at = evidence_due_at, closed_at = NULL, version = version + 1 WHERE id = $1`
	nineEnd  = `UPDATE disputes SET status = $1, evidence = evidence, closed_at = '2027-04-28 09:00Z', version = version + 1 WHERE id = $2`
)

func TestSecondRoundMigration(t *testing.T) {
	const secondRound = `UPDATE disputes SET status = 'needs_evidence', evidence = NULL, closed_at = NULL, version = version + 1,
		case_opened_at = opened_at, rules_from = '2026-01-01', answer_by = '2027-04-13 05:00Z', evidence_due_at = '2027-04-09 09:00Z',
		second_opened_at = '2027-04-02 09:00Z', first_due_at = evidence_due_at, first_evidence = evidence, first_closed_at = closed_at
		WHERE id = 'D-2'`
	// again returns a database in which D-2 is in its second round. All its disputes were
	// opened before anybody knew of these columns.
	again := func(t *testing.T) *pgxpool.Pool {
		t.Helper()
		pool := lived(t)
		if _, err := pool.Exec(t.Context(), nineEnd, "won", "D-2"); err != nil {
			t.Fatalf("a dispute can't be won any more: %v", err)
		}
		if _, err := pool.Exec(t.Context(), secondRound); err != nil {
			t.Fatalf("a dispute that was won can't get a second round: %v", err)
		}
		return pool
	}

	t.Run("a dispute that was won gets a second round, and the row has room for both", func(t *testing.T) {
		var now *string
		var first string
		if err := again(t).QueryRow(t.Context(), `SELECT evidence, first_evidence FROM disputes WHERE id = 'D-2'`).Scan(&now, &first); err != nil {
			t.Fatal(err)
		}
		if now != nil || first == "" {
			t.Errorf("in the second round the evidence is %v, and that of the first round is %q; want NULL, and what was sent in March", show(now), first)
		}
	})
	t.Run("a second round without the whole first one is refused, whatever is missing", func(t *testing.T) {
		pool := again(t)
		for _, column := range []string{"first_due_at", "first_evidence", "first_closed_at"} {
			refused(t, pool, "a second round without "+column, `UPDATE disputes SET `+column+` = NULL WHERE id = 'D-2'`)
		}
	})
	t.Run("a first round that's over without a second one is refused", func(t *testing.T) {
		pool := again(t)
		refused(t, pool, "a finished first round without second_opened_at", `UPDATE disputes SET second_opened_at = NULL WHERE id = 'D-2'`)
		refused(t, pool, "first_evidence for a dispute in its first round", `UPDATE disputes SET first_evidence = 'courier record' WHERE id = 'D-1'`)
		refused(t, pool, "first_closed_at for a dispute in its first round", `UPDATE disputes SET first_closed_at = now() WHERE id = 'D-1'`)
	})
	t.Run("evidence of the first round that has only spaces is refused", func(t *testing.T) {
		refused(t, again(t), "first_evidence made of spaces", `UPDATE disputes SET first_evidence = '  ' WHERE id = 'D-2'`)
	})
	t.Run("the program of chapter 9 can go on, also with a dispute in its second round", func(t *testing.T) {
		pool := again(t)
		if _, err := pool.Exec(t.Context(), oldInsert, opened, due); err != nil {
			t.Errorf("opening a dispute fails now: %v", err)
		}
		for _, id := range []string{"D-1", "D-2"} {
			if _, err := pool.Exec(t.Context(), nineSend, id); err != nil {
				t.Errorf("sending evidence for %s fails now: %v", id, err)
			}
			if _, err := pool.Exec(t.Context(), nineEnd, "lost", id); err != nil {
				t.Errorf("losing %s fails now: %v", id, err)
			}
		}
		var first string
		if err := pool.QueryRow(t.Context(), `SELECT first_evidence FROM disputes WHERE id = 'D-2'`).Scan(&first); err != nil || first == "" {
			t.Errorf("after the old program changed D-2, the evidence of its first round is %q (error: %v); want it untouched", first, err)
		}
	})
	t.Run("nobody waits while the old rows are checked, and at the end all of them have been", func(t *testing.T) {
		names, err := fs.Glob(migrations, "migrations/*.sql")
		if err != nil {
			t.Fatal(err)
		}
		pool := pgtest.Pool(t)
		// about returns the rules that mention a word, and whether they've seen the old rows.
		about := func(word string) map[string]bool {
			t.Helper()
			rows, _ := pool.Query(t.Context(), `SELECT conname::text, convalidated, pg_get_constraintdef(oid) AS says
				FROM pg_constraint WHERE conrelid = 'disputes'::regclass AND contype = 'c'`)
			rules, err := pgx.CollectRows(rows, pgx.RowToMap)
			if err != nil {
				t.Fatal(err)
			}
			found := map[string]bool{}
			for _, rule := range rules {
				if strings.Contains(rule["says"].(string), word) {
					found[rule["conname"].(string)] = rule["convalidated"].(bool)
				}
			}
			return found
		}
		known := map[string]bool{}
		for i, name := range names {
			if err := migrate(t.Context(), pool, only(t, names[:i+1])); err != nil {
				t.Fatal(err)
			}
			for rule, checked := range about("first_") {
				if !known[rule] && checked {
					t.Errorf("%s adds %s and checks every old row at once, and until that's done nobody can use the table; add the rule with NOT VALID", name, rule)
				}
				known[rule] = true
			}
		}
		for rule, checked := range about("first_") {
			if !checked {
				t.Errorf("after all files, %s still hasn't seen the old rows; want a VALIDATE CONSTRAINT for it in the last one", rule)
			}
		}
	})
}
