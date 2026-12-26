package pgstore

import (
	"errors"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/pgtest"
)

// This is what the program of chapter 3 sends. Copies of it are still running
// when the first copy of the new program changes the table.
const (
	oldInsert = `INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at, evidence)
		VALUES ('M-4', 'P-88', 4250, 'USD', 'goods_not_received', 'needs_evidence', $1, $2, NULL)
		RETURNING id, merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at, evidence`
	oldUpdate = `UPDATE disputes SET merchant_id = 'M-4', payment_id = 'P-88', amount_cents = 4250, currency = 'USD', reason = 'goods_not_received',
		status = 'evidence_sent', opened_at = $1, evidence_due_at = $2, evidence = 'courier record' WHERE id = $3`
)

var (
	opened = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	due    = opened.AddDate(0, 0, 7)
)

func TestAcceptedMigration(t *testing.T) {
	t.Run("disputes that are there already get version 1, and stay open", func(t *testing.T) {
		pool := used(t)
		var version *int64
		var closed *time.Time
		for _, id := range []string{"D-1", "D-2"} {
			if err := pool.QueryRow(t.Context(), `SELECT version, closed_at FROM disputes WHERE id = $1`, id).Scan(&version, &closed); err != nil {
				t.Fatal(err)
			}
			if version == nil || *version != 1 || closed != nil {
				t.Errorf("after the migration, %s has version = %s and closed_at = %s; want 1 and NULL", id, show(version), show(closed))
			}
		}
	})
	t.Run("the program of chapter 3 can still open a dispute, and it gets version 1 as well", func(t *testing.T) {
		pool := used(t)
		rows, _ := pool.Query(t.Context(), oldInsert, opened, due)
		if _, err := pgx.CollectExactlyOneRow(rows, pgx.RowToMap); err != nil {
			t.Fatalf("the INSERT of chapter 3 fails now: %v", err)
		}
		var version *int64
		if err := pool.QueryRow(t.Context(), `SELECT version FROM disputes WHERE id = 'D-3'`).Scan(&version); err != nil {
			t.Fatal(err)
		}
		if version == nil || *version != 1 {
			t.Errorf("a dispute that the program of chapter 3 opened has version = %s; want 1", show(version))
		}
	})
	t.Run("the program of chapter 3 can still keep evidence", func(t *testing.T) {
		if _, err := used(t).Exec(t.Context(), oldUpdate, opened, due, "D-1"); err != nil {
			t.Errorf("the UPDATE of chapter 3 fails now: %v", err)
		}
	})
	t.Run("a dispute can be accepted, with the time when it ended", func(t *testing.T) {
		if _, err := used(t).Exec(t.Context(), `UPDATE disputes SET status = 'accepted', closed_at = now() WHERE id = 'D-1'`); err != nil {
			t.Errorf("status = 'accepted' with a closed_at was refused: %v", err)
		}
	})
	t.Run("an end has a time, and only an end has one", func(t *testing.T) {
		pool := used(t)
		refused(t, pool, "status = 'accepted' without a closed_at", `UPDATE disputes SET status = 'accepted' WHERE id = 'D-1'`)
		refused(t, pool, "a closed_at while we still wait for evidence", `UPDATE disputes SET closed_at = now() WHERE id = 'D-1'`)
		refused(t, pool, "a status that no rule knows", `UPDATE disputes SET status = 'banana' WHERE id = 'D-1'`)
	})
	t.Run("the program of chapter 3 can't put evidence on a dispute that was accepted", func(t *testing.T) {
		pool := used(t)
		if _, err := pool.Exec(t.Context(), `UPDATE disputes SET status = 'accepted', closed_at = now() WHERE id = 'D-1'`); err != nil {
			t.Fatal(err)
		}
		refused(t, pool, "the UPDATE of chapter 3 on an accepted dispute", oldUpdate, opened, due, "D-1")
	})
	t.Run("the old rows are checked in a later file, so nobody waits for that", func(t *testing.T) {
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
			rows, _ := pool.Query(t.Context(), `SELECT convalidated FROM pg_constraint
				WHERE conrelid = 'disputes'::regclass AND pg_get_constraintdef(oid) LIKE '%accepted%'`)
			checked, err := pgx.CollectRows(rows, pgx.RowTo[bool])
			if err != nil {
				t.Fatal(err)
			}
			if len(checked) == 0 {
				continue // this file doesn't know the word yet
			}
			if slices.Contains(checked, true) {
				t.Errorf("%s changes a rule and checks every old row at once, and until that's done nobody can use the table; add the rule with NOT VALID", names[i])
			}
			break
		}
		if err := Migrate(t.Context(), pool); err != nil {
			t.Fatal(err)
		}
		rows, _ := pool.Query(t.Context(), `SELECT conname::text FROM pg_constraint WHERE conrelid = 'disputes'::regclass AND NOT convalidated`)
		if left, err := pgx.CollectRows(rows, pgx.RowTo[string]); err != nil || len(left) > 0 {
			t.Errorf("after all files, these rules still haven't seen the old rows: %q (error: %v)", left, err)
		}
	})
}

// used returns a database that the program of chapter 3 has used, and that was
// migrated afterwards. D-1 waits for evidence, and D-2 has some.
func used(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := migrate(t.Context(), pool, only(t, []string{"migrations/0001_disputes.sql"})); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := pool.Exec(t.Context(), oldInsert, opened, due); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(t.Context(), oldUpdate, opened, due, "D-2"); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(t.Context(), pool); err != nil {
		t.Fatalf("on a table with two disputes, Migrate returned the error %v", err)
	}
	return pool
}

// only returns a program that brings just these migrations.
func only(t *testing.T, names []string) fs.FS {
	t.Helper()
	files := fstest.MapFS{}
	for _, name := range names {
		data, err := fs.ReadFile(migrations, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	sub, err := fs.Sub(files, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

// refused wants a constraint to say no.
func refused(t *testing.T, pool *pgxpool.Pool, what, sql string, args ...any) {
	t.Helper()
	_, err := pool.Exec(t.Context(), sql, args...)
	if err == nil {
		t.Errorf("the table took %s; want a refusal", what)
	} else if pg, ok := errors.AsType[*pgconn.PgError](err); !ok || pg.Code != "23514" {
		t.Errorf("%s: the error is %v; want a refusal by a CHECK", what, err)
	}
}

func show[T any](v *T) any {
	if v == nil {
		return "NULL"
	}
	return *v
}
